#include "Suspension.hpp"
#include "Hooks.hpp"
#include "Hyprland.hpp"
#include "PrivateAccess.hpp"

#include <hyprland/src/protocols/XDGShell.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/event/EventBus.hpp>
#include <hyprland/src/managers/eventLoop/EventLoopManager.hpp>
#endif

#include <algorithm>
#include <optional>
#include <vector>

namespace hyprmasq::suspension {
    // A held toplevel, which its holds share. Once the last one ends, it is told what Hyprland told it last.
    struct SHeld {
        WP<CXDGToplevelResource> toplevel;
        bool                     suspended = false; // what Hyprland told it last
        // Released after the destructor has told the toplevel.
        std::optional<CHookClaim> hooks;
        ~SHeld();
    };

    namespace {
        // The xdg_wm_base version that has XDG_TOPLEVEL_STATE_SUSPENDED. Hyprland tells older toplevels nothing.
        constexpr int SUSPENDED_SINCE = 6;

        // The hooked function, see SPinned at the end of this file.
        using SetSuspended                        = uint32_t (CXDGToplevelResource::*)(bool);
        HookFn<SetSuspended> originalSetSuspended = nullptr;
        // Every held toplevel. An entry expires with its last hold.
        std::vector<std::weak_ptr<SHeld>> held;

        bool told(const CXDGToplevelResource& toplevel) {
            return std::ranges::find(toplevel.m_pendingApply.states, XDG_TOPLEVEL_STATE_SUSPENDED) != toplevel.m_pendingApply.states.end();
        }

        // The xdg toplevel of a Wayland window, through the xdg role of its surface.
        SP<CXDGToplevelResource> toplevelOf(const PHLWINDOW& window) {
            const auto surface = window && !hl::isX11(window) ? window->resource() : nullptr;
            if (!surface || !surface->m_role || surface->m_role->role() != SURFACE_ROLE_XDG_SHELL)
                return nullptr;
            const auto xdg = sc<CXDGSurfaceRole*>(surface->m_role.get())->m_xdgSurface.lock();
            return xdg ? xdg->m_toplevel.lock() : nullptr;
        }

        std::shared_ptr<SHeld> heldOf(const CXDGToplevelResource* toplevel) {
            std::erase_if(held, [](const auto& entry) { return entry.expired(); });
            for (const auto& entry : held) {
                auto locked = entry.lock();
                if (locked && !locked->toplevel.expired() && locked->toplevel.get() == toplevel)
                    return locked;
            }
            return nullptr;
        }

#if HYPRMASQ_HYPRLAND >= 58
        // Hyprland main tells a window whether it is suspended as CWindow::moveToWorkspace moves it, before the layout
        // gives it its size on the new workspace. CXDGToplevelResource::setSuspeneded schedules an xdg_surface.configure
        // for a toplevel of an xdg_wm_base older than version 6 too, which has no such state, without the
        // xdg_toplevel.configure that a state comes in. The size's xdg_surface.configure is that same scheduled one, so it
        // goes out before the xdg_toplevel.configure with the size: the app acks it with its old size, and gets the new
        // size without a configure that applies it. It keeps its old size, smaller than the window, which Hyprland then
        // draws centred in it, and input to a point of the window can miss it. Once both have gone out, such a toplevel
        // gets the size it was last given again, in a configure of its own.
        CHyprSignalListener                   moved;
        std::vector<WP<CXDGToplevelResource>> unsized;
        UP<SEventLoopDoLaterLock>             resend;

        void resendSize(const PHLWINDOW& window) {
            const auto toplevel = toplevelOf(window);
            if (!toplevel || !wireOf(*toplevel) || wireOf(*toplevel)->version() >= SUSPENDED_SINCE)
                return;
            unsized.emplace_back(toplevel);
            if (resend)
                return;
            // Runs once Hyprland has handled the current batch of events, after the configure that the move scheduled.
            resend = g_pEventLoopManager->doLaterLock([] {
                resend.reset();
                for (const auto& weak : std::exchange(unsized, {})) {
                    const auto t       = weak.lock();
                    const auto w       = t ? t->m_window.lock() : nullptr;
                    const auto surface = t ? t->m_owner.lock() : nullptr;
                    if (w && hl::mapped(w) && surface && surface->m_mapped && t->m_pendingApply.size.x > 0 && t->m_pendingApply.size.y > 0)
                        w->backend().configure(CBox{{}, t->m_pendingApply.size}, w->m_monitor.lock(), true);
                }
            });
        }
#endif

        // Hyprland's CWindow::setSuspended calls this when its own state of the window changes. A held toplevel is not
        // told, and the state is kept for when the last hold ends.
        uint32_t setSuspended(CXDGToplevelResource* self, bool suspend) {
            if (const auto entry = heldOf(self)) {
                entry->suspended = suspend;
                suspend          = false;
            }
            return originalSetSuspended(self, suspend);
        }
    }

    // The entry has expired by now, so the hook passes the call on.
    SHeld::~SHeld() {
        const auto t = toplevel.lock();
        if (!t || !suspended || told(*t))
            return;
        // A configure goes out to a mapped window. One that is unmapped gets the state with its next configure, as it
        // maps again. Hyprland emits a window's unmap, in which a hold can end, as a session's does when its socket
        // closes with it, before it clears m_isMapped, but a toplevel that stays, unmapped by a commit without a buffer,
        // has its xdg surface unmapped by then.
        const auto window  = t->m_window.lock();
        const auto surface = t->m_owner.lock();
        if (window && hl::mapped(window) && surface && surface->m_mapped)
            t->setSuspeneded(true);
        else
            t->m_pendingApply.states.push_back(XDG_TOPLEVEL_STATE_SUSPENDED);
    }

    CAwake::CAwake(const PHLWINDOW& window) {
        const auto toplevel = toplevelOf(window);
        if (!toplevel || !wireOf(*toplevel) || wireOf(*toplevel)->version() < SUSPENDED_SINCE || (m_held = heldOf(toplevel.get())))
            return;
        // Without the hook, Hyprland would tell the toplevel again whenever its state changes.
        auto claim = hooks::suspension.claim();
        if (!claim)
            return;
        const bool suspended = told(*toplevel);
        // Before the entry exists, so that the hook passes the call on. The configure goes out once Hyprland has
        // handled the current batch of events.
        if (suspended)
            toplevel->setSuspeneded(false);
        m_held            = std::make_shared<SHeld>();
        m_held->toplevel  = toplevel;
        m_held->suspended = suspended;
        m_held->hooks     = std::move(*claim);
        held.push_back(m_held);
    }

    void init(void* handle) {
        hooks::suspension.add(
            defineHook<SetSuspended, &setSuspended>(handle, "_ZN20CXDGToplevelResource13setSuspenededEb", "CXDGToplevelResource::setSuspeneded(bool)", originalSetSuspended));
#if HYPRMASQ_HYPRLAND >= 58
        moved = Event::bus()->m_events.window.moveToWorkspace.listen([](PHLWINDOW window, PHLWORKSPACE) { resendSize(window); });
#endif
    }

    void shutdown() {
#if HYPRMASQ_HYPRLAND >= 58
        moved.reset();
        resend.reset();
        unsized.clear();
#endif
    }
}

template struct hyprmasq::SPinned<hyprmasq::suspension::SetSuspended, &CXDGToplevelResource::setSuspeneded>;
