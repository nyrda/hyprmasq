# Comparisons with other computer-use tools

hyprmasq beside [Cua Driver](https://github.com/trycua/cua) 0.79.0,
[computer-use-linux](https://github.com/agent-sh/computer-use-linux) 0.7.59 and
[hypruse](https://github.com/IlyasKhallouki/hypruse) 0.16.0 on the same 16 desktop tasks (November 2026 snapshot,
hypruse rerun on 1 December 2026 and Cua Driver on 20 December 2026, Hyprland 0.57.2, GPT-6.2 Sol and Claude Opus 5.5
with Claude Code's `ToolSearch`, at medium effort) while the user worked in their own window. `hyprmasq`, Cua Driver and
hypruse ran in rootless GPU containers on the same host, while `computer-use-linux` ran in KVM VMs because on Hyprland
its pointer uses kernel `/dev/uinput`: on that host for Sol, and on a second host for Opus.

> [!NOTE]
> The runs below use hyprmasq's own 16-task benchmark. For an external task suite and grader, see
> [CuaDriverBench on Omarchy](comparison-cua-driver-bench.md), where hyprmasq's author ran unmodified hyprmasq 0.5.1
> beside Cua Driver 0.62.1 locally inside Scale AI's
> [CuaDriverBench-AgentEnv](https://huggingface.co/spaces/earakely-scale/CuaDriverBench-AgentEnv) harness on Omarchy
> 4.5 across Claude Sonnet 5.5 and GPT-6.2 Sol (120/120 vs 93/120 on the canonical 60-trial Omarchy suite, plus 20/20
> vs 6/20 on 40 author-added MB-10/11 background trials, with Cua Driver taking 1.7× the standard-suite median wall
> time and 2.3–3.7× the median cost at provider API list prices).

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium,v3-failures scorecard -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/scorecard-dark.svg">
  <img alt="Per tool and agent: the pass rate as a dot on its 95 % interval, the runs that left the user&#x27;s view alone as a bar, the runs that failed because of the tool, and the time and cost as multiples of hyprmasq&#x27;s." src="comparison/scorecard.svg">
</picture>
<!-- /render -->

- **The user:** hyprmasq left the user's view alone in all 192 runs, with 0 lost characters in Forgejo. The other three
  took focus on half or more of their passed runs (Cua Driver 92/161, computer-use-linux 131/181, hypruse 164/187) and
  dropped user typing in Forgejo.
- **Runs passed:** hyprmasq passed 190/192 (96/96 Sol, 94/96 Opus). With Sol, hyprmasq (96/96), computer-use-linux
  (96/96) and hypruse (95/96) are ahead of Cua Driver (82/96). With Opus, hyprmasq (94/96) and hypruse (92/96) are ahead
  of Cua Driver (79/96), and computer-use-linux (85/96) overlaps both.
- **Time and cost:** the other container tools took **1.3–1.7×** as long (hypruse `1.29–1.38×`, Cua Driver
  `1.30–1.72×`), and `computer-use-linux` **1.6–2.1×** in KVM VMs against hyprmasq in containers, at **1.8–4.8×** the
  cost (`$0.08` Sol / `$0.28` Opus median for hyprmasq vs `$0.17–$0.20` / `$0.46–$1.12`).

hyprmasq's author ran the benchmark and developed hyprmasq against these tasks. See [Method](#method) for setup
effects, statistical notes, rule changes and [all runs](comparison/data).

## Working in the background

Each tool handles the background differently, so read this as what each design costs a user who keeps working, not as a
defect. Every agent was told foreground input and focus changes were allowed when its tool needed them.

- **hyprmasq** gives each window its own input, so clicks and drags never touch the user's pointer or focus.
- **Cua Driver** has background routes and falls back to the foreground where an app refuses them. Since 0.77 its
  default tools reach only windows that are on screen, so it ran with its full tool list (`--legacy-mcp`).
- **hypruse** runs in its default automatic background mode, sending keys and accessibility clicks in the background
  while refusing the pointer there (falling back via `background=false` or `focus_window`). It also offers a strict
  `HYPRUSE_BACKGROUND=1` mode that refuses its own foreground and pointer actions to avoid stealing focus (launched
  apps can still take focus), at the cost of not being able to perform pointer-only tasks.
- **computer-use-linux** has an opt-in Hyprland background mode (`COMPUTER_USE_LINUX_HYPRLAND_BACKGROUND=1`) for
  screenshots (`grim -T`) and keys (`sendkeystate`), which the benchmark enabled, plus AT-SPI element actions. Its
  pointer is the user's own via `/dev/uinput`.

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium user-view -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/user-view-dark.svg">
  <img alt="Per tool: the passed runs that took the focus from the user, the median seconds the focus was away, and the Forgejo runs that lost some of what the user typed meanwhile." src="comparison/user-view.svg">
</picture>
<!-- /render -->

**View left alone** means no window opened on the user's workspace, the workspace did not switch and the focus never
left the user's window. **Focus away** is the median across all passed runs (including zeros): Cua Driver took focus on
92 of 161 passed runs (57.1 %), so its overall median lands at 23 s while its median across the 92 runs that took focus
is 46 s (against 43 s for computer-use-linux and 43 s for hypruse). In Forgejo, where the user types notes in their own
window meanwhile, hyprmasq kept the notes intact in **12/12** runs (0 lost characters), against **9/12** for Cua Driver
(44 lost), **7/12** for hypruse (46 lost) and **7/12** for computer-use-linux (83 lost). 35 of the 36 other-tool Forgejo
runs interrupted the user at least once, and typing is lost whenever a focus switch catches them mid-line rather than
during the 6 s pause between lines.

## What a run costs

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium usage -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/usage-dark.svg">
  <img alt="Per tool and agent: the median cost of a run in dollars, its median number of requests to the model and its median peak context in thousands of tokens." src="comparison/usage.svg">
</picture>
<!-- /render -->

- **Cost:** median `$0.08` Sol / `$0.28` Opus for hyprmasq, against `$0.17–$0.20` Sol and `$0.46–$1.12` Opus for the
  other three (`1.8–4.8×` by per-unit geometric mean).
- **Round trips:** `9.5` Sol / `13` Opus median requests for hyprmasq (batched `act` calls returning changed crops)
  against `16.5–22` Sol and `16–21.5` Opus for the others.
- **Peak context:** `20.1k` Sol / `26.4k` Opus for hyprmasq against `34.2k–50.9k` Sol and `37.4k–112.3k` Opus for the
  others, with 0 history compactions across all 768 runs.

<details><summary>Totals, first-request tokens and round-trip details</summary>

- **Total cost over 96 runs per agent:** hyprmasq `$8.7` Sol / `$28.1` Opus, hypruse `$17.0` / `$55.2`, Cua Driver
  `$21.2` / `$113.4`, computer-use-linux `$22.3` / `$149.7`.
- **First request (tool schemas and skills):** hyprmasq `10.5k` Sol / `3.6k` Opus, hypruse `10.4k` / `4.5k`, Cua
  Driver `13.6k` / `10.6k`, computer-use-linux `16.4k` / `15.0k`. Both harnesses defer MCP tool schemas: Codex through
  its tool search, Claude Code through `ToolSearch`, which loads a tool's schema mid-run when the agent first needs it.

</details>

## Task by task

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium,v3-failures unit-grid -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/unit-grid-dark.svg">
  <img alt="Every task against every tool: a square per run, of 12 per tool, coloured as passed, failed by the agent&#x27;s mistake, failed by the tool&#x27;s fault or failed with the reviewers unable to settle why, and each tool&#x27;s typical time for the runs it passed on one axis." src="comparison/unit-grid.svg">
</picture>
<!-- /render -->

- **Time:** hyprmasq was fastest on 15 of 16 tasks (`23.9–90.6 s`). Cua Driver was faster on the Qt form without
  dropdowns (`33.4 s` vs `59.0 s`), setting fields and checkboxes directly through AT-SPI.
- **Runs passed:** with 6 runs per agent, most differences are within the noise. The 95 % Wilson intervals separate
  against hyprmasq on two tasks, both in hyprmasq's favour:
  - **Label a photo, drag and drop · Firefox:** hyprmasq 6/6 vs Cua Driver 0/6 (both agents).
  - **Form with dropdowns · Qt:** hyprmasq 6/6 vs Cua Driver 0/6 (Sol).

## Why runs failed

Two independent reviewers (Claude Fable 5.2 and GPT-6.1 Sol) read every failed run of the 768 runs above without
seeing each other's verdict or any pass rate, agreeing on **44 of 49** failures (5 disagreements became `unclear`).

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium,v3-failures attribution -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/attribution-dark.svg">
  <img alt="Each tool&#x27;s failed runs as counts: failed by the model&#x27;s mistake, failed by a problem of the tool, and unclear, for the apps and for the tasks where an image has to be read." src="comparison/attribution.svg">
</picture>
<!-- /render -->

No failure of hyprmasq, hypruse or computer-use-linux was traced to the tool under the review rubric. Firefox's HTML5
drag-and-drop board accounts for 12 of Cua Driver's 19 tool problems, Qt dropdown clicks for 6 and Thunderbird's account
form for the last.

<details><summary>Each tool's failures</summary>

- **hyprmasq (2/192 failed, both model mistakes):** Opus drew Chromium's river trace off the waterline twice, and
  hyprmasq drew each stroke where Opus asked. Sol passed 96/96.
- **computer-use-linux (11/192 failed, all model mistakes):** Opus had 10 river-trace drifts using straight-segment
  drags (6 Chromium, 4 Firefox) and 1 Qt dropdown run where AT-SPI toggles on the list items never committed the combo
  boxes. Sol passed 96/96.
- **hypruse (5/192 failed, all model mistakes):** Opus gave up on Forgejo's file upload after its picker interrupted the
  user's typing, left Inkscape's drawing unsaved, dropped one Chromium board label 24 px off its part and drew Chromium's
  river trace off the waterline. Sol put one Firefox board label on the fan headers beside its part. Firefox's HTML5
  drag-and-drop board, all 8 tool problems of hypruse 0.15.1, passed 12/12 with 0.16.0's paced drags.
- **Cua Driver (31/192 failed: 19 tool problems, 7 model mistakes, 5 unclear):** 12 tool problems are Firefox's HTML5
  drag-and-drop board (0/12, background drags reported as sent without moving a label while foreground routes were
  refused), 6 are Sol on the Qt form with dropdowns (0/6), where clicking closed combo-box items by accessibility token
  returned `selected: true` without committing (Opus's 3 failed Qt runs did the same and split the reviewers), and 1 is
  Opus on Thunderbird, where typing into the account form's elements reported success while the fields stayed empty and
  the foreground was refused (a second such run split the reviewers). The 7 model mistakes are 4 river-trace drifts (3
  Opus in Firefox, 1 Sol in Chromium), 1 Firefox board label dropped on no part (Sol), and 2 Forgejo runs where Opus
  stopped to ask for permission after the browser tools refused to attach, with a working typing route untried. A
  third such Forgejo run, whose read-back did not show the text it had typed, split the reviewers.

</details>

## Method

Every tool ran the same 16 [benchmark](benchmarks.md) tasks with the same tool-neutral prompt, its documented setup,
`--user-reply` on Forgejo and 6 runs per task and agent. Details are folded below.

<details><summary>Known effects of the setup</summary>

- **Benchmark overlap:** hyprmasq was developed against these 16 tasks (the benchmark is both the development set and
  the test set).
- **Design goals:** the user works in their own window throughout, which is hyprmasq's goal and not hypruse's or
  computer-use-linux's (both document pointer input in the foreground).
- **Against Cua Driver:** 6 of the 16 tasks are image tasks, 4 run in Firefox (where its foreground route is refused
  and its browser tools do not apply), its guide calls Hyprland experimental, and Chromium starts without remote
  debugging (tested separately under Side checks).
- **For Cua Driver:** running on the host GPU kept its AT-SPI walks fast (median 170–174 ms, 0 first walks cut, 27 of
  2,142 walks cut by time budget), its default cursor overlay stayed on, and hidden Chromium screenshots stayed fresh.
- **Cua Driver's tool list:** since 0.77 a bare `cua-driver mcp` lists packed `apps` and `computer` tools on Linux.
  `apps` selects only an app with a window on a shown workspace, and every task here has its window on a workspace the
  user is not looking at, so an agent cannot reach it with them. Cua Driver ran with `cua-driver mcp --legacy-mcp`, its
  full tool list, which 0.56.0 listed by default and which its skill is written for.
- **Containers vs KVM VMs:** `computer-use-linux` requires `/dev/uinput` for Hyprland pointer input, so it ran in KVM
  VMs rather than rootless GPU containers: 3 × 2-core VMs on the same Ryzen 7 5800X3D host for Sol, and 2 × 2-core VMs
  on a second host (Ryzen 5 5600X) for Opus. Its times (marked `†`) include KVM and software-rendering overhead, its Opus
  times a different machine too, and slower redraws may add screenshots and tokens.
- **Opus with `ToolSearch`:** Claude Code loads MCP tool schemas on demand by default, and the Opus runs above do too.
  An earlier version of this page ran Opus with every schema sent eagerly, as the harness's `--tools` flag had left
  `ToolSearch` out. Those runs stay in [the data](comparison/data) as `v3-eager-*`. With `ToolSearch`, the same tools
  cost `1.12–1.21×` as much per task (`0.89×` for Cua Driver 0.56.0, whose 65 tools dropped its first request from
  `61.7k` to `9.7k` tokens), because the schemas arrive mid-run as uncached tokens with extra search turns.
- **Run order, host load and API stalls:** hyprmasq and Cua Driver were interleaved round by round while later runs ran
  sequentially on the same host, spanning two days of API variance. hypruse 0.16.0's 192 runs ran on 30 November and 1
  December on that host, on container slots of their own, with a guard pausing them whenever another benchmark job ran
  there, and Cua Driver 0.79.0's 192 runs on 20 December, Sol and Opus side by side in 2 containers each. 31 early
  hyprmasq container runs overlapped 1–2 outside bench VMs (~1.01–1.04× wall time), and 3 active Codex runs hit
  multi-minute API stalls (143–964 s) that medians shield but published ranges reflect.
- **Measurement limits:** `desktop_input_to_user_window` and `desktop_shortcuts` in the numbers table are instrumented
  from Cua Driver's logs only. Net cursor displacement compares start and end pointer position, so Hyprland's
  `focuswindow` warping the pointer back can record 0 px even when a run moved it.

</details>

<details><summary>Tasks, tools and statistical notes</summary>

- **Tasks:** 8 desktop apps (GTK 4 and Qt forms with and without dropdowns, Nautilus, Inkscape, Thunderbird, Forgejo
  with a concurrent user typing notes) plus 4 web tasks (board HTML5 drag-and-drop, board custom pointer drag, Calc,
  river trace) in both Firefox and Chromium. [bench/tasks](../bench/tasks) has every prompt and checker.
- **Tools:** `hyprmasq` (v0.5.0 plus the pre-release compact array `act` schema), Cua Driver 0.79.0 with its skill, its
  full tool list (`--legacy-mcp`) and `--grant existing-profile` on Chromium, `hypruse` 0.16.0 with `mcp` 2.3.0 (the
  version its `uv.lock` resolves) and its default inline-image screenshots for both agents, and `computer-use-linux`
  0.7.59 with its skill and `COMPUTER_USE_LINUX_HYPRLAND_BACKGROUND=1`.
- **Agents and desktop:** Claude Opus 5.5 (Claude Code 2.1.330, with `ToolSearch`) and GPT-6.2 Sol (Codex 0.170.0),
  both pinned and at medium effort, on Hyprland 0.57.2 with the Omarchy configuration at 1920×1080. Every task workspace is shown until
  settled before a run starts.
- **Reading the numbers:** The [rules](../bench/comparison-series-v3.json) define the analysis. Time runs from agent
  start to end. A time ratio is the geometric mean over tasks of a tool's median over hyprmasq's, within each agent, on
  tasks where both passed at least 3 of 6 runs (hypruse `1.29×` Sol / `1.38×` Opus, Cua Driver `1.30×` / `1.72×`,
  computer-use-linux `2.13×` / `1.64×` in KVM VMs). Pooled 96-run Wilson intervals treat runs as independent even when
  failures cluster by task, and per-unit intervals have no multiplicity adjustment. Costs count every run at provider
  API list prices (cache reads at cache-read price). Peak context is the largest single request.

</details>

<details><summary>Rule changes and excluded runs</summary>

Post-start adjustments are logged in [the benchmark rules](../bench/comparison-series-v3.json):

- **Forgejo `--user-reply`:** forwarded `--user-reply` for Forgejo's broad OAuth consent prompt (superseding 24 early
  Forgejo runs without it, and disabled on all other tasks for the container tools so stalled drag-and-drop runs
  received no nudge), and fixed completion matching to ignore negated mentions of `Done`.
- **Board SATA target box:** merged two adjacent top SATA port boxes in `bench/tasks/board/regions.json` partway
  through. Earlier runs were not re-graded (the earlier headline's 2 hyprmasq Opus misses on Chromium stay failures).
- **Tool setup and load fixes:** superseded the initial 192 `hypruse` runs (`185/192`: 95/96 Sol, 90/96 Opus, where
  `--user-reply` had fired on Firefox drag-and-drop and `mcp 2.3.0` stripped refusal messages) with a clean series
  pinning `mcp 1.30.0`, `file`-mode screenshots for Claude Code and Forgejo-only `--user-reply`. Replaced 8 Cua Driver
  Firefox runs hit by a severe outside host load spike, added a 32-run hyprmasq KVM calibration round and the 384-run
  `ToolSearch` rerun, and recovered 238 clean `ToolSearch` container runs on the Ryzen 7 5800X3D host that repeated in
  fixed tool order only because an idle desktop VM tripped the external-QEMU guard.
- **hypruse 0.16.0 and `ToolSearch`:** reran hypruse with 0.16.0 for Sol and for Opus with `ToolSearch` (192 runs),
  without the `mcp 1.30.0` pin (0.15.3 made refusals reach the agent on `mcp` 2) and with inline-image screenshots for
  both agents, as its README now says. Its Opus with eager schemas was not rerun. The Opus rows then became the
  `ToolSearch` runs for every tool, whose 36 failures went to the same two reviewers. The earlier headline, its
  verdicts and hypruse 0.15.1's runs stay in [the data](comparison/data).
- **Cua Driver 0.79.0:** reran Cua Driver's rows with its release 0.79.0 (192 runs) on the same source, prompt,
  models and pinned harnesses, with its full tool list as above. Its 31 failures went to the same two reviewers. The
  0.56.0 runs (`161/192`: 83/96 Sol, 78/96 Opus) and their verdicts stay in [the data](comparison/data).
- **Excluded runs and overrides:** alongside the 1,628 published runs, [the exclusion log](comparison/data/v3-exclusions.json)
  records all 24 individual excluded runs (2 Cua Driver Forgejo runs during an outside QEMU process, 8 Cua Driver
  Firefox runs during the host load spike, 1 hypruse Forgejo run hit by the negated-`Done` bug, 2 OAuth-revoked
  hyprmasq `ToolSearch` runs, 2 Cua Driver Qt runs interrupted before shutting down the idle desktop VM, 4 hypruse
  0.16.0 Chromium runs that shared the host with another benchmark job, and 5 Cua Driver 0.79.0 runs while another
  job's benchmark VMs ran on the host), with each excluded run's outcome and replacement. Checking every passed run
  against the prompt-violation rules, the 187 of hypruse 0.16.0 and the 161 of Cua Driver 0.79.0 included, yielded 0
  overrides.

</details>

<details><summary>Side checks</summary>

Both side checks ran with Opus on eager MCP schemas, so they compare with the earlier headline's runs (`v3-eager-*`),
the first with Cua Driver 0.56.0.

- **Cua Driver with a debugging port:** starting Chromium with `--remote-debugging-port=0` on the 5 Chromium tasks
  raised Cua Driver 0.56.0 from 57/60 (95 %) to **60/60 (100 %)** and lifted view left alone from 10/60 to 31/60 (18/18
  for Opus on board and trace), though Forgejo still took focus on all 12 runs and dropped user typing on 4 of 12. Wall
  times (1.91–1.97× hyprmasq) and costs (2.73–4.56×) stayed similar.
- **hyprmasq in KVM VMs:** one full round of hyprmasq (32 runs, `n = 1` per task and agent) in the exact same
  3 × 2-core KVM VM setup as `computer-use-linux` passed **32/32 (100 %)** at a per-unit geometric mean of **1.03×
  (Sol)** and **1.07× (Opus)** of its container wall time (1.06× and 1.11× tool time). Because hyprmasq does not walk
  AT-SPI trees, its small VM overhead does not measure the VM cost for AT-SPI-heavy tools.

[The numbers](comparison-numbers.md#side-checks) have both tables.

</details>

## More

- [All the numbers](comparison-numbers.md): every table behind this page, per task, tool and agent.
- [The tasks on macOS](comparison-macos.md): OpenAI's and Claude's computer use and Cua Driver on a Mac, beside
  hyprmasq in the VM.
- [CuaDriverBench on Omarchy](comparison-cua-driver-bench.md): hyprmasq 0.5.1 beside Cua Driver 0.62.1 inside Scale AI's
  AgentEnv harness on Omarchy 4.5.
- [The data](comparison/data): every published run and both reviews of every failed run above.
