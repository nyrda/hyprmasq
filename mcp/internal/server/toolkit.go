package server

import (
	"bytes"
	"context"
	"iter"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// Parts of the names of files that only a browser engine maps, in lower case: Chromium, also as Electron, CEF or Qt
// WebEngine, maps its .pak resources and ICU's data, Firefox and Thunderbird libxul, and WebKitGTK its own libraries.
// LibreOffice runs a loop of its own on top of the toolkit, whose libraries it loads as plugins.
var ownLoopFiles = []string{".pak", "icudtl.dat", "libcef", "chromium", "webengine", "libxul", "webkit", "javascriptcore", "libvcl", "libmergedlo"}

// The libraries of the toolkits that handle a click and the keys after it in the order they come, on one thread, and
// move the keyboard focus while they handle the click.
var toolkitFiles = []string{"libgtk-4.so", "libqt5gui.so", "libqt6gui.so"}

// keysInOrder tells from the contents of an app's /proc/<pid>/maps whether keys sent right after a click reach what the
// click focused: the app runs on a toolkit of toolkitFiles and has loaded no browser engine. Browsers load GTK or Qt
// too, for their dialogs, and hand input on to another process, so an engine counts more than a toolkit. An app of
// another kind, or that links its toolkit statically, counts as one that does not.
func keysInOrder(maps []byte) bool {
	toolkit := false
	for name := range mappedFiles(maps) {
		for _, own := range ownLoopFiles {
			if strings.Contains(name, own) {
				return false
			}
		}
		for _, lib := range toolkitFiles {
			toolkit = toolkit || strings.HasPrefix(name, lib)
		}
	}
	return toolkit
}

// mappedFiles is the names of the files in the contents of a /proc/<pid>/maps, in lower case and without their
// directories, one for each mapping.
func mappedFiles(maps []byte) iter.Seq[string] {
	return func(yield func(string) bool) {
		for line := range bytes.Lines(maps) {
			if slash := bytes.IndexByte(line, '/'); slash >= 0 && !yield(strings.ToLower(path.Base(strings.TrimSpace(string(line[slash:]))))) {
				return
			}
		}
	}
}

// takesKeysInOrder reads now whether the window's app is one of keysInOrder. Apps load an engine when they first show
// a page, so the answer holds for the moment only. An app whose maps cannot be read is not one, nor is an X11 window,
// whose keys and clicks take their way through the X server's focus.
func (s *Server) takesKeysInOrder(pid int, xwayland bool) bool {
	if xwayland || pid <= 0 {
		return false
	}
	maps, err := s.cfg.Maps(pid)
	return err == nil && keysInOrder(maps)
}

// keysSooner lets the keys after a click go as soon as the window has answered it, when the app takes them in order:
// the syncs lose their least time, which goes to settleMs instead. It returns the steps as they are for other apps.
func (s *Server) keysSooner(pid int, st hypr.State, steps []inputStep) []inputStep {
	settles := func(step inputStep) bool { return step.Argv[0] == "sync" && step.Argv[1] != "0" }
	if !slices.ContainsFunc(steps, settles) || !s.takesKeysInOrder(pid, st.XWayland) {
		return steps
	}
	out := make([]inputStep, len(steps))
	for i, step := range steps {
		if settles(step) {
			step.settleMs, _ = strconv.Atoi(step.Argv[1])
			step.Argv = []string{"sync", "0", step.Argv[2]}
		}
		out[i] = step
	}
	return out
}

// settleKeys holds back the keys after a click that keysSooner let go, until settleMs after the sync began at since,
// when the app has loaded a browser engine meanwhile, as the click itself may have made it do.
func (s *Server) settleKeys(ctx context.Context, pid int, st hypr.State, step inputStep, since time.Time) {
	left := time.Duration(step.settleMs)*time.Millisecond - time.Since(since)
	if step.settleMs == 0 || left <= 0 || s.takesKeysInOrder(pid, st.XWayland) {
		return
	}
	select {
	case <-time.After(left):
	case <-ctx.Done():
	}
}

// pressCheckMs is how long after the motion to a click's point the window's popups are read again, right before the press.
// The sender leaves 50 ms there. With the 10 more, an app that opens a menu 100 ms after the click before, from a timer
// of that common length, has opened it by then.
const pressCheckMs = 60

// checkPresses puts a sync between the motion and the press of each click that comes after a sync, for an app whose
// wait at that sync can end while it still draws, see answeredEarly: the press would otherwise close a menu that opens
// after that wait.
func checkPresses(steps []inputStep) []inputStep {
	var out []inputStep
	for i, step := range steps {
		if i > 1 && step.Argv[0] == "click" && steps[i-1].Argv[0] == "move" && steps[i-2].Argv[0] == "sync" {
			out = append(out, inputStep{Batch: step.Batch, Argv: []string{"sync", "0", strconv.Itoa(answerMaxMs)}, checksPress: true})
		}
		out = append(out, step)
	}
	return out
}
