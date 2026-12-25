package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// Long text is typed in blocks at 1 ms a key, in place of 15, into apps that are known to take it. Before the first block,
// after keys at 15 ms, the sender asks whether the app is one and has handled all keys so far, and after each block
// whether it has handled that. It goes on at once only when this server can prove it. Otherwise the keys take 15 ms, some
// more follow at that pace, and the sender asks as before a first block again: see typeFast in tools/hyprmasq-input.c.
//
// No one signal proves it. A commit shows that the app took a key, but not which one: a page draws the first key of a
// block and is busy with the rest for as long as they take, and GTK 3 draws nothing while it has keys left. The
// client's socket is empty as soon as the app has read the keys into a queue of its own, and one ping is answered then
// too. So the proof is made of these:
//   - The app's event loop has answered a chain of pings, one for each event, see SChangeOptions::answers in the plugin.
//     GTK and Qt have then handled the keys, and a browser has passed them on to the process of its page.
//   - Its threads are idle, which those of an app that puts keys in another queue of its own, or of a page that is still
//     busy with them, are not.
//   - A browser's window has drawn since the block began, and its pages run in the processes that they did before.
//
// The time comes from the pace itself: an app that takes 5 ms for a key proves a block after 5 ms a key.

// fastTextMin is the least run of characters without a line break or tab that the sender types in blocks, FAST_MIN in
// tools/hyprmasq-input.c. A shorter one would save less than half a second, and names, addresses and search terms are
// shorter, whose fields suggest and check something at every key.
const fastTextMin = 64

const (
	// answersSpare is how many pings are sent beyond one for each event: for the first answer, which may come before
	// any event was handled, for answers to pings of Hyprland's own, and for the rounds that Qt 5 takes to read.
	answersSpare = 5
	// idleSample is how long the threads of an app are watched, and idleShare the part of it that one of them may run or
	// wait for a processor and still count as idle: a blinking caret or a spinner takes less, and one that has keys to
	// handle takes all of it.
	idleSample = 10 * time.Millisecond
	idleShare  = 0.4
	// pageSamples is how many samples in a row a page has to be idle for, so that a key on its way from the browser's
	// process to the page's, or a frame that the page waits for, falls into one of them.
	pageSamples = 2
)

// textApp is an app that takes fast text.
type textApp struct {
	pid     int
	browser bool
	// The processes of a browser's pages, in ascending order.
	pages []int
}

// Parts of the names of mapped files, in lower case, that tell a browser apart from an app that runs its pages in
// another way, which stays at the usual pace.
var browserFiles = []string{".pak", "icudtl.dat", "libxul"}

// Apps of these stay at the usual pace. Terminals: the programs in them take fast keys for a paste, and Codex, for one,
// then folds a long text into a placeholder and takes Enter for a line break. Engines and loops of their own on top of
// a toolkit, which handle keys on another thread or in another process, and LibreOffice on others than GTK 3, on which
// alone it was tried. Input methods that answer each key over D-Bus,
// where fast keys can overtake each other.
var usualPaceFiles = []string{"libvte", "konsole", "qtermwidget", "libghostty",
	"libcef", "webengine", "webkit", "javascriptcore", "libflutter",
	"libvclplug_qt", "libvclplug_kf", "libvclplug_gtk4",
	"libibus", "im-ibus", "fcitx", "im-xim", "libuim", "im-uim", "hime", "gcin", "kime", "nimf", "scim", "maliit"}

// The toolkits whose event loop takes keys in order and answers pings in between, see SChangeOptions::answers.
var fastToolkitFiles = []string{"libgtk-3.so", "libgtk-4.so", "libqt5gui.so", "libqt6gui.so"}

// textKind tells from the contents of an app's /proc/<pid>/maps whether it takes fast text, and whether as a browser.
func textKind(maps []byte) (ok, browser bool) {
	toolkit := false
	for name := range mappedFiles(maps) {
		contains := func(part string) bool { return strings.Contains(name, part) }
		if slices.ContainsFunc(usualPaceFiles, contains) {
			return false, false
		}
		browser = browser || slices.ContainsFunc(browserFiles, contains)
		toolkit = toolkit || slices.ContainsFunc(fastToolkitFiles, func(lib string) bool { return strings.HasPrefix(name, lib) })
	}
	return browser || toolkit, browser
}

// hasFastText tells whether the steps type a run of characters that is long enough.
func hasFastText(steps []inputStep) bool {
	for _, step := range steps {
		if step.Argv[0] != "text" {
			continue
		}
		run := 0
		for _, c := range step.Argv[1] {
			if run++; c < 0x20 || c == 0x7f {
				run = 0
			}
			if run >= fastTextMin {
				return true
			}
		}
	}
	return false
}

// takesFastText tells whether long text may go fast into the window at all: not into one whose connection has the user's
// focus, where every key can bring a change of the focus with it, and keys of theirs come between, nor into an X11
// window, whose app answers no pings.
func takesFastText(pid int, st hypr.State) bool {
	return pid > 0 && !st.XWayland && !st.Capabilities.Shared && st.Capabilities.Answers && st.Commits != nil
}

// fastTextApp finds what has to be watched while long text goes into the app, or nil when it is none that takes fast
// text, or this cannot be told.
func (s *Server) fastTextApp(pid int) *textApp {
	maps, err := s.cfg.Maps(pid)
	if err != nil {
		return nil
	}
	ok, browser := textKind(maps)
	if !ok {
		return nil
	}
	app := &textApp{pid: pid, browser: browser}
	processes, err := s.descendants(pid)
	if err != nil {
		return nil
	}
	for _, p := range processes {
		// A terminal within the app, as in an editor: the text may be for it.
		if s.mayHaveTerminal(p) {
			return nil
		}
		if browser && isPage(s.arguments(p)) {
			app.pages = append(app.pages, p)
		}
	}
	// The pages of a browser in a sandbox may have another parent.
	if browser && len(app.pages) == 0 {
		return nil
	}
	slices.Sort(app.pages)
	return app
}

// samePages tells whether the pages of a browser still run in the processes that app knows.
func (s *Server) samePages(app *textApp) bool {
	processes, err := s.descendants(app.pid)
	if err != nil {
		return false
	}
	var pages []int
	for _, p := range processes {
		if isPage(s.arguments(p)) {
			pages = append(pages, p)
		}
	}
	slices.Sort(pages)
	return slices.Equal(pages, app.pages)
}

func (s *Server) proc(pid int, file string) string {
	return filepath.Join(s.cfg.Proc, strconv.Itoa(pid), file)
}

// procStat reads the state and the parent of a process or a thread from its stat file.
func procStat(file string) (state byte, parent int, err error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, 0, err
	}
	// The name before them is in parentheses and can hold any character.
	fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
	if len(fields) < 2 {
		return 0, 0, fmt.Errorf("%s has no state", file)
	}
	parent, err = strconv.Atoi(fields[1])
	return fields[0][0], parent, err
}

// descendants is the process and those that it started, directly or not. It fails when it cannot tell whether it has
// them all.
func (s *Server) descendants(pid int) ([]int, error) {
	children := map[int][]int{}
	entries, err := os.ReadDir(s.cfg.Proc)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		p, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		_, parent, err := procStat(s.proc(p, "stat"))
		if vanished(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		children[parent] = append(children[parent], p)
	}
	all := []int{pid}
	for i := 0; i < len(all); i++ {
		all = append(all, children[all[i]]...)
	}
	return all, nil
}

// vanished tells that a file of a process is gone because the process, the thread or the descriptor has ended.
func vanished(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

// mayHaveTerminal tells whether the process holds the controlling side of a terminal, as a terminal emulator does for the
// programs in it, or whether this cannot be told. A browser's processes in its sandbox let nobody read their files, and
// cannot open a terminal there.
func (s *Server) mayHaveTerminal(pid int) bool {
	unknown := func(err error) bool { return !vanished(err) && !sandboxed(s.arguments(pid)) }
	dir := s.proc(pid, "fd")
	fds, err := os.ReadDir(dir)
	if err != nil {
		return unknown(err)
	}
	for _, fd := range fds {
		target, err := os.Readlink(filepath.Join(dir, fd.Name()))
		if err != nil && unknown(err) || err == nil && path.Base(target) == "ptmx" {
			return true
		}
	}
	return false
}

// arguments is the command line of a process, or nothing. Chromium's processes part theirs by spaces.
func (s *Server) arguments(pid int) []string {
	data, err := os.ReadFile(s.proc(pid, "cmdline"))
	if err != nil {
		return nil
	}
	return strings.Fields(strings.ReplaceAll(string(data), "\x00", " "))
}

// isPage tells from its arguments whether a process of a browser runs pages: a renderer of Chromium, or a content process
// of Firefox, whose last argument is its kind.
func isPage(args []string) bool {
	return slices.Contains(args, "--type=renderer") || (slices.Contains(args, "-contentproc") && args[len(args)-1] == "tab")
}

// sandboxed tells from its arguments whether a process of a browser runs in its sandbox, or is the helper that starts
// it, which runs as root. Chromium's utility processes say whether they do: the one that runs an editor's terminals does
// not.
func sandboxed(args []string) bool {
	if len(args) == 0 {
		return false
	}
	helper := path.Base(args[0]) == "chrome-sandbox" || path.Base(args[0]) == "chrome_sandbox"
	utility := slices.Contains(args, "--type=utility") &&
		slices.ContainsFunc(args, func(a string) bool {
			return strings.HasPrefix(a, "--service-sandbox-type=") && a != "--service-sandbox-type=none"
		})
	return helper || utility || slices.Contains(args, "-contentproc") || slices.ContainsFunc(args, func(a string) bool {
		return a == "--type=zygote" || a == "--type=renderer" || a == "--type=gpu-process"
	})
}

// threads is the threads to watch: all of an app on a toolkit, and the main ones of a browser's own process and its
// pages, which handle the keys there.
func (s *Server) threads(app *textApp) ([]string, error) {
	if app.browser {
		var dirs []string
		for _, pid := range append([]int{app.pid}, app.pages...) {
			dirs = append(dirs, s.proc(pid, ""))
		}
		return dirs, nil
	}
	dir := s.proc(app.pid, "task")
	entries, err := os.ReadDir(dir)
	var dirs []string
	for _, entry := range entries {
		dirs = append(dirs, filepath.Join(dir, entry.Name()))
	}
	return dirs, err
}

var (
	errBusy    = errors.New("the thread is busy")
	errUnknown = errors.New("the kernel does not tell how long threads run")
)

// busyTime is how long a thread has run and waited for a processor so far. It fails with errBusy for one that does either
// now, or that is stopped or waits for a disk.
func busyTime(dir string) (time.Duration, error) {
	state, _, err := procStat(filepath.Join(dir, "stat"))
	if err != nil {
		return 0, err
	}
	if state != 'S' && state != 'I' {
		return 0, errBusy
	}
	data, err := os.ReadFile(filepath.Join(dir, "schedstat"))
	if vanished(err) {
		// A kernel without CONFIG_SCHED_INFO has no such file for a thread that runs on.
		if _, _, gone := procStat(filepath.Join(dir, "stat")); gone == nil {
			return 0, errUnknown
		}
	}
	if err != nil {
		return 0, err
	}
	var ran, waited int64
	if _, err := fmt.Sscan(string(data), &ran, &waited); err != nil {
		return 0, err
	}
	return time.Duration(ran + waited), nil
}

// idle watches the app's threads for idleSample and tells whether none of them had much to do. A thread that has ended
// has nothing left to do, unless it was a page's or the last one.
func (s *Server) idle(ctx context.Context, app *textApp) bool {
	ended := func(err error) bool { return !app.browser && vanished(err) }
	dirs, err := s.threads(app)
	start, before := time.Now(), make([]time.Duration, len(dirs))
	idle := err == nil
	for i, dir := range dirs {
		if before[i], err = busyTime(dir); err != nil && !ended(err) {
			idle = false
		}
	}
	select {
	case <-time.After(idleSample):
	case <-ctx.Done():
		return false
	}
	alive := false
	for i := 0; idle && i < len(dirs); i++ {
		after, err := busyTime(dirs[i])
		alive = alive || err == nil
		idle = ended(err) || (err == nil && float64(after-before[i]) <= idleShare*float64(time.Since(start)))
	}
	return idle && alive
}

// textQuestion is what the sender asks about long text: the key events that the app may not have handled yet, how long it
// waits for the answer, and whether a first block is to follow.
type textQuestion struct {
	Events   int  `json:"events"`
	WithinMs int  `json:"withinMs"`
	Start    bool `json:"start"`
}

// fastText answers the sender's questions while a batch types long text into a window.
type fastText struct {
	server           *Server
	window, stableID string
	pid              int
	// The app since the last yes to a question before a first block, or nil after a no, and the window's commit counter
	// at the last yes.
	app  *textApp
	base int64
}

// answer tells whether the app has handled all keys so far, and before a first block also whether it takes fast text now:
// what a batch did before may have loaded a page, opened a terminal in an editor or brought an input method, and the
// commits of all that prove nothing for the blocks that follow. After a no, only such a question can get a yes.
func (f *fastText) answer(ctx context.Context, q textQuestion) bool {
	ctx, done := context.WithTimeout(ctx, time.Duration(q.WithinMs)*time.Millisecond)
	defer done()
	app := f.app
	f.app = nil
	if q.Start {
		if st, ok := f.state(ctx); ok {
			f.base = *st.Commits
			app = f.server.fastTextApp(f.pid)
		} else {
			app = nil
		}
	}
	if app == nil || !f.handled(ctx, app, q) {
		return false
	}
	// What the app has handled meanwhile may have changed it too: the answer holds for the app as it is now.
	if q.Start {
		now := f.server.fastTextApp(f.pid)
		if now == nil || !slices.Equal(now.pages, app.pages) {
			return false
		}
	}
	f.app = app
	return true
}

// state reads the window's state, and tells whether fast text may go on into it.
func (f *fastText) state(ctx context.Context) (hypr.State, bool) {
	st, err := f.server.hypr.State(ctx, f.window)
	return st, err == nil && st.StableID == f.stableID && takesFastText(f.pid, st)
}

// handled tells once the app has handled the events, or that it has not before ctx ends.
func (f *fastText) handled(ctx context.Context, app *textApp, q textQuestion) bool {
	s := f.server
	if ctx.Err() != nil {
		return false
	}
	deadline, _ := ctx.Deadline()
	reply, err := s.wait(ctx, f.window, hypr.WaitArgs{Since: f.base, Answers: q.Events + answersSpare, DeadlineMs: int(max(1, time.Until(deadline).Milliseconds())), ID: s.waitID()})
	if err != nil || reply.Ended != "answered" {
		return false
	}
	samples := 1
	if app.browser {
		samples = pageSamples
	}
	for idle := 0; ctx.Err() == nil; {
		if idle++; !s.idle(ctx, app) {
			idle = 0
		}
		if idle < samples {
			continue
		}
		if app.browser && !s.samePages(app) {
			return false
		}
		st, ok := f.state(ctx)
		if !ok {
			return false
		}
		if q.Start || !app.browser || *st.Commits > f.base {
			f.base = *st.Commits
			return true
		}
	}
	return false
}
