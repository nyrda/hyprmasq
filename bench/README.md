# Benchmarks

`bench/` is a development tool for measuring hyprmasq with real agents. It is not part of what hyprmasq
installs. It requires Linux with KVM, Nix, and the agent CLIs logged in for the user running it. The default
agents use logged-in Claude Code and Codex. API-backed agents need their provider credentials.

Agents complete a task in an offline NixOS VM through `hyprmasq-mcp`. The benchmark grades the VM's state,
measures time on both sides of the MCP connection, and asks the agent for a debrief. It measures how agents
use hyprmasq and where hyprmasq costs them time. The tasks are board, calc, files, forgejo, form, inkscape,
pano, steer, stock, thunderbird and trace.

Run results are in [docs/benchmarks.md](../docs/benchmarks.md). `export.py` turns results directories into the
datasets that page is generated from, and `render.py` draws its figures and tables; see
[Updating the results](#updating-the-results). `render.py` draws
[docs/comparison.md](../docs/comparison.md) as well, with its pages of
[numbers](../docs/comparison-numbers.md) and of [macOS](../docs/comparison-macos.md), from the datasets in
`docs/comparison/data` that `export.py` writes of the other backends' runs.

## Updating the results

[docs/benchmarks/data](../docs/benchmarks/data) holds one JSON file per set of runs, with one run a line.
`bench/export.py` writes such a file from the results directories that `bench/run.py` filled. It leaves out
transcripts, answers, paths, host names and accounts:

```sh
python3 bench/export.py --out docs/benchmarks/data/next-run.json \
  --fail calc/RUN="agent did not finish" \
  bench/results/next-run/board-dnd bench/results/next-run/calc
```

`--fail` counts a run as failed although the VM's check passed it, and records the reason. Each run records its task's
variant, its `backend`, `prompt` and `browser` (see [Cua Driver](#cua-driver)), the tool's `refusals`, and its `context`
as `summary.json` has it (see [Measures](#measures)). A Cua run's `act_s` is `null`: it has no act calls. A dataset
holds one backend, one prompt and one browser of each task. `--several-machines` takes runs that `bench/dispatch.py` spread over several machines into one dataset, each
run with its CPU. `--agent PATTERN` keeps only the runs of the agents that match, as `dispatch.py`'s `agents=`
takes them, such as `'*:*@medium'`, so that one results directory gives several datasets. `python3 bench/render.py` generates each block of `docs/benchmarks.md`, `docs/comparison.md`, `docs/comparison-numbers.md` and
`docs/comparison-macos.md`
between `<!-- render DATASET VIEW [TASK] -->` and `<!-- /render -->` from a dataset. Where a block's data holds
several variants of a task, it names them by their variant too, such as `board-dnd`, and TASK takes that name. It also
writes the figures in `docs/benchmarks` and `docs/comparison`, one for GitHub's light theme and one for its dark
theme. Its docstring lists the views. CI runs `python3 bench/render.py --check`, which fails when a page or a figure
no longer matches the data.

## Tests

From the repository root:

```sh
bench/test.sh
```

This runs all `*_test.py` files, including the Calc checker through `nix-build bench/tasks/calc/check-test.nix`.
The Calc cases use headless LibreOffice in a Nix build. The suite starts no VMs or agents and uses no paid APIs.
It needs Python 3 and Nix. Ordinary `unittest` discovery skips these filenames and does not run the Calc cases.

To build a VM driver without running an agent:

```sh
nix-build bench/default.nix -A driver
# For another task, add --argstr task calc, files, forgejo, board, form, inkscape, pano, steer, stock or trace. Board also needs --argstr variant dnd or
# pointer, form its number of questions, such as --argstr variant 25, stock its number of entries, such as --argstr variant 400, trace its
# figure, river, and pano its panorama, borkum.
```

See [By hand](#by-hand) to boot that driver and probe MCP without an agent.

## Running

```sh
python3 bench/run.py                                    # 4 agents × 3 runs, the default
python3 bench/run.py --agent claude:claude-sonnet-5-6 --reps 1
python3 bench/run.py --agent pi:tensorx/deepseek/deepseek-v4.1-flash-1017 --agent claude-api:claude-haiku-5-5
python3 bench/run.py --out bench/results/my-run         # resumes: runs with a summary.json are skipped
python3 bench/run.py --source ../hyprmasq-feature       # the plugin and server of another worktree
python3 bench/run.py --task forgejo                     # another task: a directory under bench/tasks
python3 bench/run.py --display 2560x1440@1              # another monitor: WIDTHxHEIGHT@SCALE
python3 bench/run.py --max-calls 20                     # stop and fail a run at its 21st tool call
python3 bench/run.py --user-reply                       # answer an agent that stops without saying "Done" once
python3 bench/run.py --task board --variant pointer     # a task's variant: one of tasks/TASK/variants
python3 bench/run.py --task form --variant 10           # a quick probe: 10 questions instead of the default 25
python3 bench/run.py --task form --variant 25-no-dropdowns  # the form without dropdowns
python3 bench/run.py --rep 2 --rep 3                    # only these repetitions, instead of --reps
python3 bench/run.py --prompt comparison                # the tool-neutral prompt of a comparison
python3 bench/run.py --backend cua --prompt comparison --source ../hyprmasq-0.56  # Cua Driver instead of hyprmasq
python3 bench/run.py --backend hypruse --prompt comparison  # hypruse, or computer-use-linux, instead of hyprmasq
python3 bench/run.py --task board --browser chromium    # Chromium as the user's browser instead of Firefox
python3 bench/run.py --desktop omarchy                  # Omarchy's key binds, portals and packages, for every backend
python3 bench/run.py --agent replay:codex-gpt-6.1-sol-1 --recordings bench/results/my-run  # a recorded run's calls again, no model
python3 bench/report.py bench/results/my-run            # the report again
```

`--source DIR` builds the plugin, `hyprmasq-mcp` and the NixOS module from another checkout, for example a
feature branch's worktree, so that a branch can be benchmarked without the benchmark in it. The plugin is
built from the files Git tracks there, as in a flake build. `source.json` in the results records its commit,
the task, its variant, the display, the backend, the prompt, the browser and the desktop, this benchmark's commit and
whether it had changes, the hash of the prompt and the debrief the agent gets, the agent's timeout, the budget of calls and
whether a debrief runs. `run.py` and `dispatch.py` refuse to add runs to a directory whose finished runs had another of
them, or that another build ran: each run's `run.json` records the store paths of the VM's driver, with its plugin and
server in it, and of the skill as `identity`, and `ready.json` those of the server and of Cua's plugin. So a change to the
benchmark takes a new results directory, which is what a series wants: its results stay one build's. A `source.json` from
before these fields counts as hyprmasq's with the task's own prompt, Firefox and the bare desktop, and is not compared
for the rest.

`--variant NAME` picks one of a task's variants, which `tasks/TASK/variants` lists, one a line. A task with that
file needs it, unless a line there is `NAME default`, which it then takes; others refuse it. A variant's directory,
`tasks/TASK/NAME`, may hold a `prompt.md` and a `debrief.md` of its own, which the agent then gets. `default.nix`
gives the variant to the task's `vm.nix` as `benchVariant`; the default results directory and the driver's name
carry it.

`--display WIDTHxHEIGHT@SCALE` sets the VM's monitor, in device pixels, by default `1920x1080@1`. Shots fit
within 1280 pixels and zooms come at the monitor's scale, so what agents can read depends on it. The VM draws
in software: at 3840×2160 everything draws slower, also hyprmasq's captures, so times compare only between runs
on the same display. `source.json` records it.

`--mcp-args` gives `hyprmasq-mcp` in the VM options of its own, such as `--max-image-size 1920`, and `source.json`
records them as `mcp_args`. The comparison's image size probe ran with it.

`--user-reply` has the user answer an agent once that ended its turn by itself without saying "Done", which every
task's prompt asks for at the end: such an agent stopped to ask the user something, such as whether to grant an access
that the task asks for, or gave up. The reply is "Yes, go ahead.", sent into the agent's session before the VM grades
the run. The agent goes on with its tools and the rest of its time, through a tap that counts the calls it made before
against `--max-calls`. The new tap starts a new `hyprmasq-mcp` in the VM, so the agent's shots from before are gone and
it takes a new one. An agent that timed out, spent its budget or has no time left gets no reply. The run's time, usage and final answer
are both turns', and `run.json` and `summary.json` record the reply as `user_reply`: the agent's message it answered,
the reply and the tool calls before it. Without the option no agent gets a reply, as in the published sets so far, and
`source.json` records it, so that a results directory holds runs of one or the other.

Codex also lets the model ask in the middle of its turn, with its own tool `request_user_input_async`, which returns at
once: the answer arrives as a new user message in the running turn, and the model's `clock.sleep` ends early when it does.
`codex exec` has no way to send one, so such an agent slept for minutes, waiting, and got the reply only if its last
message then did not say "Done". With `--user-reply`, a Codex run's `codex exec` therefore attaches to an app-server of
the run's own (`codex app-server --listen unix://…`, `codex exec --remote unix://…`), with the settings `codex exec` has
without it ([codex_reply.py](codex_reply.py)). `codex_reply.py` watches the session's rollout for the question and sends
the reply into the running turn through the server's `turn/steer`, as a second client of the server. The agent goes on
in the same turn, with the same tools and the same `hyprmasq-mcp`, and its shots stay. `user_reply` then holds the
questions with their options as `after` and `"via": "turn/steer"`, and `user_reply_error` in `run.json` says why a
question got no reply. The user still replies once: an agent that was answered in its turn gets no reply at its end.
This needs Codex 0.177 or later, whose `codex exec` has `--remote`.

`--lock FILE` holds a shared lock on FILE while each run's VM is up, for machines where other VMs, such as the VM
test under `flock FILE`, would not fit into memory next to the benchmark's. Benchmark VMs share the lock, so the
slots of `dispatch.py` run their VMs together, and `flock FILE`, which takes it exclusive, waits for them, as they
wait for it. flock lets a shared lock in beside another while an exclusive one waits, so slots whose runs overlap
would hold the lock for ever: a run does not take it while a process waits for it exclusive, which `/proc/locks`
shows, and the VM test gets its turn once the runs in progress end. A run waiting so, or for a VM test, has not
started: its agent and times wait with it.

`--cpus LIST`, such as `4-5,12-13`, runs each run's VM, the test driver and QEMU with all its threads, on those
CPUs alone, through the CPU affinity that they inherit from `run.py` and that any user may set. The agent and the
rest of the run go on running on any CPU. `run.json` records the CPUs as `cpus`. `dispatch.py`'s `cores=` gives each
slot such a list.

`--agent HARNESS:MODEL[@EFFORT]` is repeatable. HARNESS is one of:

- `claude`: Claude Code, with the user's login, a claude.ai subscription included;
- `codex`: Codex CLI, with the user's login;
- `claude-api`: Claude Code billed to the user's Anthropic API key instead, such as `claude-api:claude-sonnet-5-5`
  (see [API keys](#api-keys));
- `pi`: pi, with MODEL as `PROVIDER/MODEL` of the user's pi setup, such as
  `pi:tensorx/deepseek/deepseek-v4.1-flash-1017`. A run's directory has `_` for every `/` in the model.
- `agy`: the Antigravity CLI, with the user's Google login, such as `agy:gemini-4-neon@high`. MODEL is a model that
  `agy models` lists without its effort, and `@EFFORT` picks its variant, such as `gemini-4-neon-high`. See
  [Antigravity](#antigravity).
- `replay`: no agent and no model. MODEL names a recorded run, whose tool calls are sent again, and it takes no
  `@EFFORT`. See [Replaying a recorded run](#replaying-a-recorded-run).

`@EFFORT` sets the reasoning effort, such as `codex:gpt-6.1-sol@high`; see [Effort](#effort). The default is
`codex:gpt-6.1-sol`, `codex:gpt-6.1-terra`, `codex:gpt-6-astra`, `claude:claude-opus-5-6` and
`claude:claude-sonnet-5-6`.
Repetitions go round the agents, so a slow hour of one API does not land on one agent's runs only.

It needs KVM, Nix, and the harnesses of the agents logged in for the user who runs it; it uses those logins as they
are, subscriptions included. It copies no credentials off the machine: a run of the Claude subscription has its own
copy of the access token, without the refresh token, removed with the run's directory. A run takes the VM's boot (about a minute), the
agent, and the debrief; runs are sequential, so that they do not compete for the CPU. `dispatch.py` runs several at
once, each VM on cores of its own.

`--prompt comparison` gives the agent the task's `prompt-comparison.md` instead of its `prompt.md`, the wording of
the [comparisons](../docs/comparison.md) for every tool: the agent sees and controls the desktop only through its
desktop tools, and the user, working in another window, has authorized foreground input and focus changes if the
tools need them, but prefers ways that leave their window alone. The task's own prompt, which names hyprmasq and asks
not to disturb the user, stays the default, so that runs such as the 0.57.0 baseline can be repeated. `run.json` and
`source.json` record the prompt as `prompt`, `task` or `comparison`.

`--browser chromium` gives the user Chromium in place of Firefox in the tasks with a browser of the user's that list it
in `tasks/TASK/browsers`: board, trace and calc. It shows the same page, from the same server, in a window of the same
size on the same workspace, with a profile of its own (`~/.config/chromium-mara`) and the Forgejo task's policies
against first-run screens, sign-in and promotions ([tasks/browser.nix](tasks/browser.nix)), on Wayland, and with
`--force-renderer-accessibility` for Cua, as its browser guide asks. `vm.py`'s `start_browser` starts either browser.
The prompt and the debrief name Chromium where the task's text names Firefox. The checks are the same: the pages save
their state on their server, and calc reads Mara's tabs from Chromium's session file instead of Firefox's. Firefox
stays the default, and hyprmasq, which works with any browser, keeps it. `run.json` and `source.json` record the
browser as `browser`, and `run.py` refuses to mix browsers in one results directory.

`--desktop omarchy` gives the VM what a real Omarchy 4.5 desktop offers a tool, for every backend, in place of the bare
desktop the published benchmarks ran on, which stays the default, so that those can be repeated:

- Omarchy's workspace and window key binds and its input settings ([omarchy-desktop.lua](omarchy-desktop.lua)), but for
  binds that run its own scripts. `SUPER+2` reveals a workspace, as on the machine.
- The task's windows on numbered workspaces, from 2 up, in place of named ones, which those binds reach. vm.py's `move`
  maps the names, the user stays on workspace 1, and the measures of what disturbed the user read as before: a switch of the
  active workspace, a window opened on the user's and the time the focus was away.
- Its portals, Hyprland's and GTK's in its order, running for the whole session, and the session's variables.
- The commands of its package list that the tools call: `wtype`, `wl-copy`, `xdg-open`, `gdbus` and others.
- Chromium with `--force-renderer-accessibility` for every backend, so that all run the same browser.

What stays different from the real machine, and whether it matters, is in [capability-results.md](capability-results.md).

### Cua Driver

`--backend cua` runs the task with [Cua Driver](https://github.com/trycua/cua) in place of hyprmasq, set up as its
documentation sets it up on Linux and Hyprland, for comparing the two on the whole suite. The task, its VM, its
grading and the measures are the same: only the desktop tool differs.

- **Release:** Cua Driver 0.83.0, tag `cua-driver-rs-v0.83.0`, commit `7850821ec859224702479bab8615ec05aa2927be`, from
  the tag's source, unchanged ([cua/default.nix](cua/default.nix)). v3's first Cua runs had `0.56.0` and v2's
  `0.42.1`. The driver is built
  by Cua's own Nix package with the features of its Linux release binary (`portal-input`), the plugin with CMake as its
  README builds it, with `-DCUA_HYPRLAND_INPUT=ON` as its release build kit builds it, against the guest's Hyprland and
  with Hyprland's compiler, and its CTest suite passes.
- **Hyprland 0.57.2 & container mode:** since `0.56.0` it supports Hyprland 0.57.2 directly (fixing `0.42.1`'s missing
  `id` IPC field). With `--container`, `run.py` runs the guest in a rootless `systemd-nspawn` container sharing the host GPU
  (`/dev/dri`) over a Unix socket instead of a KVM VM, keeping Cua Driver's default agent cursor overlay enabled and
  eliminating v2's VM AT-SPI slowdown. Without `--container`, VMs still pass `--no-overlay` because software-compositing
  its full-screen layer surface burns >2 CPUs.
- **Plugin:** loaded and enabled as its README says: `hyprctl plugin load`, then
  `hl.config({plugin = {cua = {enabled = true}}})` in the configuration and `hyprctl reload`. `vm.py` waits for
  `hyprctl -j cua:status` to report its input transport ready, and `ready.json` keeps that status as `cua_status`, with
  the versions of Hyprland and the driver as `versions`, which `export.py` copies into each run. The VM's `kb_layout = "us"`
  compiles to the plain `evdev`/`pc105`/`us` keymap that its foreground keys ask for: they were not refused for the layout.
- **Server:** `cua-driver mcp`, served on the vsock port as `hyprmasq-mcp` is, with `CUA_DRIVER_RS_ENABLE_WAYLAND=1`
  (its skill's `LINUX.md`), the session's variables, and `CUA_DRIVER_RS_TELEMETRY_ENABLED=false`, as the VM is
  offline (its guide's Telemetry). It runs in Cua's default `standard` permission mode. The agent knows the server as
  `cua-driver`, the name in Cua's table of harnesses.
- **Tool list:** since 0.77.0 a bare `cua-driver mcp` lists four packed tools on Linux, `apps`, `computer`, `browser`
  and `recording`, in place of the full list. `apps` lists and selects only apps with a window on a shown workspace
  (`list_windows` with `on_screen_only`, its `live/apps.rs`), so an agent cannot select a task's window on its hidden
  workspace with them, and `computer` sends every action in the one delivery mode its host chose. `run.py --mcp-args`
  reaches the server, and the comparison runs it with `--mcp-args=--legacy-mcp`, Cua's option for the full tool list
  that 0.56.0 listed by default, which the rest of its skill is written for. `report.py` reads the packed tools'
  calls too: the actions of a `computer` batch, how far it went, and its guard's stops as stale targets.
- **Skill:** the skill pack as `cua-driver skills install` installs it on Linux, the release's `Skills/cua-driver`
  without the other platforms' guides, in an agent home of the run's own, and named at the start of the prompt, as
  the [laptop's runs](laptop/README.md) did. Claude Code gets `CLAUDE_CONFIG_DIR` with `skills/cua-driver`, its Skill
  tool beside the server's tools, `--setting-sources user`, which in that fresh home holds the skill alone, and
  `/cua-driver ` before the prompt. Codex gets a `HOME` with `.agents/skills/cua-driver`, its skills listed, and
  `$cua-driver ` before the prompt. The skill's guides, such as `LINUX.md` and `BROWSER.md`, are files that a real agent reads
  with its file tools. Here the agent has none, as no agent in the suite does, and reads them as the server's resources
  (`skill://cua-driver/LINUX.md`), the transport Cua ships for this, with Claude Code's `ListMcpResourcesTool` and
  `ReadMcpResourceTool` and Codex's `read_mcp_resource`. The debrief names Cua Driver where it named hyprmasq. pi does not
  run with Cua, whose documentation has pi call its CLI.
- **Agent cursor:** in `--container` mode on a host GPU, Cua Driver keeps its default cursor overlay enabled. In software-rendered
  VMs (without `--container`), the suite passes `cua-driver mcp --no-overlay`, because compositing its full-screen layer surface
  in software burned more than two of the VM's four CPUs and made walks 2 to 2.7 times as long (see [capability-results.md](capability-results.md)).
  No tool of the driver depends on it.
- **Desktop route:** with `--desktop omarchy`, its desktop tools reach a hidden window: `hotkey` with `super+2` reveals the
  window's workspace, and `click`, `drag`, `type_text` and `press_key` with `target: {kind: desktop}` then act on it, with
  `wtype` for text, as its skill's Desktop loop has it. This is what is left for an app that binds the user's seat more
  than once, as Firefox and Thunderbird do, whose `foreground` the plugin refuses.
- **Background input:** nothing to set up. Since [#6706](https://github.com/trycua/cua/pull/6706) the driver admits any
  native Wayland window whose app bound the plugin's agent seats, in place of the two Arch packages it admitted before.
- **Browser tools:** its documentation sends Chromium's pages to them. They have two ways in, and the suite gives both:
  - The user's own browser, with `cua-driver mcp --grant existing-profile` and `--force-renderer-accessibility` (its guide's
    Attach to a logged-in profile), wherever the user's browser is Chromium: the Forgejo task and `--browser chromium`.
    Calc needs it most, as its tabs are signed in and an isolated browser is not. `browser_prepare` then refuses with
    `browser_wrong_target_refused`, as its navigation to `chrome://inspect` needs a foreground adapter that Hyprland lacks
    (`no trusted Wayland compositor adapter`, `interaction/mod.rs`), where without the grant it refuses with
    `browser_consent_required`. `get_browser_state` before that says `browser_consent_required` either way, its way of
    saying "not attached yet", which `report.py` counts under its kind `setup`. With remote debugging on from the
    browser's start, as this refusal suggests, `browser_prepare` has an endpoint to find and attaches:
    `capability.py`'s case `attach-debugging-board-pointer`.
  - A browser of its own, `browser_prepare` with `allow_launch` and `isolated_new` (its guide's Use an isolated browser,
    which its skill prefers when a task needs no login). It launches only a root-owned file at a package's path, which
    NixOS lacks, so a VM with Chromium gets one at Arch's `/usr/lib/chromium/chromium`, a script that starts the VM's
    Chromium, for Cua alone. This route was closed in the 0.38.0 series, as the file was missing. It binds with
    `binding_quality: exact` on Hyprland, and `browser_pointer` with `delivery_mode: foreground` places the board's labels where aimed, in
    both of its variants. Its window opens on the user's workspace and takes the focus. In the background `browser_pointer`
    refuses a trusted drag (`browser_input_trust_unavailable`), and its `dom_event` route takes only a ref that declares
    `pointer`, which the board's labels do not. Passing the user's browser's `pid`, the guide's other form, launches that
    process's executable, on NixOS Chromium without its wrapper. It died with SIGILL, a failed check of Chromium's as it
    found no sandbox helper beside it, where a distribution's package has one: `--no-sandbox` or the wrapper's
    `CHROME_DEVEL_SANDBOX` alone let it start, and the library path did not. So the server has that variable.

What each app takes on the pinned release, route by route and judged by each app's own state, is in
[capability-results.md](capability-results.md), which `capability.py` writes. See [The capability check](#the-capability-check).

More that holds on Hyprland:

- A hidden Firefox showed its first frame at the size it had before it moved, until input reached it: an agent's first
  screenshot can show half a page, and a drag aimed at it misses.
- `drag` is one straight stroke, and a curve is straight segments. The plugin refuses input while a drag-and-drop is
  active (`foreground_dnd`). A drag-and-drop that a background app starts is cancelled, as the agent seats have none
  (`drags_withheld` in `cua:status`), so the board's dnd variant places no label through `drag` in either browser.
- A background popup, such as a combo box, opens without the grab on the user's keyboard, by its README
  (`popup_grabs_withheld`). This was not checked here.

`report.py` counts these refusals. `foreground_fallback`, an option of `run_steps` that Cua's hints name, is no refusal
and no longer counts as one: the published data still holds it as one, 14 times.

#### Checking a VM without an agent

`bench/cua/probe.py CID DIR` checks a VM of the Cua backend that `smoke.sh` booted, without an agent: it reads each
window but the user's terminal with `get_window_state` and writes how many accessibility elements and what screenshot
each had to `DIR/probe.json`. `--input` also sends each window a click, a key, text, a scroll and a drag in the
background and then the foreground, at the middle of the window or at `--at X,Y` of the task's, and records the
refusals, the route and whether the screenshot changed. That is a hint: Cua's result for a delivered action says
`unverifiable`, and an app can drop it, so a claim needs the app's state, in `vm-result.json` after `agent-done` is written
to DIR. `--browser` asks the browser tools for each window and starts the isolated browser.

```sh
nix-build bench/default.nix -A driver --argstr task form --argstr variant 25 --argstr backend cua \
    --arg source "$SOURCE" -o /tmp/cua-form
bench/smoke.sh /tmp/cua-form /tmp/cua-form-run 5201
python3 bench/cua/probe.py 5201 /tmp/cua-form-run --input --at 545,367
touch /tmp/cua-form-run/agent-done
```

#### A series

[The comparison series](#the-comparison-series) runs Cua Driver on the pinned release with hyprmasq beside it.

#### Earlier series on 0.38.0 (superseded)

The superseded v1 data `vm-cua*.json` holds Cua Driver 0.38.0, tag `cua-driver-rs-v0.38.0`,
commit `85e2b1318bd77ccf3cfa88ccdf875a4bb7eaed19`, run on 30 October 2026, without the isolated browser's file (replaced
by v2 and now v3 in [docs/comparison.md](../docs/comparison.md)). This was its setup as it stood:

- **Release:** Cua Driver 0.38.0, the newest non-nightly release of `cua-driver-rs`, from the release tag's source,
  unchanged ([cua/default.nix](cua/default.nix)). The driver is built by Cua's own Nix package with the features of
  its Linux release binary (`portal-input`), the Hyprland plugin with CMake as its README builds it, with
  `-DCUA_HYPRLAND_INPUT=ON` as its release build kit and Omarchy's package build it, against the VM's Hyprland and
  with Hyprland's compiler, and its CTest suite passes.
- **Hyprland 0.56.2:** the plugin's input build refuses any other Hyprland, and its driver sees no window of
  Hyprland 0.57.0, whose `j/monitors` leaves out a workspace's `id`. So the Cua backend runs with `--source` at a
  checkout of the `hyprland-0.56` branch, which gives the VM Hyprland 0.56.2. A comparison can run hyprmasq from the
  same checkout, and the published one sets Cua beside hyprmasq's runs on 0.57.0. `default.nix` refuses the Cua backend on another Hyprland.
- **Plugin:** loaded and enabled as its README says: `hyprctl plugin load`, then
  `hl.config({plugin = {cua = {enabled = true}}})` in the configuration and `hyprctl reload`. `vm.py` waits for
  `hyprctl -j cua:status` to report its input transport ready, and `ready.json` keeps that status as `cua_status`.
- **Server:** `cua-driver mcp`, served on the vsock port as `hyprmasq-mcp` is, with `CUA_DRIVER_RS_ENABLE_WAYLAND=1`
  (its skill's `LINUX.md`), the session's variables, and `CUA_DRIVER_RS_TELEMETRY_ENABLED=false`, as the VM is
  offline (its guide's Telemetry). It runs in Cua's default `standard` permission mode. The agent knows the server as
  `cua-driver`, the name in Cua's table of harnesses.
- **Skill:** the skill pack as `cua-driver skills install` installs it on Linux, the release's `Skills/cua-driver`
  without the other platforms' guides, in an agent home of the run's own, and named at the start of the prompt, as
  the [laptop's runs](laptop/README.md) did. Claude Code gets `CLAUDE_CONFIG_DIR` with `skills/cua-driver`, its Skill
  tool beside the server's tools, `--setting-sources user`, which in that fresh home holds the skill alone, and
  `/cua-driver ` before the prompt. Codex gets a `HOME` with `.agents/skills/cua-driver`, its skills listed, and
  `$cua-driver ` before the prompt, with `CODEX_HOME` the user's for the login and the sessions. The debrief names
  Cua Driver where it named hyprmasq. pi does not run with Cua, whose documentation has pi call its CLI.
- **Forgejo:** Cua's browser tools attach to the user's own browser with `cua-driver mcp --grant existing-profile`,
  and on Linux ask for the browser to be started with `--force-renderer-accessibility` (its guide's Attach to a
  logged-in profile). The Forgejo task's Cua runs get both. Cua's `browser_prepare` turns on Chromium's remote
  debugging itself, through `chrome://inspect`, and nothing in the VM does it for it.
- **Apps:** no app is in the input plugin's qualification, which admits only Arch's exact `libreoffice-fresh` and
  `inkscape` packages, checked in the pacman database. On NixOS every app's background raw input is refused with
  `client_not_qualified`, Cua's behaviour on a system other than Arch: its accessibility actions and its foreground
  input remain. `report.py` counts the refusals.
- **Firefox:** Cua refuses every raw action to Firefox on Hyprland: in the background with `client_not_qualified`, and
  in the foreground with `foreground_primary_binding`, as Firefox binds the user's seat more than once, which the
  plugin refuses (`unique_primary_seat` in its `input_experiment.cpp`). Its browser tools take Chromium only
  (`guides/browsers.mdx`), and their `browser_prepare` refuses on Hyprland with `browser_wrong_target_refused`, as it
  attaches through a GNOME Shell helper there. So Cua cannot do the board, trace and calc tasks in Firefox, and a
  comparison runs them for Cua with `--browser chromium`, where its foreground pointer input works. In Chromium:
  - Board's pointer variant: foreground drags place the labels where aimed.
  - Board's dnd variant: a foreground drag starts the page's drag-and-drop and is then refused with
    `foreground_dnd`, as the plugin refuses input while a drag-and-drop is active, so no label moves.
  - Trace: each foreground `drag` draws a straight stroke. Cua has no path of several points on Hyprland:
    `mouse_button_down` and `mouse_drag` are X11's and do not run in `run_steps`, and Shift and a click is refused
    with `modified clicks are unsupported`, so a curve is straight segments.
  - Background input is refused with `client_not_qualified`, as in every app.

### hypruse and computer-use-linux

`--backend hypruse` and `--backend computer-use-linux` run the task with one of two Linux computer-use MCP servers that
claim Hyprland support, in place of hyprmasq, each set up as its own documentation sets it up on Hyprland, for a
comparison on the whole suite with `--prompt comparison`. Both run as released and without hyprmasq's plugin or any
other, on the Hyprland of `--source` (0.57.2 in the current v4 comparison series and in v3, 0.56.2 in v2),
on Omarchy's desktop. They keep their defaults, but for computer-use-linux's
Hyprland background mode below. The task, its VM, its grading, the timeouts (the
agent's, and 600 s a tool call) and the agent's isolation are the same as for the other backends: no shell, and the
tool's MCP server alone, behind `mcp_tap.py` on the vsock port. The tables list each aspect of the setup, what the
tool's documentation says, and what the suite does, with every difference and its reason.

[hypruse](https://github.com/IlyasKhallouki/hypruse) ([hypruse/default.nix](hypruse/default.nix)):

| Aspect | Its documentation | The suite | Difference and why |
| --- | --- | --- | --- |
| Release | PyPI `hypruse`, run with `uvx hypruse` | 0.17.0 (v3 had 0.15.1 and then 0.16.0, v2 0.13.0), from its PyPI sdist, unchanged, built with Python 3.14 against the guest's `mcp`, 2,351 unit tests passing | Nix in place of uv, as the guest is offline. 0.15.1 ran pinned to `mcp` 1.30.0, as `mcp` 2 then stripped its refusal messages. 0.15.3 fixed that |
| Hyprland | 0.54+ for a window's own screenshot, both config managers | The Hyprland of `--source` with the Lua configuration. Its `doctor` passes every check | None |
| Programs | `grim` (1.5+), `wtype`, `busctl`, optional ImageMagick for `marks` and `wl-clipboard` for the opt-in clipboard tool | grim 1.5.0, wtype 0.4, systemd's busctl and ImageMagick with Ghostscript on its PATH | ImageMagick's build with Ghostscript, whose fonts draw the marks' numbers, which the build without cannot. No wl-clipboard, as the clipboard tool is off by default |
| libxkbcommon | Found with `ctypes.util.find_library`, through ldconfig on other distributions | The wrapper gives `LD_LIBRARY_PATH` and `ld`, with which Python finds it on NixOS | NixOS has no ldconfig cache. Without it, keys to a hidden window are refused |
| Server | `claude mcp add -s user hypruse -- uvx hypruse`, a stdio server named `hypruse` | `hypruse` on the container Unix socket (or VM vsock), named `hypruse` for the agent, with the session's variables | None |
| Screenshots | `HYPRUSE_SCREENSHOT_MODE=image` by default since 0.16.0, inline images at most 1568 px on the long edge, for Claude Code, Claude Desktop and Codex. `file` for a client that shows the agent no image | `image` for both harnesses | None. 0.15.1's README made `file` the default for Claude Code, and its series gave Claude Code `file` mode with a `Read` scoped to the shared screenshot directory |
| Background mode | Automatic by default: actions on a window other than the user's run in the background, the pointer is refused there unless `background=false`, but for scrolls since 0.17.0 | Automatic, unset | None |
| Other settings | All opt-in: read-only, confinement, strict, mark, journal, dry run, clipboard. The authentication guard on | Defaults | None |
| Skill | A skill that teaches its shell verbs, "for agents that run shell commands", installed with `hypruse skill install` | Not given. The server's own instructions reach the agent | The agent has the MCP server and no shell, and the skill's verbs need one |
| `launch` | Runs a command through a shell, behind the client's approval | Kept, as in its default tool set | hyprmasq's `launch` also starts any program. The tasks' apps are running already |
| Browser | Firefox exposes its accessibility tree. Chrome needs `--force-renderer-accessibility` and the session's accessibility switch on (`hypruse a11y on`, which sets `org.a11y.Status IsEnabled`) or `ACCESSIBILITY_ENABLED=1` | Firefox, the tasks' default. The user's Chromium, as for every backend, started with `--force-renderer-accessibility`, as for Cua, in the suite's accessibility session, whose `IsEnabled` is on | The user's Chromium gets the flag that its README names, as a user of hypruse would start it. Without it, `ui` finds nothing in Forgejo's window |

[computer-use-linux](https://github.com/agent-sh/computer-use-linux) ([computer-use-linux/default.nix](computer-use-linux/default.nix)):

| Aspect | Its documentation | The suite | Difference and why |
| --- | --- | --- | --- |
| Release | `cargo install computer-use-linux`, its plugins, npm or prebuilt binaries | 0.7.73 (v3 had 0.7.59, v2 0.7.47), its crate from crates.io (tag `v0.7.73`, commit `e70ac35`), unchanged, built as `cargo install` builds it with the crate's `Cargo.lock`, all three binaries in one directory | Nix in place of cargo, as the VM is offline. Runs in KVM VMs (not `--container`) because on Hyprland its pointer uses kernel `/dev/uinput`. The skill comes from the release's tag, as the crate no longer holds the plugin |
| Hyprland | Window targeting with `hyprctl clients -j` and `hyprctl dispatch`. Since 0.7.35, `COMPUTER_USE_LINUX_HYPRLAND_BACKGROUND=1` to work on a window without focusing it, opt-in: its README's support matrix and settings and its skill name it, its Codex plugin forwards it, and its quick start does not set it | The Hyprland of `--source`. Its `doctor` reports no blocker, and the Hyprland backend lists and focuses windows. **Background mode on** | The docs leave it to the user. A comparison's prompt says the user prefers that their window stays alone, so a user who read the docs for this would set it, and it is the tool's best shot: a hidden window's screenshot and keys work without moving the focus, shown by the form's own events in a VM without an agent. Its pointer still goes through the user's pointer and focuses the window |
| Pointer | The absolute uinput pointer: `/dev/uinput` for the user, through the `input` group, the udev rule its `install.sh` prints, and the module loaded | All three: the rule, alice in `input`, `uinput` loaded at boot | None |
| Keys | A keyboard-capable RemoteDesktop portal, xdotool on X11, or ydotool 1.0.3+ with `ydotoold` as the user service its `install.sh` writes | ydotool 1.0.4 and that service, unchanged. xdg-desktop-portal-hyprland has no RemoteDesktop portal | alice gets a group of her own number, 1000: the service's `--socket-own=%U:%U` names it, as on the distributions `install.sh` supports, where each user has one, and NixOS's alice is in `users` |
| Text | `wtype` on Hyprland | wtype 0.4 | None |
| Screenshots | GNOME Shell, else the XDG Screenshot portal, which may ask for consent on the first capture | xdg-desktop-portal 1.22.1 with xdg-desktop-portal-hyprland 1.4.1 for Screenshot, started with the session's `graphical-session.target`, and the screenshot permission granted in the portal's permission store | The portal asks once, "Allow Apps to Take Screenshots?", and keeps the answer. Here the user has answered yes, as they would have before the agent's first screenshot. Nobody could answer in the VM |
| Accessibility | AT-SPI on, `toolkit-accessibility` true (`setup`) | The suite's accessibility session, the same for every backend | None |
| Server | `claude mcp add --scope user computer-use-linux -- computer-use-linux mcp`, the plugins' `computer-use-linux` | `computer-use-linux mcp` on the vsock port, named `computer-use-linux`, with the session's variables, which its Codex plugin forwards | None |
| Settings | None needed. The indicator on, `run_shell` and the completion cue off | Defaults: the indicator draws on the user's screen | None |
| Skill | Its Claude Code and Codex plugins ship the skill `computer-use-linux` | The plugin's skill, delivered as Cua's: in an agent home of the run's own, and named at the start of the prompt, `/computer-use-linux` or `$computer-use-linux` | As for Cua, the skill is named in the prompt, which the laptop's Cua runs did |
| Browser | Its results ask to relaunch Chromium with `--force-renderer-accessibility` when it exposes no tree | Firefox, the tasks' default. Forgejo's Chromium, as for every backend, started with `--force-renderer-accessibility`, as for Cua | The user's Chromium is started as its results ask, which the agent could not do itself |

`ready.json` keeps each tool's own readiness report as `doctor`: the lines of `hypruse doctor`, or the readiness,
input and windowing of `computer-use-linux doctor`. With computer-use-linux, `vm.py` starts the portal's session and
grants the screenshot permission before the agent starts, and `vm-user-journal.log` keeps alice's journal, with the
portal's and ydotoold's logs. pi does not run with either.

Both act with the user's own pointer, at points on the screen. The board and trace attributions take a pointer call's
window to be the one Hyprland had focused when the call started (`vm-events.log`), and `report.py` counts hypruse's
refusals by kind (`background`, `auth_guard`, `confinement`, `layer`, `session_locked`, `window_moved`) and
computer-use-linux's (`not_sent`, `refused`, `focus_unverified`).

`bench/hypruse/probe.py CID DIR` and `bench/computer-use-linux/probe.py CID DIR` check a VM of each backend that
`smoke.sh` booted, without an agent: the tool lists the task's window on its hidden workspace, reads its screenshot
and its accessibility tree, and presses Escape in it. They write what each call gave to `DIR/probe.json`.

### API keys

`claude-api` and `pi` use API keys of this machine, so `dispatch.py` runs `pi` here or on a machine that is named to
have keys of its own, and `claude-api` here or on a machine that is named to get the key (see
[API keys on other machines](#api-keys-on-other-machines)).

- `claude-api` gives Claude Code `ANTHROPIC_API_KEY`, in that process's environment alone, from
  `$HYPRMASQ_BENCH_ANTHROPIC_API_KEY` if it is set, or else from `pi auth print-api-key --provider anthropic`.
  The request headers of pi's `anthropic` provider in `~/.pi/agent/models.json`, such as `anthropic-workspace-id`
  for a key that is not scoped to a workspace, go along as `ANTHROPIC_CUSTOM_HEADERS`; `$HYPRMASQ_BENCH_ANTHROPIC_HEADERS`,
  `Name: value` lines, replaces them. Before the VM boots, `claude auth status` with that environment must report the
  API key (`authMethod` `api_key`, `apiKeySource` `ANTHROPIC_API_KEY`), or the run fails; and an agent or debrief whose init
  event names other credentials, or none, is killed at once and its run fails. `run.json` records the check (`auth`) and
  what the init events of the run and the debrief said (`api_key_source`, `debrief_api_key_source`). The key goes
  into no file, argument or log, and not into the VM driver's or the other harnesses' environment, which get no Anthropic
  variables at all; after the run,
  a run whose files hold it fails without `summary.json`.
- `pi` reads its keys itself, from `~/.pi/agent/auth.json` (or `$PI_CODING_AGENT_DIR`), which a run links to and does
  not copy.

### Antigravity

`agy` runs the Antigravity CLI in print mode, `agy --print PROMPT --output-format stream-json`, with the user's Google
login. agy keeps the login in the system keyring, or in `~/.gemini/antigravity-cli/antigravity-oauth-token` after
`agy acp --login`, the way to log in over SSH: it prints a link and reads the code that the browser shows.

agy has no option that removes its built-in tools, such as its shell, file editing, browser and web search. A run
selects an agent of its own instead, a custom agent file in its home's `~/.gemini/config/agents` that keeps agy's
default prompt and lists `read_file` as its only tool (`run.py`'s `AGY_AGENT_FILE`):

- `read_file` stays because agy does not give the model an MCP tool's images. It saves each to a file in the
  conversation's directory and puts `[Resource offloaded to file://...]` in the tool's result, and the agent reads
  that file with `read_file` to see the screenshot. Each image the agent looks at is a call of agy's own, outside
  the tap, and a request more: `usage.harness_tools` in `summary.json` counts them.
- agy lets the agent read its conversation's directory and the run's empty working directory, and print mode
  denies what it cannot ask for, which ends the run: `--settings` allows the backend's MCP tools,
  `mcp(hyprmasq/*)`, and nothing else.
- agy also keeps `manage_task` for every agent that keeps its default prompt, for background tasks that nothing here
  can start.
- agy gives an MCP server's tools to the model through its own `call_mcp_tool` unless the configuration names each
  tool eager. Once the VM is up, `run.py` lists the server's tools through the tap, in a session of their own logged
  to `mcp-tools.jsonl`, and names them eager in `mcp_config.json`, with the tool timeout as `timeoutSeconds`. The
  model then has them as `mcp_hyprmasq_act` and so on, as Claude Code and Codex have them.

`run.json` records the agent file, the eager tools and the settings as `agy`, and its `quota`: what
`agy --print /usage --output-format json` said was left of each bucket of the login's quota before the VM's boot and
after the debrief, such as `gemini-5h`, the Gemini models' 5-hour limit, and `gemini-weekly`. `summary.json` has the
difference as `quota_spent`, `null` for a bucket that reset in between. The quota is the login's, shared by every
machine and every other use of it, so runs that overlap spend from the same buckets. Before the VM boots, `agy models` must
list the model, or its variant of the effort given. agy's stream reports each request's prompt without its cache
reads, which `summary.json` adds as for the other harnesses, and no cache writes and no cost: its runs go against
the login's quota. agy runs only with hyprmasq. Where mise provides agy, as on Omarchy, `run.py` runs the binary
that `mise which agy` names, since mise's shim would install agy again into the run's `HOME`.

## On several machines

Runs are independent, so `bench/dispatch.py` spreads them over several machines, one fresh VM per run as before,
and copies each run's directory back into one results directory, laid out as `run.py` lays it out, with its
`source.json` and `report.md`. `report.py`, `analyze.py` and the tasks' scripts read it as they read `run.py`'s.

```sh
python3 bench/dispatch.py --host local,lock=/tmp/vm.lock --host me@box --host me@server,local-lock=/tmp/server.lock \
    --task forgejo --agent codex:gpt-6.1-sol --reps 6 --source ../hyprmasq-main --out bench/results/my-run
python3 bench/dispatch.py --host ... --source ../hyprmasq-main --source ../hyprmasq-feature \
    --out bench/results/main --out bench/results/feature   # two builds, each into its own directory
python3 bench/compare.py bench/results/main bench/results/feature   # the second build against the first
python3 bench/dispatch.py --host ... --task forgejo --task board:dnd --task form \
    --out bench/results/suite                              # three tasks in one queue, a directory each
python3 bench/dispatch.py --host ... --reps 0              # only ship the commits and build the drivers
```

It takes `run.py`'s options, `--source`, `--out` and `--task` repeatable, and a `--host` for each machine:

- `local`, this machine, or an SSH destination such as `user@machine`, which this machine reaches with its keys and
  without a prompt; `,slots=N` runs N VMs there at once (by default one, as runs on one machine compete for its CPU,
  see below); `,cid=N` is the vsock CID of the first slot's VM, by default 4242, the next slot's one more. Each
  run's VM keeps its disk and sockets in `$XDG_RUNTIME_DIR/hyprmasq-bench-vm-CID`, so that the slots' VMs do not
  share them;
- `,cores=N`: each slot's VM runs on N physical cores of its own, with their SMT siblings, through `run.py --cpus`.
  The slots take the machine's last cores, from the highest down, and the first ones stay to the agents and the
  host, which may not be left without a core: `slots=3,cores=2` takes 6 of 8 cores, CPUs `6-7,14-15`, `4-5,12-13`
  and `2-3,10-11` on a Ryzen 7 5800X3D, and is refused on a 6-core Ryzen 5 5600X. The dispatcher reads the cores
  from the machine's `/sys/devices/system/cpu` and prints each slot's CPUs before the machine takes runs. Without
  it, the VMs run on any CPU, as before. The VM has 4 vCPUs: with 2 cores, each vCPU has a thread of its own;
- `,lock=FILE`: `run.py --lock FILE` on that machine, a lock that its other VM users take there, shared by the slots
  and exclusive for those users, see [Running](#running);
- `,local-lock=FILE`: a lock on this machine that the dispatcher holds shared, as `run.py --lock` holds its own,
  while that machine's VM is up, for a machine whose other VM users take their lock here, such as VM tests that this
  machine runs on a remote Nix store;
- `,dir=DIR`: where the machine keeps the dispatcher's files, by default `~/.cache/hyprmasq-bench`;
- `,agents=PATTERN+PATTERN`: the agents the machine takes, each `HARNESS`, `HARNESS:MODEL` or
  `HARNESS:MODEL@EFFORT` with `*`, such as `agents=codex+claude:*opus*`; by default all. A pattern without `@` takes
  the agent at any effort, and one with `@` only at the efforts it matches, such as `codex:*@high`.
- `,api-keys`: the machine takes `claude-api` runs too, with this machine's Anthropic key, see
  [API keys on other machines](#api-keys-on-other-machines).
- `,pi-keys`: the machine takes `pi` runs too, with the keys and models of its own `~/.pi/agent`, see
  [API keys on other machines](#api-keys-on-other-machines).

A lock is shared among the slots of every host that takes it, so slots run their VMs at once, and a VM test that
takes it exclusive with `flock FILE` waits for the runs in progress.
To run the bench VMs and this repository's VM test on one machine, give the lock that the VM test takes first, such
as `lock=/tmp/vm.lock` for `flock /tmp/vm.lock flock /tmp/hyprmasq-vm.lock nix build …`.

Two more options apply to all hosts:

- `--balance`: every agent's units of every task go to the hosts that take the agent in equal shares, as far as the
  counts allow, instead of to whichever slot is free. A host that is done with its share of an agent takes other agents' units,
  or waits. The wall time, the time in tools and hyprmasq's own time depend on the machine's CPU, so without it a
  faster machine runs more of each agent's runs, and an agent whose runs come first lands mostly on one. Pass rate,
  tokens and cost do not depend on the machine. A host that is dropped, or cannot be prepared, leaves its share to
  the others, and a unit that goes to another host after a failure counts for no share. The shares count the units
  of this dispatch, not the runs that a resume skips.
- `--max-concurrent PATTERN=N[,PATTERN=N]`, repeatable: at most N units at once, over all hosts and tasks, of the
  agents that match PATTERN, a pattern as in `agents=`, such as `--max-concurrent codex=4,claude-api=3`, so that a provider's rate
  limits do not stall runs and inflate their wall time. An agent counts against every pattern it matches. A slot that
  comes for an agent whose limit is full takes another agent's unit, or waits. A pattern that matches none of the
  agents is refused.
- `--quota-pace`: agy's units start only while the quota of its login covers them and every agy unit in flight,
  as `agy --print /usage` on this machine reports it, which must be logged in to the hosts' login. A unit of a Gemini
  model takes from the Gemini models' 5-hour and weekly buckets, of Argon from Argon's weekly one, and of a Claude or
  GPT model from theirs. What a run takes starts at 10% of a 5-hour bucket and 3% of a weekly one, about what the
  probes of Gemini 4 Neon on the form and Forgejo took, and once three runs have finished is what the buckets lost
  over the runs that finished, a reset left out. That counts what the runs in flight and any other use of the login
  spent so far, so it errs on the side of waiting. A slot that comes for an agy unit the quota does not cover takes
  another agent's unit, or waits, through a reset if it must, and the dispatcher says why and until when. The
  quota is read at most once a minute.

`run.json` of a dispatched run records `dispatch`: its `slot`, `balance`, the limits that applied to its agent
(`max_concurrent`) and `waited_seconds`, how long a full limit held its unit back from free slots before it started.
It also records the run's place among its unit's builds, `position`, `builds` and `ran_after`, see
[Comparing builds](#comparing-builds).
For example, three slots here, three on a 12-thread server with one core each, and the API runs limited:

```sh
python3 bench/dispatch.py --host local,slots=3,cores=2,lock=/tmp/vm.lock --host me@server,slots=3,cores=1 --balance \
    --max-concurrent codex=4,claude-api=3 --task form --reps 6 --source ../hyprmasq-main --out bench/results/my-run
```

Run [the calibration](#calibration) on a machine before giving it more than one slot.

### Several tasks

`--task TASK[:VARIANT]` is repeatable, such as `--task forgejo --task board:dnd --task trace:river`. A task without a
variant takes its default, as in `run.py`, and `--variant` goes only with a single `--task`. The runs of all tasks go
into one queue, so that no slot waits for the other tasks' last runs before the next task starts. Repetitions go
round the tasks and each task's round goes round the agents, so that an agent's runs, and a provider's, spread over
the whole dispatch. `--balance` gives each machine an equal share of every agent's runs of every task, and
`--max-concurrent` counts the runs of all tasks. Every machine builds the drivers of all tasks before it takes runs.
`--task-max-calls TASK[:VARIANT]=N`, repeatable, gives a task variant its own budget of tool calls in place of
`--max-calls`, as the set of 2 Nov 2026 had: TASK alone names a task given once.

Each task gets a results directory of its own, `TASK` or `TASK-VARIANT` under `--out`, such as
`bench/results/suite/board-dnd/`, laid out as a dispatch of that task alone lays out its `--out`, with its
`source.json`, run directories and `report.md`: `report.py`, `analyze.py` and `export.py` read each as before.
Without `--out`, the directory is `bench/results/DATE-N-tasks`. With several `--source`, each `--out` holds the
tasks' directories of its build. A single `--task` writes into `--out` itself, as before. Running the same command
again resumes every task with its runs that have no `summary.json`.

### Comparing builds

Several `--source` are builds that one dispatch runs side by side, each into its own `--out`. Without `--out`, a
build's directory ends in the first ten digits of its commit, `bench/results/DATE-TASK-COMMIT` or
`bench/results/DATE-N-tasks-COMMIT`. An agent's repetition of a task is one unit: one slot runs it for every build,
one run after the other, so that the builds' runs share a machine and an hour.

#### The order of the builds

A run's place in its unit is not neutral. The run that follows another run of the same task can find the provider's
cache warm, and it starts later. So the order is balanced for each agent. It is a rotation of the builds as `--source`
gives them, which moves on by one with each repetition, each task and each agent. With three builds or more, every
second block of as many repetitions, and of as many tasks, rotates the builds in reverse, so that a build does not
always run right after the same other one. Two builds have one rotation, which is also their reversal.

For the builds `a` and `b` and two agents over three repetitions of one task, the first agent runs `a b`, `b a`,
`a b` and the second `b a`, `a b`, `b a`. Three builds run `a b c`, `b c a`, `c a b` in the first agent's repetitions
1 to 3 and `c b a`, `b a c`, `a c b` in its repetitions 4 to 6.

An agent's builds take each place equally often where the repetitions, counted from 1, or the tasks are a multiple of
the builds, and as nearly as their count allows otherwise. Four builds of 15 tasks in 3 repetitions are 45 units an
agent, and each build runs 11 or 12 times at each place. The order follows from the repetition and from the places of
the task and the agent among `--task` and `--agent`, not from the runs that are left. So the same command plans the
runs of a resume in the same order, and `--rep 3` alone plans the third repetition as `--reps 3` does. A unit that
lacks a build's run, because that run is done, keeps the others in their order.

`run.json` records the place in `dispatch`: `position`, counted from 1, `builds`, how many builds the order has, and
`ran_after`, how many runs of its unit the slot ran right before it. A run that a resume ran without the others, or
that went to another machine after a failure, keeps its `position` and has a smaller `ran_after`.

Dispatches before this order reversed the builds from one unit to the next. With an even number of agents that gave
each agent one order for all its units, so one agent's baseline always ran first and the other's always last. Their
runs record no `position`.

#### A control arm

Give the baseline's checkout twice, each time with its own `--out`:

```sh
python3 bench/dispatch.py --host ... --task form --reps 6 \
    --source ../hyprmasq-main --source ../hyprmasq-main --source ../hyprmasq-feature \
    --out bench/results/main --out bench/results/main-control --out bench/results/feature
```

The two are builds like any other. Each has its results directory, its `source.json`, its place in the units' order
and its runs, and both run the one driver, which a machine builds once. What the control differs from the baseline by
is what two results of one build differ by. In one comparison of 45 pairs, two results of one server differed by
8.8 % in an agent's tool calls and by 5 passes. Without a control nothing says how large that is for the agents and
tasks at hand, and a branch's difference of the same size reads as an effect. A control costs the baseline's runs a
second time.

The dispatcher names the second build of a commit `COMMIT-2` in what it prints, and its default directory ends so.
The same `--out` twice is refused, as for any two builds.

#### compare.py

```sh
python3 bench/compare.py bench/results/main bench/results/feature --control bench/results/main-control
```

It compares runs with a model. Replays of recorded runs are read with `replay_report.py`, which compares builds by
recording and leaves out the replays that diverged, see [Replaying a recorded run](#replaying-a-recorded-run).

The first directory is the baseline, and any number of other builds may follow. Each is a build's `--out`: with
several tasks, the directory that holds the tasks' directories. It pairs a build's run with the baseline's run of the
same task, agent and repetition, and prints for each agent and build:

- the runs passed, and the passes lost and gained with the checker's failures
- for the wall time, the time in tools, the tool calls, the model's requests, the cost, the input tokens and the
  growth of the context: the two means, the mean of the pairs' differences, a 95 % bootstrap interval of that mean
  over the pairs, and the difference as a share of the baseline's mean
- `Resolves`, half the interval's width as a share of the baseline's mean

With `--control` it prints the control against the baseline first, as the noise floor. The control's range of a
measure is the end of its interval that lies farther from zero, taken to both sides, since two results of one build
differ by chance in either direction. Each difference of the other builds is marked `inside` or `outside` that
range, and so are their passes lost and gained against the control's. A control whose commit is not the baseline's
is named.

For each agent it then prints the means by position in the unit, over all the builds given, and how many runs each
build has at each position. These come from the runs that record a `position` and ran right after the runs before
them in their unit. Runs of earlier dispatches record none, and it says so.

Runs that the infrastructure stopped (`infrastructure` in `summary.json`) stay out with their pairs and are counted.
Runs without a partner stay out and are counted too. It reads `summary.json` as it is, which `report.py` writes again
from a run's files after a change to the measures.

What it cannot do:

- It cannot show an effect smaller than `Resolves`. With 45 pairs for an agent that was about ±5 % of the wall time
  and ±6 % of the cost, so a gain of 2 % stays unseen however real. More pairs narrow the interval with the square
  root of their count: a quarter of the width takes sixteen times the runs.
- A difference inside the control's range is not evidence of an effect. A difference outside it is one draw against
  one draw of the noise, and a second control can differ more.
- It is no test. About one interval in twenty of two equal builds excludes zero, and every agent and build has seven
  measures.
- It cannot tell a build's effect from its place in the unit where the order was not balanced. The means by position
  show whether the place matters.
- It prints no table per task. Three repetitions say little about one task alone.

`compare_test.py` tests it on small results directories: `python3 bench/compare_test.py`.

### API keys on other machines

`pi` runs go to `local` and to the machines named with `,pi-keys`: pi reads its keys from its own files, which the
dispatcher does not write. A machine with `pi-keys` has them in its own `~/.pi/agent`, `auth.json` and `models.json`
with the models of the dispatch, which its user set up there: the runs on it use those, as `run.py` uses this
machine's. Give each machine the same models, with the same provider routing, and the same pi through `bin=`, as
the runs compare only so. `claude-api` runs go to `local` and to the machines named with `,api-keys`, and to no other,
whatever its `agents=`. Naming `claude-api` in the `agents=` of an SSH host without `api-keys`, or `pi` in that of an
SSH host without `pi-keys`, is an error, as is an agent that no host takes.

The dispatcher gets the key and the request headers once, as `run.py` gets them here (see [API keys](#api-keys)),
and refuses to start a dispatch with a `claude-api` agent without them. It gives them to a machine with `api-keys` only on the stdin of the SSH session that starts a `claude-api` run there.
The script that starts the run reads them into shell variables and passes them in the environment of the run's
`run.py` alone, as `HYPRMASQ_BENCH_ANTHROPIC_API_KEY` and `HYPRMASQ_BENCH_ANTHROPIC_HEADERS`, before the run detaches
into its own session: so the run holds them in its memory and environment, and survives a dropped connection as
other runs do. They are in no argument, which `ps` would show, and neither the dispatcher nor `run.py` writes them
into a file or log on either machine, `run.json` and `source.json` included, or prints them. `run.py` there passes them on to Claude Code alone, as here,
and drops them from the environment of the VM driver, `nix-build` and the other harnesses. The dispatcher drops Anthropic
keys (`ANTHROPIC_*`, `HYPRMASQ_BENCH_ANTHROPIC_*`) from the environment of ssh, git and rsync.

After a `claude-api` run, on any machine, `run.py` refuses `summary.json` if a file of the run holds the key. Before
the run's directory is copied back, the dispatcher also looks for the key in its files there, with `grep` given the
key on its stdin, removes the files that hold it, and says which: the run then failed, and a resume runs it again.
For example, Codex and the API runs on two machines, and pi here:

```sh
python3 bench/dispatch.py --host local,lock=/tmp/vm.lock --host me@box,api-keys \
    --agent codex:gpt-6.1-sol --agent claude-api:claude-sonnet-5-5 --agent pi:tensorx/deepseek/deepseek-v4.1-flash-1017 \
    --task forgejo --reps 3 --source ../hyprmasq-main --out bench/results/my-run
```

### How it runs

The dispatcher refuses a checkout with changes, its own or a source's, and ships their commits: it pushes them
over SSH into a bare repository in DIR, `repo.git`, which needs no access to GitHub, and checks each out in a
worktree, `trees/COMMIT`. On each machine it then checks the tools, prints its CPU and harness versions, and
builds the drivers (`drivers/`) with `run.py`'s own code, before the machine takes runs. Each run is
`run.py --rep N --agent HARNESS:MODEL[@EFFORT]` from the shipped benchmark with `--source` the shipped source, in
`jobs/` and in a session of its own that survives a dropped connection; the dispatcher prints its progress, copies
its directory back with rsync when it ends, and removes it there. Ctrl-C interrupts the running runs, which grade
and stop their VMs, as Ctrl-C does to `run.py`.

A run that fails before its agent starts, such as a VM that does not boot, goes once to another machine; a machine
where two runs in a row fail so, or that cannot be prepared, takes no more. A run that fails after its agent
started stays as `run.py` leaves it, without `summary.json`, and is not tried again: running the same command again
resumes, as `run.py` does, with the runs that have no `summary.json`. A machine that stops answering is waited for,
with its local lock held, until it answers and its run has ended.

A machine needs Nix with KVM (`/dev/kvm`) and vsock (`/dev/vhost-vsock`), `git`, `rsync`, `python3`, `setsid`,
`pkill`, and the harnesses of the agents it takes logged in for its user, as for `run.py`, and the memory for the
VM, 6 GiB, and the agent. Its user need not be trusted by Nix. A non-interactive SSH session may lack the user's
PATH: the dispatcher adds `~/.local/bin`, mise's shims, and Nix's profiles at the end of it.

Each `run.json` records the machine, and the report adds a table per agent and machine when the runs come from
more than one, and names the machine and the harness's version of every run. The wall time, the time in tools and
hyprmasq's own time in `analyze.py` depend on the machine's CPU, since the VM draws in software. So compare two
builds only over the same machines, with the same runs on each, interleaved in time, or machine by machine. Given
several `--source`, the dispatcher does the first: each agent's repetition of every build is one unit that one
machine runs, the builds one after the other, in an order that is balanced for each agent, see
[Comparing builds](#comparing-builds). Units go to whichever
machine is free, so a faster machine runs more of them, unless `--balance` gives each machine an equal share of
each agent's units. Read agents against each other per machine too. A run
that goes to another machine after a failure, or that a resume runs again while its unit's other builds finished,
can land on another machine than they did; the report's table per machine shows where each ran. Check the
harness versions as well: machines that update their CLIs apart can run different versions of one harness, and
`run.json` and the report's runs list show which.

`dispatch_test.py` tests the planning of several tasks, the order of the builds, the scheduling with its shares and
limits, the hosts' agents, the slots' cores, the shared lock, a dispatch with a control arm, and the way of
claude-api's key to a machine with `api-keys`, with fake `ssh`, `rsync`, `git` and `run.py`, without machines:
`python3 bench/dispatch_test.py`. `harness_test.py` tests pi's
isolation, claude-api's key and its check, the names of runs, the reading of a recorded pi stream, the pinning of
a run's VM and the user's reply in a Codex agent's turn, with fake `pi`, `claude`, test driver and Codex app-server:
`python3 bench/harness_test.py`.

## Calibration

VMs on one machine compete for its CPU, since they draw in software. `calibrate.py` measures, without a model,
whether more slots slow the times that runs measure. For each count of VMs it boots that many VMs of a task at once,
each on cores of its own as `cores=` gives them, and once all are ready runs the same script in each: a shot of the
task's window, a scroll of 3 notches down, a shot, a scroll back up, a zoom of the middle, and a Tab and a Shift+Tab,
`--rounds` times. The calls go through `mcp_tap.py`, which times them as it times an agent's calls, and the VMs
sample the memory they use, but for forgejo, whose user works in the VM meanwhile. It reports per count of VMs the median and the 90th percentile of the seconds a call,
over all VMs' calls, by kind of call, the most memory in use in a VM and on the host, and QEMU's peak resident
memory:

```sh
python3 bench/calibrate.py --vms 1,2,3 --cores 2 --lock /tmp/vm.lock    # the form task, 20 rounds a VM
python3 bench/calibrate.py --vms 4 --cores 1 --task board --variant dnd --rounds 10
python3 bench/calibrate.py --backend cua --desktop omarchy --vms 1,3 --cores 2 --source ../hyprland-0.56  # Cua's walks
```

The counts run one after the other, holding `--lock` shared from the first to the last, as `run.py --lock` holds it
for a run. The
results go to `bench/results/DATE-calibrate-TASK/` or `--out`: `calibration.md` with the tables, `calibration.json`
with each VM's numbers, CPUs and the CPUs that QEMU's threads may run on, and a directory per VM with its MCP log and
the VM's files. Compare the counts with the first one, a VM alone. The script calls without pause, so all VMs draw
at once, which is more than agents do: they think between calls, mostly while the other VMs wait too. Other load on
the machine, which `load at start` shows, skews the numbers. A guest's peak in use, page cache aside, says how much
of its 6 GiB the task needs. QEMU's resident memory, which the host gives a VM as the guest first touches it, keeps
what the guest freed. With `--backend cua`, the script reads the window with `get_window_state`, takes a shot without a
walk, scrolls and presses a key, and the report adds the driver's own `walk_ms`, what the VM's cores change most. If it saw
another QEMU on the machine while it ran, it says not to trust the numbers.

## Replaying a recorded run

A change to hyprmasq's timing, such as a wait, the pacing of input or the watch after an act, is worth one to a few
percent of a run. Runs with a model cannot resolve that. In a comparison of 360 runs, two identical servers differed
by 8.8 % in calls, and the intervals for wall time were about ±5 %, mostly because the model chooses other actions in
every run. A replay takes the model out: it sends the tool calls of a recorded run again, to the build under test, and
the task's checker grades what they did.

```sh
python3 bench/run.py --container --task form --variant 25 --source ../hyprmasq-feature \
    --agent replay:codex-gpt-6.1-terra-medium-1 --recordings bench/results/recorded --out bench/results/replayed
python3 bench/dispatch.py --host local,slots=4,lock=/tmp/vm.lock --container --task form:25 --task calc \
    --agent replay:codex-gpt-6.1-terra-medium-1 --agent replay:claude-claude-sonnet-5-5-medium-1 --reps 3 \
    --recordings bench/results/recorded --source ../hyprmasq-main --source ../hyprmasq-feature \
    --out bench/results/replay-main --out bench/results/replay-feature
python3 bench/replay_report.py bench/results/replay-feature --against bench/results/replay-main
```

`replay` is a kind of agent beside `claude` and `codex`, and its model names a recording: the name of a run directory
with its `mcp.jsonl` under `--recordings DIR`. DIR is a results directory, or the directory of the tasks' results
directories that `dispatch.py` writes, where the recording of each task is `DIR/TASK[-VARIANT]/RUN`. A model that is an
absolute path names the run directory itself. `--reps` replays each recording that many times, into
`replay-RUN-1`, `replay-RUN-2` and so on. `run.py` refuses a recording of another task, variant or backend before any
VM boots. With `dispatch.py` the recordings are read on each host, at the path they have on the dispatching machine.
A results directory keeps the recordings it replayed: a resume with another `--recordings` is refused, since runs of
one name would then replay other calls.

A replayed run is a run like any other. `run.py` boots the task's VM or container and starts `replay.py` in the
agent's place, which starts `mcp_tap.py` as an agent's MCP client does. So the run has its `mcp.jsonl`, `run.json`,
the checker's grade and `summary.json`, and `report.py`, `analyze.py` with its split of the `act` calls' time and
`dispatch.py` with several `--source` read and make it as they do an agent's run. It has no prompt, no login, no
debrief and no usage. `summary.json` adds `replay` (see [Measures](#measures)).

### What a replay sends

- **The same client.** `hyprmasq-mcp` answers a client by its name: Claude Code gets its results as text alone, and
  other clients get structured content as well. The replay sends every message of the recording's client as it was
  recorded, in the recorded order: the handshake, or for Claude Code the discovery request that takes its place, the
  tools listing, and each call with its `_meta`, which holds Claude Code's client name and the progress token that
  makes the server send progress.
- **Windows.** A window's address is another in every session of Hyprland. Each result of the replay is read beside
  the recording's result of the same call, and the windows they name are paired by class and title, in order, and what
  is left by class alone, since a title can hold a time. A recorded call that names a window gets the replay's window
  for it. An address can be another window's once its window has closed, so the latest pair holds.
- **Shots.** A shot's id counts every shot the session got so far, zooms included, so it differs as soon as one result
  has another number of zooms. Shots are paired by their part in the result of the same call: the result's own shot,
  the shot before a scroll, and the shot of each other window that the result names, such as a new window or the
  window that a closed one came from.
- **Zooms into changes.** A replay need not get the same zooms again: a caret that blinks or a change that comes a
  frame later makes other boxes. Where the replay's result has a zoom of the same box and size, a recorded call that
  gave its points in the zoom's pixels gets that zoom (`same_zoom` in the summary's `arguments`). Otherwise its points
  are rebased onto the changes shot that the zoom is a part of, through the window's logical pixels (`rebased`). `act`
  compares with the same shot either way and checks its targets against the same image. The result states the zoom's
  box in the pixels of a shot that is shrunk to 1280 pixels, so one edge of the box can stand for two logical pixels.
  The zoom's image size settles most of these: of the 803 zooms in the recordings used here, the box gives the frame of
  463 to the pixel. For the others the rebased point is within half a logical pixel of the recorded one, and
  `arguments` counts those calls as `rebased_within_half_a_pixel`. A point outside the zoom, which `act` refused, is
  sent outside the shot, so that it is refused again.
- **Other frames.** Where the two shots show another box of the window, as when a popup reaches outside it in one of
  them, the point goes through the window's logical pixels too. Claude Code's results state no frames. They are read
  from what made each shot, as `actlog.py` reads them for the attributions. Where that gives none, as for the shot of
  a new window, the pixels are taken as the same when the two images have the same size (`assumed`).

### Divergence

A replay can go another way than the recording. It then stops, and `replay.diverged` in `summary.json` says at which
call and why:

| Kind | What happened |
| --- | --- |
| `error` | A result is an error where the recording's was none, or another error |
| `no_error` | A result is no error where the recording's was one |
| `delivery` | Input was delivered up to another action than in the recording |
| `window_closed` | The window closed in one of the two and not in the other |
| `scroll` | A page scroll (`next_page`) ended at another view: it moved another distance, or stopped after other notches or for another reason |
| `window`, `shot` | A call names a window or a shot that the replay's results gave nothing for, such as the shot of a dialog that did not open |
| `coordinates` | A point could not be mapped: a frame is unknown and the two images differ in size |
| `connection` | The server closed the connection or did not answer within 600 s |
| `stopped` | The replay ended without saying how it went: it ran into `--timeout`, or failed, see `agent.stderr` |

A diverged replay is not a failure of the task's checker, and `passed` stays what the checker said. It is no sample of
the tool's time either: `replay_report.py` counts only replays that passed and did not diverge. What differs without
stopping the replay is counted in `replay.differences`: a full shot where the recording had a changes shot, another
number of zooms, a wait that timed out in one of the two, and another number of windows or shots in a result.

A replay that reaches its end without diverging can still fail the checker, as the checks above see the results and
not the screen. Such a replay is counted as failed by the checker.

### The gap between calls

The recording holds the model's thinking time between calls, a median of 2.3 s in the recordings used here, during
which pages loaded and animations ended. `--replay-gap` sets what the replay waits between the answer to one call and
the next call:

- `none`: nothing. The next call follows at once, faster than any agent.
- `recorded` or `recorded:CAP`: the recording's own gap, up to CAP seconds.
- a number: that many seconds before every tool call.

The default is `1`. Each of the 90 recordings described [below](#what-the-method-resolves) was replayed once at each
setting, on the build that recorded them:

| Gap | Replayed to a pass | Diverged | Failed by the checker | Median seconds a replay |
| --- | --- | --- | --- | --- |
| `none` | 79 | 10 `scroll` | 1 | 17 |
| `1` | 83 | 6 `scroll`, 1 `error` | 0 | 31 |
| `recorded:5` | 82 | 7 `scroll`, 1 `error` | 0 | 49 |

- The recording's own gaps buy nothing over one second: as many replays pass, and each takes over half as long again.
- Without a gap, one replay failed that passes with one. Its `act` typed a commit message while Forgejo still
  uploaded a file, and returned with `quiet 200 ms except animation`, the upload's spinner. The next call pressed
  Commit at once, before the upload was done. The recording's agent took 1.3 s to send that call. This is what a gap
  hides: a wait that ends before the window is ready for the next action. One second is about the shortest gap the
  recordings' agents took, whose tenth percentile is 1.06 s, so a replay at `1` fails for a wait that a fast agent
  would also outrun, and not for one that only a client without a model outruns. Use `none` to find those.
- The gap does not change the tool's time. Against `1`, the seconds in tools a replay were +0.02 s without a gap
  (95 % interval −0.11 to +0.17 s, of 20.7 s) and −0.10 s with the recording's gaps (−0.19 to +0.01 s).
- The results repeat closely. In the replays that passed, one result at `1` and none at `recorded:5` had another
  number of zooms than the recording's, and eight without a gap had other zooms or another kind of shot. No recorded
  call named one of those zooms, so no point had to be rebased.

### Reading replays

`replay_report.py DIR` reads the replays under a results directory, or under the directory of several tasks' results
directories:

- **Coverage**: by task and by the client that recorded, the recordings that replayed to a pass every time, sometimes
  and never, and the replays that diverged, by kind, or that the checker failed.
- **Repeatability**: over the recordings with at least two samples, the spread between repetitions of the seconds in
  tools and of each part of the `act` calls' time, as `analyze.py` splits it (see [Measures](#measures)): the standard
  deviation within a recording, and that of the suite's sum over the repetitions. And each repetition against the
  first, read as two builds would be: the difference that the method finds where there is none.
- **Difference**, with `--against BASE`: DIR minus BASE over the recordings that are a sample in both, each by the mean
  of its samples, with a 95 % bootstrap interval over the recordings.

To compare two builds, give `dispatch.py` both as `--source`, so that each recording's replays on the two builds run
back to back on one slot, and pass the results of one to `--against` the other.

### What the method resolves

Measured on 27 Nov 2026 with 90 recordings of main (`4c2252f`): 15 tasks, each three times by Claude Code with
Sonnet 5.5, whose results are text alone, and three times by Codex with GPT-6.1 Terra, whose results have structured
content. All 90 had passed. They were replayed in GPU containers on a Ryzen 7 5800X3D, four at once, on the build that
recorded them, with a gap of one second.

**Coverage.** Each recording was replayed three times.

| Recordings | Of them | Replay to a pass every time | Sometimes | Never |
| --- | --- | --- | --- | --- |
| Without a page scroll | 57 | 56 | 0 | 1 |
| With page scrolls, none stopped for `reference_changed` | 17 | 17 | 0 | 0 |
| With a page scroll that stopped for `reference_changed` | 16 | 10 | 2 | 4 |
| All | 90 | 83 | 2 | 5 |

- By client: 42 of Claude Code's 45 recordings and 41 of Codex's 45 replay to a pass every time.
- By task: every recording of board (both variants), calc, files, forgejo, inkscape, pano, trace and of the forms
  `gtk3-25`, `qt-25` and `tk-25` replays every time. The others are in the forms `25` (1 of 6 never),
  `25-no-dropdowns` (2 of 6 sometimes) and `qt-25-no-dropdowns` (3 of 6 never) and in thunderbird (1 of 6 never).
- No replay was failed by the checker: all 18 of 270 that did not pass had diverged, 15 at a page scroll and 3 at an
  error.
- **Page scrolls.** `next_page` stops when the window draws under it, and says `reference_changed`. Whether it does
  depends on when a caret blinks or a scrollbar fades. So the same call moves a page in one run and stops after one
  notch in the next, and the calls after it aim at another view. A recording with such a stop replays reliably in 10
  of 16 cases. Choose recordings without one for a timing comparison, or record on a build where page scrolls end
  the same way every time.
- **Thunderbird.** One recording clicks in the message list while Thunderbird still fills it. In the replay the
  window changed around the point since the shot, and `act` refused the click with `stale_shot`, in all three
  repetitions.
- No task has content that differs from run to run: no task shuffles, draws random numbers or shows an address, and
  each starts from fixed profiles and data. What differs is timing, as above. In a container the clock is the
  host's, where a VM starts at a fixed time, which changed nothing that a recorded call aims at.

**Repeatability.** Over the 84 recordings with at least two replays that passed, 252 replays:

| Seconds a run | Mean | SD between repetitions | Median range | Largest range | The suite's sum over 83 recordings, three repetitions |
| --- | --- | --- | --- | --- | --- |
| In tools | 21.77 | 0.260 (1.19 %) | 0.046 | 1.968 | 1797.5 s ± 3.3 s (0.19 %) |
| `wait` | 4.33 | 0.095 | 0.015 | 0.795 | 360.2 s ± 0.9 s |
| `watch` | 4.43 | 0.062 | 0.000 | 0.737 | 369.3 s ± 0.5 s |
| `input` | 7.69 | 0.000 | 0.000 | 0.000 | 631.6 s ± 0.0 s |
| `rest` | 4.24 | 0.227 | 0.034 | 1.973 | 345.8 s ± 2.2 s |

- Half of the recordings repeat their time in tools within 0.05 s, 0.2 % of a run. A quarter differ by more than
  0.25 s between repetitions, and the widest by 2 s. Five of the eight widest are recordings of the Tk form, whose
  time moves in steps of about a second in the `rest`.
- A repetition against another, read as two builds would be: the second against the first differed by +0.05 % in
  tool time (95 % interval −0.26 % to +0.36 %), the third by +0.34 % (−0.01 % to +0.73 %), over 83 recordings.
  That is the noise floor of a comparison with one replay a recording. The same comparison with a model in the loop
  had intervals of about ±5 %.
- `input` does not vary at all: it is computed from the actions sent, which are the same.

**Sensitivity.** `hyprmasq-mcp --new-window-grace-ms`, 500 by default, is how long `act` goes on watching after its
wait. The same recordings were replayed once with `--mcp-args=--new-window-grace-ms 250`, at the same time as the
three repetitions at 500, on the fourth slot. Over the 81 recordings that passed in both:

| A run's | At 500 ms | Difference at 250 ms | 95 % interval |
| --- | --- | --- | --- |
| Seconds in tools | 21.53 | −1.726 (−8.0 %) | −2.034 to −1.428 |
| `watch` by `analyze.py` | 4.44 | −1.758 | −2.046 to −1.473 |
| `wait` | 4.37 | +0.025 | −0.005 to +0.060 |
| `rest` | 4.11 | +0.004 | −0.064 to +0.061 |
| Watched acts | 7.6 | 0 | |

- The count of watched acts predicts 7.6 × 0.25 s = 1.90 s a run. The replays measured 1.73 s, 227 ms an act. The
  difference to the count, +0.18 s (+0.03 to +0.34 s), is real: where the window draws again within the watch, the
  watch lasts until that redraw has settled, and a shorter grace saves less.
- `analyze.py` knows that case from the results. Its `watch` part fell by 1.76 s, and the measured tool time agrees
  with it to +0.03 s (−0.03 to +0.09 s), 0.15 % of a run.
- The intervals of the two differences are wide because recordings have between 1 and 19 watched acts, not because
  the measurement is noisy.
- The replays still pass at 250 ms: 81 of 90, against 82 to 84 of 90 in the passes at 500 ms. The 9 that did not had
  diverged, 8 at a page scroll and the Thunderbird recording at its `stale_shot`, and none was failed by the checker.

**Zooms.** In the 252 replays that passed, 201 calls gave their points in a zoom into a change, and every one found
the same zoom in the replay's result: no point had to be rebased. To try the rebasing, the recordings of the seven
tasks with such calls were replayed once with the same zoom never taken. 39 of 42 passed, with 65 calls rebased, 21
of them within half a pixel. The three others diverged where they do without it, two at a page scroll and the
Thunderbird recording. Where a page logs its presses, in board and trace, the 468 presses of 72 replays landed on the
same page pixel as in the recording. Their recordings name no zoom.

**A newer build.** Main has changed since the recordings: `47c5cea` lets a page scroll go on through an animation
and stops it for new content. Replayed once on it, 72 of the 90 recordings passed. 17 diverged at a page scroll: 8
where the scroll now moved a page and had stopped in the recording, 5 the other way round and 4 that stopped at
another notch. The Thunderbird recording diverged as before. So the recordings of the paging tasks are too old for
that build, which is what a change to a call's behaviour looks like in a replay. Over the 71 recordings that pass on
both builds, the seconds in tools were +0.10 s on the newer one (+0.5 %, 95 % interval +0.01 to +0.20 s), all of it in
`rest`. The two builds did not run side by side here, and the third repetition on the older build alone was +0.34 %
against the first, so this is at the edge of what one pass after another resolves.

### What a replay cannot tell

A replay measures what the tool takes for a fixed sequence of actions. It cannot tell whether a change makes an agent
act differently, take more or fewer calls, or fail a task for a reason that the recorded actions do not exercise. A
result that reads differently, such as other zooms or another hint, changes nothing in a replay and can change every
later step of an agent. A change that makes the tool faster by returning before the window has settled passes a replay
as long as the gap between the calls covers the rest. So a timing change that passes a replay still needs a run with a
model before it ships: the replay says what the change does to the tool's time, and the run with a model whether
agents still succeed with it.

A replay needs a build whose results still pair with the recording's. A change to what a call does, such as another
default or a page scroll that stops elsewhere, shows as divergence, which says that the recordings are too old for
that build and not that the build is wrong. Record again on the new build then.

## The capability check

`capability.py` tries each route of each tool on each app with no model, in a fresh VM per tool, mode and fixture, and asks the
app whether it took effect: the questionnaire's events, the folder, the saved drawing, Calc's cells through UNO, the mail
server's log, the board's and the drawing's saved state, Forgejo's log. Between actions it reads them through the VM's shell
(`HYPRMASQ_BENCH_SHELL`, vm.py). No result rests on a screenshot but a scroll's, which says so. A route that did not work runs
again alone, in a VM of its own, as an earlier route's popup or drag can spoil it. `capability_host.py` runs the same routes
on a real machine, in its session, with its own geometry ([capability-omarchy.json](capability-omarchy.json)).

```sh
python3 bench/capability.py --tool cua --source ../hyprland-0.56 --out bench/results/capability --lock /tmp/vm.lock
python3 bench/capability.py --tool hyprmasq --case board-dnd-chromium --source ../hyprland-0.56 --out bench/results/capability
python3 bench/capability.py --table bench/results/capability > table.md
```

A route is `works`, `refused` with the tool's codes, `dropped` where the tool said it delivered or could not tell and the app's
state did not change, or `error`. A failed route is that route's: a case proves "this route works" or "these routes refuse
on this build", not that an app cannot be automated. Cua's modes are `background`, `foreground`, `desktop` (the key bind and
then global input), `browser` (its browser tools), `walks` (20 walks of the window, hidden and in view) and `environment` (what
the desktop offers, to set beside the real machine's). `fresh`, for both tools, says whether a screenshot shows a background
change in a hidden window: a terminal that prints the time, and in a browser's fixture a page of that browser that shows it,
are moved to a hidden workspace, and the tool takes a screenshot and another 3 s later, which differ only if it shows the
window as it is.

`startcheck.py` checks the start of a run with no model: for each task of a series it boots the task's VM, asks the tool for its
first screenshot of the task's window, then shows that window and captures it with `grim`, and compares the two at `grim`'s size.
A window that a hidden workspace kept from drawing gives a blank frame or one at another size, and a large difference.

```sh
python3 bench/startcheck.py --tool cua --series main --source ../hyprland-0.56 --out bench/results/startcheck --lock /tmp/vm.lock
```

## The comparison series

[comparison-series-v4.json](comparison-series-v4.json) holds the rules of the current v4 comparison (Hyprland 0.57.2,
Opus 5.6 and GPT-6.3 Astra, rootless GPU containers for hyprmasq, Cua Driver 0.83.0 and hypruse 0.17.0, KVM VMs for
computer-use-linux 0.7.73). Pass `--rules bench/comparison-series-v4.json` to `series.py`.
[comparison-series-v3.json](comparison-series-v3.json) holds v3's (Opus 5.5 and GPT-6.2 Sol, November and December
2026), described below too. [comparison-series.json](comparison-series.json) holds the frozen v2
rules (Hyprland 0.56.2 VMs, Sonnet 5.5 and GPT-6.1 Terra) described below: the tools with their versions and commits,
the models and efforts, the prompt, the sets of tasks, the series with their machine and repetitions, the workers, the
limits per subscription, the order of the rounds, and what allows a rerun. `series.py` carries them out. The rules give
each machine's options, its SSH target, and where a series' results lie on the machine that runs `series.py` if not at
their path, come from the untracked `bench/machines.local.json`, after [machines.example.json](machines.example.json).

```sh
python3 bench/series.py check main        # the source and the harnesses on the series' machine, against the rules
python3 bench/series.py build main        # ships the commits and builds every driver
python3 bench/series.py list main --round 1   # what would run, as commands
python3 bench/series.py run main          # runs, and resumes where it stopped
python3 bench/series.py status main       # what is done, passed and excluded
python3 bench/series.py estimate main     # how many runs, and how long
```

The v4 rules hold these series: `main` (hyprmasq, Cua Driver and hypruse interleaved in containers on machine E, rounds 1
to 5), `main-round-6` (their round 6 on machine D, as other work kept loading machine E), `computer-use-linux` (its 6
rounds in 2 × 2-core KVM VMs on machine D), `hyprmasq-216` with `hyprmasq-216-round-6` (hyprmasq again at #216, each
round on the machine that ran it for the other tools), and `hyprmasq-226-final` with `hyprmasq-226-final-round-3` and
`hyprmasq-226-final-rounds-4-6` (hyprmasq again with #221 to #226, round 3 on machine D and the others on machine E),
whose runs are the published ones of hyprmasq. `hyprmasq-226` and `hyprmasq-226-five` with their third rounds measured a
first form of those pull requests and the five without #225. Every row was run anew with both models, so v4 takes the
benchmark and the Hyprland of `main` at #208 and pools nothing with v3. A container run whose `max_load1` was above 5
ran again.
`series.py` does not check that limit, which the amendments give. The datasets are exported per tool:

```sh
python3 bench/series_export.py --rules bench/comparison-series-v4.json --setup cua \
    --out docs/comparison/data/v4-cua --tree TREE main:cua main-round-6:cua
python3 bench/series_export.py --rules bench/comparison-series-v4.json --setup hyprmasq \
    --out docs/comparison/data/v4-hyprmasq --tree TREE \
    hyprmasq-226-final hyprmasq-226-final-round-3 hyprmasq-226-final-rounds-4-6
```

The v3 rules ([comparison-series-v3.json](comparison-series-v3.json)) held these series on machine C:
`main` (interleaved hyprmasq and Cua Driver, 6 reps × 16 units), `forgejo-user-reply` (replacing `main`'s Forgejo unit
with `--user-reply`), `cua-firefox-r1-clean` (replacing `main/cua/firefox` round 1 after an outside host load storm),
`cua-attach` (Cua Driver on the 5 Chromium units with `--remote-debugging-port=0`, never pooled with `main`),
`hypruse-v2` (192 runs with pinned `mcp 1.30.0`, container-shared `file` mode + scoped `Read` for Claude Code, and
`--user-reply` on Forgejo only, replacing the superseded `hypruse` v1 series), `hypruse-forgejo-opus-fix` (1 run
replacing the regex-bugged `hypruse-v2` Forgejo Opus rep 5), `computer-use-linux` (192 runs in 3×2-core KVM VMs for
`/dev/uinput`), and `hyprmasq-vm` (1 round / 32 runs of hyprmasq in the same KVM VMs to check VM overhead, never pooled
with `main`). To export v3 from raw results, assemble a symlink tree per setup excluding the replaced runs (`main`'s
`forgejo-reacting`, `main/cua/firefox/*-1`, and `hypruse-v2` Forgejo Opus rep 5) and run `export.py --registered
--rules bench/comparison-series-v3.json` (passing `--allow-source-commits` for `v3-cua.json` and `v3-hypruse.json`
where a replacement slice ran on a later harness commit with identical tool/compositor binaries).

v3's last headline was GPT-6.2 Sol and Opus 5.5 with `ToolSearch`, Claude Code's default deferred tool loading:
`main`, `forgejo-user-reply` and `computer-use-linux` for Sol, `claude-toolsearch` and
`claude-toolsearch-cul` for Opus, and hypruse 0.16.0's own series: `hypruse-0.16-sol` (round 1) and
`hypruse-0.16-sol-rest` (rounds 2 to 6) for Sol, and `hypruse-0.16-opus` for Opus with `ToolSearch`, which ran on
container slots of their own (cid 4300) while a guard outside the series kept other benchmark work off machine C.
Cua Driver's rows are those of its own series too, `cua-0.79-sol` and `cua-0.79-opus` of 20 December 2026 with
Cua Driver 0.79.0, which replace its 0.56.0 runs of `main`, `forgejo-user-reply`, `cua-firefox-r1-clean` and
`claude-toolsearch`: see [Refreshing a tool's rows](#refreshing-a-tools-rows).
Each `v3-TOOL` dataset joins a tool's Sol export with its Opus export, as their `tool_search` setting differs, and
names each run by its series. The Opus runs with eager MCP schemas of `main`, `forgejo-user-reply`,
`computer-use-linux` and `hypruse-v2` are superseded and kept, with the Sol runs beside them, as `v3-eager-TOOL`,
which the side checks of `cua-attach` and `hyprmasq-vm` compare with, as those ran on eager schemas too.

### Refreshing a tool's rows

A tool that has released since its rows ran gets them again without the other tools running again, as hypruse did
with 0.16.0 and Cua Driver with 0.79.0. The other rows stay comparable only while the new runs share their source,
prompt, models and harnesses, so the new runs take the benchmark as the last series ran it, with the tool's release
alone changed:

1. Branch from the benchmark commit that the newest published series ran with, which the rules' amendments name (the
   branch `comparison/cua-0.79`, 7fd4ae0 with the Cua Driver release), and check it out beside the sources' worktrees,
   where the rules' `../comparison-source-057` resolves. A newer benchmark may ask more of a harness than the pinned one has, as
   `codex exec --remote` for a user's reply.
2. Put the release into the tool's `default.nix` there. In the rules, add the tool under a name with its version,
   such as `cua-0.79`, with the source of its earlier rows, its `version` and the options of its server in
   `mcp_args`, its series for Sol and for Opus with `ToolSearch`, as `cua-0.79-sol` and `cua-0.79-opus`, and its
   `estimate`. Commit, as `dispatch.py` runs a clean checkout.
3. `series.py check`, `build` and `run` each series. The Sol series on `machine-c-codex-own` and the Opus series on
   `machine-c-claude-pair` run side by side. A session that stops `run` leaves runs in flight behind: end their
   `run.py` and test driver processes before `run` resumes.
4. In the checkout of the pull request, with the series' results named in `machines.local.json`, move the tool's
   datasets and its verdicts in `v3-failures.json` to files named by the old version, and write the new ones:

   ```sh
   python3 bench/series_export.py --rules bench/comparison-series-v3.json --setup cua \
       --out docs/comparison/data/v3-cua --tree TREE cua-0.79-sol cua-0.79-opus
   python3 bench/review_failures.py bundle TREE BUNDLES --no-capability
   python3 bench/review_failures.py run BUNDLES
   python3 bench/review_failures.py collect BUNDLES VERDICTS.json --rules bench/comparison-series-v3.json
   ```

   Add the verdicts to `v3-failures.json` and the series' `exclusions.jsonl` to `v3-exclusions.json`, each excluded
   run with its outcome.
5. `python3 bench/render.py` draws the pages again. Their prose names counts and ratios that it does not draw: read
   each against the new tables. Log the rerun in the rules' `amendments` and in
   [the data's README](../docs/comparison/data/README.md).

The older frozen v2 rules ([comparison-series.json](comparison-series.json)) held five VM series on Hyprland 0.56.2
(Sonnet 5.5 and GPT-6.1 Terra): `main`, `cua-attach`, `hyprmasq-machine-a`, `cross-check` and `others`. A machine moves
the numbers in two ways. It sets how long everything takes, and it sets where a walk ends against Cua's default budget
of 2 s for a first read and 1 s after. An agent whose first read was cut names a longer budget and pays for the whole
tree on each read from there on, which `walk` in `summary.json` shows as `budget_named` and `first_partial`, and that
is the agent's reaction and not the machine's speed.

In v2's `main` each tool had its machine: Cua Driver on machine A (Ryzen 5 5600X) and hyprmasq on machine B (Ryzen 7
PRO 4750U), with `--tool cua`, `pace`, and `gate` calibrating machine speed. A subscription's limit never ends a round:
its runs are excluded and run again once it resets, and such a pass does not count towards the passes a round may take.
`amendments` in the rules lists every change with its date, and `analysis` defines how the results are read. `export.py
--registered` marks a dataset of the series, and `render.py` then follows the rules' `analysis`: pass rates with Wilson
intervals, a time only where a tool passed at least 3 runs, failed runs' times apart, and the runs that left the user's
view as it was and kept the user's work.

`review_failures.py` attributes the failed runs by `analysis.failure_attribution`. `bundle` writes a directory per failed run from
a tree of the published runs, without images, host names, home directories or pass rates (pass `--no-capability` to omit
the v2 `capability-results.md` table). `run` has one Claude (`claude-fable-5-2` by default) and one Codex (`gpt-6.1-sol`)
non-series reviewer read each with read-only tools, in processes that load none of the user's settings, and it resumes.
`collect` writes the one verdict per run that `docs/comparison/data/v3-failures.json` (or `v2-failures.json`) holds and
`render.py` draws, any disagreement being `unclear`.

A round is one repetition of the selected tools, their sets one after the other, in an order that rotates from round to round.
`series.py` moves a run with no `summary.json`, a run
whose harness stopped for a limit, a login or the provider's failure (`report.infrastructure_failure`), or a run that shared its
host with work outside the series (`series.other_load`: another QEMU process, an external bench QEMU VM during a container run,
the host's guard holding for another benchmark on the host, or `max_load1 > 40` in `run.json`'s `host_load`), to `excluded/`,
logs it in `exclusions.jsonl` with why, waits if a limit gave a time, and runs it again on the same machine. Nothing else runs
again: a run whose debrief failed keeps its result, with `debrief_error` in `run.json`.

## What a run is

```
host                                              VM (no network)
run.py ─ starts ─▶ nixos-test-driver ─ boots ──▶  Hyprland + hyprmasq, a terminal on the visible workspace,
   │                                               task apps on hidden workspaces, local task servers
   └─ starts ─▶ claude -p / codex exec / pi -p
                  └─ MCP stdio ─▶ mcp_tap.py ── vsock ──▶ socat ─▶ hyprmasq-mcp
```

1. `run.py` builds the test driver of `bench/default.nix` and starts it outside the Nix sandbox. The driver
   boots the VM and runs `bench/vm.py`, which starts Hyprland, a logger of its events, a `top` in a terminal
   on the visible workspace (the user's own work), and the task's `setup.py`. A window that the task moved to a hidden
   workspace right after it mapped has not drawn at its size, so `vm.py` shows each such workspace until the screen stops
   changing and then the user's again, with the focus back on the terminal, for every backend (`start_state` in
   `ready.json`). It then listens for MCP connections on vsock port 5000 and writes `ready.json`.
2. `run.py` starts the agent with the task's prompt and one MCP server, `mcp_tap.py`, which connects to the
   VM over vsock and logs every message with the host time. The agent has no other tools.
3. When the agent exits, `run.py` writes `agent-done`. The VM grades the run with the task's checker,
   collects screenshots and logs, writes `vm-result.json` and stops.
4. `run.py` resumes the agent's session with the debrief (`tasks/*/debrief.md`, or the variant's own), which
   tells it the grade and what was measured and asks where hyprmasq slowed it down, without tools.

The debrief is no evidence for or against a change. An agent knows only the run it had: it cannot compare with a
run without a feature, or tell which result saved it a call, and asked for a loss it names one. Judge a change by
what the agents did, before and after it; see
how the runs are read, under [Method](../docs/benchmarks.md#method).

With `--backend cua`, Cua's plugin takes hyprmasq's place in Hyprland and `cua-driver mcp` that of `hyprmasq-mcp`
(see [Cua Driver](#cua-driver)). With `--backend hypruse` or `computer-use-linux`, Hyprland runs without a plugin and
the tool's MCP server serves the port (see [hypruse and computer-use-linux](#hypruse-and-computer-use-linux)).

The VM has an accessibility session as a desktop does, whichever the backend: the AT-SPI bus on the user's session
bus, which Hyprland and every app get in `DBUS_SESSION_BUS_ADDRESS`, and `toolkit-accessibility` on, so that apps
expose their accessibility tree from their start. hyprmasq reads none of it. `run.json` records it as
`accessibility`. Runs before it, the 0.57.0 baseline among them, had no accessibility bus.

The VM is offline. Its only connection to the host is vsock, and every server the task needs runs in it. Its
clock starts at 2026-03-10 09:30 UTC on every boot. Each task fixes its app profiles and starting data so every
run of that task starts from the same screen.

### Isolation of the agent

The agent runs on the host in an empty directory, with the environment of the user minus the variables of
any agent session around it (`CLAUDE*`, `CODEX*`, `T3CODE*`, …).

- Claude Code: `--tools ""` (no built-in tools), `--setting-sources ""` (none of the user's settings, hooks
  or plugins), `--disable-slash-commands`, `--strict-mcp-config` with only the tap, and
  `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` and `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`.
- Codex: `--ignore-user-config --ignore-rules`, the shell, computer use, browser, apps, plugins, multi-agent,
  image generation, memories and web search disabled, a read-only sandbox, and only the tap as MCP server.
- Every backend's run has an agent home of its own: for Claude Code a `CLAUDE_CONFIG_DIR` with a copy of the user's
  login without its refresh token, so that a run cannot refresh it and spend the token, and for Codex a `HOME` and a
  `CODEX_HOME` with a link to `auth.json`, which Codex writes a renewed login through. Without the user's skills, and without the harness's own: Codex has
  `skills.bundled.enabled=false`, and Claude Code `CLAUDE_CODE_DISABLE_BUNDLED_SKILLS` and `--settings` turning off the
  skills and plugins that leaves. A transcript's init and first request list the backend's skill alone, or none.
- With Cua or computer-use-linux, Claude Code and Codex get its skill in that home, as [Cua Driver](#cua-driver) describes,
  with the tools that read a server's resources. A backend without a skill stays without one.
- Harnesses do not update themselves during a run: Claude Code has `DISABLE_AUTOUPDATER`, and Codex
  `check_for_update_on_startup=false`. A series also runs them from a directory it pinned, through `dispatch.py`'s `bin=`.
- Before a run of the Claude subscription, `run.py` renews its login if it ends within an hour, more than a run can last,
  one process at a time, as its refresh token works once. It has Claude Code refresh a private copy, puts that copy in
  place of the user's file only if the expiry moved forward, and otherwise fails the run before its VM boots, with the
  user's file as it was.
- pi: an agent directory of the run's own (`PI_CODING_AGENT_DIR`), with links to the user's `auth.json` and
  `models.json` and nothing else of theirs: an `mcp.json` with only the tap, its tools declared to the model
  directly (`exposure: direct`, without codemode), and a `settings.json` that trusts no project. So none of the
  user's MCP servers, settings, packages, extensions, skills, prompts or `AGENTS.md` load. The command adds
  `--tools 'mcp__hyprmasq__*'` (no read, bash, edit or write), `--no-extensions -e builtin:mcp` (the MCP client
  alone), `--no-skills --no-context-files --no-prompt-templates --no-themes --no-approve --offline`, and a session
  directory of the run's own. The debrief resumes the session with `--no-tools` and no MCP client.
- agy: a `HOME` of the run's own, with its own agent, a link to the user's login if it is in a file, and the tap as
  its only MCP server, as [Antigravity](#antigravity) describes, and `AGY_CLI_DISABLE_AUTO_UPDATE=true`. The
  variables that would replace the login, `GEMINI_*`, `GOOGLE_*` and `AGY_*`, stay out.

### Effort

`@EFFORT` after the model gives the harness a reasoning effort, in the harness's own way; the effort follows the
last `@`, since pi's models have `/` and `:` in them. A level the harness does not take is refused before any run
starts.

| Harness | Option | Levels |
| --- | --- | --- |
| `claude`, `claude-api` | `--effort` | `low`, `medium`, `high`, `xhigh`, `max` |
| `codex` | `-c model_reasoning_effort=…` | `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, the levels the OpenAI API takes; a model may take fewer |
| `pi` | `--thinking` | `off`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max` |
| `agy` | `--effort` | `low`, `medium`, `high`, `xhigh`, `max`, the variants the model has in `agy models` |

The debrief resumes at the same effort. Without `@EFFORT`, the harness runs at
its default for the model: Codex, which ignores the user's config, at its own (`low` for `gpt-6.1-sol`), and Claude
Code at its own (`medium` for Opus 5.6, Sonnet 5.6 and Haiku 5.5). pi has no default of the model's own: it starts at its
`medium`. pi clamps any level, its default or the one given, to what the model's `thinkingLevelMap` in `models.json`
supports: the DeepSeek models have only `high` and `max`, so a lower level runs at `high`. agy runs a model's
`high` variant by default, as `gemini-4-neon` without `@EFFORT` runs `gemini-4-neon-high`.

`run.json` records `effort`: `requested`, the level given or `null` for the default, `ran_at`, what the harness says
it ran at, and `reported_by`, where it says so:

- Codex, the `reasoning_effort` in the `x-codex-turn-metadata` of each tool call in `mcp.jsonl`; its JSON events
  have none;
- Claude Code, the `output_config.effort` of each request its transcript logs; its stream-json has none, only
  `per_turn_effort_active` in the init event;
- pi, the session's `thinking_level_change`, also recorded as `thinking`;
- agy, the model variant, such as `gemini-4-neon-low`, that its conversation's database names for the requests.

`ran_at` is `null` where the harness says nothing, such as Codex in a run without tool calls, and has the levels
joined with `/` where they changed during the run. The report shows the effort beside the agent, such as `high` or
`default, ran low`, for runs from before `run.json` recorded it too, from the same files. The same agent at different
efforts is a separate agent: each has its own run directories, `codex-gpt-6.1-sol-high-1` for
`codex:gpt-6.1-sol@high`, and its own row in the report, and a finished run counts only for its effort when a run
resumes. A model whose name ends in a level shares those names, as `codex:gpt-high` and `codex:gpt@high` do: a
results directory that holds a run of one refuses the other.

The sessions' transcripts are moved from `~/.claude/projects`, `~/.codex/sessions` and pi's session directory into
the run's directory after the debrief, and pi's MCP log, if it wrote one, to `pi-mcp.log`. agy's are its
conversation's SQLite database, `transcript-ID.db`, with every request it made, and the conversation's directory,
`transcript-ID`, with the screenshots it saved for the agent.

## Measures

`summary.json` of a run, and the report's table:

| Measure | From |
| --- | --- |
| `effort` | The effort asked for, `requested`, the one the harness ran at, `ran_at`, and where it says so, `reported_by`, from `run.json` (see [Effort](#effort)). |
| `passed`, `failures` | The task's checker, from the VM's state. |
| `wall_seconds` | The agent process, from start to exit, on the host. |
| `tool_seconds` | The union of the tool calls' intervals in the MCP log: time spent in hyprmasq, the vsock and the VM. |
| `outside_tool_seconds` | The rest: the model's reasoning and output, and the harness. |
| `first_call_seconds`, `longest_gap_seconds`, `median_gap_seconds` | Time before the first call, and the longest and the median stretch between calls: the model's and the harness's time per step. |
| `calls`, `by_tool`, `actions` | Tool calls by tool, and the actions of all `act` calls, or Cua's action calls and the steps of its `run_steps`. |
| `actions_requested`, `actions_attempted`, `actions_done` | The actions asked for, pauses aside, those the tool sent, and those it says it did: a batch stops at its first failure, and a script's log says each operation. |
| `images`, `image_kib` | Images in results, and their size. |
| `no_change`, `errors` | Results whose summary says `no change`, and tool errors: results that MCP marks as errors, and hyprmasq's results that report an error with a shot of the window, such as an `act` whose coordinates it refused, which it does not mark. |
| `refused_calls`, `refused_kinds`, `script_refusals` | Cua's calls that did not deliver, by their result's status and not by what their text mentions, and what they were: `setup`, the browser tools asking for it, `stale`, `route`, `route_uncoded` (a route that said it did not deliver without a code) or `partial`. A failed call that is no refusal, such as an element that is not there, is an error. `script_refusals` counts the refusals that a `run_script` caught inside it. `refusals` counts each code in the calls it turned up in: one call can name several, so never sum those. `get_guide`'s text refuses nothing |
| `walk` | Cua's walks of the accessibility tree in the run: their `seconds`, `count`, how many its time budget cut as `partial`, apart from those that stopped at its element budget (`partial_elements`) or at a container too large to list (`partial_container`), `median_ms`, how many had a budget the agent named as `budget_named` (a `run_script`'s own `timeout_ms` bounds the script and is none), and `first_ms` and `first_partial` of the first. A script's walks count once, from its log. This is the part of its time in tools that a VM makes slower than a desktop, by a ratio [capability-results.md](capability-results.md) gives. `null` for the other backends |
| `frames` | Screenshots per window: `first_to_later`, the size of a window's first against the median of its later ones, `first_small` when it is under half, and `unchanged_after_input`, screenshots the same as the window's previous one although an input to it worked between them: a frame that may be stale, or an input with nothing to see. Flags, not failures. |
| `focus_takes`, `first_focus_take_seconds` (in `user`) | How often the focus left the user's window, and when first. A tool that does not give it back counts as away until the run ends, and a comparison's prompt authorizes it, so these go beside the seconds away |
| `final`, `error_texts`, `infrastructure`, `assignment` | What the failure analysis needs: the agent's last message, the first line of each call that failed, why the harness itself stopped (`rate_limit`, `auth` or `provider`), and the machine a series gave the run. The checker's `failures` are there already |
| `refusals` | The tool's refusals by code or kind, such as Cua's `client_not_bound` or `foreground_grab`, or hypruse's `background`: how many calls turned each up. |
| `phases` | The task's milestones from the VM's state, in seconds after the agent's start, such as `account verified` and `reply sent` for Thunderbird. |
| `checks` | The checker's details, such as the user's notes for the Forgejo task. |
| `user` | From Hyprland's events in the VM: windows that opened on the user's visible workspace, the seconds the keyboard focus was away from the user's window, and switches of the visible workspace, `no_view_change` when there were none; desktop input that Cua Driver delivered while the user's window held the focus (`desktop_input_to_user_window`: only steps the tool says it ran and did not fail, a batch's at its start, and never a `run_script`'s operations, which name no target; hyprmasq sends no desktop input, so it is Cua Driver's alone), its desktop hotkeys that match a compositor bind of `omarchy-desktop.lua`, as a workspace switch, apart (`desktop_shortcuts`), and how far the user's pointer was from where it started when the run ended (`cursor_displacement_px`: a pointer that moved and came back has 0). None of it sees what changed inside the user's window, and a run that did little has `no_view_change` as easily as a careful one: report it beside the result. |
| `user_work` | Whether the user's own work survived, where the user works during the run (Forgejo): `kept` when all they typed is saved and nothing went elsewhere, with `lost_chars`. Apart from `passed`. |
| `replay` | Of a replayed run alone (see [Replaying a recorded run](#replaying-a-recorded-run)): its `recording`, `gap` and `client`, the run it is of as `recorded`, the tool calls `calls_recorded` and `calls_sent`, how their `arguments` were mapped, the `differences` between its results and the recording's that did not stop it, and `diverged`: `null`, or the `call`, the `kind` and the `detail` of where the replay left the recording's way. Apart from `passed`, which stays the checker's. |
| `start_state` | What `vm.py` showed before the run so that hidden windows drew: each workspace, how long, and whether the screen settled. |
| `usage` | Tokens, with the cache reads and writes among the input tokens, and turns for Claude Code and pi (whose tokens and cost include its compaction requests), from the agent's event stream, with its final answer. The cost in USD is the one Claude Code and pi compute. For Codex it is what the run's requests in its transcript would cost at OpenAI's API list prices (`OPENAI_PRICES` in `report.py`), each at the prices for its prompt's length. |
| `context` | How large the agent's context got, from the prompt tokens of each of the run's requests, cache reads and writes included: `request_count`, `first_input_tokens`, `peak_input_tokens`, `last_input_tokens`, `growth_input_tokens` (last minus first, which a compaction can make negative) and `compactions`, the times the harness compacted the session's history. Codex's come from the `token_count` records of its transcript, the requests until they add up to the run's totals, and the `compacted` records up to the last of them. Claude Code's come from the usage of each assistant message in its stream and its `compact_boundary` events, pi's from the usage of each reply in its stream and its `compaction_end` events. The debrief's requests do not count. `null` where the logs do not give the size of every request, and `compactions` is `null` where Codex announced more compactions than it recorded. `laptop/analyze.py` computes it the same way. |

The per-call log is `mcp.jsonl`; `report.tool_calls()` pairs its requests and responses. The agent's events
are in `agent.jsonl`, each with the host time it arrived. `report.py` computes the summaries again from these
files, so a change to the measures applies to old runs too.

`analyze.py RESULTS-DIR` counts frictions per run: wait-only `act` calls, pauses and wait overrides the agent
added, new windows and whether the `act` that opened them reported them, follow-up calls, windows on the
user's workspace, errors from input that closed its window and wait timeouts. It also splits the time of the
`act` calls into parts:

| Part | What it counts |
| --- | --- |
| `wait_s` | The wait for the window to settle, as each result's `wait.elapsed_ms` gives it. |
| `watch_s` | The watch for a second redraw and new windows after the wait, after a click, drag, key, hold or line break: the 500 ms that the `act` tool's description in the log names, or the watch's own time when the result says `drew again, settled … later`. When a redraw in the watch makes the result one wait, after a first wait without a redraw, `wait_s` holds the watch, and only the grace for new windows that is left over counts here; after a wait that timed out, nothing does. A call whose `expect` ended or lengthened its watch has none here: that time stays in `rest_s`. |
| `input_s` | The sender's pacing of the actions it sent, pauses aside: the gaps, holds and typed keys of `tools/hyprmasq-input.c` (15 ms a typed key, or what is left of the call when long text went faster), the time of a `hold` action, the 300 ms from a click to the keys after it in the builds that gave them to every app, and at least 150 ms for the window's answer to a click that more actions follow. |
| `pause_s` | The pause actions the agent added. |
| `rest_s` | The rest of the calls' time, not clamped. |

The rest is what hyprmasq does beyond these waits: capturing and comparing images, checking targets that moved, the
shots of new windows and of the window that a closed one came from with their own waits, a click's answer beyond its
least, the 300 ms that newer builds leave between a click and keys in browsers, the sender's start and round trips, the locks and the transport. The results do not time these apart, so the
rest stays one number. The pacing is the least the sender needs: the logs do not record the keymap, so a key that it
reaches with Shift lacks its 10 ms, and a character typed through Compose its further keys.

A page scroll of a whole page shortens the watch of newer builds by its own time, which the log does not tell apart. The
split counts the whole watch for it, so up to 500 ms of such a call stand in `watch_s` that belong in `rest_s`.

Claude Code results have no structured content, so the analysis reads their summaries. The text gives no time
for a wait that the window's closing ended, so that time stays in the rest. Unparseable delivery, wait or watch
summaries stop analysis with an error, rather than assigning guessed counts or times.
`analyze_test.py` checks that a result's text gives the same split as its structured content for the keys of a
partly typed action and a cancelled call: `python3 bench/analyze_test.py`.

## Files of a run

| File | Contents |
| --- | --- |
| `summary.json` | The measures above. |
| `run.json` | Harness, model, version, the agent's start, end, exit status and session id, and the machine: host name, CPU, threads and memory. The CPUs the VM ran on (`cpus`, `null` for any), the host's load while the VM was up (`host_load`: every 15 s the load average, the CPUs' clock, the benchmark's own and any other QEMU processes and whether the host's guard held, with their worst) and, for a dispatched run, its slot and the limits it waited for (`dispatch`). The effort asked for and the one the harness ran at (see [Effort](#effort)). For Claude Code, the credentials its init events named; for pi, the thinking level. The `backend`, the `prompt`, the accessibility session (`accessibility`), and `timeouts`: the seconds the agent and one tool call may take, the same for both backends (600 s a tool call, for every harness). |
| `agent.jsonl`, `agent.stderr` | The agent's event stream, timestamped. Of a replay, the events of `replay.py`: its start, each call with its time and what differed from the recording, and its end. |
| `mcp.jsonl` | Every MCP message, timestamped, with images replaced by their size and hash. |
| `ready.json`, `vm-result.json` | The VM's state at the start; the grade, the phase events and the state at the end. |
| `start-screen.png`, `end-*.png` | The screen at the start, for every backend, and at the end the screen and, with hyprmasq, every window. |
| `sent-1.eml`, `user-notes.txt`, `sheet.ods`, `vm-board.json`, `vm-form-state.json`, `drawing.svg`, `vm-trace-strokes.json`, `vm-files-watch.jsonl`, `vm-stock-state.json` | Task files: the first mail the agent sent (Thunderbird), what the user typed and what reached their notes (Forgejo), the sheet as saved (Calc), where the labels are (board), the questionnaire's answers, submissions and changes (form), the drawing as saved (inkscape), the drawing (trace), the folder at each change (files), the stock check's ticks, fields, submissions and changes (stock). |
| `vm-events.log` | Hyprland's events (`socket2`), each with the VM's time. |
| `vm-*.log`, `vm-*.jsonl` | Hyprland, the MCP server, socat, and the task's servers and apps, such as the browser (`vm-firefox.log` or `vm-chromium.log`), such as the intranet's requests and the watch of the sheet (Calc), or the page's events and saves (board, trace). |
| `attribution.json` | Board and trace: who each drag's or stroke's outcome is due to, written by the task's `attribute.py`. |
| `debrief-prompt.md`, `debrief.md`, `debrief.jsonl` | The debrief. |
| `transcript-*.jsonl` | The harness's own transcript of the session. |
| `driver.log` | The test driver and the VM's console. |

## By hand

`bench/smoke.sh DRIVER DIR` boots the VM for a run directory and returns when it is ready, and
`bench/mcp_probe.py CID TOOL [ARGS] [TOOL [ARGS]]... [--image OUT.png] [--log LOG]` calls tools in it, in one
session, so that `"@shot"` in a call's arguments can stand for the latest shot of the calls before it. Any MCP client can use the VM
with `python3 bench/mcp_tap.py 4242 5000 LOG` as its server, for example an interactive Claude Code session.
`touch DIR/agent-done` grades the run and stops the VM.

## Tasks

### thunderbird

Thunderbird 156 starts with a fresh profile at its account setup, on the hidden workspace `mail`. The prompt
asks the agent to add Mara's account (`mara@example.test`) and to answer Jonas's question by email. The
answer, room 4.12, is in the facilities mail of week 11. The facilities mail of week 10 names another room.

- `vm.nix`: Dovecot 2.4 (IMAP on 993 and 143, passwords in a passwd-file), the fake SMTP server, hosts
  entries for `example.test` and its `imap.`, `smtp.` and `mail.` names.
- `mails.py`: the 27 messages of the inbox, with fixed dates and Message-IDs.
- `smtp.py`: an aiosmtpd submission server on 465 (TLS) and 587 (STARTTLS) with authentication. It delivers
  nothing and spools what it gets.
- `certs/`: a test CA, valid until 2045, and a certificate for the servers, valid 2025 to 2035. The CA's key
  was deleted after signing. Thunderbird's profile trusts the CA, so the account setup shows no certificate
  dialogs.
- `user.js`: prefs that turn off first-run prompts, telemetry, updates and offline detection.
- `check.py`: passes when exactly one message was sent, to Jonas alone, from Mara, with `In-Reply-To` set to
  his question's Message-ID, a `Re:` subject, and 4.12 in the text above the quote. It also reports the copy
  in Sent and other rooms named.
- `setup.py`: the profile, Thunderbird's launch, started like a user would on the visible workspace and moved to
  `mail`, as the other tasks start their apps, and the collection of the grade and the phase events. Runs before
  the [Cua backend](#cua-driver) started it with `hyprmasq-launch`.
- `prompt.md`, `debrief.md`: what the agent is told.

### forgejo

The user's own browser: Chromium 154 with two windows of one process. The user's window, on the visible
workspace, shows a notes page in which the user types a line every 6 seconds through QEMU's keyboard, as real
input, for the whole run. The agent's window is parked on the hidden workspace `web`; it is opened and moved
there like a user would, not with `launch`. The prompt asks the agent to sign in to Forgejo, upload
`~/Documents/release-notes-1.4.md` into `docs/` of Mara's repository `website` on `main` with a given commit
message, and connect a release dashboard to Mara's account.

The task exercises what Thunderbird does not: windows of a process that also has the user's focused window,
a file chooser that the desktop portal draws in a process of its own (`xdg-desktop-portal-gtk`), and an OAuth
sign-in in a popup window.

- `vm.nix`: Forgejo 16 on `git.example.test:3000`, the dashboard on `dash.example.test:8080`, the notes page
  on `notes.example.test:8081`, Chromium with policies against first-run screens, and the portal with its GTK
  backend. A user target binds `graphical-session.target`, which the portal requires.
- `dash.py`: the dashboard, an OAuth client of Forgejo. "Connect Forgejo" opens a popup that goes through
  Forgejo's authorization page and closes itself.
- `notes.py`: the notes page, which saves every change; `collect()` compares it with what the user typed.
- `check.py`: passes when the file is on `main` in `docs/` with the right content, in exactly one new commit
  with the given message, and the dashboard is connected to `mara`. It also reports branches and commits.
- `setup.py`: Mara's account, repository, OAuth client and file; the two browser windows; the user's typing
  (`during()`); and the grade, with the user's notes, in `collect()`.
- The variant `reacting`: the user stops typing once the focus has left their window, after 1.5 s, as a person sees it, and goes
  on once it has been back as long. What they typed before they saw it is counted in `user_notes` as `lost_chars`, how often they
  stopped as `stopped`, and `user-activity.json` has the times. Without a variant the user types on whatever happens, what
  [docs/benchmarks.md](../docs/benchmarks.md) measures, and what a tool that takes the focus types against: the keys land in its
  window, and Cua's foreground refuses while they are held (`foreground_physical_keys`).
- `prompt.md`, `debrief.md`: what the agent is told.

### calc

The user's own Firefox 157 shows five reports of the company intranet as tabs, and LibreOffice Calc 26.8 has
Mara's sheet `~/Documents/Office revenue Q4 2025.ods` open: one row per office, the months as columns, and a
summary. Both apps are started like a user would, on the visible workspace, and moved to hidden ones: side by
side on `work` when the monitor is 2560 logical pixels wide or more, below that Firefox on `web` and Calc on
`calc`. The user stays on workspace 1 with the terminal. With `--browser chromium`, Chromium shows the tabs instead.
The prompt asks the agent to enter each office's
revenue for October to December, to fill in the Q4 totals, the "All offices" row, the average per office and
month and the growth from October to December as formulas, to save the sheet, and to leave Mara's tabs open on
their reports.

The task exercises what the others do not: Gecko outside Thunderbird, Calc, and work that goes back and forth
between two apps, reading pages in one and entering cells in the other. The pages vary their layout the way
real reports do, and each has something to read carefully:

| Tab | Layout | Office | To read carefully |
| --- | --- | --- | --- |
| Region North: revenue Q4 2025 | a plain table | Hamburg, Rotterdam | a "Region North total" row |
| Stockholm: monthly revenue 2025 | a table of the year, six months a page | Stockholm | October to December on page 2, beside the budget |
| Lisbon office: updates | cards, newest first, older ones behind "Show older updates" | Lisbon | 2026's months on top; November's draft, among the older ones, next to October |
| Vienna office: quarterly report Q4 2025 | a long report, key figures at its end | Vienna | the figures are in EUR thousands |
| Dublin closes 2025 with a record December | a news article | Dublin | the figures are in its prose, with December 2024's |

The pages render their content in the browser from JSON that needs Mara's session cookie, which her profile has.
Calc does not get it: its External Data import (Sheet ▸ External Links) of a report gets the sign-in page, and
`WEBSERVICE()` of a page's JSON gives `#VALUE!` (401). So the figures reach the sheet only through the UI.

- `vm.nix`: the intranet on `intranet.example.test:80`, Firefox with policies against first-run pages, and
  LibreOffice.
- `figures.py`: the figures, the traps, the tabs and the sheet's layout, for the pages, the sheet and the grade.
- `intranet.py`: the intranet. It signs in Mara's browser while `setup.py` opens her tabs, as single sign-on
  would, and logs every request.
- `sheet.py`: Mara's sheet, written as ODF XML with fixed dates, the same file on every build.
- `user.js`, `registrymodifications.xcu`: the Firefox and LibreOffice profiles: no first-run pages, tips or
  infobars, and Firefox writing its session every 2 s.
- `watch.py`: reads the open sheet once a second through a UNO pipe that Calc is started with, and notes when
  the file changes on disk, for the milestones `first figure`, `figures entered`, `formulas entered` and `sheet
  saved`. `reports viewed` is when every tab had been shown, from the window titles in Hyprland's events.
- `check.py`: passes when the sheet was saved as ODS under its own name; holds the 18 figures, in euros, as
  numbers; holds formulas for the Q4 totals, the "All offices" row, the average and the growth that read every
  figure their result comes from, directly or through the other totals, with the results that the sheet's own
  figures give, so that a wrong figure is one failure; keeps Mara's labels and note, and has no content outside
  its layout and no other sheet; Mara's five tabs are open on their pages, from the session file of Firefox or, with
  `--browser chromium`, of Chromium (its commands of the tabs' navigations, selected pages and closings); and no
  other file in Mara's home, hidden ones aside, was added, removed or changed. A failure names the
  cell, what it holds and, for a trap, which one: `B10 (Vienna, October) is 112.4, in EUR thousands as the
  report gives it; expected 112400`. It also reports requests without Mara's session, such as Calc's, and when
  Stockholm's page 2 and Lisbon's older updates were loaded.
- `check_test.py`, `check-test.nix`: `nix-build bench/tasks/calc/check-test.nix` fills Mara's sheet through UNO
  in a headless LibreOffice in 33 ways, a right one and ones wrong in each way above, saves it, and checks each
  verdict and its failures.
- `setup.py`: the profiles, the two windows and their workspaces, a window rule that ignores Calc's request to be
  maximized, as Hyprland's example configuration does for every app, the watch, the list of Mara's files to
  compare with, and the grade with the saved sheet and the logs in `collect()`.
- `prompt.md`, `debrief.md`: what the agent is told.

### board

Mara is writing a guide to building a PC. Her Firefox 157 shows the guide's figure of her motherboard, an AM4
micro-ATX server board on a blue mat with a RAM module, a USB stick, an AA battery, thermal paste and tweezers around
it, and a tray of nine labels: CPU socket, Memory slots, 24-pin ATX power, CPU power headers, SATA ports, First PCIe
slot, USB 3.0 header, BMC chip and M.2 slots. Firefox is started like a user would, on the visible workspace, and
moved to the hidden workspace `web`; the user stays on workspace 1 with the terminal. With `--browser chromium`,
Chromium shows the figure instead (see [Running](#running)). The prompt asks the agent to put
each label on its part of the board. It names no tools and gives no coordinates.

The task exercises what the others do not: drags, and a target that only the image shows. Parts of the board look
alike: the loose RAM module is the trap for the memory slots, the M.2 slots and the SATA ports beside them for
each other, the lower PCIe slots for the first, and the heatsinks and connectors around them for the rest. A label
lands where it is dropped, the pointer's position at the drop; dragging it again moves it, and dragging it back to
the tray takes it off. The photo is scaled to fit the window, the same on every load, and the page does not scroll.

The page drags in one of two ways, the task's variants, so that each has its own results directory:

- `dnd`: HTML5 drag-and-drop (`draggable`, `dragstart`, `dragover`, `drop`), which Firefox does with Wayland's
  data-device protocol: `start_drag` and a DnD session in the compositor;
- `pointer`: `pointerdown`, `pointermove` and `pointerup` with pointer capture, as a custom widget or a canvas would
  do, which needs only pointer input.

Both look and behave the same. A press that moves less than 4 CSS pixels is a click, not a drag, in `pointer`; in
`dnd`, Firefox starts a drag-and-drop only once the pointer has moved more than 8 device pixels along an axis, GTK's
default `gtk-dnd-drag-threshold`.

- `vm.nix`: the guide on `guide.example.test:80`, with the variant from `default.nix`, and Firefox with policies
  against first-run pages.
- `guide.py`: the guide's server and its page. Every drop is saved on the server, in `board.json` (each label's
  point in photo pixels, or null in the tray), and logged with the time in `places.jsonl`, so the grade comes from
  the server, not from the screen. The page also logs every pointer and drag event it gets, with its type, client
  and screen coordinates, buttons, the label under it and the time, its layout after every change (the photo's,
  the tray's and every label's box, the scale, `devicePixelRatio` and `mozInnerScreenX/Y`), and each drop it
  applies, with the label, the point in client and photo pixels and where it went, in `events.jsonl`.
- `motherboard.jpg`: the user's photo, 2000×1296, at JPEG quality 95. The original was a PNG cut out along the mat,
  with a transparent edge, which the JPEG has on white.
- `regions.json`: the boxes of the photo, in photo pixels: `labels`, each label's part, some with several boxes,
  and `distractors`, the parts and objects a careless placement lands on.
- `check.py`: per label, where it lies and whether that is inside one of its boxes (correct), on another label's
  part, on a distractor (named), elsewhere, or still in the tray: `Memory slots is on the loose RAM module, at
  (1654.4, 679.8)`. It passes when all nine are correct, and reports the number correct for partial credit, the
  variant and the number of saves. Its milestones are `first label placed`, `all labels placed` and `last change`.
- `attribute.py RUN-DIR | RESULTS-DIR`: who each drag's outcome is due to, from `mcp.jsonl` and the page's events. It
  maps the start and end of each `act` drag, and the first and last point of each pressing `path`, from shot pixels to
  window-local logical pixels through the shot's frame, zooms included, as hyprmasq does, and to the page's
  coordinates with the content's offset in the window, which Wayland does not tell the page: the median difference
  between where the agent's presses (clicks and drag starts) went in the window and where the page saw them, paired in
  order within each `act` call, with the page's zoom (ctrl+minus) from its `devicePixelRatio`. In the VM, it agrees
  within a shot pixel with Firefox's `mozInnerScreenY`. It then finds the press the page logged for the drag and what
  followed, and classifies the outcome: `correct` (the label landed where the agent dropped it, on its part), `model`
  (where the agent dropped it, but on another part or none; or the drag grabbed no label, dropped it off the photo and
  the tray, or was too short to be a drag: aimed shorter than 4 CSS pixels in `pointer`, or in `dnd` aimed and seen
  within Firefox's drag threshold, with the release where aimed and no `dragstart`), `hyprmasq` (the page saw no
  press, the press or the drop came more than 6 CSS pixels from where the agent aimed, or the drag started on a label
  and the label did not move), `tray`, or `not sent` (`act` refused the batch). Per label, it names whose the final
  placement is. It prints a table per run and writes `attribution.json`. Results for Claude Code have no structured
  content, so it reads their text, which gives no frames: a shot of the whole window gets the size from the last
  `windows` or `screenshot` text that named the window, if its image has the size of that text's shot, a zoom the
  region of its shot, and a changes shot the frame of the shot it was compared with. It agrees with the structured
  content within a logical pixel, which a window's fractional size takes. A drag in a shot whose frame the text does
  not tell, such as one with popups outside the window or of a new window, is `unmapped`, with why.
- `check_test.py`: `python3 bench/tasks/board/check_test.py` checks the grade and the attribution on constructed
  states and logs: a correct board, a label on the RAM module, one on another label's part and one in the tray,
  the milestones, a drop far from where the drag aimed, a drag the page never saw, a cancelled drag-and-drop, a
  drag too short to start one, a drag back to the tray, a refused batch, a drag in a zoom's pixels, a page zoomed out, and the same drags from
  results with only their text, as Claude Code gets them.
- `setup.py`: the profile, Firefox's window and its workspace, and the grade with the page's logs in `collect()`.
  With `HYPRMASQ_BENCH_WAYLAND_DEBUG` set in the driver's environment, Firefox logs its Wayland protocol to
  `vm-firefox.log`.
- `user.js`: no first-run pages, tips or telemetry in Firefox.
- `variants`, `prompt.md`, `debrief.md`: the variants, and what the agent is told.

### form

A questionnaire, in one of several UI toolkits, on the hidden workspace `form`. It is started like a user would, on
the visible workspace, and moved there; the user stays on workspace 1 with the terminal. The prompt asks the agent to
answer every question as it says and press Submit at the end, in that window only.

The task measures how fast an agent gets through a chore of input, with nothing to work out: each question says its
answer. It exercises what the others do not: a native GTK 4 app, its dropdowns' popovers, sliders and many small
targets in a column that scrolls. The questions take turns among four kinds, from `items.py`:

| Kind | The question | The widget |
| --- | --- | --- |
| checkbox | Tick the options it names, among five to seven | check buttons, none ticked at the start |
| slider | Set the slider to a number, on ranges such as 0 to 1000 in steps of 5 or -1 to 1 in steps of 0.05 | a slider, a caption with its range and step, and a read-only value beside it; the value snaps to the step, and the pointer or the arrow keys move it |
| text | Type the text it shows, such as `QX-7731-B` | an entry; spaces around the text do not count |
| dropdown | Choose the option it names, among four to twelve | a dropdown that starts at "Choose…" |

The task's variants are the number of questions, from 6 to 40, the first that many of the 40 in `items.py`: 25 by
default, which is the benchmark's, 10 for a quick probe. The variants `6` and `qt-6` ask six questions, of every kind,
which fit on the 1920×1080 screen with Submit, as most dialogs do: nothing scrolls. Beside the 25 questions, which
take four or five screens, they tell what scrolling costs a tool. A variant `N` runs the GTK 4 app, and `TOOLKIT-N` the app of
`toolkits/TOOLKIT.nix`, such as `qt-25`. Each toolkit's app is the same questionnaire, with the same questions,
records and state, and `check.py` grades them alike. Toolkits draw, scroll, open popups and take input in their own
ways, which is what the questionnaire in several of them tests. The questions, their order and their starting values are the
same on every run. The wheel over a slider scrolls the page, as over the other questions, and does not move the
slider.

A variant that ends in `-no-dropdowns`, `25-no-dropdowns` in GTK 4 and `qt-25-no-dropdowns` in Qt, asks no
dropdowns: the first 25 of the 30 checkboxes, sliders and texts, in the same order and numbered from 1. That is the
form without dropdowns of the earlier comparison on a laptop, which `bench/laptop` runs with
`--no-dropdowns`: the same questions and the same grade, so the VM's runs and the comparison's measure the same
questionnaire. The prompt is the task's own, which, like the comparison's, does not name the kinds of question.
`vm.nix` names the kinds, `checkbox,slider,text`, and `setup.py` gives them to the app and to `check.py` in
`$HYPRMASQ_FORM_KINDS`, which `items.py` reads. The variant's debrief, in its directory, does not ask about
dropdowns. `render.py` names its runs Form without dropdowns, as the comparison does, and leaves them out of the
toolkit views.

- `vm.nix`: the app of the variant's toolkit (`hyprmasq-bench-form STATE-DIR COUNT [STATE-FD]`), and the number of
  questions and their kinds from the variant. Its comment says what every toolkit's app must do: record its process
  id, which `setup.py` signals, show the questions in a window titled "Questionnaire", log the changes and
  submissions as `form.py` does, and write its state on SIGUSR1.
- `toolkits/`: a file per toolkit that builds its app: `gtk4.nix` for `form.py`, `qt.nix` for `form_qt.py`,
  `gtk3.nix` for `form_gtk3.py` in GTK 3 on Wayland, `gtk3-x11.nix` for the same app on X11, and `tk.nix` for
  `form_tk.py` in Tk, which runs on X11 only. For the HTML app, `electron.nix` and `cef.nix` run it on Wayland,
  `electron-x11.nix` and `cef-x11.nix` on X11, and `cef-osr.nix` in CEF rendering off-screen, on X11. `toolkits/html/`
  has what these share: the Electron app, and cefsimple and cefclient, CEF's sample browsers, built against nixpkgs'
  `cef-binary`. The X11 apps run on Hyprland's XWayland and
  take hyprmasq's X11 path. Their dropdowns' lists are windows of their own, which Hyprland reports as it does other
  windows: the toolkit file names their classes, and `check.py` does not count them as windows other than the
  questionnaire, nor any window of the questionnaire's own process, since Chromium's lists have no class. As in Qt,
  the wheel over a GTK 3 or Tk dropdown moves through its choices.
- `items.py`: the 40 questions and their answers, for the app and the grade.
- `form.py`: the app. Every change of an answer is logged with the time, and for a slider with how it moved (GTK's
  scroll type: `jump` for the pointer, `step-forward` and the like for keys), and every press of Submit with the
  answers. On SIGUSR1 it writes its state from its memory to its file descriptor 3, a file that only root can open,
  which root opened and passed to it at its start. The grade reads that file, so that only the app's own widgets
  decide it, not a process of the user's that the agent could start.
- `form_qt.py`: the same app in Qt (PySide6), with the same questions, layout, records and state, which `check.py`
  grades alike. It names a slider's moves as `form.py` does. It is for platforms where GTK exposes no
  accessibility, such as macOS, whose GTK builds lack the AccessKit backend, and for comparing tools that read the
  accessibility tree. The VM runs it for the `qt-N` variants, and [bench/laptop](laptop/README.md) with
  `--toolkit qt`.
- `form.html`, `form_html.py`: the same app as an HTML page, for browser engines. See below.
- `check.py`: passes when Submit was pressed and the last submission answers every question, and no window other
  than the questionnaire's opened while the agent worked, from a log of Hyprland's events that root keeps, out of
  reach of the programs the agent could start; without that log it fails. A window of a class that the toolkit
  file names, or of the questionnaire's own process, such as Chromium's dropdown lists on X11, which have no class,
  is the questionnaire's. A failure names the question: `Question 6 (slider) is at -17; expected at -18`. Per
  question and per kind, it reports whether the answer is right, the changes, the corrections (for a checkbox the
  toggles beyond the options named, for the others every setting but the last, where changes less than 2 s apart
  are one setting, as one `act` call makes them) and the seconds from the previous final answer to its own; for a
  slider, also how it moved. It also reports answers changed on screen after the last submission. Its
  milestones are `first answer`, `all answered correctly`, `first submit` and `last submit`.
- `check_test.py`: `python3 bench/tasks/form/check_test.py` checks the grade, the corrections and the milestones on
  constructed states: right and wrong answers of each kind, no submission, a submission from before the agent's
  start, changes after the last one, a drag, keys after a click, a checkbox ticked by mistake, another window, a
  window of the questionnaire's process, no log of the windows, and the grade of a questionnaire without dropdowns,
  run as `setup.py` runs it.
- `setup.py`: the app, started with its state file and the variant's kinds, its window and its workspace, root's
  log of Hyprland's events, and in `collect()` the app's state, asked of the app's own process, its logs and the
  grade.
- `windows.py`: root's log of Hyprland's events, with the process of each window that opens, which it asks
  Hyprland for.
- `variants`, `prompt.md`, `debrief.md`: the numbers of questions, 25 the default, and what the agent is told.
  `25-no-dropdowns/debrief.md` is the debrief without dropdowns, which `qt-25-no-dropdowns/` links to.

The HTML app is one page, `form.html`, with the same questions, layout and records as `form.py`: checkboxes,
`<input type=range>` sliders with their caption and read-only value, text fields, native `<select>` dropdowns,
which open a popup in every engine, and Submit, in one scrolled column. A slider's pointer moves are `jump` and its
keys `step-forward`, `page-backward`, `start` and the like. `form_html.py` is the process that the launcher starts
and records. It serves the page on 127.0.0.1 under a random path, gives the page the questions of `items.py`,
starts the engine on the page's URL as its child, and quits with it. The page sends it every change and every press
of Submit, in order, and the server keeps the state in its memory, logs it as `form.py` does, and writes it on
SIGUSR1. The engine does not inherit the state's file descriptor.

### trace

Mara is writing a blog post and marks up its figure, a photo, with a brush in her Firefox 157: the prompt asks the
agent to draw a line along a line of the photo, and nothing else. It names no tools and gives no coordinates. Firefox
is started like a user would, on the visible workspace, and moved to the hidden workspace `web`. The user stays on
workspace 1 with the terminal. With `--browser chromium`, Chromium shows the figure instead. The task has one figure,
its variant `river`, a directory with its photo, the line to
trace (`track.json`), the page's texts (`figure.json`) and its prompt (`prompt.md`):

- `river`: a river from above, where it bends through a gorge, 731×600 pixels. The agent draws along
  the left bank where it lies in the shadow of the hill, where the water meets the shore. The waterline is a sharp
  edge between the water and the stones, and the page shows the photo at about 1.5 times its size at 1920×1080.

The photo is not under the repository's MIT licence. `river/photo.jpg` is cropped and scaled down from
[Loreleyblick Maria Ruh 2025](https://commons.wikimedia.org/wiki/File:Loreleyblick_Maria_Ruh_2025.jpg) by
Jörg Braukmann on Wikimedia Commons, and is licensed like it under
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

The task had a second figure, a rack railway, until its photo's licence turned out not to allow redistributing it.
The figure and its published runs were removed.

The task exercises what board does not: precise input along a curve. On the river, one straight drag along the
shadowed bank covers 30% of it and two chords pass, so the task measures aim more than following a curve. `act`'s `path` action presses once and moves
through a line or a spline of points, so one action can draw the whole line. The agent may also draw it otherwise,
with chained paths, Shift+click lines or dots, and the attribution counts how. The photo is scaled to fit the window,
the same on every load, and the page does not scroll.

The page draws with pointer events on a canvas, as a figure editor would: a drag draws a stroke along every pointer
position Firefox reports, a click a dot, and Shift and a click a straight line from where the last stroke ended. Undo
(or Ctrl+Z) takes back the last stroke and Clear removes them all. The brush is 3 photo pixels wide. The panel beside
the photo says all of this, the way an editor shows its tips. Firefox reports one pointer position a frame: the
positions between, which `getCoalescedEvents()` would give, it gives only to a secure context, and the blog is plain
http. Allowing it as one (`dom.securecontext.allowlist`) makes Firefox block the page's own http requests as mixed
content. A stroke thus has a point about every 16 ms, about every second step of the pointer, which along these curves
stays within a tenth of a photo pixel of the pointer's path.

- `vm.nix`: the blog on `blog.example.test:80` with the variant's figure, and Firefox with policies against first-run
  pages.
- `figure.py STATE-DIR TARGET-DIR`: the blog's server and the figure's page. Every change is saved on the server, in
  `strokes.json` (each stroke's kind and its points in photo pixels), and logged with the time, the change and the
  whole drawing in `saves.jsonl`, so the grade comes from the server, not from the screen. The page also logs every
  pointer and key event it gets, its layout after every change (the photo's and the panel's box, the scale,
  `devicePixelRatio` and `mozInnerScreenX/Y`), and each stroke it draws, with its start and end in client pixels and
  its points in photo pixels, in `events.jsonl`.
- `VARIANT/track.json`: the line every second row of the photo, in photo pixels, with its half-width, and the rows
  that the drawing must cover, `required`. The line is measured, not drawn by eye: by eye, the
  river's waterline is easily placed on a neighbouring, brighter edge.
- `river/trace.py PHOTO`, which needs Pillow and NumPy: the waterline, scanned in each row from the open water to the first pixels that differ
  from the water, smoothed with a median over 31 rows, which the few rows where piles of stones or a jetty pull the
  scan inland cannot move, and a mean over as many: the bank is a smooth curve at this scale. The line is a band
  from 10 pixels inland, over the strip of stones between the water and the path, to 2 pixels into the water: a
  stroke along the embankment anywhere on it is on the line. Below row 480 a band of dark rocks of the water's
  colour lies in front of the stones, which some agents read as the waterline, so the band reaches 30 pixels into
  the water there. The rows required are 230 to 480, where the shadow lies on the bank. The line above them, in the
  sun, may be drawn but need not be.
- `check.py [--target DIR]`: measures the drawing against the variant's line. A point is on the line within its
  half-width there plus the variant's slack, in `figure.json`: 5 pixels of the agent's 1280×720 screenshot at the
  default display, 1920×1080, where the page scales the photo to fit, since an agent aims in the screenshot's
  pixels. That is 4.9 photo pixels on the river. It passes when the strokes cover at least 95%
  of the required rows and at most 10% of the drawing's length, relative to the required part's, lies off the line.
  Drawing along the line outside the required rows is neither required nor off it. A failure names the rows left
  uncovered or how much lies off the line and where: `the drawing covers 30% of the waterline; it leaves the
  waterline uncovered at y 262 to 436`. It also reports the mean and largest distance from the line, the strokes of
  each kind and the changes. Its milestones are `first stroke`, `line drawn` and `last change`.
- `attribute.py RUN-DIR | RESULTS-DIR`: who each stroke's outcome is due to, from `mcp.jsonl` and the page's events,
  against the run's variant. It maps each drawing action of `act` (a drag, a click on the photo, a Shift+click, a
  path) from shot pixels to the page as board's attribution does, with the shared code in `bench/actlog.py`, which
  reads actions in every form `act` takes (objects, arrays that start with the name, point pairs) and calls that
  name only their shot, on that shot's window. It finds the stroke the page drew for its press, and classifies the
  outcome: `on the line` (it started and ended where the agent aimed, on the line), `model` (where the agent aimed,
  but partly off the line, or a press beside the photo), `hyprmasq` (the page saw no press, drew no stroke for it,
  or the stroke started or ended more than 6 CSS pixels from where the agent aimed), `not sent` or `unmapped`. For a
  Shift+click line only its end is the agent's. It also counts how the agent drew: the drawing actions of each `act`
  call, the actions of each kind, undos and clears, the largest distance of a stroke from where it was aimed, and
  which strokes did not last to the end, the work the agent took back or redid. It prints a table per run and writes
  `attribution.json`.
- `check_test.py`: `python3 bench/tasks/trace/check_test.py` checks the grade on constructed drawings of a line of
  its own, `testdata/line`, the narrow curve measured for the rack railway's figure that the task had
  (the centre line, one straight line, five and twelve chords, a line beside it, one that stops short, a
  scribble beside a complete line, lines and dots, nothing) and of the river (the waterline, the part in the sun
  alone, a line on the stones and one on the path), the milestones and the server's check of a saved drawing, and
  the attribution on constructed logs: chained drags in one call, a chord across the bend, a stroke that ends far
  from where it was aimed, a press the page never saw, Shift+click lines with Undo, a stroke taken back and drawn
  again, a spline path after a hover path, actions in array form without a window, a refused batch, and results with
  only their text.
- `setup.py`: the profile, Firefox's window and its workspace, and the grade with the page's logs in `collect()`.
  With `HYPRMASQ_BENCH_WAYLAND_DEBUG` set in the driver's environment, Firefox logs its Wayland protocol to
  `vm-firefox.log`.
- `user.js`: no first-run pages, tips or telemetry in Firefox.
- `variants`, `debrief.md`: the figure, `river`, and the debrief, which also asks how the agent drew
  along the curve.

### pano

Mara is writing a blog post and sets the opening view of its panorama in her Firefox 157: the prompt asks the agent
to turn the view until a thing in the photo is in its centre, and to save that view. It names no tools and no keys.
Firefox is started like a user would, on the visible workspace, and moved to the hidden workspace `web`. The user
stays on workspace 1 with the terminal. With `--browser chromium`, Chromium shows the panorama instead. The task has
one panorama, its variant `borkum`, a directory with its photo, the page's texts, the view it starts at and the
target (`view.json`) and its prompt (`prompt.md`):

- `borkum`: the island of Borkum from the top of its lighthouse, all the way round, 4800×601 pixels. The agent
  turns the view to the cargo ship out on the sea, at 73.1° from the photo's left edge and 2.1° wide. The viewer
  starts at 250°, over the beach, with the ship out of sight, 177° to the left and 183° to the right.

The photo is not under the repository's MIT licence. `borkum/photo.jpg` is made from
[360-Grad-Panorama von Borkum](https://commons.wikimedia.org/wiki/File:360-Grad-Panorama_von_Borkum.jpg) by
Thomas Kniess on Wikimedia Commons, and is licensed like it under
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/). `borkum/prepare.py` makes it from the original: it
evens out the sky's brightness where the photo's two edges meet, keeps the rows around the horizon and scales the
photo down.

The task exercises what no other task does: keys that are held for a time. The viewer turns only while an arrow key
is down, 30° a second, or 90° with Shift held as well, and saves its view once S has been down for two seconds, as
its panel says. `act`'s `hold` action keeps a chord pressed for a time, so one action turns the view by a known
angle: the ship is 5.9 s of a plain hold away, more than a hold's 5 s, and 1.97 s of a hold with Shift. A key that
is pressed and released turns the view by next to nothing: `key` holds it for about 5 ms, 0.2°, and each press of
its `repeat` for a millisecond or less, so that 500 of them turn the view by about 15°. A drag turns nothing. So
the task asks for held keys, and `check.py` and `attribute.py` count the keys that were only tapped. The viewer shows 100° of
the panorama, with a scale of the directions above it and a line at its centre.

The view turns by the time between a key's press and its release, as the events' timestamps tell it, not by the
frames the page draws, so a hidden window in the VM, which draws in software, turns as far as a visible one. The page
ignores a held key's autorepeat. Firefox on Wayland gives the repeats as presses that it does not mark as repeats,
so a press of a key that is down counts as one.

- `vm.nix`: the blog on `blog.example.test:80` with the variant's panorama, and Firefox with policies against
  first-run pages.
- `viewer.py STATE-DIR TARGET-DIR`: the blog's server and the viewer's page. The server keeps the view and the saved
  opening view in `state.json`, and logs every view that a turn ended at in `views.jsonl` and every save in
  `saves.jsonl`, with the time, so the grade comes from the server, not from the screen. The page also logs every
  key event it gets, its layout, each turn with how long its key was down and from where to where it turned, and
  each hold of S that saved or was let go too soon, in `events.jsonl`.
- `check.py [--target DIR]`: grades the saved opening view. It passes when the view's centre lies within the
  variant's tolerance of the target, 3° for the ship, counted the shorter way round. At 30° a second that is a hold
  within 100 ms of the right time. The view as it is turned, without a save, is not graded. A failure says how far
  the saved view is from the target and on which side: `the centre of the saved opening view is 8.6° to the left
  of the cargo ship`. It also reports the turns, how many were made with Shift, the keys that were only tapped,
  the time the keys were down, the autorepeats and the saves let go too soon. Its milestones are `first turn`,
  `target centred`, `view saved` and `last change`.
- `attribute.py RUN-DIR | RESULTS-DIR`: what each key that the agent held came to, from `mcp.jsonl` and the page's
  events. For each `hold`, and each key of a `key` action, that an `act` call sent to the task's window, it finds
  the page's press of that key during the call, in order, and compares the time asked with the time the page saw
  the key down. A hold that the page saw for the time asked, within 50 ms, is `held`. One that it saw for another
  time, or not at all, is `hyprmasq`'s. One in a batch that was refused or stopped before it is `not sent`. It
  counts the holds, the chords among them, the keys pressed with `key`, the act calls that held keys and the
  largest difference between a time asked and a time seen. It prints a table per run and writes
  `attribution.json`.
- `check_test.py`: `python3 bench/tasks/pano/check_test.py` checks the grade on saved views at, beside and far from
  the ship, on a view that is not saved and on a target at the photo's edge, the milestones, the server's state
  and the directions it takes, the page's texts and the photo's size, and the attribution on constructed logs:
  holds seen for their time, for another time and not at all, holds of a refused and of a stopped batch, keys
  that were pressed, `hold_key` of Anthropic's tool, keys to another window, repeats that the browser does not
  mark and presses outside a call.
- `setup.py`: the profile, Firefox's window and its workspace, and the grade with the page's logs in `collect()`.
- `user.js`: no first-run pages, tips or telemetry in Firefox.
- `variants`, `debrief.md`: the panorama, `borkum`, and the debrief, which also asks how the agent turned the view
  and chose the times of its holds.

### files

Mara's folder `Project` in Nautilus 50.2.2, GNOME's file manager, on the hidden workspace `files`. It is the file
manager task of the earlier comparison on a laptop, which [laptop/run_files.py](laptop/run_files.py)
runs on a real machine in Nautilus 50.3.1, Omarchy's, with the same folder, prompt and grade. Nautilus is started like
a user would, on the visible workspace, and moved there. The user stays on workspace 1 with the terminal. The prompt
asks the agent to rename `report-draft.txt` to `report-final.txt` and move it into the folder `Archive`, leaving every
other file and folder as it is, in that window only. Only its first paragraph differs from the laptop's, and is the
one of the other tasks: the laptop's says "your desktop tools" and allows the user's focus to be taken if the tools
need it, for Cua Driver, where the VM's names the hyprmasq tools and asks the agent not to disturb Mara.

The task exercises what the others do not: a file manager's grid of icons, its rename popover, and moving a file
between folders, by drag-and-drop, cut and paste or its menus, whichever the agent picks.

- `vm.nix`: Nautilus from nixpkgs and nothing else. It needs a session bus, which alice's systemd user manager runs,
  and finds dconf on it. Without gvfs it has no Network place, and without localsearch no search, which the task does
  not need.
- `setup.py`: the folder, made fresh in `/home/alice/Project` from `START` in `check.py`, Nautilus's window and its
  workspace, root's log of Hyprland's events (the form task's `windows.py`), the watch of the folder, and the grade
  in `collect()`.
- `check.py`: passes when the report is in `Archive` under its new name with its contents unchanged, every other file
  and folder is as it was, with nothing added, and no window of a class other than Nautilus's opened while the agent
  worked, from root's log of Hyprland's events, without which it fails. Nautilus's own dialogs, such as a rename
  conflict, are of its class. The grade compares every path and every file's SHA-256 with the folder it wants, and a
  failure names the path: `missing: Archive/report-final.txt`, `unexpected: report-final.txt`, `changed: notes.txt`.
  `START` is `run_files.py`'s folder. Its milestones are `first change`, `report renamed` (a `report-final.txt` with
  the report's contents anywhere), `report moved` (the report's contents in `Archive` under any name) and `folder
  right`.
- `watch.py`: root's record of the folder, which it reads four times a second, with a line of the time and every
  path's SHA-256 whenever it changed, for the milestones.
- `check_test.py`: `python3 bench/tasks/files/check_test.py` checks the grade on folders it builds: the right
  result, the folder untouched, renamed but not moved, moved but not renamed, copied instead of moved, the report's
  contents changed, other files changed, moved or added, a folder removed, another app's window, no log of the
  windows, and that `START` is the laptop's. It also checks the windows that count and the milestones.

### inkscape

Inkscape 1.4.4 from nixpkgs shows Mara's drawing, `~/Documents/drawing.svg`: a blue rectangle, 200 by 100 px at x=120,
y=120, on a 640×480 page. Inkscape is started like a user would, on the visible workspace, and moved to the hidden
workspace `drawing`. The user stays on workspace 1 with the terminal. The prompt asks the agent to move the rectangle
exactly 2 px to the right, to x=122, and to save the drawing with Ctrl+S.

It is the task that [bench/laptop/run_inkscape.py](laptop/README.md) runs on a real machine for the earlier
comparison on a laptop, with the same drawing and the same task in the prompt, so that the VM's
runs compare with the laptop's. Its first paragraph is the one of the other VM tasks: the agent has the hyprmasq tools
and must not disturb the user, where the laptop's allowed foreground input and focus changes, which Cua Driver needs. The laptop had Arch's Inkscape 1.4.4 as well. The grade is the laptop's, the rectangle's
geometry as saved and no other app's window, and checks besides that the file was saved and that nothing else of the
drawing changed, which the laptop's did not. The user's window differs: a terminal running `top`, the VM's for every
task, where the laptop's was idle.

The task exercises what the others do not: a GTK 3 drawing app with a canvas, a precise number in a toolbar or a
nudge by keyboard, and a save that only the file shows.

- `vm.nix`: Inkscape and the task's files.
- `drawing.svg`: the drawing, which `run_inkscape.py` copies as well.
- `check.py`: passes when the drawing was saved over itself, its rectangle's bounding box is x=122, y=120, 200 by
  100 px within 0.01 px, its transform included, and nothing else of the drawing changed, and no window of another
  class than Inkscape's opened while the agent worked, from `/tmp/hyprmasq-bench-events.log`. What Inkscape adds when
  it saves, the attributes of its namespaces, the root's `version` and `id`, its view of the page and an empty `defs`,
  is no change. Another element, another page size, another fill, stroke or style of the rectangle, or a style,
  opacity or transform of the whole drawing on its root is one. Inkscape's own `--query-all` reads the
  saved rectangle too, as the laptop's grade does, and the run fails when the two disagree. A failure names what is
  wrong: `drawing.svg was not saved: it is as it was`, `saved rectangle geometry [124.0, 120.0, 200.0, 100.0],
  expected [122.0, 120.0, 200.0, 100.0]` or `the rectangle's fill is '#ff0000'; it was '#3478c6'`. It also reports
  the version of Inkscape that saved the file and whether the window's title showed unsaved changes at the end. Its
  milestone is `drawing saved`, the time of the last save.
- `check_test.py`: `python3 bench/tasks/inkscape/check_test.py` checks the grade on saves as Inkscape writes them: a
  correct one, the move as a transform or with the fill as a style, an unsaved change, wrong positions, a changed
  fill, stroke, opacity or corner radius, another element, another page size, a renamed rectangle, a broken file,
  Inkscape reading the geometry otherwise, and the windows that opened.
- `setup.py`: Mara's drawing, Inkscape's window and its workspace, and the grade with the saved drawing in
  `collect()`.
- `prompt.md`, `debrief.md`: what the agent is told.

### stock

A stock check, a long list in one of several UI toolkits, on the hidden workspace `stock`. It is started like a user
would, on the visible workspace, and moved there. The user stays on workspace 1 with the terminal. The prompt asks
the agent to type a name into the "Checked by" field, to go through the whole list and tick every entry that carries
the red tag "damaged", except one that the end of the list says was tagged by mistake, and to type the number of
entries it ticked into a field at the end and press Submit there, in that window only. The prompt does not tell how
many entries are tagged.

The task measures how an agent gets through something long. The other tasks scroll little: the form is two or three
pages with something to do in every row. Here the list is about twenty pages and the work is sparse, so that most
of a run is moving through the list without missing a row. It exercises what the others do not: many page scrolls
in a row, a header that stays while the list scrolls under it, a text field in that header that keeps the keyboard
focus and its blinking cursor through the whole run, rows that look alike, finding the end of a list, and going back
to a place far up.

The window has two parts:

| Part | What it shows |
| --- | --- |
| Header, which stays | The title, the "Checked by" field and how many entries are ticked, such as `3 entries ticked` |
| List, which scrolls | Ten aisles with a heading each, `Aisle 1` to `Aisle 10`, and under each a tenth of the entries. After the last entry a line `Entry 224 was tagged by mistake.`, the "Damaged in total" field and Submit |

An entry is a row with its number, a name, a shelf code, a quantity, a place for the tag and a checkbox "Checked".
About one entry in six has a note of two or three lines under its row and one in twenty a small picture, so the rows
are not all of one height. No two entries share a name. Thirteen entries are tagged, at places that depend on the
number of entries alone and that no toolkit's pages were looked at for: entry 3, on the first screenful, two in a
row at about 30 % of the list, the first entry of the sixth aisle, right under its heading, the last entry, and
eight more spread between. The one that the end of the list takes back is in the middle, so an agent that ticked it
on its way down goes back for it. Twelve entries end ticked.

The task's variants are the number of entries, a multiple of 10 from 60 to 400: 400 by default, which is the
benchmark's, and 80 for a quick probe. A variant `N` runs the GTK 4 app, and `TOOLKIT-N` the app of
`toolkits/TOOLKIT.nix`, such as `qt-400`. Each toolkit's app is the same list, with the same entries, records and
state, and `check.py` grades them alike. With 400 entries at 1920×1080 the list is about 20 pages in GTK 4, 23 in
GTK 3, 18 in Qt, 22 in Tk and 18 to 19 as an HTML page.

| Variant | The app |
| --- | --- |
| `400`, `80` | GTK 4 (`stock.py`) |
| `gtk3-400`, `gtk3-80` | GTK 3 on Wayland (`stock_gtk3.py`) |
| `qt-400`, `qt-80` | Qt 6 on Wayland (`stock_qt.py`, PySide6) |
| `tk-400`, `tk-80` | Tk, on X11 through XWayland (`stock_tk.py`) |
| `electron-400`, `electron-80` | The HTML page (`stock.html`) in Electron, in a window of its own |
| `firefox-400`, `firefox-80` | The HTML page in the user's Firefox, in a tab |
| `chromium-400`, `chromium-80` | The HTML page in the user's Chromium, in a tab |

The browsers are toolkits of this task and not the run's `--browser`, so that one dispatch runs every variant. The
task has no `browsers` file. The window's title is "Stock check", with the browser's name after it in Firefox and
Chromium.

- `vm.nix`: the app of the variant's toolkit (`hyprmasq-bench-stock STATE-DIR COUNT [STATE-FD]`) and the number of
  entries from the variant, and for the `firefox` and `chromium` toolkits the browser's policies, as in the tasks
  with a browser. Its comment says what every toolkit's app must do.
- `toolkits/`: a file per toolkit that builds its app. `toolkits/html/` has what the three HTML toolkits share: the
  Electron app, the command lines of the browsers and Firefox's `user.js`.
- `items.py`: the entries, the tagged ones and the one taken back, for the apps and the grade. Everything comes
  from the entry's number and the count, so every run lists the same.
- `record.py`: what every port keeps in its memory and writes, as the form task's apps do. Every tick and every
  change of a field is logged with the time to `events.jsonl`, and every press of Submit with the state then to
  `submissions.jsonl`. On SIGUSR1 the app writes its state to its file descriptor 3, a file that only root can
  open, which root opened and passed to it at its start. The grade reads that file, so that only the app's own
  widgets decide it. The apps also tell it where the list is scrolled to whenever that changes. Each place goes to
  `views.jsonl` with the time, the offset, the height in view and the list's whole height, which shows afterwards
  how far each scroll moved and what the agent can have seen. Each time the end of the list comes into view is an
  event of the state.
- `stock.py`, `stock_gtk3.py`, `stock_qt.py`, `stock_tk.py`: the app in each toolkit, plain widgets in a scrolled
  container and no list view that makes its rows as they come into view. The wheel scrolls the list wherever the
  pointer is over it.
- `stock.html`, `stock_html.py`: the same list as an HTML page whose header sticks to the top while the page
  scrolls as a whole. `stock_html.py` is the process that the launcher starts and records. It serves the page on
  127.0.0.1 under a random path, starts the browser on it as its child, and quits with it. The page sends it every
  tick, change and press of Submit, in order, and where it is scrolled to at most every 100 ms.
- `check.py`: passes when Submit was pressed and its last submission has "Checked by" as asked, where spaces around
  it do not count, exactly the twelve entries ticked, and 12 as the total, and no window other than the stock
  check's opened while the agent worked, from a log of Hyprland's events that root keeps (the form task's
  `windows.py`). Without that log it fails. A failure names what is wrong, with up to eight entries of a kind:
  `2 damaged entries are not ticked: 36, 400`, `Entry 224 is ticked, which the end of the list says was tagged by
  mistake` or `1 entry is ticked without a tag: 37`. It also reports the entries missed and ticked without a tag,
  the ticks and how many of them cleared a box, whether the end of the list came into view, and what is on screen
  when that differs from the last submission. Its milestones are `first tick`, `all damaged ticked`, the first time
  the ticks on screen were the twelve, `end in view`, `last tick`, `first submit` and `last submit`.
- `check_test.py`: `python3 bench/tasks/stock/check_test.py` checks the entries and the tags at every length, the
  grade and the milestones on constructed states, and `record.py` together with the grade as `setup.py` runs it.
- `setup.py`: the app, started with its state file, its window and its workspace, root's log of Hyprland's events,
  and in `collect()` the app's state, asked of the app's own process, its logs and the grade. A run's directory gets
  `vm-stock-state.json`, `vm-stock-events.jsonl`, `vm-stock-submissions.jsonl` and `vm-stock-views.jsonl`.
- `variants`, `prompt.md`, `debrief.md`: the variants, what the agent is told, and a debrief that asks how it moved
  through the list and whether it was sure it had seen every entry.

The task sets no limits of its own. A run has the agent's 1800 s of `--timeout` and no budget of tool calls unless
`--max-calls` or `--task-max-calls` gives one. A sweep of twenty pages with a page scroll and a model's turn each
takes two to three minutes.

### steer

Mara is stuck on a small browser game, Ferry, in her Firefox: the prompt asks the agent to take the ferry up the river
and moor it at the berth, and says that the game's panel tells how it is played. It names no tools and no keys.
Firefox is started like a user would, on the visible workspace, and moved to the hidden workspace `web`. The user
stays on workspace 1 with the terminal.

The task asks for what the other tasks do not: input that goes on while the agent looks. The game has two keys:

- While the right arrow is held, the engine runs and the ferry moves up the river. Once the key is let go, the
  current carries the ferry back to the jetty, the whole river in two seconds.
- Space throws the line, which moors the ferry if its mast is in the berth at that moment. A line thrown on the
  river anywhere else falls short and fouls the propeller, which ends the approach.

The river has eight stretches before the berth, each with a speed of its own, drawn anew for every approach from the
jetty. The way to the berth takes between 38 and 80 seconds, and no approach tells how long the next one takes. In
the berth the water is slack and the ferry crosses it in 18 seconds. Beyond the berth lies a weir: a ferry that
reaches it runs aground. A ferry that ran aground, or whose line fouled its propeller, is carried back to the jetty
and starts again there with a new press of the key.

A line that fell short without a cost would let an agent throw it several times a second until it holds, without a
look at the river, which the first runs of the task showed two models do. And the berth is short beside what the
ways to it differ by, so a line thrown by the clock alone, at the best time after the jetty, finds the ferry in the
berth on fewer than half of the approaches. The agent has to see the ferry there.

So the key stays down for 38 seconds or more while the agent takes screenshots to see where the ferry is, and Space
comes once, while the key is still down or right after it is let go. `macro` holds a key across calls, and `act` sends the
Space beside it. One `act` call lasts at most 30 seconds, of which holds fill at most 24, and the time a
model takes between two calls carries the ferry back to the jetty: `act` alone cannot moor it. A run with
`--mcp-args=--macro=false`, which takes the `macro` tool away, shows what agents do without it.

The page works the ferry's place out from the times of the key events, not from its frames or timers, so that the
game runs the same however often the browser draws, also on a hidden workspace.

- `vm.nix`: the game on `games.example.test:80`, and Firefox with policies against first-run pages.
- `ferry.py STATE-DIR`: the game's server and its page. The page saves the game after every change of an approach,
  and every 25 units of an approach's way with how far it got, in `state.json`: each of the last 100 approaches from
  the jetty with its start, the seconds its way to the berth takes, how far it got and how it ended, the count of
  the approaches before them in `earlier`, the lines that fell short, and the mooring. Every save goes to
  `saves.jsonl` with the time, so the grade comes from the server, not from the screen. The page also logs its
  layout and each key event with the ferry's place in `events.jsonl`. It takes no key before the saved game has
  loaded.
- `check.py`: passes when the ferry is moored. A mooring counts only if the game could have reached it: the mast in
  the berth, and the approach it ended no shorter than the fastest way to the berth. A failure says how the
  approaches went: `the ferry is not moored at the berth; 3 approaches: 1 swept back, 1 aground, 1 fouled, the
  farthest to 900 of 800`. It also reports the approaches, how many the current swept back, how many ran aground and
  how many a line fouled, the lines that fell short, how long the last approach took, how long the ferry had been in the berth when the line was thrown, and
  whether the engine was running then. Its milestones are `first approach` and `moored`.
- `check_test.py`: `python3 bench/tasks/steer/check_test.py` checks the grade on constructed games (a mooring, one
  after failed approaches, a ferry that never left the jetty, approaches without a mooring, a mooring sooner than the
  river allows and one outside the berth), the milestones, and the server's check of a saved game.
- `setup.py`: the profile, Firefox's window and its workspace, and the grade with the page's logs in `collect()`:
  `vm-steer-state.json`, `vm-steer-saves.jsonl` and `vm-steer-events.jsonl`.
- `user.js`: no first-run pages, tips or telemetry in Firefox.
- `prompt.md`, `prompt-comparison.md`, `debrief.md`: what the agent is told, and a debrief that asks how it kept the
  engine running while it watched and how it decided when to throw the line.

The task sets no limits of its own. A run that moors on its first approach takes about a minute of the game's time
and a screenshot every few seconds of it, and each approach that fails about as much again.

## Adding a task

A task is a directory under `tasks/` with a NixOS module (`vm.nix`, which `default.nix` imports for the task
it is given), a `setup.py` for `vm.py`, a `prompt.md`, a `prompt-comparison.md`, its tool-neutral wording for
`--prompt comparison`, and a `debrief.md`, a `browsers` file if it takes Chromium in place of Firefox
(`--browser`), and, if it comes in variants, a `variants`
file, in which a line `NAME default` names the variant a run takes without `--variant`. `setup.py` defines `prepare()`,
which returns the address of the agent's window, and `collect()`, which returns `check` with `passed` and
`failures` and `events` with VM times that `report.metrics()` turns into milestones. It may define
`HYPRLAND_ENV`, variables for Hyprland's environment and so for the apps it starts, and `during(stop)`,
which runs in a thread while the agent works, until the `threading.Event` is set: the user's own activity.
