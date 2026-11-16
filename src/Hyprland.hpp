#pragma once

// Hyprland's headers and accessors that recent releases moved or renamed. A port to a new release changes them here
// rather than at every caller, see "Moving to a new Hyprland release" in docs/development.md.
#include "HyprlandVersion.hpp"

#include <hyprland/src/desktop/view/window/Window.hpp>
#include <hyprland/src/ipc/s1/S1.hpp>
#include <hyprland/src/workspace/HLWorkspace.hpp>
#include <hyprland/src/debug/log/Logger.hpp>
#include <hyprland/src/desktop/view/Popup.hpp>

#include <cstdint>
#include <format>
#include <optional>
#include <string>
#include <utility>

namespace hyprmasq {
    // hyprctl's request format and a command's reply, which Hyprland can answer later through a promise.
    using IPC::Socket1::eOutputFormat;
    using IPC::Socket1::FORMAT_JSON;
    using IPC::Socket1::SResponse;
}

namespace hyprmasq::hl {
    template <typename... Args>
    void log(Hyprutils::CLI::eLogLevel level, std::format_string<Args...> fmt, Args&&... args) {
        Log::logger->log(level, "hyprmasq", "{}", std::format(fmt, std::forward<Args>(args)...));
    }

    inline bool mapped(const PHLWINDOW& w) {
        return w->mapped();
    }

    inline bool mapped(const SP<Desktop::View::CPopup>& popup) {
        return popup->mapped();
    }

    inline bool isX11(const PHLWINDOW& w) {
        return w->backend().isX11();
    }

    inline pid_t pid(const PHLWINDOW& w) {
        return w->backend().pid();
    }

    inline uint64_t stableID(const PHLWINDOW& w) {
        return w->metadata().stableID();
    }

    // An xdg_toplevel parent or WM_TRANSIENT_FOR.
    inline PHLWINDOW parent(const PHLWINDOW& w) {
        return w->backend().parent();
    }

    inline bool pinned(const PHLWINDOW& w) {
        return !!(w->m_state & Desktop::View::WINDOW_STATE_PINNED);
    }

    inline SP<Desktop::View::CPopup> popupHead(const PHLWINDOW& w) {
        return w->popupHead();
    }

    inline size_t popupTreeSize(const PHLWINDOW& w) {
        return w->popupTreeSize();
    }

    // The xdg window geometry of a Wayland window, in surface-local logical pixels, while it has an xdg surface.
    inline std::optional<CBox> xdgGeometry(const PHLWINDOW& w) {
        if (w->backend().isX11() || !w->backend().valid())
            return std::nullopt;
        return w->backend().geometry().box;
    }

    // Surface pixels per logical pixel of an X11 window, more than 1 when Hyprland forces zero scaling for XWayland.
    inline double x11SurfaceScale(const PHLWINDOW& w) {
        return w->backend().surfaceScale();
    }

    // A workspace as a window rule or a dispatcher selects it: the name of a special or named workspace, and the
    // number of a numbered one.
    inline bool special(const PHLWORKSPACE& workspace) {
        return workspace->type() == Workspace::eWorkspaceType::SPECIAL;
    }

    inline std::string name(const PHLWORKSPACE& workspace) {
        return workspace->addressableName();
    }

    inline std::optional<int64_t> number(const PHLWORKSPACE& workspace) {
        if (const auto id = workspace->numberedID(); id && *id > 0)
            return *id;
        return std::nullopt;
    }
}
