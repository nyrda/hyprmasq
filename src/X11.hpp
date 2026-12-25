#pragma once
#include "Windows.hpp"

#include <cstdint>
#include <optional>
#include <string>
#include <vector>

#include <xcb/xproto.h>

struct wl_client;
class CWLSurfaceResource;

// XWayland routes keys by X input focus and pointer events by X stacking order, not by the Wayland surface
// that receives them. These helpers adjust both around emulated input and put them back afterwards.
namespace hyprmasq::x11 {
    void init(void* handle);
    void shutdown();

    // While one lives, the functions here wait for the X server for at most 25 ms in all, or 5 ms for a second after
    // that ran out, until the X server answers in time again. Each of them opens one, so a caller only needs one around
    // several calls, such as those of one input frame. They never wait to write: while a connection to the X server
    // takes no write at once, as when XWayland has stopped reading, they send it nothing that changes anything, and give
    // up as when the X server does not answer in time.
    class CWaitBudget {
      public:
        CWaitBudget();
        ~CWaitBudget();
        CWaitBudget(const CWaitBudget&)            = delete;
        CWaitBudget& operator=(const CWaitBudget&) = delete;
    };

    // Hyprland's XWayland as a Wayland client, or null while there is none.
    wl_client* xwaylandClient();
    // The Wayland client acting as the window's X server: Hyprland's XWayland, an xwayland-satellite, or null.
    wl_client* server(const PHLWINDOW& window);
    // Whether a Wayland client is an X server: Hyprland's XWayland or an xwayland-satellite.
    bool serves(wl_client* client);

    // Moves X input focus to an XWayland window until release(). False if the X server cannot be reached.
    bool focus(const PHLWINDOW& window);
    // Restores the X input focus that focus() replaced, unless something else has moved it since. With a window,
    // only releases a focus held for that window.
    void release(const PHLWINDOW& window = nullptr);
    // Whether focus() holds the X input focus for the window.
    bool holdsFocus(const PHLWINDOW& window);
    // Once the current batch of events is handled, releases the X input focus that focus() holds for a window that is no
    // longer mapped, such as one that closed while its socket held it, which release() cannot name any more.
    void releaseGone();
    // Answers an activation request of an XWayland window that was refused, so that the app does not keep considering
    // itself active.
    void refuseActivation(const PHLWINDOW& window);

    // The _NET_STARTUP_ID of an X11 window: the startup notification's id, which an app started with one in
    // DESKTOP_STARTUP_ID names on its windows before it maps them, as Chromium and GTK do. None when the window has none,
    // or the X server does not answer within the wait budget.
    std::optional<std::string> startupId(const PHLWINDOW& window);

    struct SStack {
        std::vector<uint32_t> before;  // root's children, bottom to top
        std::vector<uint32_t> lowered; // the windows that raise() put below the target, bottom to top
    };
    // Puts the X windows above an XWayland window below it, but for the menus of its app, so that pointer input reaches
    // the window and those menus. Nullopt if the X server cannot be reached.
    std::optional<SStack> raise(const PHLWINDOW& window);
    // Returns the windows that raise() moved to their places.
    void lower(const SStack& stack);

    // Whether the X focus that focus() holds for an XWayland window has to stay once input to it pauses: while its app
    // has a menu open, an override-redirect window of a menu's type, which X11 apps such as Chromium close once their
    // window loses the X focus.
    bool keepsFocus(const PHLWINDOW& window);

    // What Hyprland's window manager knows of an XWayland window that decides what its close dispatcher does: it asks a
    // window that takes WM_DELETE_WINDOW to close, and kills the X client of any other, which ends its app.
    struct SWindowKind {
        bool overrideRedirect = false; // the window manager does not manage it, as a menu, list or tooltip
        bool deleteWindow     = false; // WM_PROTOCOLS lists WM_DELETE_WINDOW
    };
    // Nullopt for a window that is not one of Hyprland's XWayland.
    std::optional<SWindowKind> kind(const PHLWINDOW& window);

    // Whether its app calls an XWayland window a splash screen, by its _NET_WM_WINDOW_TYPE.
    bool splash(const PHLWINDOW& window);

    // Whether an X window belongs to the app of an XWayland window: to its process, or to another of its Wine prefix.
    bool ownsWindow(const PHLWINDOW& window, xcb_window_t other);
    // Whether two windows are XWayland windows of one app, as ownsWindow() tells.
    bool sameApp(const PHLWINDOW& window, const PHLWINDOW& other);
    // Whether the user's keyboard, pointer or touch focus is on a window of the app of an XWayland window, or their
    // input is about to reach one, whose surface is reached.
    bool userIn(const PHLWINDOW& window, const SP<CWLSurfaceResource>& reached);

    // The X window that owns an X selection, XCB_WINDOW_NONE without one, as the X server has it now. Nullopt if the X
    // server cannot be reached.
    std::optional<xcb_window_t> selectionOwner(xcb_atom_t selection);
    // Makes a window of Hyprland's window manager the owner of an X selection, also when it is already: X11 apps hear of
    // a new owner each time, and then forget which types the selection had. False if the X server takes no request now.
    bool takeSelection(xcb_atom_t selection, xcb_window_t owner);
    // The most bytes of a text that answerRequest() gives, which go out without waiting for the X server to read.
    inline constexpr size_t MAX_SELECTION_TEXT = 65536;
    // Answers an X11 app's request for a selection that the window manager owns, as of timestamp, with a text in UTF-8,
    // or refuses a type that a text does not have, and every type without a text. True once the app has been given the text
    // itself.
    bool answerRequest(const xcb_selection_request_event_t& request, xcb_timestamp_t timestamp, const std::string* text);
}
