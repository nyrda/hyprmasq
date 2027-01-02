// Package server implements the hyprmasq MCP tools.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
	"github.com/nyrda/hyprmasq/mcp/internal/record"
)

// Version is set from the repository VERSION file by the Nix build.
var Version = "dev"

// The values of Config.StructuredContent and --structured-content.
const (
	StructuredAuto   = "auto"
	StructuredAlways = "always"
	StructuredNever  = "never"
)

// textClients pass the model a result's structured content in place of its text, which says the same in fewer tokens.
// With StructuredAuto they get no structured content, so they pass the text and the image, as other clients do.
var textClients = map[string]bool{"claude-code": true}

type Config struct {
	// Hyprland's request socket, $XDG_RUNTIME_DIR/hypr/$HYPRLAND_INSTANCE_SIGNATURE/.socket.sock.
	HyprlandSocket string
	// $XDG_RUNTIME_DIR/hyprmasq/<instance>, the directory of the plugin's sockets, shared with every server.
	StateDir string
	// $XDG_RUNTIME_DIR, which StateDir is in. The server opens it without following a symlink, and accepts the
	// directories from it down to its shots and locks only as directories of the user's own with mode 0700, which it
	// creates. "" stands for the directory that StateDir is in.
	RuntimeDir string
	// The hyprmasq-input binary.
	Input string
	// Fit overview and zoom shots within this many pixels on the long side, or 0 for the monitor's scale.
	MaxImageSize int
	// Enlarge a zoom that the agent asks for to this many pixels on the long side when it is smaller, by a whole
	// factor (see magnification), or 0 to leave zooms as captured.
	MinZoomSize int
	LeaseMs     int
	// How long act goes on watching for new windows after its wait, when it delivered input.
	NewWindowGrace time.Duration
	// Whether results carry structured content: StructuredAlways, StructuredNever, or StructuredAuto or "", which
	// leaves it out for the clients in textClients.
	StructuredContent string
	// Offer the macro tool, and how far ahead its events may be scheduled, in milliseconds, or 0 for the default.
	Macro      bool
	MacroMaxMs int
	// Reads /proc/<pid>/environ. Nil reads the real file.
	Environ func(pid int) ([]byte, error)
	// Reads the link /proc/<pid>/exe. Nil reads the real link.
	Exe func(pid int) (string, error)
	// Reads /proc/<pid>/maps. Nil reads the real file.
	Maps func(pid int) ([]byte, error)
	// The directory to read of the processes and threads of an app that long text is typed into, or "" for /proc.
	Proc string
	// Tells whether a process runs. Nil asks the kernel.
	Alive func(pid int) bool
	// The settings of recordings, which act starts and stops.
	Record record.Options
}

type Server struct {
	cfg   Config
	hypr  *hypr.Client
	shots *shotStore
	// The windows that a wait found redrawing whole, by address, see steadyWait.
	drawingMu sync.Mutex
	drawing   map[string]steadyDraw
	// The windows that the last act that reported any said its input or an earlier act's had opened, by windowKey, and
	// when its result was ready, see reportedWith. Under mu.
	reported   []string
	reportedAt time.Time
	// StateDir, and the directory of this server's shots in it, StateDir/mcp/<pid>.
	stateDir  privatePath
	shotDir   string
	shotsPath privatePath
	owner     string
	waitSeq   atomic.Int64
	// Numbers the detail images of changes captures until they belong to a shot.
	detailSeq atomic.Int64

	mu sync.Mutex
	// Windows whose lease this server started or renewed.
	leased map[string]bool
	// The windows, by address and stable_id, whose pointer lock a result of this session has explained, see tellsLock.
	lockTold map[string]bool
	// The windows whose agent has been told that an app can miss short presses, see missedKeyHint, and the key_ms that act
	// last got for a window in this session, and the windows that act found with a pointer lock, see paceOf, by the address
	// and the stable id.
	keysTold map[string]bool
	keyMs    map[string]int
	lockSeen map[string]bool
	// The tokens of this server's launches, by which the plugin names their windows, with the pid of the launched
	// process, or 0 while the plugin has not named it. See launchedWindows.
	tokens map[string]int
	// The windows that acts of this session sent input to that can open a window, oldest first, and the windows that a
	// result has reported, or that came from none of them, by windowKey, with when. See late.go.
	openers []*opener
	settled map[string]time.Time
	// What the last page scroll of each window measured, by the window's stable id. See knownPageRate.
	pageRates map[string]pageRate
	// The serial of the agent's last copy when this session's last act on each window ended, by windowKey. See copy.go.
	copySeen map[string]uint64
	// The macros of this session, by their window's address, and for windows by windowKey what became of a macro that
	// ended without the session's doing, until a result has told it. See macro.go.
	macros     map[string]*macroRun
	macroEnded map[string]*macroOut
	// Set once the session ends: calls still running are cancelled, and no new lease is taken.
	closing bool
	calls   sync.WaitGroup
	// Cancels the calls that are running when the session ends.
	stopCalls context.Context
	stop      context.CancelFunc

	// The session's recording while one runs, with the last frame of each window, and the turn of the act that records
	// a step. See recording.go.
	recMu     sync.Mutex
	rec       *record.Recording
	recFrames map[string]*recordedFrame
	recTurn   chan struct{}
}

func New(cfg Config) *Server {
	if cfg.Environ == nil {
		cfg.Environ = func(pid int) ([]byte, error) { return os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid)) }
	}
	if cfg.Exe == nil {
		cfg.Exe = func(pid int) (string, error) { return os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)) }
	}
	if cfg.Proc == "" {
		cfg.Proc = "/proc"
	}
	if cfg.Maps == nil {
		cfg.Maps = func(pid int) ([]byte, error) { return os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid)) }
	}
	if cfg.Alive == nil {
		cfg.Alive = func(pid int) bool {
			err := syscall.Kill(pid, 0)
			return err == nil || errors.Is(err, syscall.EPERM)
		}
	}
	if cfg.LeaseMs <= 0 {
		cfg.LeaseMs = 60000
	}
	runtimeDir := cfg.RuntimeDir
	if runtimeDir == "" {
		runtimeDir = filepath.Dir(cfg.StateDir)
	}
	stateDir := newPrivatePath(runtimeDir, cfg.StateDir)
	shots := stateDir.join("mcp", fmt.Sprint(os.Getpid()))
	stopCalls, stop := context.WithCancel(context.Background())
	return &Server{
		cfg:        cfg,
		hypr:       &hypr.Client{Socket: cfg.HyprlandSocket},
		shots:      newShotStore(),
		stateDir:   stateDir,
		shotDir:    shots.String(),
		shotsPath:  shots,
		owner:      fmt.Sprintf("mcp-%d-%s", os.Getpid(), randomHex(4)),
		leased:     map[string]bool{},
		macros:     map[string]*macroRun{},
		macroEnded: map[string]*macroOut{},
		lockTold:   map[string]bool{},
		tokens:     map[string]int{},
		settled:    map[string]time.Time{},
		pageRates:  map[string]pageRate{},
		copySeen:   map[string]uint64{},
		stopCalls:  stopCalls,
		stop:       stop,
		recTurn:    make(chan struct{}, 1),
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// How long Shutdown tries to release the leases, after waiting for the calls.
const shutdownRelease = 2 * time.Second

// Shutdown ends the session: it cancels the calls that still run and waits for them until ctx ends, then releases
// the leases this server may hold, finishes its recording and deletes its shots. Sockets and launched windows stay.
func (s *Server) Shutdown(ctx context.Context) {
	s.CancelCalls()
	finished := make(chan struct{})
	go func() {
		s.calls.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-ctx.Done():
	}

	// The macros let go of what they hold before their leases end.
	s.endMacros()
	s.mu.Lock()
	windows := make([]string, 0, len(s.leased))
	for w := range s.leased {
		windows = append(windows, w)
	}
	s.leased = map[string]bool{}
	s.mu.Unlock()
	// The releases get their own time, also when the calls took all of ctx.
	release, cancel := context.WithTimeout(context.Background(), shutdownRelease)
	defer cancel()
	for _, w := range windows {
		s.hypr.LeaseRelease(release, w, s.owner)
	}
	s.finishRecording()
	s.shots.wait()
	// RemoveAll does not follow symlinks in the directory, and the directories down to it are the user's own.
	if dir, err := s.shotsPath.open(false); err == nil {
		dir.Close()
		os.RemoveAll(s.shotDir)
	}
}

// makeShotDir creates the directory of the server's shots, refusing symlinks and directories that another user can
// reach on the way, so that the plugin writes the shots where only the user can read them.
func (s *Server) makeShotDir() error {
	dir, err := s.shotsPath.open(true)
	if err != nil {
		return err
	}
	return dir.Close()
}

// CancelCalls cancels the calls that are running and refuses new ones, for a server that is asked to exit.
func (s *Server) CancelCalls() {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	s.stop()
}

func (s *Server) stopping() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closing
}

// RemoveStaleShots deletes the shot directories of servers that are no longer running, such as ones that were killed.
// It reads StateDir/mcp only when it is a private directory, and skips what is not a directory of the user's own with
// mode 0700, such as a symlink.
func (s *Server) RemoveStaleShots() {
	parent := s.stateDir.join("mcp")
	dir, err := parent.open(false)
	if err != nil {
		return
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || pid == os.Getpid() || !entry.IsDir() {
			continue
		}
		// Signal 0 checks that the process exists. EPERM means it exists under another user.
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			continue
		}
		fd, err := privateDir(int(dir.Fd()), entry.Name(), false)
		if err != nil {
			continue
		}
		syscall.Close(fd)
		os.RemoveAll(filepath.Join(parent.String(), entry.Name()))
	}
}

// The instructions teach the loop and how to read results. Codex adds them to every tool's description, and pi with
// direct exposure shows none of them, so the rules for acting are in the tool descriptions, once.
const instructions = `hyprmasq: see, click and type in Hyprland windows without disturbing the user's screen; one act call acts, waits for the redraw and returns screenshots of what changed.

Loop: windows or launch → screenshot → act with coordinates in that shot's pixels → read the changes or the shot that act returns → act again.
Read each result's summary, and its hint when it has one, before the next call.`

var actDescription = `Act, wait for redraw, show changes. Drive only windows the user named or you launched, and ask the user before anything irreversible: sending, deleting, buying, submitting.
To record motion, set record "video" once. It samples the window during each act, including key holds, pauses and waits. Gaps between calls are omitted. record "stop" saves the MP4 and returns its path.
Use pixels of a full shot or a zoom from screenshot region, whose own pixels act takes without conversion. Pass window only without a shot, which identifies it.
Actions are arrays: [x,y] clicks, [x,y,"right"], [x,y,"left",2], ["move",x,y], ["path",points,curve], ["scroll",x,y,dy,unit], ["type",text], ["paste",text], ["key",keys,repeat], ["hold",keys,ms], ["pause",ms]. keys: "right" or ["ctrl","l"].
path presses once, follows [[x,y],...] and releases. Two points make a drag. curve "line" (default) is straight. "spline" passes through every point but curves between them, so for a precise trace give points close together, and use line where the target bends sharply or the points are sparse. button "none" moves without pressing.
Changes from "shot" or your last shot come as zooms. "shot s7 = s5 + 2 changes" has s5's pixels, so keep reading coordinates from s5. capture "window" asks for a full shot.
Give expect only if the input opens a window ("window") or closes this one ("closes"); never split a batch for it.
Batch only targets visible in the shot. Known keys may follow, but get a new shot before clicking a new menu, dialog or page.
A hold, a drag path, clicks with modifiers, and chords holding a non-modifier key while pressing the next need the hold capability (for drag-and-drop also dnd).
type uses the active keymap; a line break presses Enter and a tab presses Tab, so for a new line in a chat or form use shift+enter, or paste, where they stay text.
Never repeat input whose delivery is partial or uncertain, or from a call that timed out, before seeing a fresh shot.
Example: {"shot":"s4","actions":[[412,88],["type","hello"],["key","enter"]]}`

var windowsDescription = fmt.Sprintf(`List the windows, or with match only those whose class or title contains it, ignoring case. Each has its address (pass it as window to the other tools), class, title, workspace, whether it is visible (on a shown workspace) or hidden, and its size in logical pixels. Where they apply, it is also resizing (not yet redrawn at its new size, so a screenshot shows an older frame), xwayland, launched (by this server), opened by your input to another window after that act had returned, or leased, and names the capabilities it lacks, such as "lacks lease, hold" or "keyboard x11-focus"; without them, it has them all.
capabilities: lease (the emulated focus stays on the window between act calls; without it, the window loses the focus after each call, and what its app closes on focus loss may be gone by the next call), hold (buttons and keys can stay pressed, needed for paths, clicks with modifiers, and key chords that hold a key other than a modifier; missing while the user uses it), dnd (a drag-and-drop that a path starts in the app, such as moving a card, a file or a tab, runs within the window; without it, hyprmasq cancels such a drag, and only drags that the app draws itself work), keyboard ("yes", or "x11-focus" when X11 keyboard input depends on which window has the focus).
When it lists one window, it returns a shot of it, as screenshot does. A window that your input opened after its act had returned comes with a shot too, once. The size is not a coordinate system: act with the pixels of a shot.
wait_ms (up to %d): when you expect a window that an act's result did not show, such as a file chooser after clicking Upload or Browse, which another process can open a second or two later, wait for it here. With match it waits until a window matches; without match, until a window that your input opened maps. It returns as soon as one is there, at once if one already is, and otherwise once wait_ms has passed, with the list as usual.
Example: {"match":"firefox"}, or {"wait_ms":5000} after a click that opens a file chooser`, maxWindowsWait.Milliseconds())

// screenshotDescription describes the screenshot tool of a server whose images fit within maxImage pixels, or 0, and
// whose zooms are enlarged to minZoom pixels, or 0.
func screenshotDescription(maxImage, minZoom int) string {
	scale := "at the monitor's full scale"
	if maxImage > 0 {
		scale = fmt.Sprintf("at the monitor's full scale, shrunk only to fit within %d pixels on the long side", maxImage)
	}
	enlarged := ""
	if minZoom > 0 {
		enlarged = fmt.Sprintf(" A zoom under %d pixels on the long side comes enlarged by a whole factor, each captured pixel a square block, and act maps its pixels to fractions of the captured ones, so you can aim finer.", minZoom)
	}
	return fmt.Sprintf(`Take a screenshot of a window now and return it as a shot such as "s5"; it waits only for a window that has not yet redrawn at a new size, or not yet drawn on its hidden workspace, for up to %g s. Coordinates in later act calls are pixels of the returned image, with 0,0 at its top left; the window's open popups are included.
region zooms in: {shot, x, y, width, height} in pixels of an earlier shot of the same window. The area is captured again %s, and becomes a new shot whose own pixels act accepts.%s Use it to read small text or to hit small targets.
Example: {"window":"0x55d1c0a3e4b0","region":{"shot":"s4","x":380,"y":60,"width":200,"height":80}}`, catchUpMax.Seconds(), scale, enlarged)
}

const launchDescription = `Start an application on a hidden workspace, without changing the user's visible workspace or focus. Waits up to timeout_ms milliseconds (default 30000) for its first window and for that window to settle, and returns the window's address with a shot; act takes coordinates in that shot's pixels. Close the windows you launch when you are done.
command is the program and its arguments, run without a shell. workspace is a named workspace or the number of a numbered one (default "hyprmasq"). Applications that hand the request to an instance that is already running, such as a browser that is open, cannot be launched this way: pass an option for a separate instance.
Example: {"command":["foot","-T","scratch"]}`

// macroDescription names what act cannot do, so that agents keep to act for the rest.
const macroDescription = `Schedule input on a window by the clock: keys and buttons that stay down for a time, also across calls, and motion that takes a set time. Use act for everything else.
events are arrays [t_ms, kind, ...], with t_ms counted from the call's start: [t,"key_down",keys], [t,"key_up",keys], [t,"mouse_down",button?], [t,"mouse_up",button?], [t,"move",x,y,ms?], [t,"look",dx,dy,ms?], [t,"scroll",dy,dx?].
keys and button are as in act, and x and y are shot pixels. A move with ms glides there from the move before it, and without it jumps. A button goes down where the pointer is. look turns a 3D view by mouse counts, for ms if given. scroll counts wheel notches.
The call returns after the last event with what changed, as act does. With detach true it returns at once, which events that take longer than the call need. A further call adds events, and one without events waits for the macro.
What the events leave down stays down while you keep calling the window, so you can look in the middle of a drag: take a screenshot, then send the rest. A result that names the hold says for how long after it, and every act, macro and screenshot on the window starts that time again. act works beside a macro on the same window, and release ends the macro and lets everything go.
A press of one second:
Example: {"shot":"s4","events":[[0,"move",200,120],[0,"mouse_down"],[1000,"mouse_up"]]}`

const releaseDescription = `End the focus lease on a window, whichever session holds it, and this session's macro on it, which lets go of what it holds. The window stays open and loses the emulated pointer and keyboard focus, so what its app closes on focus loss may be gone. An act that sends input starts or renews a lease on windows that support it; an act without input only renews one that is held.
Example: {"window":"0x55d1c0a3e4b0"}`

const closeDescription = `Ask a window to close, as Hyprland's close dispatcher does. Close only windows you launched or the user asked you to close. Reports within 2 seconds whether it closed, and lists windows that appeared meanwhile, such as a confirmation dialog, which you can then screenshot and act on.
It refuses X11 menus, lists and tooltips, and X11 windows that take no close request, since closing them through Hyprland ends or breaks their whole app. Dismiss a menu with the key escape or a click outside it.
Example: {"window":"0x55d1c0a3e4b0"}`

var (
	windowProperty = json.RawMessage(`{"type":"string","description":"Window address from windows or launch, such as 0x55d1c0a3e4b0."}`)
	regionSchema   = json.RawMessage(`{"type":"object","description":"A rectangle in pixels of an earlier shot of the same window.","properties":{"shot":{"type":"string","description":"The shot the rectangle is in, such as s4."},"x":{"type":"number"},"y":{"type":"number"},"width":{"type":"number","exclusiveMinimum":0},"height":{"type":"number","exclusiveMinimum":0}},"required":["shot","x","y","width","height"],"additionalProperties":false}`)
)

func objectSchema(properties map[string]json.RawMessage, required ...string) json.RawMessage {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	out, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	return out
}

// actionSchema advertises the compact array form of an action only. parseAction also takes the named object form,
// {"action":"click","x":10,"y":20}, but a schema that offers both as anyOf makes Gemini's API end most turns that
// call act with MALFORMED_FUNCTION_CALL, and the models that know both forms write arrays.
var actionSchema = json.RawMessage(`{"type":"array","minItems":1,"maxItems":6,"items":{}}`)

// actionsDescription documents the array forms on the actions property itself: OpenAI's Codex drops the description of
// an array's items when they are arrays themselves, so a model there never saw it on actionSchema.
var actionsDescription = "Run in order. An empty list waits for a change since the shot, then captures.\n" +
	"An array that starts with a number is a click, [x,y,button?,count?,modifiers?]: [x,y] is one left click, [x,y,\"left\",2] a double click. " +
	"Other arrays start with an action name: [click,x,y,button?,count?,modifiers?], [move,x,y], " +
	"[path,points,curve?,button?,modifiers?], [look,dx,dy,button?], [scroll,x,y,dy,unit?,dx?], [type,text], [paste,text], [key,keys,repeat?], [hold,keys,ms], [pause,ms]. " +
	"Omit trailing defaults; do not use null placeholders. x and y are shot pixels.\n" +
	"button: left, the default, right or middle; for path also none, which moves without pressing, as for a menu that needs a diagonal move, and needs no hold capability. " +
	"count: 1 to 3, 2 for a double click. modifiers: an array of ctrl, alt, shift and super, held around the click or path.\n" +
	fmt.Sprintf("points: 2 to %d points [[x,y],...], pressed once and released as one stroke. ", maxPathPoints) +
	"curve: line, the default, goes straight from point to point; spline passes through every point and curves between them, which suits points close together.\n" +
	"look: turns a 3D view, as of a game or a model viewer, by moving the mouse by dx,dy without a point to move to: positive dx turns right, positive dy down. " +
	"The units are mouse counts, whose effect depends on the app, so try a small turn such as 200 first. " +
	"An app that has the pointer locked, which a result's summary says, turns by the look alone, and a click then presses in place, whatever its point. " +
	"For any other app, the look holds the left button from the window's centre while it turns, as a drag does. " +
	"button: right or middle holds that one instead, also while the pointer is locked, where the app turns on it, and none holds nothing.\n" +
	fmt.Sprintf("scroll: positive dy scrolls down, positive dx right. unit: notch, the default, counts whole wheel clicks, up to %d; px is app-scaled smooth scrolling; ", maxNotches) +
	"page moves toward the next view with overlap, with dy 1 or -1, last in the batch.\n" +
	"type: the text as given, with no tags or escapes; a line break presses Enter and a tab presses Tab. " +
	"paste: the text inserted at once with Shift+Insert through a clipboard of its own, never the user's; line breaks and tabs stay text, so use type to move between fields or cells. Not in terminals. " +
	"A copy, with ctrl+c or a copy button, goes to that clipboard too, not the user's, where wl-paste would see it: act returns its text.\n" +
	"keys: a string or an array of strings, pressed together in order and released in reverse, such as \"right\", [\"ctrl\",\"shift\",\"t\"] or \"ctrl+l\", which is split at +. " +
	"Names: XKB keysyms, single characters and ctrl, alt, shift, super, enter, esc, backspace, delete, tab, space, up, down, left, right, home, end, pageup, pagedown, f1 to f24, plus. " +
	fmt.Sprintf("repeat: 1 to %d presses of the chord.\n", maxRepeat) +
	fmt.Sprintf("ms: for pause and hold, as long as deadline_ms leaves time for: %d fits the default deadline, and %d, the most, needs deadline_ms %d. ",
		defaultPauseMs, maxPauseMs, maxDeadline.Milliseconds()) +
	"Actions after a click or path with a button already wait until the window has drawn its answer, and keys and text until the application has moved the focus."

// actSchema is the act tool's input schema for a server that watches for new windows for grace after a wait. It leaves
// out quiet_ms, which act takes all the same: Claude's models set it to one to three seconds on most calls of the
// benchmark's mail task, also when told that the default is enough, and each call then took as much longer. Without it
// they passed as many runs, with as many calls, in up to a fifth less time.
func actSchema(grace time.Duration) json.RawMessage {
	watch := ""
	if grace > 0 {
		watch = fmt.Sprintf("After a click, a path with a button, a key or Enter, act also waits out a redraw that starts within %d ms after it settled, unless expect makes that needless. ", grace.Milliseconds())
	}
	settle, _ := json.Marshal("act returns once the window has drawn the result and has settled, also for a page, a mail or a dialog that loads. " + watch +
		"Settled does not mean that loading finished: if the shot still shows loading, act again with no actions, which returns once the window has changed and settled.")
	return objectSchema(map[string]json.RawMessage{
		"window":    json.RawMessage(`{"type":"string","description":"Optional with shot, which identifies its window. Without shot, give an address from windows or launch."}`),
		"shot":      json.RawMessage(`{"type":"string","description":"Identifies the window and the shot the coordinates were read from, such as s4. Required if any action has coordinates."}`),
		"next_page": json.RawMessage(`{"type":"object","description":"Measure a page scroll with overlap, optionally after edits to the current view. Ordinary notch scrolling is quicker for short moves. Put this in the same call as visible edits when continuing through a long page. The point must be on scrolling background, away from controls. x and y are pixels of the act's shot, as the actions' are, or of the shot named here.","properties":{"x":{"type":"number"},"y":{"type":"number"},"direction":{"type":"string","enum":["down","up"],"default":"down"},"shot":{"type":"string","description":"The shot that x and y were read from, when it is not the act's shot: after a click in a zoom, the full shot, whose scrolling background the zoom leaves out."}},"required":["x","y"],"additionalProperties":false}`),
		"actions":   json.RawMessage(fmt.Sprintf(`{"type":"array","items":%s,"default":[],"description":%q}`, actionSchema, actionsDescription)),
		"expect":    expectSchema,
		"wait": json.RawMessage(`{"type":"object","description":` + string(settle) + `,"properties":{
		"expect_ms":{"type":"integer","minimum":1,"maximum":29000,"default":1000,"description":"How long to wait for the first redraw, at most deadline_ms minus 1000."}},"additionalProperties":false}`),
		"capture":     json.RawMessage(captureSchema),
		"deadline_ms": deadlineSchema,
		"key_ms":      keyMsSchema,
		"record":      recordSchema,
		"caption":     captionSchema,
	})
}

var (
	recordSchema  = json.RawMessage(`{"type":"string","enum":["slides","video","stop"],"description":"Record a demo when asked to show or prove a change in a recording, as for a pull request. slides or video starts before this call's input and records every later act of this session: slides a still of each act's input and result, video each act at real speed. stop ends once this call's result is captured and returns the video's path."}`)
	captionSchema = json.RawMessage(fmt.Sprintf(`{"type":"string","maxLength":%d,"description":"With a recording: a short line about this step, shown from this call on until the next caption. Ignored without a recording."}`, captionMax))
)

// expectSchema names outcomes and no durations: Claude's models set those far too long, see actSchema. It asks for expect
// only around windows, as act's description does: asked for one with every call, Opus 5.6 split its batches so that each
// act had one outcome, which cost more rounds than leaving out the watch saved.
var expectSchema = json.RawMessage(`{"type":"array","items":{"type":"string","enum":["window","closes","here","nothing"]},"description":"Only for actions that open a separate window or close this one: act then returns as soon as that has happened, and tells you when it did not. Otherwise leave it out, and do not split a batch for it. ` +
	`window: a separate window opens, such as a dialog of a desktop app or a file chooser. Without here or nothing, act waits up to 3 s for it. closes: this window closes, as a dialog does on OK. ` +
	`List both when either may happen, and add here when the actions may only change this window, as a button that opens a dialog inside it. ` +
	`here or nothing alone, for a redraw of this window or no visible change, can leave out the watch for a late redraw or window, and nothing waits for no redraw."}`)

// captureSchema names the limits of capture "changes", so that an agent knows when a full shot comes.
var captureSchema = fmt.Sprintf(`{"description":"\"changes\": what changed since the shot, or your last shot, as a zoom shot into each changed region with a margin of %d px, nearby regions joined into at most %d; a full shot instead without an earlier shot, after a resize, for changes over %d%% of the window or too scattered to join, or after %d changes shots in a row, each compared with the one before. Tiny changes, such as a blinking caret, are left out and counted. \"window\" for a full overview shot, such as when you no longer have the earlier one, \"none\", or a region {shot,x,y,width,height} in pixels of an earlier shot.","anyOf":[{"type":"string","enum":["changes","window","none"]},%s],"default":"changes"}`,
	regionMargin, maxRegions, int(maxChangedArea*100), maxDeltas, regionSchema)

// keyMsSchema is the pace that the agent can set where the default is too fast for the app or slower than it has to be.
var keyMsSchema = json.RawMessage(fmt.Sprintf(`{"type":"integer","minimum":0,"maximum":%d,"description":"Milliseconds that key and type hold each key and leave between keys, in this window from now on. Raise it, such as to %d, if the app misses keys; lower it, down to 1, to type or repeat faster where the app keeps up. 0 returns to the default, which suits most apps and games."}`, maxKeyMs, gameKeyMs))

var deadlineSchema = json.RawMessage(fmt.Sprintf(`{"type":"integer","minimum":1000,"maximum":30000,"default":15000,"description":"Covers waiting for other calls on the window, input, redraw and capture. The last 1000 ms are reserved for capture, and input has to end %d ms before the deadline. Finishing a recording can take extra time."}`,
	(captureReserve + senderStop).Milliseconds()))

// Register adds the tools to srv.
func (s *Server) Register(srv *mcp.Server) {
	notDestructive := false
	// windows takes a shot of the one window that it lists, which opens the window's socket, as screenshot does.
	srv.AddTool(&mcp.Tool{Name: "windows", Description: windowsDescription, Annotations: &mcp.ToolAnnotations{DestructiveHint: &notDestructive},
		InputSchema: objectSchema(map[string]json.RawMessage{
			"match": json.RawMessage(`{"type":"string","description":"Only windows whose class or title contains this, ignoring case, such as \"firefox\"."}`),
			"wait_ms": json.RawMessage(fmt.Sprintf(`{"type":"integer","minimum":0,"maximum":%d,"default":0,"description":"Wait up to this long for a window that is not there yet: with match one that matches, without match one that your input opened. It returns as soon as one is there."}`,
				maxWindowsWait.Milliseconds())),
		})}, s.handle(s.windowsTool))
	// screenshot opens the window's socket, which stays open, so the plugin treats the window as driven from then on.
	srv.AddTool(&mcp.Tool{Name: "screenshot", Description: screenshotDescription(s.cfg.MaxImageSize, s.cfg.MinZoomSize), Annotations: &mcp.ToolAnnotations{DestructiveHint: &notDestructive},
		InputSchema: objectSchema(map[string]json.RawMessage{"window": windowProperty, "region": regionSchema}, "window")}, s.handle(s.screenshotTool))
	srv.AddTool(&mcp.Tool{Name: "act", Description: actDescription, InputSchema: actSchema(s.cfg.NewWindowGrace)}, s.handle(s.actTool))
	srv.AddTool(&mcp.Tool{Name: "launch", Description: launchDescription, Annotations: &mcp.ToolAnnotations{DestructiveHint: &notDestructive},
		InputSchema: objectSchema(map[string]json.RawMessage{
			"command":    json.RawMessage(`{"type":"array","items":{"type":"string"},"minItems":1,"description":"Program and arguments, such as [\"foot\", \"-T\", \"scratch\"]."}`),
			"workspace":  json.RawMessage(`{"type":"string","default":"hyprmasq","description":"Workspace for the windows: a name of letters, digits, _, . and -, or the number of a numbered workspace."}`),
			"timeout_ms": json.RawMessage(`{"type":"integer","minimum":1000,"maximum":300000,"default":30000,"description":"Milliseconds to wait for the first window."}`),
		}, "command")}, s.handle(s.launchTool))
	if s.cfg.Macro {
		srv.AddTool(&mcp.Tool{Name: "macro", Description: macroDescription, InputSchema: objectSchema(map[string]json.RawMessage{
			"window":      json.RawMessage(`{"type":"string","description":"Optional with shot, which identifies its window."}`),
			"shot":        json.RawMessage(`{"type":"string","description":"The shot that the points of moves were read from. Required with a move."}`),
			"events":      json.RawMessage(`{"type":"array","items":{"type":"array","minItems":2,"maxItems":5,"items":{}},"default":[],"description":"The events, in any order. Without events the call waits for the window's macro."}`),
			"detach":      json.RawMessage(`{"type":"boolean","default":false,"description":"Return as the events start, without waiting for the last of them."}`),
			"deadline_ms": json.RawMessage(`{"type":"integer","minimum":1000,"maximum":30000,"default":15000}`),
		})}, s.handle(s.macroTool))
	}
	srv.AddTool(&mcp.Tool{Name: "release", Description: releaseDescription, Annotations: &mcp.ToolAnnotations{DestructiveHint: &notDestructive, IdempotentHint: true},
		InputSchema: objectSchema(map[string]json.RawMessage{"window": windowProperty}, "window")}, s.handle(s.releaseTool))
	srv.AddTool(&mcp.Tool{Name: "close", Description: closeDescription,
		InputSchema: objectSchema(map[string]json.RawMessage{"window": windowProperty}, "window")}, s.handle(s.closeTool))
}

// NewMCPServer returns an MCP server with the tools and instructions.
func (s *Server) NewMCPServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "hyprmasq-mcp", Version: Version}, &mcp.ServerOptions{
		Instructions: instructions,
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
	})
	s.Register(srv)
	return srv
}

// requestTimeout bounds the tools that only make a few requests, in case Hyprland does not answer.
const requestTimeout = 10 * time.Second

// call is one tool call: its arguments and a way to report progress.
type call struct {
	req  *mcp.CallToolRequest
	args json.RawMessage
}

func (s *Server) handle(fn func(context.Context, *call) *mcp.CallToolResult) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		res := s.run(ctx, req, fn)
		if !s.sendsStructured(req) {
			res.StructuredContent = nil
		} else if res.StructuredContent != nil {
			// Encoded here, where a number that JSON cannot hold becomes null, and not by the SDK, which would send no
			// reply. The text says the same, so content that does not encode at all is left out.
			if data, err := structuredJSON(res.StructuredContent); err == nil {
				res.StructuredContent = data
			} else {
				res.StructuredContent = nil
			}
		}
		return res, nil
	}
}

// run runs one call of a tool, unless the session is ending.
func (s *Server) run(ctx context.Context, req *mcp.CallToolRequest, fn func(context.Context, *call) *mcp.CallToolResult) *mcp.CallToolResult {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return simpleError(&toolError{Code: "cancelled", Message: "the server is shutting down"})
	}
	s.calls.Add(1)
	s.mu.Unlock()
	defer s.calls.Done()
	// The SDK cancels a call that the client cancelled with context.Canceled, and every call with the read error
	// when stdin ends, or with the write error when the client stops reading. Those end the session. The call gets a
	// context of its own, which that cancellation reaches only once the session is marked as ending: what the call
	// does when it sees the cancellation, as the capture of its result, then already knows that no one will read it.
	callCtx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	defer cancel(nil)
	defer context.AfterFunc(ctx, func() {
		if !errors.Is(context.Cause(ctx), context.Canceled) {
			s.CancelCalls()
		}
		cancel(context.Cause(ctx))
	})()
	defer context.AfterFunc(s.stopCalls, func() { cancel(context.Canceled) })()
	return fn(callCtx, &call{req: req, args: req.Params.Arguments})
}

// sendsStructured tells whether the results for the client of req carry structured content. The tools declare no
// output schema, so the structured content is optional.
func (s *Server) sendsStructured(req *mcp.CallToolRequest) bool {
	switch s.cfg.StructuredContent {
	case StructuredAlways:
		return true
	case StructuredNever:
		return false
	}
	info := req.ClientInfo()
	return info == nil || !textClients[info.Name]
}

// decode reads the arguments strictly, so a misspelled field is named instead of ignored.
func (c *call) decode(out any) error {
	args := c.args
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage("{}")
	}
	return decodeStrict(args, out, "")
}

// decodeStrict reads an object of the arguments strictly. Its errors name the field by its path from the arguments,
// which path starts, such as wait, and say in JSON's terms what it takes. See checkJSON for null.
func decodeStrict(data []byte, out any, path string) error {
	if err := checkJSON(data, reflect.TypeOf(out), path, false); err != nil {
		return err
	}
	if name, ok := unknownMember(data, out); ok {
		if path == "" {
			return invalidf("unknown argument %q; the arguments are %s", name, strings.Join(jsonFields(out), ", "))
		}
		return invalidf("%s.%s is not a field of %s, which takes %s", path, name, path, strings.Join(jsonFields(out), ", "))
	}
	err := strictUnmarshal(data, out)
	if err == nil {
		return nil
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		field := strings.Trim(path+"."+typeErr.Field, ".")
		if field == "" {
			field = "the arguments"
		}
		return invalidf("%s must be %s, not %s", field, expectedJSON(typeErr.Type, field), givenJSON(typeErr.Value))
	}
	if path == "" {
		return invalidf("arguments: %v", err)
	}
	return invalidf("%s: %v", path, err)
}

// Examples of the arguments whose shape an agent most likely gets wrong, for example as a string with JSON in it.
var argumentShapes = map[string]string{
	"actions": `[{"action":"key","keys":["enter"]}]`,
	"wait":    `{"expect_ms":2000}`,
	"region":  `{"shot":"s4","x":0,"y":0,"width":100,"height":50}`,
	"command": `["foot","-T","scratch"]`,
}

// expectedJSON says which JSON value the field at path takes, with an example for the shapes that agents get wrong.
func expectedJSON(t reflect.Type, path string) string {
	if shape := argumentShapes[path]; shape != "" {
		return jsonType(t) + " such as " + shape
	}
	return jsonType(t)
}

var rawMessageType = reflect.TypeFor[json.RawMessage]()

// checkJSON checks that raw, the value at path, is the kind of JSON value that t takes, down to each element of an
// array, before encoding/json decodes it. The decoder leaves a value as it was for null, so a null coordinate would be
// read as 0, and a null element of an array as 0 or "". So null is refused for a number, an array element and a field
// tagged args:"required", while an optional field of another type given as null takes its default, as if it were left
// out. The decoder also names the array for an element of the wrong type, not the element. Values of type
// json.RawMessage are left to whoever decodes them, and whether a number is whole to the decoder.
func checkJSON(raw json.RawMessage, t reflect.Type, path string, required bool) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	raw = bytes.TrimSpace(raw)
	if t == rawMessageType || len(raw) == 0 {
		return nil
	}
	given := givenKind(raw)
	if given == "null" && !required && !isNumber(t) {
		return nil
	}
	if given == "null" || !takes(t, raw[0]) {
		name := path
		if name == "" {
			name = "the arguments"
		}
		return invalidf("%s must be %s, not %s", name, expectedJSON(t, path), given)
	}
	switch t.Kind() {
	case reflect.Slice:
		var elements []json.RawMessage
		if json.Unmarshal(raw, &elements) != nil {
			return nil
		}
		for i, element := range elements {
			if err := checkJSON(element, t.Elem(), fmt.Sprintf("%s[%d]", path, i), true); err != nil {
				return err
			}
		}
	case reflect.Struct:
		var members map[string]json.RawMessage
		if json.Unmarshal(raw, &members) != nil {
			return nil
		}
		// In the order of the fields, so that the first of several is named. encoding/json also takes a member whose
		// name differs from the field's only in case.
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			for member, value := range members {
				if !strings.EqualFold(member, name) {
					continue
				}
				if err := checkJSON(value, f.Type, strings.TrimPrefix(path+"."+name, "."), f.Tag.Get("args") == "required"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// takes says whether a JSON value that starts with first can be decoded into t.
func takes(t reflect.Type, first byte) bool {
	switch {
	case t.Kind() == reflect.Struct || t.Kind() == reflect.Map:
		return first == '{'
	case t.Kind() == reflect.Slice || t.Kind() == reflect.Array:
		return first == '['
	case t.Kind() == reflect.String:
		return first == '"'
	case t.Kind() == reflect.Bool:
		return first == 't' || first == 'f'
	case isNumber(t):
		return first == '-' || first >= '0' && first <= '9'
	}
	return true
}

// givenKind words the kind of a JSON value, as jsonType does for a Go type.
func givenKind(raw json.RawMessage) string {
	switch raw[0] {
	case '{':
		return "an object"
	case '[':
		return "an array"
	case '"':
		return "a string"
	case 't', 'f':
		return "true or false"
	case 'n':
		return "null"
	}
	return "a number"
}

func isNumber(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

// jsonType says which JSON value a Go type takes.
func jsonType(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return "an object"
	case reflect.Slice, reflect.Array:
		return "an array"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "an integer"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	}
	return "another value"
}

// givenJSON words the Value of a json.UnmarshalTypeError, such as "string" or "number 1.5".
func givenJSON(value string) string {
	switch value {
	case "string", "number":
		return "a " + value
	case "array", "object":
		return "an " + value
	case "bool":
		return "true or false"
	}
	return strings.TrimPrefix(value, "number ")
}

// jsonFields lists the JSON names of a struct's fields.
func jsonFields(out any) []string {
	t := reflect.TypeOf(out)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var names []string
	for i := range t.NumField() {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}

// unknownMember returns the first member of a JSON object, in its order, that names none of the fields of the struct
// that out points to. Like encoding/json, it matches a name to a field also when they differ only in case. False for a
// value that is no object, which the decoder reports.
func unknownMember(data []byte, out any) (string, bool) {
	fields := jsonFields(out)
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return "", false
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return "", false
		}
		name, _ := t.(string)
		if !slices.ContainsFunc(fields, func(f string) bool { return strings.EqualFold(f, name) }) {
			return name, true
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return "", false
		}
	}
	return "", false
}

func strictUnmarshal(data []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}

// progress sends a progress notification about once a second while a call runs, if the client asked for them.
type progress struct {
	mu    sync.Mutex
	phase string
	stop  func()
}

func (c *call) startProgress(ctx context.Context, total time.Duration) *progress {
	p := &progress{stop: func() {}}
	if c.req == nil || c.req.Session == nil || c.req.Params.GetProgressToken() == nil {
		return p
	}
	token := c.req.Params.GetProgressToken()
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	p.stop = func() {
		cancel()
		<-done
	}
	start := time.Now()
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.mu.Lock()
				phase := p.phase
				p.mu.Unlock()
				c.req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
					ProgressToken: token,
					Progress:      float64(time.Since(start).Milliseconds()),
					Total:         float64(total.Milliseconds()),
					Message:       phase,
				})
			}
		}
	}()
	return p
}

func (p *progress) set(phase string) {
	p.mu.Lock()
	p.phase = phase
	p.mu.Unlock()
}

var (
	addressPattern   = regexp.MustCompile(`^0x[0-9a-fA-F]{1,16}$`)
	workspacePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// canonicalWindow checks a window argument and returns it as Hyprland writes addresses, in lower case without leading
// zeros, since Hyprland and the plugin compare addresses as strings.
func canonicalWindow(window string) (string, error) {
	if window == "" {
		return "", invalidf("window is missing; pass an address from windows, such as 0x55d1c0a3e4b0")
	}
	if !addressPattern.MatchString(window) {
		return "", invalidf("window must be an address such as 0x55d1c0a3e4b0, not %q", window)
	}
	address, err := strconv.ParseUint(window[2:], 16, 64)
	if err != nil {
		return "", invalidf("window must be an address such as 0x55d1c0a3e4b0, not %q", window)
	}
	return fmt.Sprintf("0x%x", address), nil
}

// checkPlugin makes sure that the plugin is loaded and speaks this server's interface.
func (s *Server) checkPlugin(ctx context.Context) error {
	_, err := s.hypr.CheckVersion(ctx)
	var ve *hypr.VersionError
	if errors.As(err, &ve) {
		return &toolError{Code: "plugin_version", Message: ve.Message, Hint: hintPluginUser}
	}
	return err
}

// openState returns the window's state with its socket open, so its commits are counted. Given the stable_id of the
// window a call is about, it fails with window_gone once that window has closed and another one has its address,
// without opening a socket on the other one.
func (s *Server) openState(ctx context.Context, window, stableID string) (hypr.State, error) {
	st, err := s.hypr.State(ctx, window)
	if err != nil {
		return st, err
	}
	if stableID != "" && st.StableID != stableID {
		return st, replacedError(window)
	}
	if st.Socket == nil || st.Commits == nil {
		if _, err := s.hypr.EisOpen(ctx, window); err != nil {
			return st, err
		}
		if st, err = s.hypr.State(ctx, window); err != nil {
			return st, err
		}
		if stableID != "" && st.StableID != stableID {
			return st, replacedError(window)
		}
		if st.Commits == nil {
			return st, &toolError{Code: "internal", Message: "the plugin reports no commit counter after opening the socket"}
		}
	}
	return st, nil
}

// replacedError reports a window whose address now belongs to another window.
func replacedError(window string) *toolError {
	return &toolError{Code: "window_gone", Message: fmt.Sprintf("window %s closed, and another window has its address now", window), Hint: hintWindows}
}

// shownWindow returns the first of the shots that is of the address, whether this server still has it or dropped it
// because its window closed, and the stable_id of the window it shows, or "" for none.
func (s *Server) shownWindow(window string, shotIDs ...string) (id, stableID string) {
	for _, id := range shotIDs {
		if stableID := s.shots.stableIDOf(id, window); id != "" && stableID != "" {
			return id, stableID
		}
	}
	return "", ""
}

// goneSinceShot reports a window that a shot of it showed, which openState found closed, or replaced by the window
// whose state st is, which it names when a listing of the windows has it.
func goneSinceShot(err error, window, shotID, stableID string, st hypr.State, windows []hypr.Window) error {
	if te := asToolError(err); shotID == "" || te.Code != "window_gone" {
		return err
	}
	message := fmt.Sprintf("window %s that %s shows closed", window, shotID)
	if w := findWindow(windows, window); w != nil && w.StableID != stableID && w.StableID == st.StableID {
		message += fmt.Sprintf("; another window, %s %q, has its address now", w.Class, w.Title)
	} else if st.StableID != "" && st.StableID != stableID {
		message += ", and another window has its address now"
	}
	return &toolError{Code: "window_gone", Message: message, Hint: hintWindows}
}

var unsafePathChars = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func (s *Server) lockPath(stableID string) lockFile {
	return lockFile{s.stateDir, "window-" + unsafePathChars.ReplaceAllString(stableID, "_") + ".lock"}
}

// sendLockPath is the lock that input to a window takes while it is sent, shared by the windows that input to one of
// them can disturb: those of one Wayland connection, which has one keyboard and pointer focus and one set of modifiers
// that the plugin lends to each frame of a target, and all windows of Hyprland's XWayland, whose X server has one focus.
// A connection belongs to one process, so the windows of one pid share the lock, also when the process has several
// connections. A window whose pid Hyprland does not tell shares the lock of the other such windows. Input to windows of
// different processes runs at the same time.
func (s *Server) sendLockPath(pid int, xwayland bool) lockFile {
	switch {
	case xwayland:
		return lockFile{s.stateDir, "send-xwayland.lock"}
	case pid > 0:
		return lockFile{s.stateDir, fmt.Sprintf("send-pid-%d.lock", pid)}
	}
	return lockFile{s.stateDir, "send-unknown.lock"}
}

// clipboardLockPath is the lock that a batch with a paste takes while it is sent: the plugin holds one agent clipboard,
// so pastes into any windows take turns.
func (s *Server) clipboardLockPath() lockFile {
	return lockFile{s.stateDir, "clipboard.lock"}
}

// windowArgs are the arguments of the tools that take only a window.
type windowArgs struct {
	Window string `json:"window" args:"required"`
}

// windowArg decodes the window of a tool that takes only a window, in its canonical form.
func (c *call) windowArg() (string, error) {
	var args windowArgs
	if err := c.decode(&args); err != nil {
		return "", err
	}
	return canonicalWindow(args.Window)
}

// ptr returns a pointer to a copy of v.
func ptr[T any](v T) *T {
	return &v
}

// deref returns the string s points to, or "" for nil.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
