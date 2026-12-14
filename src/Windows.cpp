#include "Windows.hpp"
#include "FocusPolicy.hpp"
#include "Hyprland.hpp"
#include "PrivateAccess.hpp"

#include <hyprland/src/Compositor.hpp>
#include <hyprland/src/desktop/state/WindowState.hpp>
#include <hyprland/src/desktop/view/Popup.hpp>
#include <hyprland/src/desktop/view/WLSurface.hpp>
#include <hyprland/src/desktop/view/window/WindowPresentation.hpp>
#include <hyprland/src/layout/LayoutManager.hpp>
#include <hyprland/src/layout/supplementary/DragController.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/input/InputManager.hpp>
#else
#include <hyprland/src/managers/input/InputManager.hpp>
#endif
#include <hyprland/src/output/Monitor.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
#include <hyprland/src/protocols/types/SurfaceState.hpp>
#include <hyprland/src/protocols/types/SurfaceStateQueue.hpp>
#include <hyprland/src/render/Renderer.hpp>
#include <hyprland/src/render/WindowRenderPresentation.hpp>
#include <hyprland/src/state/MonitorState.hpp>
#include <hyprland/src/workspace/HLWorkspace.hpp>
#include <hyprland/src/desktop/view/window/X11Backend.hpp>

#include <algorithm>
#include <cmath>
#include <format>
#include <optional>

namespace hyprmasq {
    std::string windowAddress(const PHLWINDOW& window) {
        return std::format("0x{:x}", rc<uintptr_t>(window.get()));
    }

    std::string_view normalizeAddress(std::string_view address) {
        if (address.starts_with("address:"))
            address.remove_prefix(8);
        return address;
    }

    PHLWINDOW windowFromAddress(std::string_view address) {
        address = normalizeAddress(address);

        for (const auto& window : Desktop::windowState()->windows()) {
            if (window && hl::mapped(window) && windowAddress(window) == address)
                return window;
        }

        return nullptr;
    }

    Vector2D geometryOffset(const PHLWINDOW& window) {
        const auto geometry = hl::xdgGeometry(window);
        return geometry ? geometry->pos() : Vector2D{};
    }

    Vector2D drawnOffset(const PHLWINDOW& window) {
        // As SurfacePassElement::draw places a window's surface: not while the user resizes any window with the mouse.
        const auto surface = window ? window->wlSurface() : nullptr;
        if (!surface || surface->m_fillIgnoreSmall || !surface->small())
            return {};
        const auto& drag = hl::layout()->dragController();
        if (drag->target() && drag->mode() == MBIND_RESIZE)
            return {};
        return surface->correctSmallVec();
    }

    CBox unite(const CBox& a, const CBox& b) {
        const double x = std::min(a.x, b.x), y = std::min(a.y, b.y);
        return {x, y, std::max(a.x + a.w, b.x + b.w) - x, std::max(a.y + a.h, b.y + b.h) - y};
    }

    bool sharesConnection(wl_client* client, const WP<CWLSurfaceResource>& focus) {
        auto surface = focus.lock();
        return surface && client && surface->client() == client;
    }

    bool sharesConnection(const PHLWINDOW& w, const WP<CWLSurfaceResource>& focus) {
        return w->resource() && sharesConnection(w->resource()->client(), focus);
    }

    // CMonitor::setDPMS clears m_dpmsStatus as its fade to black starts, and disables the output when it ends.
    static bool shows(const PHLMONITOR& monitor) {
        return monitor && monitor->m_enabled && monitor->m_dpmsStatus;
    }

    // Hyprland's shouldRenderWindow(window) is true for every window of a visible workspace, and for those of any special
    // workspace while one is open, also for the ones that something covers. So this asks what its render loop does.
    bool rendered(const PHLWINDOW& window) {
        if (!hl::renderer()->shouldRenderWindow(window) || !hl::compositor()->m_sessionActive || !shows(window->m_monitor.lock()))
            return false;
        // A frame that draws nothing answers these, see IHyprRenderer::sendFrameEventsToWorkspace.
        if (window->m_workspace->visible() && window->acceptsInput() && window->alphaNonZero())
            return true;
        // Any other answers the windows that it draws, among them those that an animation still shows.
        return !window->isHidden() && window->presentation().renderPresentation().alphaVisible &&
            std::ranges::any_of(State::monitorState()->monitors(), [&](const auto& monitor) { return shows(monitor) && hl::renderer()->shouldRenderWindow(window, monitor); });
    }

    void forEachSurface(const PHLWINDOW& window, const std::function<void(SP<CWLSurfaceResource>)>& fn) {
        auto visit = [&](SP<CWLSurfaceResource> s) {
            if (s)
                s->breadthfirst([&](SP<CWLSurfaceResource> child, const Vector2D&, void*) { fn(child); }, nullptr);
        };
        visit(window->wlSurface()->resource());
        if (hl::popupHead(window))
            hl::popupHead(window)->breadthfirst([&](SP<Desktop::View::CPopup> p, void*) { visit(p->resource()); }, nullptr);
    }

    bool awaitsPresent(const SSurfaceState& commit) {
        return (commit.lockMask & LOCK_REASON_FIFO) != LOCK_REASON_NONE;
    }

    // As CFifoResource::checkMonitors(), but for a monitor that tears: Hyprland makes no commit wait there either, but one that
    // it held before would hold up a hidden app until the user's game ends.
    bool waitsForMonitors(const CWLSurfaceResource& surface) {
        if (!surface.m_enteredOutputs.empty() || !surface.m_hlSurface)
            return std::ranges::any_of(surface.m_enteredOutputs, [](const auto& monitor) { return !monitor.expired(); });
        const auto box = surface.m_hlSurface->getSurfaceBoxGlobal();
        return box && std::ranges::any_of(State::monitorState()->monitors(), [&](const auto& monitor) {
                   return monitor && monitor->m_enabled && !box->intersection({monitor->m_position, monitor->m_size}).empty();
               });
    }

    bool awaitsPresent(const CWLSurfaceResource& surface) {
        return waitsForMonitors(surface) && std::ranges::any_of(statesOf(surface.m_stateQueue), [](const auto& state) { return awaitsPresent(*state); });
    }

    void present(const PHLWINDOW& window, bool all) {
        if (rendered(window))
            return;
        // Listeners may change the tree, so none runs before the walk is over.
        std::vector<SP<CWLSurfaceResource>> surfaces;
        forEachSurface(window, [&](SP<CWLSurfaceResource> s) { surfaces.push_back(s); });
        for (const auto& s : surfaces) {
            if (!waitsForMonitors(*s))
                continue;
            // As CFifoResource::presented(). A commit that is applied next sets it again when it has a barrier.
            s->m_current.waitingOnPresentation = false;
            const auto& waiting                = statesOf(s->m_stateQueue);
            if (!all)
                s->m_stateQueue.unlockFirst(LOCK_REASON_FIFO);
            while (all && !waiting.empty() && awaitsPresent(*waiting.front()))
                s->m_stateQueue.unlockFirst(LOCK_REASON_FIFO);
        }
    }

    std::vector<SPopupBox> popupBoxes(const PHLWINDOW& window) {
        std::vector<SPopupBox> boxes;
        if (!hl::popupHead(window) || !hl::xdgGeometry(window))
            return boxes;
        const auto geometry = geometryOffset(window);
        hl::popupHead(window)->breadthfirst(
            [&](SP<Desktop::View::CPopup> popup, void*) {
                const auto surface = popup->resource();
                if (!hl::mapped(popup) || !surface || !surface->m_mapped)
                    return;
                // At its parent's origin less the window's geometry offset, as the renderer and the plugin's pointer place it.
                const auto          origin = popup->coordsRelativeToParent() - geometry;
                std::optional<CBox> extents;
                surface->breadthfirst(
                    [&](SP<CWLSurfaceResource> s, const Vector2D& offset, void*) {
                        if (!s->m_current.texture || s->m_current.size.x < 1 || s->m_current.size.y < 1)
                            return;
                        const CBox box{origin + offset, s->m_current.size};
                        extents = extents ? unite(*extents, box) : box;
                    },
                    nullptr);
                if (extents)
                    boxes.push_back({.box = *extents, .grab = input::grabbing(surface)});
            },
            nullptr);
        return boxes;
    }

    bool resizing(const PHLWINDOW& window) {
        const auto surface = window->wlSurface() ? window->wlSurface()->resource() : nullptr;
        if (!surface)
            return false;
        // Within a logical pixel: a buffer of odd width at scale 2 is half a pixel wide.
        const auto differs = [](const Vector2D& a, const Vector2D& b) { return std::abs(a.x - b.x) >= 1 || std::abs(a.y - b.y) >= 1; };
        // Hyprland takes the size it configured an X11 window to last as reported once the window commits.
        if (hl::isX11(window)) {
            const auto reported = window->backend().reportedSize();
            const auto pending  = pendingReportedSizeOf(sc<Desktop::View::CX11Backend&>(window->backend())).value_or(reported);
            return differs(reported, pending) && differs(surface->m_current.size, pending);
        }
        const auto geometry = hl::xdgGeometry(window);
        if (!geometry)
            return false;
        // Hyprland notes the size of each configure, floored, and applies it as the acked size with the first commit after
        // the window acks it. A window that acks a configure that keeps its size need not commit, so its content counts
        // too: the xdg window geometry when the window sets one, otherwise its surface.
        const auto     goal = window->size(Desktop::View::IGeometric::GEOMETRIC_GOAL);
        const Vector2D size{std::floor(std::max(0.0, goal.x)), std::floor(std::max(0.0, goal.y))};
        const auto     content = geometry->w > 0 && geometry->h > 0 ? geometry->size() : surface->m_current.size;
        return differs(surface->m_current.ackedSize, size) && differs(content, size);
    }
}
