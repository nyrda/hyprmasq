#include "Hyprland.hpp"

#include <hyprland/src/Compositor.hpp>
#include <hyprland/src/layout/LayoutManager.hpp>
#include <hyprland/src/plugins/HookSystem.hpp>
#include <hyprland/src/render/OpenGL.hpp>
#include <hyprland/src/render/Renderer.hpp>
#include <hyprland/src/xwayland/XWayland.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/input/InputManager.hpp>
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#include <hyprland/src/managers/input/InputManager.hpp>
#endif

namespace hyprmasq::hl {
#if HYPRMASQ_HYPRLAND >= 58
    UP<CCompositor>& compositor() {
        return Core::compositor();
    }

    UP<CHookSystem>& hookSystem() {
        return Plugins::hookSystem();
    }

    UP<CInputManager>& input() {
        return Input::mgr();
    }

    UP<Layout::CLayoutManager>& layout() {
        return Layout::mgr();
    }

    UP<Render::IHyprRenderer>& renderer() {
        return Render::renderer();
    }

    UP<Render::GL::CHyprOpenGLImpl>& gl() {
        return Render::GL::gl();
    }

    UP<CSeatManager>& seat() {
        return Seat::mgr();
    }

    UP<CXWayland>& xwayland() {
        return XWayland::xwayland();
    }
#else
    UP<CCompositor>& compositor() {
        return g_pCompositor;
    }

    UP<CHookSystem>& hookSystem() {
        return g_pFunctionHookSystem;
    }

    UP<CInputManager>& input() {
        return g_pInputManager;
    }

    UP<Layout::CLayoutManager>& layout() {
        return g_layoutManager;
    }

    UP<Render::IHyprRenderer>& renderer() {
        return g_pHyprRenderer;
    }

    UP<Render::GL::CHyprOpenGLImpl>& gl() {
        return Render::GL::g_pHyprOpenGL;
    }

    UP<CSeatManager>& seat() {
        return g_pSeatManager;
    }

    UP<CXWayland>& xwayland() {
        return g_pXWayland;
    }
#endif
}
