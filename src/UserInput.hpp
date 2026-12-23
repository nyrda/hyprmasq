#pragma once

#include <hyprland/src/desktop/DesktopTypes.hpp>

#include <optional>
#include <string_view>

struct wl_client;

// The user's own input, as Hyprland's input events tell it before Hyprland sends it on. Emulated input to a window on the
// Wayland connection that has the user's keyboard or pointer focus shares them with the user, and may keep a button or a
// key pressed there only while the user leaves both alone. Main thread only.
namespace hyprmasq::user {
    // Runs before the user's input reaches the Wayland client, or a key an input method for it: a key, or input of the
    // pointer, which a tablet moves too. Touches come through the hook on CSeatManager::sendTouchDown, which knows the
    // surface.
    enum class eInput {
        KEY,
        MOTION,
        BUTTON,
        SCROLL,
    };
    using Handler = void (*)(wl_client* client, eInput input);

    // Listens for the user's input, and registers plugin:hyprmasq:hold_after_idle. Throws if it cannot.
    void init(void* handle, Handler handler);
    void shutdown();

    // Why emulated input cannot keep a button or a key pressed in the window at the moment, or none when it can:
    // "user_button" or "user_key" while the user holds one, "user_input" until they have left the keyboard and the pointer
    // that the window shares with them alone for hold_after_idle, or "disabled" by that option. None for a window that
    // shares neither. A pointer that only rests on the window is not in use.
    std::optional<std::string_view> blocksHolds(const PHLWINDOW& window);
}
