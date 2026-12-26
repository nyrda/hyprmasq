#pragma once

#include <hyprland/src/desktop/DesktopTypes.hpp>
#include <hyprland/src/helpers/math/Math.hpp>

#include <functional>
#include <string>
#include <string_view>
#include <vector>

class CWLSurfaceResource;
struct SSurfaceState;
struct wl_client;

namespace hyprmasq {
    // Formats a window the way `hyprctl clients` prints its `address` field.
    std::string windowAddress(const PHLWINDOW& window);

    // A window address given as `0x...` or `address:0x...`, as `0x...`.
    std::string_view normalizeAddress(std::string_view address);

    // Accepts `0x...` or `address:0x...`. Returns nullptr for unknown or unmapped windows.
    PHLWINDOW windowFromAddress(std::string_view address);

    // The geometry offset of an xdg window, which the window-local coordinates of screenshots and emulated input leave
    // out: the offset of its content within its surface. 0 for an X11 window.
    Vector2D geometryOffset(const PHLWINDOW& window);

    // The smallest box that holds both boxes.
    CBox unite(const CBox& a, const CBox& b);

    // True if focus is on a surface of the client, or of the window's Wayland connection.
    bool sharesConnection(wl_client* client, const WP<CWLSurfaceResource>& focus);
    bool sharesConnection(const PHLWINDOW& window, const WP<CWLSurfaceResource>& focus);

    // True while Hyprland renders the window on a monitor that shows frames, so that its render loop sends the window frame
    // callbacks. A window on a visible workspace gets none while it is an inactive tab of a group, behind a full-screen or
    // maximized window or not the one that the monocle layout shows, while DPMS has turned its monitor off, or while the
    // session is inactive, as on another VT: it counts as hidden then. Main thread only.
    bool rendered(const PHLWINDOW& window);

    // Calls fn for the window's surface, its subsurfaces and its popups with their subsurfaces.
    void forEachSurface(const PHLWINDOW& window, const std::function<void(SP<CWLSurfaceResource>)>& fn);

    // True while the commit, or one of the surface's, waits for a monitor to present the one before it, as an app asks for
    // with wp_fifo_v1. Mesa's Vulkan swapchains do for each frame in FIFO mode. Hyprland applies it at the next present of
    // a monitor that the surface is on. A monitor whose picture does not change presents nothing, and a hidden window's
    // commits do not change it, so there the app waits until something else on it draws. Main thread only.
    bool awaitsPresent(const SSurfaceState& commit);
    bool awaitsPresent(const CWLSurfaceResource& surface);
    // Has a commit that just came in wait for a present, where the app asks for that but Hyprland does not: a window that a
    // tab or a full-screen window covers is on no monitor for its wp_fifo_v1. What such a window waits for from before,
    // no monitor's present applies either, but what it commits next would be applied at once, so that an app that draws
    // all the time would go on after the input as fast as it can. present() below releases these commits, and so does
    // Hyprland once the window is shown. Call it while the surface emits stateCommit. Main thread only.
    void holdCovered(const PHLWINDOW& window, CWLSurfaceResource& surface, const WP<SSurfaceState>& commit);
    // Does for the surfaces of a window that is not rendered what a monitor's present does for those on it: applies the
    // oldest commit of each that waits for one, or all of them up to the first whose buffer is not ready. A commit that is
    // applied runs Hyprland's listeners, which unmap the window when its buffer cannot be read, and that closes its socket.
    // So nothing of the window or its session is safe to use afterwards without a new look at it. Main thread only.
    void present(const PHLWINDOW& window, bool all);

    // A mapped popup of a Wayland window, as the renderer draws it: the box of its surfaces with a buffer, in window-local
    // logical pixels, where pointer input reaches it too, and whether it asked for a grab.
    struct SPopupBox {
        CBox box;
        bool grab = false;
    };
    // The window's popups in the order of its popup tree, parents before their children. None for an X11 window, whose
    // menus are windows of their own. Main thread only.
    std::vector<SPopupBox> popupBoxes(const PHLWINDOW& window);

    // True while the window has not caught up with a size Hyprland gave it: it has not yet committed a frame after
    // taking the size, and its content does not have that size either. Its content then shows a frame of another size.
    // Main thread only.
    bool resizing(const PHLWINDOW& window);
}
