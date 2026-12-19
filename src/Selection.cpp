#include "Selection.hpp"
#include "Eis.hpp"
#include "HeldText.hpp"
#include "Hooks.hpp"
#include "PrivateAccess.hpp"
#include "Wine.hpp"
#include "X11.hpp"
#include "Hyprland.hpp"
#include "SeatState.hpp"

#include <hyprland/src/Compositor.hpp>
#include <hyprland/src/config/ConfigValue.hpp>
#include <hyprland/src/config/values/types/IntValue.hpp>
#include <hyprland/src/debug/log/Logger.hpp>
#include <hyprland/src/devices/IPointer.hpp>
#include <hyprland/src/devices/ITouch.hpp>
#include <hyprland/src/event/EventBus.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#endif
#include <hyprland/src/protocols/DataDeviceWlr.hpp>
#include <hyprland/src/protocols/ExtDataDevice.hpp>
#include <hyprland/src/protocols/PrimarySelection.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
#include <hyprland/src/protocols/core/DataDevice.hpp>
#include <hyprland/src/xwayland/Server.hpp>
#include <hyprland/src/xwayland/XWayland.hpp>

#include <algorithm>
#include <array>
#include <format>
#include <functional>
#include <map>
#include <memory>
#include <optional>
#include <ranges>
#include <vector>

namespace hyprmasq::selection {
#if HYPRMASQ_HYPRLAND >= 58
    using XWayland::HYPRATOMS;
#endif

    namespace {
        enum eKind : uint8_t {
            CLIPBOARD,
            PRIMARY,
        };

        // Which selection of a kind an app has: the user's, as Hyprland gives it, the agent's, or none.
        enum class eView : uint8_t {
            USER,
            AGENT,
            NONE,
        };

        // An app that emulated input reached, while it is connected.
        struct SClient {
            wl_listener     destroyed{};
            wl_client*      client = nullptr;
            Time::steady_tp agentAt{}, userAt{}; // the last input from the agent and from the user
            bool            agentInput = false, userInput = false;
            // It reads and writes the clipboard for its Wine prefix through data-control, see keepers().
            bool keeper = false;
            // What it was last given of each kind, and for the agent's, at which generation of offers.
            std::array<eView, 2> views{eView::USER, eView::USER};
            uint64_t             generation = 0;
        };
        std::map<wl_client*, std::unique_ptr<SClient>> clients;

        // The agent's selections.
        struct SSlot {
            WP<IDataSource>     source;
            wl_client*          owner = nullptr; // the app whose source it is
            SP<IDataSource>     held;            // the plugin's own source, when it is that
            CHyprSignalListener destroy;
        };
        std::array<SSlot, 2> slots;
        // The last text that the agent's clipboard became, and its serial.
        WP<heldtext::CHeldText> heldText;
        uint64_t                heldSerial = 0;
        // The last copy that an app made the agent's clipboard, its serial and the pid of its app.
        WP<IDataSource> copySource;
        uint64_t        copySerial = 0;
        pid_t           copyPid    = 0;

        // Rises whenever Hyprland may have marked the offers it sent dead, or sent another selection: after a change of
        // the real focus or of a selection, and of the agent's.
        uint64_t generation = 1;

        // Hyprland has no hook that tells whose input a set_selection follows, so the plugin wraps the set_selection
        // handlers of data devices and primary selection devices.
        CHandlerWraps<CWLDataDeviceResource, CWlDataDevice, SetSelection>                         wrappedData{wireOf, setSelectionOf};
        CHandlerWraps<CPrimarySelectionDevice, CZwpPrimarySelectionDeviceV1, SetPrimarySelection> wrappedPrimary{wireOf, setSelectionOf};
        CHandlerWraps<CWLRDataDevice, CZwlrDataControlDeviceV1, SetWlrSelection>                  wrappedWlr{wireOf, setSelectionOf};
        CHandlerWraps<CExtDataDevice, CExtDataControlDeviceV1, SetExtSelection>                   wrappedExt{wireOf, setSelectionOf};

        std::array<CHyprSignalListener, 4>                                                        seatListeners;
        CHyprSignalListener                                                                       userButton, userTouch;
        wl_event_source*                                                                          touched   = nullptr;
        wl_event_source*                                                                          refresher = nullptr;

        // Private members of the window manager, see SPinned at the end of this file.
        using SetClipboard                                = void (CXWM::*)(SXSelection&);
        using SelectionOwner                              = bool (CXWM::*)(xcb_xfixes_selection_notify_event_t*);
        using SelectionRequest                            = void (CXWM::*)(xcb_selection_request_event_t*);
        HookFn<SetClipboard>     originalSetClipboard     = nullptr;
        HookFn<SelectionOwner>   originalSelectionOwner   = nullptr;
        HookFn<SelectionRequest> originalSelectionRequest = nullptr;
        // The X window that owns an X selection that stayed the agent's, per kind, or 0.
        std::array<uint32_t, 2> keptOwners{};
        // The driven window whose app made the X CLIPBOARD that stayed the agent's, until the user's input to that app ends
        // the copy, see endXCopy().
        PHLWINDOWREF keptCopyOf;
        // Keeps the hooks while a selection stays the agent's: the socket whose input made it may be idle by then.
        std::optional<CHookClaim> keptHooks;
        // Keeps them while the agent's input decides whose a new X selection is, see agentSelects(): an X11 app takes a
        // selection when it gets to the input that makes it, which can be long after the input, once the socket and its
        // input hooks are idle. And when another socket closed, the check after it.
        std::optional<CHookClaim> attributingHooks;
        wl_event_source*          attributionCheck = nullptr;

        // The agent's text, or none, lent to the app of an X11 window for the agent's paste. X apps paste the X CLIPBOARD,
        // which Hyprland's window manager owns for the user's Wayland clipboard, and a request for it names the window that
        // asks. So the window manager stays its owner, the app of the window gets the agent's text, see
        // selectionRequest(), and every other X app what it gets without the plugin.
        struct SLoan {
            PHLWINDOWREF window;
            CHookClaim   hooks;
            // Tells of the user's touch before it reaches the app, as touchHooks does. Without it, right after.
            std::optional<CHookClaim> touchHooks;
            // The last input to the app was the user's, so it gets their clipboard until the agent's next.
            bool userLast = false;
            // Without a text: the agent's own copy in the app has ended, and its pastes there get nothing.
            bool empty = false;
        };
        std::optional<SLoan> loan;

        // Whether the window manager may become, or is, the owner of the X CLIPBOARD that owner has, without ending a copy
        // of the user's: an X app that loses the selection drops its copy, and nothing gives it back.
        bool lendable(xcb_window_t owner) {
            return owner == XCB_WINDOW_NONE || owner == clipboardOf(*hl::xwayland()->m_wm).window || owner == keptOwners[CLIPBOARD];
        }

        // Makes the window manager the owner of the X CLIPBOARD, also again, which X apps hear of.
        bool takeClipboard() {
            auto& sel = clipboardOf(*hl::xwayland()->m_wm);
            // Wine asks for the types of the new owner's selection at once and keeps the answer, and Hyprland answers none
            // while no X window has the real keyboard focus. So it tells the apps once more when one gets it, as it does
            // after each change of the user's clipboard, or the user could not paste in Wine until they copy again.
            sel.notifyOnFocus = true;
            if (!x11::takeSelection(HYPRATOMS["CLIPBOARD"], sel.window))
                return false;
            keptCopyOf.reset();
            return true;
        }

        // Tells X apps that the X CLIPBOARD has changed, as it has for the app of the loan when the agent's text takes the
        // place of the user's clipboard or the other way round: GTK remembers the types of a selection until then.
        void announceLoan() {
            if (!hl::xwayland() || !hl::xwayland()->m_wm)
                return;
            const auto atom   = HYPRATOMS["CLIPBOARD"];
            const auto window = clipboardOf(*hl::xwayland()->m_wm).window;
            // Not once an X app has taken it, which the window manager may not have heard of yet.
            if (x11::selectionOwner(atom) == window)
                takeClipboard();
        }

        void endLoan() {
            if (!loan)
                return;
            loan.reset();
            announceLoan();
        }

        // Whose input reached the app of the loan last.
        void loanFollow(bool user) {
            if (!loan || loan->userLast == user)
                return;
            loan->userLast = user;
            announceLoan();
        }

        // Records the owner of an X selection that stays the agent's, or 0. Called from the hooks, which hooks::x11Input
        // has installed while emulated input reaches an X11 window.
        void keep(eKind kind, uint32_t owner) {
            keptOwners[kind] = owner;
            if (kind == CLIPBOARD) {
                x11::CWaitBudget budget;
                const auto&      windows = Desktop::windowState()->windows();
                const auto       of =
                    owner ? std::ranges::find_if(windows, [&](const auto& w) { return w && hl::isX11(w) && socketState(w) && x11::ownsWindow(w, owner); }) : windows.end();
                keptCopyOf = of == windows.end() ? nullptr : *of;
            }
            if (keptOwners[CLIPBOARD] || keptOwners[PRIMARY]) {
                if (!keptHooks)
                    if (auto claim = hooks::x11Selection.claim())
                        keptHooks = std::move(*claim);
            } else
                keptHooks.reset();
        }

        SClient* find(wl_client* client) {
            const auto it = clients.find(client);
            return it == clients.end() ? nullptr : it->second.get();
        }

        pid_t pidOf(wl_client* client) {
            pid_t pid = 0;
            wl_client_get_credentials(client, &pid, nullptr, nullptr);
            return pid;
        }

        // Whether two clients are one app to the clipboard, as the processes of a Wine prefix are.
        bool sameApp(wl_client* a, wl_client* b) {
            return a == b || (a && b && wine::known(pidOf(a)) && wine::together(pidOf(a), pidOf(b)));
        }

        // Calls use with the client of every data-control device.
        template <typename Use>
        void eachControl(Use&& use) {
            if (PROTO::dataWlr)
                for (const auto& device : devicesOf(*PROTO::dataWlr))
                    if (device)
                        use(device->client());
            if (PROTO::extDataDevice)
                for (const auto& device : devicesOf(*PROTO::extDataDevice))
                    if (device)
                        use(device->client());
        }

        // The clients that keep the clipboard for the client's app. A Wine app on Wayland pastes the clipboard of its
        // prefix, not the offers that its own client gets: the prefix's desktop process reads Hyprland's clipboard through
        // data-control, as a clipboard manager does, and writes what the app copies there. That is the user's clipboard, so
        // while the agent's input is in the app, the desktop process gets the agent's instead. None for other apps.
        std::vector<wl_client*> keepers(wl_client* client) {
            std::vector<wl_client*> found;
            if (!client || client == x11::xwaylandClient() || !wine::known(pidOf(client)))
                return found;
            eachControl([&](wl_client* other) {
                if (sameApp(client, other) && !std::ranges::contains(found, other))
                    found.push_back(other);
            });
            return found;
        }

        // Whether test holds for the client, or for a driven client of the app whose clipboard it keeps.
        bool inApp(const SClient& c, bool (*test)(wl_client*)) {
            return test(c.client) || (c.keeper && std::ranges::any_of(clients, [&](const auto& entry) { return test(entry.first) && sameApp(entry.first, c.client); }));
        }

        // Whose a selection is that the client sets now: the agent's when the client has a driven window and got the
        // agent's input after the user's last, if any.
        bool agentSelects(wl_client* client) {
            const auto* c = find(client);
            return c && c->agentInput && inApp(*c, drivesClient) && (!c->userInput || c->agentAt > c->userAt);
        }

        // Whether the user's clipboard is a copy that the client made through data-control.
        bool madeUserCopy(wl_client* client) {
            const auto source = hl::seat()->m_selection.currentSelection.lock();
            if (const auto* wlr = dynamic_cast<const CWLRDataSource*>(source.get()))
                return wlr->m_device && wlr->m_device->client() == client;
            if (const auto* ext = dynamic_cast<const CExtDataSource*>(source.get()))
                return ext->m_device && ext->m_device->client() == client;
            return false;
        }

        // Holds the X selection hooks while the agent's input decides Hyprland's X selections.
        void attributionFollow() {
            auto* server = x11::xwaylandClient();
            if (!server || !agentSelects(server))
                attributingHooks.reset();
            else if (!attributingHooks)
                if (auto claim = hooks::x11Selection.claim())
                    attributingHooks = std::move(*claim);
        }

        // Which selection of the kind the client should have now, or with keyboard or pointer, once emulated input has
        // those. The clipboard follows the keyboard and the primary selection the pointer, as Hyprland gives them, and the
        // primary selection pastes with keys too: the user's where the user's focus is and emulated input's is not,
        // otherwise the agent's. A client with emulated input's keyboard and the user's pointer, as a lease keeps it, gets
        // no primary selection, which either might paste. A client that keeps the clipboard of a Wine prefix gets it as the
        // prefix's windows should, but for a copy that the user made there: the prefix has one clipboard, which the agent's
        // would replace for the user too. Wine has no primary selection.
        eView wanted(const SClient& c, eKind kind, bool keyboard, bool pointer) {
            auto* client = c.client;
            if (c.keeper) {
                const auto focused = hl::seatState().keyboardFocus.lock();
                const bool agents  = keyboard || inApp(c, emulatedKeyboardOn) || !focused || !sameApp(focused->client(), client);
                return kind == CLIPBOARD && agents && !madeUserCopy(client) ? eView::AGENT : eView::USER;
            }
            keyboard |= emulatedKeyboardOn(client);
            pointer |= emulatedPointerOn(client);
            const bool realKeyboard = sharesConnection(client, hl::seatState().keyboardFocus), realPointer = sharesConnection(client, hl::seatState().pointerFocus);
            if (kind == CLIPBOARD)
                return keyboard || !realKeyboard ? eView::AGENT : eView::USER;
            if (pointer)
                return eView::AGENT;
            if (keyboard)
                return realPointer ? eView::NONE : eView::AGENT;
            return realPointer || realKeyboard ? eView::USER : eView::AGENT;
        }

        bool userSelection(const SP<IDataSource>& source) {
            return source && (source == hl::seat()->m_selection.currentSelection.lock() || source == hl::seat()->m_selection.currentPrimarySelection.lock());
        }

        // Sends the client's devices of the kind this selection, or none, through Hyprland's own offers, which pass a
        // paste's file descriptor to the source. Hyprland's XWayland gets X selections from the window manager instead.
        void send(wl_client* client, eKind kind, const SP<IDataSource>& source) {
            if (client == x11::xwaylandClient())
                return;
            if (const auto* c = find(client); c && c->keeper) {
                if (kind == CLIPBOARD && PROTO::dataWlr)
                    for (const auto& device : std::vector{devicesOf(*PROTO::dataWlr)})
                        if (device && device->client() == client && wireOf(*device) && wireOf(*device)->resource())
                            sendTo(*PROTO::dataWlr, device, source);
                if (kind == CLIPBOARD && PROTO::extDataDevice)
                    for (const auto& device : std::vector{devicesOf(*PROTO::extDataDevice)})
                        if (device && device->client() == client && wireOf(*device) && wireOf(*device)->resource())
                            sendTo(*PROTO::extDataDevice, device, source);
                return;
            }
            if (kind == CLIPBOARD && PROTO::data) {
                for (const auto& device : std::vector{devicesOf(*PROTO::data)}) {
                    if (device && device->client() == client && wireOf(*device) && wireOf(*device)->resource())
                        sendTo(*PROTO::data, device, source);
                }
            }
            if (kind == PRIMARY && PROTO::primarySelection) {
                for (const auto& device : std::vector{devicesOf(*PROTO::primarySelection)}) {
                    if (device && device->client() == client && wireOf(*device) && wireOf(*device)->resource())
                        sendTo(*PROTO::primarySelection, device, source);
                }
            }
        }

        // Gives the client the selections it should have where they changed. With renew, as emulated input reaches it,
        // that is every kind, and the agent's again after Hyprland may have marked the offers of the earlier ones dead.
        // Without, it only gets the user's back where it has the agent's or none: Hyprland gives the user's on every
        // change of the real focus and selection, and an app that emulated input does not reach needs no fresh offers.
        void offer(SClient& c, bool renew, bool keyboard = false, bool pointer = false) {
            const bool fresh = c.generation == generation;
            for (auto kind : {CLIPBOARD, PRIMARY}) {
                const auto view = wanted(c, kind, keyboard, pointer);
                if (renew ? view == c.views[kind] && (view == eView::USER || fresh) : view != eView::USER || c.views[kind] == eView::USER)
                    continue;
                c.views[kind]      = view;
                const auto& seat   = hl::seat()->m_selection;
                const auto  source = view == eView::AGENT ? slots[kind].source.lock() :
                     view == eView::USER                  ? (kind == CLIPBOARD ? seat.currentSelection : seat.currentPrimarySelection).lock() :
                                                            nullptr;
                send(c.client, kind, source);
            }
            if (renew)
                c.generation = generation;
        }

        // After a change of the real focus or a selection: apps with emulated input's focus get fresh offers of the
        // agent's selections, as Hyprland marked the earlier ones dead, and apps with the agent's and the user's focus
        // the user's.
        void refresh() {
            for (const auto& [client, c] : clients)
                offer(*c, inApp(*c, emulatedKeyboardOn) || inApp(*c, emulatedPointerOn));
        }

        void changed() {
            ++generation;
            if (refresher)
                return;
            refresher = wl_event_loop_add_idle(
                hl::compositor()->m_wlEventLoop,
                [](void*) {
                    refresher = nullptr; // libwayland removes it after this call
                    refresh();
                },
                nullptr);
        }

        // The user's touch ends an app's own copy that is the agent clipboard, see userInput(), through the hook on
        // CSeatManager::sendTouchDown, before the touch reaches the app: Hyprland finds the touched surface only after its
        // touch event. Keys, buttons and focus changes come through Hyprland's events in time.
        std::optional<CHookClaim> touchHooks;
        void touchHooksFollow() {
            if (!slots[CLIPBOARD].owner)
                touchHooks.reset();
            else if (!touchHooks)
                if (auto claim = hooks::clipboard.claim())
                    touchHooks = std::move(*claim);
        }

        // Cancels a selection of the owner's that was the agent's. GTK 4 passes over every selection that it is sent while it
        // takes itself for the owner, which is until the cancel. So an app that got the user's selection back before, once
        // emulated input had left it, gets that again.
        void cancel(eKind kind, const SP<IDataSource>& source, wl_client* owner) {
            source->cancelled();
            const auto* c = find(owner);
            if (!c || c->keeper || c->views[kind] != eView::USER || wanted(*c, kind, false, false) != eView::USER)
                return;
            const auto& seat = g_pSeatManager->m_selection;
            send(owner, kind, (kind == CLIPBOARD ? seat.currentSelection : seat.currentPrimarySelection).lock());
        }

        void clear(eKind kind) {
            if (kind == CLIPBOARD && loan && !loan->empty)
                endLoan();
            slots[kind].source.reset();
            slots[kind].held.reset();
            slots[kind].destroy.reset();
            slots[kind].owner = nullptr;
            touchHooksFollow();
            changed();
        }

        // The agent's selection of the kind becomes the source of owner, or none. The one it replaces gets a cancel, as
        // Hyprland's does, unless it has become the user's since.
        void setAgent(eKind kind, const SP<IDataSource>& source, wl_client* owner) {
            auto&      slot = slots[kind];
            const auto old  = slot.source.lock();
            if (old == source)
                return;
            auto* const oldOwner = slot.owner;
            if (kind == CLIPBOARD && loan && !loan->empty)
                endLoan();
            slot.destroy.reset();
            slot.source = source;
            slot.owner  = source ? owner : nullptr;
            slot.held.reset();
            touchHooksFollow();
            // An app's own copy, not the plugin's text, which has no owner.
            if (kind == CLIPBOARD && source && owner) {
                copySource = source;
                ++copySerial;
                // The copy of a Wine app comes from the client that keeps its clipboard. It is the driven window's.
                const SClient* app = nullptr;
                for (const auto& [client, c] : clients)
                    if (!c->keeper && c->agentInput && sameApp(client, owner) && (!app || c->agentAt > app->agentAt))
                        app = c.get();
                copyPid = pidOf(app ? app->client : owner);
            }
            if (source) {
                source->markUsed();
                slot.destroy = source->m_events.destroy.listen([kind] { clear(kind); });
            }
            if (old && !userSelection(old))
                cancel(kind, old, oldOwner);
            hl::log(Log::DEBUG, "the agent's {} is {:x}", kind == CLIPBOARD ? "clipboard" : "primary selection", rc<uintptr_t>(source.get()));
            changed();
        }

        // A source that the user's input sets is not the agent's any more.
        void forget(const SP<IDataSource>& source) {
            for (auto kind : {CLIPBOARD, PRIMARY}) {
                if (source && slots[kind].source.lock() == source)
                    clear(kind);
            }
        }

        // The agent's copies in a Wine app, see keepers().
        void watchKeeper(wl_client* client) {
            const auto wrap = [client](auto& wraps, const auto& devices, auto fromResource) {
                wraps.wrap(devices, client, [client, fromResource](const auto& original, const auto&) {
                    return [client, fromResource, original](auto* r, wl_resource* sourceR) {
                        const SP<IDataSource> source = sourceR ? fromResource(sourceR) : nullptr;
                        if (!agentSelects(client)) {
                            forget(source);
                            original(r, sourceR);
                            return;
                        }
                        setAgent(CLIPBOARD, source, client);
                    };
                });
            };
            if (PROTO::dataWlr)
                wrap(wrappedWlr, devicesOf(*PROTO::dataWlr), CWLRDataSource::fromResource);
            if (PROTO::extDataDevice)
                wrap(wrappedExt, devicesOf(*PROTO::extDataDevice), CExtDataSource::fromResource);
        }

        void watch(wl_client* client) {
            if (PROTO::data) {
                wrappedData.wrap(devicesOf(*PROTO::data), client, [](const SetSelection& original, const SP<CWLDataDeviceResource>&) -> SetSelection {
                    return [original](CWlDataDevice* r, wl_resource* sourceR, uint32_t serial) {
                        const auto source = sourceR ? CWLDataSourceResource::fromResource(sourceR) : nullptr;
                        if (!agentSelects(r->client())) {
                            forget(source);
                            original(r, sourceR, serial);
                            return;
                        }
                        setAgent(CLIPBOARD, source, r->client());
                    };
                });
            }
            if (PROTO::primarySelection) {
                wrappedPrimary.wrap(devicesOf(*PROTO::primarySelection), client,
                                    [](const SetPrimarySelection& original, const SP<CPrimarySelectionDevice>&) -> SetPrimarySelection {
                                        return [original](CZwpPrimarySelectionDeviceV1* r, wl_resource* sourceR, uint32_t serial) {
                                            const auto source = sourceR ? CPrimarySelectionSource::fromResource(sourceR) : nullptr;
                                            if (!agentSelects(r->client())) {
                                                forget(source);
                                                original(r, sourceR, serial);
                                                return;
                                            }
                                            // As Hyprland, which takes none while middle-click paste is off.
                                            CConfigValue<Config::INTEGER> middleClickPaste("misc:middle_click_paste");
                                            setAgent(PRIMARY, *middleClickPaste ? source : nullptr, r->client());
                                        };
                                    });
            }
        }

        SClient& record(wl_client* client) {
            if (auto* c = find(client))
                return *c;
            auto  c              = std::make_unique<SClient>();
            auto& ref            = *c;
            ref.client           = client;
            ref.destroyed.notify = [](wl_listener* listener, void*) {
                SClient* gone = wl_container_of(listener, gone, destroyed);
                wl_list_remove(&gone->destroyed.link);
                clients.erase(gone->client);
                attributionFollow();
            };
            wl_client_add_destroy_listener(client, &ref.destroyed);
            clients.emplace(client, std::move(c));
            return ref;
        }

        // The agent's input is in the client's app, or about to be, see keepers().
        void offerKeepers(wl_client* client, bool keyboard, bool pointer) {
            for (auto* keeper : keepers(client)) {
                auto& c      = record(keeper);
                c.keeper     = true;
                c.agentInput = true;
                c.agentAt    = Time::steadyNow();
                watchKeeper(keeper);
                if (keyboard || pointer)
                    offer(c, true, keyboard, pointer);
            }
        }

        // X apps of one X server share its selections. Hyprland's window manager learns of a new owner of one, and takes
        // the selection to Wayland once it knows its types, if an X window has the real focus. An X selection that the
        // agent's input made stays within the X server: the user's selections do not change, except that one of the
        // user's that came from X goes, since X would now read it from the agent's app. The window manager offers the
        // user's selection to X again once the real keyboard focus moves to an X window. When the agent's X selection
        // loses its owner, as when its app exits, the window manager would clear the user's selection of that kind, which
        // was never the agent's.
        bool selectionOwner(CXWM* self, xcb_xfixes_selection_notify_event_t* e) {
            auto*      found = selectionOf(*self, e->selection);
            const auto kind  = found == &clipboardOf(*self) ? std::optional{CLIPBOARD} : found == &primaryOf(*self) ? std::optional{PRIMARY} : std::nullopt;
            if (!kind)
                return originalSelectionOwner(self, e);
            auto& sel = *found;
            // Once an X app has taken or cleared the CLIPBOARD, the window manager gets no requests for it. The X server is
            // asked, as the event may be of an owner from before the loan.
            if (loan && *kind == CLIPBOARD && e->owner != sel.window && x11::selectionOwner(e->selection) != sel.window)
                loan.reset();
            if (e->owner == XCB_WINDOW_NONE) {
                if (keptOwners[*kind] && sel.owner == keptOwners[*kind]) {
                    keep(*kind, 0);
                    sel.owner = 0;
                    return true;
                }
                keep(*kind, 0);
                return originalSelectionOwner(self, e);
            }
            auto*      server = x11::xwaylandClient();
            const bool agent  = e->owner != sel.window && server && agentSelects(server);
            keep(*kind, agent ? e->owner : 0);
            const bool result = originalSelectionOwner(self, e);
            if (agent) {
                sel.notifyOnFocus   = true;
                const auto& current = *kind == CLIPBOARD ? hl::seat()->m_selection.currentSelection : hl::seat()->m_selection.currentPrimarySelection;
                if (current && current->type() == DATA_SOURCE_TYPE_X11) {
                    if (*kind == CLIPBOARD)
                        hl::seat()->setCurrentSelection(nullptr);
                    else
                        hl::seat()->setCurrentPrimarySelection(nullptr);
                }
                hl::log(Log::DEBUG, "keeping the X {} of window {:x} from Wayland", *kind == CLIPBOARD ? "clipboard" : "primary selection", e->owner);
            }
            return result;
        }
        void setClipboardToWayland(CXWM* self, SXSelection& sel) {
            const auto kind = &sel == &clipboardOf(*self) ? std::optional{CLIPBOARD} : &sel == &primaryOf(*self) ? std::optional{PRIMARY} : std::nullopt;
            // Also not when the window manager has taken the selection since it asked the app for the types.
            if (kind && ((keptOwners[*kind] && sel.owner == keptOwners[*kind]) || sel.owner == sel.window))
                return;
            originalSetClipboard(self, sel);
        }

        // Hyprland gives an X app the user's clipboard, and only while an X window has the real keyboard focus.
        void selectionRequest(CXWM* self, xcb_selection_request_event_t* e) {
            const bool agents = loan && !loan->userLast;
            const auto held   = agents && !loan->empty ? heldText.lock() : nullptr;
            auto&      sel    = clipboardOf(*self);
            if (!agents || (!loan->empty && (!held || slots[CLIPBOARD].held != held)) || selectionOf(*self, e->selection) != &sel ||
                !x11::ownsWindow(loan->window.lock(), e->requestor)) {
                originalSelectionRequest(self, e);
                return;
            }
            if (x11::answerRequest(*e, sel.timestamp, held ? &held->text() : nullptr))
                held->given();
        }

        std::expected<SLoan, SError> lend(const PHLWINDOW& window) {
            auto claim = hooks::x11Paste.claim();
            if (!claim)
                return std::unexpected(std::move(claim.error()));
            SLoan lent{.window = window, .hooks = std::move(*claim), .touchHooks = std::nullopt};
            if (auto touch = hooks::clipboard.claim())
                lent.touchHooks = std::move(*touch);
            return lent;
        }

        // The user's input reaches the app of the agent's X copy, which would paste that for the user: the window manager
        // takes the X CLIPBOARD back for the user's clipboard. Until the agent pastes a text into an X11 window, an X11 app
        // copies or the socket closes, the agent's pastes in the app get nothing, not the user's clipboard, unless another
        // plugin holds the hooks that takes.
        void endXCopy() {
            const auto window = keptCopyOf.lock();
            const auto owner  = x11::selectionOwner(HYPRATOMS["CLIPBOARD"]);
            if (!owner)
                return;
            // An X app may have copied since, which the window manager has not heard of yet.
            if (!lendable(*owner)) {
                keptCopyOf.reset();
                return;
            }
            if (!takeClipboard())
                return;
            hl::log(Log::DEBUG, "the user's input ends the agent's X clipboard in its app");
            // Without a socket, no emulated input comes, and nothing would end the loan.
            if (!socketState(window))
                return;
            if (auto lent = lend(window)) {
                lent->userLast = lent->empty = true;
                loan                         = std::move(*lent);
            }
        }
    }

    void init(void* handle) {
        // The agent's X11 input can make X selections, which then stay the agent's for as long as their owners keep them.
#if HYPRMASQ_HYPRLAND >= 58
        for (auto* hook :
             {&defineHook<SetClipboard, &setClipboardToWayland>(handle, "_ZN8XWayland4CXWM21setClipboardToWaylandERNS_11SXSelectionE",
                                                                "XWayland::CXWM::setClipboardToWayland(XWayland::SXSelection&)", originalSetClipboard),
              &defineHook<SelectionOwner, &selectionOwner>(handle, "_ZN8XWayland4CXWM27handleSelectionXFixesNotifyEP35xcb_xfixes_selection_notify_event_t",
                                                           "XWayland::CXWM::handleSelectionXFixesNotify(xcb_xfixes_selection_notify_event_t*)", originalSelectionOwner)}) {
#else
        for (auto* hook : {&defineHook<SetClipboard, &setClipboardToWayland>(handle, "_ZN4CXWM21setClipboardToWaylandER11SXSelection", "CXWM::setClipboardToWayland(SXSelection&)",
                                                                             originalSetClipboard),
                           &defineHook<SelectionOwner, &selectionOwner>(handle, "_ZN4CXWM27handleSelectionXFixesNotifyEP35xcb_xfixes_selection_notify_event_t",
                                                                        "CXWM::handleSelectionXFixesNotify(xcb_xfixes_selection_notify_event_t*)", originalSelectionOwner)}) {
#endif
            hooks::x11Input.add(*hook);
            hooks::x11Selection.add(*hook);
            hooks::x11Paste.add(*hook);
        }
#if HYPRMASQ_HYPRLAND >= 58
        hooks::x11Paste.add(defineHook<SelectionRequest, &selectionRequest>(handle, "_ZN8XWayland4CXWM22handleSelectionRequestEP29xcb_selection_request_event_t",
                                                                            "XWayland::CXWM::handleSelectionRequest(xcb_selection_request_event_t*)", originalSelectionRequest));
#else
        hooks::x11Paste.add(defineHook<SelectionRequest, &selectionRequest>(handle, "_ZN4CXWM22handleSelectionRequestEP29xcb_selection_request_event_t",
                                                                            "CXWM::handleSelectionRequest(xcb_selection_request_event_t*)", originalSelectionRequest));
#endif
        auto& events  = hl::seat()->m_events;
        seatListeners = {events.keyboardFocusChange.listen([] {
                             // As the hook on CSeatManager::setKeyboardFocus does while hooks::input is installed.
                             if (const auto focused = hl::seatState().keyboardFocus.lock())
                                 userInput(focused->client());
                             changed();
                         }),
                         events.pointerFocusChange.listen([] { changed(); }), events.setSelection.listen([] { changed(); }), events.setPrimarySelection.listen([] { changed(); })};
        // The user's buttons and touches, which Hyprland's input events tell before Hyprland sends them on, also while
        // the hooks of hooks::input are out. FocusPolicy.cpp's listener does the same for keys. A touch's surface is known
        // only once Hyprland has handled it, which is in time while hooks::clipboard is installed, see touchHooksFollow().
        auto& input = Event::bus()->m_events.input;
        userButton  = input.mouse.button.listen([](const IPointer::SButtonEvent&, Event::SCallbackInfo&) {
            if (const auto focused = hl::seatState().pointerFocus.lock())
                userInput(focused->client());
        });
        userTouch   = input.touch.down.listen([](const ITouch::SDownEvent&, Event::SCallbackInfo&) {
            if (touched)
                return;
            touched = wl_event_loop_add_idle(
                hl::compositor()->m_wlEventLoop,
                [](void*) {
                    touched = nullptr; // libwayland removes it after this call
                    if (const auto focused = hl::seatState().touchFocus.lock())
                        userInput(focused->client());
                },
                nullptr);
        });
    }

    void emulatedInput(wl_client* client, const PHLWINDOW& window, bool keyboard, bool pointer) {
        if (!client)
            return;
        watch(client);
        auto& c      = record(client);
        c.agentInput = true;
        c.agentAt    = Time::steadyNow();
        // The socket that sends it holds hooks::x11Input, which has the X selection hooks, so this claim never fails.
        if (client == x11::xwaylandClient()) {
            attributionFollow();
            if (loan && loan->userLast && x11::sameApp(loan->window.lock(), window))
                loanFollow(false);
        }
        if (keyboard || pointer)
            offer(c, true, keyboard, pointer);
        offerKeepers(client, keyboard, pointer);
    }

    void userInput(wl_client* client, const SP<CWLSurfaceResource>& reached) {
        if (!client)
            return;
        // An app takes itself for the owner of a copy it made until its source gets a cancel, and Chromium, Electron, GTK
        // and other toolkits then paste their own copy, not the offer they are sent: the app of the agent's copy would
        // paste it for the user, for as long as it runs. The user's input to that app ends the agent's clipboard there,
        // before the input arrives. Not the primary selection: GTK drops a text selection whose source gets a cancel.
        auto&      slot   = slots[CLIPBOARD];
        const auto source = slot.source.lock();
        const bool ended  = source && slot.owner && sameApp(slot.owner, client) && !userSelection(source);
        if (ended) {
            hl::log(Log::DEBUG, "the user's input ends the agent's clipboard {:x} in its app", rc<uintptr_t>(source.get()));
            auto* const owner = slot.owner;
            clear(CLIPBOARD);
            cancel(CLIPBOARD, source, owner);
        }
        for (const auto& [other, c] : clients) {
            if (other != client && !(c->keeper && sameApp(other, client)))
                continue;
            c->userInput = true;
            c->userAt    = Time::steadyNow();
            if (ended || c->keeper)
                offer(*c, false);
        }
        if (client == x11::xwaylandClient()) {
            attributionFollow();
            if (keptCopyOf && x11::userIn(keptCopyOf.lock(), reached))
                endXCopy();
            else if (loan && !loan->userLast && x11::userIn(loan->window.lock(), reached))
                loanFollow(true);
        }
    }

    bool pastesInto(const PHLWINDOW& window) {
        if (hl::isX11(window))
            return hl::xwayland() && hl::xwayland()->m_wm && lendable(clipboardOf(*hl::xwayland()->m_wm).owner);
        const auto surface = window->resource();
        return !surface || std::ranges::none_of(keepers(surface->client()), madeUserCopy);
    }

    std::expected<uint64_t, SError> setAgentText(std::string text, const PHLWINDOW& window) {
        std::optional<SLoan> next;
        if (window && hl::isX11(window)) {
            if (text.size() > x11::MAX_SELECTION_TEXT)
                return std::unexpected(SError{eErrorCode::INVALID_ARGUMENTS, std::format("a text for an X11 window has at most {} bytes", x11::MAX_SELECTION_TEXT)});
            if (!socketState(window))
                return std::unexpected(SError{eErrorCode::NO_SOCKET, "no open socket for " + windowAddress(window)});
            const auto owner = hl::xwayland() && hl::xwayland()->m_wm ? x11::selectionOwner(HYPRATOMS["CLIPBOARD"]) : std::nullopt;
            if (!owner)
                return std::unexpected(SError{eErrorCode::INTERNAL, "the X server did not answer in time"});
            if (!lendable(*owner))
                return std::unexpected(SError{eErrorCode::UNSUPPORTED, "the user's clipboard is a copy in an X11 app, which a paste into an X11 window would end"});
            auto lent = lend(window);
            if (!lent)
                return std::unexpected(std::move(lent.error()));
            next = std::move(*lent);
            // The text below replaces that of the last loan, which the app hears of once.
            loan.reset();
        } else if (window && !pastesInto(window))
            return std::unexpected(SError{eErrorCode::UNSUPPORTED, "the user's clipboard is a copy in this Wine prefix, which a paste into its window would end"});
        const auto held = makeShared<heldtext::CHeldText>(std::move(text));
        // No app owns it, so no app pastes it as its own copy, and the user's input has nothing to end.
        setAgent(CLIPBOARD, held, nullptr);
        slots[CLIPBOARD].held = held;
        heldText              = held;
        ++heldSerial;
        if (next) {
            loan = std::move(next);
            if (!takeClipboard()) {
                loan.reset();
                return std::unexpected(SError{eErrorCode::INTERNAL, "the X server takes no requests"});
            }
        }
        // Before the keys, as Wine's desktop process hears of the text on a connection of its own.
        if (const auto surface = window && !hl::isX11(window) ? window->resource() : nullptr)
            offerKeepers(surface->client(), true, false);
        return heldSerial;
    }

    SAgentText agentText() {
        SAgentText out{.serial = heldSerial};
        if (const auto held = heldText.lock(); held && slots[CLIPBOARD].held == held) {
            const auto reads = held->reads();
            out.held         = true;
            out.asked        = reads.asked;
            out.ended        = reads.ended;
            out.complete     = reads.complete;
        }
        return out;
    }

    SAgentCopy agentCopy() {
        SAgentCopy out;
        out.serial = copySerial;
        if (const auto source = copySource.lock(); source && slots[CLIPBOARD].source.lock() == source) {
            out.held  = true;
            out.pid   = copyPid;
            out.types = source->mimes();
        }
        return out;
    }

    std::expected<std::string, SError> requestCopy(uint64_t serial, Hyprutils::OS::CFileDescriptor fd) {
        const auto copy = agentCopy();
        if (!copy.held || copy.serial != serial)
            return std::unexpected(SError{eErrorCode::INVALID_ARGUMENTS, std::format("the agent's clipboard is not copy {} any more", serial)});
        const auto type = std::ranges::find_first_of(heldtext::TEXT_TYPES, copy.types, [](const char* a, const std::string& b) { return b == a; });
        if (type == heldtext::TEXT_TYPES.end())
            return std::unexpected(SError{eErrorCode::UNSUPPORTED, std::format("copy {} offers no text", serial)});
        // As a paste does: the app writes into the pipe and closes it, and Hyprland closes its end of fd once sent.
        copySource.lock()->send(*type, std::move(fd));
        return std::string{*type};
    }

    void socketClosed() {
        if (attributionCheck || (!attributingHooks && !loan) || !hl::compositor())
            return;
        attributionCheck = wl_event_loop_add_idle(
            hl::compositor()->m_wlEventLoop,
            [](void*) {
                attributionCheck = nullptr; // libwayland removes it after this call
                attributionFollow();
                const auto window = loan ? loan->window.lock() : nullptr;
                if (!window || !socketState(window))
                    endLoan();
            },
            nullptr);
    }

    void restore(wl_client* client) {
        for (const auto& [other, c] : clients) {
            if (other == client || (c->keeper && sameApp(other, client)))
                offer(*c, false);
        }
    }

    void shutdown() {
        for (auto& listener : seatListeners)
            listener.reset();
        userButton.reset();
        userTouch.reset();
        if (touched)
            wl_event_source_remove(touched);
        touched = nullptr;
        if (refresher)
            wl_event_source_remove(refresher);
        refresher = nullptr;
        for (auto kind : {CLIPBOARD, PRIMARY}) {
            auto& slot = slots[kind];
            slot.destroy.reset();
            if (const auto source = slot.source.lock(); source && !userSelection(source))
                cancel(kind, source, slot.owner);
            slot.source.reset();
            slot.owner = nullptr;
            slot.held.reset();
        }
        for (const auto& [client, c] : clients) {
            offer(*c, false);
            // Hyprland gives the other apps the user's clipboard with the focus, but these only when it changes.
            if (c->keeper && c->views[CLIPBOARD] != eView::USER)
                send(client, CLIPBOARD, hl::seat()->m_selection.currentSelection.lock());
            wl_list_remove(&c->destroyed.link);
        }
        clients.clear();
        copySource.reset();
        endLoan();
        touchHooks.reset();
        heldtext::shutdown();
        // An X selection that stayed the agent's goes back to the window manager, with the user's Wayland selection of
        // that kind if there is one: once the hooks are gone, its owner's exit would clear the user's selection.
        if (hl::xwayland() && hl::xwayland()->m_wm) {
            for (auto kind : {CLIPBOARD, PRIMARY}) {
                auto& sel = kind == CLIPBOARD ? clipboardOf(*hl::xwayland()->m_wm) : primaryOf(*hl::xwayland()->m_wm);
                if (keptOwners[kind] && sel.owner == keptOwners[kind])
                    sel.onSelection();
            }
        }
        keptOwners = {};
        keptCopyOf.reset();
        keptHooks.reset();
        if (attributionCheck)
            wl_event_source_remove(attributionCheck);
        attributionCheck = nullptr;
        attributingHooks.reset();
        wrappedData.restore();
        wrappedPrimary.restore();
        wrappedWlr.restore();
        wrappedExt.restore();
    }
}

namespace hyprmasq {
    // In the plugin's namespace, which names Hyprland main's XWayland::CXWM as the releases do, see PrivateAccess.hpp.
    template struct SPinned<selection::SetClipboard, &CXWM::setClipboardToWayland>;
    template struct SPinned<selection::SelectionOwner, &CXWM::handleSelectionXFixesNotify>;
    template struct SPinned<selection::SelectionRequest, &CXWM::handleSelectionRequest>;
}
