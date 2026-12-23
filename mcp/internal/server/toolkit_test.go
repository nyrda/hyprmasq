package server

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// mapsOf is what /proc/<pid>/maps holds of a process that mapped the files.
func mapsOf(files ...string) string {
	out := "55d0a0000000-55d0a0001000 r--p 00000000 00:00 0                          [heap]\n7f0000000000-7f0000001000 rw-p 00000000 00:00 0 \n"
	for i, f := range files {
		out += fmt.Sprintf("7f%010x-7f%010x r-xp 00000000 00:1f %d                    %s\n", i*4096, (i+1)*4096, 100+i, f)
	}
	return out
}

func TestKeysInOrder(t *testing.T) {
	const gtk3, gtk4, qt6 = "/usr/lib/libgtk-3.so.0.2420.32", "/usr/lib/libgtk-4.so.1.2400.1", "/usr/lib/libQt6Gui.so.6.12.0"
	for _, c := range []struct {
		name  string
		files []string
		want  bool
	}{
		{"GTK 4", []string{"/usr/lib/libc.so.6", gtk4}, true},
		{"Qt 6", []string{qt6}, true},
		{"Qt 5", []string{"/usr/lib/libQt5Gui.so.5.15.18"}, true},
		{"a library that was updated while the app runs", []string{qt6 + " (deleted)"}, true},
		{"Qt that has loaded WebEngine", []string{qt6, "/usr/lib/libQt6WebEngineCore.so.6.12.0"}, false},
		{"PySide that has loaded WebEngine", []string{qt6, "/app/PySide6/QtWebEngineCore.abi3.so"}, false},
		{"Chromium with GTK 4", []string{gtk4, "/opt/brave/brave_100_percent.pak", "/opt/brave/icudtl.dat"}, false},
		{"Electron", []string{"/opt/Discord/resources.pak", gtk3}, false},
		{"CEF", []string{"/home/a/.steam/libcef.so", gtk4}, false},
		{"Firefox", []string{"/usr/lib/firefox/libxul.so", gtk4}, false},
		{"WebKitGTK", []string{gtk4, "/usr/lib/libwebkitgtk-6.0.so.4"}, false},
		{"LibreOffice with Qt", []string{qt6, "/usr/lib/libreoffice/program/libvclplug_qt6lo.so"}, false},
		{"GTK 3", []string{gtk3}, false},
		{"another toolkit", []string{"/usr/lib/libwayland-client.so.0"}, false},
		{"a directory named after an engine", []string{"/home/a/webengine/libQt6Gui.so.6"}, true},
		{"nothing", nil, false},
	} {
		if got := keysInOrder([]byte(mapsOf(c.files...))); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Keys after a click go once the window has answered it when the app takes both in order, and clickSettleMs after the
// click when it does not, cannot be read, or has loaded a browser engine by then, as the click may have made it do.
func TestKeysAfterAClickGoSoonerInAToolkitThatTakesThemInOrder(t *testing.T) {
	slow(t)
	const qt = "/usr/lib/libQt6Gui.so.6"
	for _, c := range []struct {
		name     string
		xwayland bool
		// The files that the app has mapped at the first read and at the ones after it.
		before, after []string
		sync          string
		settles       bool
	}{
		{"Qt", false, []string{qt}, []string{qt}, "0", false},
		{"Qt that loads WebEngine on the click", false, []string{qt}, []string{qt, "/usr/lib/libQt6WebEngineCore.so.6"}, "0", true},
		{"a browser", false, []string{"/opt/brave/resources.pak"}, []string{"/opt/brave/resources.pak"}, "300", true},
		{"Qt on X11", true, []string{qt}, []string{qt}, "300", true},
		{"unreadable", false, nil, nil, "300", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits, w.XWayland = true, 10, c.xwayland })
			reads := 0
			e.fake.with(func() {
				if c.before == nil {
					return
				}
				e.fake.maps[4242] = func() string {
					reads++
					if reads == 1 {
						return mapsOf(c.before...)
					}
					return mapsOf(c.after...)
				}
			})
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(`{"window":"0xa1","shot":"s1","actions":` + menuBatch + `}`)
			if res.IsError {
				t.Fatal(text(res))
			}
			if got := get(t, res, "actions"); !reflect.DeepEqual(got, map[string]any{"done": 4.0, "total": 4.0, "delivery": "complete"}) {
				t.Errorf("actions %v", got)
			}
			if got := e.inputs(); len(got) != 1 || !strings.Contains(strings.Join(got[0], " "), " sync "+c.sync+" 1000 keys down 1 keys down 1 ") {
				t.Errorf("inputs %q", got)
			}
			// The sender waits out its sync's least time by itself, which the fake sender does not.
			if c.sync != "0" {
				return
			}
			took := senderEvent(t, e, "answered 2").Sub(senderEvent(t, e, "sync 2"))
			if settled := took >= (clickSettleMs-20)*time.Millisecond; settled != c.settles {
				t.Errorf("the keys went %v after the click", took)
			}
		})
	}
}
