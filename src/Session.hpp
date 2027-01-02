#pragma once
#include "Drag.hpp"
#include "Eis.hpp"
#include "Hooks.hpp"
#include "Suspension.hpp"
#include "Wait.hpp"
#include <hyprland/src/helpers/math/Math.hpp>
#include <hyprland/src/helpers/memory/Memory.hpp>
#include <hyprland/src/helpers/signal/Signal.hpp>
#include <hyprland/src/helpers/time/Time.hpp>
#include <libeis.h>
#include <xkbcommon/xkbcommon.h>
#include <chrono>
#include <cstdint>
#include <deque>
#include <functional>
#include <map>
#include <memory>
#include <optional>
#include <set>
#include <string>
#include <string_view>
#include <vector>

class CPointerConstraint;
class CWLDataSourceResource;
class CWLPointerResource;
class CWLSeatResource;
class CWLSurfaceResource;
struct wl_client;
struct wl_event_source;

// The input sockets behind Eis.hpp, one for each driven window, which Eis.cpp opens and closes. Main thread only.
namespace hyprmasq::input {
    // A focus lease, see holdLease.
    struct SLease {
        Time::steady_tp until;
        std::string     owner;
    };

    // A region of the emulated pointer device, in window-local logical pixels.
    struct SPointerRegion {
        uint32_t x = 0, y = 0, width = 0, height = 0;
        bool operator==(const SPointerRegion&) const = default;
    };

    // The pointer constraint that the window's app asked for on one of the window's surfaces and that has not ended, a
    // lock before a confinement, or none. Hyprland activates one only for the window with the user's focus, so a hidden
    // window's stays inactive. One of the one-shot lifetime that has ended stays with its surface until its app destroys
    // it, and does not count.
    SP<CPointerConstraint> constraintOf(const PHLWINDOW& window);

    // Another window of the window's X server, whose Wayland client x is, has the real focus. None for a null x.
    bool x11FocusElsewhere(const PHLWINDOW& window, wl_client* x);

    // One window's input socket: its libeis context and sender, the emulated pointer and keyboard and the input they
    // deliver to the window's Wayland connection, the focus lease, and the private drags that its input starts.
    struct SSession {
        PHLWINDOWREF            window;
        std::string             path;
        std::string             id; // see SEisInfo
        eis*                    context  = nullptr;
        eis_client*             client   = nullptr;
        eis_seat*               seat     = nullptr;
        eis_device*             pointer  = nullptr;
        eis_device*             keyboard = nullptr;
        xkb_state*              state    = nullptr;
        wl_event_source*        fdSource = nullptr;
        wl_event_source*        timer    = nullptr;
        CHyprSignalListener     unmap, destroy, resize, keyboardFocus, pointerFocus;
        WP<CWLSurfaceResource>  enteredKeyboard, enteredPointer;
        std::vector<eis_event*> pending;
        std::set<uint32_t>      keys, buttons;
        // The buttons that the sender has down on the pointer device, whether or not their presses reached the window.
        std::set<uint32_t> senderButtons;
        Vector2D           position  = {1, 1};
        Time::steady_tp    lastInput = Time::steadyNow();
        // The window's commits from the socket's opening, for wait.
        std::shared_ptr<wait::CContentWatch> content;
        std::optional<suspension::CAwake>    awake; // while the window is driven, see tick()
        uint64_t                             commitsAtInput = 0;
        bool                                 force = false, paused = false, deferredKeys = false, restoreDue = false;
        bool                                 keyboardEmulating = false; // between the keyboard's start and stop of emulation
        Time::steady_tp                      pausedAt, holdUntil = Time::steadyNow(), lastKeys = Time::steadyNow(), lastPing;
        eis_event*                           stashed = nullptr; // taken from libeis, waiting for a hold to end
        // How long after the sender's time of a frame it went out, once the first one waited for Wine, see awaitsWine, and
        // the sender's time of the last frame, in microseconds.
        uint64_t                       late = 0, lastSent = 0;
        std::map<uint32_t, uint64_t>   lateBy;                 // by key and button that is down, how late its press went out
        std::optional<Time::steady_tp> wineSince;              // since when a frame waits for Wine
        std::optional<bool>            wine;                   // see inWine, looked up once
        bool                           foregroundLost = false; // another window of the Wine prefix took it since the keyboard's enter
        // The device of a frame that waits for the user to let go, see userHolds, and since when it waits.
        eis_device*                    deferred = nullptr;
        std::optional<Time::steady_tp> deferredSince;
        const char*                    lastPause   = "";      // why the devices were last paused, see SSocketState; a literal
        wl_client*                     server      = nullptr; // the window's X server, looked up once
        bool                           serverKnown = false;
        std::vector<SPointerRegion>    regions; // of the pointer device, as announced
        wl_event_source*               regionCheck = nullptr;
        std::optional<SLease>          lease;
        // Set while Hyprland changes the real focus and a lease keeps this window's emulated focus, see CKeptFocus.
        bool keepingKeyboard = false, keepingPointer = false;
        // While the window keeps the emulated keyboard focus on the connection of the real focus, see keepKeyboard:
        // that connection's seat, and when it gives it back without further keys.
        bool                         keyboardKept  = false;
        bool                         modifiersLent = false; // see lendModifiers
        WP<CWLSeatResource>          keptSeat;
        Time::steady_tp              keysSettled;
        Time::steady_tp              lastCommand;     // the last press of a commandKey
        uint64_t                     interrupted = 0; // times the user's own input took the keyboard back before that one settled
        std::shared_ptr<SDragRecord> drags       = std::make_shared<SDragRecord>();
        // The serials of the presses that the window got from the sender, while their buttons are held: only they
        // start a private drag.
        struct SPress {
            uint32_t serial = 0, button = 0;
        };
        std::vector<SPress> pressSerials;
        // The serials of the last presses that the window got from the sender, also of buttons that are up again: a drag
        // that the app starts for one of them is not the user's, see emulatedPress.
        std::deque<uint32_t>              sentPresses;
        std::weak_ptr<drag::CPrivateDrag> drag;
        uint32_t                          dragButton = 0;               // the held button that started the drag, its drop
        Vector2D                          pointerAt  = position;        // the last motion, also outside the window
        const char*                       closing    = "socket_closed"; // why the session ends, for its drag; a literal
        // The sender bound the relative pointer capability, which the pointer device then has too.
        bool relative = false;
        // The pointer lock of the window's app that the session granted, see syncLock, the lock that it last saw the app
        // ask for, and how many it has seen since the socket opened.
        WP<CPointerConstraint> lock, seenLock;
        uint64_t               locks = 0;
        // Since when the sender has had a button, or a key, down without a break.
        Time::steady_tp buttonsSince, keysSince;
        // The connection whose pointer is on the window while a button is held there although the user's pointer is on that
        // connection too.
        WP<CWLSeatResource> borrowedPointer;
        // When the last smooth scroll and the one before it went out, or 0 once a stop came right after one that was alone.
        // After any other pointer event both are the last one, which is then not alone: a stop may be for another widget,
        // and GTK keeps the scrolls of each. See sendPointerEvent.
        uint64_t smoothScrollAt = 0, smoothScrollBefore = 0;
        // Why a button, or a key, that the sender has down came up in the window before its own release, while it was too
        // short to tell from a click or a chord, see cut. A literal, or null.
        const char *buttonCut = nullptr, *keyCut = nullptr;
        // hooks::input, and for a window of an X server hooks::x11Input, while the socket is in use. Released after the
        // destructor has given back what the socket held.
        std::optional<CHookClaim> inputHooks, x11Hooks;

        SSession(const PHLWINDOW& w, std::string p, std::string i, bool f);
        ~SSession();
        void clearDevice(eis_device*& d);
        void clearClient();
        // Counts input events that the window's app got, each where it goes out, see wait::SAppQueue.
        using eHeldBack = wait::SAppQueue::eHeldBack;
        void sent(int events = 1, eHeldBack kind = eHeldBack::NONE);
        // tick() stops while keys or buttons are held. Once they are let go without further input, it has to run
        // again to give X focus back.
        void scheduleIdle();
        wl_client* xServer();
        SP<CWLSeatResource> wlSeat();
        // X focus outlives the sender, which disconnects right after its last event: apps such as games can drop input
        // that arrives just before they lose the foreground.
        void releaseX();
        void leaveKeyboard();
        void leavePointer();
        // Takes the emulated pointer off the window, back to the surface of the real focus if that is on its connection.
        void yieldPointer();
        void leave();
        // Counts a drag-and-drop of the window's app that the plugin cancelled before it could start, and why.
        void dragCancelled(std::string_view reason);
        // The private drag of the window's app, before its drop.
        std::shared_ptr<drag::CPrivateDrag> activeDrag() const;
        void cancelDrag(std::string_view reason);
        // Why a drag that the window's app starts cannot run as a private drag, or none when it can: see "Drag-and-drop" in
        // docs/automation.md.
        std::optional<std::string_view> dragRefusal(const drag::SRequest* request, const SP<CWLDataSourceResource>& source, const SP<CWLSurfaceResource>& icon);
        void beginDrag(const drag::SRequest& request, const SP<CWLDataSourceResource>& source, const SP<CWLSurfaceResource>& icon);
        // Moves the drag to the surface under the emulated pointer. Only the window's own surfaces take part: a point
        // outside the window and its popups is over none, and the drag leaves the surface it was over.
        void dragMotion(const std::shared_ptr<drag::CPrivateDrag>& d, const PHLWINDOW& w);
        // Lets go of the keys the sender holds. Without a lease the keyboard leaves the window, which releases them
        // for the application. With one, or while the window keeps the focus for a shortcut to settle, the focus
        // stays, so each key goes up.
        void releaseKeyboard();
        // Lets go of the buttons the sender holds. Without a lease the pointer leaves the window; with one it stays
        // where it is.
        void releasePointer();
        bool leased() const;
        std::optional<SLeaseState> leaseState() const;
        // The emulated focus then ends as without a lease, once input has paused for a second.
        void endLease();
        bool sharesKeyboardFocus();
        // True while the real pointer focus is on the window's connection, whose pointer input hands that focus back
        // after every frame that leaves no button held.
        bool sharesPointerFocus();
        // Apps turn a 3D view by relative motion while they hold a pointer lock, which Hyprland grants only to the
        // window with the user's focus, and some, such as Chromium, listen for relative motion only once the lock is
        // granted. So while the emulated pointer is on the window, the session grants the lock that the window's app
        // asked for, and ends it when that pointer leaves: with a lease, the lock lasts as long as the lease. Hyprland
        // tracks the lock of the user's focus by itself and does not take this one for it, so the user's pointer stays
        // free. Not on the connection of the real pointer focus, where the emulated pointer leaves after a frame
        // and the lock would end with each. Also counts the locks that the app asks for.
        void syncLock();
        // Ends the lock that the session granted, unless the user's own focus is on its surface by now, which makes it
        // Hyprland's to end.
        void releaseLock();
        // The pointer holds still for the window's app: its lock is active, or it asked for one on the connection of
        // the real pointer focus, where the session grants none. A lock that the session can grant holds once the
        // emulated pointer has entered, at the point where it entered, as a mouse's lock does: an app such as a game
        // asks for one as it starts, and the first input after it still goes to its point.
        bool pointerLocked();
        // kept: the device replaces one whose regions no longer fit, and the buttons that the sender held on that one
        // stay down, which the device's name tells the sender.
        void makePointer(bool kept = false);
        // Replaces the pointer device once its regions no longer match the window and its monitor, after a resize or
        // a move to a monitor of another size: a move on its monitor leaves them, see pointerRegions. Checked once the
        // current batch of events is handled, since moves are seen inside Hyprland's own updates. libeis cannot change
        // the regions of a device, so the sender gets a new one. What reached the old one and was not yet delivered is
        // dropped. The buttons that the sender holds stay down, the pointer stays on the window, and so does a pointer
        // lock: a window that is resized under a drag or a held button keeps both, as under a mouse. A private drag is
        // cancelled, since its drop would land at a point of the window as it was, and then the buttons come up, as
        // they do whenever the window does not have down all that the sender holds.
        void checkRegionsLater();
        void makeKeyboard();
        // X focus and stacking are shared by every window of one X server. While another of them has the real
        // focus, moving them would misroute input, so only the focused window itself or force may proceed.
        bool blocked();
        // Senders see paused devices, so they can tell that input was refused.
        void setPaused(bool p);
        void pause(const char* reason);
        // libeis disconnects a sender whose events reach a resumed device before it saw the pause, so a sender still
        // busy sending when it was paused gets time to notice first.
        void maybeResume();
        void drop(eis_device* device);
        // Stops taking events from the socket until `until`, SATELLITE_BATCH from now by default. libeis answers a
        // sender's ping only once it is taken, so senders still learn when everything has been delivered.
        void hold(std::optional<Time::steady_tp> until = std::nullopt);
        // xwayland-satellite drops keys that share a batch of Wayland events with the keyboard leave that follows
        // them. True if this event would send that leave too early.
        bool leavesSatelliteTooSoon(eis_event* e);
        // Also while a frame waits for the user, so that the frames after it wait too.
        bool holding() const;
        void resumeHeld();
        void enterKeyboard(const SP<CWLSeatResource>& s, const SP<CWLSurfaceResource>& target, bool restore);
        // Apps such as Chromium take the window with the keyboard focus for the active one, and run a shortcut only
        // once the page has let its key go by, after the focus would have gone back to the user's window. A window of
        // the connection with the real focus keeps the emulated focus while its sender holds keys and until a command
        // key has settled; after typing, it goes back with every frame. The user's own input to the connection takes
        // it back first, see returnKeyboard, so that it reaches the user's window.
        // In the window that has the real focus itself, the focus stays where it is through all of this, and only the
        // modifiers and selections change hands: the app sees no leave and no enter, except to let go of keys that the
        // sender still holds when the user takes the keyboard back.
        void keepKeyboard(const SP<CWLSeatResource>& s);
        // Gives the connection's keyboard focus back to the surface of the real focus, also when the window's surface
        // is gone. byUser: the user's own input to the connection is about to be sent, which interrupts a command key
        // that has not settled.
        void returnKeyboard(bool byUser);
        void restoreKeyboard(const SP<CWLSeatResource>& s, const SP<CWLSurfaceResource>& real);
        void mods(const SP<CWLSeatResource>& s, bool toSender = true);
        // A connection has one set of modifiers, the user's while their window has its keyboard focus, and apps apply
        // them to all of its pointer input: a Shift that the user holds for a capital would make a click of the
        // sender's into the window a Shift-click. So pointer input to a window of the connection with the real
        // keyboard focus, while the user's window keeps that focus, comes with the sender's modifiers: lendModifiers
        // sends them to the connection, and is false if it did not, as when the window has the keyboard focus and
        // the sender's modifiers already, or has lent them already. returnModifiers sends the user's again, in the
        // same dispatch of Hyprland's, so that none of the user's input comes in between and the keyboard focus never
        // moves.
        bool lendModifiers(const SP<CWLSeatResource>& s);
        void returnModifiers(const SP<CWLSeatResource>& s);
        void rememberPress(uint32_t serial, uint32_t button);
        // Input to a window of the connection with the real focus first takes that focus from the user's window, and
        // gives it back after the frame. A pointer's leave releases every button that it holds, as Hyprland's
        // sendLeave does, and a keyboard's leave makes apps let go of its keys, so a key the user holds stops
        // repeating. The reason for the pause, see SSocketState, while the user holds what the frame would release,
        // otherwise null.
        const char* userHolds(eis_device* device, const SP<CWLSeatResource>& s);
        // A button that the sender holds in a window of the connection with the real pointer focus keeps the pointer there
        // between its frames, and a key the keyboard, see keepKeyboard, only while the user leaves both alone. This ends
        // it before input of the user's reaches the connection, so that their input finds nothing of the sender's held:
        // the buttons come up and the pointer goes back to the user's surface.
        void userTakesPointer();
        // The same for the keys that the sender holds, before the user's pointer input reaches the connection, which has the
        // sender's modifiers meanwhile. Chords and typed characters go on beside motion, which does them no harm.
        void userPointsBesideKeys(bool motion);
        // Buttons or keys that the sender holds have come up in the window, for a reason that SSocketState::lastPause tells.
        // A click, a chord or a typed character that was about to end anyway passes. Anything longer, such as a drag or a
        // held key, stops the sender with a pause: at once, or for one that only began as soon as it shows, see
        // goesOnAfterCut and checkHolds.
        void cut(eis_device* device, const char* reason);
        // Lets go of everything that the sender holds, gives the user's focus back and pauses.
        void stop(const char* reason);
        // The sender has had a button, or a key, down for longer than a click or a chord has.
        bool holdsButtonLong() const;
        bool holdsKeyLong() const;
        // The frame goes on with a press that was cut, so it was no click. A frame that ends the press, or starts the next,
        // clears it.
        bool goesOnAfterCut(eis_device* device);
        // Stops a sender whose press was cut and turns out to be longer than a click, and one that holds something in a
        // window of a connection with the real focus although nothing may be held there now: it did not ask.
        void checkHolds(const PHLWINDOW& w);
        // Whether the app got the serial with a press from the sender.
        bool emulatedPress(const drag::SRequest& request);
        // Sends the window the events of a frame of the device that the sender ended, or drops them.
        void deliver(eis_device* device);
        // What deliver() knows of the frame it sends, for the helpers that send its events.
        struct SFrame {
            PHLWINDOW           window;
            SP<CWLSeatResource> seat;                    // of the window's connection
            uint64_t            time            = 0;     // of the events, in milliseconds
            bool                restore         = false; // the real focus is on the window's connection, and goes back after the frame
            bool                trigger         = false; // the frame has input that can open a window, see placement::triggers
            bool                focusedKeyboard = false; // a press gave the window the keyboard focus
            // The pointer is locked, see pointerLocked: relative motion goes out alone, as a locked pointer sends it,
            // and absolute motion is dropped, since a locked pointer does not move.
            bool locked = false;
            // What the wl_pointer frame that is open has: scrolls, or other events. None while it is empty, see
            // separateScroll.
            std::optional<bool> scrolls = std::nullopt;
        };
        // The frame waits while the user holds what it would release, and is dropped with a pause if they hold
        // it longer, so that the sender learns that its input did not arrive. True if it waits or was dropped.
        bool waitsForUser(eis_device* device, const SP<CWLSeatResource>& s);
        // Whether the window's process runs in Wine.
        bool inWine();
        // Gives a Wine window on Wayland the keyboard focus ahead of the first key, button or relative motion, which then
        // waits until Wine has made the window Windows' foreground window. True if the frame waits.
        bool awaitsWine(eis_device* device, const SP<CWLSeatResource>& s, bool restore, bool presses);
        // Whether another socket's frame waits for Wine, on the connection or, for input that takes the foreground, in the
        // prefix. Two that take the focus from each other would both wait until they are refused.
        bool behindWineWait(const SP<CWLSeatResource>& s, bool takesForeground);
        // Whether another Wayland client is a process of the window's Wine prefix.
        bool sharesPrefix(wl_client* other);
        // Delivers the device's frame again at a time, and what comes after it as much later.
        void awaitLater(eis_device* device, Time::steady_tp until);
        void endWineWait();
        // Runs tick() in ms, or at the end of a hold that is sooner.
        void wake(int ms);
        // Whether a frame has to wait so that it keeps its distance to those before it, which waited for Wine. A tap would
        // otherwise end the moment it began.
        bool keepsPace(eis_event* e);
        // Visits the presses and releases of the device's open frame, with their key or button.
        void forPresses(eis_device* device, const std::function<void(uint32_t, bool)>& visit);
        // Another socket may address a second window on this same Wayland client. The client's keyboard and
        // pointer are on one surface at a time, so that window loses its emulated focus and its lease.
        void takeConnection(const SP<CWLSeatResource>& s);
        // Sends a key event of the frame, or a pointer, button or scroll event.
        void deliverKey(SFrame& frame, eis_event* e);
        void deliverPointer(SFrame& frame, eis_event* e);
        // Ends the open wl_pointer frame before a scroll that would share it with an enter, a motion or a button, or before
        // one of those that would share it with a scroll. GDK 3 and 4 hand on one of the two at the end of a frame, never
        // the scroll, and keep that for a later frame (gdk_wayland_seat_flush_frame_event, 3.24 and 4.22), which on a
        // connection with the user's pointer is in the user's window.
        void separateScroll(SFrame& frame, bool scrolls);
        // Sends a pointer, button or scroll event of the frame to one of the connection's pointer resources, at local on
        // target.
        void sendPointerEvent(const SFrame& frame, const WP<CWLPointerResource>& p, eis_event* e, const SP<CWLSurfaceResource>& target, const Vector2D& local);
        // Gives the connection's pointer focus back to the surface of the real focus, where the user's pointer is.
        void restorePointer(const SP<CWLSeatResource>& s, const SP<CWLSurfaceResource>& real);
        // Installs the hooks that input to the window needs, all or none, as a sender connects or a lease starts, or
        // tells why not, as when another plugin hooks one of their functions.
        std::optional<SError> claimHooks();
        // From the first input to the window until no sender is connected, no lease is held, the emulated focus, X focus
        // included, has gone back, and a second has passed since the last input, which apps answer with popups and
        // activation requests after the sender has gone.
        bool inUse();
        // The plugin refuses the sender that connects for a reason, which REFUSED_SEAT in hyprmasq-input reads.
        void refuse(eis_client* sender, const SError& why);
        int tick();
        int poll();
        // The window is gone, so what the sender still has in the socket can only be dropped. Taking it answers the
        // pings among it, so a sender whose input closed the window, such as exit in a shell, learns that the plugin
        // processed everything before them instead of losing the answers with the connection. A ping after dropped
        // input must not confirm it, so the devices are removed first: senders take no answer after that as a
        // confirmation.
        void answerPings();
        void process();
    };

    // Every open socket, by the address of its window.
    extern std::map<std::string, std::unique_ptr<SSession>> sessions;
}
