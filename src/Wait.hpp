#pragma once

#include "Error.hpp"
#include "Windows.hpp"

#include <hyprland/src/helpers/math/Math.hpp>
#include <hyprland/src/helpers/signal/Signal.hpp>
#include <hyprland/src/helpers/time/Time.hpp>

#include <cstdint>
#include <deque>
#include <expected>
#include <future>
#include <map>
#include <memory>
#include <optional>
#include <string>
#include <vector>

struct wl_event_source;
struct SSurfaceState;
class CWLSurfaceResource;
class CXDGWMBase;
struct wl_client;

namespace hyprmasq::wait {
    // The input that the plugin sent a Wayland client, and what of it the app has proven to have handled by its answers to
    // pings, if it runs on GTK 4 or Qt. A client has one queue for all of its windows, and answers for all of them.
    //
    // One answer proves only that the app has read what came before the ping. GDK 4 answers the pings that it has read each
    // time that its event source runs, and then takes one event off its queue (gdk_wayland_event_source_dispatch, 4.22), so
    // each further answer to a ping that went out after the answer before stands for one event. Qt puts what it reads in a
    // queue as well, and answers before it handles that, but then it handles all of it before its loop's next turn
    // (QUnixEventDispatcherQPA and QPAEventDispatcherGlib). It reads once a turn in Qt 6, and in Qt 5 up to three times: as
    // it wakes, among its posted events and before it sleeps. So the proof takes an answer for each event after the first
    // answer, and at least four. One more allows for a ping of Hyprland's own, whose answer nothing tells from the others.
    // Whoever waits asks the pings, see SChangeOptions::answeredMs.
    //
    // GDK holds a motion or a smooth scroll back while it is the last event in its queue, until another event or the next
    // frame's flush lets it out (_gdk_event_queue_find_first), and answers pings meanwhile. So no answer proves that it was
    // handled, and it counts only with the event after it. Until then the proof says nothing about it, which does no harm
    // to what follows: a press or a key lets it out first. Those of a kind that follow each other are one, as GDK keeps
    // them merged.
    struct SAppQueue {
        static constexpr int LEAST_ANSWERS = 5;

        enum class eHeldBack : uint8_t {
            NONE,
            MOTION,
            SCROLL
        };

        // Counts events that went out to the client and that its toolkit queues, or one that GDK may hold back.
        void sent(int events = 1, eHeldBack kind = eHeldBack::NONE);
        // Sends a ping and returns its number, which pongs reaches with its answer.
        uint64_t ping();
        // Sends one of the pings that measure the pace when the queue is made.
        void learn();
        // Takes in a turn of the app's loop that ended now and took that long, for the pace.
        void turned(Time::steady_tp now, Time::steady_dur took);
        ~SAppQueue();

        // Notes whether the user's keyboard or pointer focus is on the client. Their events are in the same queue, and
        // nothing counts them. It runs with every change of the seat's focus for as long as the queue lives, also while no
        // window of the client has a socket.
        void noteUser();

        wl_client*      client = nullptr;
        WP<CXDGWMBase>  base;
        uint64_t        events = 0, handled = 0; // sent, and of them proven to be handled
        uint64_t        inputs = 0;              // rises with every call of sent
        uint64_t        pings = 0, pongs = 0;
        eHeldBack       last   = eHeldBack::NONE; // the last event, not yet in events, when GDK may hold it back
        bool            userOn = false;
        Time::steady_tp userAt = Time::steadyNow(); // when the user's focus was last seen on the client, or may have been
        CSignalT<>      answered;                   // after pongs has risen, or may have
        // How long a turn of the app's loop takes when it has nothing to handle, or 0 for an app that is not slow. An app that
        // draws a heavy scene in every turn answers no sooner, but one that is slow only while it works through its input is
        // not slow by this, nor is one that stalls: it takes several turns in a row that are alike. The queue measures them
        // when it is made, and the waits go on.
        Time::steady_dur    pace = {}, lastTurn = {};
        Time::steady_tp     turnedAt = {};                // when the last turn that counted ended
        int                 alike    = 0;                 // how many turns in a row, the last of which took lastTurn
        int                 learned  = 0;                 // the answers to learn()
        uint64_t            learning = 0;                 // the ping of learn() that is under way
        Time::steady_tp     askedAt = {}, learnedAt = {}; // when that ping went out, and the last answer to one came
        wl_event_source*    learnTimer = nullptr;
        CHyprSignalListener pong, keyboardFocus, pointerFocus;
    };
    // The queue of a client that a window with a socket belongs to, or null.
    std::shared_ptr<SAppQueue> queueOf(wl_client* client);

    // Counts a window's commits: commits with a new buffer or damage on its surface, its subsurfaces and its popups,
    // and popups or subsurfaces that appear or go away. It follows the creation of popups and subsurfaces as it
    // happens, so it misses none between two reads. Must not be moved.
    //
    // It also tells animation apart from other drawing by the boxes that each commit damages, in window-local logical
    // pixels, one around each part of its damage: a commit is part of an animation when each of them is a small box that
    // commits have damaged again and again for a while, such as a progress bar or a spinner, and it comes well
    // after the last input, a thin box that commits have damaged again and again since the last input, such as an
    // overlay scrollbar that fades in or a caret that blinks, or a larger box that commits have damaged without a pause
    // for longer than an answer to input takes, such as a video, a 3D view or output that streams through a terminal.
    // lastChange is the time of the last commit that is not.
    class CContentWatch {
      public:
        explicit CContentWatch(const PHLWINDOW& window);
        ~CContentWatch();
        CContentWatch(const CContentWatch&)            = delete;
        CContentWatch& operator=(const CContentWatch&) = delete;

        // Sends the window's surfaces frame callbacks, unless the window is rendered and gets them anyway, at most every
        // 16 ms however many callers ask. A commit that waits for a present is applied once the events at hand are
        // handled, see hyprmasq::present, so that the window never closes under the caller.
        void sendFrames();
        // True once sendFrames has answered a frame callback that the window waited for, or stood for a present that it or
        // its next commit waited for.
        bool fed() const {
            return m_fed;
        }
        // True when the window has drawn a change, a commit that is not part of an animation, since sendFrames last ran.
        bool changedSinceFrames() const {
            return lastChange > m_lastFrames;
        }
        // Asks the window's app for a sign of life, an xdg_wm_base ping, which it answers from its event loop. An app that
        // is busy there, such as one that builds a frame, answers only afterwards, and the frame comes before the answer.
        // An X11 window is not asked.
        void ask();
        // True unless the app still owes the answer to the last ask(). An app that owed one for ANSWER_MAX counts as
        // answering until it answers again: it is hung, or answers no pings at all, so a wait for it brings nothing.
        bool answering() const;
        static constexpr auto ANSWER_MAX = std::chrono::milliseconds(2000);

        // The queue of the window's app, or null for an X11 window.
        const std::shared_ptr<SAppQueue>& queue() const {
            return m_queue;
        }
        // True when the window has drawn at or beside the point, in window-local logical pixels, since that value of
        // commits, or may have, as a commit whose damage is not known.
        bool drewAt(const Vector2D& point, uint64_t since) const;
        // True when what the window has drawn there since moves, or may, for a point that the pointer came to at `motion`.
        // A control under the pointer answers it within a few frames, and draws the same box in each. What has drawn before
        // that, or starts later, or draws another box from one commit to the next, as a row that slides, is no such answer.
        bool movedAt(const Vector2D& point, uint64_t since, Time::steady_tp motion) const;

        // The boxes that the commits after since, a value of commits, damaged, joined as the animations of a wait are,
        // when each of those commits was part of an animation and drew where a commit before it had drawn. Nothing when
        // one of them did not, or when the damage of one is no longer remembered. So a caller that holds a frame with
        // that counter knows where the window may differ from it, and that it drew nothing else.
        std::optional<std::vector<CBox>> animationSince(uint64_t since) const;

        uint64_t          commits          = 0; // never reset
        Time::steady_tp   lastCommit       = Time::steadyNow();
        Time::steady_tp   lastChange       = lastCommit; // of the last commit that is not part of an animation
        uint64_t          lastChangeCommit = 0;          // the value of commits at that commit
        std::vector<CBox> lastAnimated;                  // the boxes of the last commit, when it is part of an animation
        Time::steady_tp   lastInput = {};                // when emulated input last reached the window, set by its socket
        CSignalT<>        committed;                     // after commits has risen
        CSignalT<>        answered;                      // after the app has answered a ping

      private:
        struct SWatched {
            WP<CWLSurfaceResource>           surface;
            std::vector<CHyprSignalListener> listeners;
        };
        struct SDamage {
            Time::steady_tp at;
            CBox            box;
            uint64_t        commit; // the value of commits at the commit that damaged it
        };
        struct SHeld {
            WP<CWLSurfaceResource> surface;
            WP<SSurfaceState>      commit;
        };
        void scan();
        void scanLater();
        void presentLater();
        // Counts commits that damaged the boxes, or an unknown part of the window without any.
        void count(uint64_t n = 1, std::vector<CBox> boxes = {});
        bool animated(const CBox& box, Time::steady_tp now) const;
        std::vector<CBox> damageBoxes(const SP<CWLSurfaceResource>& surface, const SSurfaceState& state) const;
        SWatched watch(const SP<CWLSurfaceResource>& surface);

        PHLWINDOWREF                            m_window;
        std::map<CWLSurfaceResource*, SWatched> m_surfaces;
        std::deque<SDamage>                     m_damage;         // the boxes that commits damaged in the last few seconds
        uint64_t                                m_forgotten  = 0; // the commit of the last box that left m_damage
        wl_event_source*                        m_rescan     = nullptr;
        wl_event_source*                        m_present    = nullptr;
        Time::steady_tp                         m_lastFrames = {};
        bool                                    m_fed        = false;
        std::vector<SHeld>                      m_heldBefore; // the commits that waited for a present as this began
        CHyprSignalListener                     m_pong;
        std::optional<Time::steady_tp>          m_asked; // the first ask() that the app has not answered
        std::shared_ptr<SAppQueue>              m_queue;
        uint64_t                                m_unknown = 0; // the value of commits at the last one of unknown damage
    };

    struct SResult {
        bool                  settled  = false;
        int                   waitedMs = 0;
        int                   frames   = 0;     // drawn during the wait
        std::optional<int>    framesSinceInput; // drawn since the last input through the window's socket, if it has one
        std::optional<SError> error;            // set when the wait ended without an answer
    };

    // Starts watching the window. The result is ready once nothing new has been drawn and no emulated input has arrived
    // for quietMs, or once timeoutMs have passed. Main thread only; the future must be read on another thread.
    std::expected<std::future<SResult>, SError> start(const PHLWINDOW& window, int quietMs, int timeoutMs);

    struct SChangeOptions {
        uint64_t           since = 0;
        std::optional<int> expectMs;
        // hyprctl stops reading a reply after 5 seconds, so the default deadline answers before.
        int         quietMs = 200, deadlineMs = 4500;
        std::string id;
        // The change phase waits for a commit that is not part of an animation after the baseline.
        bool ignoreAnimations = false;
        // The quiet phase does not end while the app is too busy to answer a ping, see CContentWatch::answering().
        bool holdBusy = false;
        // The id of the last drag-and-drop of the socket that the caller knows of. While a later one goes on, before
        // its drop or the destination's finish, neither phase ends. Its end ends the change phase, as a redraw does,
        // and the quiet phase counts from it.
        std::optional<uint64_t> drags;
        // In place of the two phases, the wait ends `answered` once the app has answered this many pings, each of which
        // went out after the answer to the one before. An app on GTK or Qt has then handled that many input events, less
        // one or two, of those that it was sent before the wait: GDK takes at least one event off its queue between two
        // answers (gdk_wayland_event_source_dispatch), and Qt handles all that it has read before it goes back to its loop.
        // One answer alone proves only that the app has read them. An X11 window is not asked.
        std::optional<int> answers;
        // Ends the wait `answered` in either phase, this many ms after the last input at the earliest, once the app has
        // handled all of the input, see SAppQueue, and has answered two pings in a row that went out after that time, one
        // of which may have got the answer to Hyprland's own. Not while a popup that it asked for has yet to draw, the
        // window resizes or a private drag goes on, nor once the window has drawn after the baseline at the point `at`, nor
        // within a second of the user's own focus being on the app's connection.
        //
        // With `pointer`, the last input only moved the pointer to that point, after a wait that saw to the input before
        // it. So this one asks for no proof, but does not end so while what the window draws there moves, see
        // CContentWatch::movedAt.
        //
        // The other endings then wait for the proof too, and for an answer to a ping that went out once they were due, for
        // up to ANSWER_MAX. A slow app, see SAppQueue::pace, holds neither ending, unless it takes twice as long as it
        // always does: it would hold every wait. Does nothing for an X11 window.
        std::optional<int>      answeredMs;
        std::optional<Vector2D> at, pointer;
    };

    struct SChangeResult {
        std::string_view      ended; // quiet, no_redraw, answered, timeout, window_closed or cancelled
        uint64_t              commits = 0, commitsSince = 0;
        std::string           socketId;                   // of the socket whose counter the wait read
        int                   quietMs = 0, elapsedMs = 0; // quiet: nothing drawn but animation for this long
        int                   heldMs   = 0;               // how long the wait went on after a busy app first held up its end
        bool                  resizing = false;           // see hyprmasq::resizing, when the wait ended
        std::vector<CBox>     animated;                   // the animations drawn during the wait, which it did not wait for
        std::optional<SError> error;                      // set when the wait ended without an answer
    };

    // The wait against a commit counter baseline: an optional change phase, then a quiet phase, within a deadline. The
    // quiet phase does not wait for animation (see CContentWatch). A window that has not caught up with a resize is not
    // quiet. The window needs an open socket. Main thread only; the future must be read on another thread.
    std::expected<std::future<SChangeResult>, SError> startChange(const PHLWINDOW& window, const SChangeOptions& options);
    // Ends the pending wait with this id. False if there is none, or it ended otherwise at the same moment.
    bool cancel(const std::string& id);

    // Answers every pending wait. Call before deferred::shutdown(), which waits for the threads reading the results.
    void shutdown();
}
