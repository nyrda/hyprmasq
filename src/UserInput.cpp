#include "UserInput.hpp"
#include "Hyprland.hpp"
#include "PrivateAccess.hpp"
#include "Windows.hpp"
#include "SeatState.hpp"
#include <hyprland/src/config/values/types/IntValue.hpp>
#include <hyprland/src/devices/IKeyboard.hpp>
#include <hyprland/src/event/EventBus.hpp>
#include <hyprland/src/helpers/time/Time.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/input/InputManager.hpp>
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#include <hyprland/src/managers/input/InputManager.hpp>
#endif
#include <hyprland/src/plugins/PluginAPI.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
#include <hyprland/src/protocols/core/DataDevice.hpp>
#include <hyprland/src/protocols/core/Seat.hpp>
#include <algorithm>
#include <chrono>
#include <stdexcept>
#include <vector>

namespace hyprmasq::user {
    namespace {
        SP<Config::Values::CIntValue>    idleMs;
        std::vector<CHyprSignalListener> listeners;
        Handler                          handle = nullptr;
        // The user's last input from a keyboard, from anything that points, and from a touchscreen. None is known before the
        // load, so that counts as input.
        Time::steady_tp lastKey, lastPoint, lastTouch;
        Vector2D        lastPosition;

        void pointed(eInput input) {
            lastPoint = Time::steadyNow();
            if (const auto focused = hl::seatState().pointerFocus.lock())
                handle(focused->client(), input);
        }
    }

    void init(void* plugin, Handler handler) {
        idleMs = makeShared<Config::Values::CIntValue>("plugin:hyprmasq:hold_after_idle",
                                                       "milliseconds you leave a window alone before emulated input may hold a button or key in it, -1 for never", 500,
                                                       Config::Values::SIntValueOptions{.min = -1, .max = 60 * 60 * 1000});
        if (!HyprlandAPI::addConfigValueV2(plugin, idleMs))
            throw std::runtime_error("hyprmasq: cannot register config values");
        handle  = handler;
        lastKey = lastPoint = lastTouch = Time::steadyNow();
        lastPosition                    = hl::input()->getMouseCoordsInternal().floor();
        auto& input                     = Event::bus()->m_events.input;
        listeners.push_back(input.keyboard.key.listen([](const IKeyboard::SKeyEvent&, Event::SCallbackInfo&) {
            lastKey = Time::steadyNow();
            if (const auto seat = hl::seatState().keyboardFocusResource.lock())
                handle(seat->client(), eInput::KEY);
        }));
        // Hyprland also emits this without a motion of the user's, as when a window or a popup opens or closes, to find what
        // is under the pointer now, and with the point of a touch, which leaves the pointer where it is.
        listeners.push_back(input.mouse.move.listen([](Vector2D, Event::SCallbackInfo&) {
            const auto position = hl::input()->getMouseCoordsInternal().floor();
            if (position == lastPosition)
                return;
            lastPosition = position;
            pointed(eInput::MOTION);
        }));
        listeners.push_back(input.mouse.button.listen([](const IPointer::SButtonEvent&, Event::SCallbackInfo&) { pointed(eInput::BUTTON); }));
        listeners.push_back(input.mouse.axis.listen([](const IPointer::SAxisEvent&, Event::SCallbackInfo&) { pointed(eInput::SCROLL); }));
        listeners.push_back(input.tablet.axis.listen([](const CTablet::SAxisEvent&, Event::SCallbackInfo&) { pointed(eInput::MOTION); }));
        listeners.push_back(input.tablet.tip.listen([](const CTablet::STipEvent&, Event::SCallbackInfo&) { pointed(eInput::BUTTON); }));
        listeners.push_back(input.tablet.button.listen([](const CTablet::SButtonEvent&, Event::SCallbackInfo&) { pointed(eInput::BUTTON); }));
        listeners.push_back(input.touch.down.listen([](const ITouch::SDownEvent&, Event::SCallbackInfo&) { lastTouch = Time::steadyNow(); }));
        listeners.push_back(input.touch.motion.listen([](const ITouch::SMotionEvent&, Event::SCallbackInfo&) { lastTouch = Time::steadyNow(); }));
        listeners.push_back(input.touch.up.listen([](const ITouch::SUpEvent&, Event::SCallbackInfo&) { lastTouch = Time::steadyNow(); }));
        // A touchpad's gestures, which an app under the pointer can get.
        auto& gesture = Event::bus()->m_events.gesture;
        listeners.push_back(gesture.swipe.begin.listen([](const IPointer::SSwipeBeginEvent&, Event::SCallbackInfo&) { pointed(eInput::MOTION); }));
        listeners.push_back(gesture.swipe.update.listen([](const IPointer::SSwipeUpdateEvent&, Event::SCallbackInfo&) { pointed(eInput::MOTION); }));
        listeners.push_back(gesture.pinch.begin.listen([](const IPointer::SPinchBeginEvent&, Event::SCallbackInfo&) { pointed(eInput::MOTION); }));
        listeners.push_back(gesture.pinch.update.listen([](const IPointer::SPinchUpdateEvent&, Event::SCallbackInfo&) { pointed(eInput::MOTION); }));
    }

    void shutdown() {
        listeners.clear();
        idleMs.reset();
    }

    std::optional<std::string_view> blocksHolds(const PHLWINDOW& window) {
        const bool keyboard = sharesConnection(window, hl::seatState().keyboardFocus), pointer = sharesConnection(window, hl::seatState().pointerFocus);
        if (!keyboard && !pointer)
            return std::nullopt;
        const bool touch = sharesConnection(window, hl::seatState().touchFocus);
        const auto idle  = idleMs->value();
        if (idle < 0)
            return "disabled";
        // Also in the user's own drag-and-drop, which has no pointer focus.
        if ((pointer && hl::input()->hasHeldButtons()) || (PROTO::data && PROTO::data->dndActive()))
            return "user_button";
        if (keyboard && std::ranges::any_of(hl::input()->m_keyboards, [](const SP<IKeyboard>& k) { return k && k->m_enabled && k->m_allowed && !keysOf(*k).empty(); }))
            return "user_key";
        const auto since = Time::steadyNow() - std::chrono::milliseconds(idle);
        if ((keyboard && lastKey > since) || (pointer && lastPoint > since) || (touch && lastTouch > since))
            return "user_input";
        return std::nullopt;
    }
}
