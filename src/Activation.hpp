#pragma once

#include <hyprland/src/helpers/memory/Memory.hpp>

#include <cstdint>
#include <string>

class CWLSurfaceResource;
struct wl_client;

// xdg-activation tokens between apps. An app that starts another app, or hands it a link, as a mail client opens a link
// in the browser through GIO, asks for a token and passes it in XDG_ACTIVATION_TOKEN and DESKTOP_STARTUP_ID. The new
// app presents it for its window: a Wayland app with xdg-activation's activate, an X11 app in its window's
// _NET_STARTUP_ID, see x11::startupId. Hyprland has no hook that sees either the serial that a token request names
// together with the token it sends, or the token of an activate before Hyprland spends it, so the plugin wraps the
// get_activation_token and activate handlers of the clients' activation managers, and the commit handler of each token
// request, and puts Hyprland's handlers back in shutdown(). Main thread only.
namespace hyprmasq::activation {
    // Called after Hyprland sent a client a token, with the serial that the request named, or 0, and whether Hyprland
    // counted that serial as the client's input, which grants the token activation, before its commit spent the serial.
    using TokenHandler = void (*)(wl_client* client, uint32_t serial, bool input, const std::string& token);
    void onToken(TokenHandler handler);
    // Called when a client presents a token for a surface, before Hyprland handles it. True keeps Hyprland from handling
    // it, which would mark the surface's window urgent, or activate it, and spends the token as Hyprland would.
    using PresentHandler = bool (*)(const std::string& token, const SP<CWLSurfaceResource>& surface);
    void onPresent(PresentHandler handler);

    // Wraps the token requests of the client's activation managers that are not wrapped yet: of an app that the agent
    // works in, when emulated input reaches it. It misses the tokens of an app that binds its manager only when it asks
    // for a token. GTK, Qt, Firefox and Thunderbird bind theirs when they start.
    void watchTokens(wl_client* client);
    // Wraps the activates of the client's activation managers that are not wrapped yet: of an app that may present a
    // token for a window that it opens, at the window's first commit. Chromium presents its token after that commit,
    // before the window maps. An activate before the first commit, of a manager that the app bound after the last call
    // for it, goes to Hyprland alone.
    void watchPresents(wl_client* client);

    void shutdown();
}
