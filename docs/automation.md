# Automation

This page is the reference for driving windows from shell scripts and tests:
the `hyprctl hyprmasq` commands of the plugin, the `hyprmasq-input` sender and
the `hyprmasq-launch` launcher. Coding agents use the same features through
the MCP server, described in [MCP server](mcp.md).

## Concepts

- **Window address.** Every command names a window by the `address` field of
  `hyprctl -j clients`, such as `0x55d1c0a3e4b0`. The window must be mapped.
- **Window-local coordinates.** Points and regions are in logical pixels
  relative to the window's top-left corner, the same for screenshots and for
  pointer input. A screenshot pixel at PX,PY is at
  `region.x + PX / scale`, `region.y + PY / scale`, using the `region` and
  `scale` of the screenshot's JSON reply.
- **Input socket.** `eis open` creates a [libei](https://gitlab.freedesktop.org/libinput/libei)
  socket bound to one window. Input sent to it goes to that window only.
  The socket is removed when you close it, when the window closes, or when the
  plugin unloads.
- **Commit counter.** While a window has an open socket, the plugin counts the
  frames the window draws, including its popups and subsurfaces. Screenshots
  and `state` report the counter, so a later `wait … since` can wait for a
  change since that moment.

```sh
hyprctl -j clients | jq -r '.[] | "\(.address)  \(.workspace.name)  \(.class)  \(.title)"'
```

To capture an existing window you only need its address. For example, with
one Firefox window open, take a screenshot without visiting its workspace.

```sh
addr=$(hyprctl -j clients | jq -r '.[] | select(.class == "firefox") | .address' | head -n 1)
shot=$(mktemp --suffix=.png)
hyprctl hyprmasq screenshot "$addr" "$shot"
echo "$shot"
```

An idle window on a hidden workspace may show an older frame.
[Screenshots](#screenshots) explains how to check for that.

To start a new window, send input and wait for a fresh frame:

```sh
addr=$(hyprmasq-launch -- foot)                         # start foot on a hidden workspace
socket=$(hyprctl hyprmasq eis open "$addr")             # create its input socket
shot=$(hyprctl -j hyprmasq screenshot "$addr" /tmp/before.png)
hyprmasq-input --socket "$socket" type 'ls -la<enter>'
hyprctl hyprmasq wait "$addr" since "$(jq .commits <<<"$shot")" expect 1000
hyprctl hyprmasq screenshot "$addr" /tmp/after.png
hyprctl hyprmasq eis close "$addr"
```

## Commands

| Command | Reply | Description |
| --- | --- | --- |
| `screenshot <addr> <path> [X Y W H] [max PIXELS] [popups] [raw] [detail <path>]` | `ok` | Render the window, or a region of it, to a PNG at an absolute path. See [Screenshots](#screenshots). |
| `wait <addr> [QUIET-MS [TIMEOUT-MS]]` | `settled` or `timeout` | Wait until the window has drawn nothing for QUIET-MS. See [Waiting](#waiting). |
| `wait <addr> since COMMITS [expect MS] [quiet MS] [deadline MS] [id WORD] [ignore animations] [hold busy] [drags ID] [answered MS] [at X,Y] [pointer X,Y] [answers N]` | how it ended | Wait for a change since a commit counter value, then for quiet. Needs a socket. |
| `cancel <word>` | `cancelled` or `no pending wait` | End the pending `wait … since` with that `id`. |
| `drawn <addr> since COMMITS` | `nothing`, `animation` or `changes` | What the window drew after a commit counter value. Needs a socket. See [Waiting](#waiting). |
| `state <addr>` | `key: value` lines | Size, scale, socket, counter, lease, capabilities and more. See [Window state](#window-state). |
| `lease <addr> <ms> <owner>` | `held N ms by OWNER` | Start or renew the window's focus lease, 1 to 600000 ms. Needs a socket. See [Focus lease](#focus-lease). |
| `lease <addr> release [owner]` | `released` or `no lease released` | End the lease. With `owner`, only if that owner holds it. |
| `eis open <addr> [force]` | socket path | Create the window's input socket, or return the path of the open one. `force` is for [X11 windows](#x11-windows), and each `open` sets or clears it. |
| `eis close <addr>` | `ok` | Remove the socket and disconnect its sender. |
| `eis list` | `address path [force]` lines | List the open sockets, or `no open sockets`. |
| `launch <workspace-hex> <token> <command-line-hex>` | `launched pid N` | Start a shell command line whose windows open silently on a workspace: a name, or the number of a numbered workspace. Both are written in hex. Use [`hyprmasq-launch`](#hyprmasq-launch) instead. |
| `launched` | `address token` lines | The mapped windows of launches, or `no launched windows`. The JSON also has `splash`, true for an X11 window whose app gave it the type `_NET_WM_WINDOW_TYPE_SPLASH`, and `ended`, the launches of the last minute or so that can open no window any more, since every process of the command has exited, with the command's exit status, or `null` when `hyprmasq-reaper` did not tell it. |
| `clipboard set <text-hex> [addr]` | `text N` | Make the text, written in hex, the agent's clipboard, which the plugin holds and pastes. `N` is its serial. An X11 window, or one of Wine, pastes it only when its address is given. See [Clipboard and selections](#clipboard-and-selections). |
| `clipboard stage <offset> <text-hex>` | `staged N` | Add a part of a text that is too long for one request, at its offset in bytes, `0` for the first, which starts anew. `N` is the length so far, at most 1048576. |
| `clipboard set staged <bytes> [addr]` | `text N` | `clipboard set` with the staged text, which has to have that length. |
| `clipboard` | `text N: A pastes asked for it, E have ended, C with all of it`, or a line that the agent's clipboard is not such a text, followed by `copy N by pid P` while it holds an app's copy | How far the pastes of the last text that `clipboard set` made have read it, while it is still the agent's clipboard, and the last copy that an app made the agent's clipboard through emulated input, with the pid of its app, while it still is. |
| `clipboard read <copy> <max-bytes>` | the text | Ask the app of the copy with that serial for its text, as a paste does, in the best text type it offers, and reply with at most `max-bytes` of it, up to 1048576, once the app has written them, closed the pipe or taken a second. Fails with `invalid_arguments` when the agent's clipboard is no longer that copy and with `unsupported` when it offers no text. Only in requests to hyprctl's socket. See [Clipboard and selections](#clipboard-and-selections). |
| `hooks` | `group mode, state` lines | The plugin's groups of function hooks, whether each is installed, and why its last install was refused. See [Other plugins](#other-plugins). |
| `hooks check` | `group state` lines | Install each group that is not installed and remove it again at once: `installs`, `installed` for one in use, or `refused` with why, as when another plugin holds a hook that cannot be shared or this Hyprland's code cannot be hooked. Whether the running Hyprland takes every hook. |
| `version` | `hyprmasq 0.6.0 interface 6` | Plugin version and command interface version. |
| `help` | usage | The command summary. |

All commands are `hyprctl hyprmasq …`. Keywords such as `since`, `max` and
`release` are plain words, because `hyprctl` treats every argument that
starts with a dash, apart from a negative number, as its own flag. Arguments are split at whitespace, so
paths and owners cannot contain any.

A failed command prints `error: <message>` and `hyprctl` exits with status 7.
`hyprctl` exits with status 6 when Hyprland does not answer within 5 seconds.

### JSON output

With `hyprctl -j`, every command but `help` replies with one JSON object, and
errors are JSON too, with `hyprctl` exiting 0, so check `ok`:

| Command | JSON reply |
| --- | --- |
| `screenshot` | `{"ok":true,"path":"/tmp/w.png","width":1280,"height":960,"scale":2,"region":{"x":0,"y":0,"width":640,"height":480},"commits":123,"socketId":"9f3a61c2-3","resizing":false,"starved":false,"outdated":false,"detail":null}` |
| `wait` | `{"ok":true,"settled":true,"waited":230,"frames":0,"framesSinceInput":3}` |
| `wait … since` | `{"ok":true,"ended":"quiet","commits":131,"socketId":"9f3a61c2-3","redrawObserved":true,"commitsSince":8,"quietMs":200,"elapsedMs":412,"heldMs":0,"resizing":false,"animated":[]}` |
| `cancel` | `{"ok":true,"cancelled":true}` |
| `drawn` | `{"ok":true,"commits":131,"socketId":"9f3a61c2-3","commitsSince":2,"onlyAnimation":true,"animated":[{"x":440,"y":572,"width":1,"height":12}]}` |
| `lease` | `{"ok":true,"held":true,"remainingMs":60000,"owner":"my-script"}` |
| `lease … release` | `{"ok":true,"released":true}` |
| `eis open` | `{"ok":true,"path":"/run/user/1000/hyprmasq/<instance>/<addr>.eis","socketId":"9f3a61c2-3"}` |
| `eis close` | `{"ok":true}` |
| `eis list` | `{"ok":true,"sockets":[{"address":"0x…","path":"…","socketId":"9f3a61c2-3","force":false}]}` |
| `launch` | `{"ok":true,"pid":4242}` |
| `launched` | `{"ok":true,"windows":[{"address":"0x…","stableId":"1a","token":"9c1f0e4ab27d3365","splash":false}],"ended":[{"token":"52d0c7be9a4f1e08","status":127}]}` |
| `clipboard set` | `{"ok":true,"serial":3}` |
| `clipboard stage` | `{"ok":true,"staged":16000}` |
| `clipboard` | `{"ok":true,"serial":3,"held":true,"asked":1,"ended":1,"complete":1,"copy":{"serial":2,"held":false,"pid":0,"types":[]}}` |
| `clipboard read` | `{"ok":true,"serial":2,"type":"text/plain;charset=utf-8","hex":"6167656e74","bytes":5,"truncated":true,"complete":false}` |
| `version` | `{"ok":true,"version":"0.6.0","interface":6}` |
| `hooks` | `{"ok":true,"groups":[{"name":"input","onDemand":true,"installed":false,"shared":false,"claims":0,"installs":3,"functions":["CSeatManager::setKeyboardFocus(…)"],"calls":[12],"chain":[0],"refused":null}]}` |
| `hooks check` | `{"ok":true,"all":true,"groups":[{"name":"input","state":"installs","refused":null}]}` |
| an error | `{"ok":false,"error":"no mapped window 0x1234","code":"window_gone"}` |

| Error code | Meaning |
| --- | --- |
| `invalid_arguments` | Malformed command or arguments. |
| `window_gone` | No mapped window at that address, or it closed during a wait. |
| `no_socket` | The command needs an open socket (`eis open`). |
| `unsupported` | Not possible for this window, such as a lease on an X11 window, a text for one while your clipboard is a copy in an X11 app, or a `wait` that did not come through Hyprland's request socket. |
| `internal` | Rendering, file or other failures inside the plugin. |
| `unloaded` | The plugin was unloaded while the request was pending. |
| `hook_held` | Another plugin hooks a function that the command needs, which the message names, in a way that hyprmasq cannot share, as for a `lease` or a `launch`. Nothing changed. See [Other plugins](#other-plugins). |

`interface` changes with every incompatible change to the commands. New
fields in replies are not such a change, so ignore fields you do not know.
`hyprmasq-mcp` refuses to run against another interface than its own.

## Screenshots

A screenshot is rendered offscreen at the monitor's scale, so a 640×480
window on a 2× monitor gives a 1280×960 PNG. It shows the window's own
content, without borders, shadows or cursors, also when its workspace is
hidden. Wayland popups that lie over the window are included. While Hyprland
animates a window, the screenshot shows the window as it will be once the
animation has ended.

| Option | Effect |
| --- | --- |
| `X Y W H` | Capture only this region, in whole window-local logical pixels. A region that reaches past the window is cut to it, and one that starts outside it is an error. With `popups`, the region is cut to the box of the window and its popups instead, so it can start at negative coordinates. It is an error only when it lies entirely outside that box. |
| `max PIXELS` | Shrink the image on the GPU to fit within PIXELS on its long side. It is never enlarged. |
| `popups` | Grow the captured box to include popups that reach past the window's edges. `region.x` and `region.y` can then be negative. Pixels outside the window and its popups are transparent. |
| `raw` | Write straight-alpha RGBA pixels, 4 bytes each, top row first, without a header, instead of a PNG. |
| `detail <path>` | With `max`, also write a raw image of the same frame at one pixel per logical pixel, or at the monitor's pixels where they are fewer. The reply's `detail` describes it, or is `null` when the main image is not smaller. |

Reply fields: `scale` is image pixels per logical pixel. `region` is the
captured part of the window in logical pixels, which at fractional scales can
be slightly larger than requested. `commits` and `socketId` are the [commit
counter](#waiting) at the moment of rendering, or `null` without a socket.
`resizing` is true when the window had not yet redrawn at a new size, `starved`
when a hidden window was waiting for a frame callback it never got, and
`outdated` when one had drawn a change on its own since the plugin last sent it
frame callbacks and was waiting for another. A frame that waits for a monitor
to present the one before it counts like a frame callback in both. In each case
the image may show an older frame: wait with `wait … since` and take it again.

Hyprland's main thread renders the window and has the GPU copy its pixels
out, without waiting for the GPU. Once the GPU is done, the PNG is encoded
and written on a background thread, and the reply comes once the file is
complete. A request that another plugin passes on through
`HyprlandAPI::invokeHyprctlCommand` needs its reply at once, so Hyprland
waits for the GPU and the file, and the screenshot writes only regular
files.

## Waiting

After input, an application takes a moment to draw the result. There are two
waits.

**`wait <addr> [QUIET-MS [TIMEOUT-MS]]`** answers `settled` once the window
has drawn nothing and received no input through its socket for QUIET-MS
(default 200), or `timeout` after TIMEOUT-MS (default 3000, at most 4500).
It always takes at least QUIET-MS. It sends no frame callbacks of its own, so
a hidden window that draws later than a second after input may not draw
during it. The JSON reply has `waited`, the `frames` drawn during the wait,
and `framesSinceInput`, the frames since the last input through the socket,
or `null` without one.

**`wait <addr> since COMMITS …`** waits for a change after a known counter
value, such as the `commits` of a screenshot. It needs an open socket. Each
option may come once, in any order, and all times are 1 to 60000 ms.

| Option | Default | Effect |
| --- | --- | --- |
| `expect MS` | none | First wait up to MS for a frame after COMMITS. It ends at once if the counter is already past COMMITS. Without a frame in time, the wait ends with `no_redraw`. Without `expect`, there is no such phase. |
| `quiet MS` | 200 | Then wait until there has been no frame and no input for MS, and the window is not resizing. The wait ends with `quiet`. Animations do not keep this phase from ending. A small box that has redrawn again and again for a second since the input, such as a spinner, is one, and so is a box at most 8 logical pixels wide or high from its third frame since the input, such as an overlay scrollbar that fades in or a caret that blinks. A box of more than 15% of the window is one once frames that each redraw all of it, and not much more, have come without a pause of more than 250 ms for 2 seconds, and a second has passed since the input, such as a video, a 3D view or output that streams through a terminal. So a window that draws like that takes a wait 2 seconds once, and a second after each input for as long as it goes on. A frame is part of an animation only when each separate part that it redraws is. Their boxes are reported in `animated`. |
| `deadline MS` | 4500 | End the wait with `timeout` in either phase. |
| `id WORD` | none | Name the wait so that `cancel WORD` ends it with `cancelled`. |
| `ignore animations` | off | Frames that belong to an animation do not end the `expect` phase. |
| `hold busy` | off | The `quiet` phase does not end while the application is too busy to answer a ping, see below. |
| `drags ID` | none | Neither phase ends while a drag-and-drop newer than drag ID is going on, and its end counts as a change. See [Drag-and-drop](#drag-and-drop). |
| `answers N` | none | In place of both phases, end the wait with `answered` once the application has answered N pings (1 to 20000), each sent after the answer to the one before. See below. Not together with `answered`. Fails with `unsupported` for an X11 window. |
| `answered MS` | off | The wait also ends, with `answered`, once the application has handled the input, at the earliest MS after the last input, see below. |
| `at X,Y` | none | With `answered`, the wait does not end that way when the window has drawn at this point after COMMITS, in window-local logical pixels, or within 8 pixels of it. |
| `pointer X,Y` | none | The same for a point that the last input moved the pointer to, after a wait for the input before it: the wait asks for no proof, and goes on only when what the window draws there moves. |

With `hold busy`, the `quiet` phase does not end while the application is busy. A GTK 4 window, for example, draws
nothing for 300 to 600 ms when it first scrolls past the end of a page, and the last part of the scroll shows only with
the frame that it builds meanwhile. So 16 ms before the phase would end, the plugin sends the application an
`xdg_wm_base` ping, as Hyprland does to find the ones that hang. An application answers from its event loop, usually
within those 16 ms, and a busy one once it has drawn, which starts the quiet time again. One that was busy with
something else may draw only after its answer, so the first late answer leaves it 48 ms to draw, and it is asked once
more. One that does not answer for 2 seconds is not waited for, and waits for the same window then no longer look for its
answer until it has given one. X11 windows are not asked. In the JSON reply, `heldMs` is how long the wait went on after a busy application first kept it from ending.

`answers N` tells whether an application has handled the input that it was sent. One answer proves only that it has read
the input: toolkits read it into a queue of their own and answer the ping as they do. GTK then handles at least one event
between two answers, and Qt all that it has read, so as many answers as there were events, and a few more, prove that it
has handled them all. An idle application gives a hundred answers in a few milliseconds. A browser answers from its
own process, which has then passed the input on to the page's.

`answered MS` is for input that follows other input in an application on GTK 4 or Qt. A control there fades from one
state to the next for up to 400 ms after a click, and draws all the time, while the application has long handled the
click and is ready for the next one. So the wait sends it pings one after another, each once the one before is
answered. GTK 4 handles at least one input event between two answers, and Qt all that it has read, so as many answers as
events were sent, and a few more, prove that it has handled them all. The plugin counts the events that it sent to all
windows of the application, since they share one queue. A motion or a smooth scroll counts only once another event has
followed it, since GTK may hold back the last one until its next frame. Once MS have passed, two more pings in a row have
to be answered, but not by an application that is always slow, see below. Then the wait ends with `answered`, unless

- a popup that the application asked for has yet to draw, the window is resizing or a drag-and-drop goes on,
- the window has drawn at the point of `at`, or something that it drew may have been there,
- what it drew at the point of `pointer` moves: it drew there before the pointer came, or later than 40 ms or two turns
  of a slow application after it, or the box that it redraws there changes from one frame to the next, as that of a row
  that slides does,
- your keyboard or pointer focus was on a window of the application within the last second, whose events the plugin
  cannot count.

At most 200 answers count in one wait. When the application may have more events to handle than that, as after a
macro of thousands of keys, the wait ends as without the option, and the next one goes on from what the answers have
proven. With the option, `no_redraw` and `quiet` wait for the proof and for the answer to the last ping too, for up to
2 seconds, and an answer that took longer than 48 ms leaves the application another 48 ms to draw. An application whose
loop always takes 8 ms or more a turn, such as one that draws a heavy scene all the time, holds neither, unless an answer
takes twice as long as a turn, and an answer may be owed when the wait ends with `answered`. The plugin measures the turns
when the window's socket opens, and again during waits. An application counts as slow once three in a row take about as
long, so one that only stalls does not.
Nothing is asked once the wait has ended. A browser answers pings while the input still waits for the process of its page, so do not use the option for one.

The wait also ends with `window_closed` when the window closes. While it runs,
a window that Hyprland does not render, such as one on a hidden workspace, in
an inactive tab, behind a full-screen window or on a monitor that DPMS turned off, gets a frame callback every 16 ms and is not told that it is suspended, so it
keeps drawing. After a wait that ended by itself, and not one that was cancelled or whose window closed, the window
is not told for another second: a screenshot or input that follows at once finds it as the wait left it, where an
application that is told in between may draw a frame in answer, as Firefox does. Compare counter values only when their `socketId` is the same:
the counter starts again at 0 when a socket is reopened, and a COMMITS above
the counter is an error.

**`drawn <addr> since COMMITS`** tells what the window drew after a counter
value, without waiting: `nothing`, `animation` when every frame since was part
of an animation, as the `quiet` phase above tells them, or `changes`. It
answers whether a screenshot with that counter value still shows the window,
apart from what animates. In the JSON reply, `commitsSince` counts the frames,
`onlyAnimation` is true for `nothing` and `animation`, and `animated` then has
the boxes that those frames redrew, in window-local logical pixels. Outside
these boxes the window shows what it showed at COMMITS. Each frame is judged
as it comes, by the frames before it, so a frame that comes later never makes
an earlier one an animation. Each box that it redraws must also lie where an
earlier frame redrew a box of about its size. So what a window draws within
the box of an animation counts as that animation, and what it draws around
one does not, such as the whole line of a caret that blinks, which a wait
takes for the animation. `onlyAnimation` is false, with an empty `animated`,
when a frame drew anything else, when it redrew a box of more than 15% of the window, such as a video, since what the
window draws within it cannot be told from the video, when a popup or a subsurface appeared or
went away, and when the plugin no longer knows what a frame redrew, which it
forgets about 3 seconds later. It needs an open socket, and a
COMMITS above the counter is an error.

The default deadline of 4500 ms keeps the reply within `hyprctl`'s 5-second
limit. A program that writes the request to Hyprland's socket,
`$XDG_RUNTIME_DIR/hypr/$HYPRLAND_INSTANCE_SIGNATURE/.socket.sock`, itself can
wait up to 60 seconds: send `j/hyprmasq wait 0x… since 120 deadline 30000` in
one write and read until Hyprland closes the connection. Waits never block Hyprland, and both work only through
Hyprland's request socket, which `hyprctl` uses.

## Focus lease

Without a lease, the window's emulated pointer and keyboard focus ends when
the sender exits, or about a second after the last input while a sender stays
connected. Popovers and dropdowns that close on focus loss can then be gone
before your next input. A **focus lease** keeps the emulated focus on the
window between inputs:

```sh
hyprctl hyprmasq lease "$addr" 60000 my-script        # start or renew for 60 s
hyprmasq-input --socket "$socket" move 40 20 click    # open a menu
# look at a screenshot, decide, then:
hyprmasq-input --socket "$socket" move 60 90 click    # pick an entry
hyprctl hyprmasq lease "$addr" release my-script
```

- A lease keeps the focus that input gives. It never gives focus by itself, so
  take it before the input. Renewing under another owner takes it over.
- No key or button stays pressed: when a sender stops, the plugin releases
  what it held and keeps the focus.
- It ends when it expires, on release, when the socket or window closes, when
  the plugin unloads, when your keyboard focus moves to a window of the same
  Wayland connection, or when input goes to another window of that
  connection through its own socket.
- While your pointer is on a window of the same connection, the lease keeps
  only the keyboard focus.
- It is refused with `unsupported` for X11 windows, and while the window
  shares its Wayland connection with the window that has your keyboard focus.
  It is refused with `hook_held` while another plugin hooks a function that
  input to windows needs, see [Other plugins](#other-plugins).

## Window state

`hyprctl -j hyprmasq state <addr>` reports:

| Field | Meaning |
| --- | --- |
| `address`, `stableId`, `xwayland` | The window. `stableId` is that of `hyprctl -j clients` and tells a new window at a reused address apart. |
| `x11` | For a window of Hyprland's XWayland, `overrideRedirect` and `deleteWindow`, see below. `null` for other windows, also those of xwayland-satellite. |
| `size`, `scale` | Logical size, and the monitor's scale. |
| `resizing` | The window has not yet drawn a frame at the size Hyprland gave it. Screenshots show an older frame, and pointer input may not land where they show things. |
| `starved` | The window is [hidden or covered](#input-delivery), waits for a frame callback, and has got none from hyprmasq. It may show an older frame. A connected sender and `wait … since` send frame callbacks. A frame held back until a monitor presents the one before it counts like a frame callback, here and in `outdated`, but not for a covered app that does not listen to the monitors. |
| `outdated` | The window is hidden or covered, has an open socket, has drawn a change on its own since hyprmasq last sent it frame callbacks, such as output that a terminal printed, and waits for another. It may have more to draw. Frames of an animation do not count. |
| `socket`, `socketId`, `commits` | The open socket, its id and its commit counter, or `null`. |
| `interrupted` | How often your own input to the same Wayland connection took the keyboard focus back within a quarter of a second of an emulated shortcut. See [Input delivery](#input-delivery). |
| `lastPause` | Why the plugin last paused the socket's input: `user_button` or `user_key` while you held one, `user_input` or `focus_change` when your input or a change of the focus ended a button or key that the sender held, `user_input` also when your typing kept the keyboard from a [Wine window](#wine-windows-on-wayland) for a second, `hold_disabled` when `hold_after_idle` lets it hold none there, `x11_focus`, `x11_unresponsive`, or `null`. |
| `drag` | The drag-and-drop operations of the window. See [Drag-and-drop](#drag-and-drop). |
| `lease` | `held`, `remainingMs` and `owner`, or `null`. |
| `capabilities` | What input can do in the window right now, see below. |
| `source` | The window this one was opened from, see [New windows](#new-windows), or `null`. |
| `popups` | The window's mapped popups, parents before their children: `x`, `y`, `width` and `height` in window-local logical pixels, where pointer input reaches them, and `grab`, true for a popup that asked to take the pointer and keys while it is open, as menus and dropdown lists do and tooltips do not. Empty for X11 windows, whose menus are windows of their own. |
| `pointer` | What the window's app has asked of the pointer. `lock` is `locked` while it holds a pointer lock, as a game does to turn its camera by the mouse, `confined` while it keeps the pointer within a region, and otherwise `null`, whether or not the lock is active. `locks` counts the pointer locks that the app has asked for since the socket opened, as the socket saw them, or is `null` without a socket. See [Relative motion](#relative-motion). |

| Capability | True when |
| --- | --- |
| `lease` | The window can hold a focus lease: a Wayland window that does not share its connection with the window that has your keyboard focus. |
| `hold` | Buttons and keys can stay pressed across input frames, which paths with a button, clicks with modifiers, chords like `a+b` and keys held for a time need. On a Wayland connection with your keyboard or pointer focus, as in the window you are using, true only while you leave it alone. See [In the window you are using](#in-the-window-you-are-using). |
| `shared` | The window's Wayland connection has your keyboard or pointer focus, so your own input ends what emulated input holds there. |
| `holdBlocked` | Why `hold` is false: `user_input` until you have left the window alone for `hold_after_idle`, `user_button` or `user_key` while you hold one, `disabled` by that option, or `x11_focus` for an X11 window that gets no input while you are in another one of its X server. Otherwise `null`. |
| `dnd` | The window is the active window, where a drag-and-drop that you start runs as Hyprland runs any. |
| `privateDnd` | A drag-and-drop that emulated input starts runs privately inside the window. See [Drag-and-drop](#drag-and-drop). |
| `paste` | A text of `clipboard set` can be pasted into the window. False for a window of Hyprland's XWayland while the X clipboard is a copy that you made in an X11 app, and for a window of Wine while your clipboard is a copy that you made in its prefix. See [Clipboard and selections](#clipboard-and-selections). |
| `keyboard` | `x11-focus` for X11 windows not opened with `force`, whose keys depend on the X focus. Otherwise `yes`. |
| `relative` | The plugin delivers relative motion to the window, which `look` sends. Always true. A plugin before relative motion does not report it. |
| `holdBusy` | `wait … since` takes `hold busy`. Always true. A plugin before that option does not report it. |
| `answers` | `wait … since` takes `answers N`. Always true. A plugin before that option does not report it. |
| `answered` | `wait … since` takes `answered`, `at` and `pointer`. Always true. A plugin before these options does not report it. |

`x11` tells what Hyprland's close dispatcher does with the window.
`overrideRedirect` is true for a window that the window manager does not
manage, such as a menu, list or tooltip. `deleteWindow` is true when the
window's `WM_PROTOCOLS` lists `WM_DELETE_WINDOW`, as Hyprland's window manager
last read it. The dispatcher asks such a window to close, and kills the X
client of any other window, which ends its app with all of its windows.

## hyprmasq-input

`hyprmasq-input` connects to a window's socket, checks every action, sends
them in order with person-like pacing, and exits once the plugin has
processed them.

```text
hyprmasq-input --socket PATH [OPTIONS] ACTION...
hyprmasq-input --socket PATH --stream [OPTIONS]
hyprmasq-input --help | --version
```

| Option | Meaning |
| --- | --- |
| `--socket PATH` | The socket that `eis open` printed. Required. |
| `--no-pace` | Leave out the delays that pace input like a person's. `sleep`, `<wait:MS>`, `<settle>` and `sync` still wait, and `hold` still holds. |
| `--json` | Print the outcome as one JSON object on stdout. |
| `--stream` | Take batches of actions as lines on stdin, and stay connected between them. See [Streams](#streams). |
| `--budget MS` | Refuse the actions, before sending anything, if at their pace they cannot end within MS (0 to 3600000) of the start. |
| `--locale NAME` | The target application's locale, such as `pt_BR.UTF-8`, whose Compose table types characters that have no key of their own. Default: the sender's own locale. |
| `--fast-text` | Type long text in fast blocks, and ask on stdout after each whether the application has handled it. See [Long text](#long-text). |
| `-h`, `--help` | Show help and exit. |
| `--version` | Show the version and exit. |

Options come before the first action.

| Action | Meaning |
| --- | --- |
| `move X Y` | Move the pointer to X,Y. Fractions are allowed. |
| `click [BUTTON [COUNT [MODS]]]` | Click BUTTON (default `left`) COUNT times (1 to 3, default 1), holding MODS such as `ctrl+shift`, or `-` for none. |
| `down BUTTON`, `up BUTTON` | Press or release a button. |
| `path N X1 Y1 … XN YN [BUTTON [MODS]]` | Press at the first of N points (2 to 4000), move through the others in steps, release at the last. A drag is `path 2 X1 Y1 X2 Y2`. BUTTON `none` moves without pressing. |
| `look DX DY [BUTTON]` | Move the mouse by DX,DY as relative motion, in steps, as to turn a 3D view. Positive DX turns right and positive DY down, each up to 100000 and not both 0. With BUTTON, hold it where the pointer is meanwhile. BUTTON `none`, the default, holds none, and `auto` the left one, or none after a `sync` whose answer was `N locked`. See [Relative motion](#relative-motion). |
| `scroll DX DY` | Smooth scroll by DX and DY, as a touchpad does. Apps scale it as they like, and some X11 apps ignore it, so prefer `wheel`. Positive DY scrolls down. |
| `wheel DX DY` | Scroll whole wheel notches, -100 to 100 per axis. |
| `key CODE` | Press and release a Linux evdev key code, such as `28` for Enter. |
| `keys CHORD [REPEAT [MS]]` | Press the keys of CHORD together, such as `ctrl+shift+t` or `enter`, 1 to 500 times. With MS, 1 to 80, hold each press for that many milliseconds and leave as long between them, see [Games](#keys-in-games). |
| `hold CHORD MS` | Press the keys of CHORD, keep them pressed for 0 to 3600000 ms, counted from the press of the last key, and release them. An app repeats a held key by itself, at the rate of your keyboard settings. |
| `keydown CHORD`, `keyup CHORD` | Press the keys of CHORD in order, or release them in reverse. They stay down across the actions between, as Space does around a drag that pans. |
| `type TEXT [MS]` | Type text, with [key tags](#key-tags) for keys and waits. MS is that of `keys`. |
| `text TEXT [MS]` | Type TEXT literally, without tags or escapes. MS is that of `keys`. |
| `sleep MS` | Wait 0 to 3600000 ms. |
| `at MS EVENT` | Schedule EVENT for MS ms after the start, 0 to 3600000, beside the actions that run in order. See [Scheduled events](#scheduled-events). |
| `sync MIN MAX` | Once the plugin has processed the N actions before it, print `{"sync":N}` and wait for a line with N on stdin, at least MIN and at most MAX ms (0 ≤ MIN ≤ MAX ≤ 3600000). Lets the caller wait for the window between two actions without ending the run. The line can say `N locked`, which tells a `look` with the button `auto` that the window's app has the pointer locked. |

Buttons are `left`, `right`, `middle` or an evdev code such as `0x113`. Key
names in CHORD and MODS are joined by `+` and ignore case: the modifiers
`ctrl` (`control`), `shift`, `alt` and `super` (`meta`, `win`, `cmd`); `space`,
`enter`, `tab`, `esc`, `backspace`, `delete` (`del`), the arrows, `home`,
`end`, `pageup` and `pagedown`; a single character; or any XKB keysym name
such as `F5` or `XF86AudioMute`. The plus key is `plus`. A chord has at most
9 keys.

```sh
hyprmasq-input --socket "$socket" move 120 40 click text 'hello world' keys enter
hyprmasq-input --socket "$socket" move 200 80 click left 2 keys ctrl+c
hyprmasq-input --socket "$socket" path 2 50 50 300 50 wheel 0 3
hyprmasq-input --socket "$socket" path 4 20 200 120 60 220 60 320 200 left
hyprmasq-input --socket "$socket" hold shift+right 1500
hyprmasq-input --socket "$socket" move 640 360 look 300 0 right
hyprmasq-input --socket "$socket" keydown space path 2 100 100 300 200 keyup space
```

**Checks.** Every action is checked before anything is sent: the syntax
before connecting, then every point against the window's pointer regions and
every key and character against the keymap. A `look` has no point to check,
and is refused with `unsupported` when the plugin offers no relative motion. Any problem fails the whole run
with exit status 2 and nothing sent. Of a path, only the first and last
points are checked. Its steps and points between them that leave the regions
are skipped, as libei would drop them.

**Text.** `type` and `text` use the keymap of Hyprland's active keyboard,
which the plugin sends to the sender. Characters without a key of their own,
such as `^` on a German layout, are typed as a Compose sequence, which the
application turns into the character with the Compose table of its locale.
Pass that locale with `--locale` when it differs from yours.

**Pacing.** Applications can miss input that comes faster than a hand could
send it, so `hyprmasq-input` paces its input unless `--no-pace` is given:

| Input | Pacing |
| --- | --- |
| Between actions | 50 ms |
| Press after motion | at least 30 ms |
| Button held | 50 ms |
| Chords with modifiers | the key 10 ms after its modifiers, held 15 ms, 15 ms apart |
| Typed keys, and a single press with `keys` | held 5 ms, 10 ms apart, 15 ms a key. With `--fast-text`, most keys of long text have 1 ms gaps, see [Long text](#long-text). |
| Repeated plain keys | distinct press/release frames with 1 ms gaps |
| `keys`, `type` and `text` with MS | held MS, MS apart, without `--fast-text`'s blocks |
| Held chords | the last key 10 ms after the keys before it, held for the time given |
| Wheel notches | 20 ms apart, then 20 ms after the last notch |
| Smooth scrolls | 20 ms after each |
| Paths | steps of at most 20 logical pixels, 10 ms apart. A path takes 21 to 2000 steps by its length, so they are shorter under 420 pixels and longer over 40000, and at least one per segment. |
| Looks | steps of at most 10 units, 21 to 2000 by how far the look turns, 10 ms apart, the first at once. A button is held from 50 ms before the first step until 50 ms after the last. |

<a id="keys-in-games"></a>
**Games.** Many games read which keys are down once a frame, so they miss a press
and a release that both come between two frames. In a program that does so, 5
ms were seen in 42 to 67% of the presses at 120 frames a second and in 9 to 20%
at 30, and repeats without MS in hardly any. With 50 ms, at least 197 of 200
were seen down to 30 frames a second, as in `keys esc 1 50`. `hyprmasq-input` does not
know the window, so name the time yourself. `hyprmasq-mcp` does so
[by itself](mcp.md#how-long-keys-are-held).

**Releases.** `hyprmasq-input` leaves nothing pressed. What `down` or
`keydown` pressed and no `up` or `keyup` released comes up after the last
action. A hold lasts until its own release: a chord or a click of a later
action that presses the held key or button again sends no press and no
release of it, so `keydown shift keys shift+a keys b keyup shift` types `AB`.
A second `keydown` or `down` of something held changes nothing, and one
`keyup` or `up` releases it. A `keyup` or an `up` of what is not held sends
nothing. After a failure, and on SIGINT or SIGTERM, it releases every button
and key it holds and exits within about a second. If a sender exits without
releasing, the plugin releases for it.

### Scheduled events

The actions of a run go out one after the other, each when the one before it
has ended. `at MS EVENT` puts an event on a clock instead: it goes out MS ms
after the run started, whatever the actions do meanwhile. So a key can stay
down while a view turns, a button can be held for a set time, and a drag can
rest on its way:

```sh
# Walk forward for 3 s, and turn for 2 s of them.
hyprmasq-input --socket "$socket" at 0 keydown w at 500 look 600 0 2000 at 3000 keyup w
# Press the left button for a second.
hyprmasq-input --socket "$socket" move 200 120 at 0 down left at 1000 up left
# Drag to the edge of a list, rest there for 1.5 s while it scrolls, and drop.
hyprmasq-input --socket "$socket" at 0 move 150 80 at 50 down left \
    at 100 move 150 390 400 at 2000 move 150 300 300 at 2400 up left
```

| Event | Meaning |
| --- | --- |
| `keydown CHORD`, `keyup CHORD` | The keys of CHORD go down in order at that time, or come up in reverse. |
| `down BUTTON`, `up BUTTON` | The button goes down or up where the pointer is. |
| `move X Y [MS] [in W H]` | Without MS, the pointer jumps to X,Y. With MS, it glides there in MS ms from where the scheduled move before it ended, in steps 10 ms apart. The first scheduled move takes no MS. With `in W H`, the move goes out only while the window is W by H logical pixels, see below. |
| `look DX DY [MS]` | Turn by DX,DY as [relative motion](#relative-motion), in steps 10 ms apart, for MS ms or else as long as the action `look` takes. It holds no button: schedule a `down` for one. |
| `wheel DX DY` | Whole notches, 20 ms apart, the first at that time. |
| `scroll DX DY` | A smooth scroll. |

The scheduled events may come in any order and between the actions on the
command line. Those of one time go out in the order they are written. The run
ends when the actions have ended and the last scheduled event has gone out,
and 20 ms after the last scheduled wheel notch, as for `wheel`.
Scheduled events get no pacing: they go out at their times, also with
`--no-pace`, and a press is not held back for the motion before it. A move or
a look that starts before the scheduled move or look before it has ended is
refused, as the pointer is one. An event comes late when the plugin is busy,
and by as long as a pointer that a resize replaced takes to come back. Such a
resize leaves the scheduled events their keys, and their buttons too while the
window has them down, and loses a motion that was on its way.

A point is a place in the window as it was when the point was read, as from a
screenshot, and a resize lays a window out anew. `in W H` names the window's
size at that time, in whole logical pixels: `size` of [`state`](#window-state),
rounded down. When the window has another size by the time the move is due,
the move is skipped, and so are the scheduled presses and scrolls after it,
which would land where the pointer was left. Keys, releases, looks and the
actions go on, and a later move whose size is the window's puts the pointer in
place again. The outcome counts the skipped events in `timeline.skipped`. A
window that only moves keeps its size, so nothing is skipped.

The scheduled events and the actions each release only what they pressed
themselves. While one of them holds a key or a button, the other one's press
of it is not sent, as the app has it down already, and neither is its release,
which waits for the holder's. So a Shift that is scheduled from 0 to 600 ms
stays down through a `keys shift+a` of the actions. A press of the actions
that was not sent is counted in the outcome's `timeline.swallowed`: a `click`
while a scheduled `down` holds its button is no click to the app. A scheduled
press of what the actions hold is not counted, since its key or button stays
down until both let go. The pointer is one too, so a
`move` of the actions during a scheduled drag moves the drag. What the
scheduled events still hold after the last of them comes up at the end of the
run.

### Streams

With `--stream`, `hyprmasq-input` takes no actions on its command line. It
connects, prints `{"ready":true}`, and then runs batches that it reads from
stdin, one line each, until stdin ends. It stays connected between them, so
what the scheduled events hold stays down from one batch to the next. This is
how `hyprmasq-mcp` runs a macro, and how a script holds a button while it
looks at the window and decides where to go:

```sh
exec 3> >(hyprmasq-input --socket "$socket" --stream)
echo 'run 1 - at 0 move 150 80 at 50 down left at 100 move 150 390 300' >&3
sleep 0.5
hyprctl hyprmasq screenshot "$addr" /tmp/mid-drag.png
echo 'run 2 - at 0 move 420 300 300 at 400 up left' >&3
sleep 0.5
exec 3>&-
```

The sender's stdin has to end for the stream to end, so the script keeps the
only descriptor that writes to it. The second glide starts after the first
has ended, or it would be refused.

| Line on stdin | Meaning |
| --- | --- |
| `run ID BUDGET ACTION...` | Run a batch. ID is a number that the batch's outcome repeats. BUDGET is its `--budget` in milliseconds, counted from when the line is taken, or `-` for none. |
| `cancel` | End the batch that runs. Its actions release what they hold, and its outcome is `cancelled`. The scheduled events go on. A `cancel` that comes before the batch of the `run` line before it has started cancels that batch whole: it sends nothing and schedules nothing. |
| `stop` | Drop the scheduled events that are left, also those of a `run` line before it whose batch has not started yet, and release what they hold. A button that a resize is just moving to a new pointer comes up once that pointer has it, and the stop is answered then. |
| `N` or `N locked` | The answer to a `sync`, as without a stream. |

The words of a `run` line are parted by single spaces. In a word, `\s` is a
space, `\n`, `\t` and `\r` a line break, a tab and a carriage return, `\\` a
backslash, and `\0` alone the empty word. One batch runs at a time: a `run`
that comes while another runs is answered with `{"refused":LINE}`. So is a
line of more than 8 MiB or with a NUL byte in it, with its first 80 bytes as
LINE, and nothing of it runs. The scheduled events that still wait are a
million at most, and a batch that would exceed that is refused with
`invalid_arguments`.

The outcome of a batch is one line, the object that `--json` prints with its
`id`. A batch ends when its actions have ended, and does not wait for its
scheduled events: their times count from when the batch is taken, and they go
out beside the batches after it. A batch that fails its checks sends nothing
and leaves the stream as it was. The exit status is 0 when stdin ended or a
signal came, 1 when the connection ended the stream or could not be made, and
2 or 3 for options that are not valid or input that the plugin refuses, as
without a stream.

In a stream, `timeline` tells of the scheduled events of every batch so far:

| Member | Meaning |
| --- | --- |
| `total`, `done` | The scheduled events, without those that a `stop` or a failure dropped, and those that the plugin confirmed whole. |
| `pending` | The events, as they go out in frames, that are still to come. |
| `heldKeys`, `heldButtons` | How many keys and buttons the scheduled events hold. |
| `failedIndex` | In a batch's outcome, the index of its scheduled event that failed its check, or `null`. |
| `swallowed`, `skipped` | As without a stream, counted from the stream's start. |
| `error` | `{"code","message"}` when an event could not be sent, which drops the events that are left and releases what they hold. |

Besides the outcomes, the stream prints a line `{"timeline":{…}}` whenever the
last scheduled event has gone out and the plugin has confirmed it, with
`"stopped":true` after a `stop`. A move that takes time starts where the
scheduled move before it ended, also one of an earlier batch. When the
connection ends the stream, as when the window closes, the plugin pauses
input or a resize replaces the pointer and a scheduled button did not outlast
it, its last line is `{"ended":CODE}`, with `disconnected`, `input_paused`, `device_replaced` or
`stalled`. The end of stdin, a signal and the end of the connection each
release everything.

### Key tags

`type` reads tags in its text. Tags ignore case.

| Tag | Result |
| --- | --- |
| `<enter>`, `<tab>`, `<space>`, `<esc>`, `<backspace>`, `<delete>` | Press that key. |
| `<up>`, `<down>`, `<left>`, `<right>`, `<home>`, `<end>`, `<pageup>`, `<pagedown>` | Press that key. |
| `<F5>`, `<XF86AudioMute>`, … | Press the key of an XKB keysym that does not type a character. |
| `<KEY:COUNT>` | Press a named key or keysym 1 to 500 times, such as `<down:5>`. |
| `<shortcut:MODS+KEY>` | Hold the modifiers around KEY, such as `<shortcut:ctrl+l>`. |
| `<wait:MS>` | Wait 0 to 3600000 ms. |
| `<settle>` | Wait 300 ms. |

`\<` types a literal `<`. Anything else in angle brackets that is not a tag,
such as `<div>`, is typed as it is. An invalid tag, such as `<tab:0>`, fails
the run before anything is sent.

```sh
hyprmasq-input --socket "$socket" type '<shortcut:ctrl+l>https://example.org<enter>'
```

### Long text

At 15 ms a key, a text of 1285 characters takes 19 seconds. With `--fast-text`, a run of at least 64 characters without
a line break, a tab or a character typed through Compose goes in blocks of up to 64 keys with 1 ms gaps, as long as the
caller says that the application keeps up. A block is larger than the one before while the application needs less than
60 ms for the rest of it, and smaller when it needs longer, so it has little left to handle when the text is cut off.
`hyprmasq-mcp` uses the option for the applications that it can tell this of, see [Long text](mcp.md#long-text) there.

The first 16 keys go at the usual pace. Then `hyprmasq-input` prints a question on stdout, such as
`{"typed":1,"events":32,"withinMs":150,"start":true}`: its number, how many key events went out since the application had
last handled them all, and how long it waits for the answer. With `start`, it asks whether the application takes fast
text now and has handled those events. The answer is a line on stdin, `typed 1 ahead` for yes or `typed 1 behind` for no.
A line that is no answer to the question that is open counts for nothing. After a yes, the first block goes out. After
each block comes a question without `start`, whether the application has handled the block, and after a yes to it the
next block.

Without a yes, a block lasts as long as its keys take at 15 ms each. Then 32 keys go at the usual pace, and the next
question has `start` again. After a question with `start` that got no yes, 64 keys go at that pace, and 128 after the
second one in a row. After three of them in a row, or three such blocks, the rest of the run does. So the application never has more than a block of keys to handle beyond those that it would
have at the usual pace, and it has as much time for them by the end of the text, unless it has handled them all.

The last 10 keys go at the usual pace too, so that what follows the text, such as Enter, comes as after any other text.
`paceMs` and `--budget` count every key at the usual pace, and questions with `start` take only what the budget leaves
over. With `--no-pace`, the option does nothing, and `--stream` does not take it.

### Exit status and JSON

| Status | Meaning |
| --- | --- |
| 0 | The plugin confirmed all input, or help or version was printed. |
| 1 | Runtime failure after the start, such as no connection, no devices, paused input, a closed connection, memory exhaustion or a signal. Some input may have been sent. |
| 2 | Invalid arguments, untypable input, an exceeded `--budget` or a `look` to a plugin without relative motion. Nothing was sent. |
| 3 | The plugin refused input to the window, as while another plugin hooks a function that the input needs. Nothing was sent. |

Messages go to stderr as `hyprmasq-input: <message>`. With `--json`, the last
line on stdout is one object:

```json
{"ok":false,"done":1,"total":2,"failedIndex":1,"delivery":"partial","progress":{"keys":39},"compose":null,"error":{"code":"input_paused","message":"the server paused input, so some events were dropped"}}
```

| Field | Meaning |
| --- | --- |
| `done`, `total` | Actions the plugin confirmed, and the number of actions. Scheduled events do not count, see `timeline`. |
| `failedIndex` | 0-based index of the failed action, or `null`, also when only a scheduled event failed. |
| `delivery` | `none`: nothing arrived. `complete`: everything was processed. `partial`: actions before `failedIndex` were processed, the failed one maybe in part, later ones not sent. `uncertain`: the connection ended before the plugin took everything sent. |
| `progress` | For a failed `keys`, `type` or `text`, `{"keys":N}`: the key presses the plugin processed, or with delivery `uncertain`, the key presses sent, some of which may not have arrived. |
| `paceMs` | With `--budget`: how long the actions take at least at their pace, or until the last scheduled event, whichever is longer. |
| `timeline` | With scheduled events: `{"total","done","failedIndex","swallowed","skipped"}`. `total` is their number and `done` those that the plugin confirmed whole, also the skipped ones. `failedIndex` is the 0-based index, among the scheduled events in the order they are written, of the one that failed its check, or `null`. `swallowed` counts the presses that were not sent because the other of the actions and the scheduled events held the key or the button. `skipped` counts the moves that were not sent because the window no longer had the size they name, each step of a move that takes time, and the presses and scrolls after them. |
| `compose` | `{"locale":L,"requested":R}` when a character was typed through Compose, otherwise `null`. |
| `error` | `{"code","message"}` or `null`. |

| `error.code` | Meaning |
| --- | --- |
| `invalid_arguments` | An option, action, point or key name is invalid. |
| `cannot_type` | The keymap cannot produce a character, key or modifier. |
| `too_long` | The actions take longer than `--budget`. |
| `unsupported` | The actions have a `look`, and the plugin offers no relative motion: it is older than `hyprmasq-input`. Nothing was sent. |
| `connect_failed` | The socket cannot be reached. |
| `no_devices` | The plugin offered no pointer and keyboard, removed one, or sent no usable keymap. |
| `input_paused` | The plugin paused input: you held a button or key in a window of the same Wayland connection for over a second, or for an X11 window another window of its X server has the focus. `state`'s `lastPause` says which. |
| `unconfirmed` | The plugin closed the connection, replaced the pointer while events were unconfirmed, or stopped answering. |
| `hook_held` | The plugin refused input to the window: another plugin hooks a function that the input needs, which the message names, in a way that hyprmasq cannot share. Nothing was sent. See [Other plugins](#other-plugins). |
| `cancelled` | SIGINT or SIGTERM stopped the run. |
| `too_many_held`, `out_of_memory` | Too many keys or buttons held at once, or memory exhaustion. |

"Processed" means the plugin delivered the events to the window, not that the
application handled them. Input can close its own window, such as Ctrl+D in a
shell. When the action that closed it was the last one and the plugin
confirmed it, the run still succeeds.

### Other libei senders

The socket is a standard EIS endpoint: any libei sender can connect with
`ei_setup_backend_socket()`. The plugin offers one seat with an absolute
pointer, whose first region is the window at its logical size from 0,0, and a
keyboard with the keymap of Hyprland's active keyboard. The pointer device
also sends relative motion for a sender that binds the seat's relative pointer
capability, see [Relative motion](#relative-motion). One sender is
connected at a time, and a new one replaces the previous one. The pointer's
other regions reach right of and below the window, as far as its monitor is
wide and high. The pointer device is replaced when the window is resized, or
moves to a monitor of another size. Input that was on its way to the old one
is dropped. The buttons that the sender holds stay down, and the new device's
name ends in `buttons kept`: its sender presses them on it again, which the
plugin takes for nothing new, and releases them when it likes. The pointer
stays on the window, as near to its place as the new size lets it, and so
does a pointer lock. The buttons are kept only while the window has all of
them down. They come up, and the new device's name says nothing of them, when
the resize cancels a private drag, when the pointer's return to your window
on the same connection has released them, and when a press or a release was
on its way.
`hyprmasq-input` carries on for its [scheduled events](#scheduled-events)
on a device that kept the buttons, and ends them otherwise. Its actions stop, with
`unconfirmed`, when they held a button or had input on its way. A window that
moves on its monitor keeps its pointer device. Reconnect after a keymap
change. When the plugin refuses input to the window, it offers a seat without
capabilities instead, named `hyprmasq refused <code>: <message>`, such as
`hyprmasq refused hook_held: another plugin hooks …`, and closes the
connection.

## hyprmasq-launch

`hyprmasq-launch` starts an application on a hidden workspace and prints the
address of its first window. The visible workspace and your focus stay as
they are.

```text
hyprmasq-launch [OPTIONS] [--] COMMAND [ARG...]
hyprmasq-launch --help | --version
```

| Option | Default | Meaning |
| --- | --- | --- |
| `--workspace NAME` | `hyprmasq` | Workspace for the windows: a name of letters, digits, `_`, `.` and `-`, or the number of a numbered workspace. |
| `--timeout SECONDS` | `30` | How long to wait for a window, a positive whole number up to 2147483647. |
| `--` | | End of options. The rest is the command. |
| `-h`, `--help` | | Show help and exit. |
| `--version` | | Show the version and exit. |

| Status | Meaning |
| --- | --- |
| 0 | A window address, help or version was printed on stdout. |
| 1 | The launch failed, the compositor's reply was invalid, the command exited without a window, or no window appeared in time. |
| 2 | Invalid arguments. |

```sh
addr=$(hyprmasq-launch -- foot -T scratch)
addr=$(hyprmasq-launch --workspace tests --timeout 60 -- firefox --new-instance -P test)
```

The plugin runs the command through Hyprland under `hyprmasq-reaper`, and a
window belongs to the launch when its process is the launched process or one
of its descendants. Windows created within a minute of the launch open
silently on the workspace. Applications that hand the request to an instance
that is already running, such as a `footclient` or an open browser, or that
D-Bus starts, open the window from a process outside the launch, and the
launch fails. Start them as a separate instance. `hyprmasq-launch` needs
`hyprctl` and `jq` on `PATH`, and the Nix package brings `jq`.

The launch waits for as long as any process of the command runs, up to the
timeout, so a launcher that forks the application away and exits does not
end it. Once the last one has exited, no window can come any more, and the
launch fails at once and prints the command's exit status, such as 127 for a
program that Hyprland's `PATH` does not have.

An X11 splash screen, such as LibreOffice's, is passed over for the next
window. When none opens within 10 s or before the timeout, the launcher prints
the splash screen's address. When the splash screen closes and none opens
within 5 s of that, the launch fails. The launcher does not wait for a window
to settle, so unlike [`launch`](mcp.md#splash-screens) of `hyprmasq-mcp` it
prints the address of a Wayland splash screen, such as Inkscape's.

The plugin finds `hyprmasq-reaper` next to `hyprmasq.so`, in `../libexec`
relative to it, or on `PATH`. Without it, the windows of an application whose
launcher forks and exits open on your workspace, and Hyprland's log has a
warning.

## Input delivery

The plugin sends events straight to the target window's Wayland objects. The
real cursor, the focused window and the active workspace do not change. A
click brings the window keyboard focus with it, as Hyprland's click-to-focus
does.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="hidden-workspace.png">
  <img src="hidden-workspace.gif" alt="Trip notes appear in Neovim as hyprmasq enters six expenses in LibreOffice Calc and clicks Sum. Calc shows a total of 525 euros.">
</picture>

*Two workspaces shown side by side. A script types in the focused Neovim
window while hyprmasq sends input to Calc on a hidden workspace.*

**Hidden windows.** Hyprland sends no frame callbacks to windows it does not
render, and many applications stop drawing without them. Hyprland renders
nothing on a monitor that DPMS turned off, or while the session is on another
VT, so the plugin treats the windows of visible workspaces as hidden then. It
does the same with a window that something covers on a visible workspace: an
inactive tab of a group, a window behind a full-screen or maximized one, one
that the monocle layout does not show, and one on a special workspace while
another one is open. A window that Hyprland draws, also under a floating one or
during an animation, gets its frame callbacks from Hyprland alone. The plugin
sends a hidden target frame callbacks every 16 ms while a sender is connected
with its devices, also before its first input and while it only sleeps, for
about a second after the last input, and during a `wait … since`. Vulkan apps
such as mpv often ask with `wp_fifo_v1` that each frame shows only once a
monitor has presented the one before, and a monitor whose picture does not
change presents nothing. So with the frame callbacks, the plugin also releases
one such frame, and a screenshot of a hidden window shows the last one that the
app has drawn. A covered app that does not listen to the monitors (`wl_output`)
is left alone: Hyprland would hold back none of its later frames, so that it
could go on drawing without a limit. It may stand still until it is shown.
Another target that draws a change on its own after that, such as output
that a terminal prints, then waits for the next, and `state` and screenshots say
`outdated`. Hyprland also tells the windows of hidden
workspaces that they are suspended, and some applications, such as Qt ones,
then draw nothing at all, neither input nor a new size. For as long as the
target gets frame callbacks, the plugin keeps Hyprland from telling it, and
then tells it Hyprland's state again, a second after a wait that ended by
itself. A sender that stays connected with its devices keeps the target awake
for as long as it stays. A woken application may redraw once, also when the
input changed nothing. X11 windows have no such state, and neither have the
windows of clients that bind `xdg_wm_base` below version 6.

**Popups.** Pointer input over an open popup of the target reaches the popup.
A popup that asks to take the pointer and keys, such as a menu or a dropdown's
list, closes when a click comes outside it, and many apps, such as Qt ones,
give that click to nothing else, as they do with your own click. Input that
closes a popup can also open another one: a Qt dropdown with the platform
theme of GTK closes its list on Enter and opens it again on the press of the
same key. `popups` in the [window state](#window-state) tells what is open.
`hyprmasq-input` sends what it is given, and `hyprmasq-mcp` holds back such a
click, see [act](mcp.md#a-press-outside-an-open-popup).

**Idle.** Hyprland restarts the idle timers of idle clients such as hypridle
whenever a window maps, unmaps or takes the focus, which those clients take for
activity: hypridle runs its `on-resume` commands, such as turning the monitors
back on. The plugin keeps Hyprland from doing so unless an idle inhibitor
comes or goes, so launching and closing windows on hidden workspaces leaves
monitors that DPMS turned off dark. The plugin's input never counts as
activity, and never turns monitors on through `misc:key_press_enables_dpms`
or `misc:mouse_move_enables_dpms`: it reaches the window without passing
through Hyprland's input devices.

**Shared connections.** Two windows of one program, such as two windows of one
browser, can share a Wayland connection, and a connection has one keyboard and
pointer focus. When the target shares a connection with your window, the
plugin lends the target the connection's focus for each input frame and gives
it back before your next input. Your own keys and clicks always reach your
window. A connection also has one set of modifiers, which apps apply to all of
its pointer input. The target's clicks, scrolls and drags come with the
sender's modifiers, and the connection gets yours back right after each of
their frames, before your next key, while your window keeps the keyboard
focus. So a Shift or Ctrl that you hold while you type does not turn a click
of the sender's into a Shift- or Ctrl-click, or its scroll into a zoom. A
shortcut the app runs more than a quarter of a second late may run in your
window or not at all. A separate instance of the app avoids this. After a
shortcut, a function key or Shift+Insert, the target keeps the focus and the
agent clipboard for that quarter of a second, also when it is the window you
have focused, unless your own input comes first: an app such as Chromium
reads the clipboard of a paste after the key, and would otherwise read yours. While you
hold a button or key in a window of the target's connection, emulated input
waits, and after a second it pauses with `input_paused`.

The target has the pointer for the moment of each input frame only, and your
pointer is back in the same instant, also while you move it. A scroll counts
all the same: the plugin ends the `wl_pointer` frame of the pointer's enter
before it sends the wheel. GTK, and Firefox with it, hands on one of the two
when they share a frame, and would keep the wheel.

### In the window you are using

The window with your keyboard or pointer focus, and any other window on its
Wayland connection, can take a whole drag too: a stroke in a paint program, a
slider, a text selection, a key held for a time or a click with a modifier.
The app has one pointer and one keyboard, so the plugin borrows them for as
long as the button or key is down, and only while you leave them alone:

- It starts once you have not moved, clicked, scrolled, touched or typed
  there for half a second, which `plugin:hyprmasq:hold_after_idle` sets. A
  pointer that only rests on the window does not count as use, and neither
  does input to other apps.
- Your first motion, click, scroll, touch or key ends it at once. The button or
  key comes up, your pointer or keyboard is back, and only then does your input
  go to the app, whole and without the sender's modifiers.
- A stroke that you end this way stays as far as it got, and a control that was
  dragged stays where it was: a button cannot come up without the app taking
  it for a release. The plugin then pauses the socket, `hyprmasq-input` stops
  with `input_paused`, and `lastPause` is `user_input`.

While you are at work there, `hold` is false and `holdBlocked` says why. Single
clicks, typing and shortcuts still go through, also beside your motion. They
come without a change of the keyboard focus when the window has yours already,
so a field that selects its text when it gets the focus keeps what was typed. A
sender that holds a button or key all the same is paused after a moment, or
gets a click for its press and is paused at its next motion. A change of the
focus that ends a held button or key, as when you switch windows, pauses the
socket with `focus_change`, also for a hidden window without a lease.

A window that opens or closes meanwhile makes Hyprland send the app motion to
where your pointer rests. The plugin keeps that from the app while it has the
pointer, so a stroke is not pulled there.

### New windows

A window that an app opens in response to emulated input, such as a dialog, a
popup or a file chooser, opens silently on the workspace of the window it
came from, without your focus. The plugin decides this from the new window's
parent, or else from the window of the same app that emulated input reached
in the last 5 seconds. The apps behind one xwayland-satellite share its
connection and process, so a window of theirs without a parent opens as
usual, possibly on your workspace. When your own input to that window or app
is newer, the window is yours and opens as usual.

A window of another app that a driven app starts for emulated input, as a
mail client opens a link in the browser, opens the same way, on the workspace
of the window that got the input. The plugin knows it by the xdg-activation
token that the driven app asks for, and that launchers such as GIO pass to the
new app in `XDG_ACTIVATION_TOKEN` and `DESKTOP_STARTUP_ID`. A token whose
request names the serial of an event of emulated input is the agent's. Not
every app names the event it answers: Firefox and Thunderbird name the last
keyboard focus that you gave them, however old. For such a token, the app's
input decides as for a window that it opens itself: the token is the agent's
when emulated input reached the app in the last 5 seconds, unless it names an
event that the app got after that input, which is yours. Either way, it is
yours when a click or shortcut of yours in the app came after the agent's input
and before the app asked for the token, or your own input to the window that
got the agent's input came after it and before the new window was created. A
click elsewhere in the app once the token exists leaves it the agent's, since
the app asked for it before.

The new app presents the token for its window. A Wayland app such as
Chromium on Wayland presents it with xdg-activation before the window maps,
and an X11 app such as Chromium on X11 or a GTK app names it in the window's
`_NET_STARTUP_ID`, which the plugin reads as the window maps. The first
window, within 30 seconds, that presents the agent's token is placed, and
Hyprland neither marks it urgent nor activates it for that token. Your own
later input to the window that got the agent's input makes it yours. A
window that presents a token only after it mapped, an app that presents none,
such as xterm, and a link that opens in a browser that is already running,
which passes the link to its running process, open as usual.

Placed windows float, centered, at the size the app asks for. `state`'s
`source` says what the plugin found: `placed` true, or false with a `reason`
of `user_input`, `disabled` or `workspace`.

A driven Wayland window that asks for activation is only marked urgent, so it
cannot take your focus or switch your workspace. Hyprland itself refuses an
activation request that names no input the app got, such as foot's for its
bell, and spends the input serial of every request, also one the plugin
ignores, so an xwayland-satellite app can activate itself again only after
you type in or enter one of its windows. Set `place_new_windows` to
false to let Hyprland place windows that input opens. Launched windows stay
placed.

### Clipboard and selections

What a driven Wayland app copies or selects through emulated input goes to an
agent clipboard and agent primary selection. They never become your
clipboard or primary selection, and paste only in apps that emulated input
reaches, so an agent can copy in one hidden app and paste in another. Until
the agent has copied something, a paste through emulated input pastes
nothing, not your clipboard. The data passes from app to app, and the compositor
reads it only when asked for a copy's text.

Since no program outside can read the agent clipboard, `hyprctl hyprmasq
clipboard` names the last copy that an app made it through emulated input, by
a serial and the pid of its app, and `hyprctl hyprmasq clipboard read <copy>
<max-bytes>` asks that app for the copy's text, as a paste does: through a pipe
that the plugin reads off Hyprland's main thread, for at most a second. Anyone
who can run `hyprctl` can read the agent's copy that way, as they can take
screenshots of the windows it was copied from. `hyprmasq-mcp`'s `act` returns
the text of a copy that its window's app made, see
[Copying](mcp.md#copying).

An app that made the agent's copy takes itself for the clipboard's owner, and
Chromium, Electron, GTK and other toolkits then paste their own copy rather
than the clipboard the compositor offers. So that such an app never pastes the
agent's copy for you, your input to it, a key, a button or the keyboard focus,
ends the agent's clipboard before the input arrives: the app's copy gets a
cancel and then your clipboard, and the agent's next paste pastes nothing until
it copies again. The agent's primary selection stays, as GTK drops a text
selection whose source gets a cancel.

`hyprctl hyprmasq clipboard set <text-hex>` makes a text the agent's clipboard.
The plugin holds that text and writes it into the pipe of each paste, without
blocking the compositor. It sets neither your clipboard nor the agent's
primary selection. Anyone who can run `hyprctl` can set the agent's clipboard.
`hyprctl hyprmasq clipboard` reports how many pastes asked for that text, how
many of them have ended, and how many of these got all of it rather than being
cut off by an app that closed its pipe, an error or a 30 s timeout. A script
can wait for a paste to arrive before its next input. `hyprmasq-mcp`'s `paste` action uses both.

X11 apps of one X server share that server's selections: a driven X11 app of
Hyprland's XWayland can paste your clipboard, and what it copies stays in that
X server, where your X11 apps of the same server can paste it. It ends there
once your keyboard focus moves to any X11 window while your clipboard is from a
Wayland app, or once you press a key or a button in the app that the agent
copied in: Hyprland then owns the X clipboard again, for your Wayland
clipboard. Once your input to that app has ended the copy, the agent's Ctrl+V
in it pastes nothing until `clipboard set` gives a text to an X11 window, an
X11 app copies, or the window's socket closes. If the agent's copy replaced one
that you had made in an X11 app, your clipboard is empty then.

To paste a text into an X11 window, give its address, as in `hyprctl hyprmasq
clipboard set <text-hex> <addr>`. The window needs an open socket, and the
text has at most 65536 bytes. Hyprland's window manager owns the X clipboard
on behalf of your Wayland clipboard, and each request for it names the window
that asks. So the plugin answers the requests of that window's process with
the text, in `UTF8_STRING`, `TEXT` and, for ASCII, `STRING`, and leaves those
of every other X11 app to Hyprland. Your key, button or touch in that app
gives it your clipboard back until the next emulated input. This lasts until
the agent's clipboard changes, the window's socket closes or an X11 app
copies. A copy that the agent made in an X11 app ends with it, as any next
copy ends the last. A copy that you made in an X11 app never does: only its
app holds it and nothing could give it back, so the command fails with
`unsupported`, and the window's `paste` capability is false until you copy
something in a Wayland app or the X11 app exits.

The processes of a Wine prefix are one app here. Its desktop process reads
and writes the clipboard for all of them, on X11 as an X client of its own and
on Wayland through data-control, which gives clipboard managers your clipboard
whatever has the focus. The plugin tells the processes of a prefix by their
pipes to its Wine server, which it looks up when a socket opens for a window of
Wine. While emulated input is in a window of the prefix, the desktop process
has the agent's clipboard instead of yours, and what it copies is the agent's.
Your focus on a window of the prefix gives it yours back. The prefix has one
clipboard, so a copy that you made there stays in it for the agent too, and the
window's `paste` capability is false meanwhile. Give the window's address to
`clipboard set` for Wine on Wayland as well, so that Wine has the text before
the keys that paste it. The reply comes 50 ms later then.

### Drag-and-drop

A `path` with a button, from `hyprmasq-input` or `act`, starts an app's
drag-and-drop as a hand's drag does. A drag-and-drop that emulated input
starts never runs through Hyprland's drag, which would follow your pointer
until you click, also not in the active window.
When `privateDnd` is true, it runs as a private drag inside the window's own
app: it follows the emulated pointer, drops only on that window's own
surfaces, and passes the data from the app to itself. Your pointer, touch or
focus reaching the app cancels it. Otherwise the plugin cancels the drag, and
the app sees a drop that nothing accepted. `state`'s `drag` records the last
drag's `phase` (`active`, `dropped`, `finished`, `cancelled` or
`unconfirmed`), whether it ran `private`, the `reason` of a cancel, and
counters. Screenshots do not show the drag icon.

### Relative motion

Apps turn a 3D view, such as a game's camera, by the mouse's relative motion,
which they read while they hold a pointer lock: the pointer is hidden and
stays where it is. Hyprland
sends relative motion only to the app with your pointer focus, and grants a
lock only to the window with your focus. So the plugin sends a `look`'s
relative motion to the target's relative pointers itself. While the emulated
pointer is on the target, it also grants the lock that the target's app asks
for, and ends it when that pointer leaves: with a [focus lease](#focus-lease),
the lock lasts as long as the lease. Hyprland keeps track of the lock of your
focus by itself and does not take this one for it, so your pointer stays free.
Apps such as Chromium listen for relative motion only once their lock is
granted. One that asks for its lock later than a second after the input gets
it within 100 ms while a lease keeps the pointer on the window, and otherwise
with the next pointer input.

While the lock holds, a `look` arrives as relative motion alone, motion to a
point is dropped, since a locked pointer does not move, and a click presses
where the pointer is locked. A lock that the app asked for before the emulated
pointer was on its window, as a game asks for one as it starts, holds from
where the pointer enters, as a mouse's does: the first move or click goes to
its point, and the lock holds the pointer there. While the app has asked for
no lock, the pointer moves by as much as the look turns, as a mouse moves it,
and stops at the edge of the window while the relative motion goes on. So a
look with a button is a drag to an app that turns its view by dragging, and
turns the view of one that locks the pointer while the button is down, from
the moment it asks for the lock. The deltas are not accelerated, and reach the
app as they were sent: a look of a whole distance comes in whole steps, as a
mouse counts, and one with a fraction in the 256ths that Wayland sends.

On the Wayland connection of the window with your pointer focus, the emulated
pointer leaves the target after every frame that holds no button, so the
plugin grants no lock there. In the active window, Hyprland itself grants the
lock that the app asks for, and with it locks your pointer until the app lets
go of it. The app still gets relative motion alone once it
has asked for a lock, which is all that XWayland needs: it asks for a lock
when an X11 app hides and confines the pointer, and forwards the relative
motion as raw motion. Relative motion to an X11 window takes the X focus, as a
click does. `state`'s `pointer` tells what the app has asked for.

### Wine windows on Wayland

Wine's Wayland driver, which Proton uses with `PROTON_ENABLE_WAYLAND=1`, tells
the window's own thread that it has the keyboard focus, and the thread then
makes it Windows' foreground window. A game does that once per frame. Keys and
raw mouse input that come sooner are lost or go to the window that was in
front before. Proton 11 takes the foreground away with every loss of the focus,
so there it concerns the first input after each break.

So the plugin gives such a window the keyboard focus and waits 100 ms before
the first key, button press or relative motion. The input after it keeps the
sender's timing, so a short tap stays as long as it was. There is no wait while
the window still has the emulated focus, which a [focus lease](#focus-lease)
keeps between inputs, and none for windows of other apps or for Wine on X11.
Absolute motion and scrolls give no keyboard focus and do not wait. A game that
draws fewer than about ten frames a second can still miss the first key.

A Wine prefix has one foreground window. So after input to another window of
the prefix, or your own focus there, the next key, press or relative motion
waits again, also under a lease. Senders to two such windows wait for each
other.

When you are in another window of the same Wine process, the target keeps the
keyboard focus for a quarter of a second after each key, so that a text waits
only once. Your own key takes the focus back first. While you go on typing
there, the emulated keys wait, and after a second they pause with
`input_paused`. Wine gives keys that it has not handled yet to the window in
front, so what arrives within a frame of such a change can reach the other of
the two windows.

### X11 windows

Screenshots and input work for windows of Hyprland's XWayland and of
xwayland-satellite. All X11 windows of one X server share one Wayland
connection, and X routes keys by X focus and pointer input by the stacking
order. So the plugin moves X focus to the target for the input and back
afterwards, and for each pointer frame puts the X windows above the target
below it and back, all but the menus of the target's app.
While the target has X focus, `_NET_ACTIVE_WINDOW` names it too, as Wine takes
keys only for the window named there.

**Menus and lists.** X11 toolkits such as GTK 3, Tk and Chromium open menus,
dropdown lists and the popup of a `<select>` in windows of their own, which
`hyprmasq-mcp` reports as new windows. With Hyprland's XWayland, a click opens
them, and a click in the menu's own window, or in the app's window where the
menu lies over it, picks an item. So does a press, a drag onto the item and
the release. While the app has a menu open, an override-redirect window of
the menu, popup menu, dropdown menu or combo type, X focus stays with its
window after input pauses, since Chromium closes its menus once its window
loses X focus. It goes back once the menu closes, when the socket closes, or
when you put the keyboard focus on an X11 window of the same X server. Input
to the menu's own window leaves X focus with the app's window. Escape sent to
the menu's window, or a click in the app's window outside the menu, dismisses
it. Do not close a menu with Hyprland's close dispatcher. It kills the X
client of a menu that takes no `WM_DELETE_WINDOW`, which ends the whole app,
and GTK 3 answers the request by destroying the menu under its combo box,
which crashes the app once the combo box opens again. `hyprmasq-mcp`'s
`close` refuses menus, see
`x11` in [Window state](#window-state).

**Scrolling.** XInput 2 clients, such as GTK 3 and Chromium, turn a scroll into
the difference of a scroll valuator from the value they saw last, and forget
that value when the pointer enters a window and when the device that sends
the pointer's events changes, as it does between motion and a scroll in
Hyprland's XWayland. So before the first scroll after other pointer input, the
plugin sends the X server a scroll of 0 in a frame before it, which those
clients take for the value to count from. `hyprmasq-input` also waits 20 ms
after the last wheel notch, and after a smooth scroll, before it ends. XWayland
queues scroll motion but handles the pointer's leave at the sender's end at
once, and without that wait the last scroll can reach the X root window
instead of the app. The wait is a
matter of timing, not an acknowledgement from XWayland, and `--no-pace` skips
it. Another case remains: when another X11 window of the same X server lies
over the target where the pointer is, the restacking for each frame tells the
app that the pointer entered again, and only the first notch of a scroll
counts.

To keep this from misrouting your typing, input to an X11 window is delivered
only while the active window is a Wayland window, the target itself, or an
X11 window of another X server. Otherwise the plugin drops the input and
pauses the socket, and `hyprmasq-input` stops with `input_paused`. It also
pauses for half a second when XWayland does not answer within 25 ms, or has
not read what the plugin sent it before.
`eis open <addr> force` skips the check and switches X focus within each
input frame. Use it only when you are not typing into another X11 window of
the same server yourself. X11 windows cannot hold a lease.

## Configuration

The plugin registers these options after it is loaded:

| Option | Type | Default | Effect |
| --- | --- | --- | --- |
| `plugin:hyprmasq:virtual_cursor` | bool | `true` | Draw a light-blue copy of your cursor, with a ripple for each click, where emulated pointer input lands on a visible workspace. Screenshots never include it. |
| `plugin:hyprmasq:virtual_cursor_color` | color | `rgb(6ec6ff)` | Color of the virtual cursor and ripples. An alpha, as in `rgba(6ec6ffaa)`, makes it translucent. |
| `plugin:hyprmasq:virtual_cursor_timeout` | int | `3000` | Milliseconds after the last pointer input before the cursor fades, 0 to 86400000. A lease keeps it visible. |
| `plugin:hyprmasq:hold_after_idle` | int | `500` | Milliseconds you leave a window alone before emulated input may hold a button or key in it, 0 to 3600000, or `-1` for never. See [In the window you are using](#in-the-window-you-are-using). |
| `plugin:hyprmasq:place_new_windows` | bool | `true` | Open windows that emulated input opens on the workspace of the window they came from, without focus. See [New windows](#new-windows). |

In `hyprland.lua`:

```lua
hl.config({
  plugin = {
    hyprmasq = {
      virtual_cursor = true,
      virtual_cursor_color = "rgb(6ec6ff)",
      virtual_cursor_timeout = 3000,
      hold_after_idle = 500,
      place_new_windows = true,
    },
  },
})
```

## Other plugins

Hyprland's hook system takes one hook for a function, and refuses a second.
hyprmasq shares a function that another plugin has hooked: its hook joins the
other, and every call runs through both, the newer hook first and then the
older, which passes it on to Hyprland. hyprmasq's hook joins without changing
the function or the other plugin's hook, and leaves again without taking the
other out. Another plugin that sends input to windows without moving your
focus needs the same functions as hyprmasq. One that shares hooks the same
way joins hyprmasq's hooks alike, and the two install and remove theirs in
any order.
Neither plugin calls the other: what they share is in Hyprland's hook system.

Each hook still acts only on its own windows, so two plugins that drive
windows of different apps do not meet. Two that drive windows of one app at
once share that app's one keyboard and pointer state, and may disturb each
other's input there.

A plugin that knows nothing of shared hooks cannot hook a function while
hyprmasq's hook is in, since Hyprland refuses it. So hyprmasq hooks the
functions of most of its features only while the feature is in use. When such
a plugin removes its own hook, or Hyprland unloads a plugin by force, Hyprland
puts the function back as it was built, which takes hyprmasq's hook of it out
too. hyprmasq installs it again at the next sender, lease or other use of the
feature. Until then the function runs without hyprmasq's hook: a leased
window loses its emulated focus when your focus changes, for example.

A feature is refused, with code `hook_held` and a message that names the
function, only where another plugin's hook cannot be joined: one that is not
of Hyprland's hook system, or whose code is not as that system leaves it. The
rest of hyprmasq works on. hyprmasq also loads while another plugin holds one
of its functions: a load fails on the build check and on a hooked function
that the running Hyprland does not have, not on another plugin's hook. The
hooks are in groups, which go in all or nothing. Uses of a group by several
windows, senders and agents share one install, and the group goes once the
last of them has ended.

| Group | Installed | Functions | While another plugin holds one that cannot be shared |
| --- | --- | --- | --- |
| `input` | From a sender's connection to any socket, or the start of a lease, until no socket has a sender or a lease, every window has given back its emulated focus, and a second has passed since the last input | `CXDGShellProtocol::addOrStartGrab`, `CWLDataDeviceProtocol::initiateDrag`, `Desktop::View::CWindow::activate`, `Desktop::View::CWindowPresentation::updateDecorations`, and of `CSeatManager` `setKeyboardFocus`, `setPointerFocus`, `sendKeyboardKey`, `sendKeyboardMods`, `sendPointerMotion`, `sendPointerButton` and `sendTouchDown` | A sender is refused before anything is sent: `hyprmasq-input` exits with status 3 and `hook_held`. A lease is refused with `hook_held`. |
| `x11-input` | The same, for the sockets of X11 windows, of Hyprland's XWayland or of xwayland-satellite, and until half a second after the X focus has gone back | `CXWM::activateSurface`, `CXWM::handleFocusIn`, `CXWM::setClipboardToWayland`, `CXWM::handleSelectionXFixesNotify`, `Desktop::View::CWindow::onActivationRequest`, `Desktop::CFocusState::rawWindowFocus` | Input to X11 windows is refused the same way. Input to Wayland windows goes on. |
| `x11-selection` | From the agent's input to an X11 window of Hyprland's XWayland until your own input to one, or until no socket is open on one, since an app may take a selection long after the input, and while an X selection that the agent's input made stays the agent's, whichever agent made it | `CXWM::setClipboardToWayland`, `CXWM::handleSelectionXFixesNotify` | Installed with `x11-input`, which input to X11 windows needs. |
| `x11-paste` | From a `clipboard set` for an X11 window until the agent clipboard changes, and from your input to an X11 app that ends the agent's copy there until the next `clipboard set` for an X11 window. Either ends when the window's socket closes, or an X11 app copies or clears the X clipboard | `CXWM::setClipboardToWayland`, `CXWM::handleSelectionXFixesNotify`, `CXWM::handleSelectionRequest` | `clipboard set` for an X11 window is refused with `hook_held`, and changes nothing. Pastes into Wayland windows go on. After your input has ended the agent's copy in an X11 app, the agent's Ctrl+V there may paste your clipboard. |
| `clipboard` | While the agent clipboard is a copy that an app made, or with `x11-paste` | `CSeatManager::sendTouchDown` | Your touch ends the agent's copy in its app only once Hyprland has sent the touch, so an app that pastes on a touch may paste the agent's copy. |
| `launch` | From a `launch` until no window that the plugin placed lives and a minute has passed since the last launch | `Desktop::View::CWindow::activate` | `launch` is refused with `hook_held` before anything starts. A window that emulated input opens is placed, but may take your focus by asking for activation. |
| `suspension` | While a hidden window is driven or a `wait … since` waits on it, and for a second after such a wait ended by itself | `CXDGToplevelResource::setSuspeneded` | Hidden windows are told that they are suspended, as without hyprmasq. |
| `placement` | From the load | `Desktop::Rule::CWindowRuleApplicator::readStaticRules` | Windows that emulated input opens open where Hyprland puts them. |
| `idle` | From the load | `CIdleNotifyProtocol::setInhibit` | Windows that map and unmap restart idle timers, as without hyprmasq. |
| `plugin-calls` | From the load | `invokeHyprctlCommand` | A `screenshot` or `wait` that another plugin calls through `HyprlandAPI::invokeHyprctlCommand` gets Hyprland's `deferred response unavailable for in-process invocation`. |

The last three stay for the plugin's lifetime, because what they act on comes
at any time: a window that emulated input opened can map long after the
input, any window's map or unmap restarts idle timers, and other plugins call
when they like. When another plugin holds one at the load, a notification
says which feature is off until hyprmasq loads again.

The second after input covers apps that answer it with a popup, an activation
request or a new window after the sender has gone, such as a menu that a
click opens. The agent clipboard follows your keys, buttons and focus through
Hyprland's input events, which need no hook, so it works the same while the
groups are out. Hyprland tells which app a touch reaches only after its event,
so the `clipboard` group ends an app's own copy before your touch reaches it.

Hyprland takes memory for each hook it installs and never frees it, also
once the hook is removed. hyprmasq hooks each function that way once per
load, and installs it again later with that same memory, so groups that go in
and out over weeks take no more memory than hooks that stay. Should a
Hyprland reuse that memory for another hook, hyprmasq finds it changed before
it installs the hook again, and refuses the feature with code `internal`,
which `hooks` shows.

`hyprctl hyprmasq hooks` lists the groups, one line each, such as
`input on demand, not installed`, or
`input on demand, installed, shared with another plugin` while another
plugin hooks one of the group's functions too. In JSON, `onDemand`,
`installed`, `shared`, `claims`, the uses that keep the group installed,
`installs`, how often it went in since the load, `functions`, and `refused`,
the `code` and `message` of the last refused install if none succeeded since,
or `null`. `calls` and `chain` have a number for each of `functions`, in the
same order: how often hyprmasq's hook of the function ran since the load, and
how many hooks the function's calls run through now, hyprmasq's and other
plugins'. `chain` is 0 for a function that no plugin hooks, also for one whose
hook the removal of another plugin's hook took out, and for one whose hooks
hyprmasq cannot read, as during a `hook_held` refusal.

## Security model

hyprmasq keeps automation out of your way. It is not a security boundary
between you and the agent or script that drives your windows.

- A socket exists only after `eis open`, which `hyprmasq-mcp` also runs for
  every window it captures or acts on. It lives at
  `$XDG_RUNTIME_DIR/hyprmasq/<instance>/<addr>.eis`, where `<instance>` is
  `$HYPRLAND_INSTANCE_SIGNATURE` without its leading commit hash. Both
  directories must be owned by you with mode `0700`, and the socket is `0600`.
  There is no network listener.
- `hyprmasq-mcp` keeps its shots in `mcp/<pid>/` and its lock files in the
  instance's directory. It holds every directory from `$XDG_RUNTIME_DIR` down
  to them to the same rule and creates missing ones with mode `0700`. It
  refuses a symlink on the way or at a lock file, and a lock file that is not
  a regular file of yours without access for its group and others.
- Anyone who can connect to a window's socket controls that window, for
  example by typing commands into a terminal. This is the same user that can
  already run `hyprctl`, which can open any socket.
- Emulated input cannot start an interactive move or resize. While its input
  is in use, see [Other plugins](#other-plugins), a driven window that does
  not have your focus cannot grab your pointer or keyboard with a popup, and
  its drag-and-drop never reaches your pointer or another app.
- Emulated input never releases a button or key you hold: it waits, then
  pauses. A button or key that it holds in an app you are using comes up
  before your own input reaches that app.
- Windows that emulated input opens do not take your focus, and neither do
  activation requests of driven apps while their input is in use.
- Emulated input cannot change your clipboard or primary selection, or paste
  them into a Wayland app. A copy that you made in a Wine prefix is the
  exception for input to that same prefix, whose apps share one clipboard.
- The compositor reads a copy that emulated input made only for
  `clipboard read`, which gives its text to whoever runs `hyprctl`, as
  screenshots give what the copy's window showed. It never reads yours.
- X11 has no isolation between the apps of one X server, so these protections
  do not extend to other X11 apps of the target's X server.
- Screenshots are written with the permissions of the user running Hyprland.
- `hyprmasq-mcp` writes the [recordings](mcp.md#recording-a-demo) that an
  agent asks for into `record.dir` of its configuration,
  `~/Videos/hyprmasq` by default, under names it chooses. The agent passes no
  path. A recording holds what the windows that the agent drives showed, as
  their screenshots do.

## Limitations

- Pointer input cannot reach the parts of a popup above or left of its
  window, because libei regions cannot start at negative coordinates.
  Screenshots with `popups` show them, and the keyboard can reach them.
- X11 menus and tooltips are separate windows: screenshots of the app window
  do not include them.
- An open X11 menu grabs the pointer of its X server, and a GTK menu its
  keyboard too, as on an X11 desktop. While a driven app has one open, your
  first click into an X11 window of the same X server closes that menu instead
  of reaching the window, and what you type into such a window goes to a GTK
  menu until it closes.
- A menu that an X11 app draws inside its own window, such as the popup of a
  `<select>` in CEF's off-screen rendering, keeps no X focus: X focus goes
  back a second after input, and an app that closes its menus then closes it.
  Use the keyboard on such a control, such as Home and Down on a closed
  `<select>`.
- Your first motion that ends a drag in the window you are using also reaches
  an app that reads relative motion, as games do, just before the button comes
  up: Hyprland sends relative motion before anything else.
- X11 input is refused while another window of the target's X server has the
  focus, unless the socket was opened with `force`. Some X11 apps that only
  accept focus through `WM_TAKE_FOCUS`, such as some Java applications, may
  ignore emulated keys.
- The plugin sees the pointer lock that an app asks for with a frame of
  pointer input, and every 16 ms while a sender is connected or input came in
  the last second. `state`'s `locks` misses one that came and went between
  two of those.
- `type` and `text` use the first layout of a keymap with several layouts.
  Characters typed through Compose depend on the application's own Compose
  table. Reconnect senders after a keymap change.
- Applications that ignore frame callbacks while hidden, or redraw slowly, can
  show stale content. A wait cannot tell a redraw that has not started yet
  from one that is done.
- A hidden window that the plugin does not drive stays suspended. A Qt
  application there draws nothing, also not at a new size, until input or a
  `wait … since` reaches it, so screenshots in between show its last frame.
  Qt 6.11 and 6.12 acknowledge a new size while suspended with an empty
  commit, which `resizing` misses.
- `resizing` misses an application that acknowledges a new size and then
  commits a frame of the old size.
- Through `hyprctl`, a wait answers within 4.5 seconds.
- A leased window keeps its emulated focus while the session is locked, but your
  real keys still go to the lock screen.
- `hyprmasq-launch` cannot find windows that an already running instance, or
  a process started by D-Bus, opens.
- A window that another program makes a driven app open, such as a link you
  open from a terminal in a driven browser, can land next to the driven window
  when emulated input reached that app in the last 5 seconds.
- The plugin uses Hyprland internals and loads only into the exact Hyprland
  build it was compiled against.
- The protections of driven windows hold while their input is in use, see
  [Other plugins](#other-plugins). An app that grabs with a popup or asks for
  activation more than a second after its last input, with no sender and no
  lease, is handled as Hyprland handles any app. A focus lease, which
  `hyprmasq-mcp` takes for every Wayland window it acts on, keeps them for its
  length.
- A popup's `grab` in `state` is known only for popups that asked for their
  grab while the `input` group was installed.
