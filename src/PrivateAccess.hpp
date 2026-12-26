#pragma once

#include "HyprlandVersion.hpp"

#include <hyprland/src/desktop/DesktopTypes.hpp>
#include <hyprland/src/helpers/math/Math.hpp>
#include <hyprland/src/helpers/memory/Memory.hpp>
#include <hyprland/src/helpers/time/Time.hpp>

#include <cstdint>
#include <deque>
#include <functional>
#include <optional>
#include <string>
#include <unordered_set>
#include <utility>
#include <vector>

#include <xcb/xcb.h>

class CExtDataControlDeviceV1;
class CExtDataDevice;
class CExtDataDeviceProtocol;
class CFunctionHook;
class CIdleNotifyProtocol;
class CPointerConstraint;
class CPointerConstraintController;
class CPointerConstraintState;
class CPrimarySelectionDevice;
class CRelativePointer;
class CRelativePointerProtocol;
class CSurfaceStateQueue;
class CPrimarySelectionProtocol;
class CDataDeviceWLRProtocol;
class CWLDataDeviceProtocol;
class CWLDataDeviceResource;
class CWLKeyboardResource;
class CWLPointerResource;
class CWLRDataDevice;
class CWLSurfaceResource;
class CWlDataDevice;
class CXCursorManager;
class CXDGActivationProtocol;
class CXDGActivationToken;
class CXDGToplevelResource;
class CXdgActivationTokenV1;
class CXdgActivationV1;
class CXdgToplevel;
class CZwlrDataControlDeviceV1;
class CZwpPrimarySelectionDeviceV1;
class IDataDevice;
class IDataSource;
class IKeyboard;
struct SSurfaceState;
struct wl_client;
struct wl_resource;
#if HYPRMASQ_HYPRLAND >= 58
namespace Plugins {
    class CHookSystem;
}
namespace XWayland {
    class CXWM;
    class CXWaylandSurface;
    struct SXSelection;
}
#else
class CHookSystem;
class CXWM;
class CXWaylandSurface;
struct SXSelection;
#endif
namespace Desktop::Rule {
    class CWindowRuleApplicator;
}
namespace Desktop::View {
    class CX11Backend;
}
namespace Pointer::Cursor {
    class CCursorManager;
}
namespace Render {
    class CRenderContext;
    class IHyprRenderer;
    struct SSurfaceBufferUse;
    struct SWindowRenderPresentation;
    enum eRenderPassMode : uint8_t;
}
namespace Render::GL {
    class CHyprGLRenderer;
}

// The private and protected members of Hyprland's classes that the plugin reaches, for want of an API. Each binds the
// plugin to the pinned Hyprland's layout of its class, or to a function's signature. PrivateAccess.cpp reaches them
// through explicit instantiations, which may name private members, without redefining access specifiers around the
// includes, and names the type of each, so that the build fails once one changes. When the pin moves, check that each
// still means what the Hyprland source named with it says. Main thread only.
namespace hyprmasq {
#if HYPRMASQ_HYPRLAND >= 58
    // The classes that Hyprland main moved into namespaces, by the names that the release gives them.
    using Plugins::CHookSystem;
    using XWayland::CXWM;
    using XWayland::CXWaylandSurface;
    using XWayland::SXSelection;
#endif

    // Seat, src/protocols/core/Seat.hpp.
    // CWLKeyboardResource::m_currentSurface and CWLPointerResource::m_currentSurface: the surface that a keyboard or
    // pointer resource sends its events to.
    WP<CWLSurfaceResource>& surfaceOf(CWLKeyboardResource& keyboard);
    WP<CWLSurfaceResource>& surfaceOf(CWLPointerResource& pointer);
    // CWLPointerResource::m_pressedButtons: the buttons that a pointer resource releases when it leaves its surface,
    // outside Hyprland's own drags.
    std::vector<uint32_t>& pressedOf(CWLPointerResource& pointer);

    // Keyboards, src/devices/IKeyboard.hpp.
    // IKeyboard::m_pressed: the keys that a keyboard device holds. Hyprland updates them for every key, before it sends
    // the key to the seat or to an input method's keyboard grab, and drops them with the device. Its getKeysFromAllKBs()
    // leaves out keys held through a grab, and keeps a key pressed before a grab started and released during it.
    // Hyprland drops the keys of a keyboard that is disabled or lacks input permission, so those do not count.
    std::vector<uint32_t>& keysOf(IKeyboard& keyboard);

    // Data devices, src/protocols/core/DataDevice.hpp, and their wire resources, which hyprwayland-scanner generates into
    // protocols/wayland.hpp.
    // CWLDataDeviceResource::m_resource: a data device's wire resource.
    SP<CWlDataDevice>& wireOf(CWLDataDeviceResource& device);
    // CWLDataDeviceProtocol::m_devices: every data device.
    std::vector<SP<CWLDataDeviceResource>>& devicesOf(CWLDataDeviceProtocol& protocol);
    // CWLDataDeviceProtocol::sendSelectionToDevice: sends a data device a selection, or none, through Hyprland's offers.
    void sendTo(CWLDataDeviceProtocol& protocol, SP<IDataDevice> device, SP<IDataSource> source);
    // CWlDataDevice::requests.startDrag and .setSelection: the handlers of a data device's start_drag and set_selection.
    using StartDrag    = std::function<void(CWlDataDevice*, wl_resource*, wl_resource*, wl_resource*, uint32_t)>;
    using SetSelection = std::function<void(CWlDataDevice*, wl_resource*, uint32_t)>;
    StartDrag& startDragOf(CWlDataDevice& wire);
    SetSelection& setSelectionOf(CWlDataDevice& wire);

    // Primary selection devices, src/protocols/PrimarySelection.hpp, and their wire resources, which
    // hyprwayland-scanner generates into protocols/primary-selection-unstable-v1.hpp.
    // CPrimarySelectionDevice::m_resource: a primary selection device's wire resource.
    SP<CZwpPrimarySelectionDeviceV1>& wireOf(CPrimarySelectionDevice& device);
    // CPrimarySelectionProtocol::m_devices: every primary selection device.
    std::vector<SP<CPrimarySelectionDevice>>& devicesOf(CPrimarySelectionProtocol& protocol);
    // CPrimarySelectionProtocol::sendSelectionToDevice: sends a primary selection device a selection, or none.
    void sendTo(CPrimarySelectionProtocol& protocol, SP<CPrimarySelectionDevice> device, SP<IDataSource> source);
    // CZwpPrimarySelectionDeviceV1::requests.setSelection: the handler of a primary selection device's set_selection.
    using SetPrimarySelection = std::function<void(CZwpPrimarySelectionDeviceV1*, wl_resource*, uint32_t)>;
    SetPrimarySelection& setSelectionOf(CZwpPrimarySelectionDeviceV1& wire);

    // Data-control devices, src/protocols/DataDeviceWlr.hpp and ExtDataDevice.hpp, and their wire resources, which
    // hyprwayland-scanner generates into protocols/wlr-data-control-unstable-v1.hpp and ext-data-control-v1.hpp. Clipboard
    // managers use them, and so does Wine. Hyprland sends each the user's selections whatever has the focus.
    // CWLRDataDevice::m_resource and CExtDataDevice::m_resource: a data-control device's wire resource.
    SP<CZwlrDataControlDeviceV1>& wireOf(CWLRDataDevice& device);
    SP<CExtDataControlDeviceV1>& wireOf(CExtDataDevice& device);
    // CDataDeviceWLRProtocol::m_devices and CExtDataDeviceProtocol::m_devices: every data-control device.
    std::vector<SP<CWLRDataDevice>>& devicesOf(CDataDeviceWLRProtocol& protocol);
    std::vector<SP<CExtDataDevice>>& devicesOf(CExtDataDeviceProtocol& protocol);
    // CDataDeviceWLRProtocol::sendSelectionToDevice and CExtDataDeviceProtocol::sendSelectionToDevice: sends a data-control
    // device a clipboard, or none.
    void sendTo(CDataDeviceWLRProtocol& protocol, SP<CWLRDataDevice> device, SP<IDataSource> source);
    void sendTo(CExtDataDeviceProtocol& protocol, SP<CExtDataDevice> device, SP<IDataSource> source);
    // CZwlrDataControlDeviceV1::requests.setSelection and CExtDataControlDeviceV1::requests.setSelection: the handler of a
    // data-control device's set_selection.
    using SetWlrSelection = std::function<void(CZwlrDataControlDeviceV1*, wl_resource*)>;
    using SetExtSelection = std::function<void(CExtDataControlDeviceV1*, wl_resource*)>;
    SetWlrSelection& setSelectionOf(CZwlrDataControlDeviceV1& wire);
    SetExtSelection& setSelectionOf(CExtDataControlDeviceV1& wire);

    // xdg toplevels, src/protocols/XDGShell.hpp, and their wire resources, which hyprwayland-scanner generates into
    // protocols/xdg-shell.hpp.
    // CXDGToplevelResource::m_resource: a toplevel's wire resource, whose version tells which states it takes.
    SP<CXdgToplevel>& wireOf(CXDGToplevelResource& toplevel);

    // xdg-activation, src/protocols/XDGActivation.hpp, and its wire resources, which hyprwayland-scanner generates into
    // protocols/xdg-activation-v1.hpp.
    // CXDGActivationProtocol::m_managers: every activation manager that a client bound. m_tokens: every token request
    // that its client has not destroyed, newest last.
    std::vector<UP<CXdgActivationV1>>& managersOf(CXDGActivationProtocol& protocol);
    std::vector<UP<CXDGActivationToken>>& tokensOf(CXDGActivationProtocol& protocol);
    // CXDGActivationToken::m_resource: a token request's wire resource. m_serial: the serial that its set_serial named,
    // or 0.
    SP<CXdgActivationTokenV1>& wireOf(CXDGActivationToken& token);
    uint32_t& serialOf(CXDGActivationToken& token);
    // CXDGActivationProtocol::m_sentTokens: the newest token that Hyprland sent an app, and the client it went to.
    std::optional<std::pair<std::string, wl_client*>> newestSentToken(CXDGActivationProtocol& protocol);
    // Removes a token from CXDGActivationProtocol::m_sentTokens, as Hyprland's activate does once a token is presented.
    void spendSentToken(CXDGActivationProtocol& protocol, const std::string& token);
    // CXdgActivationV1::requests.getActivationToken and CXdgActivationTokenV1::requests.commit: the handlers of a
    // manager's get_activation_token and of a token request's commit, which sends the token.
    using GetActivationToken = std::function<void(CXdgActivationV1*, uint32_t)>;
    using CommitToken        = std::function<void(CXdgActivationTokenV1*)>;
    GetActivationToken& getActivationTokenOf(CXdgActivationV1& manager);
    CommitToken& commitOf(CXdgActivationTokenV1& wire);
    // CXdgActivationV1::requests.activate: the handler of a manager's activate, with which an app presents a token for a
    // surface.
    using ActivateToken = std::function<void(CXdgActivationV1*, const char*, wl_resource*)>;
    ActivateToken& activateOf(CXdgActivationV1& manager);

    // The X window manager, src/xwayland/XWM.hpp.
    // CXWM::m_clipboard and CXWM::m_primarySelection: its X selections.
    SXSelection& clipboardOf(CXWM& wm);
    SXSelection& primaryOf(CXWM& wm);
    // CXWM::getSelection: the X selection of an atom, or null.
    SXSelection* selectionOf(CXWM& wm, xcb_atom_t atom);
    // CXWM::getConnection: its connection to the X server, or null. The window manager redirects the restacking of
    // managed windows by other clients to itself, but not its own.
    xcb_connection_t* connectionOf(CXWM& wm);

    // The cursor manager, src/pointer/cursor/CursorManager.hpp.
    // CCursorManager::m_xcursor, m_size and m_cursorScale: the XCursor theme that Hyprland loaded, its size and scale.
    UP<CXCursorManager>& xcursorOf(Pointer::Cursor::CCursorManager& manager);
    int& cursorSizeOf(Pointer::Cursor::CCursorManager& manager);
    float& cursorScaleOf(Pointer::Cursor::CCursorManager& manager);

    // Window rules, src/desktop/rule/windowRule/WindowRuleApplicator.hpp.
    // CWindowRuleApplicator::m_window: the window whose rules an applicator reads.
    PHLWINDOWREF& windowOf(Desktop::Rule::CWindowRuleApplicator& applicator);

    // Windows, src/desktop/view/window/Window.hpp and X11Backend.hpp.
    // CWindow::m_requestSuppression.activateFocusOnly: whether the window's activation requests only mark it urgent.
    bool& activateFocusOnlyOf(Desktop::View::CWindow& window);
    // CX11Backend::m_pendingReportedSize: the size Hyprland last configured an X11 window to, until the window takes it.
    std::optional<Vector2D>& pendingReportedSizeOf(Desktop::View::CX11Backend& backend);
    // CX11Backend::m_xwaylandSurface: an X11 window's XWayland surface, with its X window, override-redirect flag and
    // window types.
    WP<CXWaylandSurface>& xwaylandSurfaceOf(Desktop::View::CX11Backend& backend);

    // Idle notifications, src/protocols/IdleNotify.hpp.
    // CIdleNotifyProtocol::isInhibited: whether an idle inhibitor holds off the notifications that obey inhibitors, as
    // CIdleNotifyProtocol::setInhibit last set it.
    bool& inhibitedOf(CIdleNotifyProtocol& protocol);

    // Surface states, src/protocols/types/SurfaceStateQueue.hpp.
    // CSurfaceStateQueue::m_queue: the commits of a surface that are not applied yet, the oldest first, each with what it
    // waits for in its lockMask.
    const std::deque<UP<SSurfaceState>>& statesOf(const CSurfaceStateQueue& queue);

    // Relative pointers, src/protocols/RelativePointer.hpp.
    // CRelativePointerProtocol::m_relativePointers: every relative pointer, each of the Wayland client that made it.
    // Hyprland's sendRelativeMotion sends only to those of the client with the real pointer focus.
    std::vector<UP<CRelativePointer>>& relativePointersOf(CRelativePointerProtocol& protocol);

    // Pointer constraints, src/protocols/PointerConstraints.hpp and src/managers/input/PointerConstraintController.hpp.
    // CPointerConstraint::m_state: whether the constraint is active, and whether one of the one-shot lifetime has ended,
    // which stays with its surface until its client destroys it.
    CPointerConstraintState& stateOf(CPointerConstraint& constraint);
    // CPointerConstraintController::m_native: the constraint of the surface with the user's pointer and keyboard focus,
    // the only one that Hyprland activates, enforces on the user's pointer and deactivates as that focus moves. The
    // plugin activates the lock of a driven window itself, see SSession::syncLock, which Hyprland then neither enforces
    // nor ends, since CPointerConstraint::activate() and deactivate() only send the lock's events and keep its state.
    WP<CPointerConstraint>& nativeOf(CPointerConstraintController& controller);

    // The renderer, src/render/Renderer.hpp.
    // IHyprRenderer::renderWindow, protected: draws a window into the render of ctx, presented as presentation says.
    void renderWindow(Render::IHyprRenderer& renderer, Render::CRenderContext& ctx, PHLWINDOW window, PHLMONITOR monitor, const Render::SWindowRenderPresentation& presentation,
                      const Time::steady_tp& time, bool decorate, Render::eRenderPassMode mode, bool ignorePosition, bool standalone);

    // The function hooks of plugins, src/plugins/HookSystem.hpp.
    // CHookSystem::m_activeHooks: the addresses of the functions that a plugin has hooked, which CFunctionHook::hook()
    // refuses to hook again.
    std::unordered_set<uint64_t>& activeHooksOf(CHookSystem& system);
    // CFunctionHook::m_launchTrampolineAddr and m_landTrampolineAddr: the code that hook() writes for a hook, which jumps
    // to the replacement, and the original's first instructions and a jump to the rest. hook() takes new memory for them
    // each time, which Hyprland never frees, and unhook() resets these without freeing it. m_hookLen and m_originalBytes:
    // the function's first bytes that hook() replaced with a jump, and m_active whether that jump is in place.
    void*& launchTrampolineOf(CFunctionHook& hook);
    void*& landTrampolineOf(CFunctionHook& hook);
    size_t& hookLenOf(CFunctionHook& hook);
    std::vector<unsigned char>& originalBytesOf(CFunctionHook& hook);
    bool& activeOf(CFunctionHook& hook);

    // The GL renderer, src/render/GLRenderer.hpp.
    // CHyprGLRenderer::m_pendingBufferUses: the client buffers that full fake renders, as captures are, and aborted renders
    // drew, which the renderer holds until the end of its next render of a monitor.
    std::vector<Render::SSurfaceBufferUse>& pendingBufferUsesOf(Render::GL::CHyprGLRenderer& renderer);
}
