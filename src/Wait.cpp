#include "Wait.hpp"
#include "Eis.hpp"
#include "Hyprland.hpp"
#include "PrivateAccess.hpp"
#include "SeatState.hpp"
#include "Suspension.hpp"

#include <hyprland/src/Compositor.hpp>
#include <hyprland/src/desktop/view/Popup.hpp>
#include <hyprland/src/helpers/time/Time.hpp>
#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#endif
#include <hyprland/src/protocols/XDGShell.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>
#include <hyprland/src/protocols/core/Subcompositor.hpp>
#include <hyprland/src/protocols/types/SurfaceState.hpp>
#include <hyprland/src/render/Renderer.hpp>

#include <algorithm>
#include <chrono>
#include <format>
#include <map>
#include <memory>
#include <set>
#include <utility>
#include <vector>

namespace hyprmasq::wait {
    namespace {
        using std::chrono::milliseconds;

        int elapsedMs(Time::steady_tp since, Time::steady_tp now) {
            return sc<int>(std::chrono::duration_cast<milliseconds>(now - since).count());
        }

        // A commit is part of an animation when each box it damages is. A box is when it is at most MAX_SHARE of the
        // window, at least REPEATS commits since the last input, this one included, have damaged it within HISTORY, and,
        // at least AFTER_INPUT after the last input, the first of them came SPAN or more ago. Typing, which damages the
        // same field again and again, ends before SPAN has passed since its first key, the commits that answer input
        // come within AFTER_INPUT, and a box that animated before the input has to keep animating for SPAN after it.
        //
        // A box at most THIN wide or high is one already with its REPEATS commits since the last input. Such a box is
        // too thin for text, a check, a popup or a slider's handle, whatever answers the input, but it holds an overlay
        // scrollbar that fades in, which GTK does over a second at the pointer's first motion and again two seconds
        // later to fade it out, a caret that fades as it blinks, or a progress bar.
        //
        // A larger box is one when commits have damaged it without a pause of more than STEADY_GAP for STEADY_SPAN, and
        // SPAN has passed since the last input: a video, a 3D view or output that streams through a terminal, which
        // never stops drawing, so that waiting for it would only run into the deadline. The commits before the input
        // count here, since such a box has no other way to be told: what answers the input in it, as a scroll or a
        // page that loads, is over or pauses before STEADY_SPAN, and a window that drew like this before the input
        // gets SPAN to answer it.
        constexpr auto   HISTORY     = std::chrono::seconds(3);
        constexpr auto   SPAN        = milliseconds(1000);
        constexpr auto   AFTER_INPUT = milliseconds(500);
        constexpr int    REPEATS     = 3;
        constexpr double MAX_SHARE   = 0.15;
        constexpr double THIN        = 8;
        constexpr auto   STEADY_SPAN = milliseconds(2000);
        constexpr auto   STEADY_GAP  = milliseconds(250);
        // Two boxes are of the same thing when they overlap or touch, and the box around both is at most this much
        // larger than the larger of them.
        constexpr double SAME_BOX = 1.5;
        // How far from a point a box still counts as drawn at it, see CContentWatch::drewAt.
        constexpr double BESIDE = 8;
        // How long after a motion a control under the pointer may start to answer it: two frames and a half, or two turns
        // of a slow app's loop.
        constexpr auto HOVER_START = milliseconds(40);
        // The most damaged boxes kept, however often a window commits within HISTORY.
        constexpr size_t MAX_DAMAGE = 1024;
        // The most rectangles of a commit's damage that are joined into parts, and the most parts. A commit with more
        // damages one box around all of it.
        constexpr size_t MAX_RECTS = 64;
        constexpr size_t MAX_PARTS = 16;

        double area(const CBox& box) {
            return std::max(0.0, box.w) * std::max(0.0, box.h);
        }

        bool same(const CBox& a, const CBox& b) {
            return a.copy().expand(1).overlaps(b) && area(unite(a, b)) <= SAME_BOX * std::max(area(a), area(b));
        }

        // The parts of a region: the boxes around its rectangles that overlap or touch. A region keeps its rectangles in
        // bands, which cut a rectangle where another one beside it starts or ends, so the pieces of one rectangle touch.
        std::vector<CBox> parts(CRegion region) {
            const auto rects = region.getRects();
            if (rects.size() > MAX_RECTS)
                return {region.getExtents()};
            std::vector<CBox> boxes;
            for (const auto& r : rects) {
                CBox box{sc<double>(r.x1), sc<double>(r.y1), sc<double>(r.x2 - r.x1), sc<double>(r.y2 - r.y1)};
                for (bool joined = true; joined;) {
                    joined = false;
                    for (auto it = boxes.begin(); it != boxes.end(); ++it) {
                        if (it->copy().expand(1).overlaps(box)) {
                            box = unite(*it, box);
                            boxes.erase(it);
                            joined = true;
                            break;
                        }
                    }
                }
                boxes.push_back(box);
            }
            if (boxes.size() > MAX_PARTS)
                return {region.getExtents()};
            return boxes;
        }

        // Surface pixels per logical pixel: an X11 window's surface is scaled up when Hyprland forces zero scaling for
        // Xwayland, as input to it is (see surfaceAt in Session.cpp).
        double surfaceScale(const PHLWINDOW& window) {
            return hl::isX11(window) && hl::x11SurfaceScale(window) > 0 ? hl::x11SurfaceScale(window) : 1.0;
        }

        // The window's own box in window-local logical pixels: its xdg geometry, or the size of its surface.
        CBox contentBox(const PHLWINDOW& window) {
            if (const auto geometry = hl::xdgGeometry(window); geometry && geometry->w > 0)
                return {{0, 0}, geometry->size()};
            const auto surface = window->wlSurface() ? window->wlSurface()->resource() : nullptr;
            return surface ? CBox{{0, 0}, surface->m_current.size / surfaceScale(window)} : CBox{};
        }

        // Where a surface of the window lies, in window-local logical pixels, as screenshots place it.
        std::optional<Vector2D> surfaceOrigin(const PHLWINDOW& window, const CWLSurfaceResource* target) {
            const auto              geometry = geometryOffset(window);
            std::optional<Vector2D> found;
            auto                    find = [&](const SP<CWLSurfaceResource>& root, const Vector2D& base, const Vector2D& drawn) {
                if (!root || found)
                    return;
                root->breadthfirst(
                    [&](SP<CWLSurfaceResource> s, const Vector2D& offset, void*) {
                        if (!found && s.get() == target)
                            found = base + offset + (s == root ? drawn : Vector2D{});
                    },
                    nullptr);
            };
            // The window's own surface where Hyprland draws it (see drawnOffset), and its subsurfaces where they are.
            find(window->wlSurface() ? window->wlSurface()->resource() : nullptr, -geometry, drawnOffset(window));
            if (!found && hl::popupHead(window))
                hl::popupHead(window)->breadthfirst([&](SP<Desktop::View::CPopup> p, void*) { find(p->resource(), p->coordsRelativeToParent() - geometry, {}); }, nullptr);
            return found;
        }

        // Adds an animation's box to the list, joined with a box of the same thing, so that the boxes cover no part of the
        // window that no animation drew, as long as there are at most MAX_ANIMATIONS.
        constexpr size_t MAX_ANIMATIONS = 16;

        void merge(std::vector<CBox>& boxes, CBox box) {
            for (bool joined = true; joined;) {
                joined = false;
                for (auto it = boxes.begin(); it != boxes.end(); ++it) {
                    if (same(*it, box)) {
                        box = unite(*it, box);
                        boxes.erase(it);
                        joined = true;
                        break;
                    }
                }
            }
            if (boxes.size() < MAX_ANIMATIONS) {
                boxes.push_back(box);
                return;
            }
            // Beyond the limit, the box joins the one that grows the least, so that every animation stays covered.
            auto best = std::ranges::min_element(boxes, {}, [&](const CBox& b) { return area(unite(b, box)) - area(b); });
            *best     = unite(*best, box);
        }

        struct SWaiter {
            PHLWINDOWREF          window;
            milliseconds          quiet, timeout;
            Time::steady_tp       start = Time::steadyNow();
            CContentWatch         content;
            wl_event_source*      timer = nullptr;
            std::promise<SResult> promise;

            SWaiter(const PHLWINDOW& w, int quietMs, int timeoutMs) : window(w), quiet(quietMs), timeout(timeoutMs), content(w) {}
            ~SWaiter() {
                if (timer)
                    wl_event_source_remove(timer);
            }

            SResult result(bool settled, std::optional<SError> error = std::nullopt) const {
                std::optional<int> sinceInput;
                if (const auto w = window.lock())
                    if (const auto socket = socketState(w))
                        sinceInput = socket->framesSinceInput;
                return {.settled          = settled,
                        .waitedMs         = elapsedMs(start, Time::steadyNow()),
                        .frames           = sc<int>(content.commits),
                        .framesSinceInput = sinceInput,
                        .error            = std::move(error)};
            }
        };

        std::vector<std::unique_ptr<SWaiter>> waiters;

        // Removing the timer from within its own callback is fine: libwayland frees it after the dispatch.
        void finish(SWaiter* waiter, SResult result) {
            waiter->promise.set_value(std::move(result));
            std::erase_if(waiters, [waiter](const auto& w) { return w.get() == waiter; });
        }

        int tick(void* data) {
            auto*      waiter = static_cast<SWaiter*>(data);
            const auto w      = waiter->window.lock();
            if (!w || !hl::mapped(w)) {
                finish(waiter, waiter->result(false, SError{eErrorCode::WINDOW_GONE, "the window closed"}));
                return 0;
            }
            const auto now   = Time::steadyNow();
            auto       since = std::max(waiter->content.lastCommit, waiter->start);
            if (const auto socket = socketState(w); socket && socket->lastInput > since)
                since = socket->lastInput;
            if (now - since >= waiter->quiet)
                finish(waiter, waiter->result(true));
            else if (now - waiter->start >= waiter->timeout)
                finish(waiter, waiter->result(false));
            else
                wl_event_source_timer_update(waiter->timer, 10);
            return 0;
        }

        // How long before the end of its quiet phase a wait asks the app for a sign of life: a frame at 60 Hz, which an
        // app that is not busy answers within.
        constexpr auto ASK_BEFORE = milliseconds(16);
        // How long an app that was busy gets to draw once it has answered: three of the frame callbacks that a hidden
        // window draws at.
        constexpr auto RESUME = milliseconds(48);

        // The most answers that count for the proof in one wait, see SAppQueue: an app that is not busy gives them within
        // the 50 ms that follow a click anyway. A wait for an app that may have more to handle, as after a macro with thousands
        // of keys, ends as it would without the proof, and the next one goes on from what the answers have proven.
        constexpr int MAX_ANSWERS = 200;
        // An answer that takes longer is a long one. In every turn of a slow loop, one comes to a ping that goes out a frame
        // after the answer before at the latest.
        constexpr auto QUICK = ASK_BEFORE / 2;
        // How long after the user's focus was on the app's connection its queue may hold events of theirs.
        constexpr auto USER_GONE = milliseconds(1000);

        struct SChangeWaiter {
            PHLWINDOWREF                   window;
            std::shared_ptr<CContentWatch> content;
            std::shared_ptr<SDragRecord>   drags;
            std::string                    socketId; // of the socket that content and drags count for
            SChangeOptions                 options;
            std::vector<CBox>              animated; // drawn during the wait
            Time::steady_tp                start = Time::steadyNow(), lastInput = start;
            bool                           changing = false;    // in the change phase
            std::optional<Time::steady_tp> asked;               // when it asked the app for a sign of life, see check()
            std::optional<Time::steady_tp> heldSince;           // when the busy app first kept it from ending
            std::optional<Time::steady_tp> resumed;             // when that app first answered after that
            int                            count = 0;           // of the pings of options.answers
            std::optional<uint64_t>        countOwed;           // the number of the last of them, while the app has yet to answer it
            wl_event_source*               nextCount = nullptr; // sends the next of them
            // The pings of options.answeredMs, which this wait alone asks for, one after the answer to the one before.
            std::shared_ptr<SAppQueue> queue;
            uint64_t                   inputs = 0, handledBefore = 0; // the queue's, when the answers began to count
            int                        answers = 0;                   // in a row since then
            int                        budget  = MAX_ANSWERS;         // how many more may count
            std::optional<uint64_t>    owed;                          // the number of the ping that the app has yet to answer
            // When the last ping went out, the last two that the app answered did, and the last answer came.
            Time::steady_tp  askedAt = {}, answeredFrom = {}, answeredBefore = {}, answeredAt = {};
            Time::steady_tp  due     = {}; // when the wait may end `answered` at the earliest, as check() saw it last
            Time::steady_tp  endsAt  = {}; // when its phase ends, likewise
            Time::steady_tp  late    = {}; // when the app answered after it had been busy
            wl_event_source* timer   = nullptr;
            Time::steady_tp  checkAt = {}; // when the timer fires next
            // The last ping went out right on an answer, and while the app had nothing to handle. The last answer took long.
            bool                        wholeTurn = false, idle = false, wasLong = false, sawLong = false;
            wl_event_source*            next = nullptr; // sends the next ping
            CHyprSignalListener         commit, answer, queueAnswer, unmap, destroy, dragChange;
            std::promise<SChangeResult> promise;
            // Keeps a hidden window from being told that it is suspended while the wait runs, see check().
            std::optional<suspension::CAwake> awake;

            ~SChangeWaiter() {
                if (timer)
                    wl_event_source_remove(timer);
                if (next)
                    wl_event_source_remove(next);
                if (nextCount)
                    wl_event_source_remove(nextCount);
            }

            // Begins the count of the answers in a row again when input went out since the last ping.
            void begin() {
                if (inputs == queue->inputs)
                    return;
                inputs        = queue->inputs;
                handledBefore = queue->handled;
                answers       = 0;
            }

            // Counts an answer for the proof, see SAppQueue.
            void credit() {
                if (inputs == queue->inputs && ++answers > 2)
                    queue->handled = std::max(queue->handled, std::min(queue->events, handledBefore + answers - 2));
            }

            // Sends the next ping of options.answers once the events at hand are handled, so that answers which come
            // together, as to pings of Hyprland's own that a stopped app owed, count as one.
            void countNext() {
                if (nextCount)
                    return;
                nextCount = wl_event_loop_add_idle(
                    hl::compositor()->m_wlEventLoop,
                    [](void* data) {
                        auto* self      = static_cast<SChangeWaiter*>(data);
                        self->nextCount = nullptr; // libwayland removes it after this call
                        if (!self->queue->base)
                            return;
                        self->begin();
                        self->countOwed = self->queue->ping();
                    },
                    this);
            }

            void counted() {
                if (!countOwed || queue->pongs < *countOwed)
                    return;
                countOwed.reset();
                credit();
                if (++count < *options.answers)
                    countNext();
                else
                    wake();
            }

            // Sends the next ping once the events at hand are handled, so that answers which come together, as to pings of
            // Hyprland's own that a stopped app owed, count as one.
            void askNext() {
                if (next)
                    return;
                next = wl_event_loop_add_idle(
                    hl::compositor()->m_wlEventLoop,
                    [](void* data) {
                        auto* self = static_cast<SChangeWaiter*>(data);
                        self->next = nullptr; // libwayland removes it after this call
                        self->ask();
                    },
                    this);
            }

            void ask() {
                if (owed || !queue->base)
                    return;
                begin();
                askedAt   = Time::steadyNow();
                wholeTurn = askedAt - answeredAt < milliseconds(3);
                idle      = queue->handled == queue->events;
                owed      = queue->ping();
            }

            void gotAnswer() {
                if (!owed || queue->pongs < *owed)
                    return;
                owed.reset();
                const auto now  = Time::steadyNow();
                const auto took = now - askedAt;
                answeredBefore  = std::exchange(answeredFrom, askedAt);
                answeredAt      = now;
                // Of long answers one after the other only the first is one that comes late: the app is slow, or works
                // through its input, and each of them would put the end off again.
                const bool isLong = took > std::max<Time::steady_dur>(RESUME, 2 * queue->pace);
                if (isLong && !wasLong)
                    late = now;
                wasLong = isLong;
                // A long answer tells of a turn when its ping went out right on the answer before, and when the app had nothing
                // to handle, or took about as long as it always does.
                sawLong = sawLong || took >= QUICK;
                if (wholeTurn && took >= QUICK && ((idle && inputs == queue->inputs) || (took >= queue->pace * 3 / 4 && took <= queue->pace * 5 / 4)))
                    queue->turned(now, took);
                else if (wholeTurn && idle && took < QUICK)
                    queue->alike = 0;
                // Input that came since the ping went out begins the proof again. The first answer shows that the app has
                // read the events, and one may be to a ping of Hyprland's. Two waits may see the same events handled.
                if (inputs == queue->inputs && budget > 0) {
                    --budget;
                    credit();
                }
                // A phase that is over waits for the proof only with an app that is not slow, so check() sees each answer
                // of a slow one then.
                if (proving() ? !slow() || now < endsAt : !slow() && answeredFrom >= due && !fresh())
                    askNext();
                else
                    wake();
            }

            // More answers bring the proof further.
            bool proving() const {
                return !options.pointer && !handled() && budget > 0;
            }

            // The app always takes a frame or so for its answers, see SAppQueue::pace. It would owe one at any time.
            bool slow() const {
                return queue->pace >= QUICK;
            }

            // The app has answered two pings in a row that went out once the wait could end: one that has become busy since
            // then has answered those before it all the same.
            bool fresh() const {
                return answeredBefore >= due;
            }

            // A slow app is not busier than it always is.
            bool keepsPace(Time::steady_tp now) const {
                return !owed || now - askedAt <= 2 * queue->pace;
            }

            // A whole wait without a long answer, nor one that is owed for long, shows that the app is not slow, or no longer.
            // Quick answers alone do not: a slow app gives some between two turns, and a wait may end before the long one.
            void ends(Time::steady_tp now) {
                if (options.answeredMs && queue && answeredBefore > start && !sawLong && !(owed && now - askedAt >= QUICK)) {
                    queue->pace  = {};
                    queue->alike = 0;
                }
            }

            // The app keeps a phase that is over from ending, see SChangeOptions::answeredMs.
            bool holds(Time::steady_tp now) const {
                if (slow())
                    return !keepsPace(now) && now - askedAt < CContentWatch::ANSWER_MAX;
                if (owed)
                    return now - askedAt < CContentWatch::ANSWER_MAX;
                return proving() || answeredFrom < endsAt;
            }

            // The app has handled all of the input that it was sent.
            bool handled() const {
                return inputs == queue->inputs && queue->handled == queue->events && answers >= SAppQueue::LEAST_ANSWERS;
            }

            // Asks once more after a look at the window that did not end the wait: for the proof, for fresh(), for an ending
            // that is due, or a frame after the last answer. The last three do not count for the proof beyond its budget.
            void keepAsking(Time::steady_tp now) {
                if (owed || next)
                    return;
                if (proving() || now - answeredAt >= ASK_BEFORE || (!slow() && ((due <= now && !fresh()) || (endsAt <= now && answeredFrom < endsAt))))
                    ask();
            }

            // Signal handlers only wake the timer, which may end the wait, so nothing is destroyed while a signal runs. A
            // timer that is about to fire keeps its time: a slow app's answer comes with the frame that would end the quiet.
            void wake() {
                if (checkAt > Time::steadyNow() + milliseconds(1))
                    checkIn(1);
            }
            void checkIn(int ms) {
                checkAt = Time::steadyNow() + milliseconds(ms);
                wl_event_source_timer_update(timer, ms);
            }

            // A drag-and-drop after the caller's has started.
            bool dragged() const {
                return options.drags && drags->id > *options.drags;
            }
            // When the last drag-and-drop after the caller's ended, once it has.
            std::optional<Time::steady_tp> dragEnded() const {
                if (!dragged() || drags->pending())
                    return std::nullopt;
                return drags->endedAt;
            }

            // The start of the quiet phase's quiet: the last change, input or drag's end.
            Time::steady_tp quietSince() const {
                return std::max({content->lastChange, lastInput, start, dragEnded().value_or(start)});
            }

            SChangeResult result(std::string_view ended) const {
                const auto now = Time::steadyNow();
                const auto w   = window.lock();
                return {.ended        = ended,
                        .commits      = content->commits,
                        .commitsSince = content->commits > options.since ? content->commits - options.since : 0,
                        .socketId     = socketId,
                        .quietMs      = elapsedMs(quietSince(), now),
                        .elapsedMs    = elapsedMs(start, now),
                        .heldMs       = heldSince ? elapsedMs(*heldSince, now) : 0,
                        .resizing     = w && hl::mapped(w) && hyprmasq::resizing(w),
                        .animated     = animated,
                        .error        = std::nullopt};
            }
        };

        std::vector<std::unique_ptr<SChangeWaiter>> changeWaiters;

        // The hold of a wait that ended by itself stays for AWAKE_AFTER. A capture or input follows such a wait at once,
        // and a window that is told in between that it is suspended may draw in answer: Firefox commits a frame that
        // changes nothing, which whoever looks at the window next cannot tell from new content, so that a page scroll
        // never finds the view that it measures from at rest. A session keeps its window from being told for as long
        // after input. Nobody goes on after a wait that was cancelled.
        constexpr auto AWAKE_AFTER = milliseconds(1000);

        struct SKeptAwake {
            suspension::CAwake awake;
            Time::steady_tp    until;
        };
        std::vector<SKeptAwake> keptAwake;
        wl_event_source*        keptAwakeTimer = nullptr;

        int dropKeptAwake(void*) {
            const auto now = Time::steadyNow();
            std::erase_if(keptAwake, [&](const SKeptAwake& kept) { return kept.until <= now; });
            if (!keptAwake.empty()) {
                const auto next = std::ranges::min(keptAwake, {}, &SKeptAwake::until).until;
                wl_event_source_timer_update(keptAwakeTimer, std::max<int64_t>(1, std::chrono::ceil<milliseconds>(next - now).count()));
            }
            return 0;
        }

        void keepAwake(SChangeWaiter* waiter) {
            if (!waiter->awake)
                return;
            if (!keptAwakeTimer)
                keptAwakeTimer = wl_event_loop_add_timer(hl::compositor()->m_wlEventLoop, dropKeptAwake, nullptr);
            // Without a timer the hold ends with the wait, as before.
            if (!keptAwakeTimer)
                return;
            keptAwake.push_back({.awake = *waiter->awake, .until = Time::steadyNow() + AWAKE_AFTER});
            dropKeptAwake(nullptr);
        }

        // A popup that the app has asked for and that has not drawn yet.
        bool popupPending(const PHLWINDOW& w) {
            const auto head    = hl::popupHead(w);
            bool       pending = false;
            if (head)
                head->breadthfirst([&](SP<Desktop::View::CPopup> popup, void*) { pending = pending || (popup != head && popup->resource() && !hl::mapped(popup)); }, nullptr);
            return pending;
        }

        void finish(SChangeWaiter* waiter, SChangeResult result) {
            waiter->ends(Time::steadyNow());
            waiter->promise.set_value(std::move(result));
            std::erase_if(changeWaiters, [waiter](const auto& w) { return w.get() == waiter; });
        }

        bool closed(const SChangeWaiter* waiter) {
            const auto w = waiter->window.lock();
            return !w || !hl::mapped(w);
        }

        // Ends the wait once an ending holds, otherwise looks again for the next frame.
        void check(SChangeWaiter* waiter) {
            const auto now = Time::steadyNow();
            const auto w   = waiter->window.lock();
            if (!w || !hl::mapped(w)) {
                finish(waiter, waiter->result("window_closed"));
                return;
            }
            // Once the socket is gone, no more input arrives.
            if (const auto socket = socketState(w))
                waiter->lastInput = socket->lastInput;
            waiter->content->sendFrames();

            const auto& options    = waiter->options;
            const auto  deadlineAt = waiter->start + milliseconds(options.deadlineMs);
            if (options.answers) {
                const bool answered = waiter->count >= *options.answers;
                if (answered || deadlineAt <= now) {
                    keepAwake(waiter);
                    finish(waiter, waiter->result(answered ? "answered" : "timeout"));
                } else
                    waiter->checkIn(sc<int>(std::clamp<int64_t>(std::chrono::ceil<milliseconds>(deadlineAt - now).count(), 1, 16)));
                return;
            }
            Time::steady_tp  phaseEnd;
            std::string_view phaseEnding;
            // A window that has not caught up with a resize shows a frame of another size, so it is not quiet yet, and
            // neither is one whose drag-and-drop goes on.
            bool behind = waiter->dragged() && waiter->drags->pending();
            // The app owes an answer, see below.
            bool                           busy = false;
            std::optional<Time::steady_tp> wakeAt;
            // An app that was busy may show what it did only with its next frame, which it draws after its answer.
            Time::steady_tp resumed;
            const bool      asks = options.answeredMs && waiter->queue;
            if (asks) {
                waiter->queue->noteUser();
                resumed        = waiter->late + RESUME;
                const auto due = waiter->due = std::max(waiter->lastInput + milliseconds(*options.answeredMs), resumed);
                if (due > now)
                    wakeAt = due;
                else if ((waiter->slow() ? waiter->keepsPace(now) : !waiter->owed && waiter->fresh()) && (options.pointer || waiter->handled()) && due <= deadlineAt && !behind &&
                         !waiter->drags->pending() && !popupPending(w) && !hyprmasq::resizing(w) && now - waiter->queue->userAt >= USER_GONE &&
                         !(options.at && waiter->content->drewAt(*options.at, options.since)) &&
                         !(options.pointer && waiter->content->movedAt(*options.pointer, options.since, waiter->lastInput))) {
                    keepAwake(waiter);
                    finish(waiter, waiter->result("answered"));
                    return;
                }
            }
            // A drag-and-drop that ended answers the input, as a redraw does.
            if (waiter->changing && waiter->dragEnded())
                waiter->changing = false;
            if (waiter->changing) {
                phaseEnd    = waiter->start + milliseconds(*options.expectMs);
                phaseEnding = "no_redraw";
            } else {
                phaseEnd    = waiter->quietSince() + milliseconds(options.quietMs);
                phaseEnding = "quiet";
                behind      = behind || hyprmasq::resizing(w);
                // A window that draws nothing may be about to: its app can be busy with the frame. A GTK 4 app was for
                // 330 to 560 ms when it first scrolled past the end of a page, whose glow it had never drawn, and the
                // last part of the scroll came with that frame. So the app has to answer a ping before the phase ends,
                // which it cannot while it is busy. It is asked ASK_BEFORE the end, so that the answer costs an idle app
                // no time, and again when the window has changed since.
                //
                // An app that was busy with an event, and not with a frame, may answer first and draw what the event
                // changed after that. So the first answer that comes late leaves it RESUME, and it is asked once more.
                // Only once: an app that always takes longer than ASK_BEFORE to answer would hold the wait for good.
                if (options.holdBusy) {
                    if (waiter->resumed)
                        phaseEnd = std::max(phaseEnd, *waiter->resumed + RESUME);
                    if (waiter->asked && *waiter->asked < std::max(waiter->quietSince(), waiter->resumed.value_or(waiter->start)))
                        waiter->asked.reset();
                    if (!waiter->asked && phaseEnd - ASK_BEFORE <= now) {
                        waiter->asked = now;
                        waiter->content->ask();
                    }
                    busy = busy || !waiter->content->answering();
                    if (!waiter->asked)
                        wakeAt = phaseEnd - ASK_BEFORE;
                    if (busy && !behind && phaseEnd <= now && !waiter->heldSince)
                        waiter->heldSince = now;
                }
            }
            phaseEnd = std::max(phaseEnd, resumed);
            if (asks) {
                waiter->endsAt = phaseEnd;
                busy           = busy || (phaseEnd <= now && waiter->holds(now));
            }
            // The phase's ending wins a tie with the deadline: it holds just as well and says more.
            if (!behind && !busy && phaseEnd <= now && phaseEnd <= deadlineAt) {
                keepAwake(waiter);
                finish(waiter, waiter->result(phaseEnding));
                return;
            }
            if (deadlineAt <= now) {
                keepAwake(waiter);
                finish(waiter, waiter->result("timeout"));
                return;
            }
            if (asks)
                waiter->keepAsking(now);
            // The window can stop being rendered at any moment, and then only this sends it frame callbacks.
            const auto next  = behind || busy ? deadlineAt : std::min({wakeAt.value_or(phaseEnd), phaseEnd, deadlineAt});
            const auto delay = std::clamp<int64_t>(std::chrono::ceil<milliseconds>(next - now).count(), 1, 16);
            waiter->checkIn(sc<int>(delay));
        }
    }

    namespace {
        // True for a commit that draws, unlike one that only sets something, such as an input region or a barrier.
        bool draws(const SSurfaceState& commit) {
            return commit.updated.bits.buffer || commit.updated.bits.damage;
        }

        // The answers that the queue asks for when it is made, and the ms between them.
        constexpr int FIRST_ANSWERS = 5, LEARN_EVERY = 10;
        // So many turns in a row that take about as long make a pace, or change it. An app that loads something or stalls
        // once has long turns too, but it is busy then, and not slow.
        constexpr int ALIKE_TURNS = 3;

        // Also after the window's socket is closed: what the app was sent may still be in its queue then.
        std::vector<std::shared_ptr<SAppQueue>> queues;

        std::shared_ptr<SAppQueue> queueFor(const PHLWINDOW& window) {
            std::erase_if(queues, [](const auto& q) { return q->base.expired(); });
            const auto surface = hl::isX11(window) ? nullptr : window->resource();
            if (!surface || surface->m_role->role() != SURFACE_ROLE_XDG_SHELL)
                return nullptr;
            if (const auto known = queueOf(surface->client()))
                return known;
            const auto xdg  = sc<CXDGSurfaceRole*>(surface->m_role.get())->m_xdgSurface.lock();
            const auto base = xdg ? xdg->m_owner.lock() : nullptr;
            if (!base)
                return nullptr;
            auto queue           = std::make_shared<SAppQueue>();
            queue->client        = surface->client();
            queue->base          = base;
            queue->pong          = base->m_events.pong.listen([q = queue.get()] {
                q->pongs = std::min(q->pongs + 1, q->pings);
                if (q->learning && q->pongs >= q->learning) {
                    q->learning    = 0;
                    const auto now = Time::steadyNow(), before = std::exchange(q->learnedAt, now);
                    // A long answer ends a turn, which began with the answer before.
                    if (now - q->askedAt >= QUICK)
                        q->turned(now, q->learned ? now - before : now - q->askedAt);
                    else
                        q->alike = 0;
                    if (++q->learned < FIRST_ANSWERS && q->learnTimer)
                        wl_event_source_timer_update(q->learnTimer, LEARN_EVERY);
                }
                q->answered.emit();
            });
            queue->keyboardFocus = hl::seat()->m_events.keyboardFocusChange.listen([q = queue.get()] { q->noteUser(); });
            queue->pointerFocus  = hl::seat()->m_events.pointerFocusChange.listen([q = queue.get()] { q->noteUser(); });
            queue->noteUser();
            queue->learnTimer = wl_event_loop_add_timer(
                hl::compositor()->m_wlEventLoop,
                [](void* data) {
                    static_cast<SAppQueue*>(data)->learn();
                    return 0;
                },
                queue.get());
            queue->learn();
            queues.push_back(queue);
            return queue;
        }
    }

    std::shared_ptr<SAppQueue> queueOf(wl_client* client) {
        const auto it = std::ranges::find_if(queues, [&](const auto& q) { return q->client == client && !q->base.expired(); });
        return it == queues.end() ? nullptr : *it;
    }

    void SAppQueue::sent(int count, eHeldBack kind) {
        if (count < 1)
            return;
        ++inputs;
        // Another event lets out the one that GDK held back, which counts from now on.
        if (last != eHeldBack::NONE && last != kind)
            ++events;
        if (kind == eHeldBack::NONE)
            events += count;
        last = kind;
    }

    uint64_t SAppQueue::ping() {
        if (const auto b = base.lock())
            b->ping();
        return ++pings;
    }

    SAppQueue::~SAppQueue() {
        if (learnTimer)
            wl_event_source_remove(learnTimer);
    }

    void SAppQueue::turned(Time::steady_tp now, Time::steady_dur took) {
        // Waits on several windows of the client may each measure the same turn.
        if (now - took < turnedAt)
            return;
        turnedAt         = now;
        const auto about = [&](Time::steady_dur turn) { return took >= turn * 3 / 4 && took <= turn * 5 / 4; };
        alike            = alike > 0 && about(lastTurn) ? alike + 1 : 1;
        lastTurn         = took;
        if (alike >= ALIKE_TURNS || about(pace))
            pace = took;
    }

    void SAppQueue::learn() {
        askedAt  = Time::steadyNow();
        learning = ping();
    }

    void SAppQueue::noteUser() {
        const auto on  = [&](const WP<CWLSurfaceResource>& focus) { return focus && focus->client() == client; };
        const bool now = on(hl::seatState().keyboardFocus) || on(hl::seatState().pointerFocus);
        if (now || userOn)
            userAt = Time::steadyNow();
        userOn = now;
    }

    CContentWatch::CContentWatch(const PHLWINDOW& window) : m_window(window), m_queue(queueFor(window)) {
        forEachSurface(window, [&](SP<CWLSurfaceResource> s) {
            m_surfaces[s.get()] = watch(s);
            for (const auto& state : statesOf(s->m_stateQueue)) {
                if (awaitsPresent(*state) && draws(*state))
                    m_heldBefore.emplace_back(s, state);
            }
        });
        // Hyprland pings every app too, and the signal does not tell whose ping was answered. The answer to one of
        // Hyprland's that comes after ask() shows as well that the app is back in its event loop.
        m_pong = window->backend().m_events.pong.listen([this] {
            m_asked.reset();
            answered.emit();
        });
    }

    CContentWatch::~CContentWatch() {
        if (m_rescan)
            wl_event_source_remove(m_rescan);
        if (m_present)
            wl_event_source_remove(m_present);
    }

    void CContentWatch::count(uint64_t n, std::vector<CBox> boxes) {
        const auto now = Time::steadyNow();
        commits += n;
        if (boxes.empty())
            m_unknown = commits;
        lastCommit            = now;
        const bool isAnimated = !boxes.empty() && std::ranges::all_of(boxes, [&](const CBox& box) { return animated(box, now); });
        if (!isAnimated) {
            lastChange       = now;
            lastChangeCommit = commits;
        }
        for (const auto& box : boxes)
            m_damage.push_back({.at = now, .box = box, .commit = commits});
        lastAnimated = isAnimated ? std::move(boxes) : std::vector<CBox>{};
        while (!m_damage.empty() && (now - m_damage.front().at > HISTORY || m_damage.size() > MAX_DAMAGE)) {
            m_forgotten = m_damage.front().commit;
            m_damage.pop_front();
        }
        committed.emit();
    }

    std::optional<std::vector<CBox>> CContentWatch::animationSince(uint64_t since) const {
        // A commit that is part of an animation has boxes, so every commit after since is in m_damage unless it left it.
        if (lastChangeCommit > since || m_forgotten > since)
            return std::nullopt;
        // A commit also counts as part of an animation when its box only overlaps the boxes before it, as one that
        // redraws the whole line that a caret blinks in. That is enough for a wait, which looks at the window again
        // afterwards. Here it is not: a box has to lie where an earlier commit drew a box of the same thing, within the
        // logical pixel that its edge can reach into.
        const auto drawnBefore = [&](const SDamage& d) {
            return std::ranges::any_of(m_damage, [&](const SDamage& e) {
                return e.commit < d.commit && area(e.box) <= SAME_BOX * area(d.box) && d.box.x >= e.box.x - 1 && d.box.y >= e.box.y - 1 &&
                    d.box.x + d.box.w <= e.box.x + e.box.w + 1 && d.box.y + d.box.h <= e.box.y + e.box.h + 1;
            });
        };
        // A box larger than MAX_SHARE is an animation for a wait once it keeps redrawing, as a video does, but what the
        // window draws within it, such as a dialog over a game, cannot be told from the animation, so it is no evidence
        // that the window shows what it showed.
        const auto window = m_window.lock();
        if (!window)
            return std::nullopt;
        const double      largest = MAX_SHARE * area(contentBox(window));
        std::vector<CBox> boxes;
        for (const auto& d : m_damage) {
            if (d.commit <= since)
                continue;
            if (area(d.box) > largest || !drawnBefore(d))
                return std::nullopt;
            merge(boxes, d.box);
        }
        return boxes;
    }

    bool CContentWatch::animated(const CBox& box, Time::steady_tp now) const {
        const auto window = m_window.lock();
        if (!window || area(box) <= 0)
            return false;
        if (area(box) > MAX_SHARE * area(contentBox(window))) {
            if (now - lastInput < SPAN)
                return false;
            // The commits are in the order they came, so the last pause before this one is where its run began. Only
            // damage that covers the box, within the logical pixel that its edge can reach into, and is not much
            // larger continues it: a spinner within the box, or a video beside the rest of it, is no evidence that all
            // of the box redraws.
            const auto covers = [&](const CBox& d) {
                return area(d) <= SAME_BOX * area(box) && box.x >= d.x - 1 && box.y >= d.y - 1 && box.x + box.w <= d.x + d.w + 1 && box.y + box.h <= d.y + d.h + 1;
            };
            std::optional<Time::steady_tp> began, last;
            for (const auto& d : m_damage) {
                if (now - d.at > HISTORY || !covers(d.box))
                    continue;
                if (!last || d.at - *last > STEADY_GAP)
                    began = d.at;
                last = d.at;
            }
            return last && now - *last <= STEADY_GAP && now - *began >= STEADY_SPAN;
        }
        const bool thin = std::min(box.w, box.h) <= THIN;
        if (!thin && now - lastInput < AFTER_INPUT)
            return false;
        int                            repeats = 1;
        std::optional<uint64_t>        counted;
        std::optional<Time::steady_tp> first;
        for (const auto& d : m_damage) {
            // Only commits since the last input are evidence, so that a box that animated before it cannot make the
            // window's answer in that box look like animation. A commit counts once, however many of its boxes match.
            if (d.at < lastInput || now - d.at > HISTORY || d.commit == counted || !same(d.box, box))
                continue;
            ++repeats;
            counted = d.commit;
            first   = first ? std::min(*first, d.at) : d.at;
        }
        return repeats >= REPEATS && (thin || (first && now - *first >= SPAN));
    }

    // The boxes that a commit damaged, one around each part of its damage, in window-local logical pixels, or none when
    // they are not known, as for a surface not in the window's tree. Damage in buffer pixels is scaled to the surface; a
    // transformed or cropped buffer counts as damaged whole, and so does a new buffer without damage.
    std::vector<CBox> CContentWatch::damageBoxes(const SP<CWLSurfaceResource>& surface, const SSurfaceState& state) const {
        const auto window = m_window.lock();
        if (!window || !surface)
            return {};
        const auto origin = surfaceOrigin(window, surface.get());
        if (!origin)
            return {};
        const Vector2D size = state.size.x > 0 && state.size.y > 0 ? state.size : surface->m_current.size;
        if (size.x <= 0 || size.y <= 0)
            return {};
        CRegion damage;
        if (state.transform == WL_OUTPUT_TRANSFORM_NORMAL && !state.viewport.hasSource) {
            damage.add(state.damage);
            if (state.bufferSize.x > 0 && state.bufferSize.y > 0) {
                CRegion buffer = state.bufferDamage;
                damage.add(buffer.scale(Vector2D{size.x / state.bufferSize.x, size.y / state.bufferSize.y}));
            }
            damage.intersect(0, 0, size.x, size.y);
        }
        if (damage.empty())
            damage = CRegion{0, 0, size.x, size.y};
        auto boxes = parts(damage);
        // Subsurfaces of an X11 window lie at surface pixels too.
        for (auto& box : boxes)
            box.translate(*origin).scale(1.0 / surfaceScale(window));
        return boxes;
    }

    CContentWatch::SWatched CContentWatch::watch(const SP<CWLSurfaceResource>& s) {
        SWatched watched{.surface = s, .listeners = {}};
        auto&    listeners = watched.listeners;
        listeners.push_back(s->m_events.stateCommit.listen([this, surface = WP<CWLSurfaceResource>(s)](WP<SSurfaceState> state) {
            // The state queue owns its states through unique pointers, which cannot be locked.
            const auto* st = state.get();
            if (st && draws(*st))
                count(1, damageBoxes(surface.lock(), *st));
        }));
        // A null buffer, which unmaps the surface, is applied at once without a queued state.
        listeners.push_back(s->m_events.precommit.listen([this, surface = WP<CWLSurfaceResource>(s)] {
            if (surface && !surface->m_pending.buffer && surface->m_pending.updated.bits.buffer)
                count();
        }));
        // The new subsurface is already in the tree, and a buffer for it can follow in the same batch of requests.
        listeners.push_back(s->m_events.newSubsurface.listen([this] { scan(); }));
        listeners.push_back(s->m_events.destroy.listen([this] { scanLater(); }));
        if (s->m_role->role() == SURFACE_ROLE_SUBSURFACE) {
            if (auto subsurface = sc<CSubsurfaceRole*>(s->m_role.get())->m_subsurface.lock())
                listeners.push_back(subsurface->m_events.destroy.listen([this] { scanLater(); }));
        } else if (s->m_role->role() == SURFACE_ROLE_XDG_SHELL) {
            if (auto xdg = sc<CXDGSurfaceRole*>(s->m_role.get())->m_xdgSurface.lock()) {
                // Hyprland adds a new popup to the window's popup tree in a listener of its own, which may run after
                // this one. A popup can draw only after a configure round trip, so a scan once the batch is handled
                // sees it before its first buffer.
                listeners.push_back(xdg->m_events.newPopup.listen([this] { scanLater(); }));
                listeners.push_back(xdg->m_events.destroy.listen([this] { scanLater(); }));
                if (auto popup = xdg->m_popup.lock())
                    listeners.push_back(popup->m_events.destroy.listen([this] { scanLater(); }));
            }
        }
        return watched;
    }

    void CContentWatch::scan() {
        const auto window = m_window.lock();
        if (!window)
            return;
        std::set<CWLSurfaceResource*> present;
        uint64_t                      changes = 0;
        forEachSurface(window, [&](SP<CWLSurfaceResource> s) {
            present.insert(s.get());
            if (auto it = m_surfaces.find(s.get()); it != m_surfaces.end() && !it->second.surface.expired())
                return;
            m_surfaces[s.get()] = watch(s);
            ++changes;
        });
        if (std::erase_if(m_surfaces, [&](const auto& entry) { return !present.contains(entry.first) || entry.second.surface.expired(); }) > 0)
            ++changes;
        if (changes > 0)
            count(changes);
    }

    // Destruction signals come before the surface leaves the tree, and a new popup joins it in a listener that may run
    // after this one. Idle sources run once the current batch of events is handled.
    void CContentWatch::scanLater() {
        if (m_rescan)
            return;
        m_rescan = wl_event_loop_add_idle(
            hl::compositor()->m_wlEventLoop,
            [](void* data) {
                auto* self     = static_cast<CContentWatch*>(data);
                self->m_rescan = nullptr; // libwayland removes it after this call
                self->scan();
            },
            this);
    }

    void CContentWatch::sendFrames() {
        const auto window = m_window.lock();
        const auto now    = Time::steadyNow();
        if (!window || !hl::mapped(window) || rendered(window) || now - m_lastFrames < milliseconds(16))
            return;
        m_lastFrames = now;
        bool called = false, held = false, paced = false;
        forEachSurface(window, [&](SP<CWLSurfaceResource> s) {
            called = called || !s->m_current.callbacks.empty();
            held   = held || awaitsPresent(*s);
            paced  = paced || (s->m_current.waitingOnPresentation && waitsForMonitors(*s));
            s->frame(now);
        });
        // Nothing has counted the commits that waited as this watch began. The window shows those that still wait only now,
        // which a wait for a starved window takes for its redraw.
        if (std::erase_if(m_heldBefore, [](const auto& before) { return before.surface && awaitsPresent(*before.surface) && before.commit && awaitsPresent(*before.commit); }))
            count();
        m_fed = m_fed || called || held || paced;
        if (held || paced)
            presentLater();
    }

    void CContentWatch::presentLater() {
        if (m_present)
            return;
        m_present = wl_event_loop_add_idle(
            hl::compositor()->m_wlEventLoop,
            [](void* data) {
                auto* self        = static_cast<CContentWatch*>(data);
                self->m_present   = nullptr; // libwayland removes it after this call
                const auto window = self->m_window.lock();
                // This can close the window and its socket, and with them this watch.
                if (window && hl::mapped(window))
                    present(window, false);
            },
            this);
    }

    void CContentWatch::ask() {
        const auto window = m_window.lock();
        if (!window || !hl::mapped(window) || hl::isX11(window))
            return;
        if (!m_asked)
            m_asked = Time::steadyNow();
        if (m_queue)
            m_queue->ping();
        else
            window->backend().ping();
    }

    bool CContentWatch::answering() const {
        return !m_asked || Time::steadyNow() - *m_asked >= ANSWER_MAX;
    }

    bool CContentWatch::drewAt(const Vector2D& point, uint64_t since) const {
        return m_forgotten > since || m_unknown > since ||
            std::ranges::any_of(m_damage, [&](const SDamage& d) { return d.commit > since && d.box.copy().expand(BESIDE).containsPoint(point); });
    }

    bool CContentWatch::movedAt(const Vector2D& point, uint64_t since, Time::steady_tp motion) const {
        if (m_forgotten > since || m_unknown > since)
            return true;
        const auto starts = motion + std::max<Time::steady_dur>(HOVER_START, m_queue ? 2 * m_queue->pace : Time::steady_dur{});
        // The box around what each commit drew at the point.
        std::vector<std::pair<uint64_t, CBox>> drawn;
        for (const auto& d : m_damage) {
            if (d.commit <= since || !d.box.copy().expand(BESIDE).containsPoint(point))
                continue;
            if (d.at < motion || (drawn.empty() && d.at > starts))
                return true;
            if (!drawn.empty() && drawn.back().first == d.commit)
                drawn.back().second = unite(drawn.back().second, d.box);
            else
                drawn.emplace_back(d.commit, d.box);
        }
        return std::ranges::any_of(drawn, [&](const auto& entry) {
            const auto &a = entry.second, &b = drawn.front().second;
            return std::abs(a.x - b.x) > 1 || std::abs(a.y - b.y) > 1 || std::abs(a.x + a.w - b.x - b.w) > 1 || std::abs(a.y + a.h - b.y - b.h) > 1;
        });
    }

    std::expected<std::future<SResult>, SError> start(const PHLWINDOW& window, int quietMs, int timeoutMs) {
        auto waiter   = std::make_unique<SWaiter>(window, quietMs, timeoutMs);
        waiter->timer = wl_event_loop_add_timer(hl::compositor()->m_wlEventLoop, tick, waiter.get());
        if (!waiter->timer)
            return std::unexpected(SError{eErrorCode::INTERNAL, "cannot start a timer"});
        wl_event_source_timer_update(waiter->timer, 10);
        auto future = waiter->promise.get_future();
        waiters.push_back(std::move(waiter));
        return future;
    }

    std::expected<std::future<SChangeResult>, SError> startChange(const PHLWINDOW& window, const SChangeOptions& options) {
        const auto socket = socketState(window);
        if (!socket)
            return std::unexpected(SError{eErrorCode::NO_SOCKET, std::format("no open socket for {}", windowAddress(window))});
        // The counter never falls, so a higher baseline came from another counter, such as one of an earlier socket.
        if (options.since > socket->content->commits)
            return std::unexpected(SError{eErrorCode::INVALID_ARGUMENTS, std::format("since {} is above the commit counter, {}", options.since, socket->content->commits)});
        if (!options.id.empty() && std::ranges::any_of(changeWaiters, [&](const auto& w) { return w->options.id == options.id; }))
            return std::unexpected(SError{eErrorCode::INVALID_ARGUMENTS, std::format("a wait with id {} is pending", options.id)});
        if (options.answers && options.answeredMs)
            return std::unexpected(SError{eErrorCode::INVALID_ARGUMENTS, "answers and answered do not go together"});
        // Only a queue tells the answers to the wait's own pings from those that others asked for.
        if (options.answers && !socket->content->queue())
            return std::unexpected(SError{eErrorCode::UNSUPPORTED, "the app of this window cannot be asked for answers"});

        auto waiter       = std::make_unique<SChangeWaiter>();
        auto raw          = waiter.get();
        waiter->window    = window;
        waiter->content   = socket->content;
        waiter->queue     = socket->content->queue();
        waiter->drags     = socket->drags;
        waiter->socketId  = socket->id;
        waiter->options   = options;
        waiter->lastInput = socket->lastInput;
        waiter->awake.emplace(window);
        // Ignoring animations, the phase is over at once only when a commit after the baseline was not part of one.
        waiter->changing = options.expectMs && (options.ignoreAnimations ? socket->content->lastChangeCommit : socket->content->commits) <= options.since;
        waiter->timer    = wl_event_loop_add_timer(
            hl::compositor()->m_wlEventLoop,
            [](void* data) {
                check(static_cast<SChangeWaiter*>(data));
                return 0;
            },
            raw);
        if (!waiter->timer)
            return std::unexpected(SError{eErrorCode::INTERNAL, "cannot start a timer"});
        // The change phase ends at the first commit after the baseline, or the first that is not part of an animation,
        // unless expect ran out before it.
        waiter->commit = socket->content->committed.listen([raw] {
            for (const auto& box : raw->content->lastAnimated)
                merge(raw->animated, box);
            if (raw->options.ignoreAnimations && !raw->content->lastAnimated.empty())
                return;
            // With answeredMs, the phase goes on past its time while the app is busy, whose redraw then ends it as well.
            if (raw->changing && raw->content->commits > raw->options.since && (raw->options.answeredMs || Time::steadyNow() < raw->start + milliseconds(*raw->options.expectMs))) {
                raw->changing = false;
                raw->wake();
            }
        });
        waiter->answer = socket->content->answered.listen([raw] {
            if (raw->heldSince && !raw->resumed)
                raw->resumed = Time::steadyNow();
            if (raw->asked)
                raw->wake();
        });
        if (options.answers)
            waiter->queueAnswer = waiter->queue->answered.listen([raw] { raw->counted(); });
        else if (options.answeredMs && waiter->queue)
            waiter->queueAnswer = waiter->queue->answered.listen([raw] { raw->gotAnswer(); });
        waiter->dragChange = socket->drags->changed.listen([raw] { raw->wake(); });
        waiter->unmap      = window->m_events.unmap.listen([raw] { raw->wake(); });
        waiter->destroy    = window->m_events.destroy.listen([raw] { raw->wake(); });
        auto future        = waiter->promise.get_future();
        changeWaiters.push_back(std::move(waiter));
        if (options.answers)
            raw->countNext();
        else if (options.answeredMs && raw->queue)
            raw->askNext();
        check(raw);
        return future;
    }

    bool cancel(const std::string& id) {
        const auto it = std::ranges::find_if(changeWaiters, [&](const auto& w) { return !id.empty() && w->options.id == id; });
        if (it == changeWaiters.end())
            return false;
        auto* waiter = it->get();
        if (closed(waiter)) {
            finish(waiter, waiter->result("window_closed"));
            return false;
        }
        finish(waiter, waiter->result("cancelled"));
        return true;
    }

    void shutdown() {
        const SError unloaded{eErrorCode::UNLOADED, "hyprmasq was unloaded"};
        for (auto& waiter : std::exchange(waiters, {}))
            waiter->promise.set_value(waiter->result(false, unloaded));
        for (auto& waiter : std::exchange(changeWaiters, {})) {
            SChangeResult result;
            result.error = unloaded;
            waiter->promise.set_value(std::move(result));
        }
        queues.clear();
        keptAwake.clear();
        if (keptAwakeTimer)
            wl_event_source_remove(std::exchange(keptAwakeTimer, nullptr));
    }
}
