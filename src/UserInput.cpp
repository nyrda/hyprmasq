#include "UserInput.hpp"
#include "PrivateAccess.hpp"
#include "Windows.hpp"
#include <hyprland/src/config/values/types/IntValue.hpp>
#include <hyprland/src/devices/IKeyboard.hpp>
#include <hyprland/src/event/EventBus.hpp>
#include <hyprland/src/helpers/time/Time.hpp>
#include <hyprland/src/managers/SeatManager.hpp>
#include <hyprland/src/managers/input/InputManager.hpp>
#include <hyprland/src/plugins/PluginAPI.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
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
        // The user's last input from a keyboard, and from anything that points. None is known before the load, so that
        // counts as input.
        Time::steady_tp lastKey, lastPoint;
        Vector2D        lastPosition;

        void pointed(eInput input) {
            lastPoint = Time::steadyNow();
            if (const auto focused = g_pSeatManager->m_state.pointerFocus.lock())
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
        lastKey = lastPoint = Time::steadyNow();
        lastPosition        = g_pInputManager->getMouseCoordsInternal().floor();
        auto& input         = Event::bus()->m_events.input;
        listeners.push_back(input.keyboard.key.listen([](const IKeyboard::SKeyEvent&, Event::SCallbackInfo&) {
            lastKey = Time::steadyNow();
            if (const auto seat = g_pSeatManager->m_state.keyboardFocusResource.lock())
                handle(seat->client(), eInput::KEY);
        }));
        // Hyprland also emits this without a motion of the user's, as when a window or a popup opens or closes, to find what
        // is under the pointer now.
        listeners.push_back(input.mouse.move.listen([](Vector2D position, Event::SCallbackInfo&) {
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
        listeners.push_back(input.touch.down.listen([](const ITouch::SDownEvent&, Event::SCallbackInfo&) { lastPoint = Time::steadyNow(); }));
        listeners.push_back(input.touch.motion.listen([](const ITouch::SMotionEvent&, Event::SCallbackInfo&) { lastPoint = Time::steadyNow(); }));
        listeners.push_back(input.touch.up.listen([](const ITouch::SUpEvent&, Event::SCallbackInfo&) { lastPoint = Time::steadyNow(); }));
    }

    void shutdown() {
        listeners.clear();
        idleMs.reset();
    }

    std::optional<std::string_view> blocksHolds(const PHLWINDOW& window) {
        const bool keyboard = sharesConnection(window, g_pSeatManager->m_state.keyboardFocus), pointer = sharesConnection(window, g_pSeatManager->m_state.pointerFocus);
        if (!keyboard && !pointer)
            return std::nullopt;
        const auto idle = idleMs->value();
        if (idle < 0)
            return "disabled";
        // Also a button held elsewhere, as in the user's own drag from the window.
        if (g_pInputManager->hasHeldButtons())
            return "user_button";
        if (keyboard && std::ranges::any_of(g_pInputManager->m_keyboards, [](const SP<IKeyboard>& k) { return k && k->m_enabled && k->m_allowed && !keysOf(*k).empty(); }))
            return "user_key";
        const auto since = Time::steadyNow() - std::chrono::milliseconds(idle);
        if ((keyboard && lastKey > since) || (pointer && lastPoint > since))
            return "user_input";
        return std::nullopt;
    }
}
