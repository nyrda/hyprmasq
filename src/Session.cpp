#include "Session.hpp"
#include "Cursor.hpp"
#include "Hyprland.hpp"
#include "Placement.hpp"
#include "PrivateAccess.hpp"
#include "Selection.hpp"
#include "UserInput.hpp"
#include "Wait.hpp"
#include "Wine.hpp"
#include "X11.hpp"
#include <hyprland/src/Compositor.hpp>
#include <hyprland/src/debug/log/Logger.hpp>
#include <hyprland/src/desktop/state/FocusState.hpp>
#include <hyprland/src/desktop/view/Popup.hpp>
#include <hyprland/src/devices/IKeyboard.hpp>
#include <hyprland/src/managers/SeatManager.hpp>
#include <hyprland/src/managers/input/InputManager.hpp>
#include <hyprland/src/output/Monitor.hpp>
#include <hyprland/src/protocols/PointerConstraints.hpp>
#include <hyprland/src/protocols/RelativePointer.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
#include <hyprland/src/protocols/core/DataDevice.hpp>
#include <hyprland/src/protocols/core/Seat.hpp>
#include <algorithm>
#include <chrono>
#include <cmath>
#include <format>
#include <ranges>
#include <utility>

namespace hyprmasq::input {
    namespace {
        // How long a window of the connection with the real keyboard focus keeps the emulated focus after a command key,
        // see SSession::keepKeyboard. Chromium answers a shortcut 10 to 90 ms after the key on a hidden workspace.
        constexpr auto KEYS_SETTLE = std::chrono::milliseconds(250);
        // How long a frame waits for the user to let go of the buttons or keys that it would release, see
        // SSession::userHolds, before it is dropped with a pause.
        constexpr auto USER_HOLD_WAIT = std::chrono::milliseconds(1000);
        // How often a session's timer runs while it has input or frame callbacks to send: once a frame at 60 Hz.
        constexpr int TICK_MS = 16;
        // How long paused devices stay paused before they may resume, so that a sender notices the pause, see
        // SSession::maybeResume.
        constexpr int PAUSE_GRACE_MS = 500;
        // How long input waits for xwayland-satellite to handle the batch of Wayland events before it, see
        // SSession::hold.
        constexpr auto SATELLITE_BATCH = std::chrono::milliseconds(50);
        // How long the first input after the keyboard's enter waits for a Wine window on Wayland, see SSession::awaitsWine.
        // The window's own thread takes the foreground, in the message loop that a game runs once per frame.
        constexpr auto WINE_FOREGROUND = std::chrono::milliseconds(100);
        // How long after input a window keeps the emulated focus and gets frame callbacks.
        constexpr int IDLE_MS = 1000;
        // How often a session that keeps the X focus for an X11 app's open menu looks whether the menu has closed.
        constexpr int MENU_CHECK_MS = 100;
        // How often a session that keeps the emulated pointer on its window through a lease looks whether the window's app
        // has asked for a pointer lock, see SSession::syncLock.
        constexpr int LOCK_CHECK_MS = 100;
        // How often a sender that has sent nothing gets a ping, which tells whether it is still there.
        constexpr int PING_INTERVAL_MS = 1000;
        // The most events of unfinished frames a session keeps. A sender that sends more is disconnected.
        constexpr size_t MAX_PENDING = 4096;
        // The most presses whose serials a session keeps, see SSession::rememberPress: held ones, and all.
        constexpr size_t MAX_PRESS_SERIALS = 8, MAX_SENT_PRESSES = 32;
        // The longest that a click holds its button and a chord or a typed character its key, with some room, and that the
        // modifiers around a click are held, see SSession::cut.
        constexpr auto CLICK_HOLD = std::chrono::milliseconds(100), MODIFIERS_HOLD = std::chrono::milliseconds(500);
        // The smooth scrolls that GTK takes for the speed of a flick, back from its end (SCROLL_CAPTURE_THRESHOLD_MS in
        // gtkeventcontrollerscroll.c, 3.24 and 4.22).
        constexpr uint64_t FLICK_MS = 150;

        // The pointer device's regions in window-local logical pixels: the window, then the area right of and below it,
        // as wide and as high as the window's monitor, which holds every point of that monitor wherever on it the window
        // is. So the regions follow the window's size and its monitor's, not its position, and a window that moves
        // keeps its pointer device and the buttons that the sender holds. libeis region offsets are unsigned, so the
        // parts left of or above the window are left out, and window-local coordinates stay the device's coordinates.
        std::vector<SPointerRegion> pointerRegions(const PHLWINDOW& w) {
            const auto     size  = w->size(Desktop::View::IGeometric::GEOMETRIC_GOAL);
            const uint32_t width = std::max(1.0, size.x), height = std::max(1.0, size.y);
            uint32_t       right = width, bottom = height;
            if (const auto monitor = w->m_monitor.lock()) {
                right  = std::clamp(width + std::ceil(monitor->m_size.x), sc<double>(width), 1e6);
                bottom = std::clamp(height + std::ceil(monitor->m_size.y), sc<double>(height), 1e6);
            }
            std::vector<SPointerRegion> regions{{.x = 0, .y = 0, .width = width, .height = height}};
            if (right > width)
                regions.push_back({.x = width, .y = 0, .width = right - width, .height = height});
            if (bottom > height)
                regions.push_back({.x = 0, .y = height, .width = right, .height = bottom - height});
            return regions;
        }

        // The popup at a window-local point. Hyprland places popups at the window's animated position when it tests for
        // them, so the point is given there too, and a window that moves finds its popups where shots show them. Shots
        // show a window's popups where the renderer draws them: less the window's geometry offset, which Hyprland's popup
        // hit testing leaves out. Points are looked up in the frame of the shots, so that input reaches what they show
        // there. The offset of the window's own surface is 0 in both.
        SP<Desktop::View::CPopup> popupAt(const PHLWINDOW& w, const Vector2D& point) {
            if (hl::isX11(w) || !hl::popupHead(w) || hl::popupTreeSize(w) == 0)
                return nullptr;
            const auto popup = hl::popupHead(w)->at(w->position(Desktop::View::IGeometric::GEOMETRIC_CURRENT) + geometryOffset(w) + point);
            return popup && popup->wlSurface() && popup->wlSurface()->resource() ? popup : nullptr;
        }

        // The last coordinate of a window's extent that still arrives inside it. Wayland sends pointer positions in
        // wl_fixed, rounded to the nearest 1/256 logical pixel, so a point closer to the edge would arrive on it.
        double lastInside(double extent) {
            return std::max(0.0, (std::ceil(extent * 256) - 1) / 256);
        }

        // The surface at a window-local point, and the point in that surface's coordinates.
        SP<CWLSurfaceResource> surfaceAt(const PHLWINDOW& w, const Vector2D& point, Vector2D& local) {
            // Like Hyprland, address X11 windows through their one surface, in XWayland's scale.
            if (hl::isX11(w)) {
                local = point * hl::x11SurfaceScale(w);
                return w->resource();
            }
            if (const auto popup = popupAt(w, point)) {
                local = geometryOffset(w) + point - popup->coordsRelativeToParent();
                return popup->wlSurface()->resource();
            }
            const auto surface = w->resource();
            if (!surface)
                return nullptr;
            const auto [found, at] = surface->at(point, true);
            local                  = at;
            return found;
        }

        // The modifiers of the user's keyboards as the window with the user's keyboard focus has them: those of
        // Hyprland's current keyboard, together with the ones held on every keyboard that shares its state.
        struct SModifiers {
            uint32_t depressed = 0, latched = 0, locked = 0, group = 0;
        };
        std::optional<SModifiers> userModifiers() {
            auto kb = g_pSeatManager->m_keyboard.lock();
            if (!kb)
                return std::nullopt;
            const auto& state = kb->m_modifiersState;
            SModifiers  m{.depressed = state.depressed, .latched = state.latched, .locked = state.locked, .group = state.group};
            for (const auto& other : g_pInputManager->m_keyboards) {
                if (!other->m_enabled || !other->shareStates() || (other->isVirtual() && g_pInputManager->shouldIgnoreVirtualKeyboard(other)))
                    continue;
                m.depressed |= other->m_modifiersState.depressed;
                m.latched |= other->m_modifiersState.latched;
                m.locked |= other->m_modifiersState.locked;
            }
            return m;
        }

        // Keys whose effect an app may apply only after a round trip, as Chromium runs a shortcut once the page has let its
        // key go by and reads the clipboard of a paste after the key: keys pressed with Ctrl, Alt or Super held, function
        // keys, Escape, Insert, which pastes with Shift, and media keys. The state is the one before the key.
        bool commandKey(xkb_state* state, uint32_t code) {
            if (xkb_state_mod_names_are_active(state, XKB_STATE_MODS_EFFECTIVE, XKB_STATE_MATCH_ANY, XKB_MOD_NAME_CTRL, XKB_MOD_NAME_ALT, XKB_MOD_NAME_LOGO, nullptr) > 0)
                return true;
            const auto sym = xkb_state_key_get_one_sym(state, code + 8);
            return (sym >= XKB_KEY_F1 && sym <= XKB_KEY_F35) || sym == XKB_KEY_Escape || sym == XKB_KEY_Insert || sym == XKB_KEY_KP_Insert ||
                (sym >= 0x1008FF00 && sym <= 0x1008FFFF);
        }

        bool modifierKey(xkb_state* state, uint32_t code) {
            const auto sym = xkb_state_key_get_one_sym(state, code + 8);
            return (sym >= XKB_KEY_Shift_L && sym <= XKB_KEY_Hyper_R) || sym == XKB_KEY_ISO_Level3_Shift;
        }

        // Input events, which a frame then delivers, and frames.
        bool carriesInput(eis_event* e) {
            switch (eis_event_get_type(e)) {
                case EIS_EVENT_POINTER_MOTION:
                case EIS_EVENT_POINTER_MOTION_ABSOLUTE:
                case EIS_EVENT_BUTTON_BUTTON:
                case EIS_EVENT_SCROLL_DELTA:
                case EIS_EVENT_SCROLL_DISCRETE:
                case EIS_EVENT_SCROLL_STOP:
                case EIS_EVENT_KEYBOARD_KEY:
                case EIS_EVENT_FRAME: return true;
                default: return false;
            }
        }

        // The X server whose last pointer event from hyprmasq was a scroll, or null. An X server, such as Hyprland's
        // XWayland, gives each scroll as a change of a scroll valuator, which XInput 2 clients turn into a scroll by its
        // difference from the value they saw last. GTK 3 and Chromium forget that value when the pointer enters a window,
        // and when the device that sends the master pointer's events changes: XWayland sends motion from its absolute
        // pointer and scrolls from its relative pointer, so every scroll after a motion, an enter or a button takes the
        // first notch for the value to count from, and a scroll of one event, as of px, does nothing. So before the first
        // scroll after anything else, also right after an enter, the X server gets a scroll of 0 in a frame before the
        // scroll's, which those clients take for that value. The client is only compared, and an enter, which comes first for a
        // new session, makes it count for nothing.
        wl_client* scrollBaseline = nullptr;

        bool isScroll(eis_event* e) {
            const auto type = eis_event_get_type(e);
            return type == EIS_EVENT_SCROLL_DELTA || type == EIS_EVENT_SCROLL_DISCRETE || type == EIS_EVENT_SCROLL_STOP;
        }

        // Sends a scroll event to the pointer resource.
        void sendScroll(const WP<CWLPointerResource>& p, eis_event* e, uint64_t now) {
            const auto   type     = eis_event_get_type(e);
            const bool   discrete = type == EIS_EVENT_SCROLL_DISCRETE;
            const double dx       = discrete ? eis_event_scroll_get_discrete_dx(e) : type == EIS_EVENT_SCROLL_DELTA ? eis_event_scroll_get_dx(e) : 0;
            const double dy       = discrete ? eis_event_scroll_get_discrete_dy(e) : type == EIS_EVENT_SCROLL_DELTA ? eis_event_scroll_get_dy(e) : 0;
            p->sendAxisSource(discrete ? WL_POINTER_AXIS_SOURCE_WHEEL : WL_POINTER_AXIS_SOURCE_CONTINUOUS);
            for (auto axis : {WL_POINTER_AXIS_HORIZONTAL_SCROLL, WL_POINTER_AXIS_VERTICAL_SCROLL}) {
                double v = axis == WL_POINTER_AXIS_HORIZONTAL_SCROLL ? dx : dy;
                if (std::isfinite(v) && v != 0) {
                    if (discrete) {
                        p->sendAxisValue120(axis, v);
                        p->sendAxisDiscrete(axis, v / 120);
                    }
                    p->sendAxis(now, axis, discrete ? v / 12 : v);
                }
                if (type == EIS_EVENT_SCROLL_STOP && (axis == WL_POINTER_AXIS_HORIZONTAL_SCROLL ? eis_event_scroll_get_stop_x(e) : eis_event_scroll_get_stop_y(e)))
                    p->sendAxisStop(now, axis);
            }
        }
    }

    SP<CPointerConstraint> constraintOf(const PHLWINDOW& window) {
        SP<CPointerConstraint> found;
        // Hyprland's input manager lists the constraints that have not ended.
        if (g_pInputManager->m_constraints.empty())
            return found;
        forEachSurface(window, [&](SP<CWLSurfaceResource> surface) {
            if (found && found->isLocked())
                return;
            const auto hlSurface  = Desktop::View::CWLSurface::fromResource(surface);
            const auto constraint = hlSurface ? hlSurface->constraint() : nullptr;
            if (constraint && !stateOf(*constraint).exhausted())
                found = constraint;
        });
        return found;
    }

    namespace {
        // Sends relative motion to the relative pointers of the Wayland client, as Hyprland's own sendRelativeMotion does
        // for the client of the real pointer focus. The motion is not accelerated, so both of its deltas are the same.
        void sendRelativeMotion(wl_client* client, uint64_t timeMs, const Vector2D& delta) {
            for (const auto& relative : relativePointersOf(*PROTO::relativePointer))
                if (relative && relative->client() == client)
                    relative->sendRelativeMotion(timeMs * 1000, delta, delta);
        }
    }

    SSession::SSession(const PHLWINDOW& w, std::string p, std::string i, bool f) :
        window(w), path(std::move(p)), id(std::move(i)), content(std::make_shared<wait::CContentWatch>(w)), force(f) {}

    SSession::~SSession() {
        // A drag that was dropped waits for the destination without the socket.
        cancelDrag(closing);
        lease.reset(); // the emulated focus ends with the socket
        returnKeyboard(false);
        clearClient();
        releaseX();
        // A window that closes can no longer name its X window.
        x11::releaseGone();
        selection::socketClosed();
        if (fdSource)
            wl_event_source_remove(fdSource);
        if (timer)
            wl_event_source_remove(timer);
        if (regionCheck)
            wl_event_source_remove(regionCheck);
        if (context)
            eis_unref(context); // libeis owns and unlinks the socket and lock file
    }

    void SSession::clearDevice(eis_device*& d) {
        if (!d)
            return;
        drop(d);
        if (d == deferred) {
            deferred = nullptr;
            endWineWait();
        }
        if (d == pointer) {
            buttonCut = nullptr;
            releasePointer();
            senderButtons.clear();
        }
        if (d == keyboard) {
            keyCut            = nullptr;
            keyboardEmulating = false;
            releaseKeyboard();
            if (state)
                xkb_state_unref(state);
            state = nullptr;
        }
        eis_device_remove(d);
        eis_device_unref(d);
        d = nullptr;
    }

    void SSession::clearClient() {
        cancelDrag("sender_gone");
        pressSerials.clear();
        buttonCut = keyCut = nullptr;
        // Buttons first, so that the modifiers held around them still apply to the release.
        releasePointer();
        releaseKeyboard();
        clearDevice(pointer);
        clearDevice(keyboard);
        for (auto* e : pending)
            eis_event_unref(e);
        pending.clear();
        if (state)
            xkb_state_unref(state);
        state = nullptr;
        keys.clear();
        buttons.clear();
        if (seat)
            eis_seat_unref(seat);
        seat         = nullptr;
        client       = nullptr;
        paused       = false;
        deferredKeys = restoreDue = false;
        lastSent                  = 0;
        endWineWait();
        holdUntil = Time::steadyNow();
        if (stashed)
            eis_event_unref(stashed);
        stashed  = nullptr;
        deferred = nullptr;
        deferredSince.reset();
        scheduleIdle();
    }

    void SSession::wake(int ms) {
        if (!timer)
            return;
        if (const auto now = Time::steadyNow(); now < holdUntil)
            ms = std::min<int>(ms, std::max<long>(1, std::chrono::ceil<std::chrono::milliseconds>(holdUntil - now).count()));
        wl_event_source_timer_update(timer, ms);
    }

    void SSession::scheduleIdle() {
        // What waits has its tick, which another socket's input on the connection would put off again and again.
        if (!deferred && !deferredKeys && !restoreDue && !stashed)
            wake(TICK_MS);
    }

    wl_client* SSession::xServer() {
        if (!serverKnown) {
            auto w = window.lock();
            if (!w || !w->resource())
                return nullptr;
            server      = x11::server(w);
            serverKnown = true;
        }
        return server;
    }

    void SSession::sent(int events, eHeldBack kind) {
        if (const auto& queue = content->queue())
            queue->sent(events, kind);
    }

    SP<CWLSeatResource> SSession::wlSeat() {
        auto w = window.lock();
        auto s = w ? w->resource() : nullptr;
        return s ? g_pSeatManager->seatResourceForClient(s->client()) : nullptr;
    }

    void SSession::releaseX() {
        if (auto w = window.lock())
            x11::release(w);
    }

    void SSession::leaveKeyboard() {
        // The connection's keyboard focus goes back to the user's window, not nowhere.
        if (keyboardKept) {
            returnKeyboard(false);
            return;
        }
        auto s = wlSeat();
        if (s && enteredKeyboard) {
            for (auto& k : s->m_keyboards)
                if (k)
                    k->sendLeave();
            sent();
        }
        enteredKeyboard.reset();
    }

    void SSession::leavePointer() {
        pressSerials.clear();
        releaseLock();
        auto s = wlSeat();
        if (s && scrollBaseline == s->client())
            scrollBaseline = nullptr;
        if (s && enteredPointer) {
            // The sender's releases come with its modifiers too, see lendModifiers.
            const bool lent = !buttons.empty() && lendModifiers(s);
            for (auto& p : s->m_pointers)
                if (p) {
                    // Release explicitly: Hyprland's sendLeave also releases held buttons.
                    for (auto button : buttons)
                        p->sendButton(Time::millis(Time::steadyNow()), button, WL_POINTER_BUTTON_STATE_RELEASED);
                    p->sendLeave();
                    p->sendFrame();
                }
            sent(sc<int>(buttons.size()) + 1);
            if (lent)
                returnModifiers(s);
        }
        enteredPointer.reset();
        buttons.clear();
    }

    void SSession::yieldPointer() {
        // The window may be gone, and the user's still there.
        auto       s    = wlSeat() ? wlSeat() : borrowedPointer.lock();
        const auto real = g_pSeatManager->m_state.pointerFocus.lock();
        if (s && real && real->client() == s->client() && (enteredPointer || !buttons.empty() || borrowedPointer))
            restorePointer(s, real);
        else
            leavePointer();
        borrowedPointer.reset();
    }

    void SSession::leave() {
        leaveKeyboard();
        yieldPointer();
    }

    void SSession::userTakesPointer() {
        if (buttons.empty())
            return;
        cancelDrag("user_input");
        yieldPointer();
        cut(pointer, "user_input");
    }

    void SSession::userPointsBesideKeys(bool motion) {
        if (keys.empty() || (motion && !holdsKeyLong()))
            return;
        if (keyboardKept)
            returnKeyboard(true);
        // With the user's keyboard focus on another connection, nothing took this one's away. A chord is over in a moment.
        else if (enteredKeyboard && Time::steadyNow() - keysSince > CLICK_HOLD)
            stop("user_input");
    }

    void SSession::cut(eis_device* device, const char* reason) {
        const bool isKeys = device == keyboard;
        if (isKeys ? holdsKeyLong() : Time::steadyNow() - buttonsSince > CLICK_HOLD)
            stop(reason);
        else
            (isKeys ? keyCut : buttonCut) = reason;
    }

    void SSession::stop(const char* reason) {
        buttonCut = keyCut = nullptr;
        releasePointer();
        // The user's window has its keyboard back at once, with the user's modifiers.
        returnKeyboard(false);
        releaseKeyboard();
        pause(reason);
    }

    bool SSession::holdsButtonLong() const {
        return !senderButtons.empty() && Time::steadyNow() - buttonsSince > CLICK_HOLD;
    }

    bool SSession::holdsKeyLong() const {
        const bool modifiers = state && std::ranges::all_of(keys, [this](uint32_t code) { return modifierKey(state, code); });
        return !keys.empty() && Time::steadyNow() - keysSince > (modifiers ? MODIFIERS_HOLD : CLICK_HOLD);
    }

    bool SSession::goesOnAfterCut(eis_device* device) {
        const bool isKeys = device == keyboard;
        auto&      reason = isKeys ? keyCut : buttonCut;
        if (!reason)
            return false;
        bool moves = false, presses = false, releases = false;
        for (auto* e : pending) {
            if (eis_event_get_device(e) != device)
                continue;
            const auto type = eis_event_get_type(e);
            moves |= type == EIS_EVENT_POINTER_MOTION || type == EIS_EVENT_POINTER_MOTION_ABSOLUTE;
            if (type == EIS_EVENT_BUTTON_BUTTON)
                (eis_event_button_get_is_press(e) ? presses : releases) = true;
            if (type == EIS_EVENT_KEYBOARD_KEY)
                (eis_event_keyboard_get_key_is_press(e) ? presses : releases) = true;
        }
        // Another key on top of one that came up, as in the chord a+b. Modifiers come with every frame anew.
        const bool chord = isKeys && presses && state && std::ranges::any_of(keys, [this](uint32_t code) { return !modifierKey(state, code); });
        if ((moves && !senderButtons.empty() && !presses) || chord || (releases && (isKeys ? holdsKeyLong() : Time::steadyNow() - buttonsSince > CLICK_HOLD)))
            return true;
        if (presses || releases)
            reason = nullptr;
        return false;
    }

    void SSession::checkHolds(const PHLWINDOW& w) {
        const bool button = holdsButtonLong(), key = holdsKeyLong();
        if (button && buttonCut)
            stop(buttonCut);
        else if (key && keyCut)
            stop(keyCut);
        else if ((button && !buttons.empty()) || key)
            if (const auto blocked = user::blocksHolds(w))
                stop(*blocked == "disabled" ? "hold_disabled" : "user_input");
    }

    bool SSession::emulatedPress(const drag::SRequest& request) {
        const auto s = wlSeat();
        return s && request.device && request.device->client() == s->client() && std::ranges::contains(sentPresses, request.serial);
    }

    void SSession::dragCancelled(std::string_view reason) {
        ++drags->id;
        ++drags->cancelled;
        drags->phase     = "cancelled";
        drags->privately = false;
        drags->reason    = reason;
        drags->endedAt   = Time::steadyNow();
        drags->end(drags->id, "cancelled", reason);
        drags->changed.emit();
    }

    std::shared_ptr<drag::CPrivateDrag> SSession::activeDrag() const {
        auto d = drag.lock();
        return d && d->active() ? d : nullptr;
    }

    void SSession::cancelDrag(std::string_view reason) {
        if (auto d = activeDrag())
            d->cancel(reason);
    }

    std::optional<std::string_view> SSession::dragRefusal(const drag::SRequest* request, const SP<CWLDataSourceResource>& source, const SP<CWLSurfaceResource>& icon) {
        auto w = window.lock();
        auto s = wlSeat();
        if (!w || !s || (!source && !(request && request->sourceless)))
            return "source_gone";
        if (hl::isX11(w) || xServer())
            return "x11";
        // The user's input to the connection would reach the drag's client in the middle of it: their keys, their
        // pointer, or a finger they hold down. A button that is held there all the same is let go before that input, and
        // the drag ends with it, see userTakesPointer.
        if (((sharesKeyboardFocus() || sharesPointerFocus()) && buttons.empty()) || sharesConnection(w, g_pSeatManager->m_state.touchFocus))
            return "shared_focus";
        if (PROTO::data->dndActive())
            return "user_drag";
        const auto press = request ? std::ranges::find(pressSerials, request->serial, &SPress::serial) : pressSerials.end();
        if (!request || !request->device || request->device->client() != s->client() || press == pressSerials.end() || !buttons.contains(press->button))
            return "serial";
        if (request->deviceVersion < 3 || (!request->sourceless && request->sourceVersion < 3))
            return "version";
        if (icon && icon->m_role->role() != SURFACE_ROLE_UNASSIGNED)
            return "icon";
        // A drop that waits for its destination does not hold up the next drag: waits follow both.
        if (drag::activeOn(s->client()))
            return "busy";
        if (drag::full(s->client()))
            return "limit";
        return std::nullopt;
    }

    void SSession::beginDrag(const drag::SRequest& request, const SP<CWLDataSourceResource>& source, const SP<CWLSurfaceResource>& icon) {
        auto w     = window.lock();
        auto s     = wlSeat();
        auto d     = w && s ? drag::start(request, source, icon, drags) : nullptr;
        auto press = std::ranges::find(pressSerials, request.serial, &SPress::serial);
        if (!d || press == pressSerials.end()) {
            if (source)
                source->cancelled();
            dragCancelled("device_gone");
            return;
        }
        drag       = d;
        dragButton = press->button;
        pressSerials.clear();
        // The emulated pointer leaves the window, as a pointer leaves the surface where a drag starts, but without
        // the release that Hyprland's sendLeave sends outside its own drags: the button is the drag's.
        for (auto& p : s->m_pointers)
            if (p && surfaceOf(*p)) {
                pressedOf(*p).clear();
                p->sendLeave();
                p->sendFrame();
            }
        sent();
        enteredPointer.reset();
        dragMotion(d, w);
    }

    void SSession::dragMotion(const std::shared_ptr<drag::CPrivateDrag>& d, const PHLWINDOW& w) {
        const auto             size = w->size(Desktop::View::IGeometric::GEOMETRIC_GOAL);
        SP<CWLSurfaceResource> target;
        Vector2D               local;
        if (popupAt(w, pointerAt) || (pointerAt.x >= 0 && pointerAt.y >= 0 && pointerAt.x < size.x && pointerAt.y < size.y))
            target = surfaceAt(w, pointerAt, local);
        d->motion(target, local);
    }

    void SSession::releaseKeyboard() {
        if (!leased() && !keyboardKept)
            leaveKeyboard();
        auto       s   = enteredKeyboard ? wlSeat() : nullptr;
        const auto now = Time::millis(Time::steadyNow());
        for (auto code : keys) {
            if (s)
                for (auto& k : s->m_keyboards)
                    if (k)
                        k->sendKey(now, code, WL_KEYBOARD_KEY_STATE_RELEASED);
            if (state)
                xkb_state_update_key(state, code + 8, XKB_KEY_UP);
        }
        if (s)
            sent(sc<int>(keys.size()));
        // The sender is stopping or gone, so only the window learns the modifiers.
        if (s && state && !keys.empty())
            mods(s, false);
        keys.clear();
    }

    void SSession::releasePointer() {
        cancelDrag("sender_gone");
        if (!leased() || sharesPointerFocus()) {
            yieldPointer();
            return;
        }
        auto s = enteredPointer && !buttons.empty() ? wlSeat() : nullptr;
        if (s) {
            const auto now  = Time::millis(Time::steadyNow());
            const bool lent = lendModifiers(s);
            for (auto& p : s->m_pointers)
                if (p) {
                    for (auto button : buttons)
                        p->sendButton(now, button, WL_POINTER_BUTTON_STATE_RELEASED);
                    p->sendFrame();
                }
            sent(sc<int>(buttons.size()));
            if (lent)
                returnModifiers(s);
        }
        buttons.clear();
    }

    bool SSession::leased() const {
        return lease && Time::steadyNow() < lease->until;
    }

    std::optional<SLeaseState> SSession::leaseState() const {
        if (!leased())
            return std::nullopt;
        return SLeaseState{.remainingMs = sc<int>(std::chrono::ceil<std::chrono::milliseconds>(lease->until - Time::steadyNow()).count()), .owner = lease->owner};
    }

    void SSession::endLease() {
        lease.reset();
        scheduleIdle();
    }

    bool SSession::sharesKeyboardFocus() {
        auto w = window.lock();
        return w && sharesConnection(w, g_pSeatManager->m_state.keyboardFocus);
    }

    bool SSession::sharesPointerFocus() {
        auto w = window.lock();
        return w && sharesConnection(w, g_pSeatManager->m_state.pointerFocus);
    }

    void SSession::syncLock() {
        const auto w      = window.lock();
        const auto asked  = w ? constraintOf(w) : nullptr;
        const auto wanted = asked && asked->isLocked() ? asked : nullptr;
        if (seenLock.lock() != wanted) {
            seenLock = wanted;
            locks += wanted ? 1 : 0;
        }
        const bool grants = !enteredPointer.expired() && !sharesPointerFocus();
        if (const auto held = lock.lock(); held && (held != wanted || !grants))
            releaseLock();
        if (wanted && grants && !wanted->isActive()) {
            wanted->activate();
            if (wanted->isActive())
                lock = wanted;
        }
    }

    bool SSession::pointerLocked() {
        const auto asked = seenLock.lock();
        return asked && (asked->isActive() || sharesPointerFocus());
    }

    void SSession::releaseLock() {
        const auto held = lock.lock();
        lock.reset();
        if (!held || !held->isActive())
            return;
        if (nativeOf(g_pInputManager->pointerConstraints()).lock() == held)
            return;
        held->deactivate();
    }

    void SSession::makePointer(bool kept) {
        if (pointer || !seat)
            return;
        auto w = window.lock();
        if (!w)
            return;
        pointer = eis_seat_new_device(seat);
        // hyprmasq-input reads "buttons kept" in the name, see KEPT_POINTER there.
        eis_device_configure_name(pointer, kept ? "hyprmasq window pointer, buttons kept" : "hyprmasq window pointer");
        for (auto c : {EIS_DEVICE_CAP_POINTER_ABSOLUTE, EIS_DEVICE_CAP_BUTTON, EIS_DEVICE_CAP_SCROLL})
            eis_device_configure_capability(pointer, c);
        // Relative motion comes from the same device as the buttons, so that a button held around it stays in order
        // with it.
        if (relative)
            eis_device_configure_capability(pointer, EIS_DEVICE_CAP_POINTER);
        regions = pointerRegions(w);
        for (const auto& region : regions) {
            auto r = eis_device_new_region(pointer);
            eis_region_set_offset(r, region.x, region.y);
            eis_region_set_size(r, region.width, region.height);
            eis_region_add(r);
            eis_region_unref(r);
        }
        eis_device_add(pointer);
        if (!paused)
            eis_device_resume(pointer);
    }

    void SSession::checkRegionsLater() {
        if (regionCheck)
            return;
        regionCheck = wl_event_loop_add_idle(
            g_pCompositor->m_wlEventLoop,
            [](void* data) {
                auto* self        = static_cast<SSession*>(data);
                self->regionCheck = nullptr; // libwayland removes it after this call
                auto w            = self->window.lock();
                if (self->pointer && w && pointerRegions(w) != self->regions) {
                    const bool dragged = self->activeDrag() || self->dragButton;
                    self->cancelDrag("resized");
                    // The pointer stays as near to its place as the new size lets it, as a motion would leave it: a
                    // locked pointer gets no motion that could bring it back onto the window, and a release has to
                    // find its surface.
                    if (!popupAt(w, self->position)) {
                        const auto size = w->size(Desktop::View::IGeometric::GEOMETRIC_GOAL);
                        self->position  = {std::clamp(self->position.x, 0.0, lastInside(size.x)), std::clamp(self->position.y, 0.0, lastInside(size.y))};
                    }
                    // The sender presses again what it holds on a pointer that kept its buttons, so the new one says so
                    // only while the window has every one of them down: not when a drag had one, when the pointer's
                    // return to the user's window on the connection released them, or when a press or a release is
                    // dropped here on its way. Then they come up, and the sender learns that it lost them.
                    if (dragged || self->senderButtons != self->buttons) {
                        self->clearDevice(self->pointer);
                        self->dragButton = 0;
                        self->makePointer();
                        return;
                    }
                    // As clearDevice, without the release of the buttons and the leave of the pointer.
                    self->drop(self->pointer);
                    if (self->pointer == self->deferred) {
                        self->deferred = nullptr;
                        self->endWineWait();
                    }
                    eis_device_remove(self->pointer);
                    eis_device_unref(self->pointer);
                    self->pointer = nullptr;
                    self->makePointer(true);
                }
            },
            this);
    }

    void SSession::makeKeyboard() {
        auto kb = g_pSeatManager->m_keyboard.lock();
        if (keyboard || !seat || !kb || !kb->m_xkbKeymap)
            return;
        keyboard = eis_seat_new_device(seat);
        eis_device_configure_name(keyboard, "hyprmasq window keyboard");
        eis_device_configure_capability(keyboard, EIS_DEVICE_CAP_KEYBOARD);
        auto km = eis_device_new_keymap(keyboard, EIS_KEYMAP_TYPE_XKB, kb->m_xkbKeymapFD.get(), kb->m_xkbKeymapString.size() + 1);
        if (!km) {
            clearDevice(keyboard);
            return;
        }
        eis_keymap_add(km);
        eis_keymap_unref(km);
        state = xkb_state_new(kb->m_xkbKeymap);
        if (!state) {
            clearDevice(keyboard);
            return;
        }
        eis_device_add(keyboard);
        if (!paused)
            eis_device_resume(keyboard);
    }

    bool SSession::blocked() {
        const auto w = window.lock();
        return w && !force && x11FocusElsewhere(w, xServer());
    }

    bool x11FocusElsewhere(const PHLWINDOW& w, wl_client* x) {
        if (!x)
            return false;
        const auto active = Desktop::focusState()->window();
        if (active == w)
            return false;
        if (active && active->resource() && active->resource()->client() == x)
            return true;
        auto focused = g_pSeatManager->m_state.keyboardFocus.lock();
        return focused && focused->client() == x;
    }

    void SSession::setPaused(bool p) {
        if (paused == p)
            return;
        paused   = p;
        pausedAt = Time::steadyNow();
        for (auto* d : {pointer, keyboard}) {
            if (d)
                p ? eis_device_pause(d) : eis_device_resume(d);
        }
        // What the sender sent before the pause is dropped now, not delivered after it.
        if (p && (late || wineSince)) {
            endWineWait();
            holdUntil = pausedAt;
        }
        // A pause that no focus change ends, after a failed X request, ends through tick().
        if (p)
            wake(deferred || stashed ? 1 : PAUSE_GRACE_MS);
    }

    void SSession::pause(const char* reason) {
        lastPause = reason;
        setPaused(true);
    }

    void SSession::maybeResume() {
        if (!paused || blocked())
            return;
        if (deferred || stashed) {
            wake(1); // tick() drops them first
            return;
        }
        const auto waited = std::chrono::duration_cast<std::chrono::milliseconds>(Time::steadyNow() - pausedAt).count();
        if (waited >= PAUSE_GRACE_MS)
            setPaused(false);
        else
            wake(PAUSE_GRACE_MS - waited);
    }

    void SSession::drop(eis_device* device) {
        std::erase_if(pending, [&](eis_event* e) {
            if (eis_event_get_device(e) != device)
                return false;
            eis_event_unref(e);
            return true;
        });
    }

    void SSession::hold(std::optional<Time::steady_tp> until) {
        if (auto w = window.lock(); w && w->resource())
            wl_client_flush(w->resource()->client());
        holdUntil = until.value_or(Time::steadyNow() + SATELLITE_BATCH);
        lastInput = Time::steadyNow();
        if (content)
            content->lastInput = lastInput;
        wake(TICK_MS);
    }

    bool SSession::leavesSatelliteTooSoon(eis_event* e) {
        auto       w      = window.lock();
        const auto type   = eis_event_get_type(e);
        const bool leaves = (eis_event_get_device(e) == keyboard && (type == EIS_EVENT_DEVICE_STOP_EMULATING || type == EIS_EVENT_DEVICE_CLOSED)) ||
            (type == EIS_EVENT_CLIENT_DISCONNECT && eis_event_get_client(e) == client);
        return leaves && enteredKeyboard && w && !hl::isX11(w) && xServer() && Time::steadyNow() < lastKeys + SATELLITE_BATCH;
    }

    bool SSession::holding() const {
        return deferred || Time::steadyNow() < holdUntil;
    }

    void SSession::resumeHeld() {
        if (Time::steadyNow() < holdUntil)
            return;
        if (auto* d = std::exchange(deferred, nullptr)) {
            // Times of a sender's own making count for no more than the longest wait.
            if (const auto now = eis_now(context); late)
                late = now > lastSent ? std::min<uint64_t>(now - lastSent, std::chrono::microseconds(USER_HOLD_WAIT).count()) : 0;
            deliver(d);
        } else if (deferredKeys) {
            deferredKeys = false;
            if (keyboard)
                deliver(keyboard);
        } else if (restoreDue) {
            restoreDue = false;
            auto s     = wlSeat();
            auto real  = g_pSeatManager->m_state.keyboardFocus.lock();
            if (s && enteredKeyboard && real && real->client() == s->client())
                restoreKeyboard(s, real);
        }
        process();
    }

    namespace {
        // Whether none of the client's keyboards, or pointers, is on a surface any more, while it has some. The session
        // enters them on its window and Hyprland's own focus changes leave them there, see CKeptFocus. Another plugin
        // that drives the same window, or one of the same app, sends them a leave when it lets go, and Hyprland then
        // drops whatever the session sends them, without a word.
        template <typename Resource>
        bool leftBehind(const std::vector<WP<Resource>>& resources) {
            bool any = false;
            for (const auto& resource : resources) {
                if (!resource)
                    continue;
                if (surfaceOf(*resource))
                    return false;
                any = true;
            }
            return any;
        }
    }

    void SSession::enterKeyboard(const SP<CWLSeatResource>& s, const SP<CWLSurfaceResource>& target, bool restore) {
        wl_array held;
        wl_array_init(&held);
        if (!restore && !keys.empty()) {
            auto* dst = static_cast<uint32_t*>(wl_array_add(&held, keys.size() * sizeof(uint32_t)));
            if (dst)
                std::ranges::copy(keys, dst);
        }
        // The user's own focus may be on the window already, and a keyboard that is there needs no enter: apps take one for
        // the window becoming active again and act on it, as LibreOffice Calc's Name Box, which selects its text on every
        // focus, so that each typed character replaced the one before it.
        for (auto& k : s->m_keyboards)
            if (k && !(restore && surfaceOf(*k) == target)) {
                k->sendLeave();
                k->sendEnter(target, &held);
            }
        wl_array_release(&held);
        sent(2);
        enteredKeyboard = target;
        mods(s);
    }

    void SSession::keepKeyboard(const SP<CWLSeatResource>& s) {
        keyboardKept = true;
        keptSeat     = s;
        keysSettled  = Time::steadyNow() + KEYS_SETTLE;
    }

    void SSession::returnKeyboard(bool byUser) {
        if (!std::exchange(keyboardKept, false))
            return;
        const auto s    = keptSeat.lock();
        const auto real = g_pSeatManager->m_state.keyboardFocus.lock();
        keptSeat.reset();
        // Only input to another window of the connection takes the keyboard from the window, not the user's own input
        // to it while it kept the keyboard for its keys to settle.
        if (byUser && Time::steadyNow() < lastCommand + KEYS_SETTLE && real != enteredKeyboard.lock())
            ++interrupted;
        if (s && real && real->client() == s->client())
            restoreKeyboard(s, real);
        else
            enteredKeyboard.reset();
        if (byUser && !keys.empty())
            cut(keyboard, "user_input");
    }

    void SSession::restoreKeyboard(const SP<CWLSeatResource>& s, const SP<CWLSurfaceResource>& real) {
        auto     pressed = g_pInputManager->getKeysFromAllKBs();
        wl_array arr;
        wl_array_init(&arr);
        if (!pressed.empty()) {
            auto* dst = static_cast<uint32_t*>(wl_array_add(&arr, pressed.size() * sizeof(uint32_t)));
            if (dst)
                std::ranges::copy(pressed, dst);
        }
        // A keyboard that never left the user's window stays there, see enterKeyboard, unless the sender holds keys, which
        // the leave lets go of in the app.
        for (auto& k : s->m_keyboards)
            if (k) {
                if (!keys.empty() || surfaceOf(*k) != real) {
                    k->sendLeave();
                    k->sendEnter(real, &arr);
                }
                if (const auto m = userModifiers())
                    k->sendMods(m->depressed, m->latched, m->locked, m->group);
            }
        wl_array_release(&arr);
        sent(2);
        enteredKeyboard.reset();
        selection::restore(s->client());
    }

    void SSession::mods(const SP<CWLSeatResource>& s, bool toSender) {
        // A sender without a keyboard holds no keys.
        if (!state) {
            for (auto& k : s->m_keyboards)
                if (k)
                    k->sendMods(0, 0, 0, 0);
            return;
        }
        const auto dep   = xkb_state_serialize_mods(state, XKB_STATE_MODS_DEPRESSED);
        const auto lat   = xkb_state_serialize_mods(state, XKB_STATE_MODS_LATCHED);
        const auto lock  = xkb_state_serialize_mods(state, XKB_STATE_MODS_LOCKED);
        const auto group = xkb_state_serialize_layout(state, XKB_STATE_LAYOUT_EFFECTIVE);
        for (auto& k : s->m_keyboards)
            if (k)
                k->sendMods(dep, lat, lock, group);
        if (toSender)
            eis_device_keyboard_send_xkb_modifiers(keyboard, dep, lat, lock, group);
    }

    bool SSession::lendModifiers(const SP<CWLSeatResource>& s) {
        if (modifiersLent || enteredKeyboard || !sharesKeyboardFocus())
            return false;
        mods(s, false);
        modifiersLent = true;
        return true;
    }

    void SSession::returnModifiers(const SP<CWLSeatResource>& s) {
        modifiersLent = false;
        const auto m  = userModifiers().value_or(SModifiers{});
        for (auto& k : s->m_keyboards)
            if (k)
                k->sendMods(m.depressed, m.latched, m.locked, m.group);
    }

    void SSession::rememberPress(uint32_t serial, uint32_t button) {
        if (pressSerials.size() >= MAX_PRESS_SERIALS)
            pressSerials.erase(pressSerials.begin());
        pressSerials.push_back({.serial = serial, .button = button});
        if (sentPresses.size() >= MAX_SENT_PRESSES)
            sentPresses.pop_front();
        sentPresses.push_back(serial);
    }

    const char* SSession::userHolds(eis_device* device, const SP<CWLSeatResource>& s) {
        if (device == keyboard) {
            // A keyboard that the window already has sends the user's window nothing.
            const auto real = g_pSeatManager->m_state.keyboardFocus.lock();
            if (enteredKeyboard || !real || real->client() != s->client() ||
                std::ranges::none_of(g_pInputManager->m_keyboards, [](const SP<IKeyboard>& k) { return k && k->m_enabled && k->m_allowed && !keysOf(*k).empty(); }))
                return nullptr;
            return "user_key";
        }
        // The button that is down on a borrowed pointer is the sender's.
        const auto real = g_pSeatManager->m_state.pointerFocus.lock();
        if (borrowedPointer || !real || real->client() != s->client())
            return nullptr;
        for (auto& p : s->m_pointers)
            if (p && surfaceOf(*p) == real && !pressedOf(*p).empty())
                return "user_button";
        return nullptr;
    }

    void SSession::deliver(eis_device* device) {
        // What the frame waits for the X server, over all its round trips.
        x11::CWaitBudget budget;
        auto             w = window.lock();
        auto             s = wlSeat();
        if (!w || !s) {
            drop(device);
            return;
        }
        if (std::ranges::none_of(pending, [device](eis_event* e) { return eis_event_get_device(e) == device; }))
            return;
        // libeis may have queued frames before the sender saw the pause. The sender counts none of them as
        // delivered, so they are dropped.
        if (paused) {
            drop(device);
            return;
        }
        if (blocked()) {
            drop(device);
            pause("x11_focus");
            return;
        }
        if (goesOnAfterCut(device)) {
            drop(device);
            stop(device == keyboard ? keyCut : buttonCut);
            return;
        }
        if (waitsForUser(device, s))
            return;
        const bool isKeyboard = device == keyboard;
        const auto has        = [&](auto predicate) { return std::ranges::any_of(pending, [&](eis_event* e) { return eis_event_get_device(e) == device && predicate(e); }); };
        const bool presses    = !isKeyboard && has([](eis_event* e) { return eis_event_get_type(e) == EIS_EVENT_BUTTON_BUTTON && eis_event_button_get_is_press(e); });
        const bool scrolls = !isKeyboard && has([](eis_event* e) { return eis_event_get_type(e) == EIS_EVENT_SCROLL_DELTA || eis_event_get_type(e) == EIS_EVENT_SCROLL_DISCRETE; });
        const bool turns   = !isKeyboard && has([](eis_event* e) { return eis_event_get_type(e) == EIS_EVENT_POINTER_MOTION; });
        // Wine has one foreground window, so input waits behind another socket's that waits for it.
        if (behindWineWait(s, isKeyboard || presses || turns)) {
            wineSince.reset(); // or two that wait already would wait for each other
            awaitLater(device, Time::steadyNow() + std::chrono::milliseconds(TICK_MS));
            return;
        }
        takeConnection(s);
        // XWayland sends keys to the X focus and pointer events to the topmost X window under the pointer.
        // Clicks, scrolling and relative motion take X focus too, as a real click does: Wine only takes input once X
        // focus has made it the foreground window. If the X server does not respond, the sender learns that input was
        // dropped.
        const bool takesFocus = isKeyboard || presses || scrolls || turns;
        // A press can start a drag, whose request then tells its serial.
        if (presses)
            drag::watchDevices(s->client());
        // What the app copies or selects now is the agent's, and keys and presses, which can paste, as a click on
        // a menu's Paste does, find the agent's selections there, before the enters they bring.
        selection::emulatedInput(s->client(), w, isKeyboard || presses, presses);
        // A drag that ended without the release of its button leaves the release nothing to do.
        if (!isKeyboard && dragButton && !activeDrag()) {
            buttons.erase(std::exchange(dragButton, 0));
        }

        std::optional<x11::SStack> stack;
        if (hl::isX11(w) && ((takesFocus && !x11::focus(w)) || (!isKeyboard && !(stack = x11::raise(w))))) {
            drop(device);
            pause("x11_unresponsive");
            return;
        }
        auto       real    = (isKeyboard ? g_pSeatManager->m_state.keyboardFocus : g_pSeatManager->m_state.pointerFocus).lock();
        const bool restore = real && real->client() == s->client();
        // xwayland-satellite moves X focus once it has handled the whole batch of Wayland events that entered the
        // window, but forwards keys at once. Keys and the return of focus to the user's window each wait for a
        // later batch, or they would reach whichever window had X focus before.
        const bool satellite = isKeyboard && !hl::isX11(w) && real != w->resource() && xServer();
        if (satellite && !enteredKeyboard) {
            enterKeyboard(s, w->resource(), restore);
            deferredKeys = true;
            hold();
            return;
        }
        // A click or look beside the user's window of the same process needs no wait: Windows gives raw input to the process.
        if ((isKeyboard ? real != w->resource() || foregroundLost : (presses || turns) && !sharesKeyboardFocus()) &&
            awaitsWine(device, s, isKeyboard && restore,
                       !isKeyboard || has([](eis_event* e) { return eis_event_get_type(e) == EIS_EVENT_KEYBOARD_KEY && eis_event_keyboard_get_key_is_press(e); })))
            return;
        wineSince.reset();
        if (late || !lateBy.empty())
            forPresses(device, [this](uint32_t code, bool down) {
                if (down && late)
                    lateBy[code] = late;
                else
                    lateBy.erase(code);
            });
        // Pointer input beside the user's window comes with the sender's modifiers, see lendModifiers. The user's come
        // back after the frame, and after the releases that the pointer's return to the user's window sends.
        const bool lent = !isKeyboard && lendModifiers(s);
        // Resource focus is client-local. Restore it before the event loop can dispatch real input.
        SFrame frame{.window = w, .seat = s, .time = Time::millis(Time::steadyNow()), .restore = restore};
        // The serials of the events that the frame sends the window, which a request of the app can name, as for an
        // activation token, see Placement.hpp: not those of the focus that another window of the connection gave back,
        // nor of the modifiers lent to the user's window. Events go out only from the main thread, so no real input
        // comes between.
        const uint32_t sentBefore = wl_display_get_serial(g_pCompositor->m_wlDisplay);
        if (!isKeyboard) {
            syncLock();
            frame.locked = pointerLocked();
        }
        for (auto* e : pending) {
            if (eis_event_get_device(e) != device)
                continue;
            if (isKeyboard)
                deliverKey(frame, e);
            else
                deliverPointer(frame, e);
        }
        drop(device);
        if (!isKeyboard)
            for (auto& p : s->m_pointers)
                if (p)
                    p->sendFrame();
        const uint32_t sentLast = wl_display_get_serial(g_pCompositor->m_wlDisplay);
        if (restore) {
            // Queued frames go to the target first, and the focus goes back once they run out.
            if (isKeyboard && satellite)
                restoreDue = true;
            // Also when the user's focus is on the window itself: giving the keyboard back gives the app the user's
            // clipboard back, which an app that pastes on these keys may read instead of the agent's, as Chromium
            // reads the clipboard after the key. An X11 window keeps it only while keys are held and it is the user's own
            // window: X focus that was moved to another one goes back at once. A Wine window keeps it between typed characters,
            // each of which would otherwise wait for it, see awaitsWine.
            else if (isKeyboard &&
                     (hl::isX11(w) ? real == w->resource() && !keys.empty() :
                                     !keys.empty() || Time::steadyNow() < lastCommand + KEYS_SETTLE || (real != w->resource() && inWine())))
                keepKeyboard(s);
            else if (isKeyboard) {
                keyboardKept = false;
                keptSeat.reset();
                restoreKeyboard(s, real);
            } else if (buttons.empty())
                restorePointer(s, real);
            else if (const auto blocked = user::blocksHolds(w); !blocked)
                borrowedPointer = s;
            else {
                // The press reaches the window as a click, whose release comes with the pointer's leave.
                cancelDrag("shared_focus");
                restorePointer(s, real);
                cut(pointer, *blocked == "disabled" ? "hold_disabled" : "user_input");
            }
        }
        if (lent)
            returnModifiers(s);
        // The user's window on the connection gets the user's clipboard back after a press, which kept the
        // keyboard focus there.
        if (!isKeyboard && presses && sharesKeyboardFocus())
            selection::restore(s->client());
        if (stack)
            x11::lower(*stack);
        // xwayland-satellite moves X focus once it has handled the batch that entered the window, so keys after
        // the click wait for a later batch, as after an enter for keys.
        if (frame.focusedKeyboard && !hl::isX11(w) && xServer())
            hold();
        // X focus goes back at once when the user's keyboard is on the same Wayland client, otherwise once input
        // pauses.
        auto realKeyboard = g_pSeatManager->m_state.keyboardFocus.lock();
        if (takesFocus && realKeyboard && realKeyboard->client() == s->client())
            x11::release(w);
        lastInput          = Time::steadyNow();
        commitsAtInput     = content->commits;
        content->lastInput = lastInput;
        placement::emulatedInput(w, s->client(), frame.trigger, sentBefore, sentLast);
        // Input that comes more often than every TICK_MS, as a drag's motion does, keeps putting tick() off, so
        // the frame callbacks that a hidden window needs to go on, such as Firefox before it starts a drag, go out
        // here too, at most every 16 ms, see CContentWatch::sendFrames.
        if (!awake)
            awake.emplace(w);
        content->sendFrames();
        wake(TICK_MS);
    }

    bool SSession::waitsForUser(eis_device* device, const SP<CWLSeatResource>& s) {
        if (const char* held = userHolds(device, s)) {
            const auto now = Time::steadyNow();
            if (!deferredSince)
                deferredSince = now;
            if (now - *deferredSince < USER_HOLD_WAIT) {
                wineSince.reset();
                deferred = device;
                wake(TICK_MS);
                return true;
            }
            deferredSince.reset();
            drop(device);
            pause(held);
            return true;
        }
        deferredSince.reset();
        return false;
    }

    bool SSession::inWine() {
        if (!wine) {
            const auto s   = wlSeat();
            pid_t      pid = 0;
            if (!s)
                return false;
            wl_client_get_credentials(s->client(), &pid, nullptr, nullptr);
            wine = wine::process(pid);
        }
        return *wine;
    }

    bool SSession::sharesPrefix(wl_client* other) {
        const auto s = wlSeat();
        if (!s || !other || other == s->client() || !inWine())
            return false;
        pid_t mine = 0, theirs = 0;
        wl_client_get_credentials(s->client(), &mine, nullptr, nullptr);
        wl_client_get_credentials(other, &theirs, nullptr, nullptr);
        // A process that started since the last socket opened may be of any prefix.
        return wine::together(mine, theirs) || (!wine::known(theirs) && wine::process(theirs));
    }

    void SSession::awaitLater(eis_device* device, Time::steady_tp until) {
        deferred = device;
        late     = std::max<uint64_t>(late, 1); // measured once the frame goes out, see resumeHeld
        hold(until);
    }

    void SSession::endWineWait() {
        late = 0;
        lateBy.clear();
        wineSince.reset();
    }

    bool SSession::behindWineWait(const SP<CWLSeatResource>& s, bool takesForeground) {
        return std::ranges::any_of(sessions, [&](const auto& entry) {
            auto& other = *entry.second;
            if (&other == this || !other.wineSince || !other.deferred)
                return false;
            const auto seat = other.wlSeat();
            return seat && (seat == s || (takesForeground && sharesPrefix(seat->client())));
        });
    }

    bool SSession::awaitsWine(eis_device* device, const SP<CWLSeatResource>& s, bool restore, bool presses) {
        const auto w = window.lock();
        // Another plugin may have taken the keyboards off the window, and another window of the prefix the foreground, which
        // a release does not take back.
        if (!w || hl::isX11(w) || !inWine() || (enteredKeyboard && !leftBehind(s->m_keyboards) && !(foregroundLost && presses)))
            return false;
        const auto now = Time::steadyNow();
        if (!wineSince)
            wineSince = now;
        // The user's typing in another window of the process takes the keyboard back each time.
        if (now - *wineSince > USER_HOLD_WAIT) {
            drop(device);
            selection::restore(s->client());
            pause("user_input");
            return true;
        }
        // Wine's Wayland thread gives its server each key at once, but only posts the window a message to take the foreground.
        // Until the window's thread has handled it, the server drops keys and raw input or gives them to the window that had
        // it before. Proton 11 gives up the foreground on every leave. Nothing tells when the window has it.
        // The keyboard may be on the window already, also as the user's own, and only an enter brings the foreground back.
        enterKeyboard(s, w->resource(), restore && !foregroundLost);
        foregroundLost = false;
        for (auto& [_, other] : sessions)
            if (other.get() != this && other->sharesPrefix(s->client()))
                other->foregroundLost = true;
        // The user's own key takes the keyboard back to their window first.
        if (restore)
            keepKeyboard(s);
        awaitLater(device, now + WINE_FOREGROUND);
        return true;
    }

    void SSession::forPresses(eis_device* device, const std::function<void(uint32_t, bool)>& visit) {
        for (auto* e : pending) {
            if (eis_event_get_device(e) != device)
                continue;
            if (eis_event_get_type(e) == EIS_EVENT_KEYBOARD_KEY)
                visit(eis_event_keyboard_get_key(e), eis_event_keyboard_get_key_is_press(e));
            else if (eis_event_get_type(e) == EIS_EVENT_BUTTON_BUTTON)
                visit(eis_event_button_get_button(e), eis_event_button_get_is_press(e));
        }
    }

    bool SSession::keepsPace(eis_event* e) {
        const auto sent = eis_event_get_time(e), now = eis_now(context);
        // The sender paused or waited for the frames before this one to go out, which took the delay back.
        if (sent > lastSent + late)
            late = 0;
        // What is held still came down as much later, and comes up as much later.
        if (!lateBy.empty())
            forPresses(eis_event_get_device(e), [this](uint32_t code, bool down) {
                if (const auto it = lateBy.find(code); !down && it != lateBy.end())
                    late = std::max(late, it->second);
            });
        // Times of a sender's own making wait no longer than the first frame did.
        if (const auto due = sent + late; late && now < due && due - now <= late) {
            hold(Time::steadyNow() + std::chrono::microseconds(due - now));
            return true;
        }
        return false;
    }

    void SSession::takeConnection(const SP<CWLSeatResource>& s) {
        for (auto& [_, other] : sessions) {
            if (other.get() != this && other->wlSeat() == s) {
                other->cancelDrag("other_window");
                other->lease.reset();
                other->leave();
                // Its tick() releases its hooks once it is no longer in use.
                other->scheduleIdle();
            }
        }
    }

    void SSession::deliverKey(SFrame& frame, eis_event* e) {
        const auto& w   = frame.window;
        const auto& s   = frame.seat;
        const auto  now = frame.time;
        // Also after another plugin took the keyboards off the window.
        if (enteredKeyboard && leftBehind(s->m_keyboards))
            enteredKeyboard.reset();
        if (!enteredKeyboard)
            enterKeyboard(s, w->resource(), frame.restore);
        uint32_t code = eis_event_keyboard_get_key(e);
        bool     down = eis_event_keyboard_get_key_is_press(e);
        if (down && keys.empty())
            keysSince = Time::steadyNow();
        if (down ? !keys.insert(code).second : !keys.erase(code))
            return;
        if (down && commandKey(state, code))
            lastCommand = Time::steadyNow();
        for (auto& k : s->m_keyboards)
            if (k)
                k->sendKey(now, code, down ? WL_KEYBOARD_KEY_STATE_PRESSED : WL_KEYBOARD_KEY_STATE_RELEASED);
        sent();
        lastKeys = Time::steadyNow();
        xkb_state_update_key(state, code + 8, down ? XKB_KEY_DOWN : XKB_KEY_UP);
        mods(s);
        frame.trigger |=
            down &&
            placement::triggers(
                code, xkb_state_mod_names_are_active(state, XKB_STATE_MODS_EFFECTIVE, XKB_STATE_MATCH_ANY, XKB_MOD_NAME_CTRL, XKB_MOD_NAME_ALT, XKB_MOD_NAME_LOGO, nullptr) > 0);
    }

    void SSession::deliverPointer(SFrame& frame, eis_event* e) {
        const auto& w    = frame.window;
        const auto& s    = frame.seat;
        const auto  type = eis_event_get_type(e);
        // Relative motion moves a pointer that is not locked by as much, as a mouse does.
        Vector2D delta;
        if (type == EIS_EVENT_POINTER_MOTION) {
            delta = {eis_event_pointer_get_dx(e), eis_event_pointer_get_dy(e)};
            if (!std::isfinite(delta.x) || !std::isfinite(delta.y) || delta == Vector2D{})
                return;
        }
        const bool moves = !frame.locked && (type == EIS_EVENT_POINTER_MOTION || type == EIS_EVENT_POINTER_MOTION_ABSOLUTE);
        if (type == EIS_EVENT_POINTER_MOTION_ABSOLUTE && !moves)
            return;
        if (moves) {
            const double x = type == EIS_EVENT_POINTER_MOTION ? position.x + delta.x : eis_event_pointer_get_absolute_x(e);
            const double y = type == EIS_EVENT_POINTER_MOTION ? position.y + delta.y : eis_event_pointer_get_absolute_y(e);
            if (!std::isfinite(x) || !std::isfinite(y))
                return;
            // A point over one of the window's popups reaches the popup, also outside the window. Any
            // other point is clamped to the window, keeping the fractions of its last pixel.
            const auto size = w->size(Desktop::View::IGeometric::GEOMETRIC_GOAL);
            const auto from = position;
            position        = popupAt(w, {x, y}) ? Vector2D{x, y} : Vector2D{std::clamp(x, 0.0, lastInside(size.x)), std::clamp(y, 0.0, lastInside(size.y))};
            pointerAt       = {x, y};
            // Relative motion that would take the pointer off the window's surfaces, as past the edge of a surface
            // that is smaller than its window, leaves it where it is: the app still gets the relative motion there.
            if (Vector2D at; type == EIS_EVENT_POINTER_MOTION && !surfaceAt(w, position, at))
                position = pointerAt = from;
        }
        if (type == EIS_EVENT_BUTTON_BUTTON) {
            const auto button = eis_event_button_get_button(e);
            const bool down   = eis_event_button_get_is_press(e);
            // sendLeave already releases buttons during a same-client switch.
            if (down ? buttons.contains(button) : !buttons.contains(button))
                return;
        }
        // A private drag takes the pointer's motion and the release of its button, which drops, and the
        // window's pointer gets nothing meanwhile.
        if (auto d = activeDrag()) {
            if (moves)
                dragMotion(d, w);
            else if (type == EIS_EVENT_BUTTON_BUTTON && !eis_event_button_get_is_press(e)) {
                const auto button = eis_event_button_get_button(e);
                buttons.erase(button);
                if (button == dragButton) {
                    dragButton = 0;
                    d->drop();
                }
                frame.trigger = true;
            }
            cursor::show(w, position, false);
            return;
        }
        Vector2D local;
        auto     target = surfaceAt(w, position, local);
        // A button that is down keeps the pointer on its surface, so its release arrives there, also when another
        // surface or none is under the pointer now, as after the window shrank under it.
        // The pointer is in it already, so no enter goes out and the point is not needed.
        if (type == EIS_EVENT_BUTTON_BUTTON && !eis_event_button_get_is_press(e))
            if (auto pressed = enteredPointer.lock(); pressed && !leftBehind(s->m_pointers))
                target = pressed;
        if (!target)
            return;
        // A press brings the keyboard focus with it, right before the button, as Hyprland's click to
        // focus does: apps such as LibreOffice act on the focus a click gives, and would otherwise get it
        // only with the first key, after the click. It goes to the window's own surface, where keys go,
        // also for a click into a popup. Not on the connection of the real keyboard focus, whose window
        // would lose it to every click; keys take it there, see keepKeyboard.
        if (type == EIS_EVENT_BUTTON_BUTTON && eis_event_button_get_is_press(e) && !enteredKeyboard && w->resource() && !sharesKeyboardFocus()) {
            enterKeyboard(s, w->resource(), false);
            frame.focusedKeyboard = true;
        }
        // Also after another plugin took the pointers off the window.
        const bool entering = enteredPointer != target || leftBehind(s->m_pointers);
        // Also before the pointer leaves for another surface. The enter then shares its frame with what is no scroll.
        separateScroll(frame, !entering && isScroll(e));
        if (entering) {
            if (enteredPointer)
                leavePointer();
            for (auto& p : s->m_pointers)
                if (p) {
                    p->sendLeave();
                    p->sendEnter(target, local);
                }
            sent(2);
            enteredPointer = target;
            buttons.clear();
            // A lock that the app asked for before takes hold where the pointer entered, before the first motion.
            syncLock();
            frame.locked = pointerLocked();
            separateScroll(frame, isScroll(e));
        }
        if (!isScroll(e)) {
            if (scrollBaseline == s->client())
                scrollBaseline = nullptr;
        } else if ((entering || scrollBaseline != s->client()) && x11::serves(s->client())) {
            for (auto& p : s->m_pointers)
                if (p) {
                    p->sendAxis(frame.time, WL_POINTER_AXIS_VERTICAL_SCROLL, 0);
                    p->sendAxis(frame.time, WL_POINTER_AXIS_HORIZONTAL_SCROLL, 0);
                    p->sendFrame();
                }
            scrollBaseline = s->client();
        }
        if (type == EIS_EVENT_POINTER_MOTION)
            sendRelativeMotion(s->client(), frame.time, delta);
        for (auto& p : s->m_pointers)
            if (p)
                sendPointerEvent(frame, p, e, target, local);
        if (type == EIS_EVENT_SCROLL_DELTA) {
            smoothScrollBefore = smoothScrollAt;
            smoothScrollAt     = frame.time;
        } else
            smoothScrollBefore = smoothScrollAt = type == EIS_EVENT_SCROLL_STOP && smoothScrollAt - smoothScrollBefore > FLICK_MS ? 0 : smoothScrollAt;
        sent(1,
             type == EIS_EVENT_POINTER_MOTION || type == EIS_EVENT_POINTER_MOTION_ABSOLUTE ? eHeldBack::MOTION :
                 type == EIS_EVENT_SCROLL_DELTA || type == EIS_EVENT_SCROLL_STOP           ? eHeldBack::SCROLL :
                                                                                             eHeldBack::NONE);
        // A locked pointer shows no cursor.
        if (!frame.locked)
            cursor::show(w, position, type == EIS_EVENT_BUTTON_BUTTON && eis_event_button_get_is_press(e));
        if (type == EIS_EVENT_BUTTON_BUTTON) {
            frame.trigger = true;
            if (eis_event_button_get_is_press(e)) {
                if (buttons.empty())
                    buttonsSince = Time::steadyNow();
                buttons.insert(eis_event_button_get_button(e));
            } else {
                buttons.erase(eis_event_button_get_button(e));
                std::erase_if(pressSerials, [&](const SPress& p) { return p.button == eis_event_button_get_button(e); });
            }
        }
    }

    void SSession::separateScroll(SFrame& frame, bool scrolls) {
        if (frame.scrolls.value_or(scrolls) != scrolls)
            for (auto& p : frame.seat->m_pointers)
                if (p)
                    p->sendFrame();
        frame.scrolls = scrolls;
    }

    void SSession::sendPointerEvent(const SFrame& frame, const WP<CWLPointerResource>& p, eis_event* e, const SP<CWLSurfaceResource>& target, const Vector2D& local) {
        const auto& s    = frame.seat;
        const auto  now  = frame.time;
        const auto  type = eis_event_get_type(e);
        switch (type) {
            case EIS_EVENT_POINTER_MOTION:
                if (!frame.locked)
                    p->sendMotion(now, local);
                break;
            case EIS_EVENT_POINTER_MOTION_ABSOLUTE:
                if (!frame.locked)
                    p->sendMotion(now, local);
                break;
            case EIS_EVENT_BUTTON_BUTTON: {
                auto       button = eis_event_button_get_button(e);
                bool       down   = eis_event_button_get_is_press(e);
                const auto last   = wl_display_get_serial(g_pCompositor->m_wlDisplay);
                p->sendButton(now, button, down ? WL_POINTER_BUTTON_STATE_PRESSED : WL_POINTER_BUTTON_STATE_RELEASED);
                if (down) {
                    // The press's serial, which Hyprland takes as the next one when it sends the press.
                    if (const auto serial = wl_display_get_serial(g_pCompositor->m_wlDisplay); serial != last)
                        rememberPress(serial, button);
                    g_pSeatManager->clearPointerButtonSerials(s, target, button);
                }
                break;
            }
            case EIS_EVENT_SCROLL_DELTA:
            case EIS_EVENT_SCROLL_DISCRETE: sendScroll(p, e, now); break;
            // A smooth scroll without another in the FLICK_MS before it has no speed, so its stop comes with its time.
            // GTK 3 and 4 let the page glide on at the distance over the time from the first of them, unless that is 0: a
            // scroll whose stop comes a millisecond later would fly off. In a window that keeps the pointer, GDK 4 mostly
            // merges the two, but not across the pointer's leave on a connection with the user's pointer.
            case EIS_EVENT_SCROLL_STOP: sendScroll(p, e, smoothScrollAt - smoothScrollBefore > FLICK_MS ? smoothScrollAt : now); break;
            default: break;
        }
    }

    void SSession::restorePointer(const SP<CWLSeatResource>& s, const SP<CWLSurfaceResource>& real) {
        auto       surf    = Desktop::View::CWLSurface::fromResource(real);
        auto       box     = surf ? surf->getSurfaceBoxGlobal() : std::nullopt;
        auto       realWin = surf ? Desktop::View::CWindow::fromView(surf->view()) : nullptr;
        const auto scale   = realWin && hl::isX11(realWin) ? hl::x11SurfaceScale(realWin) : 1.0;
        const auto local   = (g_pInputManager->getMouseCoordsInternal() - (box ? box->pos() : Vector2D{})) * scale;
        leavePointer();
        for (auto& p : s->m_pointers)
            if (p) {
                p->sendEnter(real, local);
                p->sendFrame();
            }
        sent();
        if (scrollBaseline == s->client())
            scrollBaseline = nullptr;
        enteredPointer.reset();
        borrowedPointer.reset();
        buttons.clear();
        selection::restore(s->client());
    }

    int SSession::tick() {
        auto w = window.lock();
        if (!w)
            return 0;
        // First, so that a pause drops what the sender sent before it.
        resumeHeld();
        maybeResume();
        syncLock();
        checkHolds(w);
        const auto now = Time::steadyNow();
        // While the sender holds keys, only the user's input or the sender's going away ends it.
        if (keyboardKept && keys.empty() && now >= keysSettled)
            returnKeyboard(false);
        const auto held = leaseState();
        if (!held)
            lease.reset();
        const bool recent = std::chrono::duration_cast<std::chrono::milliseconds>(now - lastInput).count() < IDLE_MS;
        const bool idle   = !recent && !held && keys.empty() && buttons.empty();
        // An X11 app's open menu keeps the X focus, until it closes.
        const bool menu = idle && hl::isX11(w) && x11::keepsFocus(w);
        if (idle) {
            leave();
            if (!menu)
                releaseX();
        }
        // When a send to a sender fails, as it does once the sender has exited, libeis closes the connection
        // without a disconnect event, and what the sender held stays pressed. A failed ping it does report, so a
        // sender that has sent nothing for a second gets one every second.
        if (client && !recent && now - lastPing >= std::chrono::milliseconds(PING_INTERVAL_MS)) {
            lastPing = now;
            if (auto* ping = eis_client_new_ping(client)) {
                eis_ping(ping);
                eis_ping_unref(ping);
            }
        }
        // Hidden windows do not get compositor frame callbacks, and Hyprland tells them that they are suspended, which
        // stops some apps from drawing at all. For a second after input, and while a sender has its devices, which it
        // keeps while it pauses between inputs and closes when it exits, also when libeis does not report the
        // disconnect, they get frame callbacks and are not suspended.
        if (recent || (client && (pointer || keyboard))) {
            if (!awake)
                awake.emplace(w);
            content->sendFrames();
            wake(TICK_MS);
            return 0;
        }
        awake.reset();
        if (held || client || menu) {
            // A lease keeps the emulated focus until it ends, and a sender gets its pings.
            int delay = held ? std::max(1, held->remainingMs) : menu ? MENU_CHECK_MS : PING_INTERVAL_MS;
            // An app can ask for its lock long after the input that made it, as a page does once it has loaded.
            if (held && !enteredPointer.expired())
                delay = std::min(delay, LOCK_CHECK_MS);
            wake(client ? std::min(delay, PING_INTERVAL_MS) : delay);
        }
        // What the socket held has gone back.
        if (!inUse()) {
            x11Hooks.reset();
            inputHooks.reset();
        }
        return 0;
    }

    std::optional<SError> SSession::claimHooks() {
        std::optional<CHookClaim> input, x11;
        if (!inputHooks) {
            auto claim = hooks::input.claim();
            if (!claim)
                return claim.error();
            input = std::move(*claim);
        } else if (auto error = hooks::input.restore())
            return error;
        if (!x11Hooks && xServer()) {
            auto claim = hooks::x11Input.claim();
            if (!claim)
                return claim.error();
            x11 = std::move(*claim);
        } else if (x11Hooks) {
            if (auto error = hooks::x11Input.restore())
                return error;
        }
        if (input)
            inputHooks = std::move(input);
        if (x11)
            x11Hooks = std::move(x11);
        return std::nullopt;
    }

    bool SSession::inUse() {
        const auto w = window.lock();
        return client || leased() || keyboardKept || enteredKeyboard || enteredPointer || !keys.empty() || !buttons.empty() || activeDrag() ||
            Time::steadyNow() - lastInput < std::chrono::milliseconds(IDLE_MS) || (w && x11::holdsFocus(w));
    }

    void SSession::refuse(eis_client* sender, const SError& why) {
        hl::log(Log::WARN, "refusing the sender of {}: {}", path, why.message);
        eis_client_connect(sender);
        if (auto* s = eis_client_new_seat(sender, std::format("hyprmasq refused {}: {}", codeName(why.code), why.message).c_str())) {
            eis_seat_add(s);
            eis_seat_unref(s);
        }
        eis_client_disconnect(sender);
    }

    int SSession::poll() {
        eis_dispatch(context);
        process();
        return 0;
    }

    void SSession::answerPings() {
        eis_dispatch(context);
        if (stashed)
            eis_event_unref(std::exchange(stashed, nullptr));
        bool removed       = false;
        auto removeDevices = [&] {
            if (std::exchange(removed, true))
                return;
            clearDevice(pointer);
            clearDevice(keyboard);
        };
        if (!pending.empty())
            removeDevices();
        while (auto* e = eis_get_event(context)) {
            if (carriesInput(e) && (eis_event_get_device(e) == pointer || eis_event_get_device(e) == keyboard))
                removeDevices();
            eis_event_unref(e);
        }
    }

    void SSession::process() {
        while (!holding()) {
            auto* e = stashed ? std::exchange(stashed, nullptr) : eis_get_event(context);
            if (!e) {
                if (restoreDue)
                    hold(lastKeys + SATELLITE_BATCH);
                break;
            }
            if (leavesSatelliteTooSoon(e)) {
                stashed = e;
                hold(lastKeys + SATELLITE_BATCH);
                break;
            }
            auto d = eis_event_get_device(e);
            if (eis_event_get_type(e) == EIS_EVENT_FRAME && (d == pointer || d == keyboard)) {
                if (keepsPace(e)) {
                    stashed = e;
                    break;
                }
                lastSent = eis_event_get_time(e);
            }
            switch (eis_event_get_type(e)) {
                case EIS_EVENT_CLIENT_CONNECT: {
                    auto c = eis_event_get_client(e);
                    if (!eis_client_is_sender(c)) {
                        eis_client_disconnect(c);
                        break;
                    }
                    // Before anything of the sender's can arrive, so that a refused one leaves nothing behind.
                    if (const auto refused = claimHooks()) {
                        refuse(c, *refused);
                        break;
                    }
                    // libeis can report a new sender before the exit of the previous one, so the newest one wins.
                    if (auto* previous = client) {
                        clearClient();
                        eis_client_disconnect(previous);
                    }
                    client = c;
                    eis_client_connect(c);
                    seat = eis_client_new_seat(c, "hyprmasq window");
                    for (auto cap : {EIS_DEVICE_CAP_POINTER, EIS_DEVICE_CAP_POINTER_ABSOLUTE, EIS_DEVICE_CAP_BUTTON, EIS_DEVICE_CAP_SCROLL, EIS_DEVICE_CAP_KEYBOARD})
                        eis_seat_configure_capability(seat, cap);
                    eis_seat_add(seat);
                    break;
                }
                case EIS_EVENT_CLIENT_DISCONNECT:
                    if (eis_event_get_client(e) == client)
                        clearClient();
                    break;
                case EIS_EVENT_SEAT_BIND:
                    // A sender that binds the relative pointer gets it on the pointer device, and one that binds it later
                    // gets a new device.
                    if (const bool binds = eis_event_seat_has_capability(e, EIS_DEVICE_CAP_POINTER); binds != relative) {
                        relative = binds;
                        clearDevice(pointer);
                    }
                    if (eis_event_seat_has_capability(e, EIS_DEVICE_CAP_POINTER_ABSOLUTE) && eis_event_seat_has_capability(e, EIS_DEVICE_CAP_BUTTON) &&
                        eis_event_seat_has_capability(e, EIS_DEVICE_CAP_SCROLL))
                        makePointer();
                    else
                        clearDevice(pointer);
                    if (eis_event_seat_has_capability(e, EIS_DEVICE_CAP_KEYBOARD))
                        makeKeyboard();
                    else
                        clearDevice(keyboard);
                    // A sender that has its devices keeps a hidden window drawing, see tick(), also before its first input.
                    if (pointer || keyboard)
                        scheduleIdle();
                    break;
                case EIS_EVENT_DEVICE_CLOSED:
                    if (d == pointer)
                        clearDevice(pointer);
                    if (d == keyboard)
                        clearDevice(keyboard);
                    break;
                case EIS_EVENT_POINTER_MOTION:
                case EIS_EVENT_POINTER_MOTION_ABSOLUTE:
                case EIS_EVENT_BUTTON_BUTTON:
                case EIS_EVENT_SCROLL_DELTA:
                case EIS_EVENT_SCROLL_DISCRETE:
                case EIS_EVENT_SCROLL_STOP:
                case EIS_EVENT_KEYBOARD_KEY:
                    if (d != pointer && d != keyboard)
                        break;
                    if (eis_event_get_type(e) == EIS_EVENT_BUTTON_BUTTON) {
                        if (eis_event_button_get_is_press(e))
                            senderButtons.insert(eis_event_button_get_button(e));
                        else
                            senderButtons.erase(eis_event_button_get_button(e));
                    }
                    if (pending.size() < MAX_PENDING)
                        pending.push_back(eis_event_ref(e));
                    else if (client)
                        eis_client_disconnect(client);
                    break;
                case EIS_EVENT_FRAME:
                    if (d == pointer || d == keyboard)
                        deliver(d);
                    break;
                case EIS_EVENT_DEVICE_START_EMULATING:
                    if (d == keyboard)
                        keyboardEmulating = true;
                    break;
                case EIS_EVENT_DEVICE_STOP_EMULATING:
                    if (d == pointer || d == keyboard) {
                        if (d == keyboard)
                            releaseKeyboard();
                        if (d == pointer)
                            releasePointer();
                        if (d == keyboard)
                            keyboardEmulating = false;
                        // The keyboard focus that a click gave ends with a sender whose keyboard is not emulating.
                        if (d == pointer && !keyboardEmulating)
                            releaseKeyboard();
                        drop(d);
                        scheduleIdle();
                    }
                    break;
                default: break;
            }
            eis_event_unref(e);
        }
    }
}
