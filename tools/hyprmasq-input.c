// hyprmasq-input: a libei sender for the per-window sockets that hyprmasq creates.
// Run hyprmasq-input --help for options, actions, text tags and exit codes.

#define _GNU_SOURCE

#include <libei.h>
#include <linux/input-event-codes.h>

#include <xkbcommon/xkbcommon-compose.h>
#include <xkbcommon/xkbcommon.h>

#include <ctype.h>
#include <errno.h>
#include <math.h>
#include <poll.h>
#include <signal.h>
#include <stdarg.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

#define TIMEOUT_MS     5000
#define REPLACE_MS     1000
#define SETTLE_MS      300
#define MAX_NOTCHES    100
#define MAX_SLEEP_MS   3600000
#define MAX_CHORD_MODS 8
#define MAX_HELD       64
#define MAX_DRAG_STEPS 2000
// The most that a look turns on an axis, in the units of relative motion. hyprmasq-mcp's maxLook repeats it. Change them
// together.
#define MAX_LOOK 100000
// The points of a path. hyprmasq-mcp sends at most this many in a batch: maxPathMotion in mcp/internal/server/path.go.
#define MAX_PATH_POINTS 4000
#define EVDEV_OFFSET    8
// The presses of a key or tag. 500 repeated plain keys take about half a second at their pace, and of a chord with
// modifiers 20 s, which the longest deadline of hyprmasq-mcp still fits: enough for a slider of 360 steps, end to end.
// hyprmasq-mcp's maxRepeat repeats it. Change them together.
#define MAX_REPEAT 500
// After SIGINT or SIGTERM, what is left to do gets this long: releasing what is held, confirming it and reporting.
// hyprmasq-mcp stops a sender this long and a margin before its wait and capture start, and kills it 2 s after SIGTERM:
// senderCancel and the constants after it in mcp/internal/server/input.go. Change them together.
#define CANCEL_MS 1000
// The events that the scheduled events of a run become: an hour of motion in steps of DRAG_STEP_MS has 360000.
#define MAX_EVENTS 1000000
// The longest line of a stream: a batch with the longest text and paths that hyprmasq-mcp sends fits many times.
#define MAX_LINE (8u << 20)
// Pings in flight; a round trip every ROUND_TRIP_FRAMES frames keeps them fewer.
#define MAX_PINGS         64
#define ROUND_TRIP_FRAMES 16

// Pacing, in milliseconds.
#define ACTION_GAP_MS   50
#define MOTION_PRESS_MS 30
#define CLICK_HOLD_MS   50
#define CLICK_GAP_MS    80
#define CHORD_MOD_MS    10
#define CHORD_HOLD_MS   15
#define CHORD_GAP_MS    15
#define TYPE_HOLD_MS    5
#define TYPE_GAP_MS     10
#define REPEAT_HOLD_MS  0
#define REPEAT_GAP_MS   1
#define WHEEL_GAP_MS    20
#define DRAG_HOLD_MS    50
#define DRAG_STEP_MS    10
#define DRAG_STEP_PX    20
#define LOOK_STEP_PX    10
// 20 intervals of DRAG_STEP_MS spread a path over at least 200 ms.
#define DRAG_MIN_STEPS 21
// The longest that keys, type and text hold a key for. The plugin takes a key that is down for up to 100 ms for a press and
// not for a hold, with the CHORD_MOD_MS that modifiers go before it, see CLICK_HOLD in src/Session.cpp.
#define MAX_KEY_MS 80

// Long text with --fast-text, see typeFast: the shortest run of characters that it is for, the keys at the usual pace
// before the first block, after the last one and after one that the app was behind with, the keys of the first block and
// the most of a later one, how many milliseconds the app may take for what is left of a block for the next one to be
// larger, how many blocks it may be behind with, or questions before a first block in a row may get no yes, before the
// rest goes at the usual pace, and how many milliseconds the
// caller has at most to say that a first block may go out.
// FAST_MIN is fastTextMin in mcp/internal/server/fasttext.go. Change them together.
#define FAST_MIN     64
#define FAST_LEAD    16
#define FAST_TAIL    10
#define FAST_RECOVER 32
#define FAST_FIRST   16
#define FAST_BLOCK   64
#define FAST_LEFT_MS 60
#define FAST_MISSES  3
#define FAST_ASK_MS  150

#define MS(ms) ((uint64_t)(ms) * 1000000u)

// A key and the modifier keys held around it.
struct chord {
    uint32_t code;
    uint32_t mods[MAX_CHORD_MODS];
    int      modCount;
};

// What was sent: frames, the frames of the pointer, completed actions, and the keys of chords and text without their
// modifiers. Of the frames, those of the timeline, and the scheduled events that it has sent whole.
struct counts {
    uint64_t frames, pointerFrames, timelineFrames;
    // Of the timeline's frames, those of the pointer, and of these, those that press or release a button.
    uint64_t timelinePointerFrames, timelineButtonFrames;
    int      actions, scheduled;
    long     keys;
};

// Who presses a key or a button: the actions, which run in order, or the timeline, whose scheduled events go out at
// their times beside them. Each lets go only of what it pressed itself.
enum owner {
    OWNER_ACTIONS,
    OWNER_TIMELINE,
    OWNERS
};

// Keys and buttons pressed and not released yet, in the order they were pressed.
struct held {
    uint32_t keys[MAX_HELD], buttons[MAX_HELD];
    // For each of them, how many presses of a chord, a click or another action that releases what it presses came on
    // top of the hold, see claim.
    uint8_t keyNested[MAX_HELD], buttonNested[MAX_HELD];
    int     keyCount, buttonCount;
};

enum eventType {
    EVENT_KEY,
    EVENT_BUTTON,
    EVENT_MOTION,
    EVENT_RELATIVE,
    EVENT_NOTCH,
    EVENT_SCROLL,
    EVENT_SCROLL_STOP
};

// What the timeline sends in one frame: a key or a button going down or up, the pointer at a point, a relative motion,
// a wheel notch, or a smooth scroll or its end.
struct event {
    uint64_t at;       // nanoseconds after the timeline's start
    uint32_t sequence; // its place among the events of one time
    uint32_t code;     // the key or the button
    double   x, y;
    // For a motion to a point, the whole size of the window that the point was read at, or 0 for any: at another
    // size the point is another place, see sendEvent.
    uint32_t width, height;
    uint8_t  type;
    bool     press;
    bool     last; // of the events of its `at`
};

// The scheduled events of the run, as the events they send, in the order of their times.
struct timeline {
    struct event* items;
    size_t        count, capacity, next;
    uint64_t      start;
    int           total; // the scheduled events
    bool          started;
    // Its events are being sent, so the waits inside the sending do not send more of them.
    bool busy;
    // The run has to stop, or an event failed: nothing more goes out.
    bool stopped;
    // Where its moves and looks stand, for those of a later batch of a stream: when the last of them ends, in
    // nanoseconds after the start, and where the last move ended, unless a look followed it.
    uint64_t busyUntil;
    // When the last scheduled wheel notch has had its WHEEL_GAP_MS, which a run waits for before it ends, see wheel.
    uint64_t settledAt;
    bool     placed;
    double   fromX, fromY;
    // In a stream: a stop line asked to drop what is left and to let go of what the timeline holds, the answer to it is
    // still to print, the state of the events is to print once the plugin has confirmed the last of them, and why an
    // event failed.
    bool stopRequested, stopAnswer, report;
    char errorCode[64], errorMessage[512];
    // A move to a point was skipped because the window no longer has the size that the point was read at, so the
    // pointer is not where the events after it expect it: the presses and scrolls among them are skipped too, until a
    // move to a point of the window's size puts it there again. How many events were skipped.
    bool displaced;
    long skipped;
};

struct state {
    struct ei*        ei;
    struct ei_device* pointer;
    struct ei_device* keyboard;
    bool              pointerReady;
    bool              keyboardReady;
    bool              paused;
    bool              disconnected;
    // The seat is gone, which happens only when the connection ends. libei then answers the pings in flight itself, so
    // pongs after it confirm nothing.
    bool seatRemoved;
    bool stalled;
    // The server removed a device that had unconfirmed events or held keys or buttons.
    bool lost;
    // All that the running action has left to send are releases of what it holds, which hyprmasq sends itself when the
    // connection ends.
    bool     releasing;
    bool     pace;
    uint32_t sequence;
    // A pong tells that the plugin has taken everything sent before its ping, and unless it paused or removed a device
    // meanwhile, processed it: the counts its ping was sent with are taken, or confirmed.
    struct counts sent, taken, confirmed;
    struct counts marks[MAX_PINGS];
    uint64_t      pings, answered, awaited;
    int           sinceRoundTrip;
    uint64_t      lastMotion;
    struct held   held[OWNERS];
    // Who sends now: the timeline while its events go out, otherwise the actions.
    enum owner owner;
    // The buttons that the timeline held on a pointer that the plugin removed, until the pointer that replaces it tells
    // whether the plugin kept them down, see KEPT_POINTER: carrying while that is open, since carriedAt, and
    // carriedLoss when a press or a release of the timeline was on its way to the removed pointer, whose fate is not
    // known.
    uint32_t carried[MAX_HELD];
    int      carriedCount;
    bool     carrying, carriedLoss;
    uint64_t carriedAt;
    // The new pointer kept the buttons, which the sender presses on it again once it can, see serviceTimeline.
    bool resync;
    // The timeline was dropped while its buttons were between two pointers, so they come up once the new one has them.
    bool dropCarried;
    // Presses of the actions that were not sent because the timeline held the key or the button already.
    long swallowed;
    // The actions send a keydown, a keyup, a down or an up, or the sender lets go of what an owner holds: a press that
    // holds until its own release, and a release that ends the hold, see claim. The timeline sends nothing else.
    bool            holding;
    struct timeline timeline;
    // --stream: batches come as lines on standard input, and the timeline and what it holds last from one to the next.
    bool stream;
    // --fast-text: the caller tells after each block of long text whether the app has handled it, and the frames sent
    // when it last had.
    bool     fastText;
    uint64_t handled;
    // The nanoseconds that --budget leaves over the pace of the actions, which questions that no block follows may take.
    uint64_t spare;
    // A batch of the stream runs, and a cancel line ended it.
    bool inBatch, batchCancelled;
    // The completed actions when the batch started, which the counts of a stream run on from.
    int actionsBase;
    // Loaded from the keyboard device for the actions that need it.
    struct xkb_context*       xkb;
    struct xkb_keymap*        keymap;
    struct xkb_compose_table* compose;
    // The table was looked for, so a missing one is not looked for again.
    bool composeLoaded;
    // For each modifier index, the evdev code of the key that sets it, or 0.
    uint32_t modifierKeys[32];
    // Why the plugin refused the input, from the name of the seat it offers instead of its own, see REFUSED_SEAT, or
    // empty.
    char refusedCode[64];
    char refusedMessage[400];
};

// A pointer whose name has this replaces one whose regions no longer fit the window, as after a resize, and the plugin
// has kept down the buttons that were held on that one.
#define KEPT_POINTER "buttons kept"

// A seat named "hyprmasq refused CODE: MESSAGE", with no capabilities, which the plugin offers before it closes the
// connection, tells why it refuses input to the window, as when another plugin hooks a function that the input needs.
#define REFUSED_SEAT "hyprmasq refused "

enum actionType {
    ACTION_MOVE,
    ACTION_CLICK,
    ACTION_DOWN,
    ACTION_UP,
    ACTION_PATH,
    ACTION_LOOK,
    ACTION_SCROLL,
    ACTION_WHEEL,
    ACTION_KEY,
    ACTION_KEYS,
    ACTION_HOLD,
    ACTION_TYPE,
    ACTION_TEXT,
    ACTION_SLEEP,
    ACTION_SYNC,
    ACTION_KEYDOWN,
    ACTION_KEYUP,
    ACTION_AT,
};

static const struct {
    const char* name;
    const char* syntax;
} actionSyntax[] = {
    [ACTION_MOVE]    = {"move", "move X Y"},
    [ACTION_CLICK]   = {"click", "click [BUTTON [COUNT [MODS]]], COUNT 1 to 3"},
    [ACTION_DOWN]    = {"down", "down BUTTON"},
    [ACTION_UP]      = {"up", "up BUTTON"},
    [ACTION_PATH]    = {"path", "path N X1 Y1 ... XN YN [BUTTON [MODS]], N 2 to 4000, BUTTON also none"},
    [ACTION_LOOK]    = {"look", "look DX DY [BUTTON], DX and DY up to 100000 and not both 0, BUTTON also none or auto"},
    [ACTION_SCROLL]  = {"scroll", "scroll DX DY"},
    [ACTION_WHEEL]   = {"wheel", "wheel DX DY, whole notches up to 100"},
    [ACTION_KEY]     = {"key", "key CODE"},
    [ACTION_KEYS]    = {"keys", "keys CHORD [REPEAT [MS]], REPEAT 1 to 500, MS 1 to 80"},
    [ACTION_HOLD]    = {"hold", "hold CHORD MS, up to 3600000"},
    [ACTION_TYPE]    = {"type", "type TEXT [MS], MS 1 to 80"},
    [ACTION_TEXT]    = {"text", "text TEXT [MS], MS 1 to 80"},
    [ACTION_SLEEP]   = {"sleep", "sleep MS, up to 3600000"},
    [ACTION_SYNC]    = {"sync", "sync MIN MAX, MIN up to MAX up to 3600000"},
    [ACTION_KEYDOWN] = {"keydown", "keydown CHORD"},
    [ACTION_KEYUP]   = {"keyup", "keyup CHORD"},
    [ACTION_AT]      = {"at", "at MS EVENT, MS up to 3600000, EVENT one of keydown, keyup, down, up, move X Y [MS] [in W H], look DX DY [MS], wheel and scroll"},
};

#define ACTION_TYPES (sizeof(actionSyntax) / sizeof(actionSyntax[0]))

struct step;

struct steps {
    struct step* items;
    size_t       count, capacity;
};

struct action {
    enum actionType type;
    double          x, y;          // a point, or the relative motion of look
    uint32_t        code;          // the button or the key code, 0 for a path or a look without a button
    bool            automatic;     // look's button is auto: the left one unless the answer to the sync before it says locked
    long            count;         // clicks, repeats, points of path or milliseconds, the least of sync
    long            limit;         // the most milliseconds of sync
    long            dx, dy;        // wheel notches
    const char*     text;          // the text of type and text, the chord of keys, hold, keydown and keyup
    char**          points;        // the coordinates of path, X1 Y1 X2 Y2 and so on, checked by parseAction
    const char*     mods;          // the modifiers of click and path
    struct chord    chord;         // the chord of keys, hold, keydown and keyup, the modifiers of click and path
    struct steps    steps;         // the keys of type and text
    long            keyMs;         // how long keys, type and text hold a key, and leave between two, or 0 for the usual pace
    long            keysAt;        // the keys sent before the action started, or -1
    long            at;            // the milliseconds of the `at` that schedules it, or -1 for an action that runs in order
    long            duration;      // the milliseconds that a scheduled move or look takes, or -1
    long            width, height; // the size of the window that a scheduled move's point was read at, or 0
};

// The first failure, which decides the exit status and the JSON error.
static struct {
    const char* code;
    char        message[512];
} failure;

static volatile sig_atomic_t cancelled;
// SIGINT and SIGTERM are blocked except while waiting for the server, so no wait can miss one.
static sigset_t waitMask;
// When the first of them arrived. It is only written in a wait, so it is never read half written.
static uint64_t cancelledAt;
// The milliseconds of --budget, or -1, and the least time the actions take at their pace once resolved, or -1.
static long budgetMs = -1, pacedMs = -1;
// The locale whose Compose table was asked for: --locale, or the sender's own. The one whose table was loaded, which
// differs when there was none for the first. Whether a character was typed through it.
static const char *composeRequested, *composeLocale;
static bool        composed;

static void usage(FILE* out) {
    fputs("usage: hyprmasq-input --socket PATH [OPTIONS] ACTION...\n"
          "       hyprmasq-input --socket PATH --stream [OPTIONS]\n"
          "Try 'hyprmasq-input --help' for options and actions.\n",
          out);
}

static void help(void) {
    fputs("Send input to a window's hyprmasq libei socket.\n\n"
          "Usage: hyprmasq-input --socket PATH [OPTIONS] ACTION...\n"
          "       hyprmasq-input --socket PATH --stream [OPTIONS]\n"
          "       hyprmasq-input --help | --version\n\n"
          "Options:\n"
          "  --socket PATH  Connect to this window's input socket. Required.\n"
          "  --no-pace      Omit delays that pace input like a person's.\n"
          "  --json         Print the outcome as JSON on stdout.\n"
          "  --stream       Run batches from stdin, one line each, 'run ID BUDGET\n"
          "                 ACTION...', and stay connected between them. BUDGET is in\n"
          "                 milliseconds, or -. 'cancel' ends the batch that runs, and\n"
          "                 'stop' the scheduled events. In a word, \\s is a space.\n"
          "  --budget MS    Refuse actions that cannot finish within MS, 0 to 3600000.\n"
          "  --locale NAME  Use the target app's Compose locale. Default: sender's locale.\n"
          "  --fast-text    Type long text in fast blocks, each once the caller has said on\n"
          "                 stdin that the app has handled the one before.\n"
          "  -h, --help     Show this help and exit.\n"
          "  --version      Show the version and exit.\n\n"
          "Actions, in order:\n"
          "  move X Y                          Move the pointer.\n"
          "  click [BUTTON [COUNT [MODS]]]     Click 1 to 3 times. Default: left, 1.\n"
          "  down BUTTON / up BUTTON           Press / release a button.\n"
          "  path N X1 Y1 ... [BUTTON [MODS]]  Press once, move through N points, 2 to\n"
          "                                    4000, in steps, release once.\n"
          "  look DX DY [BUTTON]               Move the mouse by DX,DY as relative motion,\n"
          "                                    in steps, as to turn a 3D view. With a\n"
          "                                    BUTTON, hold it where the pointer is\n"
          "                                    meanwhile.\n"
          "  scroll DX DY                      Smooth scroll in logical pixels.\n"
          "  wheel DX DY                       Scroll whole notches, -100 to 100.\n"
          "  key CODE                          Press and release an evdev key code.\n"
          "  keys CHORD [REPEAT [MS]]          Press a chord 1 to 500 times. Default: 1.\n"
          "                                    Hold each press for MS milliseconds, 1 to\n"
          "                                    80, and leave as long between them.\n"
          "  hold CHORD MS                     Keep a chord pressed for 0 to 3600000\n"
          "                                    milliseconds, also with --no-pace.\n"
          "  type TEXT [MS]                    Type text with key tags and escapes, with\n"
          "                                    MS as for keys.\n"
          "  text TEXT [MS]                    Type literal text without tags or escapes.\n"
          "  sleep MS                          Wait 0 to 3600000 milliseconds.\n"
          "  keydown CHORD / keyup CHORD       Press / release the keys of a chord.\n"
          "  at MS EVENT                       Schedule an event MS milliseconds after the\n"
          "                                    start, 0 to 3600000, beside the actions,\n"
          "                                    which run in order. EVENT is keydown,\n"
          "                                    keyup, down, up, wheel, scroll,\n"
          "                                    move X Y [MS], which glides for MS from the\n"
          "                                    scheduled move before it, and with in W H\n"
          "                                    only while the window has that size, or\n"
          "                                    look DX DY [MS], which turns for MS.\n"
          "  sync MIN MAX                      Print {\"sync\":N} after the server processes\n"
          "                                    the N preceding actions, then wait for a\n"
          "                                    line with N on stdin, at least MIN and at\n"
          "                                    most MAX milliseconds, 0 <= MIN <= MAX <=\n"
          "                                    3600000.\n\n"
          "Coordinates are window-local logical pixels within the pointer regions.\n"
          "BUTTON is left, right, middle or an evdev code, e.g. 0x113. path also takes\n"
          "none, which moves without pressing. look takes none too, its default, and\n"
          "auto: left, or none once the answer to the sync before it is N locked.\n"
          "MODS joins modifiers with +, e.g. ctrl+shift; - means none.\n"
          "CHORD joins key names with +, e.g. ctrl+shift+t or enter; use plus for +.\n"
          "Text uses the server's keymap and the target locale's Compose table.\n\n"
          "Key tags in type TEXT, case-insensitive:\n"
          "  <enter>, <tab>, <esc>, <backspace>, <delete>, <up>, <down>, <left>,\n"
          "  <right>, <home>, <end>, <pageup>, <pagedown>, <space>, <F5>\n"
          "  <KEY:COUNT>         Repeat a named key or non-printable keysym, 1 to 500.\n"
          "  <shortcut:ctrl+l>   Hold modifiers around a key.\n"
          "  <wait:MS>           Wait 0 to 3600000 milliseconds.\n"
          "  <settle>            Wait 300 milliseconds.\n"
          "  \\<                  Type a literal <. Unknown tags remain literal text.\n\n"
          "Every action is checked before any input is sent. Scheduled events and\n"
          "actions each release only what they pressed. Held input is released\n"
          "when the batch ends or fails. A closed window's remaining releases count\n"
          "as done if the server confirmed all events sent before it closed.\n\n"
          "Exit codes:\n"
          "  0  The server confirmed all input, or help/version was printed.\n"
          "  1  Runtime failure, including connection failure, memory exhaustion or signal.\n"
          "  2  Invalid arguments, untypable input or exceeded budget; no input sent.\n"
          "  3  The plugin refused input to the window, as while another plugin hooks a\n"
          "     function that input needs; no input sent.\n",
          stdout);
}

static void fail(const char* code, const char* format, ...) {
    char    message[sizeof(failure.message)];
    va_list args;
    va_start(args, format);
    vsnprintf(message, sizeof(message), format, args);
    va_end(args);
    fprintf(stderr, "hyprmasq-input: %s\n", message);
    if (!failure.code) {
        failure.code = code;
        memcpy(failure.message, message, sizeof(message));
    }
}

static uint64_t nowNs(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000000000u + ts.tv_nsec;
}

static void onSignal(int signal) {
    (void)signal;
    if (!cancelled)
        cancelledAt = nowNs();
    cancelled = 1;
}

// The plugin replaces the pointer when the window is resized, or moves to a monitor of another size. It drops the
// events that reach the old one, so input is lost if the old one had unconfirmed frames. It keeps down the buttons
// that were held on the old one, which the new one's name tells. A window that moves on its monitor keeps its pointer.
static void forgetDevice(struct state* s, struct ei_device* device) {
    const bool     pointer   = device == s->pointer;
    const uint64_t sent      = pointer ? s->sent.pointerFrames : s->sent.frames - s->sent.pointerFrames;
    const uint64_t confirmed = pointer ? s->confirmed.pointerFrames : s->confirmed.frames - s->confirmed.pointerFrames;
    if (pointer) {
        // The actions stop when they lose a frame or a button. The timeline goes on when the plugin keeps its buttons
        // down on the pointer that replaces this one, which that pointer's name tells. A motion of the timeline that
        // was on its way is lost then, which the motion after it makes up for, but not a press or a release.
        struct held* timed = &s->held[OWNER_TIMELINE];
        if (sent - s->sent.timelinePointerFrames != confirmed - s->confirmed.timelinePointerFrames || s->held[OWNER_ACTIONS].buttonCount)
            s->lost = true;
        s->carrying     = timed->buttonCount || s->sent.timelinePointerFrames != s->confirmed.timelinePointerFrames;
        s->carriedLoss  = s->sent.timelineButtonFrames != s->confirmed.timelineButtonFrames;
        s->carriedAt    = nowNs();
        s->carriedCount = timed->buttonCount;
        memcpy(s->carried, timed->buttons, sizeof(s->carried));
        s->held[OWNER_ACTIONS].buttonCount = timed->buttonCount = 0;
        s->pointer                                              = NULL;
        s->pointerReady                                         = false;
    } else {
        for (int owner = 0; owner < OWNERS; ++owner) {
            if (sent != confirmed || s->held[owner].keyCount)
                s->lost = true;
            s->held[owner].keyCount = 0;
        }
        s->keyboard      = NULL;
        s->keyboardReady = false;
    }
    ei_device_unref(device);
}

// The pointer that replaces one the plugin removed: with the buttons kept, the timeline holds them on, and without, as
// when no pointer came for REPLACE_MS, what the timeline had on the removed one is lost.
static void adoptPointer(struct state* s, struct ei_device* device) {
    if (!s->carrying)
        return;
    const char* name = device ? ei_device_get_name(device) : NULL;
    s->carrying      = false;
    if (!name || !strstr(name, KEPT_POINTER) || s->carriedLoss) {
        s->lost = true;
        return;
    }
    memcpy(s->held[OWNER_TIMELINE].buttons, s->carried, sizeof(s->carried));
    memset(s->held[OWNER_TIMELINE].buttonNested, 0, sizeof(s->held[OWNER_TIMELINE].buttonNested));
    s->held[OWNER_TIMELINE].buttonCount = s->carriedCount;
    s->resync                           = s->carriedCount > 0;
}

static void handleEvent(struct state* s, struct ei_event* event) {
    struct ei_device* device = ei_event_get_device(event);

    switch (ei_event_get_type(event)) {
        case EI_EVENT_SEAT_ADDED: {
            const char* name = ei_seat_get_name(ei_event_get_seat(event));
            if (name && !strncmp(name, REFUSED_SEAT, strlen(REFUSED_SEAT))) {
                const char*  code   = name + strlen(REFUSED_SEAT);
                const char*  colon  = strstr(code, ": ");
                const size_t length = colon ? (size_t)(colon - code) : 0;
                if (length && length < sizeof(s->refusedCode)) {
                    memcpy(s->refusedCode, code, length);
                    s->refusedCode[length] = '\0';
                    snprintf(s->refusedMessage, sizeof(s->refusedMessage), "%s", colon + 2);
                }
                break;
            }
            // A plugin without relative motion has no such capability on its seat, and binding it does nothing.
            ei_seat_bind_capabilities(ei_event_get_seat(event), EI_DEVICE_CAP_POINTER, EI_DEVICE_CAP_POINTER_ABSOLUTE, EI_DEVICE_CAP_BUTTON, EI_DEVICE_CAP_SCROLL,
                                      EI_DEVICE_CAP_KEYBOARD, NULL);
            break;
        }
        case EI_EVENT_DEVICE_ADDED:
            // A new pointer replaces the old one, also if the server adds it before removing the old one.
            if (ei_device_has_capability(device, EI_DEVICE_CAP_POINTER_ABSOLUTE)) {
                if (s->pointer)
                    forgetDevice(s, s->pointer);
                s->pointer = ei_device_ref(device);
                adoptPointer(s, device);
            } else if (!s->keyboard && ei_device_has_capability(device, EI_DEVICE_CAP_KEYBOARD))
                s->keyboard = ei_device_ref(device);
            break;
        case EI_EVENT_DEVICE_REMOVED:
            if (device == s->pointer || device == s->keyboard)
                forgetDevice(s, device);
            break;
        case EI_EVENT_DEVICE_RESUMED:
            if (device == s->pointer)
                s->pointerReady = true;
            else if (device == s->keyboard)
                s->keyboardReady = true;
            else
                break;
            ei_device_start_emulating(device, ++s->sequence);
            break;
        case EI_EVENT_DEVICE_PAUSED:
            if (device == s->pointer)
                s->pointerReady = false;
            else if (device == s->keyboard)
                s->keyboardReady = false;
            else
                break;
            s->paused = true;
            break;
        case EI_EVENT_PONG: {
            // Pongs come in the order of the pings, and in order with pauses and removed devices. After a pause or a lost
            // device, the plugin dropped some of the events before the ping.
            const uint64_t id = (uintptr_t)ei_ping_get_user_data(ei_event_pong_get_ping(event));
            if (id > s->answered)
                s->answered = id;
            if (!id || s->seatRemoved || s->disconnected)
                break;
            s->taken = s->marks[id % MAX_PINGS];
            if (!s->paused && !s->lost)
                s->confirmed = s->taken;
            break;
        }
        case EI_EVENT_SEAT_REMOVED: s->seatRemoved = true; break;
        case EI_EVENT_DISCONNECT: s->disconnected = true; break;
        default: break;
    }
}

// libei disconnects at once when a send fails, as it does once the plugin has closed the socket, and queues the events
// of the disconnect: the removed devices and seat, and a pong that confirms nothing for every ping in flight and for the
// ping it failed to send. Nothing else queues events outside ei_dispatch, after which pump() takes them all. Returns
// false once the connection is gone.
static bool connected(struct state* s) {
    struct ei_event* event = ei_get_event(s->ei);
    if (event) {
        s->disconnected = true;
        do {
            handleEvent(s, event);
            ei_event_unref(event);
        } while ((event = ei_get_event(s->ei)));
    }
    return !s->disconnected;
}

static void serviceTimeline(struct state* s);
static uint64_t timelineDue(const struct state* s);
static void readInput(struct state* s);
static bool inputOpen(const struct state* s);
static void printJsonString(const char* text);

// Handles server events until done() is true, the server disconnects, or the deadline passes, which a signal brings
// forward to CANCEL_MS after it. The scheduled events that come due meanwhile go out, see serviceTimeline.
static bool pump(struct state* s, uint64_t deadline, bool (*done)(const struct state*)) {
    // A stream's lines are read in every wait: a cancel or a stop, the answer to a sync, and the next batch.
    struct pollfd fds[2] = {{.fd = ei_get_fd(s->ei), .events = POLLIN}, {.fd = STDIN_FILENO, .events = POLLIN}};

    for (;;) {
        ei_dispatch(s->ei);
        for (struct ei_event* event; (event = ei_get_event(s->ei));) {
            handleEvent(s, event);
            ei_event_unref(event);
        }
        serviceTimeline(s);
        if (done(s))
            return true;
        const uint64_t now = nowNs();
        if (cancelled && cancelledAt + MS(CANCEL_MS) < deadline)
            deadline = cancelledAt + MS(CANCEL_MS);
        if (s->disconnected || now >= deadline)
            return false;
        const uint64_t  due = timelineDue(s), wake = due < deadline ? due : deadline;
        const uint64_t  left    = wake > now ? wake - now : 0;
        struct timespec timeout = {.tv_sec = left / 1000000000u, .tv_nsec = left % 1000000000u};
        fds[1].fd               = inputOpen(s) ? STDIN_FILENO : -1;
        fds[1].revents          = 0;
        if (ppoll(fds, 2, &timeout, &waitMask) < 0 && errno != EINTR)
            return false;
        if (fds[1].fd >= 0 && fds[1].revents)
            readInput(s);
    }
}

static bool devicesReady(const struct state* s) {
    return (s->pointerReady && s->keyboardReady) || cancelled;
}

static bool answered(const struct state* s) {
    return s->answered >= s->awaited;
}

// Whether a signal arrived, also one that arrived outside a wait.
static bool signalled(void) {
    static const struct timespec now = {0};
    if (!cancelled)
        ppoll(NULL, 0, &now, &waitMask);
    return cancelled;
}

// Whether all input has to stop: a signal, the end of a stream's input, which counts as one, or a connection that
// ended, stalled, paused or lost a device.
static bool ended(const struct state* s) {
    return signalled() || s->disconnected || s->stalled || s->paused || s->lost;
}

// Whether the sender at work has to stop. The actions stop too when a line cancelled their batch, and outside a stream
// when an event of the timeline failed, which fails the run. The timeline goes on beside a cancelled batch.
static bool interrupted(const struct state* s) {
    return ended(s) || (s->owner == OWNER_ACTIONS && (s->batchCancelled || (!s->stream && s->timeline.stopped)));
}

static bool pointerBack(const struct state* s) {
    return s->pointerReady || interrupted(s);
}

// Sends a ping that confirms what was sent so far once its pong arrives, unless the server paused or removed a device
// meanwhile. Returns its id, or 0.
static uint64_t ping(struct state* s) {
    if (s->disconnected || s->stalled)
        return 0;
    struct ei_ping* ping = ei_new_ping(s->ei);
    if (!ping)
        return 0;
    const uint64_t id        = ++s->pings;
    s->marks[id % MAX_PINGS] = s->sent;
    ei_ping_set_user_data(ping, (void*)(uintptr_t)id);
    ei_ping(ping);
    ei_ping_unref(ping);
    return connected(s) ? id : 0;
}

// Waits for a ping's pong: once it returns, the server has processed every event sent before.
static bool roundTrip(struct state* s) {
    s->sinceRoundTrip = 0;
    if (!(s->awaited = ping(s)))
        return false;
    if (!pump(s, nowNs() + MS(TIMEOUT_MS), answered) || s->disconnected)
        s->stalled = true;
    return !s->stalled;
}

static void frame(struct state* s, struct ei_device* device) {
    ei_device_frame(device, ei_now(s->ei));
    ++s->sent.frames;
    if (device == s->pointer)
        ++s->sent.pointerFrames;
    if (s->owner == OWNER_TIMELINE) {
        ++s->sent.timelineFrames;
        s->sent.timelinePointerFrames += device == s->pointer;
    }
    // libei 1.6 crashes on a ping after a failed send has closed its socket.
    if (!connected(s))
        return;
    // A ping after every frame tells which frames the plugin had processed when it paused input or removed a device.
    ping(s);
    // libei 1.6 drops the rest of a message that a full socket only takes in part, and the server then disconnects on
    // the broken stream. Waiting for the server every few frames keeps the socket from filling up during long text.
    if (++s->sinceRoundTrip >= ROUND_TRIP_FRAMES)
        roundTrip(s);
}

// Waits until the deadline while handling server events. False if the actions have to stop.
static bool waitUntil(struct state* s, uint64_t deadline) {
    pump(s, deadline, interrupted);
    return !interrupted(s);
}

// A wait that paces input, which --no-pace leaves out.
static bool paceWait(struct state* s, long ms) {
    return s->pace && ms ? waitUntil(s, nowNs() + MS(ms)) : !interrupted(s);
}

// Notes a press or a release among what an owner holds. A hold is a press that lasts until its own release: a keydown
// or a down, and every event of the timeline. A second one of the same key changes nothing, and its release ends the
// hold. The press of a chord, a click or another action that releases what it presses nests instead: on top of a hold
// it adds nothing, and its release leaves the hold as it was, so `keydown shift keys shift+a keys b` types B. *nested
// *changed tells whether the owner then holds it and did not before, or the other way round: only that is for the
// app to see, and not a press of what the owner holds, nor a release of what it does not.
static bool track(uint32_t* held, uint8_t* nesting, int* count, uint32_t code, bool press, bool hold, bool* changed) {
    *changed = false;
    for (int i = 0; i < *count; ++i)
        if (held[i] == code) {
            if (press && !hold) {
                if (nesting[i] == UINT8_MAX) {
                    fail("too_many_held", "cannot press a held key or button more than %d times at once", UINT8_MAX);
                    return false;
                }
                ++nesting[i];
            } else if (!press && !hold && nesting[i])
                --nesting[i];
            else if (!press) {
                memmove(held + i, held + i + 1, (*count - i - 1) * sizeof(*held));
                memmove(nesting + i, nesting + i + 1, (*count - i - 1) * sizeof(*nesting));
                --*count;
                *changed = true;
            }
            return true;
        }
    if (press) {
        if (*count == MAX_HELD) {
            fail("too_many_held", "cannot hold more than %d keys or buttons per device", MAX_HELD);
            return false;
        }
        nesting[*count]  = 0;
        held[(*count)++] = code;
        *changed         = true;
    }
    return true;
}

static bool holds(const uint32_t* held, int count, uint32_t code) {
    for (int i = 0; i < count; ++i)
        if (held[i] == code)
            return true;
    return false;
}

// Notes a press or a release of the owner that sends now. *send is false while the other owner holds the key or the
// button: its press went out already, and its release waits for that owner's. It is false too for a press of what the
// owner holds itself and for a release of what it does not, see track. A press of the actions that is not sent because
// the timeline holds its key or button is counted, since the app sees none for it, as for the click of a button that
// the timeline holds. One of the timeline that the actions hold is not: its key or button stays down until both let go.
static bool claim(struct state* s, bool button, uint32_t code, bool press, bool* send) {
    struct held*       mine  = &s->held[s->owner];
    const struct held* other = &s->held[s->owner == OWNER_ACTIONS ? OWNER_TIMELINE : OWNER_ACTIONS];
    const bool         hold  = s->owner == OWNER_TIMELINE || s->holding;
    bool               changed;
    if (!track(button ? mine->buttons : mine->keys, button ? mine->buttonNested : mine->keyNested, button ? &mine->buttonCount : &mine->keyCount, code, press, hold, &changed))
        return false;
    const bool shared = button ? holds(other->buttons, other->buttonCount, code) : holds(other->keys, other->keyCount, code);
    *send             = changed && !shared;
    s->swallowed += press && changed && shared && s->owner == OWNER_ACTIONS;
    return true;
}

static bool useKeyboard(struct state* s) {
    if (interrupted(s))
        return false;
    if (!s->keyboardReady) {
        // hyprmasq removes the keyboard only when it closes the connection, whose end may still be on its way.
        roundTrip(s);
        if (!interrupted(s))
            fail("no_devices", "the server removed the keyboard");
        return false;
    }
    return true;
}

// A pointer that the plugin replaced gets a second to come back.
static bool usePointer(struct state* s) {
    if (!s->pointerReady && !interrupted(s))
        pump(s, nowNs() + MS(REPLACE_MS), pointerBack);
    if (interrupted(s))
        return false;
    if (!s->pointerReady) {
        fail("no_devices", "the server removed the pointer and offered no new one");
        return false;
    }
    return true;
}

// Presses of keys that count are the progress of keys, type and text; modifiers do not count.
static bool sendKey(struct state* s, uint32_t code, bool press, bool counts) {
    bool send;
    if (!useKeyboard(s) || !claim(s, false, code, press, &send))
        return false;
    s->sent.keys += press && counts;
    if (send) {
        ei_device_keyboard_key(s->keyboard, code, press);
        frame(s, s->keyboard);
    }
    return !interrupted(s);
}

static bool inRegion(struct ei_device* device, double x, double y) {
    return !ei_device_get_region(device, 0) || ei_device_get_region_at(device, x, y);
}

// libei drops motion outside the pointer's regions without a word, so the points of the actions are checked first.
// hyprmasq's regions are the window and the area right of and below it, as wide and high as its monitor: libei region
// offsets are unsigned, so nothing left of or above the window can be reached.
static bool checkPoint(struct state* s, double x, double y) {
    if (inRegion(s->pointer, x, y))
        return true;
    uint32_t          left = UINT32_MAX, top = UINT32_MAX, right = 0, bottom = 0;
    struct ei_region* r;
    for (size_t i = 0; (r = ei_device_get_region(s->pointer, i)); ++i) {
        left   = ei_region_get_x(r) < left ? ei_region_get_x(r) : left;
        top    = ei_region_get_y(r) < top ? ei_region_get_y(r) : top;
        right  = ei_region_get_x(r) + ei_region_get_width(r) > right ? ei_region_get_x(r) + ei_region_get_width(r) : right;
        bottom = ei_region_get_y(r) + ei_region_get_height(r) > bottom ? ei_region_get_y(r) + ei_region_get_height(r) : bottom;
    }
    fail("invalid_arguments", "%g,%g is outside the pointer regions, which span %u,%u to %u,%u", x, y, left, top, right, bottom);
    return false;
}

// Interpolated points of a path that leave the region are skipped, as libei would.
static bool sendMotion(struct state* s, double x, double y, bool exact) {
    if (!usePointer(s))
        return false;
    if (!inRegion(s->pointer, x, y))
        return !exact || checkPoint(s, x, y);
    ei_device_pointer_motion_absolute(s->pointer, x, y);
    frame(s, s->pointer);
    s->lastMotion = nowNs();
    return !interrupted(s);
}

// Relative motion, which has no point for libei to check against the regions.
static bool sendRelative(struct state* s, double dx, double dy) {
    if (!usePointer(s))
        return false;
    if (!ei_device_has_capability(s->pointer, EI_DEVICE_CAP_POINTER)) {
        fail("no_devices", "the server offered a new pointer without relative motion");
        return false;
    }
    ei_device_pointer_motion(s->pointer, dx, dy);
    frame(s, s->pointer);
    s->lastMotion = nowNs();
    return !interrupted(s);
}

static bool sendButton(struct state* s, uint32_t button, bool press) {
    // A press right after motion can reach the application before it has handled the motion. A scheduled press comes
    // at its time.
    if (press && s->pace && s->owner == OWNER_ACTIONS && s->lastMotion && !waitUntil(s, s->lastMotion + MS(MOTION_PRESS_MS)))
        return false;
    bool send;
    if (!usePointer(s) || !claim(s, true, button, press, &send))
        return false;
    if (send) {
        ei_device_button_button(s->pointer, button, press);
        // Counted before its frame goes out, whose ping then tells of it.
        s->sent.timelineButtonFrames += s->owner == OWNER_TIMELINE;
        frame(s, s->pointer);
    }
    return !interrupted(s);
}

// Lets go of the buttons or the keys that an owner still holds, unless the other owner holds them too.
static void releaseHeld(struct state* s, enum owner owner, bool buttons) {
    const enum owner sending = s->owner;
    const bool       holding = s->holding;
    struct held*     mine    = &s->held[owner];
    int*             count   = buttons ? &mine->buttonCount : &mine->keyCount;
    s->owner                 = owner;
    // Each release ends its hold, whatever was pressed on top of it.
    s->holding = true;
    while (*count) {
        const uint32_t code = (buttons ? mine->buttons : mine->keys)[*count - 1];
        bool           send = false;
        claim(s, buttons, code, false, &send);
        if (!send || s->disconnected)
            continue;
        if (buttons && s->pointerReady) {
            ei_device_button_button(s->pointer, code, false);
            // Counted as a release of sendButton is, so that a resize tells of one that was on its way.
            s->sent.timelineButtonFrames += owner == OWNER_TIMELINE;
            frame(s, s->pointer);
        } else if (!buttons && s->keyboardReady) {
            ei_device_keyboard_key(s->keyboard, code, false);
            frame(s, s->keyboard);
        }
    }
    s->owner   = sending;
    s->holding = holding;
}

// Releases every key and button that an owner still holds. Buttons go first, as at the end of a click or path, so
// that the modifiers held around them still apply to the release.
static void releaseOwner(struct state* s, enum owner owner) {
    releaseHeld(s, owner, true);
    releaseHeld(s, owner, false);
}

// Releases every key and button still pressed, also after a failure or a signal.
static void releaseAll(struct state* s) {
    for (int buttons = 1; buttons >= 0; --buttons)
        for (int owner = 0; owner < OWNERS; ++owner)
            releaseHeld(s, owner, buttons);
}

// The pointer that replaced a removed one has the timeline's buttons down in the plugin, and gets their presses again
// before anything else of the timeline, which the plugin takes for nothing new: the releases that follow then come
// from a device that had the presses.
static void resyncButtons(struct state* s) {
    if (!s->resync || !s->pointerReady || ended(s))
        return;
    s->resync = false;
    for (int i = 0; i < s->held[OWNER_TIMELINE].buttonCount && s->pointerReady && !s->disconnected; ++i) {
        ei_device_button_button(s->pointer, s->held[OWNER_TIMELINE].buttons[i], true);
        ++s->sent.timelineButtonFrames;
        frame(s, s->pointer);
    }
}

// Sends an event of the timeline in a frame of its own. A move to a point that was read at another size of the window
// than it has now, which the pointer's first region tells, is skipped: a resize lays a window out anew, so the point is
// another place. The presses and scrolls after it are skipped too, since they would land where the pointer was left,
// until a move to a point of the window's size. Keys, releases and relative motion go on.
static bool sendEvent(struct state* s, const struct event* e) {
    struct timeline* t = &s->timeline;
    if (e->type != EVENT_KEY) {
        if (!usePointer(s))
            return false;
        resyncButtons(s);
    }
    if (e->type == EVENT_MOTION) {
        if (e->width && !usePointer(s))
            return false;
        struct ei_region* window = e->width ? ei_device_get_region(s->pointer, 0) : NULL;
        t->displaced             = window && (ei_region_get_width(window) != e->width || ei_region_get_height(window) != e->height);
    }
    if (t->displaced && (e->type == EVENT_MOTION || (e->type == EVENT_BUTTON && e->press) || e->type == EVENT_NOTCH || e->type == EVENT_SCROLL || e->type == EVENT_SCROLL_STOP)) {
        // A smooth scroll and its stop are one.
        t->skipped += e->type != EVENT_SCROLL_STOP;
        return !interrupted(s);
    }
    switch (e->type) {
        case EVENT_KEY: return sendKey(s, e->code, e->press, false);
        case EVENT_BUTTON: return sendButton(s, e->code, e->press);
        // A point that has left the regions since it was checked, as after a resize, is skipped, as libei would.
        case EVENT_MOTION: return sendMotion(s, e->x, e->y, false);
        case EVENT_RELATIVE: return sendRelative(s, e->x, e->y);
        default: break;
    }
    if (!usePointer(s))
        return false;
    if (e->type == EVENT_NOTCH)
        ei_device_scroll_discrete(s->pointer, (int32_t)e->x, (int32_t)e->y);
    else if (e->type == EVENT_SCROLL)
        ei_device_scroll_delta(s->pointer, e->x, e->y);
    else
        ei_device_scroll_stop(s->pointer, e->x != 0, e->y != 0);
    frame(s, s->pointer);
    return !interrupted(s);
}

// The timeline's buttons are between two pointers: the plugin removed the one they were on, and the one that replaces
// it has not come or cannot send yet.
static bool between(const struct state* s) {
    return s->carrying || (s->resync && !s->pointerReady);
}

// When the next event of the timeline is due, or never. A stop that waits for the pointer that replaces a removed one
// puts the events off with it, see serviceTimeline.
static uint64_t timelineDue(const struct state* s) {
    const struct timeline* t = &s->timeline;
    // A pointer that was removed has to be replaced within REPLACE_MS, and ready by then, or what the timeline had on it
    // is lost.
    const uint64_t carried = between(s) && !t->busy ? s->carriedAt + MS(REPLACE_MS) : UINT64_MAX;
    if (!t->started || t->busy || t->stopped || (t->stopRequested && between(s)))
        return carried;
    // A stop is due at once, also one that came while the events were being sent.
    if (t->stopRequested || (s->dropCarried && !between(s)))
        return 0;
    const uint64_t due = t->next < t->count ? t->start + t->items[t->next].at : UINT64_MAX;
    return due < carried ? due : carried;
}

static void printTimeline(const struct state* s, int failedIndex);

// Drops the events of the timeline that are left, which count as never scheduled, and lets go of what it holds. Its
// moves and looks start anew. Buttons that are between two pointers come up once the new one has them, see
// adoptPointer.
static void dropTimeline(struct state* s) {
    struct timeline* t = &s->timeline;
    t->count = t->next = 0;
    t->total           = s->sent.scheduled;
    t->busyUntil       = 0;
    t->placed = t->displaced = false;
    t->report                = true;
    s->dropCarried           = between(s);
    // Buttons that have no pointer to come up on stay the timeline's until they have one.
    if (s->dropCarried)
        releaseHeld(s, OWNER_TIMELINE, false);
    else
        releaseOwner(s, OWNER_TIMELINE);
}

// Sends the events of the timeline that are due. Every wait calls it, so they go out at their times while an action
// waits, as it does between its own events, and between two actions. Not from a wait inside the sending itself. In a
// stream it also does what a stop line asked for, and prints the state of the events once the plugin has confirmed the
// last of them.
static void serviceTimeline(struct state* s) {
    struct timeline* t = &s->timeline;
    if (between(s) && !t->busy && nowNs() >= s->carriedAt + MS(REPLACE_MS)) {
        if (s->carrying)
            adoptPointer(s, NULL);
        else
            s->lost = true;
    }
    // A stop takes the timeline's buttons with it, so it waits for those that are between two pointers, and nothing
    // more goes out meanwhile.
    if (!t->started || t->busy || t->stopped || ((t->stopRequested || s->dropCarried) && between(s)))
        return;
    // Also from a wait inside a release of what an owner holds, which sends as that owner.
    const enum owner sending = s->owner;
    t->busy                  = true;
    s->owner                 = OWNER_TIMELINE;
    resyncButtons(s);
    if (s->dropCarried && !between(s)) {
        s->dropCarried = false;
        releaseOwner(s, OWNER_TIMELINE);
    }
    if (t->stopRequested) {
        t->stopRequested = false;
        t->stopAnswer    = true;
        dropTimeline(s);
    }
    // A stop that comes while the events go out, as in a round trip after one of them, stops the ones after it.
    while (t->next < t->count && !t->stopRequested && nowNs() >= t->start + t->items[t->next].at) {
        const struct event* e = &t->items[t->next];
        // In a stream a failed event ends the timeline alone, and the batch that runs beside it keeps its own outcome.
        const typeof(failure) batch = failure;
        failure.code                = NULL;
        // Counted before its last frame goes out, whose ping then tells of it.
        s->sent.scheduled += e->last;
        const bool sent = !ended(s) && sendEvent(s, e);
        if (!sent)
            s->sent.scheduled -= e->last;
        if (!sent && s->stream && failure.code && !ended(s)) {
            snprintf(t->errorCode, sizeof(t->errorCode), "%s", failure.code);
            snprintf(t->errorMessage, sizeof(t->errorMessage), "%s", failure.message);
            dropTimeline(s);
        } else if (!sent)
            t->stopped = true;
        // Outside a stream, the event's failure is the run's, unless the run had failed already.
        if (s->stream || batch.code || !failure.code)
            failure = batch;
        if (!sent)
            break;
        ++t->next;
    }
    s->owner = sending;
    t->busy  = false;
    // Not while buttons that the timeline let go of wait for a pointer to come up on.
    const bool drained = s->stream && t->report && t->next == t->count && !ended(s) && !s->dropCarried;
    // An event whose press the other owner holds sends no frame, and so no ping that tells of it.
    if (drained && s->confirmed.scheduled != s->sent.scheduled && s->answered >= s->pings)
        ping(s);
    if (drained && s->confirmed.timelineFrames == s->sent.timelineFrames && s->confirmed.scheduled == s->sent.scheduled) {
        t->report = false;
        printf("{");
        printTimeline(s, -1);
        if (t->stopAnswer)
            printf(",\"stopped\":true");
        printf("}\n");
        fflush(stdout);
        t->stopAnswer   = false;
        t->errorCode[0] = '\0';
    }
}

// Modifiers go down one per frame, before the key or button they modify.
static bool pressMods(struct state* s, const struct chord* c, long ms) {
    for (int i = 0; i < c->modCount; ++i)
        if (!sendKey(s, c->mods[i], true, false))
            return false;
    return !c->modCount || paceWait(s, ms);
}

static bool releaseMods(struct state* s, const struct chord* c) {
    for (int i = c->modCount - 1; i >= 0; --i)
        if (!sendKey(s, c->mods[i], false, false))
            return false;
    return true;
}

// last tells that the chord is the action's last, after whose key only releases are left.
static bool pressChord(struct state* s, const struct chord* c, long modMs, long holdMs, bool last) {
    if (!pressMods(s, c, modMs) || !sendKey(s, c->code, true, true))
        return false;
    s->releasing = last;
    return paceWait(s, holdMs) && sendKey(s, c->code, false, false) && releaseMods(s, c);
}

// Keeps a chord pressed for ms, from the press of its key to its release, which --no-pace does not shorten: the time is
// the action's, not its pacing. The time counts from before the press is sent, so that a round trip after its frame
// takes none of it. Its modifiers go down before it and come up after it, as those of any chord. Only once the time
// has passed are releases all that is left: a window that closes while the key is held ends the hold early, and the
// action is not done.
static bool holdChord(struct state* s, const struct chord* c, long ms) {
    if (!pressMods(s, c, CHORD_MOD_MS))
        return false;
    const uint64_t pressed = nowNs();
    if (!sendKey(s, c->code, true, true) || !waitUntil(s, pressed + MS(ms)))
        return false;
    s->releasing = true;
    return sendKey(s, c->code, false, false) && releaseMods(s, c);
}

static bool parseButton(const char* name, uint32_t* button) {
    if (!strcmp(name, "left"))
        *button = BTN_LEFT;
    else if (!strcmp(name, "right"))
        *button = BTN_RIGHT;
    else if (!strcmp(name, "middle"))
        *button = BTN_MIDDLE;
    else {
        char*               end  = NULL;
        const unsigned long code = strtoul(name, &end, 0);
        // libei drops codes below BTN_MOUSE without a word, such as 1 for the left button.
        if (!end || end == name || *end != '\0' || code < BTN_MOUSE || code > KEY_MAX)
            return false;
        *button = code;
    }
    return true;
}

static bool parseDouble(const char* text, double* out) {
    char* end = NULL;
    *out      = strtod(text, &end);
    return end && end != text && *end == '\0' && isfinite(*out);
}

static bool parseCount(const char* text, long min, long max, long* out) {
    char* end = NULL;
    errno     = 0;
    *out      = strtol(text, &end, 10);
    return end != text && *end == '\0' && errno == 0 && *out >= min && *out <= max;
}

static bool addMod(struct chord* c, uint32_t code) {
    for (int i = 0; i < c->modCount; ++i)
        if (c->mods[i] == code)
            return true;
    if (c->modCount == MAX_CHORD_MODS)
        return false;
    c->mods[c->modCount++] = code;
    return true;
}

// Keypad, ISO and extended keys. Keymaps put characters on them too, but a main-block key wins when there is one.
static bool offMainBlock(uint32_t code) {
    switch (code) {
        case KEY_KPASTERISK:
        case KEY_KP7 ... KEY_KPDOT:
        case KEY_102ND:
        case KEY_KPJPCOMMA:
        case KEY_KPENTER:
        case KEY_KPSLASH:
        case KEY_KPEQUAL:
        case KEY_KPPLUSMINUS:
        case KEY_KPCOMMA: return true;
        default: return code > KEY_COMPOSE;
    }
}

// xkeyboard-config's fake keys <LVL3>, <MDSW>, <ALT>, <META>, <SUPR> and <HYPR>, which no keyboard has.
static bool virtualKey(uint32_t code) {
    return code == 84 || (code >= 195 && code <= 199);
}

static bool keyBefore(uint32_t a, uint32_t b) {
    return offMainBlock(a) != offMainBlock(b) ? !offMainBlock(a) : a < b;
}

// Finds the key that sets each modifier while held, as the keymap defines it: Right Alt reaches the third level on most
// layouts, Caps Lock does on Neo. Keys whose modifier stays on after release, like Caps Lock on most layouts, are
// skipped. Left Shift wins over Right Shift by the lower code.
static void findModifierKeys(struct state* s) {
    const xkb_keycode_t max = xkb_keymap_max_keycode(s->keymap);
    for (xkb_keycode_t kc = xkb_keymap_min_keycode(s->keymap); kc <= max; ++kc) {
        if (kc < EVDEV_OFFSET || virtualKey(kc - EVDEV_OFFSET))
            continue;
        struct xkb_state* st = xkb_state_new(s->keymap);
        if (!st)
            return;
        xkb_state_update_key(st, kc, XKB_KEY_DOWN);
        const xkb_mod_mask_t held = xkb_state_serialize_mods(st, XKB_STATE_MODS_EFFECTIVE);
        xkb_state_update_key(st, kc, XKB_KEY_UP);
        const xkb_mod_mask_t after = xkb_state_serialize_mods(st, XKB_STATE_MODS_EFFECTIVE);
        xkb_state_unref(st);
        if (!held || after)
            continue;
        const uint32_t code = kc - EVDEV_OFFSET;
        for (int i = 0; i < 32; ++i)
            if ((held & (1u << i)) && (!s->modifierKeys[i] || keyBefore(code, s->modifierKeys[i])))
                s->modifierKeys[i] = code;
    }
}

static bool loadKeymap(struct state* s) {
    if (s->keymap)
        return true;
    struct ei_keymap* km = s->keyboard ? ei_device_keyboard_get_keymap(s->keyboard) : NULL;
    if (!km || ei_keymap_get_type(km) != EI_KEYMAP_TYPE_XKB) {
        fail("no_devices", "the server did not send an XKB keymap");
        return false;
    }
    const size_t size = ei_keymap_get_size(km);
    char*        map  = mmap(NULL, size, PROT_READ, MAP_PRIVATE, ei_keymap_get_fd(km), 0);
    if (map == MAP_FAILED) {
        fail("no_devices", "cannot read the keymap: %s", strerror(errno));
        return false;
    }
    char* text = strndup(map, size);
    munmap(map, size);
    s->xkb = xkb_context_new(XKB_CONTEXT_NO_DEFAULT_INCLUDES | XKB_CONTEXT_NO_ENVIRONMENT_NAMES);
    if (text && s->xkb)
        s->keymap = xkb_keymap_new_from_string(s->xkb, text, XKB_KEYMAP_FORMAT_TEXT_V1, XKB_KEYMAP_COMPILE_NO_FLAGS);
    free(text);
    if (!s->keymap) {
        fail("no_devices", "cannot compile the keymap");
        return false;
    }
    findModifierKeys(s);
    return true;
}

// Picks the fewest modifier keys that reach a level through one of its masks.
static bool levelMods(const struct state* s, const xkb_mod_mask_t* masks, size_t count, struct chord* c) {
    bool found = false;
    for (size_t m = 0; m < count; ++m) {
        struct chord candidate = {.code = c->code};
        bool         ok        = true;
        for (int i = 0; ok && i < 32; ++i)
            if (masks[m] & (1u << i))
                ok = s->modifierKeys[i] && addMod(&candidate, s->modifierKeys[i]);
        if (ok && (!found || candidate.modCount < c->modCount)) {
            *c    = candidate;
            found = true;
        }
    }
    return found;
}

// A held key may set more modifiers than the level asks for, so the chord is checked against the keymap.
static bool chordProduces(const struct state* s, const struct chord* c, xkb_keysym_t sym) {
    struct xkb_state* st = xkb_state_new(s->keymap);
    if (!st)
        return false;
    for (int i = 0; i < c->modCount; ++i)
        xkb_state_update_key(st, c->mods[i] + EVDEV_OFFSET, XKB_KEY_DOWN);
    const bool ok = xkb_state_key_get_one_sym(st, c->code + EVDEV_OFFSET) == sym;
    xkb_state_unref(st);
    return ok;
}

// Finds the simplest chord that produces the keysym sym, or with sym 0, a keysym for the character codepoint:
// main-block keys first, then fewer modifiers, the lower level and the lower code. The plugin starts every connection
// in the keymap's first layout, so only that one is searched.
static bool findChord(const struct state* s, xkb_keysym_t sym, uint32_t codepoint, struct chord* best) {
    bool                found     = false;
    int                 bestLevel = 0;
    const xkb_keycode_t max       = xkb_keymap_max_keycode(s->keymap);
    for (xkb_keycode_t kc = xkb_keymap_min_keycode(s->keymap); kc <= max; ++kc) {
        if (kc < EVDEV_OFFSET || virtualKey(kc - EVDEV_OFFSET) || xkb_keymap_num_layouts_for_key(s->keymap, kc) == 0)
            continue;
        const xkb_level_index_t levels = xkb_keymap_num_levels_for_key(s->keymap, kc, 0);
        for (xkb_level_index_t level = 0; level < levels; ++level) {
            const xkb_keysym_t* syms;
            if (xkb_keymap_key_get_syms_by_level(s->keymap, kc, 0, level, &syms) != 1)
                continue;
            if (sym ? syms[0] != sym : xkb_keysym_to_utf32(syms[0]) != codepoint)
                continue;
            xkb_mod_mask_t masks[8];
            size_t         count = xkb_keymap_key_get_mods_for_level(s->keymap, kc, 0, level, masks, 8);
            if (count == 0 && level == 0)
                masks[count++] = 0;
            struct chord c = {.code = kc - EVDEV_OFFSET};
            if (!levelMods(s, masks, count, &c) || !chordProduces(s, &c, syms[0]))
                continue;
            if (found) {
                if (offMainBlock(c.code) != offMainBlock(best->code)) {
                    if (offMainBlock(c.code))
                        continue;
                } else if (c.modCount != best->modCount) {
                    if (c.modCount > best->modCount)
                        continue;
                } else if ((int)level != bestLevel ? (int)level > bestLevel : c.code > best->code)
                    continue;
            }
            *best     = c;
            bestLevel = level;
            found     = true;
        }
    }
    return found;
}

// Decodes one UTF-8 character; returns its length, or 0 if the bytes are not valid UTF-8.
static int decodeUtf8(const char* p, uint32_t* cp) {
    const unsigned char* u = (const unsigned char*)p;
    int                  len;
    uint32_t             min;
    if (u[0] < 0x80) {
        *cp = u[0];
        return 1;
    } else if ((u[0] & 0xE0) == 0xC0) {
        len = 2, min = 0x80, *cp = u[0] & 0x1F;
    } else if ((u[0] & 0xF0) == 0xE0) {
        len = 3, min = 0x800, *cp = u[0] & 0x0F;
    } else if ((u[0] & 0xF8) == 0xF0) {
        len = 4, min = 0x10000, *cp = u[0] & 0x07;
    } else
        return 0;
    for (int i = 1; i < len; ++i) {
        if ((u[i] & 0xC0) != 0x80)
            return 0;
        *cp = (*cp << 6) | (u[i] & 0x3F);
    }
    return *cp >= min && *cp <= 0x10FFFF && (*cp < 0xD800 || *cp > 0xDFFF) ? len : 0;
}

static bool validUtf8(const char* text) {
    uint32_t cp;
    for (int len; *text; text += len)
        if (!(len = decodeUtf8(text, &cp)))
            return false;
    return true;
}

// One step of a type or text action: a chord, or a wait when code is 0.
struct step {
    struct chord chord;
    long         waitMs;
    // One that types a character by itself, and not a key such as Enter or Tab, nor one of a Compose sequence: Qt puts a
    // composed character before plain ones that wait in its queue, so café became céaf when its keys came at once.
    bool character;
};

static bool addStep(struct steps* steps, struct step step) {
    if (steps->count == steps->capacity) {
        const size_t capacity = steps->capacity ? steps->capacity * 2 : 64;
        struct step* items    = realloc(steps->items, capacity * sizeof(*items));
        if (!items) {
            fail("out_of_memory", "out of memory");
            return false;
        }
        steps->items    = items;
        steps->capacity = capacity;
    }
    steps->items[steps->count++] = step;
    return true;
}

// The table that most UTF-8 locales use, and that GTK's built-in table follows.
#define FALLBACK_COMPOSE_LOCALE "en_US.UTF-8"

// Loads the Compose table of the target application's locale: --locale, or else the sender's own, the first of LC_ALL,
// LC_CTYPE and LANG that is set, or C, as Qt and libxkbcommon pick it. Without a table for that locale, the dead keys
// of the application may compose differently or not at all, so the most common table stands in for it, and the
// outcome says so.
static bool loadCompose(struct state* s) {
    if (s->composeLoaded)
        return s->compose;
    s->composeLoaded                     = true;
    static const char* const variables[] = {"LC_ALL", "LC_CTYPE", "LANG"};
    for (size_t i = 0; i < 3 && !composeRequested; ++i)
        if ((composeRequested = getenv(variables[i])) && !*composeRequested)
            composeRequested = NULL;
    if (!composeRequested)
        composeRequested = "C";
    composeLocale = composeRequested;
    s->compose    = xkb_compose_table_new_from_locale(s->xkb, composeLocale, XKB_COMPOSE_COMPILE_NO_FLAGS);
    if (!s->compose && strcmp(composeLocale, FALLBACK_COMPOSE_LOCALE)) {
        composeLocale = FALLBACK_COMPOSE_LOCALE;
        s->compose    = xkb_compose_table_new_from_locale(s->xkb, composeLocale, XKB_COMPOSE_COMPILE_NO_FLAGS);
        if (s->compose)
            fprintf(stderr, "hyprmasq-input: no Compose table for the locale '%s', so the table of %s is used\n", composeRequested, composeLocale);
    }
    return s->compose;
}

// Characters without a key of their own, such as ^ and ` on German layouts, are typed as the shortest sequence of
// the target's Compose table that the keymap can press, usually a dead key followed by Space. GTK, Qt and foot apply
// the table of their own locale to the keys they receive, so the sender has to use the same one.
static bool addComposed(struct state* s, struct steps* steps, uint32_t codepoint) {
    if (!loadCompose(s))
        return false;
    struct chord*                      best       = NULL;
    size_t                             bestLength = 0;
    struct xkb_compose_table_iterator* it         = xkb_compose_table_iterator_new(s->compose);
    for (struct xkb_compose_table_entry* entry; it && (entry = xkb_compose_table_iterator_next(it));) {
        const char*         utf8 = xkb_compose_table_entry_utf8(entry);
        uint32_t            cp;
        size_t              length;
        const xkb_keysym_t* syms = xkb_compose_table_entry_sequence(entry, &length);
        if (!utf8 || decodeUtf8(utf8, &cp) != (int)strlen(utf8) || cp != codepoint || length == 0 || (best && length >= bestLength))
            continue;
        struct chord* chords = calloc(length, sizeof(*chords));
        if (!chords) {
            fail("out_of_memory", "out of memory");
            free(best);
            xkb_compose_table_iterator_free(it);
            return false;
        }
        size_t i = 0;
        while (chords && i < length && findChord(s, syms[i], 0, &chords[i]))
            ++i;
        if (chords && i == length) {
            free(best);
            best       = chords;
            bestLength = length;
        } else
            free(chords);
    }
    xkb_compose_table_iterator_free(it);
    bool ok = best;
    for (size_t i = 0; ok && i < bestLength; ++i)
        ok = addStep(steps, (struct step){.chord = best[i]});
    free(best);
    composed |= ok;
    return ok;
}

static bool addChar(struct state* s, struct steps* steps, uint32_t codepoint) {
    struct step step    = {.character = codepoint >= 0x20 && codepoint != 0x7F};
    const bool  newline = codepoint == '\n' || codepoint == '\r';
    if (!findChord(s, newline ? XKB_KEY_Return : 0, codepoint, &step.chord)) {
        if (!newline && addComposed(s, steps, codepoint))
            return true;
        if (failure.code)
            return false;
        if (newline || !composeLocale)
            fail("cannot_type", "the keymap cannot type U+%04X", codepoint);
        else if (!s->compose)
            fail("cannot_type", "the keymap cannot type U+%04X, and there is no Compose table for the locale %s", codepoint, composeRequested);
        else
            fail("cannot_type", "the keymap cannot type U+%04X, also not through the Compose table of %s", codepoint, composeLocale);
        return false;
    }
    return addStep(steps, step);
}

// Named keys resolve through their keysyms, so they follow keymap options such as caps:swapescape.
static const struct {
    const char*  name;
    xkb_keysym_t sym;
} namedKeys[] = {
    {"space", XKB_KEY_space},   {"enter", XKB_KEY_Return}, {"tab", XKB_KEY_Tab},      {"esc", XKB_KEY_Escape},    {"backspace", XKB_KEY_BackSpace},
    {"delete", XKB_KEY_Delete}, {"up", XKB_KEY_Up},        {"down", XKB_KEY_Down},    {"left", XKB_KEY_Left},     {"right", XKB_KEY_Right},
    {"home", XKB_KEY_Home},     {"end", XKB_KEY_End},      {"pageup", XKB_KEY_Prior}, {"pagedown", XKB_KEY_Next},
};

static xkb_keysym_t namedKeysym(const char* name) {
    for (size_t i = 0; i < sizeof(namedKeys) / sizeof(namedKeys[0]); ++i)
        if (!strcmp(namedKeys[i].name, name))
            return namedKeys[i].sym;
    return XKB_KEY_NoSymbol;
}

// The modifier names of shortcuts, keys and MODS. The keys that set these modifiers come from the keymap, so options
// such as ctrl:swap_lalt_lctl are followed.
static const struct {
    const char* name;
    const char* modifier;
} modifierNames[] = {
    {"ctrl", XKB_MOD_NAME_CTRL},  {"control", XKB_MOD_NAME_CTRL}, {"shift", XKB_MOD_NAME_SHIFT}, {"alt", XKB_MOD_NAME_ALT},
    {"super", XKB_MOD_NAME_LOGO}, {"meta", XKB_MOD_NAME_LOGO},    {"win", XKB_MOD_NAME_LOGO},    {"cmd", XKB_MOD_NAME_LOGO},
};

static const char* modifierName(const char* lower) {
    for (size_t i = 0; i < sizeof(modifierNames) / sizeof(modifierNames[0]); ++i)
        if (!strcmp(modifierNames[i].name, lower))
            return modifierNames[i].modifier;
    return NULL;
}

static bool modifierKey(const struct state* s, const char* modifier, const char* name, uint32_t* code) {
    const xkb_mod_index_t index = xkb_keymap_mod_get_index(s->keymap, modifier);
    if (index >= 32 || !s->modifierKeys[index]) {
        fail("cannot_type", "no key for the modifier '%s' in the keymap", name);
        return false;
    }
    *code = s->modifierKeys[index];
    return true;
}

// Keysyms without a printable character, such as Return, F5 or XF86AudioMute. Names of printable keysyms, like a or
// section, stay text, so that <a> and <section> type themselves.
static bool isKeyKeysym(xkb_keysym_t sym) {
    const uint32_t cp = xkb_keysym_to_utf32(sym);
    return sym != XKB_KEY_NoSymbol && (cp < 0x20 || (cp >= 0x7F && cp < 0xA0));
}

// The key of a shortcut: a named key, one character or a keysym name. Keys that need modifiers on this keymap bring
// them along, so ctrl+@ also holds AltGr on a German layout.
static bool shortcutKey(const struct state* s, const char* name, struct chord* c) {
    uint32_t           cp;
    const xkb_keysym_t named = namedKeysym(name);
    if (named)
        return findChord(s, named, 0, c);
    if (decodeUtf8(name, &cp) == (int)strlen(name) && cp)
        return findChord(s, 0, cp, c);
    const xkb_keysym_t sym = xkb_keysym_from_name(name, XKB_KEYSYM_CASE_INSENSITIVE);
    return sym != XKB_KEY_NoSymbol && findChord(s, sym, 0, c);
}

static bool addShortcut(const struct state* s, struct steps* steps, char* spec) {
    struct step step = {0};
    char*       key  = strrchr(spec, '+');
    if (!key || key == spec || !key[1]) {
        fail("invalid_arguments", "a shortcut needs modifiers and a key, as in <shortcut:ctrl+l>");
        return false;
    }
    *key++ = '\0';
    for (char* name = strtok(spec, "+"); name; name = strtok(NULL, "+")) {
        const char* modifier = modifierName(name);
        uint32_t    code;
        if (!modifier) {
            fail("invalid_arguments", "unknown shortcut modifier '%s'", name);
            return false;
        }
        if (!modifierKey(s, modifier, name, &code))
            return false;
        addMod(&step.chord, code);
    }
    struct chord keyChord = {0};
    if (!shortcutKey(s, key, &keyChord)) {
        fail("cannot_type", "no key for '%s' in the keymap", key);
        return false;
    }
    for (int i = 0; i < keyChord.modCount; ++i)
        if (!addMod(&step.chord, keyChord.mods[i])) {
            fail("invalid_arguments", "too many modifiers in <shortcut:%s>", spec);
            return false;
        }
    step.chord.code = keyChord.code;
    return addStep(steps, step);
}

// Parses the tag between < and >. Returns 1 for a control, 0 for text that is typed as it is, and -1 on errors.
static int addTag(const struct state* s, struct steps* steps, const char* tag, size_t len) {
    char raw[128], lower[128];
    while (len && isspace((unsigned char)*tag))
        ++tag, --len;
    while (len && isspace((unsigned char)tag[len - 1]))
        --len;
    if (len == 0 || len >= sizeof(raw))
        return 0;
    memcpy(raw, tag, len);
    raw[len] = '\0';
    for (size_t i = 0; i <= len; ++i)
        lower[i] = tolower((unsigned char)raw[i]);

    long ms;
    if (!strcmp(lower, "settle"))
        return addStep(steps, (struct step){.waitMs = SETTLE_MS}) ? 1 : -1;
    if (!strncmp(lower, "wait:", 5)) {
        if (!parseCount(lower + 5, 0, MAX_SLEEP_MS, &ms)) {
            fail("invalid_arguments", "<wait:MS> takes a number of milliseconds, got <%s>", raw);
            return -1;
        }
        return addStep(steps, (struct step){.waitMs = ms}) ? 1 : -1;
    }
    if (!strncmp(lower, "shortcut:", 9))
        return addShortcut(s, steps, lower + 9) ? 1 : -1;

    // A named key or a keysym, optionally with a repeat count.
    long  count = 1;
    char* colon = strchr(raw, ':');
    if (colon)
        *colon = lower[colon - raw] = '\0';
    struct step        step  = {0};
    const xkb_keysym_t named = namedKeysym(lower);
    const xkb_keysym_t sym   = named ? named : xkb_keysym_from_name(raw, XKB_KEYSYM_CASE_INSENSITIVE);
    if (!named && !isKeyKeysym(sym))
        return 0;
    if (!findChord(s, sym, 0, &step.chord)) {
        fail("cannot_type", "no key for <%s> in the keymap", raw);
        return -1;
    }
    if (colon && !parseCount(colon + 1, 1, MAX_REPEAT, &count)) {
        fail("invalid_arguments", "the repeat count in <%s:%s> must be 1 to %d", raw, colon + 1, MAX_REPEAT);
        return -1;
    }
    while (count--)
        if (!addStep(steps, step))
            return -1;
    return 1;
}

// Resolving a long text takes a while. A signal stops it, as it would stop sending.
static bool stopParsing(size_t characters) {
    if (characters % 64 || !signalled())
        return false;
    fail("cancelled", "stopped by a signal");
    return true;
}

// Turns the text of a type action into steps, so nothing is sent when a part of it is invalid.
static bool parseText(struct state* s, const char* text, struct steps* steps) {
    size_t characters = 0;
    for (const char* p = text; *p;) {
        uint32_t cp;
        if (stopParsing(characters++))
            return false;
        if (p[0] == '\\' && p[1] == '<') {
            if (!addChar(s, steps, '<'))
                return false;
            p += 2;
            continue;
        }
        if (p[0] == '<') {
            const char* close = strchr(p + 1, '>');
            const char* open  = strchr(p + 1, '<');
            if (close && (!open || close < open)) {
                const int parsed = addTag(s, steps, p + 1, close - p - 1);
                if (parsed < 0)
                    return false;
                if (parsed > 0) {
                    p = close + 1;
                    continue;
                }
            }
        }
        if (p[0] == '\r' && p[1] == '\n') {
            ++p;
            continue;
        }
        const int len = decodeUtf8(p, &cp);
        if (!len) {
            fail("invalid_arguments", "the text is not valid UTF-8");
            return false;
        }
        if (!addChar(s, steps, cp))
            return false;
        p += len;
    }
    return true;
}

// The text of a text action, every character as it is. Line breaks press Enter.
static bool parseLiteral(struct state* s, const char* text, struct steps* steps) {
    size_t characters = 0;
    for (const char* p = text; *p;) {
        uint32_t cp;
        if (stopParsing(characters++))
            return false;
        if (p[0] == '\r' && p[1] == '\n') {
            ++p;
            continue;
        }
        const int len = decodeUtf8(p, &cp);
        if (!len) {
            fail("invalid_arguments", "the text is not valid UTF-8");
            return false;
        }
        if (!addChar(s, steps, cp))
            return false;
        p += len;
    }
    return true;
}

// A key name of keys and MODS: a modifier, an alias, one character or an XKB keysym name, ignoring case. A letter
// stands for its key, so A is the A key without Shift.
struct keyName {
    const char*  modifier;
    xkb_keysym_t sym;
    uint32_t     codepoint;
};

static bool parseKeyName(const char* name, struct keyName* k) {
    char         lower[64];
    const size_t len = strlen(name);
    uint32_t     cp;
    *k = (struct keyName){0};
    if (len == 0 || len >= sizeof(lower))
        return false;
    for (size_t i = 0; i <= len; ++i)
        lower[i] = tolower((unsigned char)name[i]);
    if ((k->modifier = modifierName(lower)))
        return true;
    if ((k->sym = namedKeysym(lower)) || (!strcmp(lower, "del") && (k->sym = XKB_KEY_Delete)))
        return true;
    if (decodeUtf8(name, &cp) == (int)len && cp) {
        const uint32_t folded = xkb_keysym_to_utf32(xkb_keysym_to_lower(xkb_utf32_to_keysym(cp)));
        k->codepoint          = folded ? folded : cp;
        return true;
    }
    k->sym = xkb_keysym_from_name(name, XKB_KEYSYM_CASE_INSENSITIVE);
    return k->sym != XKB_KEY_NoSymbol;
}

// Splits a chord such as ctrl+shift+t into its names. Empty names, as in ctrl++, are errors: the plus key is plus.
static int splitChord(char* spec, char** names, int max) {
    for (int count = 0;;) {
        char* plus = strchr(spec, '+');
        if (plus)
            *plus = '\0';
        if (!*spec || count == max)
            return -1;
        names[count++] = spec;
        if (!plus)
            return count;
        spec = plus + 1;
    }
}

// Checks the names of a chord, before the keymap is known.
static bool checkChord(const char* spec, bool modifiersOnly) {
    char  buffer[256];
    char* names[MAX_CHORD_MODS + 1];
    int   count = strlen(spec) < sizeof(buffer) ? splitChord(strcpy(buffer, spec), names, MAX_CHORD_MODS + 1) : -1;
    if (count < 0) {
        fail("invalid_arguments", "invalid chord '%s': join up to %d key names with +, and name the plus key plus", spec, MAX_CHORD_MODS + 1);
        return false;
    }
    for (int i = 0; i < count; ++i) {
        struct keyName k;
        if (!parseKeyName(names[i], &k)) {
            fail("invalid_arguments", "unknown key name '%s'", names[i]);
            return false;
        }
        if (modifiersOnly && !k.modifier) {
            fail("invalid_arguments", "'%s' is not a modifier: use ctrl, shift, alt or super", names[i]);
            return false;
        }
    }
    return true;
}

// The keys of a chord in the order they go down. A key that needs modifiers on this keymap brings them along, so
// ctrl+@ also holds AltGr on a German layout. With modifiersOnly, all of them are modifiers and the chord has no key.
static bool resolveChord(struct state* s, const char* spec, bool modifiersOnly, struct chord* c) {
    char      buffer[256];
    char*     names[MAX_CHORD_MODS + 1];
    const int count = splitChord(strcpy(buffer, spec), names, MAX_CHORD_MODS + 1);
    *c              = (struct chord){0};
    for (int i = 0; i < count; ++i) {
        struct keyName k;
        struct chord   key = {0};
        parseKeyName(names[i], &k);
        if (k.modifier && !modifierKey(s, k.modifier, names[i], &key.code))
            return false;
        if (!k.modifier && !findChord(s, k.sym, k.codepoint, &key)) {
            fail("cannot_type", "no key for '%s' in the keymap", names[i]);
            return false;
        }
        bool ok = true;
        for (int j = 0; j < key.modCount; ++j)
            ok = ok && addMod(c, key.mods[j]);
        if (modifiersOnly || i < count - 1)
            ok = ok && addMod(c, key.code);
        else
            c->code = key.code;
        if (!ok) {
            fail("invalid_arguments", "the chord '%s' needs more than %d keys", spec, MAX_CHORD_MODS + 1);
            return false;
        }
    }
    // A modifier named last, as in ctrl+shift, is the key itself.
    for (int i = 0; i < c->modCount; ++i)
        if (c->mods[i] == c->code) {
            memmove(c->mods + i, c->mods + i + 1, (c->modCount - i - 1) * sizeof(*c->mods));
            --c->modCount;
            break;
        }
    return true;
}

static int findActionType(const char* word) {
    for (size_t i = 0; i < ACTION_TYPES; ++i)
        if (!strcmp(actionSyntax[i].name, word))
            return i;
    return -1;
}

// Optional arguments end at the next action.
static bool hasOptional(int argc, char** argv, int i) {
    return i < argc && findActionType(argv[i]) < 0;
}

static bool parseMods(struct action* a, const char* mods) {
    a->mods = strcmp(mods, "-") ? mods : NULL;
    return !a->mods || checkChord(a->mods, true);
}

// Whether `at` can schedule an action: those that send one event, and a move or a look, which then take a time.
static bool schedulable(int type) {
    return type == ACTION_KEYDOWN || type == ACTION_KEYUP || type == ACTION_DOWN || type == ACTION_UP || type == ACTION_MOVE || type == ACTION_LOOK || type == ACTION_WHEEL ||
        type == ACTION_SCROLL;
}

// Parses the optional MS of keys, type and text at argv[*i].
static bool parseKeyMs(int argc, char** argv, int* i, struct action* a) {
    return !hasOptional(argc, argv, *i) || parseCount(argv[(*i)++], 1, MAX_KEY_MS, &a->keyMs);
}

// Parses the action at argv[0]; returns the number of arguments it takes, or 0 for an invalid action, which it reports.
// scheduled: it follows an `at`, so a move and a look take the milliseconds they last where a look takes its button.
static int parseActionAs(int argc, char** argv, struct action* a, bool scheduled) {
    const int type = findActionType(argv[0]);
    if (type < 0) {
        fail("invalid_arguments", "invalid action at '%s'", argv[0]);
        return 0;
    }
    if (scheduled && !schedulable(type)) {
        fail("invalid_arguments", "at schedules keydown, keyup, down, up, move, look, wheel or scroll, not %s", argv[0]);
        return 0;
    }
    *a = (struct action){.type = type, .code = BTN_LEFT, .count = 1, .keysAt = -1, .at = -1, .duration = -1};
    // The arguments each action requires, which are all checked below; optional ones are checked as they come.
    // path requires N here, and its points below.
    static const int required[ACTION_TYPES] = {[ACTION_MOVE] = 2,  [ACTION_DOWN] = 1, [ACTION_UP] = 1,      [ACTION_PATH] = 1,  [ACTION_LOOK] = 2, [ACTION_SCROLL] = 2,
                                               [ACTION_WHEEL] = 2, [ACTION_KEY] = 1,  [ACTION_KEYS] = 1,    [ACTION_HOLD] = 2,  [ACTION_TYPE] = 1, [ACTION_TEXT] = 1,
                                               [ACTION_SLEEP] = 1, [ACTION_SYNC] = 2, [ACTION_KEYDOWN] = 1, [ACTION_KEYUP] = 1, [ACTION_AT] = 2};
    unsigned long    code;
    char*            end = NULL;
    int              i   = 1 + required[type];
    bool             ok  = argc >= i;
    switch (ok ? (int)a->type : -1) {
        case ACTION_AT: {
            long at;
            if (!parseCount(argv[1], 0, MAX_SLEEP_MS, &at)) {
                ok = false;
                break;
            }
            const int used = parseActionAs(argc - 2, argv + 2, a, true);
            a->at          = at;
            return used ? used + 2 : 0;
        }
        case ACTION_MOVE:
            ok = parseDouble(argv[1], &a->x) && parseDouble(argv[2], &a->y);
            if (ok && scheduled && hasOptional(argc, argv, i) && strcmp(argv[i], "in"))
                ok = parseCount(argv[i++], 0, MAX_SLEEP_MS, &a->duration);
            // The size of the window that the point was read at, such as that of a screenshot's.
            if (ok && scheduled && i < argc && !strcmp(argv[i], "in")) {
                ok = i + 2 < argc && parseCount(argv[i + 1], 1, 1000000, &a->width) && parseCount(argv[i + 2], 1, 1000000, &a->height);
                i += 3;
            }
            break;
        case ACTION_SCROLL: ok = parseDouble(argv[1], &a->x) && parseDouble(argv[2], &a->y); break;
        case ACTION_PATH:
            ok        = parseCount(argv[1], 2, MAX_PATH_POINTS, &a->count) && argc >= (i = 2 + 2 * a->count);
            a->points = argv + 2;
            for (long j = 0; ok && j < 2 * a->count; ++j) {
                double value;
                ok = parseDouble(a->points[j], &value);
            }
            if (ok && hasOptional(argc, argv, i)) {
                const char* button = argv[i++];
                ok                 = (!strcmp(button, "none") ? (a->code = 0, true) : parseButton(button, &a->code)) && (!hasOptional(argc, argv, i) || parseMods(a, argv[i++]));
            }
            break;
        case ACTION_LOOK:
            ok      = parseDouble(argv[1], &a->x) && parseDouble(argv[2], &a->y) && fabs(a->x) <= MAX_LOOK && fabs(a->y) <= MAX_LOOK && (a->x != 0 || a->y != 0);
            a->code = 0;
            if (ok && scheduled && hasOptional(argc, argv, i))
                ok = parseCount(argv[i++], 0, MAX_SLEEP_MS, &a->duration);
            else if (ok && hasOptional(argc, argv, i)) {
                const char* button = argv[i++];
                a->automatic       = !strcmp(button, "auto");
                ok                 = a->automatic || !strcmp(button, "none") || parseButton(button, &a->code);
            }
            break;
        case ACTION_CLICK:
            if (hasOptional(argc, argv, i))
                ok = parseButton(argv[i++], &a->code);
            if (ok && hasOptional(argc, argv, i))
                ok = parseCount(argv[i++], 1, 3, &a->count) && (!hasOptional(argc, argv, i) || parseMods(a, argv[i++]));
            break;
        case ACTION_DOWN:
        case ACTION_UP: ok = parseButton(argv[1], &a->code); break;
        case ACTION_WHEEL: ok = parseCount(argv[1], -MAX_NOTCHES, MAX_NOTCHES, &a->dx) && parseCount(argv[2], -MAX_NOTCHES, MAX_NOTCHES, &a->dy); break;
        case ACTION_KEY:
            code    = strtoul(argv[1], &end, 0);
            ok      = end != argv[1] && *end == '\0' && code != 0 && code <= KEY_MAX;
            a->code = code;
            break;
        case ACTION_KEYS:
            ok = checkChord(a->text = argv[1], false);
            if (ok && hasOptional(argc, argv, i))
                ok = parseCount(argv[i++], 1, MAX_REPEAT, &a->count) && parseKeyMs(argc, argv, &i, a);
            break;
        case ACTION_HOLD: ok = checkChord(a->text = argv[1], false) && parseCount(argv[2], 0, MAX_SLEEP_MS, &a->count); break;
        case ACTION_KEYDOWN:
        case ACTION_KEYUP: ok = checkChord(a->text = argv[1], false); break;
        case ACTION_TYPE:
            a->text = argv[1];
            ok      = parseKeyMs(argc, argv, &i, a);
            break;
        case ACTION_TEXT:
            if (!(ok = validUtf8(a->text = argv[1])))
                fail("invalid_arguments", "the text is not valid UTF-8");
            ok = ok && parseKeyMs(argc, argv, &i, a);
            break;
        case ACTION_SLEEP: ok = parseCount(argv[1], 0, MAX_SLEEP_MS, &a->count); break;
        case ACTION_SYNC: ok = parseCount(argv[1], 0, MAX_SLEEP_MS, &a->count) && parseCount(argv[2], a->count, MAX_SLEEP_MS, &a->limit); break;
        default: break;
    }
    if (ok)
        return i;
    if (!failure.code)
        fail("invalid_arguments", "invalid arguments for %s, expected %s", argv[0], actionSyntax[scheduled ? ACTION_AT : type].syntax);
    return 0;
}

static int parseAction(int argc, char** argv, struct action* a) {
    return parseActionAs(argc, argv, a, false);
}

static double pathX(const struct action* a, long i) {
    return strtod(a->points[2 * i], NULL);
}

static double pathY(const struct action* a, long i) {
    return strtod(a->points[2 * i + 1], NULL);
}

static double segmentLength(const struct action* a, long i) {
    return hypot(pathX(a, i) - pathX(a, i - 1), pathY(a, i) - pathY(a, i - 1));
}

// The length of the steps of a path or a look: px, shorter for one that DRAG_MIN_STEPS of them would not cover, and longer
// for one that would take more than MAX_DRAG_STEPS. hyprmasq-mcp counts them as stepLength and
// segmentMoves in mcp/internal/server/path.go do.
static double stepLength(double length, double px) {
    const double step = length / DRAG_MIN_STEPS < px ? length / DRAG_MIN_STEPS : px;
    return length / MAX_DRAG_STEPS > step ? length / MAX_DRAG_STEPS : step;
}

static double pathStep(const struct action* a) {
    double length = 0;
    for (long i = 1; i < a->count; ++i)
        length += segmentLength(a, i);
    return stepLength(length, DRAG_STEP_PX);
}

// The steps of a segment of a path: at least one, so that every point is reached.
static long segmentSteps(double length, double step) {
    return length > 0 ? (long)ceil(length / step - 1e-9) : 1;
}

static long pathSteps(const struct action* a) {
    const double step  = pathStep(a);
    long         steps = 0;
    for (long i = 1; i < a->count; ++i)
        steps += segmentSteps(segmentLength(a, i), step);
    return steps;
}

// The steps of a look, of LOOK_STEP_PX units each, as many as DRAG_MIN_STEPS to MAX_DRAG_STEPS. hyprmasq-mcp counts them
// as lookMoves in mcp/internal/server/look.go does.
static long lookSteps(const struct action* a) {
    const double length = hypot(a->x, a->y);
    return segmentSteps(length, stepLength(length, LOOK_STEP_PX));
}

// How far a look has turned on an axis after `step` of its steps: whole units for a whole distance, as a mouse counts
// them, since an app can drop the fraction of every event, and otherwise in the 256ths that Wayland sends. The steps
// then add up to the distance.
static double lookAt(double distance, long step, long steps) {
    const double grid = distance == trunc(distance) ? 1 : 256;
    return step == steps ? round(distance * grid) / grid : round(distance * step / steps * grid) / grid;
}

static bool addEvent(struct timeline* t, uint64_t at, struct event e) {
    if (t->count == MAX_EVENTS) {
        fail("invalid_arguments", "the scheduled events send more than %d events", MAX_EVENTS);
        return false;
    }
    if (t->count == t->capacity) {
        const size_t  capacity = t->capacity ? 2 * t->capacity : 64;
        struct event* items    = realloc(t->items, capacity * sizeof(*items));
        if (!items) {
            fail("out_of_memory", "out of memory");
            return false;
        }
        t->items    = items;
        t->capacity = capacity;
    }
    // Events of one time keep the order they were scheduled in, also those of a later batch of a stream.
    static uint32_t sequence;
    e.at                 = at;
    e.sequence           = sequence++;
    t->items[t->count++] = e;
    return true;
}

// A scheduled action's place among those of its batch: by time, and by their place on the command line.
struct slot {
    long at;
    int  index;
};

static int compareSlots(const void* a, const void* b) {
    const struct slot *x = a, *y = b;
    if (x->at != y->at)
        return x->at < y->at ? -1 : 1;
    return x->index < y->index ? -1 : x->index > y->index;
}

static int compareEvents(const void* a, const void* b) {
    const struct event *x = a, *y = b;
    if (x->at != y->at)
        return x->at < y->at ? -1 : 1;
    return x->sequence < y->sequence ? -1 : x->sequence > y->sequence;
}

// Turns the resolved scheduled actions into the events of the timeline, in the order of their times, and of the command
// line for those of one time. The keys of a keydown go down in one go at its time, its modifiers first, and those of a
// keyup come up in reverse. A move with a time glides from where the scheduled move before it ended, in steps
// DRAG_STEP_MS apart, and without one it jumps. A look turns in steps of that pace, by default as an action's does, the
// first at once. Moves and looks take turns, as the pointer is one. On a failure, *bad is the index of the action.
// The events go to t, which starts from where the moves and looks of the timeline stand, and whose times count from
// base, the nanoseconds since the timeline's start: mergeTimeline adds them to the timeline once the batch runs.
static bool compileTimeline(struct timeline* t, const struct action* scheduled, int count, uint64_t base, int* bad) {
    t->total           = count;
    struct slot* order = count ? malloc(count * sizeof(*order)) : NULL;
    if (count && !order) {
        fail("out_of_memory", "out of memory");
        *bad = 0;
        return false;
    }
    // By time, and by their place on the command line among those of one time.
    for (int i = 0; i < count; ++i)
        order[i] = (struct slot){.at = scheduled[i].at, .index = i};
    if (count)
        qsort(order, count, sizeof(*order), compareSlots);
    uint64_t busyUntil = t->busyUntil;
    bool     placed = t->placed, ok = true;
    double   fromX = t->fromX, fromY = t->fromY;
    for (int n = 0; ok && n < count; ++n) {
        const struct action* a     = &scheduled[order[n].index];
        const uint64_t       at    = base + MS(a->at);
        const size_t         first = t->count;
        *bad                       = order[n].index;
        if ((a->type == ACTION_MOVE || a->type == ACTION_LOOK) && at < busyUntil) {
            fail("invalid_arguments", "the %s at %ld ms starts before the move or look before it has ended, at %llu ms", actionSyntax[a->type].name, a->at,
                 (unsigned long long)((busyUntil - base) / MS(1)));
            ok = false;
            break;
        }
        switch (a->type) {
            case ACTION_KEYDOWN:
                for (int i = 0; ok && i < a->chord.modCount; ++i)
                    ok = addEvent(t, at, (struct event){.type = EVENT_KEY, .code = a->chord.mods[i], .press = true});
                ok = ok && addEvent(t, at, (struct event){.type = EVENT_KEY, .code = a->chord.code, .press = true});
                break;
            case ACTION_KEYUP:
                ok = addEvent(t, at, (struct event){.type = EVENT_KEY, .code = a->chord.code});
                for (int i = a->chord.modCount - 1; ok && i >= 0; --i)
                    ok = addEvent(t, at, (struct event){.type = EVENT_KEY, .code = a->chord.mods[i]});
                break;
            case ACTION_DOWN:
            case ACTION_UP: ok = addEvent(t, at, (struct event){.type = EVENT_BUTTON, .code = a->code, .press = a->type == ACTION_DOWN}); break;
            case ACTION_MOVE: {
                const long steps = a->duration > 0 ? (a->duration + DRAG_STEP_MS - 1) / DRAG_STEP_MS : 1;
                if (a->duration > 0 && !placed) {
                    fail("invalid_arguments", "the move at %ld ms takes time, so it starts where the scheduled move before it ended, and there is none", a->at);
                    ok = false;
                    break;
                }
                for (long j = 1; ok && j <= steps; ++j) {
                    const bool end = j == steps;
                    ok             = addEvent(t, at + (a->duration > 0 ? MS(a->duration) * j / steps : 0),
                                              (struct event){.type   = EVENT_MOTION,
                                                             .x      = end ? a->x : fromX + (a->x - fromX) * j / steps,
                                                             .y      = end ? a->y : fromY + (a->y - fromY) * j / steps,
                                                             .width  = a->width,
                                                             .height = a->height});
                }
                busyUntil = at + MS(a->duration > 0 ? a->duration : 0);
                fromX     = a->x;
                fromY     = a->y;
                placed    = true;
                break;
            }
            case ACTION_LOOK: {
                const long steps    = a->duration < 0 ? lookSteps(a) : a->duration / DRAG_STEP_MS + 1;
                const long duration = a->duration < 0 ? (steps - 1) * DRAG_STEP_MS : a->duration;
                double     x = 0, y = 0;
                for (long j = 1; ok && j <= steps; ++j) {
                    const double toX = lookAt(a->x, j, steps), toY = lookAt(a->y, j, steps);
                    if (toX != x || toY != y)
                        ok = addEvent(t, at + (steps > 1 ? MS(duration) * (j - 1) / (steps - 1) : 0), (struct event){.type = EVENT_RELATIVE, .x = toX - x, .y = toY - y});
                    x = toX;
                    y = toY;
                }
                busyUntil = at + MS(duration);
                // An unlocked pointer moves with the look, by as much as its window lets it.
                placed = false;
                break;
            }
            case ACTION_WHEEL: {
                const long notches[2] = {labs(a->dx), labs(a->dy)};
                long       sent       = 0;
                for (long i = 0; ok && (i < notches[0] || i < notches[1]); ++i)
                    for (int axis = 0; ok && axis < 2; ++axis) {
                        if (i >= notches[axis])
                            continue;
                        const double value = (axis ? a->dy : a->dx) < 0 ? -120 : 120;
                        ok                 = addEvent(t, at + MS(WHEEL_GAP_MS) * sent++, (struct event){.type = EVENT_NOTCH, .x = axis ? 0 : value, .y = axis ? value : 0});
                    }
                // XWayland handles the leave of the pointer at once and its scroll motion queued, so the last notch
                // gets its gap before the run ends, as in wheel.
                if (at + MS(WHEEL_GAP_MS) * sent > t->settledAt)
                    t->settledAt = at + MS(WHEEL_GAP_MS) * sent;
                break;
            }
            case ACTION_SCROLL:
                ok =
                    addEvent(t, at, (struct event){.type = EVENT_SCROLL, .x = a->x, .y = a->y}) && addEvent(t, at, (struct event){.type = EVENT_SCROLL_STOP, .x = a->x, .y = a->y});
                break;
            default: break;
        }
        if (ok && t->count == first) {
            fail("invalid_arguments", "the %s at %ld ms sends nothing", actionSyntax[a->type].name, a->at);
            ok = false;
        } else if (ok)
            t->items[t->count - 1].last = true;
    }
    free(order);
    t->busyUntil = busyUntil;
    t->placed    = placed;
    t->fromX     = fromX;
    t->fromY     = fromY;
    return ok;
}

// Adds the events of a batch to the timeline, whose clock starts with the first of them, or with the stream. The events
// that went out already make room.
static bool mergeTimeline(struct state* s, struct timeline* added) {
    struct timeline* t = &s->timeline;
    if (!t->started) {
        t->start   = nowNs();
        t->started = true;
    }
    if (!added->count && !added->total)
        return true;
    if (t->next)
        memmove(t->items, t->items + t->next, (t->count - t->next) * sizeof(*t->items));
    t->count -= t->next;
    t->next = 0;
    if (t->count + added->count > MAX_EVENTS) {
        fail("invalid_arguments", "the scheduled events send more than %d events together with the %zu that still wait", MAX_EVENTS, t->count);
        return false;
    }
    if (t->count + added->count > t->capacity) {
        struct event* items = realloc(t->items, (t->count + added->count) * sizeof(*items));
        if (!items) {
            fail("out_of_memory", "out of memory");
            return false;
        }
        t->items    = items;
        t->capacity = t->count + added->count;
    }
    memcpy(t->items + t->count, added->items, added->count * sizeof(*t->items));
    t->count += added->count;
    qsort(t->items, t->count, sizeof(*t->items), compareEvents);
    t->total += added->total;
    t->busyUntil = added->busyUntil;
    t->placed    = added->placed;
    t->fromX     = added->fromX;
    t->fromY     = added->fromY;
    t->report    = true;
    return true;
}

static bool needsKeymap(const struct action* a) {
    return a->type == ACTION_KEYS || a->type == ACTION_HOLD || a->type == ACTION_KEYDOWN || a->type == ACTION_KEYUP || a->type == ACTION_TYPE || a->type == ACTION_TEXT || a->mods;
}

// Checks an action against the keymap and the pointer region, which the server sends after connecting.
static bool resolveAction(struct state* s, struct action* a) {
    if (needsKeymap(a) && !loadKeymap(s))
        return false;
    // A batch of a stream may come while the plugin replaces the pointer, which the checks below read.
    if ((a->type == ACTION_MOVE || a->type == ACTION_PATH || a->type == ACTION_LOOK) && !usePointer(s)) {
        if (!failure.code && (signalled() || s->batchCancelled))
            fail("cancelled", "stopped before the batch was checked");
        else if (!failure.code)
            fail("no_devices", "the connection ended before the batch was checked");
        return false;
    }
    switch (a->type) {
        case ACTION_MOVE: return checkPoint(s, a->x, a->y);
        case ACTION_PATH:
            // Its ends must lie in the regions, and points and steps between them that leave the regions are skipped.
            if (!checkPoint(s, pathX(a, 0), pathY(a, 0)) || !checkPoint(s, pathX(a, a->count - 1), pathY(a, a->count - 1)))
                return false;
            break;
        case ACTION_LOOK:
            if (!ei_device_has_capability(s->pointer, EI_DEVICE_CAP_POINTER)) {
                fail("unsupported", "the plugin offers no relative motion, which look sends; it is older than hyprmasq-input");
                return false;
            }
            break;
        case ACTION_KEYS:
        case ACTION_HOLD:
        case ACTION_KEYDOWN:
        case ACTION_KEYUP: return resolveChord(s, a->text, false, &a->chord);
        case ACTION_TYPE: return parseText(s, a->text, &a->steps);
        case ACTION_TEXT: return parseLiteral(s, a->text, &a->steps);
        default: break;
    }
    return !a->mods || resolveChord(s, a->mods, true, &a->chord);
}

static bool click(struct state* s, const struct action* a) {
    if (!pressMods(s, &a->chord, CHORD_MOD_MS))
        return false;
    for (long i = 0; i < a->count; ++i) {
        if ((i && !paceWait(s, CLICK_GAP_MS)) || !sendButton(s, a->code, true))
            return false;
        s->releasing = i + 1 == a->count;
        if (!paceWait(s, CLICK_HOLD_MS) || !sendButton(s, a->code, false))
            return false;
    }
    return releaseMods(s, &a->chord);
}

// A path presses once, moves through its points in steps and releases once. Without a button, it moves a step after
// its first point.
static bool path(struct state* s, const struct action* a) {
    const bool press = a->code != 0;
    if (!sendMotion(s, pathX(a, 0), pathY(a, 0), true) || !pressMods(s, &a->chord, CHORD_MOD_MS) || (press && (!sendButton(s, a->code, true) || !paceWait(s, DRAG_HOLD_MS))))
        return false;
    const double step  = pathStep(a);
    bool         first = true;
    for (long i = 1; i < a->count; ++i) {
        const double x0 = pathX(a, i - 1), y0 = pathY(a, i - 1), x1 = pathX(a, i), y1 = pathY(a, i);
        const long   steps = segmentSteps(hypot(x1 - x0, y1 - y0), step);
        for (long j = 1; j <= steps; ++j) {
            const bool end = j == steps, last = end && i == a->count - 1;
            if ((!first || !press) && !paceWait(s, DRAG_STEP_MS))
                return false;
            if (!sendMotion(s, end ? x1 : x0 + (x1 - x0) * j / steps, end ? y1 : y0 + (y1 - y0) * j / steps, last))
                return false;
            first = false;
        }
    }
    s->releasing = true;
    return (!press || (paceWait(s, DRAG_HOLD_MS) && sendButton(s, a->code, false))) && releaseMods(s, &a->chord);
}

// Whether the answer to the last sync said that the pointer is locked, see awaitAnswer.
static bool answeredLocked;

// A look presses its button where the pointer is, sends its relative motion in steps and releases the button. The plugin
// moves the pointer by as much until the window's app locks the pointer, and sends the relative motion alone from then
// on. A step that turns by nothing, as most do when the look turns by fewer units than it has steps, sends nothing.
static bool look(struct state* s, const struct action* a) {
    const uint32_t button = a->automatic ? (answeredLocked ? 0 : BTN_LEFT) : a->code;
    if (button && (!sendButton(s, button, true) || !paceWait(s, DRAG_HOLD_MS)))
        return false;
    const long steps = lookSteps(a);
    double     x = 0, y = 0;
    for (long j = 1; j <= steps; ++j) {
        if (j > 1 && !paceWait(s, DRAG_STEP_MS))
            return false;
        const double toX = lookAt(a->x, j, steps), toY = lookAt(a->y, j, steps);
        if ((toX != x || toY != y) && !sendRelative(s, toX - x, toY - y))
            return false;
        x = toX;
        y = toY;
    }
    s->releasing = true;
    return !button || (paceWait(s, DRAG_HOLD_MS) && sendButton(s, button, false));
}

static bool scroll(struct state* s, const struct action* a) {
    if (!usePointer(s))
        return false;
    ei_device_scroll_delta(s->pointer, a->x, a->y);
    frame(s, s->pointer);
    if (!usePointer(s))
        return false;
    ei_device_scroll_stop(s->pointer, a->x != 0, a->y != 0);
    frame(s, s->pointer);
    // As after a wheel's last notch: the scroll reaches an X11 app before the sender can end. See wheel.
    return !interrupted(s) && paceWait(s, WHEEL_GAP_MS);
}

// One notch per frame, as a wheel sends them.
static bool wheel(struct state* s, const struct action* a) {
    const long notches[2] = {labs(a->dx), labs(a->dy)};
    bool       sent       = false;
    for (long i = 0; i < notches[0] || i < notches[1]; ++i)
        for (int axis = 0; axis < 2; ++axis) {
            if (i >= notches[axis])
                continue;
            if ((sent && !paceWait(s, WHEEL_GAP_MS)) || !usePointer(s))
                return false;
            const int32_t value = (axis ? a->dy : a->dx) < 0 ? -120 : 120;
            ei_device_scroll_discrete(s->pointer, axis ? 0 : value, axis ? value : 0);
            frame(s, s->pointer);
            sent = true;
            if (interrupted(s))
                return false;
        }
    // XWayland queues scroll motion but handles wl_pointer.leave immediately. When the sender exits, hyprmasq
    // leaves the pointer, which can route the last queued notch to the X root window instead of the target. Give
    // that notch the same processing interval as the others before the sender can stop emulating.
    return !sent || paceWait(s, WHEEL_GAP_MS);
}

// The lines of standard input. Answers to syncs: the number that a sync printed, and after it the word locked when the
// window's app has the pointer locked, which a look with the button auto asks for. In a stream also its commands: a run
// line with the next batch, which waits here until the stream takes it, cancel, which ends the batch that runs, and
// stop, which ends the timeline.
static struct {
    long   last;   // the highest number answered, or -1
    long   locked; // the highest number answered with locked, or -1
    bool   closed; // standard input ended, so a sync waits for nothing but its MIN
    char*  line;   // the line that is being read
    size_t length, capacity;
    bool   broken;  // the line that is being read is longer than MAX_LINE or has a NUL in it, so it is not taken
    char*  command; // a run line that waits
    // A cancel or a stop came after the run line that waits, and is for it: the batch is cancelled before it starts,
    // and the stop comes once its events are scheduled.
    bool cancelCommand, stopCommand;
    // The number of the last question of --fast-text, of the last one that was answered, and whether that was a yes.
    long asked, typed;
    bool ahead;
} answers = {.last = -1, .locked = -1};

// A stream reads its input in every wait, until it ends.
static bool inputOpen(const struct state* s) {
    return s->stream && !answers.closed;
}

static void takeLine(struct state* s, char* line) {
    char*      end;
    const long number = strtol(line, &end, 10);
    if (end != line) {
        if (number > answers.last) {
            answers.last = number;
            if (strstr(end, "locked"))
                answers.locked = number;
        }
    } else if (s->fastText && !strncmp(line, "typed ", 6)) {
        // Only an answer to the question that waits for one, in full.
        const long question = strtol(line + 6, &end, 10);
        const bool ahead    = !strcmp(end, " ahead");
        if (isdigit((unsigned char)line[6]) && question == answers.asked && (ahead || !strcmp(end, " behind"))) {
            answers.typed = question;
            answers.ahead = ahead;
        }
    } else if (!s->stream)
        return;
    else if (!strcmp(line, "cancel")) {
        // The lines come in their order, also when the batch of the run line before has not started yet.
        if (s->inBatch)
            s->batchCancelled = true;
        else if (answers.command)
            answers.cancelCommand = true;
    } else if (!strcmp(line, "stop")) {
        if (answers.command)
            answers.stopCommand = true;
        else
            s->timeline.stopRequested = true;
    } else if (!strncmp(line, "run ", 4) && !s->inBatch && !answers.command)
        answers.command = strdup(line);
    else {
        // A batch at a time: the caller waits for the outcome of one before it sends the next.
        printf("{\"refused\":");
        printJsonString(line);
        printf("}\n");
        fflush(stdout);
    }
}

// Reads what standard input has, which poll found ready. A stream whose input ends has to end too, as on a signal: its
// caller is gone.
static void readInput(struct state* s) {
    char          buffer[4096];
    const ssize_t n = read(STDIN_FILENO, buffer, sizeof(buffer));
    if (n < 0 && (errno == EINTR || errno == EAGAIN))
        return;
    if (n <= 0) {
        answers.closed = true;
        if (s->stream && !cancelled) {
            cancelledAt = nowNs();
            cancelled   = 1;
        }
        return;
    }
    for (ssize_t i = 0; i < n; ++i) {
        if (answers.length + 1 >= answers.capacity) {
            const size_t capacity = answers.capacity ? 2 * answers.capacity : 256;
            char*        line     = capacity <= MAX_LINE ? realloc(answers.line, capacity) : NULL;
            if (!line) {
                // A line that is too long is not taken: its start alone could be another batch.
                answers.broken = true;
                if (buffer[i] != '\n')
                    continue;
                if (!answers.line) {
                    answers.broken = false;
                    continue;
                }
            } else {
                answers.line     = line;
                answers.capacity = capacity;
            }
        }
        if (buffer[i] != '\n') {
            // A NUL would end the line early for everything that reads it.
            answers.broken |= !buffer[i];
            answers.line[answers.length++] = buffer[i];
            continue;
        }
        answers.line[answers.length] = '\0';
        answers.length               = 0;
        if (answers.broken) {
            answers.broken = false;
            if (s->stream) {
                answers.line[strnlen(answers.line, 80)] = '\0';
                printf("{\"refused\":");
                printJsonString(answers.line);
                printf("}\n");
                fflush(stdout);
            }
            continue;
        }
        takeLine(s, answers.line);
    }
}

// Waits for the caller's line with the number on standard input, which *last then holds, from earliest on and until
// latest, while handling server events. Once standard input has ended, there is nothing to wait for. False if the
// actions have to stop.
static bool awaitLine(struct state* s, const long* last, long number, uint64_t earliest, uint64_t latest) {
    struct pollfd fds[2] = {{.fd = ei_get_fd(s->ei), .events = POLLIN}, {.fd = STDIN_FILENO, .events = POLLIN}};
    for (;;) {
        ei_dispatch(s->ei);
        for (struct ei_event* event; (event = ei_get_event(s->ei));) {
            handleEvent(s, event);
            ei_event_unref(event);
        }
        serviceTimeline(s);
        if (interrupted(s))
            return false;
        const bool     answered = answers.closed || *last >= number;
        const uint64_t now = nowNs(), until = answered ? earliest : latest;
        if (now >= until)
            return true;
        fds[1].fd           = answered && !inputOpen(s) ? -1 : STDIN_FILENO;
        fds[1].revents      = 0;
        const uint64_t  due = timelineDue(s), wake = due < until ? due : until;
        const uint64_t  left    = wake > now ? wake - now : 0;
        struct timespec timeout = {.tv_sec = left / 1000000000u, .tv_nsec = left % 1000000000u};
        if (ppoll(fds, 2, &timeout, &waitMask) < 0 && errno != EINTR)
            return false;
        if (fds[1].fd >= 0 && fds[1].revents)
            readInput(s);
    }
}

// Takes time that the pace of the actions did not count from what the budget leaves over.
static void spend(struct state* s, uint64_t ns) {
    if (s->spare != UINT64_MAX)
        s->spare -= ns < s->spare ? ns : s->spare;
}

// Tells the caller that the server has processed the actions before, as the round trip after each of them confirmed,
// and waits for its answer, at least MIN and at most MAX milliseconds, while handling server events. hyprmasq-mcp waits
// meanwhile for the window to answer a click. An answer to an earlier sync, which came after that one had ended, does
// not count.
static bool awaitAnswer(struct state* s, const struct action* a) {
    const uint64_t start  = nowNs();
    const long     number = s->sent.actions - s->actionsBase;
    printf("{\"sync\":%ld}\n", number);
    fflush(stdout);
    if (!awaitLine(s, &answers.last, number, start + MS(a->count), start + MS(a->limit)))
        return false;
    const uint64_t took = nowNs() - start;
    if (took > MS(a->count))
        spend(s, took - MS(a->count));
    answeredLocked = answers.locked == number;
    return true;
}

// Types a step of text, a wait or a key at the usual pace, or with keyMs at that of the action. typed tells that a key came
// before it.
static bool typeStep(struct state* s, const struct step* step, long keyMs, bool typed, bool last) {
    if (!step->chord.code) {
        s->releasing = false;
        return waitUntil(s, nowNs() + MS(step->waitMs));
    }
    return (!typed || paceWait(s, keyMs ? keyMs : TYPE_GAP_MS)) && pressChord(s, &step->chord, 0, keyMs ? keyMs : TYPE_HOLD_MS, last);
}

// Asks the caller whether the app has handled the last events that were sent, which are key events, and with start also
// whether it is one that takes fast text now. Waits for the answer until the time given at most. False if the actions have
// to stop, after which nothing is asked.
static bool askAhead(struct state* s, uint64_t events, uint64_t until, bool start, bool* ahead) {
    *ahead             = false;
    const uint64_t now = nowNs();
    if (interrupted(s))
        return false;
    if (now + MS(1) >= until || answers.closed)
        return true;
    printf("{\"typed\":%ld,\"events\":%llu,\"withinMs\":%llu%s}\n", ++answers.asked, (unsigned long long)events, (unsigned long long)((until - now) / 1000000u),
           start ? ",\"start\":true" : "");
    fflush(stdout);
    if (!awaitLine(s, &answers.typed, answers.asked, now, until))
        return false;
    *ahead = answers.typed == answers.asked && answers.ahead;
    return true;
}

// Asks before a first block, for as long as the budget leaves over: a no leaves the text no faster than its pace, which
// the caller has planned with.
static bool askStart(struct state* s, bool* ahead) {
    *ahead = false;
    if (s->spare < MS(1))
        return true;
    const uint64_t asked = nowNs(), most = s->spare < MS(FAST_ASK_MS) ? s->spare : MS(FAST_ASK_MS);
    if (!roundTrip(s) || !askAhead(s, s->sent.frames - s->handled, asked + most, true, ahead))
        return false;
    spend(s, nowNs() - asked);
    return true;
}

// Types a run of characters faster than the usual pace, as long as the app keeps up. The first keys go at the usual
// pace, in which the app shows a suggestion list or whatever else its first key brings. Then the caller tells whether
// the app takes fast text, which can change within a batch, as when a click opens a page or a terminal, and has handled
// all keys. Blocks of keys follow at the pace of repeated keys, the next one only once the caller has said that the app has
// handled all of the one before.
// Blocks grow while that comes soon after their last key, and shrink when it does not, so that an app has little left to
// handle when the text is cut off.
//
// Without that word, the block lasts as long as its keys take at the usual pace, the keys after it go at that pace, and
// the caller is asked anew before the next block.
// So the app never has more than a block of keys to handle beyond those that it would have at the usual pace, whatever
// it does, and it never has less time for them by the end of the text, unless it has handled them all.
//
// The last keys go at the usual pace too, so that what follows comes as it does after any text. Programs in a terminal,
// which a page can hold, tell a paste by its fast keys and take Enter for a part of it: Codex up to 120 ms after the last
// fast one, for which FAST_TAIL keys are enough, while Gemini CLI does so within 30 ms of any key.
static bool typeFast(struct state* s, const struct step* steps, size_t count, bool typed, bool last) {
    const size_t fastEnd = count - FAST_TAIL;
    size_t       block = FAST_FIRST, usual = FAST_LEAD;
    int          misses  = 0;
    int          refused = 0;     // the questions before a first block in a row that got no yes
    bool         started = false; // the caller has said yes since the last key at the usual pace
    for (size_t sent = 0; sent < count;) {
        // Nor is a rest that is shorter than any block worth a question.
        if (usual || sent >= fastEnd || (!started && fastEnd - sent < FAST_FIRST)) {
            usual -= usual > 0;
            started = false;
            if (!typeStep(s, &steps[sent], 0, typed, last && sent + 1 == count))
                return false;
            typed = true;
            ++sent;
            continue;
        }
        bool ahead;
        if (!started) {
            if (!askStart(s, &ahead))
                return false;
            if (ahead) {
                s->handled = s->sent.frames;
                started    = true;
                refused    = 0;
            } else
                // An app that was stopped may need a while for what has come meanwhile.
                usual = ++refused < FAST_MISSES ? (size_t)FAST_RECOVER << refused : count;
            continue;
        }
        // A rest that is little more than a block goes in two halves.
        const size_t   left = fastEnd - sent, keys = left <= block ? left : left < block + FAST_FIRST ? left / 2 : block;
        const uint64_t began = nowNs(), usually = began + MS(keys * (TYPE_HOLD_MS + TYPE_GAP_MS));
        for (size_t end = sent + keys; sent < end; ++sent)
            if (!paceWait(s, REPEAT_GAP_MS) || !pressChord(s, &steps[sent].chord, 0, REPEAT_HOLD_MS, false))
                return false;
        const uint64_t sentAt = nowNs();
        if (!roundTrip(s) || !askAhead(s, s->sent.frames - s->handled, usually, false, &ahead))
            return false;
        if (ahead) {
            s->handled            = s->sent.frames;
            const uint64_t doneAt = nowNs();
            // What the block saved can go into later questions.
            if (doneAt < usually && s->spare < UINT64_MAX - (usually - doneAt))
                s->spare += usually - doneAt;
            if (doneAt <= sentAt + MS(FAST_LEFT_MS))
                block = 2 * block < FAST_BLOCK ? 2 * block : FAST_BLOCK;
            else if (block > FAST_FIRST)
                block /= 2;
        } else {
            if (!waitUntil(s, usually))
                return false;
            usual = ++misses < FAST_MISSES ? FAST_RECOVER : count;
            block = FAST_FIRST;
        }
        const uint64_t now = nowNs();
        if (now > usually)
            spend(s, now - usually);
    }
    return true;
}

static bool typeSteps(struct state* s, const struct steps* steps, long keyMs) {
    // After the press of the last key, only its releases are left, until a wait after it.
    size_t lastKey = 0;
    for (size_t i = 0; i < steps->count; ++i)
        if (steps->items[i].chord.code)
            lastKey = i;
    bool typed = false;
    // Where the run of characters that is too short for typeFast ends.
    size_t shortEnd = 0;
    for (size_t i = 0; i < steps->count;) {
        const struct step* step = &steps->items[i];
        if (s->fastText && s->pace && !keyMs && i >= shortEnd) {
            size_t run = 0;
            while (i + run < steps->count && step[run].character)
                ++run;
            if (run >= FAST_MIN) {
                if (!typeFast(s, step, run, typed, i + run > lastKey))
                    return false;
                typed = true;
                i += run;
                continue;
            }
            shortEnd = i + run;
        }
        if (!typeStep(s, step, keyMs, typed, i == lastKey))
            return false;
        typed = typed || step->chord.code;
        ++i;
    }
    return true;
}

// Whether a keys action names one key without explicit modifiers. A single press
// uses typing pace; repeated presses use REPEAT_HOLD_MS and REPEAT_GAP_MS. Any
// modifier the keymap needs, such as Shift for @, goes down with the key. Chords
// with explicit modifiers retain the delay that lets their modifiers take effect.
static bool typedKeys(const struct action* a) {
    return a->type == ACTION_KEYS && !strchr(a->text, '+');
}

// The least time that the resolved actions take at their pace, in milliseconds, without the round trips: the delays of
// the pacing, of which only sleeps, waits and the times of holds remain with --no-pace. type and text count every step they resolved to, so
// a character typed through Compose counts a key for each keysym of its sequence.
static long pacedTime(const struct state* s, const struct action* actions, int total) {
    const long pace = s->pace ? 1 : 0;
    long       ms   = 0;
    for (int i = 0; i < total; ++i) {
        const struct action* a    = &actions[i];
        const long           mods = a->chord.modCount ? CHORD_MOD_MS : 0;
        long                 keys = 0, notches;
        // A sync takes the place of the gap after the action before it, and lasts at least MIN.
        if (a->type == ACTION_SYNC) {
            ms += a->count;
            continue;
        }
        long gap = i ? pace * ACTION_GAP_MS : 0;
        if (i && actions[i - 1].type == ACTION_SYNC)
            gap = gap > actions[i - 1].count ? gap - actions[i - 1].count : 0;
        ms += gap;
        switch (a->type) {
            case ACTION_CLICK: ms += pace * (mods + a->count * CLICK_HOLD_MS + (a->count - 1) * CLICK_GAP_MS); break;
            // The modifiers of a path with a button go down while the press waits for the motion.
            case ACTION_PATH:
                if (a->code)
                    ms += pace * (MOTION_PRESS_MS + 2 * DRAG_HOLD_MS + (pathSteps(a) - 1) * DRAG_STEP_MS);
                else
                    ms += pace * (mods + pathSteps(a) * DRAG_STEP_MS);
                break;
            // A look whose button is auto counts with it, so that the budget holds either way.
            case ACTION_LOOK: ms += pace * ((a->code || a->automatic ? 2 * DRAG_HOLD_MS : 0) + (lookSteps(a) - 1) * DRAG_STEP_MS); break;
            case ACTION_WHEEL:
                notches = labs(a->dx) + labs(a->dy);
                ms += notches ? pace * notches * WHEEL_GAP_MS : 0;
                break;
            case ACTION_SCROLL: ms += pace * WHEEL_GAP_MS; break;
            case ACTION_KEY: ms += pace * CHORD_HOLD_MS; break;
            case ACTION_KEYS:
                if (a->keyMs)
                    ms += pace * (a->count * ((typedKeys(a) ? 0 : mods) + a->keyMs) + (a->count - 1) * a->keyMs);
                else if (typedKeys(a))
                    ms += pace * (a->count * (a->count > 1 ? REPEAT_HOLD_MS : TYPE_HOLD_MS) + (a->count - 1) * REPEAT_GAP_MS);
                else
                    ms += pace * (a->count * (mods + CHORD_HOLD_MS) + (a->count - 1) * CHORD_GAP_MS);
                break;
            case ACTION_HOLD: ms += pace * mods + a->count; break;
            case ACTION_KEYDOWN: ms += pace * mods; break;
            case ACTION_TYPE:
            case ACTION_TEXT:
                for (size_t j = 0; j < a->steps.count; ++j) {
                    if (a->steps.items[j].chord.code)
                        ++keys;
                    else
                        ms += a->steps.items[j].waitMs;
                }
                ms += keys ? pace * (keys * (a->keyMs ? a->keyMs : TYPE_HOLD_MS) + (keys - 1) * (a->keyMs ? a->keyMs : TYPE_GAP_MS)) : 0;
                break;
            case ACTION_SLEEP: ms += a->count; break;
            default: break;
        }
    }
    return ms;
}

static bool runAction(struct state* s, const struct action* a) {
    s->holding = a->type == ACTION_DOWN || a->type == ACTION_UP || a->type == ACTION_KEYDOWN || a->type == ACTION_KEYUP;
    switch (a->type) {
        case ACTION_MOVE: return sendMotion(s, a->x, a->y, true);
        case ACTION_CLICK: return click(s, a);
        case ACTION_DOWN:
        case ACTION_UP: return sendButton(s, a->code, a->type == ACTION_DOWN);
        case ACTION_PATH: return path(s, a);
        case ACTION_LOOK: return look(s, a);
        case ACTION_SCROLL: return scroll(s, a);
        case ACTION_WHEEL: return wheel(s, a);
        case ACTION_KEY: return pressChord(s, &(struct chord){.code = a->code}, 0, CHORD_HOLD_MS, true);
        case ACTION_KEYS:
            for (long i = 0; i < a->count; ++i) {
                const bool typed = typedKeys(a);
                const long hold  = a->keyMs ? a->keyMs : !typed ? CHORD_HOLD_MS : a->count > 1 ? REPEAT_HOLD_MS : TYPE_HOLD_MS;
                const long gap   = a->keyMs ? a->keyMs : typed ? REPEAT_GAP_MS : CHORD_GAP_MS;
                if ((i && !paceWait(s, gap)) || !pressChord(s, &a->chord, typed ? 0 : CHORD_MOD_MS, hold, i + 1 == a->count))
                    return false;
            }
            return true;
        case ACTION_HOLD: return holdChord(s, &a->chord, a->count);
        case ACTION_TYPE:
        case ACTION_TEXT: return typeSteps(s, &a->steps, a->keyMs);
        case ACTION_SLEEP: return waitUntil(s, nowNs() + MS(a->count));
        case ACTION_SYNC: return awaitAnswer(s, a);
        // The keys of the chord go down in order and stay down, and come up in reverse.
        case ACTION_KEYDOWN: return pressMods(s, &a->chord, CHORD_MOD_MS) && sendKey(s, a->chord.code, true, false);
        case ACTION_KEYUP: return sendKey(s, a->chord.code, false, false) && releaseMods(s, &a->chord);
        case ACTION_AT: break;
    }
    return false;
}

// Messages contain arguments, which need not be valid UTF-8.
static void printJsonString(const char* text) {
    putchar('"');
    for (const char* p = text; *p;) {
        uint32_t  cp;
        const int len = decodeUtf8(p, &cp);
        if (!len) {
            fputs("\\ufffd", stdout);
            ++p;
            continue;
        }
        if (cp == '"' || cp == '\\')
            printf("\\%c", (char)cp);
        else if (cp < 0x20)
            printf("\\u%04x", cp);
        else
            fwrite(p, 1, len, stdout);
        p += len;
    }
    putchar('"');
}

// What became of the scheduled events of the batch, for its outcome: how many it has, how many the plugin confirmed
// whole, and the index among them of the one that failed its check, or -1. outcomeId is the batch's number in a stream,
// which its outcome repeats, or -1.
static struct {
    int total, done, failedIndex;
} scheduledOutcome    = {.failedIndex = -1};
static long outcomeId = -1;

// Prints the timeline member of an outcome. Outside a stream it tells of the scheduled events of the run. In a stream
// it tells of the timeline as it stands, with the events of every batch so far: also those still to go out, the keys
// and buttons that the timeline holds, and why an event failed, which ended the timeline.
static void printTimeline(const struct state* s, int failedIndex) {
    const struct timeline* t = &s->timeline;
    printf("\"timeline\":{\"total\":%d,\"done\":%d,\"failedIndex\":", s->stream ? t->total : scheduledOutcome.total, s->stream ? s->confirmed.scheduled : scheduledOutcome.done);
    failedIndex < 0 ? printf("null") : printf("%d", failedIndex);
    printf(",\"swallowed\":%ld,\"skipped\":%ld", s->swallowed, t->skipped);
    if (s->stream) {
        printf(",\"pending\":%zu,\"heldKeys\":%d,\"heldButtons\":%d", t->count - t->next, s->held[OWNER_TIMELINE].keyCount, s->held[OWNER_TIMELINE].buttonCount);
        if (t->errorCode[0]) {
            printf(",\"error\":{\"code\":\"%s\",\"message\":", t->errorCode);
            printJsonString(t->errorMessage);
            printf("}");
        }
    }
    printf("}");
}

static void printOutcome(const struct state* s, int done, int total, int failedIndex, const char* delivery, long keys) {
    printf("{");
    if (outcomeId >= 0)
        printf("\"id\":%ld,", outcomeId);
    printf("\"ok\":%s,\"done\":%d,\"total\":%d,\"failedIndex\":", failure.code ? "false" : "true", done, total);
    failedIndex < 0 ? printf("null") : printf("%d", failedIndex);
    printf(",\"delivery\":\"%s\",\"progress\":", delivery);
    keys < 0 ? printf("null") : printf("{\"keys\":%ld}", keys);
    if (budgetMs >= 0) {
        printf(",\"paceMs\":");
        pacedMs < 0 ? printf("null") : printf("%ld", pacedMs);
    }
    if (scheduledOutcome.total || s->stream) {
        printf(",");
        printTimeline(s, scheduledOutcome.failedIndex);
    }
    printf(",\"compose\":");
    if (composed) {
        printf("{\"locale\":");
        printJsonString(composeLocale);
        printf(",\"requested\":");
        printJsonString(composeRequested);
        putchar('}');
    } else
        printf("null");
    if (failure.code) {
        printf(",\"error\":{\"code\":\"%s\",\"message\":", failure.code);
        printJsonString(failure.message);
        printf("}}\n");
    } else
        printf(",\"error\":null}\n");
    fflush(stdout);
}

// The actions of a batch: those that run in order, and those that an `at` schedules, which go to the timeline.
struct batch {
    struct action* actions;
    struct action* scheduled;
    int            total, timed;
};

static void freeBatch(struct batch* b) {
    for (int i = 0; i < b->total; ++i)
        free(b->actions[i].steps.items);
    free(b->actions);
    free(b->scheduled);
    *b = (struct batch){0};
}

// Parses the actions of a batch, before anything of it is checked against the server. On a failure, which it reports,
// returns the exit status.
static int parseBatch(const struct state* s, int argc, char** argv, struct batch* b, bool json) {
    *b           = (struct batch){0};
    b->actions   = calloc(argc + 1, sizeof(*b->actions));
    b->scheduled = calloc(argc + 1, sizeof(*b->scheduled));
    if (!b->actions || !b->scheduled) {
        fail("out_of_memory", "out of memory");
        if (json)
            printOutcome(s, 0, 0, -1, "none", -1);
        freeBatch(b);
        return 1;
    }
    for (int i = 0; i < argc;) {
        struct action a;
        const int     used = parseAction(argc - i, argv + i, &a);
        if (!used) {
            const bool at = !strcmp(argv[i], "at");
            if (!s->stream)
                usage(stderr);
            scheduledOutcome.total       = b->timed + at;
            scheduledOutcome.failedIndex = at ? b->timed : -1;
            if (json)
                printOutcome(s, 0, b->total + !at, at ? -1 : b->total, "none", -1);
            freeBatch(b);
            return 2;
        }
        if (a.at >= 0)
            b->scheduled[b->timed++] = a;
        else
            b->actions[b->total++] = a;
        i += used;
    }
    scheduledOutcome.total = b->timed;
    return 0;
}

// Checks the batch against the server, runs it and reports its outcome. A failure from before, as of the connection,
// is reported for it. started is when its budget began to count. Outside a stream the run lasts until the last
// scheduled event has gone out, and lets go of everything. In a stream the batch ends with its actions, and the
// timeline keeps its events and what it holds. Returns the exit status.
static int runBatch(struct state* s, struct batch* b, uint64_t started, bool json) {
    struct action* const actions   = b->actions;
    struct action* const scheduled = b->scheduled;
    const int            total = b->total, timed = b->timed;
    struct timeline      added = {.busyUntil = s->timeline.busyUntil, .placed = s->timeline.placed, .fromX = s->timeline.fromX, .fromY = s->timeline.fromY};
    // The index of the action that failed before anything was sent, or -1.
    int  invalidIndex = -1;
    bool running      = false;
    s->actionsBase    = s->sent.actions;
    // The frames of the actions before the batch, which a stream's batch does not count as its own.
    const uint64_t framesBase = s->stream ? s->sent.frames - s->sent.timelineFrames : 0;
    if (failure.code)
        ;
    else if (cancelled)
        fail("cancelled", "stopped by a signal");
    else if (s->batchCancelled)
        // Its cancel line came before it started: nothing of it runs, and nothing of it is scheduled.
        fail("cancelled", "cancelled before it started");
    else {
        // Nothing is sent before every action has been checked, and every scheduled one.
        int invalidScheduled = -1;
        for (int i = 0; i < total && invalidIndex < 0; ++i)
            if (!resolveAction(s, &actions[i]))
                invalidIndex = i;
        for (int i = 0; i < timed && invalidIndex < 0 && invalidScheduled < 0; ++i)
            if (!resolveAction(s, &scheduled[i]))
                invalidScheduled = i;
        if (invalidIndex < 0 && invalidScheduled < 0) {
            int bad = -1;
            // The times of a stream's batch count from now, on the clock that the timeline has run on since its start.
            if (!compileTimeline(&added, scheduled, timed, s->timeline.started ? nowNs() - s->timeline.start : 0, &bad))
                invalidScheduled = bad;
        }
        scheduledOutcome.failedIndex = invalidScheduled;
        running                      = invalidIndex < 0 && invalidScheduled < 0;
        // Actions that the budget cannot fit would be stopped part-way, so none of them is sent. The scheduled events
        // take until the last of them, which a stream does not wait for.
        if (running && budgetMs >= 0) {
            pacedMs = pacedTime(s, actions, total);
            for (size_t i = 0; !s->stream && i < added.count; ++i)
                if ((long)(added.items[i].at / MS(1)) > pacedMs)
                    pacedMs = added.items[i].at / MS(1);
            const long left = budgetMs - (long)((nowNs() - started) / 1000000u);
            if (pacedMs > left) {
                fail("too_long", "the actions take at least %ld ms at their pace, more than the %ld ms left of the budget", pacedMs, left > 0 ? left : 0);
                running = false;
            } else
                s->spare = MS(left - pacedMs);
        } else
            s->spare = UINT64_MAX;
        // The timeline's clock starts with the first action.
        running = running && mergeTimeline(s, &added);
        // A stop line that came after the batch's own is for its events too.
        if (running && answers.stopCommand) {
            answers.stopCommand       = false;
            s->timeline.stopRequested = true;
        }
    }
    free(added.items);

    const int base    = s->actionsBase;
    uint64_t  lastEnd = 0;
    for (int i = 0; running && i < total; ++i) {
        // The gap counts from the end of the action before, also across a sync, which takes its place.
        if (i && s->pace && actions[i].type != ACTION_SYNC && !waitUntil(s, lastEnd + MS(ACTION_GAP_MS)))
            break;
        actions[i].keysAt = s->sent.keys;
        if (!runAction(s, &actions[i]))
            break;
        // The last action takes along whatever the actions still hold, so the sender leaves nothing held. What the
        // timeline holds stays for its own releases.
        if (i == total - 1)
            releaseOwner(s, OWNER_ACTIONS);
        s->sent.actions = base + i + 1;
        s->releasing    = false;
        if (actions[i].type != ACTION_SYNC)
            lastEnd = nowNs();
        if (!roundTrip(s) || interrupted(s))
            break;
    }
    // Outside a stream, the scheduled events that are left go out at their times once the actions have ended. Then the
    // timeline lets go of what it still holds, as the last action does.
    if (running && !s->stream && s->sent.actions == base + total && !interrupted(s)) {
        while (s->timeline.next < s->timeline.count && waitUntil(s, s->timeline.start + s->timeline.items[s->timeline.next].at))
            ;
        if (timed && !interrupted(s) && s->timeline.next == s->timeline.count)
            waitUntil(s, s->timeline.start + added.settledAt);
        if (timed && !interrupted(s)) {
            releaseOwner(s, OWNER_TIMELINE);
            roundTrip(s);
        }
    }
    // Once every frame that the actions sent is confirmed, so are the actions that ran to their end, also when the
    // connection ended before the round trip after the last of them.
    // A pong that was on its way when a stream's batch began tells of the actions before it.
    if (s->confirmed.actions < base)
        s->confirmed.actions = base;
    if (s->confirmed.frames - s->confirmed.timelineFrames == s->sent.frames - s->sent.timelineFrames)
        s->confirmed.actions = s->sent.actions;
    // A scheduled event is done once the plugin has confirmed its last frame, and all of them once it has confirmed
    // the releases that followed them. A stream's batch does not wait for them.
    const bool timelineDone = s->stream || (s->confirmed.scheduled == timed && s->confirmed.timelineFrames == s->sent.timelineFrames);

    // What the batch sent and the plugin confirmed of it. In a stream these are the frames of its actions: those of
    // the batches before are not its own, and those of the scheduled events go out beside every batch.
    const uint64_t sentFrames      = s->stream ? s->sent.frames - s->sent.timelineFrames - framesBase : s->sent.frames;
    const uint64_t confirmedAll    = s->stream ? s->confirmed.frames - s->confirmed.timelineFrames : s->confirmed.frames;
    const uint64_t confirmedFrames = confirmedAll > framesBase ? confirmedAll - framesBase : 0;
    int            done = 0, failedIndex = invalidIndex;
    const char*    delivery = "none";
    long           keys     = -1;
    if (running && (s->confirmed.actions - base < total || !timelineDone)) {
        // A batch of a stream that failed lets go of what its actions hold, and all input that has to stop of the rest.
        if (s->stream && !ended(s))
            releaseOwner(s, OWNER_ACTIONS);
        else
            releaseAll(s);
        // Devices removed with input in flight may also mean that the connection is ending, which a round trip shows.
        if (s->sent.frames != s->confirmed.frames || (s->lost && !s->disconnected))
            roundTrip(s);
        // When the server closes the connection after confirming every frame sent, as hyprmasq does when the input closed
        // the window, an action with only the releases of what it holds left to send counts as done: hyprmasq releases
        // what a sender holds when its connection ends.
        if (!failure.code && !cancelled && !s->paused && s->disconnected && s->releasing && s->confirmed.frames == s->sent.frames && s->confirmed.actions - base < total)
            s->confirmed.actions = s->sent.actions + 1;
    }
    if (running && (s->confirmed.actions - base < total || !timelineDone)) {
        if (failure.code)
            ; // reported where it happened
        else if (cancelled || s->batchCancelled)
            fail("cancelled", answers.closed && s->stream && !s->batchCancelled ? "stopped as the stream's input ended" : "stopped by a signal");
        else if (s->paused)
            // hyprmasq pauses an X11 window's devices while another window of its X server has the focus, and a window's
            // devices while the user holds a button or key in a window of the same Wayland connection for over a second.
            fail("input_paused", "the server paused input, so some events were dropped");
        else if (s->lost && !s->disconnected && !s->stalled)
            fail("unconfirmed", "the plugin replaced a device, so some events were lost");
        else if (s->disconnected)
            // hyprmasq closes the socket when its window closes, which the input itself may have caused.
            fail("unconfirmed", "the server closed the connection, as hyprmasq does when the window closes or another sender connects");
        else
            fail("unconfirmed", "the server did not confirm the events");
    }
    if (running) {
        done                  = s->confirmed.actions - base;
        scheduledOutcome.done = s->confirmed.scheduled;
        // After all actions, only the timeline can have failed.
        failedIndex = failure.code && done < total ? done : -1;
        if (!failure.code)
            delivery = "complete";
        // After a pause, the plugin dropped every frame it had not confirmed, so with none confirmed nothing arrived.
        else if (sentFrames == 0 || (s->paused && !s->lost && !s->disconnected && confirmedFrames == 0))
            delivery = "none";
        // Without an answer to the last ping, the plugin may still have processed what the sender had sent before it.
        else if ((s->disconnected || s->stalled) && s->sent.frames != s->taken.frames)
            delivery = "uncertain";
        else
            delivery = "partial";
        // The keys of the failed action that the plugin processed, or for an uncertain delivery, the keys sent.
        const struct action* a = failure.code && failedIndex >= 0 && failedIndex < total ? &actions[failedIndex] : NULL;
        if (a && (a->type == ACTION_TYPE || a->type == ACTION_TEXT || a->type == ACTION_KEYS)) {
            const long start = a->keysAt < 0 ? s->sent.keys : a->keysAt;
            const long end   = failedIndex + 1 < total && a[1].keysAt >= 0 ? a[1].keysAt : s->sent.keys;
            const long known = strcmp(delivery, "uncertain") ? s->confirmed.keys : end;
            keys             = known < start ? 0 : (known > end ? end : known) - start;
        }
    }
    const bool nothingSent = !running || sentFrames == 0;
    if (!s->stream && failure.code && !strcmp(failure.code, "invalid_arguments") && nothingSent)
        usage(stderr);
    if (json)
        printOutcome(s, done, total, failedIndex, delivery, keys);

    if (failure.code && s->refusedCode[0] && failure.code == s->refusedCode)
        return 3;
    if (failure.code)
        return nothingSent &&
                (!strcmp(failure.code, "invalid_arguments") || !strcmp(failure.code, "cannot_type") || !strcmp(failure.code, "too_long") || !strcmp(failure.code, "unsupported")) ?
            2 :
            1;
    return 0;
}

// Undoes the escapes of a word of a stream's line: \s a space, \n, \t and \r, \\ a backslash, and \0 the empty word.
static void unescape(char* word) {
    char* out = word;
    for (const char* in = word; *in; ++in) {
        if (*in != '\\' || !in[1]) {
            *out++ = *in;
            continue;
        }
        switch (*++in) {
            case 's': *out++ = ' '; break;
            case 'n': *out++ = '\n'; break;
            case 't': *out++ = '\t'; break;
            case 'r': *out++ = '\r'; break;
            case '0': break;
            default: *out++ = *in; break;
        }
    }
    *out = '\0';
}

static bool commandOrEnd(const struct state* s) {
    return answers.command || ended(s);
}

// Runs the batches of a stream, each a line `run ID BUDGET ACTION...` of words that spaces part, with the escapes of
// unescape: ID is repeated in the batch's outcome, and BUDGET is its --budget in milliseconds, or - for none. Its
// outcome is a line as --json prints it. The timeline lasts from batch to batch: the scheduled events of a batch count
// from when the batch is taken, and go out beside the batches after it. The stream ends with its input, on a signal,
// or with the connection, and lets go of everything.
static int runStream(struct state* s) {
    s->timeline.start   = nowNs();
    s->timeline.started = true;
    printf("{\"ready\":true}\n");
    fflush(stdout);
    for (;;) {
        pump(s, nowNs() + MS(MAX_SLEEP_MS), commandOrEnd);
        if (ended(s))
            break;
        if (!answers.command)
            continue;
        char*          line    = answers.command;
        const uint64_t started = nowNs();
        answers.command        = NULL;
        // The words of the line, in place.
        int words = 0;
        for (char* p = line; *p; ++p)
            words += *p == ' ';
        char** argv = calloc(words + 2, sizeof(*argv));
        int    argc = 0;
        for (char* word = strtok(line, " "); argv && word; word = strtok(NULL, " ")) {
            unescape(word);
            argv[argc++] = word;
        }
        failure.code = NULL;
        budgetMs = pacedMs = -1;
        composed           = false;
        answers.last = answers.locked = -1;
        answeredLocked                = false;
        scheduledOutcome.total = scheduledOutcome.done = 0;
        scheduledOutcome.failedIndex                   = -1;
        s->batchCancelled                              = answers.cancelCommand;
        answers.cancelCommand                          = false;
        s->releasing                                   = false;
        outcomeId                                      = 0;
        const bool   id                                = argc > 1 && parseCount(argv[1], 0, INT32_MAX, &outcomeId);
        struct batch b                                 = {0};
        if (!argv)
            fail("out_of_memory", "out of memory");
        else if (argc < 4 || !id || (strcmp(argv[2], "-") && !parseCount(argv[2], 0, MAX_SLEEP_MS, &budgetMs))) {
            if (!id)
                outcomeId = 0;
            fail("invalid_arguments", "a stream's line is run ID BUDGET ACTION..., with a number as ID and milliseconds or - as BUDGET");
        }
        if (failure.code)
            printOutcome(s, 0, 0, -1, "none", -1);
        else if (!parseBatch(s, argc - 3, argv + 3, &b, true)) {
            s->inBatch = true;
            runBatch(s, &b, started, true);
            s->inBatch = false;
            freeBatch(&b);
        }
        // Also for a batch that failed its checks, whose stop is still one.
        if (answers.stopCommand) {
            answers.stopCommand       = false;
            s->timeline.stopRequested = true;
        }
        free(argv);
        free(line);
        outcomeId = -1;
    }
    // What the batches and the timeline still hold comes up, as far as the connection still takes it.
    releaseAll(s);
    if (!s->disconnected && !s->stalled && s->sent.frames != s->confirmed.frames)
        roundTrip(s);
    if (cancelled)
        return 0;
    // The connection ended the stream: why, for the caller, which may have a timeline running.
    printf("{\"ended\":\"%s\"}\n", s->paused ? "input_paused" : s->lost && !s->disconnected ? "device_replaced" : s->disconnected ? "disconnected" : "stalled");
    fflush(stdout);
    return 1;
}

int main(int argc, char** argv) {
    if (argc == 2 && !strcmp(argv[1], "--version")) {
        puts("hyprmasq-input " HYPRMASQ_VERSION);
        return 0;
    }
    // The budget counts from here.
    const uint64_t started = nowNs();
    const char*    socket  = NULL;
    bool           json = false, pace = true, stream = false, fastText = false;
    const char*    badOption    = NULL;
    const char*    badBudget    = NULL;
    const char*    missingValue = NULL;
    int            first        = 1;
    for (; first < argc && argv[first][0] == '-'; ++first) {
        if (!strcmp(argv[first], "-h") || !strcmp(argv[first], "--help")) {
            help();
            return 0;
        }
        if ((!strcmp(argv[first], "--socket") || !strcmp(argv[first], "--budget") || !strcmp(argv[first], "--locale")) && first + 1 == argc) {
            missingValue = argv[first];
            break;
        }
        if (!strcmp(argv[first], "--socket") && first + 1 < argc)
            socket = argv[++first];
        else if (!strcmp(argv[first], "--no-pace"))
            pace = false;
        else if (!strcmp(argv[first], "--fast-text"))
            fastText = true;
        else if (!strcmp(argv[first], "--json"))
            json = true;
        else if (!strcmp(argv[first], "--stream"))
            stream = json = true;
        else if (!strcmp(argv[first], "--budget") && first + 1 < argc) {
            if (!parseCount(argv[++first], 0, MAX_SLEEP_MS, &budgetMs) && !badBudget)
                badBudget = argv[first];
        } else if (!strcmp(argv[first], "--locale") && first + 1 < argc) {
            if (!*(composeRequested = argv[++first]) && !badOption)
                badOption = "--locale ''";
        } else if (!badOption)
            badOption = argv[first];
    }
    struct state s = {.pace = pace, .fastText = fastText, .stream = stream};
    if (badBudget) {
        budgetMs = -1;
        fail("invalid_arguments", "--budget takes 0 to %d milliseconds, not '%s'", MAX_SLEEP_MS, badBudget);
        usage(stderr);
        if (json)
            printOutcome(&s, 0, 0, -1, "none", -1);
        return 2;
    }
    if (badOption || missingValue || !socket || (first == argc) != stream || (stream && (budgetMs >= 0 || fastText))) {
        if (badOption)
            fail("invalid_arguments", "invalid option '%s'", badOption);
        else if (missingValue)
            fail("invalid_arguments", "%s needs a value", missingValue);
        else if (!socket)
            fail("invalid_arguments", "--socket PATH is required");
        else if (stream && fastText)
            fail("invalid_arguments", "--stream does not take --fast-text");
        else if (stream)
            fail("invalid_arguments", "--stream takes its actions and their budgets as lines on standard input");
        else
            fail("invalid_arguments", "at least one action is required");
        usage(stderr);
        if (json)
            printOutcome(&s, 0, 0, -1, "none", -1);
        return 2;
    }

    // Every action is parsed before connecting, so invalid ones fail without a server.
    struct batch b = {0};
    if (!stream) {
        const int status = parseBatch(&s, argc - first, argv + first, &b, json);
        if (status)
            return status;
    }

    sigset_t blocked;
    sigemptyset(&blocked);
    sigaddset(&blocked, SIGINT);
    sigaddset(&blocked, SIGTERM);
    sigprocmask(SIG_BLOCK, &blocked, &waitMask);
    sigdelset(&waitMask, SIGINT);
    sigdelset(&waitMask, SIGTERM);
    struct sigaction action = {.sa_handler = onSignal};
    sigemptyset(&action.sa_mask);
    sigaction(SIGINT, &action, NULL);
    sigaction(SIGTERM, &action, NULL);
    // A stream's caller may be gone when its outcome is printed.
    signal(SIGPIPE, SIG_IGN);

    s.ei = ei_new_sender(&s);
    if (!s.ei) {
        fail("connect_failed", "cannot create a libei context");
        if (json)
            printOutcome(&s, 0, b.total, -1, "none", -1);
        freeBatch(&b);
        return 1;
    }
    ei_configure_name(s.ei, "hyprmasq-input");

    const int rc = ei_setup_backend_socket(s.ei, socket);
    if (rc != 0)
        fail("connect_failed", "cannot connect to %s: %s", socket, strerror(-rc));
    else if (!pump(&s, nowNs() + MS(TIMEOUT_MS), devicesReady)) {
        if (s.refusedCode[0])
            fail(s.refusedCode, "the plugin refused input to the window: %s", s.refusedMessage);
        else if (s.pointer && s.keyboard && !s.disconnected)
            fail("input_paused", "the server paused input before anything was sent");
        else
            fail("no_devices", "the server did not offer a pointer and a keyboard");
    }

    // A stream that cannot start reports as a batch that sent nothing does.
    const int status = stream && !failure.code && !cancelled ? runStream(&s) : runBatch(&s, &b, started, json);

    if (s.pointer) {
        if (s.pointerReady)
            ei_device_stop_emulating(s.pointer);
        ei_device_unref(s.pointer);
    }
    if (s.keyboard) {
        if (s.keyboardReady)
            ei_device_stop_emulating(s.keyboard);
        ei_device_unref(s.keyboard);
    }
    freeBatch(&b);
    free(s.timeline.items);
    free(answers.line);
    free(answers.command);
    if (s.compose)
        xkb_compose_table_unref(s.compose);
    if (s.keymap)
        xkb_keymap_unref(s.keymap);
    if (s.xkb)
        xkb_context_unref(s.xkb);
    ei_unref(s.ei);
    return status;
}
