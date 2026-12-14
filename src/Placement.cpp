#include "Placement.hpp"
#include "Activation.hpp"
#include "Hooks.hpp"
#include "Hyprland.hpp"
#include "Launch.hpp"
#include "PrivateAccess.hpp"
#include "Process.hpp"
#include "X11.hpp"

#include <hyprland/src/Compositor.hpp>
#include <hyprland/src/config/values/types/BoolValue.hpp>
#include <hyprland/src/desktop/rule/windowRule/WindowRuleApplicator.hpp>
#include <hyprland/src/desktop/state/WindowState.hpp>
#include <hyprland/src/devices/IKeyboard.hpp>
#include <hyprland/src/event/EventBus.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/input/InputManager.hpp>
#include <hyprland/src/input/TextInput.hpp>
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#include <hyprland/src/managers/input/InputManager.hpp>
#include <hyprland/src/managers/input/TextInput.hpp>
#endif
#include <hyprland/src/plugins/PluginAPI.hpp>
#include <hyprland/src/protocols/InputMethodV2.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>

#include <linux/input-event-codes.h>
#include <xkbcommon/xkbcommon-names.h>
#include <xkbcommon/xkbcommon.h>

#include <algorithm>
#include <chrono>
#include <ranges>
#include <span>
#include <stdexcept>
#include <utility>
#include <vector>

namespace hyprmasq::placement {
    namespace {
        // How long after emulated input a new window of the same app without a parent counts as opened by it.
        constexpr auto RECENT = std::chrono::seconds(5);
        // How soon after the user lets go of a key that typed text Enter to the same surface still types a line break: a
        // pause within typing, shorter than the 2 s from which writing research counts a pause.
        constexpr auto LINE = std::chrono::seconds(2);
        // How long after the agent's input another app that an app started for it, with the activation token of that
        // input, can open its window: as long as a browser can take to start cold.
        constexpr auto STARTED = std::chrono::seconds(30);
        // The most frames of emulated input whose serials the plugin keeps, and the most tokens.
        constexpr size_t MAX_SENT   = 256;
        constexpr size_t MAX_TOKENS = 64;

        // An app as input reaches it: its Wayland connection and process, and for a window of Hyprland's XWayland, which
        // serves every X11 app on one connection, the process of the X11 window. The process tells the connection from a
        // later one at the same address, once the first has gone, which a closed window's record can outlive. A process
        // on Wayland connections of its own is one app on all of them: Electron draws its windows on one and opens GTK's
        // file chooser on another. For those, when the process started tells it from a later process with its pid, which
        // the record can outlive too. An X server's connection has none, since one process serves many apps there.
        struct SApp {
            wl_client*                        client  = nullptr;
            pid_t                             pid     = 0;
            std::optional<unsigned long long> started = {};
            bool operator==(const SApp&) const        = default;
        };

        // The same process, by when it started where both are on connections of their own, and otherwise on the same
        // connection.
        bool sameApp(const SApp& a, const SApp& b) {
            return a.pid == b.pid && (a.started && b.started ? a.started == b.started : a.client == b.client);
        }

        // A window the agent works in: one that got emulated input, or that the plugin placed. What the last emulated
        // input reached is kept for RECENT after the window closes: a dialog that input closes can make its app open
        // another window right after, such as a progress window after Send.
        struct SDriven {
            PHLWINDOWREF                   window;
            std::optional<Time::steady_tp> input   = {}; // the last emulated input
            std::optional<Time::steady_tp> trigger = {}; // the last emulated input that can open a window, see triggers
            Time::steady_tp                agent   = {}; // the last emulated input, or when the plugin placed it
            std::optional<Time::steady_tp> user    = {}; // the last real input since it is on the list
            // Of the window when the last emulated input reached it.
            std::optional<SApp> app       = {};
            std::string         address   = {};
            PHLWORKSPACEREF     workspace = {};
            PHLWINDOWREF        parent    = {};
        };

        struct SOpened {
            PHLWINDOWREF window;
            SSource      source;
        };

        // A frame of emulated input, for RECENT: the serials of the events that it sent the app on a client, after
        // before up to last, and the window it reached, as SDriven keeps it.
        struct SSent {
            wl_client*      client = nullptr;
            uint32_t        before = 0, last = 0;
            Time::steady_tp at;
            PHLWINDOWREF    window;
            std::string     address;
            PHLWORKSPACEREF workspace;
            PHLWINDOWREF    parent;

            bool sent(uint32_t serial) const {
                return serial - before - 1 < last - before; // also when the serials wrap around
            }
        };

        // An activation token that an app the agent works in asked for in answer to emulated input, for STARTED, and the
        // window that it opened: the first window that presented it, see Activation.hpp. user is when the user's own
        // input last reached the window that got the agent's, kept also once that window has closed, and counts only up
        // to the moment whose input decides, as the rest of the input does.
        struct SToken {
            std::string                    token;
            SSent                          input;
            std::optional<Time::steady_tp> user   = {};
            bool                           taken  = false;
            PHLWINDOWREF                   opened = {};

            bool opens(const PHLWINDOW& w, Time::steady_tp at) const {
                return at >= input.at && at - input.at < STARTED && (!taken || opened.lock() == w);
            }
        };

        // A token that a Wayland app presented for a surface with an activate, for STARTED.
        struct SPresented {
            WP<CWLSurfaceResource> surface;
            std::string            token;
            Time::steady_tp        at;
        };

        // The windows the agent works in and the user's last input to each app that can open a window, at one moment.
        struct SInputs {
            Time::steady_tp                                   at;
            std::span<const SDriven>                          driven;
            std::span<const std::pair<SApp, Time::steady_tp>> userInput;
        };

        // What a Wayland window's first commit found, for the decision when it maps: the app had created the window by
        // then, so no later input opened it.
        struct SCreated {
            PHLWINDOWREF                                  window;
            Time::steady_tp                               at;
            std::vector<SDriven>                          driven;
            std::vector<std::pair<SApp, Time::steady_tp>> userInput;
        };

        // The surface that the user's last key press typed text into, and when.
        WP<CWLSurfaceResource>         typedInto;
        Time::steady_tp                typedAt;
        SP<Config::Values::CBoolValue> enabled;
        std::vector<SDriven>           driven;
        // The last real input to each app that can open a window, see triggers, of the last RECENT.
        std::vector<std::pair<SApp, Time::steady_tp>> userInput;
        std::vector<SOpened>                          opened;
        std::vector<SCreated>                         created;
        std::vector<SSent>                            sent;
        std::vector<SToken>                           tokens;
        std::vector<SPresented>                       presentations;
        // The hooked function, see SPinned at the end of this file.
        using ReadStaticRules                             = bool (Desktop::Rule::CWindowRuleApplicator::*)(bool);
        HookFn<ReadStaticRules>   originalReadStaticRules = nullptr;
        std::optional<CHookClaim> installed;
        CHyprSignalListener       key, button, touch, tip;
        wl_event_source*          afterRefocus = nullptr;

        void prune() {
            const auto now = Time::steadyNow();
            std::erase_if(driven, [&](const SDriven& d) { return d.window.expired() && (!d.input || now - *d.input >= RECENT); });
            std::erase_if(opened, [](const SOpened& o) { return o.window.expired(); });
            std::erase_if(created, [](const SCreated& c) { return c.window.expired(); });
            std::erase_if(sent, [&](const SSent& s) { return now - s.at >= RECENT; });
            // A window that presented its token in time may map later, and decides by its first commit then.
            std::erase_if(presentations, [&](const SPresented& p) { return p.surface.expired() || now - p.at >= STARTED; });
            std::erase_if(tokens, [&](const SToken& t) {
                return now - t.input.at >= STARTED && std::ranges::none_of(presentations, [&](const SPresented& p) { return p.token == t.token; });
            });
        }

        const SDriven* find(std::span<const SDriven> list, const PHLWINDOW& window) {
            const auto it = std::ranges::find_if(list, [&](const SDriven& d) { return d.window.lock() == window; });
            return it == list.end() ? nullptr : &*it;
        }

        SDriven* find(const PHLWINDOW& window) {
            const auto it = std::ranges::find_if(driven, [&](const SDriven& d) { return d.window.lock() == window; });
            return it == driven.end() ? nullptr : &*it;
        }

        // When the process of a connection of its own started, or none for an X server's connection, from known when
        // it is for the same connection and process.
        std::optional<unsigned long long> startedOf(const SApp& app, const std::optional<SApp>& known = std::nullopt) {
            if (known && known->client == app.client && known->pid == app.pid)
                return known->started;
            if (app.pid <= 0 || x11::serves(app.client))
                return std::nullopt;
            return process::started(app.pid);
        }

        std::optional<SApp> appOf(const PHLWINDOW& w, const std::optional<SApp>& known = std::nullopt) {
            const auto surface = w->resource();
            if (!surface)
                return std::nullopt;
            SApp app{.client = surface->client(), .pid = hl::pid(w)};
            if (hl::isX11(w) && app.pid <= 0)
                return std::nullopt;
            app.started = startedOf(app, known);
            return app;
        }

        // Real input: a key, button, touch or tablet tip that Hyprland handles, to the surface with the keyboard or
        // pointer focus. Emulated input goes to the window's seat resources directly and never passes here. Any input
        // counts for a window the agent works in that it reaches; only a trigger counts for the app, and ends the typing
        // that a line break follows.
        void realInput(const SP<CWLSurfaceResource>& surface, bool trigger) {
            if (trigger)
                typedInto.reset();
            // The user's input counts against the agent's that came before it. With no window the agent works in, any
            // input of the agent's comes later, so there is nothing to note.
            if (!surface || driven.empty())
                return;
            const auto now = Time::steadyNow();
            SApp       app{.client = surface->client()};
            wl_client_get_credentials(app.client, &app.pid, nullptr, nullptr);
            for (const auto& w : Desktop::windowState()->windows()) {
                if (w && hl::isX11(w) && hl::mapped(w) && w->resource() == surface) {
                    app.pid = hl::pid(w);
                    break;
                }
            }
            if (trigger)
                app.started = startedOf(app);
            std::erase_if(userInput, [&](const auto& entry) { return (trigger && entry.first == app) || now - entry.second >= RECENT; });
            if (trigger)
                userInput.emplace_back(app, now);
            for (auto& d : driven) {
                const auto w = d.window.lock();
                if (!w || !w->resource() || w->resource()->client() != app.client)
                    continue;
                bool reaches = false;
                forEachSurface(w, [&](SP<CWLSurfaceResource> s) { reaches |= s == surface; });
                if (!reaches)
                    continue;
                d.user = now;
                // The first, so that later input does not move it past the moment whose input decides.
                for (auto& t : tokens)
                    if (t.input.window.lock() == w && !t.user)
                        t.user = now;
            }
        }

        // Hyprland focuses the window under a touch or a tablet tip only after the event, so the input counts for the
        // keyboard focus once Hyprland has handled it.
        void realInputAfterRefocus() {
            if (afterRefocus)
                return;
            afterRefocus = wl_event_loop_add_idle(
                hl::compositor()->m_wlEventLoop,
                [](void*) {
                    afterRefocus = nullptr; // libwayland removes it after this call
                    realInput(hl::seat()->m_state.keyboardFocus.lock(), true);
                },
                nullptr);
        }

        // Modifiers alone.
        bool modifier(uint32_t keycode) {
            switch (keycode) {
                case KEY_LEFTCTRL:
                case KEY_RIGHTCTRL:
                case KEY_LEFTSHIFT:
                case KEY_RIGHTSHIFT:
                case KEY_LEFTALT:
                case KEY_RIGHTALT:
                case KEY_LEFTMETA:
                case KEY_RIGHTMETA:
                case KEY_CAPSLOCK:
                case KEY_NUMLOCK: return true;
                default: return false;
            }
        }

        // Keys that type or edit text, or move in it.
        bool editing(uint32_t keycode) {
            return (keycode >= KEY_ESC && keycode <= KEY_RIGHTBRACE) || (keycode >= KEY_A && keycode <= KEY_GRAVE) || (keycode >= KEY_BACKSLASH && keycode <= KEY_SLASH) ||
                keycode == KEY_KPASTERISK || keycode == KEY_SPACE || (keycode >= KEY_KP7 && keycode <= KEY_KPDOT) || keycode == KEY_102ND || keycode == KEY_KPSLASH ||
                (keycode >= KEY_HOME && keycode <= KEY_DELETE) || keycode == KEY_KPEQUAL || keycode == KEY_RO || keycode == KEY_YEN || keycode == KEY_KPCOMMA ||
                keycode == KEY_KPJPCOMMA;
        }

        // Whether Num Lock is on, by the LED of the keyboard that has the key down, which each keyboard records before
        // Hyprland emits the key, or else of the seat's keyboard.
        bool numLock(uint32_t keycode) {
            SP<IKeyboard> keyboard;
            for (const auto& k : hl::input()->m_keyboards) {
                if (k && k->getPressed(keycode)) {
                    keyboard = k;
                    break;
                }
            }
            if (!keyboard)
                keyboard = hl::seat()->m_keyboard.lock();
            return keyboard && keyboard->m_xkbState && xkb_state_led_name_is_active(keyboard->m_xkbState, XKB_LED_NAME_NUM) > 0;
        }

        // Keys that type a character or delete one: of the editing keys, all but Escape, Tab and those that move, and the
        // keypad's digits and point only while Num Lock is on, since they move otherwise.
        bool typesText(uint32_t keycode) {
            const bool keypad = keycode >= KEY_KP7 && keycode <= KEY_KPDOT && keycode != KEY_KPMINUS && keycode != KEY_KPPLUS;
            return editing(keycode) && keycode != KEY_ESC && keycode != KEY_TAB && !(keycode >= KEY_HOME && keycode <= KEY_INSERT) && (!keypad || numLock(keycode));
        }

        // Whether the app got the press of a key that is being released: Hyprland emits the release before it forwards it,
        // and keeps the keys it forwarded until then, but not one that a keybind or input capture took. Through an input
        // method's grab, keys reach the app by the input method.
        bool delivered(uint32_t keycode) {
            const auto inputMethod = hl::input()->m_relay.m_inputMethod.lock();
            return (inputMethod && inputMethod->hasGrab()) || std::ranges::contains(hl::input()->getKeysFromAllKBs(), keycode);
        }

        // A real key that can open a window: see triggers. Enter types a line break instead in a text field, which the app
        // tells through text-input, and less than LINE after the user let go of a key that typed text into the same
        // surface, as in an app without text-input, such as Chromium. Any other key ends the typing, but modifiers alone and
        // line breaks, and so does a key that typed nothing since Hyprland kept it from the app.
        bool realKeyTriggers(const IKeyboard::SKeyEvent& event) {
            const auto now     = Time::steadyNow();
            const auto surface = hl::seat()->m_state.keyboardFocus.lock();
            if (event.state != WL_KEYBOARD_KEY_STATE_PRESSED) {
                // The app repeats a held key until it is let go, so the typing goes on until then. A key that the app did
                // not get typed nothing.
                if (surface && typedInto == surface && typesText(event.keycode)) {
                    if (delivered(event.keycode))
                        typedAt = now;
                    else
                        typedInto.reset();
                }
                return false;
            }
            const bool shortcut = sc<bool>(hl::input()->getModsFromAllKBs() & (Input::HL_MODIFIER_CTRL | Input::HL_MODIFIER_ALT | Input::HL_MODIFIER_META));
            if (!shortcut && (event.keycode == KEY_ENTER || event.keycode == KEY_KPENTER)) {
                auto* const field = hl::input()->m_relay.getFocusedTextInput();
                if ((field && field->isEnabled()) || (surface && typedInto == surface && now - typedAt < LINE))
                    return false;
            }
            if (!shortcut && typesText(event.keycode)) {
                typedInto = surface;
                typedAt   = now;
            } else if (!modifier(event.keycode))
                typedInto.reset();
            return triggers(event.keycode, shortcut);
        }

        struct SCandidate {
            std::string  address;
            PHLWINDOWREF window;
            PHLWORKSPACE workspace;
            bool         yours = false; // the user's own input came later, so Hyprland places it
            std::string  token = {};    // the activation token that names it
        };

        // The token that a window presented: a Wayland window's, with an activate before it mapped, an X11 window's, in
        // its _NET_STARTUP_ID.
        std::optional<std::string> presentedToken(const PHLWINDOW& w) {
            if (hl::isX11(w))
                return x11::startupId(w);
            const auto surface = w->resource();
            const auto it      = std::ranges::find_if(presentations, [&](const SPresented& p) { return surface && p.surface.lock() == surface; });
            return it == presentations.end() ? std::nullopt : std::optional{it->token};
        }

        // A window of another app that an app the agent works in started for the agent's input, as a mail client starts
        // the browser for a link: the first window that presents a token that the app asked for in answer to that input,
        // within STARTED. The window is the user's when their own input reached the window that got the agent's after it,
        // as for a parent.
        std::optional<SCandidate> started(const PHLWINDOW& w, const SInputs& inputs) {
            if (std::ranges::none_of(tokens, [&](const SToken& t) { return t.opens(w, inputs.at); }))
                return std::nullopt;
            const auto token = presentedToken(w);
            const auto match = token ? std::ranges::find_if(tokens, [&](const SToken& t) { return t.token == *token && t.opens(w, inputs.at); }) : tokens.end();
            if (match == tokens.end())
                return std::nullopt;
            const auto&  input  = match->input;
            const auto   source = input.window.lock();
            PHLWORKSPACE workspace;
            if (source && hl::mapped(source))
                workspace = source->m_workspace;
            else if (!(workspace = input.workspace.lock()))
                if (const auto parent = input.parent.lock(); parent && hl::mapped(parent))
                    workspace = parent->m_workspace;
            const auto* d     = source ? find(inputs.driven, source) : nullptr;
            const bool  yours = (match->user && *match->user <= inputs.at) || (d && d->user && *d->user >= input.at);
            return SCandidate{.address = input.address, .window = input.window, .workspace = workspace, .yours = yours, .token = match->token};
        }

        // The window a new window came from, if it is one the agent works in, by the input at one moment.
        std::optional<SCandidate> candidate(const PHLWINDOW& w, const SInputs& inputs) {
            // A parent names it: an xdg_toplevel parent, WM_TRANSIENT_FOR, or through xdg-foreign a window of another
            // app, as for a portal's file chooser. A parent the agent does not work in, such as the user's own window
            // of the same app, makes the window the user's.
            if (const auto parent = hl::parent(w)) {
                const auto* d = find(inputs.driven, parent);
                if (!d)
                    return std::nullopt;
                return SCandidate{.address = windowAddress(parent), .window = parent, .workspace = parent->m_workspace, .yours = d->user && *d->user >= d->agent};
            }
            // Without one, the token that it presented, which tells the input that it answers better than the app does.
            if (auto found = started(w, inputs))
                return found;
            // Else the window of its app that got emulated input last, within RECENT, also one that has closed
            // since: on its workspace, or if that is gone, on that of its parent. The windows of an xwayland-satellite
            // share its connection and its process, so its apps cannot be told apart.
            const auto app = appOf(w);
            if (!app || (!hl::isX11(w) && x11::server(w)))
                return std::nullopt;
            const SDriven*                 best = nullptr;
            PHLWORKSPACE                   workspace;
            std::optional<Time::steady_tp> trigger; // the agent's last input to the app that can open a window
            for (const auto& d : inputs.driven) {
                const auto source = d.window.lock();
                if (source == w || !d.input || inputs.at - *d.input >= RECENT || !d.app || !sameApp(*d.app, *app))
                    continue;
                if (d.trigger && inputs.at - *d.trigger < RECENT && (!trigger || *d.trigger > *trigger))
                    trigger = d.trigger;
                if (best && *d.input <= *best->input)
                    continue;
                PHLWORKSPACE at;
                if (source && hl::mapped(source))
                    at = source->m_workspace;
                else if (!(at = d.workspace.lock()))
                    if (const auto parent = d.parent.lock(); parent && hl::mapped(parent))
                        at = parent->m_workspace;
                if (at) {
                    best      = &d;
                    workspace = at;
                }
            }
            if (!best)
                return std::nullopt;
            // The user's input of any kind to that window, or a trigger of theirs to the app, against the agent's: so
            // their typing into another window of the app does not take a window that the agent's click opened, while
            // their click there takes one that the agent's typing came after.
            std::optional<Time::steady_tp> user;
            for (const auto& [from, at] : inputs.userInput)
                if (sameApp(from, *app) && (!user || at > *user))
                    user = at;
            const bool yours = (best->user && *best->user >= *best->input) || (user && *user >= trigger.value_or(*best->input));
            return SCandidate{.address = best->address, .window = best->window, .workspace = workspace, .yours = yours};
        }

        // Before Hyprland reads a window's rules: at a Wayland window's first commit, before Hyprland suggests a size for
        // it, where an app has usually named the parent, and again when Hyprland maps the window, where the parent and the
        // X11 process are known. Hyprland creates the window before the app can name either. The decision when a Wayland
        // window maps counts the input up to its first commit, which is when the app had created it; that of an X11
        // window, which Hyprland learns of when it maps, the input up to then, and so does that of a Wayland window that
        // nothing before its first commit can have opened, as one that an app creates ahead and maps on later input.
        void decide(const PHLWINDOW& w, bool firstCommit) {
            if (!enabled)
                return;
            prune();
            const auto now = Time::steadyNow();
            // A window that a launch placed is one the agent works in, from then on.
            if (launch::placed(w) && !find(w))
                driven.push_back(SDriven{.window = w, .agent = now});
            // A Wayland window that another app started may present a token after its first commit, before it maps.
            if (firstCommit && !hl::isX11(w) && w->resource() && std::ranges::any_of(tokens, [&](const SToken& t) { return t.opens(w, now); }))
                activation::watchPresents(w->resource()->client());
            const SInputs             live{.at = now, .driven = driven, .userInput = userInput};
            const auto                first = std::ranges::find_if(created, [&](const SCreated& c) { return c.window.lock() == w; });
            std::optional<SCandidate> found;
            if (firstCommit) {
                if (first != created.end())
                    created.erase(first);
                created.push_back(SCreated{.window = w, .at = now, .driven = driven, .userInput = userInput});
                found = candidate(w, live);
            } else if (first != created.end()) {
                found = candidate(w, {.at = first->at, .driven = first->driven, .userInput = first->userInput});
                created.erase(first);
                if (!found)
                    found = candidate(w, live);
            } else
                found = candidate(w, live);
            // A token opens one window.
            if (found && !found->token.empty())
                for (auto& t : tokens)
                    if (t.token == found->token) {
                        t.taken  = true;
                        t.opened = w;
                    }
            const bool usable = found && found->workspace;
            const bool yours  = usable && found->yours;
            if (!usable || yours || !enabled->value()) {
                // What the first commit decided does not hold: the window is no longer one the agent works in, unless
                // emulated input reached it or a launch placed it.
                launch::withdraw(w);
                std::erase_if(driven, [&](const SDriven& d) { return d.window.lock() == w && !d.input && !launch::placed(w); });
            }
            std::erase_if(opened, [&](const SOpened& o) { return o.window.lock() == w; });
            if (!usable)
                return;
            SSource source{.address = found->address, .window = found->window};
            if (!enabled->value())
                source.reason = "disabled";
            else if (yours)
                source.reason = "user_input";
            else if (!launch::placeOn(w, found->workspace))
                source.reason = "workspace"; // it cannot be named in a rule
            else {
                source.placed = true;
                if (auto* d = find(w))
                    d->agent = now;
                else
                    driven.push_back(SDriven{.window = w, .agent = now});
            }
            opened.push_back({.window = w, .source = source});
        }

        // A token that an app the agent works in asked for, and whose it is. One whose serial names an event of emulated
        // input that the app got answers that input. Not every app names the event that it answers: Firefox and
        // Thunderbird name the last keyboard enter of a wl_seat of their own, which only real input reaches, however old.
        // For another serial, or none, the app's input decides as for a window that it opens itself without a parent, see
        // candidate(): the token answers the emulated input to the app within RECENT, unless its serial names real input,
        // which is the user's: one that Hyprland counts as the app's input, as it does to grant the token activation, or
        // an event that the app got after the agent's last. The apps behind one xwayland-satellite share its connection,
        // so they cannot be told apart. Either way, it is the user's when their own input to the window that got the
        // agent's, or a trigger of theirs to the app, came later. A trigger to the app counts up to the request, since the
        // app asked for the token before any later one, and input to that window up to the decision, see realInput.
        void tokenSent(wl_client* client, uint32_t serial, bool input, const std::string& token) {
            prune();
            const auto   now   = Time::steadyNow();
            const SSent* last  = nullptr; // the agent's last frame to the app
            const SSent* named = nullptr; // the frame whose event the serial names
            for (const auto& s : sent | std::views::reverse) {
                if (s.client != client)
                    continue;
                if (!last)
                    last = &s;
                if (serial && s.sent(serial)) {
                    named = &s;
                    break;
                }
            }
            const SDriven*                 best = nullptr; // the window of the app that got emulated input last
            std::optional<Time::steady_tp> trigger;        // the agent's last input to the app that can open a window
            for (const auto& d : driven) {
                if (!d.input || now - *d.input >= RECENT || !d.app || d.app->client != client)
                    continue;
                if (d.trigger && now - *d.trigger < RECENT && (!trigger || *d.trigger > *trigger))
                    trigger = d.trigger;
                if (!best || *d.input > *best->input)
                    best = &d;
            }
            if (!named && (!best || x11::serves(client)))
                return;
            const SSent source = named ?
                *named :
                SSent{.client = client, .at = *best->input, .window = best->window, .address = best->address, .workspace = best->workspace, .parent = best->parent};
            // Also of a window that has closed since, which driven keeps for RECENT after its last input.
            const auto                     it  = std::ranges::find_if(driven, [&](const SDriven& e) { return e.window == source.window; });
            const SDriven*                 d   = it == driven.end() ? nullptr : &*it;
            const SApp*                    app = d && d->app ? &*d->app : best ? &*best->app : nullptr;
            std::optional<Time::steady_tp> user;
            for (const auto& [from, at] : userInput)
                if (app && sameApp(from, *app) && (!user || at > *user))
                    user = at;
            const bool real  = !named && (input || (serial && last && sc<int32_t>(serial - last->last) > 0));
            const bool yours = real || (d && d->user && *d->user >= source.at) || (user && *user >= trigger.value_or(source.at));
            tokens.push_back({.token = token, .input = source, .user = yours ? std::optional{now} : std::nullopt});
            if (tokens.size() > MAX_TOKENS)
                tokens.erase(tokens.begin());
        }

        // A token that a Wayland app presented for a surface. Hyprland would mark the surface's window urgent for the
        // agent's token, or activate it with the focus, which a window that the plugin places as it maps takes neither.
        // A window that mapped already keeps its place, and Hyprland handles the activate, as it does for a surface of no
        // window.
        bool tokenPresented(const std::string& token, const SP<CWLSurfaceResource>& surface) {
            prune();
            const auto it = std::ranges::find_if(tokens, [&](const SToken& t) { return t.token == token; });
            if (it == tokens.end())
                return false;
            std::erase_if(presentations, [&](const SPresented& p) { return p.surface.lock() == surface; });
            presentations.push_back({.surface = surface, .token = token, .at = Time::steadyNow()});
            // Whose it is as the placement decides it: by the input up to the window's first commit.
            const auto window = std::ranges::find_if(Desktop::windowState()->windows(), [&](const PHLWINDOW& w) { return w && w->resource() == surface; });
            if (window == Desktop::windowState()->windows().end() || hl::mapped(*window))
                return false;
            const auto first = std::ranges::find_if(created, [&](const SCreated& c) { return c.window.lock() == *window; });
            const bool yours = it->user && (first == created.end() || *it->user <= first->at);
            return enabled->value() && !yours;
        }

        bool readStaticRules(Desktop::Rule::CWindowRuleApplicator* self, bool preRead) {
            if (const auto w = windowOf(*self).lock())
                decide(w, preRead);
            return originalReadStaticRules(self, preRead);
        }
    }

    void init(void* handle) {
        enabled = makeShared<Config::Values::CBoolValue>("plugin:hyprmasq:place_new_windows",
                                                         "open windows that emulated input opens on the workspace of the window that got it, without focus", true);
        if (!HyprlandAPI::addConfigValueV2(handle, enabled))
            throw std::runtime_error("hyprmasq: cannot register config values");
        activation::onToken(tokenSent);
        activation::onPresent(tokenPresented);
        auto& input = Event::bus()->m_events.input;
        key         = input.keyboard.key.listen(
            [](const IKeyboard::SKeyEvent& event, Event::SCallbackInfo&) { realInput(hl::seat()->m_state.keyboardFocus.lock(), realKeyTriggers(event)); });
        button = input.mouse.button.listen([](const IPointer::SButtonEvent&, Event::SCallbackInfo&) { realInput(hl::seat()->m_state.pointerFocus.lock(), true); });
        touch  = input.touch.down.listen([](const ITouch::SDownEvent&, Event::SCallbackInfo&) { realInputAfterRefocus(); });
        tip    = input.tablet.tip.listen([](const CTablet::STipEvent&, Event::SCallbackInfo&) { realInputAfterRefocus(); });
        // A window that emulated input opened can map any time after the input, so the hook stays for the plugin's
        // lifetime. Without it, such windows open where Hyprland puts them.
        hooks::placement.add(defineHook<ReadStaticRules, &readStaticRules>(handle, "_ZN7Desktop4Rule21CWindowRuleApplicator15readStaticRulesEb",
                                                                           "Desktop::Rule::CWindowRuleApplicator::readStaticRules(bool)", originalReadStaticRules));
        installed = hooks::forLifetime(hooks::placement);
    }

    void shutdown() {
        installed.reset();
        activation::shutdown();
        key.reset();
        button.reset();
        touch.reset();
        tip.reset();
        if (afterRefocus)
            wl_event_source_remove(afterRefocus);
        afterRefocus = nullptr;
        driven.clear();
        userInput.clear();
        opened.clear();
        created.clear();
        sent.clear();
        tokens.clear();
        presentations.clear();
        typedInto.reset();
        enabled.reset();
    }

    bool triggers(uint32_t keycode, bool shortcut) {
        return !modifier(keycode) && (shortcut || !editing(keycode));
    }

    void emulatedInput(const PHLWINDOW& window, wl_client* client, bool trigger, uint32_t sentBefore, uint32_t sentLast) {
        prune();
        const auto now = Time::steadyNow();
        auto*      d   = find(window);
        if (!d)
            d = &driven.emplace_back(SDriven{.window = window});
        if (trigger)
            d->trigger = now;
        d->input     = now;
        d->agent     = now;
        d->app       = appOf(window, d->app);
        d->address   = windowAddress(window);
        d->workspace = window->m_workspace;
        d->parent    = hl::parent(window);
        if (sentLast != sentBefore) {
            sent.push_back(
                {.client = client, .before = sentBefore, .last = sentLast, .at = now, .window = window, .address = d->address, .workspace = d->workspace, .parent = d->parent});
            if (sent.size() > MAX_SENT)
                sent.erase(sent.begin());
        }
        activation::watchTokens(client);
    }

    std::optional<SSource> source(const PHLWINDOW& window) {
        const auto it = std::ranges::find_if(opened, [&](const SOpened& o) { return o.window.lock() == window; });
        return it == opened.end() ? std::nullopt : std::optional{it->source};
    }
}

template struct hyprmasq::SPinned<hyprmasq::placement::ReadStaticRules, &Desktop::Rule::CWindowRuleApplicator::readStaticRules>;
