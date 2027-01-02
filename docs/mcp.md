# MCP server

`hyprmasq-mcp` gives coding agents computer use on Hyprland: Claude Code,
Codex, pi and any other client of the [Model Context Protocol](https://modelcontextprotocol.io).
An agent can list and launch windows, take screenshots, and click and type in
any window, also on a hidden workspace, while you keep working in yours.

The server speaks MCP over stdio, so each agent session starts its own.
[Installation](installation.md#mcp-server) covers registering it. The tool
descriptions carry every rule an agent needs, such as to drive only windows
the user named or the agent launched and to ask before anything irreversible,
and the [first view](#the-first-view-of-a-window) of each window adds what an
agent needs once before acting on it, so agents need no further instructions.

## Tools

| Tool | Main arguments | What it does |
| --- | --- | --- |
| `windows` | `match`, `wait_ms` (0 to 10000) | List the windows, or those whose class or title contains `match`: address, class, title, workspace, visible or hidden, size, whether its app has the [pointer locked](#turning-a-3d-view), and the capabilities each lacks. When it lists exactly one window, it also returns a shot of it. With `wait_ms`, it first waits for a window that is not there yet. |
| `launch` | `command` (array), `workspace` (default `hyprmasq`), `timeout_ms` (1000 to 300000, default 30000) | Start an application on a hidden workspace without a shell, wait for its first window to appear and settle, past a [splash screen](#splash-screens), and return its address with a shot. When the command exits without a window, it fails with [`exited`](#a-command-that-exits) instead of waiting on. |
| `screenshot` | `window`, `region` | Take a shot of the window now. With `region`, zoom into part of an earlier shot. |
| `act` | `window`, `shot`, `actions`, `next_page`, `expect`, `wait`, `capture`, `deadline_ms`, `key_ms`, `record`, `caption` | Send input, wait until the window has drawn the result, and return what changed. See [act](#act). `record` and `caption` record a demo, see [Recording a demo](#recording-a-demo). |
| `macro` | `window`, `shot`, `events`, `detach`, `deadline_ms` | Schedule input by the clock: keys and buttons that stay down for a time, also across calls, and motion that takes a set time. See [macro](#macro). |
| `release` | `window` | End the window's focus lease, and this session's macro on it. The window stays open. |
| `close` | `window` | Ask the window to close, as Hyprland's close dispatcher does, and report within 2 seconds whether it closed and which windows appeared, such as a confirmation dialog. It refuses X11 menus and X11 windows that take no close request, see [X11 menus](#x11-menus). |

No tool is read-only. `screenshot`, and `windows` when it takes a shot, open
the window's input socket, which stays open, so the plugin treats the window
as driven from then on.

## Shots and coordinates

A **shot** is a screenshot that the server remembers under a short ID, such
as `s12`. Every coordinate an agent sends is in the pixels of one shot, with
0,0 at the image's top left. The server keeps the transform to the window, so
the agent never converts anything.

- Shots of Wayland windows include their open popups, also where they reach
  past the window's edges. An X11 app's menus and tooltips are windows of
  their own and are not in its shots. See
  [X11 windows](automation.md#x11-windows).
- Overview shots are fitted within 1280 pixels on their long side by default
  (`--max-image-size`).
- A **zoom** is a shot of part of an earlier shot, captured again at the
  monitor's full scale: `screenshot` with
  `region: {shot, x, y, width, height}`, or `act` with such a `capture`
  region. It reads small text and hits small targets, and `act` takes its own
  pixels as they are, with the zoom as `shot`. Its summary line says so, where
  the agent reads its next coordinates:
  `shot s3 465×921 · zoom of s1 at 10,96 310×614 · window 0x55d1c0a3e4b0 1280×800 · act takes s3's own pixels`.
- A zoom whose long side is under 768 pixels (`--min-zoom-size`) comes
  enlarged by the smallest whole factor that reaches 768, at most 4, and
  within `--max-image-size`. Each captured pixel becomes a square block, so a
  point in the enlarged image divided by the factor is the pixel it shows,
  and `act` maps it to a fraction of that pixel. Enlarging adds no detail, but
  a vision model, whose encoder works in patches many pixels wide, aims finer
  in the larger image. A zoom between 641 and 767 pixels long stays as
  captured with the default `--max-image-size` of 1280, since doubling it would
  pass 1280. The zooms that `act` returns for changes are not enlarged.
- Before each capture, the server waits briefly, at most 1.5 s, for a window
  that has not yet redrawn at a new size, or a hidden window that has not
  drawn yet. A hidden window that drew a change on its own since it was last
  driven, such as a terminal that printed more, gets 100 ms to draw what it
  has. A shot taken anyway is marked stale or "may be stale" in the
  summary.
- The server keeps the 64 most recently used shots of each window, as files
  under `$XDG_RUNTIME_DIR/hyprmasq/<instance>/mcp/<pid>/`, and deletes them
  when the session ends.

### The first view of a window

The first usable full shot of each window, from `windows`, `screenshot` or
`launch`, comes with a note of what an agent needs once before it acts on
that window: notch scrolling for short moves and `next_page` for long pages,
whose pixels the point of `next_page` is in, how an open menu behaves, how much one `act` types, that a zoom of the
hardest part of precise work shows whether it landed, and that a [`look`](#turning-a-3d-view) turns a 3D view. The note states facts
about the tools rather than orders, since models weigh orders in a tool's
result less than facts. Keeping it out of `act`'s description leaves room for
input, safety and recording instructions within the 2048 UTF-16 code units
that Claude Code keeps of a tool description.

## act

```json
{
  "window": "0x55d1c0a3e4b0",
  "shot": "s4",
  "actions": [
    [412, 88],
    ["type", "hello world"],
    ["key", "enter"]
  ]
}
```

Each action is a compact array. One that starts with a number is a click:
`[x, y]` a left click, and `[x, y, button, count, modifiers]` any other, such
as `[x, y, "left", 2]` for a double click. Other arrays start with the
action's name, such as `["scroll", x, y, dy, unit]`. An invalid array is
refused with its form spelled out, such as `[scroll,x,y,dy,unit?,dx?]`, and
an unknown action with every form. A number may also come as a string that
spells it, such as `["412", "88"]` for a click, since some models send the
numbers of these untyped arrays as strings.
The schema of `act` names only this form. `act` also takes the same action as
an object with named fields, `{"action": "click", "x": 412, "y": 88}`, but a
schema that offers both makes Gemini's API end most turns that call `act`
with `MALFORMED_FUNCTION_CALL`, and the models write arrays anyway.

The shot identifies its window, so `window` is optional when `shot` is given.
Without a shot, give `window`. Coordinates need the shot they were read from,
which `act` takes to be the window's only shot when there has been just one and
the call names none. The result's `hint` then says so. An unavailable shot is refused before input.

One `act` call:

1. **Checks** the whole batch before sending anything: arguments,
   coordinates against the shot, the window's capabilities, key names and
   whether the keymap can type every character.
2. **Refuses stale targets.** If the window was resized since the shot, or
   the window no longer shows what the shot showed around a click point, or
   the ends of a path with a button, the call fails with `stale_shot`, sends
   nothing, and returns a fresh shot to read coordinates from.
3. **Sends the input** through `hyprmasq-input`.
   After a click, or a path with a button, that more actions follow, it waits
   for the window to answer, up to 150 ms for a redraw and then for 60 ms without one, before sending the rest. In
   GTK 4 and Qt apps on Wayland it goes on as soon as the app [has handled the
   click](#clicks-that-follow-each-other). Keys
   after a click start [at least 300 ms after it](#keys-after-a-click), except in
   GTK 4 and Qt apps on Wayland. A click or a path with a button that comes after keys
   or text waits for the window's answer to them too. When the window then has
   a popup open that the press lies outside of, the press is
   [held back](#a-press-outside-an-open-popup).
4. **Waits** until the window has drawn the result: first for a redraw
   (`expect_ms`), then until it has been quiet for `quiet_ms` and its app is
   [not busy](automation.md#waiting), as a GTK 4 app is before it draws the end of a page. It does not
   wait for animations, such as a spinner, or the overlay scrollbar that
   GTK fades in when the pointer moves, and the summary names their boxes.
   A video, a 3D view or output that streams through a terminal is one too,
   once it has drawn without a pause for 2 seconds. In a window that draws
   like that, `act` returns about a second after its input, and
   [sooner in a game](#a-game-that-keeps-drawing).
5. **Captures what changed.** By default it compares the window with the shot
   and returns a **changes shot**: a zoom into each changed region, with the
   coordinates of the earlier shot still valid. When a full shot serves
   better, for example after scrolling or when more than 35% of the window
   changed, it returns one and says why. It does too in a window with an
   animation that covers more than 35% of it, such as a video, since a zoom
   cannot tell the video's own frames from what the input changed. The shot
   then shows one moment of the animation.

```text
1/1 delivered · redraw observed · quiet 214 ms · 655 ms · shot s7 = s5 + 2 changes · lease 60 s
zoom s8 496×80 of s7 at 530,0 248×40
zoom s9 456×124 of s7 at 0,670 228×62
```

`shot s7 = s5 + 2 changes` means s7 has s5's pixels, so the agent keeps
reading coordinates from s5, and each zoom is listed with the box of s7 it
shows. Tiny changes, such as a blinking caret, are left out and counted.
`redraw observed` alone does not show that the input changed anything: a
hidden app that the input wakes, such as a Qt app, redraws once anyway. The
changes say what changed.

### Compact actions

Actions can use arrays in place of the named-field objects below. A point
pair `[x, y]` is one left click. All forms send the same input and use the
same checks. Omit trailing defaults; use an
object when you need to skip an optional position.

| Action | Array |
| --- | --- |
| click | `[x, y]`, or `["click", x, y, button?, count?, modifiers?]` |
| move | `["move", x, y]` |
| path | `["path", points, curve?, button?, modifiers?]` |
| look | `["look", dx, dy, button?]` |
| scroll | `["scroll", x, y, dy, unit?, dx?]` |
| type | `["type", text]` |
| paste | `["paste", text]` |
| key | `["key", keys, repeat?]` |
| hold | `["hold", keys, ms]` |
| pause | `["pause", ms]` |

`keys` accepts a single name such as `"right"`, a chord such as `"ctrl+l"`,
or an array such as `["ctrl", "l"]`. The question marks above mark optional
positions; they are not part of a request. Do not use null placeholders.
For example, `[[412, 88], ["type", "hello"], ["key", "enter"]]`.

### Continuing through a scrollable window

Use ordinary notch scrolling for short moves. `next_page` takes additional captures to
measure movement and retain overlap when continuing through a long page. Set it in the
same `act` call as the edits to the visible part:

```json
{"shot":"s4","actions":[[412,88]],"next_page":{"x":900,"y":600,"direction":"down"}}
```

Choose a point on the scrolling background, away from controls. `direction`
defaults to `down`; `up` goes back. Without `actions`, it only scrolls.

`x` and `y` are pixels of the call's `shot`, as the coordinates of the actions
are. A zoom into a menu or a field rarely shows the scrolling background, so
`next_page.shot` can name another shot of the window that the point was read
from. In a call without a `shot`, it is the call's shot. This clicks an entry
of a menu in the zoom `s7` and then scrolls at a point of the full shot `s5`:

```json
{"shot":"s7","actions":[[61,236]],"next_page":{"shot":"s5","x":900,"y":600}}
```

A point outside the shot it is read in is refused before any input, with
`out_of_bounds` and `next_page` as the subject. The server does not take a
point outside a zoom for a point of the full shot on its own. It could as well
be a misread point of the zoom, and the wheel would then go to another place,
where a control can take it.

The server sends wheel notches and compares screenshots to measure their
movement. It aims to expose the next part while retaining about 15% overlap,
rounded down to whole notches. It uses no application data or PageDown key.

The edits settle and appear before the scroll. When one crop can show all
changed regions within the image budget, they share that crop. The full new
view follows it, and supplies the next coordinates. Check the pre-scroll changes to
verify the edits before continuing from the new view. A page scroll always returns
that full view. The result's `scroll` reports the notches, measured
movement and viewport height in logical pixels, and why it stopped.

Without edits in the call, the first view waits until the window has drawn
nothing for 100 ms, apart from an animation such as a scrollbar's fade, and is
taken again if it drew, as a hidden window often has a frame to catch up with.
If the images cannot be aligned confidently, a control takes the wheel, the
window fails to settle or time runs short, it stops. It also stops, with
`reference_changed`, when the window drew new content between a view that it
measures from and the wheel notches that follow, since the view no longer
shows what the notches moved.

The scroll goes in steps, a first notch and then some at a time, and measures
after each. When the window's last page scroll went a whole page, with its
wheel within 24 logical pixels of this one and the window at the same size, and
the window still shows what that scroll ended with, apart from edits that
changed fewer than half of the rows that show content, the scroll skips the
first notch and starts with half a page at the distance of a notch that the
last one measured. Content that was zoomed, replaced or scrolled since gets the
first notch, as a notch can move it much farther. A first step goes out as one
notch too when the window drew something else after the first view, by the time
the step goes out. When the half-page step falls short of the distance, as at
the end of a page, the scroll stops as it does when a later step falls short. A
step that moves past half the view stops it too, and a scroll that ends any
other way than a whole page is not reused.
`wait.quiet_ms` is for the view that the call returns: a step that
another follows waits for 50 ms of quiet, or `quiet_ms` if that is less. When
the window has drawn again by the time the next step is about to go out, as one
that was still moving has, the window gets time to settle, the view is taken
again and the step is measured again, twice at most. A scroll that ends with
such a step, as at the end of a page, first waits out `quiet_ms`.

An animation does not stop it, such as a caret that blinks in a focused text
field, a spinner or a scrollbar that fades. Right before each step's input the
server asks the plugin, with [`drawn`](automation.md#waiting), what the window
drew since the view. When every frame was part of an animation, the scroll
goes on, and the measurement leaves out the boxes that those frames redrew,
together with the boxes of the animations that the waits report. The plugin
judges each frame as it comes, by the frames before it, so what the scroll
itself sets off, such as a scrollbar that shows, excuses nothing that came
before it. New content that the window draws within the box of an animation
is not told from the animation. So an animation under the pointer stops the
scroll, where such content could be what takes the wheel, and elsewhere it
stays within a box that the measurement does not read.

When a frame was not part of an animation, nothing of the step has been sent
yet. It is often the start of an animation, such as the first two frames of a
caret's fade, which the plugin takes for an animation from the third frame
on. So the server waits until the window has drawn nothing but animation for
100 ms, takes the view again, and goes on from it when it shows the same as
the view before, outside the boxes of the animations known by then and the
scrollbar's strip. New content elsewhere fails that comparison. A step takes
its view again at most twice. After that, or when the comparison fails, the
step goes out and the scroll stops.

With a plugin that has no `drawn` command, any frame between a view and the
input stops the scroll, unless every animation known before it lies in the
scrollbar's strip.

A failed measurement or no movement is not a claim that the page ended.
Repeating patterns, large animations and separate panes can prevent
measurement. Inspect the returned view and use ordinary notch scrolling there.

`deadline_ms` covers the edits and every scrolling step. The checks that hold
back a trailing scroll after failed or unsettled input apply here too.
Use `capture: "changes"` or `"window"`; `"none"` and a region are refused
before input. There can be no earlier scroll in the batch. `next_page` counts
as its last action. The equivalent explicit action is
`["scroll",900,600,1,"page"]`,
with `dy` either 1 or -1, last in the batch.

### A scroll at the end of a batch

A batch that ends with one or more `scroll` actions after a click, a path
with a button, a key or text runs in two parts, so that the agent sees what its input did before
the page moves on. `act` sends the actions before the scroll, waits for the
window and captures what changed since the shot. Then it sends the scroll,
waits again and captures what changed since that capture: a full shot once
the page has moved, and otherwise the part of the window that the scroll
changed, such as a dropdown under the pointer that took the wheel.

```text
3/3 delivered · lease 60 s
before the scroll: redraw observed · quiet 200 ms · 412 ms · shot s9 = s8 + 2 changes
zoom s10 496×80 of s9 at 530,0 248×40
zoom s11 456×124 of s9 at 0,670 228×62
after the scroll: redraw observed · quiet 200 ms · 230 ms · shot s12 1280×720 (full shot: 64% changed since s9)
```

The zooms show `s9`, which has the pixels of `s8`, and the next coordinates
come from `s12`. The structured content has the final state at the top level,
with the scroll's wait and shot, and in `before_scroll` the wait and the shot
of the actions before it. `deadline_ms` covers both parts.

The scroll is held back unless the actions before it were delivered whole,
the window drew and settled after them, they opened no window, their changes
were captured, and time is left for the scroll. The result is then that of
the actions before it, with `delivery` `partial`, `failed_index` at the
scroll and `held_back` naming the reason, and its summary starts with
`2/3 delivered, scroll held back`. A batch with a scroll in the middle, with
nothing but motion and pauses before its scroll, or with `capture`
`"window"`, `"none"` or a region runs as one.

Scroll with `unit` `notch`, a wheel click, over the page's background. A notch
moved the pages of every toolkit we measured by 100 to 120 logical pixels.
`px` is smooth scrolling, which apps scale as they like: the same request
moved Qt 6 times as far as GTK 4, and GTK 3 can fling the page to its end. A
dropdown under the pointer takes the wheel in Qt, GTK 3 and Tk, and a slider
or other control can too, which then changes its value instead of moving the
page.

| Argument | Default | Meaning |
| --- | --- | --- |
| `window` | required without `shot` | Window address from `windows` or `launch`. |
| `shot` | required for coordinates | The shot the coordinates were read from. |
| `next_page` | absent | After the visible edits, scroll a measured page at `{x,y,direction,shot}`. `x` and `y` are pixels of `shot`, or of the shot that `next_page.shot` names. See [Continuing through a scrollable window](#continuing-through-a-scrollable-window). |
| `actions` | `[]` | Up to 1000 actions, run in order. An empty list waits for a change since the shot, then captures. |
| `expect` | absent | What the actions should do, any of `"here"`, `"window"`, `"closes"` and `"nothing"`, so that `act` returns as soon as it has happened. See [Expected outcomes](#expected-outcomes). |
| `wait` | | `expect_ms` (1000, at most `deadline_ms` − 1000). It also takes `expect_change` (true) and `quiet_ms` (200, 1 to 10000), which the schema does not name, see [Expected outcomes](#expected-outcomes) and [Waiting longer](#waiting-longer). |
| `capture` | `"changes"` | `"changes"`, `"window"` for a full shot, `"none"`, or a region `{shot, x, y, width, height}`. |
| `deadline_ms` | 15000 | 1000 to 30000. Covers waiting, input and capture, with the last second reserved for capture. Finishing a [recording](#recording-a-demo) can take extra time. |
| `key_ms` | | 0 to 80. How long `key` and `type` hold each key, and wait before the next, in this window from now on. See [How long keys are held](#how-long-keys-are-held). |
| `record` | absent | `"video"` records motion during each `act`, `"slides"` shows stills, and `"stop"` saves the MP4 and returns its path. See [Recording a demo](#recording-a-demo). |
| `caption` | unchanged | Up to 120 characters to show from this step on. An empty string clears the caption. |

| Action | Fields |
| --- | --- |
| `click` | `x`, `y`, `button` (`left`, `right`, `middle`), `count` (1 to 3), `modifiers` |
| `move` | `x`, `y`, for hover |
| `path` | `points`, 2 to 500 points [[x, y], …], `curve` (`line` or `spline`, default `line`), `button` (also `none`), `modifiers` |
| `look` | `dx`, `dy`, how far the mouse moves, in mouse counts, and `button` (`left`, `right`, `middle` or `none`). See [Turning a 3D view](#turning-a-3d-view). |
| `scroll` | `x`, `y`, `dx`, `dy`, `unit` (`page`, a measured page, `notch`, a wheel click, or `px`, smooth scrolling). Other words that models use for a notch, such as `wheel`, `steps` or `clicks`, count as `notch`. See [A scroll at the end of a batch](#a-scroll-at-the-end-of-a-batch). |
| `type` | `text`, typed literally with the active keymap. A line break presses Enter. At most 65536 bytes per batch, with the text of pastes. |
| `paste` | `text`, inserted at once through the agent clipboard with Shift+Insert. Line breaks and tabs stay text. See [Pasting](#pasting). |
| `key` | `keys`, such as `["ctrl", "l"]` or `["ctrl+l"]`, pressed together, and `repeat` (1 to 500). A single plain key presses as a typed key does; repeated plain keys have 1 ms gaps between distinct press/release frames, and chords with modifiers take 40 ms. In games and with `key_ms`, see [How long keys are held](#how-long-keys-are-held). |
| `hold` | `keys`, as for `key`, and `ms`, how long they stay pressed, as long as `deadline_ms` leaves time for. See [Holding keys](#holding-keys). |
| `pause` | `ms`, as long as `deadline_ms` leaves time for: 10000 fits the default deadline, and 24000, the most, needs `deadline_ms` 30000. |

`act` also takes the click actions of Anthropic's computer use tool, which
Claude models reach for: `left_click`, `double_click`, `triple_click`,
`right_click` and `middle_click`, with `x`, `y` and `modifiers`. Each is a
`click` with its button and count. Its `hold_key`, with the chord as `text`
and the seconds as `duration`, is a `hold`. The schema leaves them out, so
they add nothing to the model's prompt.

### Keys after a click

Apps move the keyboard focus a moment after a click, and keys that come sooner
can reach the window's shortcuts instead of the field. Spotify took a space
typed 200 ms after a click into its search field as play/pause. So keys and
text after a click in the same `act` wait until 300 ms have passed since it.

GTK 4 and Qt apps on Wayland handle a click before the keys that follow it, also
when they are busy. Their keys go as soon as the window has answered the click.
`hyprmasq-mcp` tells them by the libraries that the app has loaded, which it
reads in `/proc/PID/maps`. An app that has loaded a browser engine as well, such
as CEF, Electron, Qt WebEngine or WebKitGTK, waits for the 300 ms, as do
LibreOffice, X11 windows, apps of other toolkits and those that it cannot read.
It looks again after every click, since some apps load an engine only once they
show a page.

### Long text

`type` presses a key every 15 ms, at which 1285 characters take 19 seconds. A run of at least 64 characters without a
line break, a tab or a character that the keymap needs Compose for goes faster where `hyprmasq-mcp` can tell that the
app keeps up: at 1 ms a key in blocks of up to 64, each of which goes out once the app has handled the one before. An
app that is quick with each key, as most text fields are, then has the 1285 characters in about 3 seconds, and one that
needs 5 ms for each takes them at that pace. GTK lays out the whole paragraph again at every key, so its text views get
slower as the paragraph grows: the 1285 characters took 2.5 seconds in an empty one, 5 seconds after 2,500 characters
and 16 seconds after 11,500.

An app that falls behind gets its text at 15 ms a key, so the text is as complete when `act` returns as it would be
otherwise. The first 16 and the last 10 characters of a run always go at that pace, so a field reacts to the first ones,
and an Enter after the last one, as it does to any typed text. Whether the app takes fast text is looked up after those
first characters, and again after an app fell behind.

These apps get long text faster, when they run on Wayland:

- Apps on GTK 3, GTK 4, Qt 5 and Qt 6, and LibreOffice on GTK 3. An app has handled a block when it has answered [a ping for each key
  event](automation.md#waiting) and its threads are idle.
- Firefox, Chromium, Electron and browsers built on them. The browser has to answer the pings, its own process and those
  of its pages have to be idle, and the window has to have drawn. A page that shows nothing as it takes keys gets them
  at 15 ms, and so do the keys after another page has opened or closed.

Everything else keeps to 15 ms a key:

- Terminals, and apps with a terminal in them, such as an editor that has one open. The programs in a terminal tell a paste by
  its fast keys: Codex folds a long one into a placeholder, and takes an Enter within 120 ms of it for a line break.
- A window whose app also has your focus or your pointer, in this or in another of its windows.
- Apps that take keys through IBus, Fcitx or another input method of their own.
- X11 windows, Wine, WebKitGTK, Qt WebEngine, CEF, LibreOffice on Qt, KDE or GTK 4, apps of other toolkits, and those with a
  process outside a browser's sandbox whose files in `/proc` cannot be read.
- Every call that a recording shows, and every call beside a macro.

The deadline of a call is planned with 15 ms a key for all of them, since an app can fall behind at any time.

With [`key_ms`](#how-long-keys-are-held), text goes at the pace that it gives in every app, and the deadline is planned
with that.

### Expected outcomes

`act` cannot tell what a click is meant to do. It may tick a checkbox, follow a
link or open a window. So after the window has settled, `act` watches for up to
500 ms more for a late redraw or a [new window](#windows-that-the-agents-input-opens).
The agent mostly knows, and can say it with `expect`, a list of what may happen:

```json
{"shot":"s4","actions":[[412,88]],"expect":["window"]}
```

| Outcome | `act` returns |
| --- | --- |
| `here` | Once this window has redrawn after the last action and settled, without the watch. |
| `window` | Once a window that came from this one is there and has drawn. |
| `closes` | Once this window has closed, with the shot of the window it came from. |
| `nothing` | Once this window is quiet, without waiting for a redraw or watching, for input that may change nothing that shows, as a hover. |

With several outcomes, the first that comes ends the call. A button often
redraws before its dialog opens, so `here` beside `window` or `closes` keeps the
watch, and ends the call only after it.

In a call with several actions, the redraw may be the answer to an earlier one.
`here` leaves out the watch only when the window had settled right before the
last action and has drawn since, which `act` sees where it
[waits for the answer](#act) to a click or before one. After other input or a pause,
after text with an Enter or Tab in it, and in a batch that ends with a scroll or a
motion, it watches as usual. `nothing` counts for the call's last wait only: before a
scroll at the end of a batch and between the steps of a page scroll, `act` waits
for a redraw as always.

When none comes, `act` has waited as long as without `expect`, and the summary
says so, such as `expected a new window, none came`. For `window` without `here`
or `nothing` it waits up to 3 seconds, since a file chooser of another process
opened 2 to 4 seconds after its click in the benchmark. A window that came ends
the call also when it has closed again by the end, as one that shows progress
does: the summary then says `expected a new window, one came and closed again`,
and a window that follows it comes with the next result. The result's `expected`
field lists the `outcomes` that the call named and those that were `met`.

A window counts when it maps after `act` started to send the input and came from
this window, whichever action of the call opened it. One of the same launch that the plugin found to come from another
window, or from your own input, does not.

An outcome that the call did not name is still reported when it comes before
the call returns. A window that opens after that is a late window of the next
call. An empty list counts as no `expect`, since some models fill in every
option. There is no outcome for a page that has loaded: a title changes too
early on some sites and never on others.

A client that does not look at the result can have its call back once the input
is delivered:

```json
{"window":"0x55d1c0a3e4b0","actions":[["key","ctrl+s"]],"expect":["nothing"],"capture":"none","wait":{"quiet_ms":1}}
```

The tool descriptions ask for `expect` only when the input opens or closes a
window. Asked for it with every call, Opus 5.6 split its batches so that each
`act` had one outcome, and the extra calls cost more than `here` saved.

`expect` names outcomes and no times, see [Waiting longer](#waiting-longer). It
replaces `wait.expect_change` in the schema. `act` still takes that: `false`
waits for no redraw, as `nothing` does, but keeps the watch.

### Waiting longer

`act` returns once the window has drawn the result and settled, which says
nothing about whether loading has finished. An agent that still sees a page
load calls `act` again with no actions, which returns once the window has
changed and settled. `wait.quiet_ms` makes every call wait for a longer quiet
instead. `act` takes it, but its schema leaves it out: Claude's models set it to
one to three seconds on most calls of a mail task, also where nothing loaded.
A `pause` that ends a batch takes its whole time too. From 500 ms on, the
result says so.

A batch saves round trips but runs without looking, so agents batch only
targets that are visible in the shot. A menu or dialog that opens needs a new
shot before anything in it is clicked.

A `path` presses the button once, moves through its points in order and
releases once, so an app that draws along the motion draws one stroke, such
as a line along a curve in a paint tool. A drag is a path of two points,
`["path", [from, to]]`, so there is no separate drag action. `act` refuses
`drag`, and `left_click_drag` of Anthropic's computer use tool, with
`invalid_arguments`, sends nothing, and says how to send it as a path.

With `curve` `line` a path moves straight from point to point. With `spline`
it follows a smooth curve that passes through every point, a centripetal
Catmull-Rom spline that the server samples into steps of up to 10 logical
pixels. Points are where the stroke goes, not control handles. Between the
points a spline curves, so it can leave a thin target there. Points close
together keep a precise trace on target, and `line` suits a target that
bends sharply or sparse points. `line` is the default, so a polygon, such as
a lasso around a box, keeps its corners unless the agent asks for a curve.
With `button` `none` the path only moves the pointer, for example along the
diagonal that a submenu needs. A path is paced like a hand's drag: a press,
50 ms, steps of up to 20 logical pixels 10 ms apart, 50 ms and a release. A
spline takes a step for each sample. Its samples count as points, and the paths of one batch move through at most 4000 points.

Paths with a button, looks with a button, clicks with modifiers, chords that hold a key other
than a modifier and every `hold` need the window's `hold` capability. A path without a button
needs it only with modifiers. In the window that you are using, and in others of its app,
these work while you leave it alone, see [In the window you are using](#in-the-window-you-are-using). A path with a button can start an app's own
drag-and-drop, which runs privately inside the window when the window has the
`dnd` capability. See [Drag-and-drop](automation.md#drag-and-drop).

### In the window you are using

An `act` can draw, drag a slider and select text also in the window in front
of you. It starts once you have not touched mouse or keyboard there for half a
second. While you do, a call that holds a button or key waits for you to
pause, for up to 3 seconds and half of the time it has left, and is then
refused with `unsupported`, nothing sent and a hint that says so. `windows`
says `in use by the user` for such a window, with `hold_blocked` in its
`capabilities`. Calls with only clicks, typing and shortcuts do not wait.

When you move, click, scroll, touch or type in the middle of a stroke, it ends
where it is, and your input arrives whole. The result is then `input_paused`
with delivery `partial`, names the action that ended early, and has a shot of
what is there. The actions after it are not sent. See
[the plugin's side](automation.md#in-the-window-you-are-using), also for the
option that sets the half second or turns this off.

### Turning a 3D view

`["look", dx, dy]` moves the mouse by `dx`,`dy` without a point to move to,
which is how the view of a game or a model viewer turns: positive `dx` turns
right and positive `dy` down. The units are mouse counts, and how far a count
turns depends on the app and its settings, so an agent tries a small turn,
such as 200, and reads the result before a larger one. A look turns by at most
100000 on an axis, in steps of up to 10 counts, 10 ms apart.

```json
{"window":"0x55d1c0a3e4b0","actions":[["look",300,0]]}
```

Apps read that motion in two ways, and the look serves both:

- An app that **has the pointer locked**, as a first-person game does while it
  is played, turns by the motion alone. The look sends nothing else. A click
  then presses where the pointer is locked, whatever its point, so `[x, y]`
  fires or uses what the view aims at, and `act` does not compare the window
  with the shot around it.
- Any other app gets the look as a drag from the window's centre with the left
  button held: the button goes down, the pointer moves by as much as the look
  turns, and the button goes up. An app that locks the pointer while a mouse
  button is down, as many third-person games do, turns from the press on, and
  one that turns its view by dragging turns too. `button` names the button to
  hold where the app turns on another one, such as `right` to steer in such a
  game or `middle` in a 3D editor, and is held also while the pointer is
  locked, as to aim. With `none` the look holds no button.

`act` reads whether the pointer is locked right before the look. After input
of the same batch that can change it, such as the click into a page that then
locks the pointer, it reads it once the window has answered that input, so
`[[x, y], ["look", 200, 0]]` holds no button once the click has locked the
pointer.

The result says what became of the pointer, in its summary and in
`actions.look`, with `pointer` and the `button` that the look held:

| `actions.look.pointer` | Summary | Meaning |
| --- | --- | --- |
| `locked` | `pointer locked` | The app has the pointer locked after the batch. |
| `held` | `pointer locked during the look` | The app locked the pointer during the batch and let it go again. |
| `free` | `look without a pointer lock` | The app never locked the pointer, so the look moved the pointer, as a drag where it held a button. The hint says what to try if nothing turned. |

Every result of a window whose app has the pointer locked has `pointer`
`locked` and says `pointer locked` in its summary, also without a look, and
`windows` lists the window as `pointer locked`. The first such result of a
window explains in its hint what a look and a click do then, and names the
[`macro`](#macro) tool, which holds a key while a look turns. `pointer` is
`confined` while the app keeps the pointer within a region. The result reads
the pointer with its capture. With `capture` `"none"` it reads it only after a
look, or when the pointer was locked before the call, so a lock that a click
of such a call brings shows in the next result.

#### A game that keeps drawing

A game draws a new frame all the time, so its window never goes quiet, and the
plugin cannot tell the frame that answers input from the ones before it. It
gives such a window a second after input before it takes its frames for an
animation, which would make every step in a game take that second. A game
answers within a few frames, so after input to a window whose app has the
pointer locked, and that an earlier wait found redrawing more than 35% of
itself at the size it has now, `act` waits 150 ms and captures:

```text
1/1 delivered · keeps drawing · 152 ms · shot s9 1280×720 (full shot: 100% of the window keeps changing) · lease 60 s · pointer locked
```

`wait.ended` is then `steady` and `wait.summary` is `drawing`. Such a call
also leaves out the `new-window-grace-ms` after its wait, so a window that
the game opens a moment later comes with the next result. The usual wait runs
instead:

- for the first input to the window, in which the plugin finds that it
  redraws whole, and again for input that resizes it or follows a resize,
- when the call sets a field of `wait`,
- when the batch holds nothing but pauses, where the events of a `macro`
  call, and of the macro that it waits for, count as input,
- when the window committed fewer than 3 frames in the 150 ms, as one that
  has stopped drawing or draws slowly, where the commits of all its surfaces
  count,
- when the app let the pointer go meanwhile, as a game does for a menu that
  the input opened, which so gets the time to draw.

A usual wait that finds the window quiet ends the short waits until one finds
it redrawing whole again. A shot taken that soon can show a change half done,
such as a door that is still opening. An `act` without actions shows the
window again a moment later.

A look with a button needs the window's `hold` capability, as a path with one
does, and is refused with `unsupported` without it. Its motion to the centre
and its press count as a click for
[a press outside an open popup](#a-press-outside-an-open-popup). The lock
lasts as long as the [focus lease](#focus-lease), which `act` renews, and
ends when the app lets the pointer go, as on Escape or when it opens a menu.
An app whose time runs on between calls, as a game's does, does not wait for
the agent. See [Relative motion](automation.md#relative-motion) for what the
plugin sends.

### How long keys are held

Most apps take each key as it comes, so `key` and `type` press for 5 ms, and a
repeated key for less. Many games read which keys are down once a frame, and miss
a press and a release that both come between two frames. So `key` holds each
press for 50 ms in a game and leaves 50 ms between repeats, which is enough down
to about 20 frames a second. `type` keeps its pace there, since text goes into a
field. `act` takes a window for a game's when one of these holds:

- Its process has `SteamAppId` in its environment, as those that Steam, Proton and umu start.
- Its toplevel has the tag `proton-game`, as Proton gives it on Wayland.
- Its content type is `game`. Few apps set it, but a window rule of yours can: `content = "game"`.
- Its app has the pointer locked, or had it locked earlier while `hyprmasq-mcp` drove the window, also in another session. A browser counts too, once a page has.

Where this is wrong, or not the best for the work, the agent sets `key_ms`, which
stays with the window for the session:

```json
{"window":"0x55d1c0a3e4b0","actions":[["type","a long text"]],"key_ms":1}
```

Each key is then held for `key_ms` and the next one comes as long after it, so
50 takes 100 ms a key and 1 takes 2 ms. It applies to `key`, with its repeats and
chords, and to `type`, in games as elsewhere, and 0 returns to the default. An
app that falls behind a small one can drop keys, so the agent has to look at the
result. `hold` and `macro` keep their own times.

In a window that redraws all the time and is not taken for a game's, the first
result of a `key` says once that the app may have missed it, and names `key_ms`.

### Holding keys

`["hold", keys, ms]` presses the keys of a chord in order, keeps them pressed
for `ms` milliseconds, counted from the press of the last key, and releases
them in reverse. It is for what an app does while a key is down: a game that
moves while an arrow key is held, a viewer that pans or turns, a button that
confirms once a key has been held long enough.

```json
{"window":"0x55d1c0a3e4b0","actions":[["hold",["shift","right"],1500]]}
```

`key` with `repeat` presses and releases a key a counted number of times, and
`hold` presses it once. An app that repeats a held key does so by itself, after
the delay and at the rate of the user's keyboard settings, so a hold gives a
time, not a count of presses. For an exact count use `repeat`.

The app sees the key down for the time asked within a few milliseconds: over
34 holds of the [benchmark's pano task](../bench/README.md#pano) in Firefox
and Chromium, the page's press and release were at most 11 ms nearer or
farther apart than asked, and 1 ms in the median.

A hold's time counts toward `deadline_ms` like any other input: a hold of
10000 ms fits the default deadline, and one of 24000 ms, the most, needs
`deadline_ms` 30000. A batch whose holds the deadline cannot fit is
refused before anything is sent, with the `deadline_ms` that fits it. Several
holds in one batch release between them. Nothing that `act` pressed stays
pressed after its call, also when it fails or is cancelled. A key that has to
stay down across calls, or while something else happens, is a
[macro](#macro)'s.

Every hold needs the window's `hold` capability, also a hold of modifiers
alone. Your own input to the app lets a held key go, and so does your focus
when it comes to the window or to another one of its app. The call then stops
there with `input_paused`, and its message says which of the two it was.

In Wayland windows, what an agent copies or selects goes to an agent clipboard
of its own, which pastes in the other windows it drives, never in yours, and
`act` returns the text of a copy, see [Copying](#copying). Your input to an app
that made the agent's copy ends that copy, so the app pastes your clipboard
again, also in an X11 app. X11 apps of one X server share its selections, so an
X11 app the agent drives can paste your X11 clipboard with Ctrl+V, and what it
copies is available to your other apps on that X server until your focus moves
to one of them while your clipboard is from a Wayland app. A `paste` still
pastes only its own text, see [Pasting](#pasting), and [Clipboard and
selections](automation.md#clipboard-and-selections) has the details.

### Pasting

`["paste", text]` inserts a long text at once, where `type` would press a key
for each character. It makes the text the agent clipboard, which the plugin
holds, and presses Shift+Insert, which GTK, Qt, Chromium, Electron, Firefox
and LibreOffice apps paste the clipboard on. Your clipboard and primary
selection stay as they are, and so does the agent's primary selection, so a
text selected in the window is replaced by the paste. Input after a paste
waits until the app has read its text, for at most 3 s.

The line breaks and tabs of a paste are text, not Enter and Tab presses, so
`type` is the action for moving between fields or spreadsheet cells. A
multi-line paste into a LibreOffice Calc cell opens its Text Import dialog.
Terminals such as foot paste the primary selection on Shift+Insert, not the
clipboard: when no app reads all of a paste within 3 s, the result lists it in
`actions.unread_pastes`, and its hint suggests `type`.

X11 apps of Hyprland's XWayland paste the X server's clipboard, so the plugin
gives the window's app, and no other X11 app, the agent's text for it. GTK, Qt
and Chromium apps paste that way, but not Tk apps, which paste the primary
selection on Shift+Insert as terminals do.

Wine apps, Proton's among them, paste on X11 and on Wayland. The apps of a
Wine prefix share one clipboard, which the prefix's desktop process reads, on
Wayland as clipboard managers do. So the plugin gives that process the agent's
text, and the other apps of the prefix can paste it too, until your input to
one of them.

While your clipboard is a copy that you made in an X11 app, or in the window's
Wine prefix, a paste would end that copy, which only its app holds. Then `act`
types the text instead and says so in its hint. It refuses a text with line
breaks, tabs or other control characters with `unsupported` before it sends
anything, as typing them would press keys such as Enter, Tab and BackSpace. A
copy that you make in another app, or a clipboard manager that takes over your
copies, such as `wl-clip-persist`, makes pastes work again.

The agent clipboard is one for all agents. Pastes take turns, but a copy
that input makes in another app, such as Ctrl+C there, replaces it at once,
also while a paste waits for its app to read it. That app then pastes the
other copy, and the result lists the paste in `actions.unread_pastes`.

### Copying

What the agent copies in a Wayland window, with Ctrl+C or a copy button, goes
to the agent clipboard, where `wl-paste` and other programs outside cannot see
it. So `act` returns the text of the copy: when the window's app made the agent
clipboard a copy of its own during the call, or after the session's last `act`
on the window had returned, as Chromium's copy buttons write a moment after the
click, the result has the copy in `actions.copied` and a line in its summary,
such as `copied to the agent clipboard, 9 bytes: "agentcopy"`.
`actions.copied` holds:

- `text`: the text, at most 16384 bytes of it. Absent when the copy offers no
  text, such as a copied image, whose `types` it lists instead.
- `bytes`: the bytes of `text`.
- `truncated`: present when the copy is longer than `text`.
- `incomplete`: present when the app did not write all of its text within a
  second.

The plugin asks the app for the text as a paste would, only for that `act`,
and only for a copy of the window's own app: the agent clipboard is one for
all agents, so a copy that another agent made in another window of the same app
at that time would be reported too. A copy that your input ended before the
result was ready is not reported. A slow app may keep `act` up to a second
and a half past its deadline while the plugin reads its text. A copy that `act`
could not read, as when the plugin did not answer in that time, comes with the
next `act` on the window, and so does the copy of a call that was cancelled. An X11 app's copy stays in its X server and is
not reported.

### Clicks that follow each other

A checkbox, a slider or a text field of a GTK 4 app fades from one state to the next for 100 to 400 ms after a
click. The next action does not need the end of that. So in a GTK 4 or Qt app on Wayland that has loaded no browser engine,
`act` goes on 50 ms after a click, or after keys that a click follows, once the app's answers to pings show that it
has [handled the input](automation.md#waiting). It still waits for the window to be quiet:

- when the window has drawn where the next click presses, as when a row opens above it and moves it down, or when it is the same control again,
- when a menu or list that the app asked for has not drawn yet,
- while the app does not answer, as one that is busy with the click, for up to a second,
- before a pause, a motion, a scroll, a path or a look, before which nothing looks at the window again,
- when you have your keyboard or pointer in a window of the same app.

Right before the press, 60 ms after the pointer got there, `act` looks again: a menu that the app opened from a timer
after the click is found as well, see [below](#a-press-outside-an-open-popup), and a layout that began to move under the
pointer comes to rest first.

The wait at the end of the batch, before the shot, is the same for every app.

### A press outside an open popup

A menu or a dropdown's list closes when a click comes outside it, and apps
such as Qt give that click to nothing else, also when the user clicks. So
before a click or a path with a button that comes after a click, a path with
a button, keys or text of the same batch, `act` reads the window's popups
once the window has answered that input. When a popup that takes the pointer and keys while it is open, as menus
and lists do and tooltips do not, is open, and the press lies outside every
popup of the window, `act` sends neither the press nor the actions after it.
A dropdown of Qt with the platform theme of GTK does this on Enter: the list
closes, and the press of the same key opens it again.

```text
3/4 delivered, actions[3] (click) and after held back: popup open · redraw observed · quiet 200 ms · 652 ms · shot s2 = s1 + 2 changes · lease 60 s
actions[3] (click) and the actions after it were not sent: the window had a popup open, such as a menu or a dropdown's list, and the press lay outside it, where it would only close the popup. Look at the shot: act in the popup, or close it, for example with Escape, and send what is left again.
```

The result is that of the actions before the press, with `delivery`
`partial`, `failed_index` at the press and `held_back` naming the reason,
and its shot shows the popup. A press in a popup, or one in the first action
of a batch, goes out as before: the shot it comes from shows what is open.

## macro

`act` sends its actions one after the other and leaves nothing pressed. A
macro is for what that cannot do: its events go out by a clock, so keys and
buttons can stay down while other things happen, for a set time or from one
call to the next.

```json
{"shot":"s4","events":[[0,"move",200,120],[0,"mouse_down"],[1000,"mouse_up"]]}
```

| Event | Meaning |
| --- | --- |
| `[t_ms, "key_down", keys]`, `[t_ms, "key_up", keys]` | Press the keys in order, or release them in reverse. `keys` is a name or an array, as for `act`'s `key`. |
| `[t_ms, "mouse_down", button?]`, `[t_ms, "mouse_up", button?]` | Press or release `left`, the default, `right` or `middle`, where the pointer is. `left_mouse_down` and `left_mouse_up` of Anthropic's computer use tool are taken too. |
| `[t_ms, "move", x, y, ms?]` | Move the pointer to a point of the call's shot. With `ms` it glides there in that time from where the move before it ended, also the last move of an earlier call. Without it, it jumps. |
| `[t_ms, "look", dx, dy, ms?]` | Turn a 3D view by mouse counts, as [`act`'s look](#turning-a-3d-view) does, in `ms` or else at the look's own pace. It holds no button: a `mouse_down` before it does. |
| `[t_ms, "scroll", dy, dx?]` | Wheel notches at the pointer, positive down and right, 20 ms apart. The macro ends 20 ms after the last notch at the earliest. |

`t_ms` counts from when the call's events are taken, and the events may come
in any order. A call takes up to 2000 events, which end up to `macro-max-ms`
ahead, 10 minutes by default, with the time that a move, a look or a scroll
takes. A `key_up` or a `mouse_up` of what is not down does nothing. They get no pacing: a press comes at its time, also right
after a move. A move or a look that starts before the one before it has ended
is refused, as the pointer is one. Events that are refused are not scheduled,
none of the call's.

- **The call returns after its last event**, waits for the window as `act`
  does, with the short wait of [a game that keeps drawing](#a-game-that-keeps-drawing),
  and returns what changed. The summary counts that wait's time from the
  last event, as in `quiet 200 ms · 415 ms after the last event`: the call
  itself took the events' time before it. It waits for the macro's last
  event, also when that is one of an earlier call, and is refused with
  `deadline` before anything is sent when that does not fit in
  `deadline_ms`.
- **`detach` true returns as the events start**, with the shot of that
  moment and without a wait for the window. `screenshot` shows the window
  while they run.
- **A further call adds events** to the macro that runs, and a call without
  events waits for its last event, or returns at its deadline with the macro
  still running. The events of all calls go out in the
  order of their times, so a release from an earlier call can come after a
  press from a later one. The calls of a session on the window take turns,
  and one that gets no turn within its `deadline_ms` fails with `deadline`.
- **A macro call that is cancelled ends the macro**, also in its wait for the
  window, which releases what it holds and drops the events that are left.
- **What the events leave down stays down** after the call. The macro then
  holds it until an event of a later call releases it, until `release`, or
  until `lease-ms` have passed since this session's last `act`, `macro` or
  `screenshot` on the window. Each of their results starts that time again
  and names it, as `macro holds right for 60 s after this call` and in
  `macro.hold_s`.
  So an agent can look in the middle of a drag: press and move in one call,
  take a `screenshot`, and move on and release in another.
- **`act` works beside a macro** on the same window, through the macro's
  sender. The macro and `act` each release only what they pressed. While the
  macro holds a key or a button, a press of it by `act` is not sent, and the
  result counts it in `macro.swallowed`: a click while the macro holds that
  button is no click to the app. The pointer is one, so a move of `act`
  during a macro's drag moves the drag.

```json
{"window":"0x55d1c0a3e4b0","detach":true,"events":[[0,"key_down","w"],[500,"look",600,0,2000],[3000,"key_up","w"]]}
```

A point of a `move` is a place in the window as its shot showed it. When the
window has another size by the time the move is due, the move is skipped, and
so are the `mouse_down` and `scroll` events after it, which would land where
the pointer was left. Keys, `mouse_up` and `look` go on, and a move of a later
call, read from a new shot, puts the pointer in place again. The next result
of the window counts the skipped events in `macro.skipped` and says
`3 events skipped as the window was resized`, also when the macro has ended
by then. A button that the macro holds stays down through the resize. A window that only moves, as when a neighbour
opens on a tiling layout, keeps its size and loses nothing.

Every result of the window names its macro, in `macro` and in the summary:
`macro running, 2.4 s left` while events are still to come, with
`then holds left button` when they leave something down, and
`macro holds left button for 60 s after this call` once only that is left. A macro whose last
event has gone out and that holds nothing is gone without a word. One that
ended otherwise is named once, in the next result of the window:

| `macro.ended` | Why |
| --- | --- |
| `expired` | It only held something, and `lease-ms` passed without a call on the window. |
| `input_paused` | The plugin paused input to the window, as when you use the window or another one of its app while the macro holds something there. |
| `device_replaced` | The window was resized, and a button that the macro held or was pressing did not outlast it: a press or a release was on its way, the resize ended a drag, or the window no longer had the button down. |
| `disconnected` | The window closed, or another sender took its socket. |
| `stalled`, `failed` | The plugin or the macro's sender stopped answering, or an event could not be sent. |

Each of them released what the macro held.

A macro that holds a key or a button needs the window's `hold` capability, as
a path with a button does. A window that can hold a [focus lease](#focus-lease)
keeps its emulated focus for as long as the macro lives. One that cannot, as
an X11 window, keeps it while the macro holds something or has sent input in
the last second, so a pause in which nothing is held can end a pointer lock
there.

While a macro lives, it keeps its window and its app's input to itself, see
[Several agents at once](#several-agents-at-once).

## Focus lease

Without a lease, a window loses its emulated focus when a batch ends, and
popovers or dropdowns that close on focus loss may be gone by the agent's
next call. An `act` that sends input to a window with the `lease` capability
starts or renews a **focus lease** of 60 seconds (`lease-ms`): the
window keeps its emulated pointer and keyboard focus between calls, so a
field that a click focused still takes the keys of the next call.

- An `act` without actions renews a held lease but starts none.
- `release` and `close` end the lease, whichever session holds it. It also
  ends when the window closes, when its time is up, when the session ends,
  and as soon as your keyboard focus moves to a window of the same Wayland
  connection.
- No key or button stays pressed between calls, but what a [macro](#macro)
  holds.
- The app shows itself as focused while you work elsewhere. Your real input
  is not affected.

X11 windows, and windows that share a Wayland connection with the window you
are using, cannot hold a lease. `windows` names the capabilities a window
lacks.

## Windows that the agent's input opens

A dialog, popup or file chooser that the agent's input opens opens silently
on the workspace of the window it came from, not on yours (see
[New windows](automation.md#new-windows)). `act` lists every window that
appeared during the call as a new window. It returns a shot of each one that
came from the target, up to 3 new and late windows together, unless
`capture` is `"none"` or no time is left. Take a screenshot of the others
before acting in them. After input that
can open a window, such as a click or Enter, it keeps watching for
`--new-window-grace-ms` (500 ms) after its wait. What the call has watched
already counts towards that time: what `wait.quiet_ms` is above its default of
200, once the window has settled, the time that a scroll of a whole page took after
the actions before it had settled, the time that a busy app held the wait after the window
had been quiet, and pauses that end the batch, which leave at
least 200 ms of it.

A window that maps later, such as a file chooser of another process that
appears a second or two after the click, is a **late window**: the session's
next `act`, `screenshot` or `windows` reports it once, with a shot, if it
maps within 2 minutes after that `act`. `windows` with `wait_ms` waits for it.
An agent can send that call together with the click. When the `act` has already
reported the window by then, a `windows` call without `match` that comes within
300 ms of its result returns at once and names the window. A later call waits
for another one.

When the window that got the input closes, such as a dialog after its OK
button, the result says `window closed` and returns a shot of the window it
came from, where the agent goes on.

### X11 menus

An X11 app opens its menus, dropdown lists and tooltips in windows of their
own, override-redirect windows that the window manager does not manage. `act`
lists them as new windows. Escape sent to the menu's window, or a click in
the app's window outside it, dismisses a menu, and a click on an item picks it.

`close` refuses them with `unsupported`, and its hint names these ways.
Hyprland's close dispatcher sends an X11 window the `WM_DELETE_WINDOW` request
when the window takes it. Otherwise it kills the window's X client, which
ends the whole app and loses its unsaved work. A menu that takes the request
fares no better: GTK 3 destroys the menu under its combo box, which crashes
the app once the combo box opens again. For the same reason `close` refuses an
app's own X11 window that takes no `WM_DELETE_WINDOW`, which few apps lack:
quit such an app from within it. See [X11 windows](automation.md#x11-windows).

## Recording a demo

Set `"record":"video"` on the first `act` you want to show. The server
samples the window during input, including [key holds](#holding-keys) and
pauses, and while `act` waits for a redraw. It skips gaps between calls.
To keep recording for a set time, put a `pause` in the call, as long as
`deadline_ms` leaves time for.
Recording needs `ffmpeg` with libx264, which the Nix package supplies.

Try these MCP calls in one session with `foot` installed. `launch` opens a
terminal on a hidden workspace. Use the window address it returns in place
of `0xa1` in the next three calls.

```text
launch {"workspace":"record-demo","command":["foot","-f","monospace:size=32","sh","-c",
        "read start; for i in $(seq 20); do printf ==; sleep 0.1; done; read end"]}
act    {"window":"0xa1","record":"video","actions":[["key","enter"],["pause",2500]]}
act    {"window":"0xa1","record":"stop"}
close  {"window":"0xa1"}
```

Enter starts the loop, which prints two `=` signs every 100 ms for about
two seconds. The 2500 ms pause keeps the growing line in the recording.
The clip lasts about five seconds with the redraw wait, a second showing
the result and one extra second on the last frame. The `stop` call adds no
step here. It saves the MP4 and returns its path.

```text
recording saved: /home/me/Videos/hyprmasq/20261030-141203.mp4 (0:05, 1 step, 14 kB)
```

Setting `record` to `"video"` or `"slides"` starts recording just before
that call's input. Leave `record` out of subsequent calls until you stop.
Each `act` in the session records the window it drives, so a separate dialog
appears when the agent acts on it. To show a slow load, call `act` again
without actions to wait for a change. You can include actions in the
`"record":"stop"` call to record one last step.

- **video** plays each step at real speed and holds its result for a second.
  `record.fps` sets the MP4 frame rate and the sampling limit (10 frames per
  second by default, configurable from 1 to 30). While the encoder works,
  one more frame can wait for it. Until the encoder takes that frame, the
  server skips further captures. When capture or encoding is slow, the
  video repeats frames to keep time and can miss brief changes.
- **slides** mode uses the stills that `act` already captures. It shows
  the input drawn on the starting frame for a second, then the result for
  a second and a half, longer for a new caption that needs time to read.
- **The input is drawn in**: a pointer in the color of the plugin's
  [virtual cursor](automation.md#configuration), a ripple at each click, the
  path of a drag, and the keys in a bar below the window. Typing shows as
  `typing 12 characters` without the text, which may be a password that its
  field hides.
- **`caption`** sets a line in that bar, shown from its step until the next
  caption. An empty caption removes it.
- A call that only starts or stops a recording defaults to
  `expect_change: false`.

One recording runs per session, and its acts record one at a time: an act
that waits for another one's step counts the wait towards its `deadline_ms`,
as it does for the window lock. Starting a second recording and a `stop`
without one fail with `invalid_arguments` before anything is sent. A
`caption` without a recording is ignored, and the act runs as it would
without it. A start that cannot run ffmpeg or create the directory fails
with `recording_failed`. A recording stops itself after `record.max-steps`
steps or `record.max-minutes` minutes of video and says so in that act's
result, and when the session ends, the server saves it as a stop would.

Cancelling an act leaves the recording running unless the act stops it
or reaches a recording limit. Once the act's result is ready, the video
encoder gets the time left in `deadline_ms` to catch up
and write the result, with a minimum of one second and a maximum of five.
If a write times out, the act still returns its result and reports that the
recording stopped. The server keeps the partial video. A short recording
may have ended before ffmpeg wrote the first playable fragment.

Saving the files on `stop` or at a recording limit gets a separate 30 seconds,
including the GIF when enabled. If the session ends during a save, the
server waits for it to finish. If a recording is still running when the
session ends, the server allows 10 seconds to save it.

The video is a silent H.264 MP4 in `record.dir`, `~/Videos/hyprmasq` by
default, named after the time the recording started. The first frame sets
the size of the picture above the caption bar. A bigger window is shrunk to
fit, and a smaller one is centred. Enable `record.gif` in the
[configuration](#configuration) to save a GIF of the steps next to the MP4.
Video mode uses x264's `ultrafast` preset with up to three B-frames to reduce
CPU use during capture. This can produce larger files.

While the recording runs, ffmpeg writes a fragmented `.part.mp4`, which plays
up to its last fragment even when the server is killed. The agent passes no
path, and the server never deletes a recording.

Getting the video into a pull request is the agent's job. GitHub has no API
to attach a file to a pull request, so agents host it elsewhere, for example
as a release asset with `gh release upload`, or attach it through the file
chooser of the pull request page in your browser.

## Failures

Each result starts with a one-line summary, followed by a hint when one is
needed. A failure reads `error <code>: <message>` and says what was sent:

| `delivery` | Meaning |
| --- | --- |
| `none` | Nothing was sent. Safe to fix and retry. |
| `complete` | Every action reached the application. Only the shot shows whether it took effect. |
| `partial` | The actions before the failed one were delivered, the failed one maybe in part. |
| `uncertain` | The connection ended before the plugin confirmed everything sent. |

Hints never suggest repeating input whose delivery is `partial` or
`uncertain` before looking at a fresh shot. A failure before any input comes
with a fresh shot when the window is known. A failed capture after delivered
input is not an error.

| Code | Meaning |
| --- | --- |
| `invalid_arguments` | An argument is wrong, named by its path, such as `actions[0].count`, or the batch does not fit in `deadline_ms`. |
| `window_gone` | The window closed, or another window has its address now. |
| `stale_shot` | The shot is unknown, of another window, shows an older frame, or the window was resized or its target moved since the shot. |
| `out_of_bounds` | A point lies outside the shot, or outside what pointer input can reach. |
| `cannot_type` | The keymap cannot produce a character. |
| `unsupported` | The window lacks a capability the batch needs, such as `hold` while the user goes on using it, a paste with line breaks or other control characters would end your copy in an X11 app, or `close` would end or break the window's whole X11 app. |
| `input_paused` | The plugin paused input: the user held a button or key in a window of the same Wayland connection, their own input or focus ended a button or key that the input held there, or, for an X11 window, the user is in another window of its X server. |
| `deadline` | The deadline arrived before or while the input was sent, or `launch` found no window within `timeout_ms`, while the command still ran. |
| `exited` | The command of `launch` and every process it started have exited without opening a window. See [A command that exits](#a-command-that-exits). |
| `busy` | A [macro](#macro) keeps the window's input, or that of its app, to itself. Nothing was sent. |
| `cancelled` | The server is shutting down, or the call was cancelled. |
| `unconfirmed`, `connect_failed`, `no_devices` | The sender could not deliver or confirm the input. |
| `hook_held` | Another Hyprland plugin hooks a function that hyprmasq needs for the input or the launch, which the message names. Nothing was sent or started, and screenshots still work. See [Other plugins](automation.md#other-plugins). |
| `plugin_missing`, `plugin_version` | The plugin is not loaded in this Hyprland, or has another interface version than the server. When the plugin refused to load into this Hyprland's build, `plugin_missing` says why, from the note `hyprmasq-refused` that it leaves next to Hyprland's socket. |
| `recording_failed` | A recording could not start: ffmpeg cannot be run, or the directory cannot be created. Nothing was sent. |
| `internal` | Anything else. |

`no_redraw` and `timeout` are not errors: they are wait outcomes, returned
with a shot and a hint.

### Splash screens

`launch` returns the app's window, not its splash screen:

- **An X11 splash screen**, a window whose `_NET_WM_WINDOW_TYPE` is
  `_NET_WM_WINDOW_TYPE_SPLASH`, such as LibreOffice's: `launch` waits for the
  next window, up to 10 s after the splash screen opened. When none comes, as
  from an app that has no other window, it returns the splash screen, and the
  hint says so. `new_windows` leaves out a splash screen that was passed over.
- **A window that closes before it has settled**, such as Inkscape's splash
  screen: `launch` waits up to 5 s more for the next one. When none comes, it
  fails with `window_gone`. When [the command exits](#a-command-that-exits)
  meanwhile, it does so as soon as `exited` would come, with the same hint and
  `new_windows`.

Both waits end with `timeout_ms`. On a desktop, the windows of LibreOffice,
Inkscape and GIMP opened within 6.9 s of the splash screen, and within 1.2 s of
its closing. GIMP took longer in a VM without a GPU.

Wayland has no type for a splash screen, and some X11 apps give theirs another
type, as Inkscape does. Such a splash screen is returned as the app's window
when it stays open and stops drawing for 300 ms, as GIMP's does at a slow start
on Wayland. Call `windows` with `match` and `wait_ms` to find the window that
follows it. With a plugin from before this, the same is true of every X11
splash screen.

### A command that exits

`launch` waits for a window for as long as any process of the command runs,
up to `timeout_ms`. An application whose launcher forks it away and exits is
still found. Once the last process has exited, no window of the launch can
come any more, and `launch` fails with `exited` and the command's exit
status:

- **The command failed:** the result comes at once. Status 127 usually means
  that a program was not found on Hyprland's `PATH`.
- **It exited with 0, or the status is not known:** it may have handed over to
  an instance that is already running, as `firefox` and `chromium` do while
  they are open. `launch` then waits up to a second more, and ends as soon as a
  window opens.

A window that opened since the launch and belongs to no other launch comes in
`new_windows` and is named in the hint. It is only a guess: the user may have
opened it. It opens where Hyprland puts it, not on the launch's workspace.

With a plugin from before this, `launch` waits for `timeout_ms`.

## Several agents at once

Several servers can drive one desktop, such as one per agent, through lock
files in `$XDG_RUNTIME_DIR/hyprmasq/<instance>/`. Scripts that run
`hyprmasq-input` directly take no locks.

- **One window:** calls take turns. Each `act` holds the window from before
  its input until its result is captured.
- **Windows of one app:** input takes turns, and waits and captures run at
  the same time. The windows of one process share a Wayland connection,
  whose focus and modifiers the plugin lends to each target, such as two
  windows of one browser. All X11 windows of Hyprland's XWayland share one
  X server, whose focus works the same way. Start a separate instance of an
  app, such as a browser with its own profile, to drive its windows at the
  same time.
- **Windows of different apps:** input runs at the same time.
- **Macros:** a [macro](#macro) keeps its window's lock and its app's input
  for as long as it lives, also while it only holds something. Its own
  session's calls on that window run beside it. Every other call that would
  send input to the window, or to another window of its app, sends nothing
  and fails with `busy`. A call of another session first waits for a macro
  that ends within the call's deadline. Input to another window of the app
  would take the connection's focus, and with it the keys and buttons that
  the macro holds.
- **Pastes:** the plugin holds one agent clipboard, so batches with a
  `paste` take turns, whatever their windows.

A batch holds these locks while it is sent, its `pause` actions included,
and the wait for a redraw runs after it lets them go. Waiting for a lock
counts against `deadline_ms`, and a call that gets none in time fails with
`deadline` and sends nothing.

## Configuration

The server reads its settings from the first file that exists of
`$XDG_CONFIG_HOME/hyprmasq/mcp.toml`, `~/.config/hyprmasq/mcp.toml` by
default, and `hyprmasq/mcp.toml` in each directory of `$XDG_CONFIG_DIRS`,
`/etc/xdg` by default, or from the file that `--config` names. Only that one
file is read. Each agent session starts its own server, so a change applies
from the next session on. The [NixOS module](installation.md#nixos-module)
writes `/etc/xdg/hyprmasq/mcp.toml` from `programs.hyprmasq.mcpSettings`.

```toml
# ~/.config/hyprmasq/mcp.toml
max-image-size = 1280

[record]
dir = "~/Videos/hyprmasq"
gif = true
```

| Key | Option | Default | Meaning |
| --- | --- | --- | --- |
| `input` | `--input PATH` | `hyprmasq-input` on `PATH` | The sender to run for each batch. The Nix package's `hyprmasq-mcp` wrapper puts its own `hyprmasq-input` first on `PATH`. |
| `max-image-size` | `--max-image-size N` | `1280` | Fit shots, zooms included, within N pixels on their long side. `0` keeps the monitor's scale. |
| `min-zoom-size` | `--min-zoom-size N` | `768` | Enlarge a zoom that `screenshot` or `act`'s `capture` asks for, when its long side is under N pixels, by the smallest whole factor that reaches N, at most 4 and within `max-image-size`. `0` leaves zooms as captured. |
| `lease-ms` | `--lease-ms MS` | `60000` | Length of the focus lease that each `act` starts or renews, 1 to 600000. A macro that only holds something ends this long after the session's last call on its window. |
| `macro` | `--macro=false` | `true` | Offer the `macro` tool. Without it, the tool is not listed. |
| `macro-max-ms` | `--macro-max-ms MS` | `600000` | How far ahead a macro's events may be scheduled, 1000 to 3600000. |
| `new-window-grace-ms` | `--new-window-grace-ms MS` | `500` | How long `act` keeps watching for new windows after its wait, when it delivered input, 0 to 5000. Not after the short wait of [a game that keeps drawing](#a-game-that-keeps-drawing). |
| `structured-content` | `--structured-content auto\|always\|never` | `auto` | Whether results carry MCP structured content next to the text. `auto` leaves it out for clients named `claude-code`, which would show it to the model instead of the shorter text. |
| `record.dir` | | `~/Videos/hyprmasq` | The directory of [recordings](#recording-a-demo), created with mode `0700` when it is missing. A leading `~` and variables such as `$HOME` are expanded when a recording starts. |
| `record.gif` | | `false` | Also save a GIF of the steps next to each video. |
| `record.gif-width` | | `800` | The most pixels the GIF is wide, 128 to 3840. |
| `record.fps` | | `10` | The video frame rate, 1 to 30. Each capture renders the window on Hyprland's main thread. The server allows one capture at a time and waits at least as long as that capture took before starting another, so the video can have fewer distinct frames. |
| `record.max-steps` | | `500` | The steps after which a recording stops, 1 to 10000. |
| `record.max-minutes` | | `10` | The minutes of video after which a recording stops, 1 to 120. |
| `record.ffmpeg` | | `ffmpeg` on `PATH` | The ffmpeg to run, which needs libx264. The Nix package's wrapper puts one on `PATH`. A custom wrapper must run ffmpeg in the foreground and return its exit status. |
| | `--config FILE` | | Read this file instead of searching for one. It must exist. |
| | `--check` | | Check the installation without starting the server, print a line for each check and exit, see below. |
| | `--version` | | Print the version and exit. |

An option overrides the key of the same name in the file. A key that the
server does not know, a value of the wrong type and a value out of range end
it at start with status 2 and a message that names the file and the key, as an
invalid option does, so a misspelled key cannot go unnoticed. A client shows
that as a server that failed to start.

The server needs `XDG_RUNTIME_DIR` and `HYPRLAND_INSTANCE_SIGNATURE` of the
Hyprland it drives, which it inherits when the agent runs inside the
Hyprland session and the client passes them on (see
[Client notes](#client-notes) for Codex), and the plugin loaded with the same
interface version.

`hyprmasq-mcp --check`, run in the Hyprland session with the options that the
client passes, checks all of that without starting the server. It prints a
line on stdout for each check, `ok`, `FAIL`, `warn` or `skip`, followed by a
summary:

```
ok   configuration: /home/me/.config/hyprmasq/mcp.toml
ok   environment: Hyprland 11cbc6c5…_1794313750_259448970 under /run/user/1000
ok   plugin: hyprmasq 0.6.0, interface 6
ok   hooks: all 9 groups of hooks install
ok   hyprmasq-input: /usr/bin/hyprmasq-input, hyprmasq-input 0.6.0
warn ffmpeg: recording needs ffmpeg with the libx264 encoder, which /usr/bin/ffmpeg does not have; everything but recordings works without it
hyprmasq-mcp is ready, with 1 warning
```

| Check | Fails when |
| --- | --- |
| `configuration` | Never, since a configuration file or option that is not valid ends `--check` with status 2 before any check, as it ends the server. |
| `environment` | `XDG_RUNTIME_DIR` or `HYPRLAND_INSTANCE_SIGNATURE` is missing, or the directory for screenshots under them contains whitespace. |
| `plugin` | Hyprland's socket cannot be reached, the plugin is not loaded, with the reason it left in `hyprmasq-refused` when it refused to load, or its interface is not the server's. |
| `hooks` | `hyprctl hyprmasq hooks check` reports a group of hooks that the running Hyprland refuses, which the line names with the reason. |
| `hyprmasq-input` | The binary that `input` or `--input` names, or `hyprmasq-input` on `PATH`, is missing or does not start, as when its libraries are missing, which `--check` finds by running it with `--version`. |
| `ffmpeg` | Never. It warns when the ffmpeg of `record.ffmpeg` cannot be run or lacks libx264, which only [recordings](#recording-a-demo) need. |

A check that needs an earlier one, such as `hooks` after `plugin`, is skipped
when that one fails. The exit status is 0 when every check passes or only
warns, 1 when one fails, and 2 for an option or configuration file that is not
valid.

The session ends when the client closes stdin or stdout, or on SIGINT,
SIGTERM or SIGHUP. The server then cancels running calls, releases its
leases, saves a recording that still runs and deletes its shots. Sockets and
launched windows stay open, and only `close` closes windows.

## Client notes

**Claude Code** shows a result's structured content to the model in place of
its text, so with the default `--structured-content auto` the server sends it
none.

**Codex** starts MCP servers without the session's environment. Pass on
the Hyprland with `env_vars = ["XDG_RUNTIME_DIR",
"HYPRLAND_INSTANCE_SIGNATURE"]` in the server's table, or the server exits at
start and Codex lists no hyprmasq tools. Codex asks for approval before
calling a tool that is not marked read-only, and no hyprmasq tool is.
`codex exec` with `approval_policy = "never"` cannot ask and fails those
calls. Set
`default_tools_approval_mode = "approve"` for the server, or approve single
tools. Codex waits 60 seconds for a tool call by default. A `launch` can take
its `timeout_ms` plus about 6 seconds, so raise `tool_timeout_sec` for long
launches. See [Installation](installation.md#mcp-server).

**pi** needs `"exposure": "direct"` so that the model sees the tools
themselves. pi then shows the model none of the server's instructions, which
loses nothing: the tool descriptions and the [first view](#the-first-view-of-a-window)
carry every rule.

## Limits

- Pointer input cannot reach the parts of a popup above or left of its
  window. `act` refuses such points with `out_of_bounds`.
- Windows without the `lease` capability lose their emulated focus when the
  batch ends, and what the app closes on focus loss may be gone in the act's
  own shot.
- A shortcut sent to a window that shares its Wayland connection with the
  window you are using may do nothing if the app takes more than a quarter of
  a second to run it.
- A window moved during a batch without changing size is not noticed.
- When another X11 window of the same X server covers the point of a scroll
  in an X11 window, as the X server stacks them, GTK 3 and Chromium count
  only the first notch of each scroll.
- A `look` and the keys of the same batch go out one after the other, so an
  agent cannot turn a view while it holds a key, as to walk and turn at once.
  A window on the Wayland connection of the window with your pointer, as
  every X11 window is while your pointer is on another one, gets no pointer
  lock from hyprmasq, so a look without a button turns there only once the
  app works without the lock's grant, as XWayland does.
- The comparison misses changes below its thresholds, such as a faint hover
  highlight, and a window that keeps animating tends to get full shots.
- A hidden window that only animates, such as a spinner, shows the frame of
  its animation from when it was last driven.
- `close` cannot tell whether a window of xwayland-satellite takes
  `WM_DELETE_WINDOW`, since to Hyprland it is a Wayland window. Satellite
  kills the X client of one that does not, which ends its app.
- An `XDG_RUNTIME_DIR` that contains whitespace is not supported.
- Video mode records frames only while an `act` runs. What a window shows
  between calls, such as an animation that ends before the next call, is not
  in the video.
- A recording shows the window that each step drives, with its popups, and
  nothing else of the desktop. Where the pointer was before a step's input is
  known only from earlier steps in the same window.
