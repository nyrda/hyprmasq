package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

const (
	launchPoll = 100 * time.Millisecond
	// A new window settles once it has not drawn for this long.
	launchQuietMs   = 300
	launchSettleMax = 5 * time.Second
	// How long launch waits for a window once its command has exited with success, since a running instance that the
	// command handed over to opens its window by itself. After the command's exit, the windows of Firefox, Chromium, foot
	// and GNOME Text Editor mapped within 84 ms, and within 509 ms with two busy loops per core (2026-12-25). All of
	// these commands exited with 0, so launch does not wait after a failure.
	launchLinger = time.Second
	// How long launch waits for another window while a splash screen is open. After it, LibreOffice's window mapped
	// within 3.3 s, and within 5.9 s at a first start in a VM without a GPU, and GIMP's on X11 within 6.9 s, but not
	// within 13 s in that VM (2026-12-25). It is also what an app costs that has nothing but a splash screen.
	launchSplash = 10 * time.Second
	// How long launch waits for another window once one has closed. The next one mapped within 1.2 s then, also at those
	// starts and with a busy loop per core. It is also what an app costs that keeps running without a window.
	launchNext = 5 * time.Second
)

type launchArgs struct {
	Command   []string `json:"command" args:"required"`
	Workspace *string  `json:"workspace"`
	TimeoutMs *int     `json:"timeout_ms"`
}

// shellQuote quotes one argument for /bin/sh, which Hyprland runs the command with.
func shellQuote(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// launchLine is the shell command line that the plugin runs, as hyprmasq-launch does: the command executed by the
// shell, so the launched process is the one the plugin started.
func launchLine(command []string) string {
	line := "exec"
	for _, arg := range command {
		line += " " + shellQuote(arg)
	}
	return line
}

type launchedOut struct {
	Window    string `json:"window"`
	StableID  string `json:"stable_id"`
	Class     string `json:"class"`
	Title     string `json:"title"`
	PID       int    `json:"pid"`
	Workspace string `json:"workspace"`
}

// launchTool runs the launch tool.
func (s *Server) launchTool(ctx context.Context, c *call) *mcp.CallToolResult {
	var args launchArgs
	if err := c.decode(&args); err != nil {
		return simpleError(err)
	}
	if len(args.Command) == 0 || args.Command[0] == "" {
		return simpleError(invalidf("command must name a program, such as [\"foot\", \"-T\", \"scratch\"]"))
	}
	for i, arg := range args.Command {
		if strings.ContainsRune(arg, 0) {
			return simpleError(invalidf("command[%d] contains a NUL character", i))
		}
	}
	workspace := "hyprmasq"
	if args.Workspace != nil {
		workspace = *args.Workspace
	}
	if !workspacePattern.MatchString(workspace) {
		return simpleError(invalidf("workspace may only contain letters, digits, '_', '.' and '-', not %q", workspace))
	}
	timeoutMs, err := intArg(args.TimeoutMs, 30000, 1000, 300000, "timeout_ms")
	if err != nil {
		return simpleError(err)
	}
	token := randomHex(8)
	line := launchLine(args.Command)
	if request := "j/hyprmasq " + hypr.LaunchRequest(workspace, token, line); len(request) > hypr.MaxRequest {
		return simpleError(invalidf("command is too long: %d bytes as a request to the plugin, at most %d", len(request), hypr.MaxRequest))
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond
	p := c.startProgress(ctx, timeout)
	defer p.stop()
	ctx, cancel := context.WithTimeout(ctx, timeout+launchSettleMax+captureReserve)
	defer cancel()
	start := time.Now()

	if err := s.checkPlugin(ctx); err != nil {
		return simpleError(err)
	}
	before, err := s.listWindows(ctx)
	if err != nil {
		return simpleError(err)
	}
	s.mu.Lock()
	s.tokens[token] = 0
	s.mu.Unlock()
	pid, err := s.hypr.Launch(ctx, workspace, token, line)
	s.mu.Lock()
	var refused *hypr.Error
	var unsent *hypr.ConnectError
	switch {
	case err == nil && pid > 0:
		s.tokens[token] = pid
	// The plugin started nothing, or never got the request. A request that failed otherwise may have started the
	// command, whose windows keep the token.
	case errors.As(err, &refused) || errors.Is(err, hypr.ErrPluginMissing) || errors.As(err, &unsent):
		delete(s.tokens, token)
	}
	s.mu.Unlock()
	if err != nil {
		return simpleError(err)
	}

	look := &launchLook{before: before, token: token, until: start.Add(timeout), splashes: map[string]bool{}}
	var window hypr.Window
	var after []hypr.Window
	var st hypr.State
	var reply hypr.WaitReply
	for {
		p.set("waiting for the app's window")
		window, after, err = s.findLaunched(ctx, look)
		if err != nil {
			var ended *launchEnded
			switch {
			case look.closed != nil && (errors.As(err, &ended) || errors.Is(err, context.DeadlineExceeded)):
				return simpleError(s.launchClosedError(ctx, args.Command[0], look, ended))
			case errors.As(err, &ended):
				return simpleError(s.launchEndedError(ctx, args.Command[0], ended, before))
			case errors.Is(err, context.DeadlineExceeded):
				return simpleError(&toolError{Code: "deadline", Message: fmt.Sprintf("no window of %s appeared within %d ms", args.Command[0], timeoutMs),
					Hint: "The command may still be starting, or it handed the request to an instance that is already running, which opens the window elsewhere. Call windows, or launch with an option for a separate instance."})
			}
			return simpleError(err)
		}

		p.set("waiting for the window to settle")
		if st, err = s.openState(ctx, window.Address, window.StableID); err == nil {
			settle := min(launchSettleMax, max(time.Until(look.until), time.Second))
			reply, err = s.wait(ctx, window.Address, hypr.WaitArgs{Since: *st.Commits, QuietMs: launchQuietMs, DeadlineMs: int(settle.Milliseconds()),
				ID: s.waitID()})
		}
		if err != nil && asToolError(err).Code != "window_gone" {
			return simpleError(err)
		}
		if err == nil && reply.Ended != "window_closed" {
			break
		}
		// The window may have been a splash screen, which the app's window follows: Wayland has no type for one.
		look.close(window)
	}
	wait := waitResult(reply)
	// A cancelled wait ends early, so the window has not settled.
	if reply.Ended == "cancelled" || ctx.Err() != nil || s.stopping() {
		return simpleError(&toolError{Code: "cancelled", Message: fmt.Sprintf("the call was cancelled while window %s of %s settled", window.Address, args.Command[0])})
	}

	p.set("capturing")
	capCtx, capCancel := context.WithTimeout(context.WithoutCancel(ctx), launchSettleMax)
	defer capCancel()
	firstView := s.shots.lastOf(window.Address, st.StableID) == nil
	sh, png, err := s.capture(capCtx, window.Address, st.StableID, nil)
	if err != nil {
		return simpleError(err)
	}
	if latest, err := s.listWindows(capCtx); err == nil {
		after = latest
	}
	others := []newWindowOut{}
	for _, w := range s.newWindows(capCtx, before, after, window.Address, window.PID, token) {
		if w.Window != window.Address && !look.splashes[w.Window+"/"+w.StableID] {
			others = append(others, w)
		}
	}

	s.shots.returned(sh)
	out := &launchOut{
		Window: launchedOut{Window: window.Address, StableID: window.StableID, Class: window.Class, Title: window.Title, PID: window.PID, Workspace: window.Workspace.Name},
		Wait:   wait, Shot: shotInfo(sh), NewWindows: others,
	}
	settled := fmt.Sprintf("settled after %d ms", reply.ElapsedMs)
	switch {
	case reply.Ended == "quiet":
	case wait.Resizing:
		settled = fmt.Sprintf("still resizing after %d ms", reply.ElapsedMs)
	case reply.RedrawObserved:
		settled = fmt.Sprintf("still drawing after %d ms", reply.ElapsedMs)
	default:
		// Input from elsewhere kept the quiet phase from ending.
		settled = fmt.Sprintf("not settled after %d ms, no redraw", reply.ElapsedMs)
	}
	parts := []string{
		fmt.Sprintf("launched %s %s %q", window.Address, window.Class, window.Title),
		fmt.Sprintf("pid %d", window.PID),
		"workspace " + window.Workspace.Name,
		settled,
		shotText(out.Shot),
	}
	if text := newWindowsText(others); text != "" {
		parts = append(parts, "also "+text)
	}
	out.Summary = strings.Join(parts, " · ")
	out.Hint = joinHints(frameHints(out.Shot), resizedHint(window, before, after))
	if look.splashes[windowKey(window)] {
		out.Hint = joinHints("The app calls this window a splash screen, and has opened no other so far: a later one is in windows, which takes wait_ms.", out.Hint)
	}
	if wait.Ended == "quiet" && len(others) == 0 {
		out.Hint = joinHints(out.Hint, firstViewHintFor(sh, firstView))
	}
	return newResult(out, out.resultText, oneImage(png), "")
}

// resizedHint names the windows on a launched window's workspace whose size changed since before the launch, such as
// tiled windows that make room for it.
func resizedHint(launched hypr.Window, before, after []hypr.Window) string {
	sizes := map[string][]int{}
	for _, w := range before {
		sizes[windowKey(w)] = w.Size
	}
	var resized []string
	for _, w := range after {
		size, ok := sizes[windowKey(w)]
		if ok && w.Workspace.ID == launched.Workspace.ID && !slices.Equal(size, w.Size) {
			resized = append(resized, w.Address)
		}
	}
	if len(resized) == 0 {
		return ""
	}
	return fmt.Sprintf("The new window resized the windows on its workspace (%s), so their earlier shots are stale: take a new screenshot before clicking in one.",
		strings.Join(resized, ", "))
}

type launchOut struct {
	resultText
	Window     launchedOut    `json:"window"`
	Wait       *waitOut       `json:"wait"`
	Shot       *shotOut       `json:"shot"`
	NewWindows []newWindowOut `json:"new_windows"`
}

// launchEnded is the error of findLaunched when every process of the launch has exited and none has opened a window.
type launchEnded struct {
	status *int
	// The windows that opened since the launch and belong to none.
	others []hypr.Window
}

func (e *launchEnded) Error() string { return "the launched command exited without opening a window" }

// launchEndedError tells the agent that its command has ended, with what is known of why, and what to do next. A window
// that opened meanwhile is only ever a guess: the user, or another agent, may have opened it.
func (s *Server) launchEndedError(ctx context.Context, command string, ended *launchEnded, before []hypr.Window) *toolError {
	te := &toolError{Code: "exited", Message: command + " exited without opening a window"}
	if ended.status != nil {
		te.Message = fmt.Sprintf("%s exited with status %d without opening a window", command, *ended.status)
	}
	const separate = "for a window of your own, launch with an option for a separate instance, such as a profile of its own"
	failed := ended.status != nil && *ended.status != 0
	switch {
	case failed && *ended.status == 127:
		te.Hint = "Status 127 usually means that a program was not found. The command runs with Hyprland's PATH, not with your shell's: check the name, or give the full path."
	case failed:
		te.Hint = "Run the command in your shell to see its error."
	case len(ended.others) == 0:
		te.Hint = "It may have handed over to an instance that is already running, also to a window that was open before, or to a service, whose window can still open: call windows with match and wait_ms to find it. Or, " + separate + "."
	}
	if te.newWindows = s.newWindows(ctx, before, ended.others, "", 0, ""); len(te.newWindows) > 0 {
		te.Hint = joinHints(te.Hint, fmt.Sprintf("Opened meanwhile: %s. A running instance that the command handed over to may have opened it, or the user did: take a screenshot before you act in it. Or, %s.",
			newWindowsText(te.newWindows), separate))
	}
	return te
}

// launchClosedError says that a window of the launch came and closed, with what is known of why no other followed.
func (s *Server) launchClosedError(ctx context.Context, command string, look *launchLook, ended *launchEnded) *toolError {
	closed := fmt.Sprintf("window %s of %s closed right after it appeared, and ", look.closed.Address, command)
	if ended == nil {
		return &toolError{Code: "window_gone", Message: closed + fmt.Sprintf("no other opened within %d ms", time.Since(look.since).Milliseconds()),
			Hint: "A window that the command opens later is in windows, which takes match and wait_ms."}
	}
	te := s.launchEndedError(ctx, command, ended, look.before)
	te.Code, te.Message = "window_gone", closed+"the command exited"
	if ended.status != nil {
		te.Message += fmt.Sprintf(" with status %d", *ended.status)
	}
	return te
}

// launchLook is what launch has seen of a launch's windows while it looks for the one that the agent works in.
type launchLook struct {
	before []hypr.Window
	token  string
	until  time.Time
	// The windowKeys of the launch's splash screens, which launch passes over.
	splashes map[string]bool
	// The splash screen that is open, or the last window that closed, while no other window has come, and since when.
	splash, closed *hypr.Window
	since          time.Time
}

// close notes that a window of the launch has closed.
func (l *launchLook) close(w hypr.Window) {
	// A window that comes back and closes again does not start the wait anew.
	if l.closed == nil || windowKey(*l.closed) != windowKey(w) {
		l.closed, l.since = &w, time.Now()
	}
	l.splash = nil
}

// passOver notes the splash screen that is open, or nil for none.
func (l *launchLook) passOver(splash *hypr.Window) {
	switch {
	case splash == nil && l.splash != nil:
		l.close(*l.splash)
	case splash != nil && (l.splash == nil || windowKey(*l.splash) != windowKey(*splash)):
		l.splash, l.since = splash, time.Now()
	}
}

// findLaunched waits until a window that was not there before carries the token. It passes over a splash screen, unless
// no other window comes within launchSplash or before the timeout: then that is the app's window. It returns a
// *launchEnded once the plugin says that the launch can open no window any more: at once when the command failed or
// another window has opened since the launch, and otherwise when one opens or launchLinger has passed. After a window of
// the launch has closed, its deadline is launchNext later, unless the launch has ended.
func (s *Server) findLaunched(ctx context.Context, look *launchLook) (hypr.Window, []hypr.Window, error) {
	token := look.token
	known := map[string]bool{}
	for _, w := range look.before {
		known[windowKey(w)] = true
	}
	ctx, cancel := context.WithDeadline(ctx, look.until)
	defer cancel()
	maps := s.watchMaps(ctx, false)
	defer maps.close()
	var ended *launchEnded
	var lingerUntil time.Time
	var seen []hypr.Window
	// A splash screen that is still open at the timeout is the app's window.
	failed := func(err error) (hypr.Window, []hypr.Window, error) {
		if look.splash != nil && errors.Is(err, context.DeadlineExceeded) {
			return *look.splash, seen, nil
		}
		return hypr.Window{}, nil, endedOr(ended, err)
	}
	for {
		lingered := ended != nil && !time.Now().Before(lingerUntil)
		// The windows before the launches, so that the plugin has told the launch of every listed window that has one.
		clients, err := s.listWindows(ctx)
		var launched hypr.Launches
		if err == nil {
			launched, err = s.hypr.Launched(ctx)
		}
		if err != nil {
			return failed(err)
		}
		seen = clients
		// By the address and the stable id, since a window may close between the two requests and leave its address to
		// another window.
		launches := map[string]hypr.LaunchedWindow{}
		for _, w := range launched.Windows {
			launches[windowKey(hypr.Window{Address: w.Address, StableID: w.StableID})] = w
		}
		var others []hypr.Window
		var window, splash *hypr.Window
		for _, w := range clients {
			switch of, launch := launches[windowKey(w)]; {
			case known[windowKey(w)]:
			case of.Token == token && of.Splash:
				look.splashes[windowKey(w)] = true
				splash = &w
			case of.Token == token:
				if window == nil {
					window = &w
				}
			case !launch:
				others = append(others, w)
			}
		}
		if window != nil {
			return *window, clients, nil
		}
		look.passOver(splash)
		if splash != nil && time.Since(look.since) >= launchSplash {
			return *splash, clients, nil
		}
		if i := slices.IndexFunc(launched.Ended, func(l hypr.EndedLaunch) bool { return l.Token == token }); i >= 0 && ended == nil {
			ended, lingerUntil = &launchEnded{status: launched.Ended[i].Status}, time.Now()
			if ended.status == nil || *ended.status == 0 {
				lingerUntil = lingerUntil.Add(launchLinger)
			} else {
				lingered = true
			}
		}
		// A window of the launch that mapped between the two requests is in the next list.
		ours := slices.ContainsFunc(launched.Windows, func(w hypr.LaunchedWindow) bool { return w.Token == token })
		if ended != nil && len(others) > 0 {
			// A window of another launch that closed between the two requests has no token. One that is still open had
			// none.
			still, err := s.listWindows(ctx)
			if err != nil {
				return failed(err)
			}
			others = slices.DeleteFunc(others, func(w hypr.Window) bool {
				return !slices.ContainsFunc(still, func(o hypr.Window) bool { return windowKey(o) == windowKey(w) })
			})
		}
		if ended != nil && !ours && (lingered || len(others) > 0) {
			ended.others = others
			return hypr.Window{}, nil, ended
		}
		// Once the launch has ended, its linger decides, in which a running instance may still open a window.
		if ended == nil && !ours && look.closed != nil && time.Since(look.since) >= launchNext {
			return hypr.Window{}, nil, context.DeadlineExceeded
		}
		// A window's event ends the wait at once. That the launch has ended comes with no event, so until then the plugin
		// is asked every launchPoll.
		next := time.Now().Add(launchPoll)
		if ended != nil && !ours {
			next = lingerUntil
		}
		maps.next(ctx, next)
		if err := ctx.Err(); err != nil {
			return failed(err)
		}
	}
}

// endedOr is what findLaunched fails with when a request or its wait did: the launch's end, if that is known, in place
// of the deadline.
func endedOr(ended *launchEnded, err error) error {
	if ended != nil && errors.Is(err, context.DeadlineExceeded) {
		return ended
	}
	return err
}
