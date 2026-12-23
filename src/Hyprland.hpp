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

// Hyprland's global managers, which Hyprland main reaches through getters in namespaces since it moved them out of
// src/managers. Hyprland.cpp defines the getters below, so that a file includes only the headers of what it uses.
#if HYPRMASQ_HYPRLAND >= 58
namespace Core {
    class CCompositor;
}
namespace Input {
    class CInputManager;
}
namespace Plugins {
    class CHookSystem;
}
namespace Seat {
    class CSeatManager;
}
namespace XWayland {
    class CXWayland;
}
#else
class CCompositor;
class CHookSystem;
class CInputManager;
class CSeatManager;
class CXWayland;
#endif
namespace Layout {
    class CLayoutManager;
}
namespace Render {
    class IHyprRenderer;
}
namespace Render::GL {
    class CHyprOpenGLImpl;
}

namespace hyprmasq {
#if HYPRMASQ_HYPRLAND >= 58
    // The classes that Hyprland main moved into namespaces, by the names that the release gives them.
    using Core::CCompositor;
    using Input::CInputManager;
    using Plugins::CHookSystem;
    using Seat::CSeatManager;
    using XWayland::CXWayland;
#endif

    // hyprctl's request format and a command's reply, which Hyprland can answer later through a promise.
    using IPC::Socket1::eOutputFormat;
    using IPC::Socket1::FORMAT_JSON;
    using IPC::Socket1::SResponse;
}

namespace hyprmasq::hl {
    UP<CCompositor>& compositor();
    UP<CHookSystem>& hookSystem();
    UP<CInputManager>& input();
    UP<Layout::CLayoutManager>& layout();
    UP<Render::IHyprRenderer>& renderer();
    UP<Render::GL::CHyprOpenGLImpl>& gl();
    UP<CSeatManager>& seat();
    UP<CXWayland>& xwayland();

    // Whether Hyprland draws the window anywhere, or on the monitor, as its renderer decides. Hyprland main moved these
    // from the renderer into the window's presentation.
    bool shown(const PHLWINDOW& window);
    bool shownOn(const PHLWINDOW& window, const PHLMONITOR& monitor);
    // Damages a box of the layout on every monitor but mirrors. Hyprland main moved it from the renderer.
    void damageBox(const CBox& box);

    template <typename... Args>
    void log(Hyprutils::CLI::eLogLevel level, std::format_string<Args...> fmt, Args&&... args) {
#if HYPRMASQ_HYPRLAND >= 58
        Log::logger()->log(level, "hyprmasq", "{}", std::format(fmt, std::forward<Args>(args)...));
#else
        Log::logger->log(level, "hyprmasq", "{}", std::format(fmt, std::forward<Args>(args)...));
#endif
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
