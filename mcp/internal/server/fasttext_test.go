package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestTextKind(t *testing.T) {
	const gtk3, gtk4, qt6 = "/usr/lib/libgtk-3.so.0.2420.32", "/usr/lib/libgtk-4.so.1.2400.1", "/usr/lib/libQt6Gui.so.6.12.0"
	for _, c := range []struct {
		name        string
		files       []string
		ok, browser bool
	}{
		{"GTK 3", []string{"/usr/lib/libc.so.6", gtk3}, true, false},
		{"GTK 4", []string{gtk4}, true, false},
		{"Qt 5", []string{"/usr/lib/libQt5Gui.so.5.15.18"}, true, false},
		{"Qt 6", []string{qt6}, true, false},
		{"Firefox", []string{gtk3, "/usr/lib/firefox/libxul.so"}, true, true},
		{"Chromium", []string{gtk3, "/opt/brave/resources.pak", "/opt/brave/icudtl.dat"}, true, true},
		{"Qt WebEngine", []string{qt6, "/usr/lib/libQt6WebEngineCore.so.6", "/usr/share/qt6/qtwebengine_resources.pak"}, false, false},
		{"CEF", []string{"/home/a/.steam/libcef.so", "/home/a/.steam/resources.pak"}, false, false},
		{"WebKitGTK", []string{gtk4, "/usr/lib/libwebkitgtk-6.0.so.4"}, false, false},
		{"LibreOffice on GTK 3", []string{gtk3, "/usr/lib/libreoffice/program/libvclplug_gtk3lo.so", "/usr/lib/libreoffice/program/libmergedlo.so"}, true, false},
		{"LibreOffice on Qt", []string{qt6, "/usr/lib/libreoffice/program/libvclplug_qt6lo.so", "/usr/lib/libreoffice/program/libmergedlo.so"}, false, false},
		{"GNOME Terminal", []string{gtk3, "/usr/lib/libvte-2.91.so.0"}, false, false},
		{"Konsole", []string{qt6, "/usr/lib/libkonsoleprivate.so.25"}, false, false},
		{"GTK 3 with IBus", []string{gtk3, "/usr/lib/gtk-3.0/3.0.0/immodules/im-ibus.so"}, false, false},
		{"Firefox with Fcitx", []string{gtk3, "/usr/lib/firefox/libxul.so", "/usr/lib/gtk-3.0/3.0.0/immodules/im-fcitx5.so"}, false, false},
		{"GTK 3 with libusb", []string{gtk3, "/usr/lib/libusb-1.0.so.0.6.0"}, true, false},
		{"another toolkit", []string{"/usr/lib/libwayland-client.so.0"}, false, false},
		{"nothing", nil, false, false},
	} {
		if ok, browser := textKind([]byte(mapsOf(c.files...))); ok != c.ok || browser != c.browser {
			t.Errorf("%s: %v %v, want %v %v", c.name, ok, browser, c.ok, c.browser)
		}
	}
}

func TestHasFastText(t *testing.T) {
	long := strings.Repeat("ä", fastTextMin)
	for _, c := range []struct {
		argv []string
		want bool
	}{
		{[]string{"text", long}, true},
		{[]string{"text", long[2:]}, false},
		{[]string{"text", "a\n" + long + "\n"}, true},
		{[]string{"text", long[4:] + "\n" + long[4:]}, false},
		{[]string{"text", long[4:] + "\t" + long[4:]}, false},
		{[]string{"keys", "a", "500"}, false},
	} {
		if got := hasFastText([]inputStep{{Argv: []string{"sleep", "10"}}, {Argv: c.argv}}); got != c.want {
			t.Errorf("%q: %v", c.argv, got)
		}
	}
}

// process writes a process with one thread to a directory like /proc.
func process(t *testing.T, proc string, pid, parent int, cmdline string, state byte, fds ...string) {
	t.Helper()
	dir := filepath.Join(proc, strconv.Itoa(pid))
	stat := fmt.Sprintf("%d (a (b) c) %c %d 1 1 0", pid, state, parent)
	for _, d := range []string{dir, filepath.Join(dir, "task", strconv.Itoa(pid))} {
		for _, err := range []error{
			os.MkdirAll(d, 0o755),
			os.WriteFile(filepath.Join(d, "stat"), []byte(stat), 0o644),
			os.WriteFile(filepath.Join(d, "schedstat"), []byte("123456 789 10\n"), 0o644),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmdline), 0o644)
	os.MkdirAll(filepath.Join(dir, "fd"), 0o755)
	for i, target := range fds {
		if err := os.Symlink(target, filepath.Join(dir, "fd", strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
	}
}

// The sender types long text in fast blocks only into apps that take it, and is told that the app has handled a block
// only with the proof of all that shows it. What a batch does before or between the blocks counts for the questions after
// it.
func TestLongTextGoesFastWhereTheAppShowsThatItKeepsUp(t *testing.T) {
	const (
		gtk     = "/usr/lib/libgtk-4.so.1"
		xul     = "/usr/lib/firefox/libxul.so"
		pak     = "/opt/chromium/icudtl.dat"
		content = "/usr/lib/firefox/firefox\x00-contentproc\x00{1}\x003\x00tab\x00"
	)
	page := func(t *testing.T, proc string) { process(t, proc, 4300, 4242, content, 'S') }
	end := func(t *testing.T, proc string, pid int) {
		if err := os.RemoveAll(filepath.Join(proc, strconv.Itoa(pid))); err != nil {
			t.Error(err)
		}
	}
	unreadable := func(t *testing.T, proc string, pid int) {
		if os.Getuid() == 0 {
			t.Skip("root reads every directory")
		}
		dir := filepath.Join(proc, strconv.Itoa(pid), "fd")
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
	}
	for _, c := range []struct {
		name string
		text string
		maps []string
		set  func(w *fakeWindow)
		// The processes besides the app's own, 4242.
		procs func(t *testing.T, proc string)
		// What a click before the text does. Without one, there is no click.
		click func(t *testing.T, e *testEnv, proc string)
		// What happens while the plugin waits for the answers to the pings of the sender's question n, from 1 on.
		during func(t *testing.T, w *fakeWindow, proc string, n int)
		// How that wait ends, "answered" by default.
		ended string
		// The sender's questions, "start,block" by default, and what it was told, or nothing when it does not ask.
		asks, want string
	}{
		{name: "GTK 4", maps: []string{gtk}, want: "ahead,ahead"},
		{name: "short text", text: "Mara Lind", maps: []string{gtk}},
		{name: "X11", maps: []string{gtk}, set: func(w *fakeWindow) { w.XWayland = true }},
		{name: "the user is in the app", maps: []string{gtk}, set: func(w *fakeWindow) { w.Caps.Shared = true }},
		{name: "a plugin that does not count answers", maps: []string{gtk}, set: func(w *fakeWindow) { w.Caps.Answers = false }},
		{name: "an app of another kind", maps: []string{"/usr/lib/libSDL3.so"}, want: "behind,behind"},
		{name: "an app that does not answer in time", maps: []string{gtk}, ended: "timeout", want: "behind,behind"},
		{name: "a block after no yes to a start", maps: []string{gtk}, asks: "block,start,block", want: "behind,ahead,ahead"},
		{name: "the user comes to the app", maps: []string{gtk}, want: "ahead,behind",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) { w.Caps.Shared = n == 2 }},
		{name: "a busy thread", maps: []string{gtk}, want: "behind,behind",
			procs: func(t *testing.T, proc string) { process(t, proc, 4242, 1, "app", 'R') }},
		{name: "a stopped app", maps: []string{gtk}, want: "behind,behind",
			procs: func(t *testing.T, proc string) { process(t, proc, 4242, 1, "app", 'T') }},
		{name: "a kernel that does not tell how long threads run", maps: []string{gtk}, want: "behind,behind",
			procs: func(t *testing.T, proc string) {
				os.Remove(filepath.Join(proc, "4242/schedstat"))
				os.Remove(filepath.Join(proc, "4242/task/4242/schedstat"))
			}},
		{name: "a terminal in a process of its own", maps: []string{gtk}, want: "behind,behind",
			procs: func(t *testing.T, proc string) {
				process(t, proc, 4300, 4242, "helper", 'S')
				process(t, proc, 4301, 4300, "pty-host", 'S', "/dev/null", "/dev/pts/ptmx")
			}},
		{name: "a terminal that a click opens", maps: []string{gtk}, want: "behind,behind",
			click: func(t *testing.T, e *testEnv, proc string) {
				process(t, proc, 4301, 4242, "pty-host", 'S', "/dev/ptmx")
			}},
		{name: "a terminal that the keys before the first block open", maps: []string{gtk}, want: "behind,behind",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) {
				process(t, proc, 4301, 4242, "pty-host", 'S', "/dev/ptmx")
			}},
		{name: "a process that cannot be told from a child", maps: []string{gtk}, want: "behind,behind",
			procs: func(t *testing.T, proc string) {
				if os.Getuid() == 0 {
					t.Skip("root reads every file")
				}
				process(t, proc, 4300, 1, "other", 'S')
				if err := os.Chmod(filepath.Join(proc, "4300/stat"), 0); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "an input method that a click brings", maps: []string{gtk}, want: "behind,behind",
			click: func(t *testing.T, e *testEnv, proc string) {
				e.fake.with(func() {
					e.fake.maps[4242] = func() string { return mapsOf(gtk, "/usr/lib/gtk-4.0/4.0.0/immodules/libim-ibus.so") }
				})
			}},
		{name: "a process whose files cannot be read", maps: []string{gtk}, want: "behind,behind",
			procs: func(t *testing.T, proc string) {
				process(t, proc, 4300, 4242, "helper", 'S')
				unreadable(t, proc, 4300)
			}},
		{name: "a process that has just ended", maps: []string{gtk}, want: "ahead,ahead",
			procs: func(t *testing.T, proc string) {
				process(t, proc, 4300, 4242, "helper", 'S')
				os.RemoveAll(filepath.Join(proc, "4300/fd"))
			}},
		{name: "a page that draws", maps: []string{xul}, procs: page, want: "ahead,ahead",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) { w.Commits++ }},
		{name: "a page that draws nothing", maps: []string{xul}, procs: page, want: "ahead,behind"},
		{name: "a page that draws nothing after a click that did", maps: []string{xul}, procs: page, asks: "block", want: "behind",
			click: func(t *testing.T, e *testEnv, proc string) {}},
		{name: "a page that draws only the keys after a missed block", maps: []string{xul}, procs: page, asks: "start,block,start,block", want: "ahead,behind,ahead,behind",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) {
				if n == 3 {
					w.Commits++
				}
			}},
		{name: "a busy page", maps: []string{xul}, want: "behind,behind",
			procs: func(t *testing.T, proc string) { process(t, proc, 4300, 4242, content, 'R') }},
		{name: "a page that is replaced", maps: []string{xul}, procs: page, asks: "start,block,start,block", want: "ahead,behind,ahead,ahead",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) {
				if w.Commits++; n == 2 {
					end(t, proc, 4300)
					process(t, proc, 4301, 4242, content, 'S')
				}
			}},
		{name: "a page that comes beside another", maps: []string{xul}, procs: page, want: "ahead,behind",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) {
				if w.Commits++; n == 2 {
					process(t, proc, 4301, 4242, content, 'S')
				}
			}},
		{name: "a busy page that a click brings", maps: []string{xul}, procs: page, want: "behind,behind",
			click: func(t *testing.T, e *testEnv, proc string) {
				end(t, proc, 4300)
				process(t, proc, 4301, 4242, content, 'R')
			}},
		{name: "a browser without a page to be found", maps: []string{xul}, want: "behind,behind"},
		{name: "Chromium in its sandbox", maps: []string{pak}, want: "ahead,ahead",
			during: func(t *testing.T, w *fakeWindow, proc string, n int) { w.Commits++ },
			procs: func(t *testing.T, proc string) {
				process(t, proc, 4300, 4242, "/opt/chromium/chrome-sandbox\x00/opt/chromium/chrome\x00--type=zygote", 'S')
				process(t, proc, 4301, 4300, "/opt/chromium/chrome --type=zygote", 'S')
				process(t, proc, 4302, 4301, "/opt/chromium/chrome --type=renderer --lang=en", 'S')
				process(t, proc, 4303, 4242, "/opt/chromium/chrome --type=utility --utility-sub-type=audio.mojom.AudioService --service-sandbox-type=audio", 'S')
				for pid := 4300; pid <= 4303; pid++ {
					unreadable(t, proc, pid)
				}
			}},
		{name: "Electron with an unreadable process outside the sandbox", maps: []string{pak}, want: "behind,behind",
			procs: func(t *testing.T, proc string) {
				process(t, proc, 4302, 4242, "/opt/code/code --type=renderer", 'S')
				process(t, proc, 4303, 4242, "/opt/code/code --type=utility --utility-sub-type=node.mojom.NodeService --service-sandbox-type=none", 'S')
				unreadable(t, proc, 4303)
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			proc := t.TempDir()
			e.server.cfg.Proc = proc
			process(t, proc, 4242, 1, "app", 'S')
			if c.procs != nil {
				c.procs(t, proc)
			}
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) {
				w.Socket, w.Commits, w.Caps.Answers = true, 10, true
				if c.set != nil {
					c.set(w)
				}
			})
			questions, clicked := 0, false
			e.fake.with(func() {
				e.fake.maps[4242] = func() string { return mapsOf(c.maps...) }
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					if args["answers"] == "" {
						if c.click != nil && !clicked {
							clicked = true
							c.click(t, e, proc)
						}
						return ""
					}
					if want := strconv.Itoa(34 + answersSpare); args["answers"] != want {
						t.Errorf("the plugin was asked for %s answers, not %s", args["answers"], want)
					}
					if c.ended != "" {
						return jsonReply(map[string]any{"ok": true, "ended": c.ended, "commits": 10})
					}
					if questions++; c.during != nil {
						e.fake.with(func() { c.during(t, w, proc, questions) })
					}
					return ""
				}
			})
			asks := c.asks
			if asks == "" {
				asks = "start,block"
			}
			t.Setenv("FAKE_INPUT_ASKS", asks)
			text := c.text
			if text == "" {
				text = strings.Repeat("a", fastTextMin)
			}
			actions := `["type","` + text + `"]`
			if c.click != nil {
				e.screenshot(`{"window":"0xa1"}`)
				actions = `[10,10],` + actions
			}
			shot := ""
			if c.click != nil {
				shot = `"shot":"s1",`
			}
			res := e.act(`{"window":"0xa1",` + shot + `"actions":[` + actions + `],"capture":"none"}`)
			if res.IsError {
				t.Fatal(structured(t, res))
			}
			var got []string
			for _, r := range readInputLog(t, e.inputLog) {
				// answered typed N WORD
				if fields := strings.Fields(r.Event); len(fields) == 4 && fields[1] == "typed" {
					got = append(got, fields[3])
				}
			}
			if strings.Join(got, ",") != c.want {
				t.Errorf("the sender was told %q, want %q", got, c.want)
			}
		})
	}
}
