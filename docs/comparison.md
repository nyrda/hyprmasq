# Comparisons with other computer-use tools

hyprmasq beside [Cua Driver](https://github.com/trycua/cua) 0.83.0,
[computer-use-linux](https://github.com/agent-sh/computer-use-linux) 0.7.73 and
[hypruse](https://github.com/IlyasKhallouki/hypruse) 0.17.0 on the same 16 desktop tasks (22 and 23 December 2026,
Hyprland 0.57.2, Claude Opus 5.6 and GPT-6.3 Astra at medium effort) while the user worked in their own window.
`hyprmasq`, Cua Driver and hypruse ran in rootless GPU containers, on one machine within each round, while
`computer-use-linux` ran in KVM VMs because on Hyprland its pointer uses kernel `/dev/uinput`. hyprmasq ran a day after
the others, see [Method](#method).

> [!NOTE]
> The runs below use hyprmasq's own 16-task benchmark. For an external task suite and grader, see
> [CuaDriverBench on Omarchy](comparison-cua-driver-bench.md), where hyprmasq's author ran unmodified hyprmasq 0.5.1
> beside Cua Driver 0.62.1 locally inside Scale AI's
> [CuaDriverBench-AgentEnv](https://huggingface.co/spaces/earakely-scale/CuaDriverBench-AgentEnv) harness on Omarchy
> 4.5 across Claude Sonnet 5.5 and GPT-6.2 Sol (120/120 vs 93/120 on the canonical 60-trial Omarchy suite, plus 20/20
> vs 6/20 on 40 author-added MB-10/11 background trials, with Cua Driver taking 1.7× the standard-suite median wall
> time and 2.3–3.7× the median cost at provider API list prices).

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium,v4-failures scorecard -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/scorecard-dark.svg">
  <img alt="Per tool and agent: the pass rate as a dot on its 95 % interval, the runs that left the user&#x27;s view alone as a bar, the runs that failed because of the tool, and the time and cost as multiples of hyprmasq&#x27;s." src="comparison/scorecard.svg">
</picture>
<!-- /render -->

- **The user:** hyprmasq left the user's view alone in all 192 runs, with 0 lost characters in Forgejo. The other three
  took focus on half or more of their passed runs (Cua Driver 94/183, computer-use-linux 112/192, hypruse 115/192) and
  dropped user typing in Forgejo.
- **Runs passed:** computer-use-linux and hypruse passed all 192 runs, hyprmasq 191/192 (95/96 Astra, 96/96 Opus) and
  Cua Driver 183/192 (88/96 Astra, 95/96 Opus). The intervals of all four overlap with Opus, and with Astra only Cua
  Driver's falls below those of computer-use-linux and hypruse, by a hair.
- **Time and cost:** the other container tools took **1.5–2.2×** as long (hypruse `1.48–1.78×`, Cua Driver
  `1.83–2.15×`), and `computer-use-linux` **1.7–2.0×** in KVM VMs against hyprmasq in containers, at **1.4–4.2×** the
  cost (`$0.16` Astra / `$0.23` Opus median for hyprmasq vs `$0.22–$0.37` / `$0.47–$0.86`).

hyprmasq's author ran the benchmark and developed hyprmasq against these tasks. See [Method](#method) for setup
effects, statistical notes, rule changes and [all runs](comparison/data).

## Working in the background

Each tool handles the background differently, so read this as what each design costs a user who keeps working, not as a
defect. Every agent was told foreground input and focus changes were allowed when its tool needed them.

- **hyprmasq** gives each window its own input, so clicks and drags never touch the user's pointer or focus.
- **Cua Driver** has background routes and falls back to the foreground where an app refuses them. Since 0.77 its
  default tools reach only windows that are on screen, so it ran with its full tool list (`--legacy-mcp`).
- **hypruse** runs in its default automatic background mode, sending keys, accessibility clicks and, since 0.17,
  scrolls in the background while refusing the pointer there (falling back via `background=false` or `focus_window`). It
  also offers a strict `HYPRUSE_BACKGROUND=1` mode that refuses its own foreground and pointer actions to avoid stealing
  focus (launched apps can still take focus), at the cost of not being able to perform pointer-only tasks.
- **computer-use-linux** has an opt-in Hyprland background mode (`COMPUTER_USE_LINUX_HYPRLAND_BACKGROUND=1`) for
  screenshots (`grim -T`) and keys (`sendkeystate`), which the benchmark enabled, plus AT-SPI element actions. Its
  pointer is the user's own via `/dev/uinput`.

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium user-view -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/user-view-dark.svg">
  <img alt="Per tool: the passed runs that took the focus from the user, the median seconds the focus was away, and the Forgejo runs that lost some of what the user typed meanwhile." src="comparison/user-view.svg">
</picture>
<!-- /render -->

**View left alone** means no window opened on the user's workspace, the workspace did not switch and the focus never
left the user's window. **Focus away** is the median across all passed runs (including zeros): Cua Driver took focus on
94 of 183 passed runs (51.4 %), so its overall median lands at 11 s while its median across the 94 runs that took focus
is 28 s (against 28 s for computer-use-linux and 25 s for hypruse). In Forgejo, where the user types notes in their own
window meanwhile, hyprmasq kept the notes intact in **12/12** runs (0 lost characters), against **3/12** for Cua Driver
(312 lost), **5/12** for hypruse (95 lost) and **2/12** for computer-use-linux (128 lost). All 36 other-tool Forgejo
runs interrupted the user at least once, and typing is lost whenever a focus switch catches them mid-line rather than
during the 6 s pause between lines.

## What a run costs

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium usage -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/usage-dark.svg">
  <img alt="Per tool and agent: the median cost of a run in dollars, its median number of requests to the model and its median peak context in thousands of tokens." src="comparison/usage.svg">
</picture>
<!-- /render -->

- **Cost:** median `$0.16` Astra / `$0.23` Opus for hyprmasq, against `$0.22–$0.37` Astra and `$0.47–$0.86` Opus for
  the other three (`1.4–4.2×` by per-unit geometric mean).
- **Round trips:** `10` Astra / `8` Opus median requests for hyprmasq (batched `act` calls returning changed crops)
  against `11–19` Astra and `8.5–13` Opus for the others.
- **Peak context:** `17.4k` Astra / `23.8k` Opus for hyprmasq against `19.5k–27.4k` Astra and `40.9k–90.4k` Opus for the
  others, with 0 history compactions across all 768 runs.

<details><summary>Totals, first-request tokens and round-trip details</summary>

- **Total cost over 96 runs per agent:** hyprmasq `$18.0` Astra / `$23.6` Opus, hypruse `$25.9` / `$52.8`, Cua Driver
  `$50.8` / `$116.6`, computer-use-linux `$32.7` / `$93.0`.
- **First request (tool schemas and skills):** hyprmasq `8.7k` Astra / `3.8k` Opus, hypruse `8.7k` / `4.7k`, Cua Driver
  `11.8k` / `10.6k`, computer-use-linux `15.5k` / `16.5k`. Both harnesses defer MCP tool schemas: Codex through its tool
  search, Claude Code through `ToolSearch`, which loads a tool's schema mid-run when the agent first needs it.

</details>

## Task by task

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium,v4-failures unit-grid -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/unit-grid-dark.svg">
  <img alt="Every task against every tool: a square per run, of 12 per tool, coloured as passed, failed by the agent&#x27;s mistake, failed by the tool&#x27;s fault or failed with the reviewers unable to settle why, and each tool&#x27;s typical time for the runs it passed on one axis." src="comparison/unit-grid.svg">
</picture>
<!-- /render -->

- **Time:** hyprmasq was fastest on 15 of 16 tasks (`15.6–70.3 s`). On the Qt form without dropdowns Cua Driver
  (`32.1 s`) and computer-use-linux (`35.8 s`) were faster than hyprmasq (`39.0 s`), setting fields and checkboxes
  directly through AT-SPI.
- **Runs passed:** with 6 runs per agent, most differences are within the noise. The 95 % Wilson intervals separate
  against hyprmasq on one task: **Label a photo, drag and drop · Firefox**, which hyprmasq passed 6/6 with Astra and Cua
  Driver 0/6.

## Why runs failed

Two independent reviewers (Claude Fable 5.2 and GPT-6.1 Sol) read every failed run of the 768 runs above without
seeing each other's verdict or any pass rate, agreeing on **9 of 10** failures (the disagreement became `unclear`).

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium,v4-failures attribution -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="comparison/attribution-dark.svg">
  <img alt="Each tool&#x27;s failed runs as counts: failed by the model&#x27;s mistake, failed by a problem of the tool, and unclear, for the apps and for the tasks where an image has to be read." src="comparison/attribution.svg">
</picture>
<!-- /render -->

hypruse and computer-use-linux had no failure, and hyprmasq's one was the model's mistake under the review rubric.
Firefox's HTML5 drag-and-drop board accounts for 6 of Cua Driver's 7 tool problems.

<details><summary>Each tool's failures</summary>

- **hyprmasq (1/192 failed, a model mistake):** in the Qt form with dropdowns, Astra pressed `l` and Enter in the
  dropdown whose answer was Lime, without a look at its entries. That picked Lemon, the first entry with that letter.
  The screenshot after it showed Lemon, and Astra went on and submitted.
- **Cua Driver (9/192 failed: 7 tool problems, 1 model mistake, 1 unclear):** 6 tool problems are Firefox's HTML5
  drag-and-drop board (5 Astra, 1 Opus), where background drags were reported as sent without moving a label while the
  foreground was refused as busy. The seventh is Astra in the file manager, where a failed foreground drag left the
  desktop in a drag that blocked further input to it. The model mistake is Astra on Forgejo, which stopped at the consent
  page to ask for permission. The reviewers split on the sixth Astra run of the board. The 5 board runs in Firefox that
  Opus passed count as passed, though no drag worked in the user's Firefox window: Opus opened the page in Chromium (3)
  or in a second Firefox on X11 (2) and placed the labels there.
- **hypruse and computer-use-linux (0/192 failed).**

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
- **For Cua Driver:** running on the host GPU kept its AT-SPI walks fast (median 176–193 ms, 0 first walks cut, 22 of
  3,245 walks cut by time budget), its default cursor overlay stayed on, and hidden Chromium screenshots stayed fresh.
- **Cua Driver's tool list:** since 0.77 a bare `cua-driver mcp` lists packed `apps` and `computer` tools on Linux.
  `apps` selects only an app with a window on a shown workspace, and every task here has its window on a workspace the
  user is not looking at, so an agent cannot reach it with them. Cua Driver ran with `cua-driver mcp --legacy-mcp`, its
  full tool list, which its skill is written for.
- **Containers vs KVM VMs:** `computer-use-linux` requires `/dev/uinput` for Hyprland pointer input, so it ran in KVM
  VMs (2 × 2 cores on a Ryzen 5 5600X) rather than rootless GPU containers. Its times (marked `†`) include KVM and
  software-rendering overhead and mostly another machine than hyprmasq's, and slower redraws may add screenshots and
  tokens.
- **Two machines:** the three container tools ran rounds 1 to 5 on a Ryzen 7 5700X (Intel Arc A770) and round 6 on the
  Ryzen 5 5600X (Intel Arc A310), as other work kept loading the first. All three shared a machine within every round.
  The time ratios of round 6 alone, one run per task and agent, are near those of rounds 1 to 5 (Cua Driver `1.92×`
  against `1.83×` with Astra and `2.18×` against `2.16×` with Opus, hypruse `1.65×` against `1.42×` and `1.71×` against
  `1.78×`).
- **Two days:** hyprmasq ran on 23 December, after it had become faster, and the other tools on 22 December, so the
  models may have answered at another speed. Beside hyprmasq's own runs of 22 December, before those changes, its passed
  runs took less time in tools (13.8 s against 18.1 s a run with Opus, 12.9 s against 15.7 s with Astra). The time
  outside the tools, mostly the model's, rose with Opus (21.5 s against 19.9 s) and fell with Astra (35.2 s against
  38.8 s). In time in tools alone, Cua Driver took less than hyprmasq with Astra (`0.84×`).
- **API stalls:** a model's response time varies within minutes. One computer-use-linux run with Astra waited six
  minutes for a model at capacity. Medians shield from such runs, and the published ranges reflect them.
- **Measurement limits:** `desktop_input_to_user_window` and `desktop_shortcuts` in the numbers table are instrumented
  from Cua Driver's logs only. Net cursor displacement compares start and end pointer position, so Hyprland's
  `focuswindow` warping the pointer back can record 0 px even when a run moved it.

</details>

<details><summary>Tasks, tools and statistical notes</summary>

- **Tasks:** 8 desktop apps (GTK 4 and Qt forms with and without dropdowns, Nautilus, Inkscape, Thunderbird, Forgejo
  with a concurrent user typing notes) plus 4 web tasks (board HTML5 drag-and-drop, board custom pointer drag, Calc,
  river trace) in both Firefox and Chromium. [bench/tasks](../bench/tasks) has every prompt and checker.
- **Tools:** `hyprmasq` at [8048a67](https://github.com/nyrda/hyprmasq/commit/8048a679) (after v0.5.1), Cua Driver
  0.83.0 with its skill, its full tool list (`--legacy-mcp`) and `--grant existing-profile` on Chromium, `hypruse`
  0.17.0 with its default inline-image screenshots, and `computer-use-linux` 0.7.73 with its skill and
  `COMPUTER_USE_LINUX_HYPRLAND_BACKGROUND=1`.
- **Agents and desktop:** Claude Opus 5.6 (Claude Code 2.1.354, with `ToolSearch`) and GPT-6.3 Astra (Codex 0.179.0),
  both pinned and at medium effort, on Hyprland 0.57.2 with the Omarchy configuration at 1920×1080. Every task
  workspace is shown until settled before a run starts.
- **Reading the numbers:** The [rules](../bench/comparison-series-v4.json) define the analysis. Time runs from agent
  start to end. A time ratio is the geometric mean over tasks of a tool's median over hyprmasq's, within each agent, on
  tasks where both passed at least 3 of 6 runs (hypruse `1.48×` Astra / `1.78×` Opus, Cua Driver `1.83×` / `2.15×`,
  computer-use-linux `1.71×` / `1.96×` in KVM VMs). Pooled 96-run Wilson intervals treat runs as independent even when
  failures cluster by task, and per-unit intervals have no multiplicity adjustment. Costs count every run at provider
  API list prices (cache reads at cache-read price). Peak context is the largest single request.

</details>

<details><summary>Rule changes and excluded runs</summary>

The [rules](../bench/comparison-series-v4.json) were committed before the first run. Three changes followed, all logged
there:

- **Load from outside:** from 04:52 on 22 December other work on the first machine, builds and browser tests of another
  project, ran beside the series. Before round 2 the rules took a limit: a container run that saw a load average above 5
  runs again, whatever its result. The published container runs stayed at 4.9 or less.
- **Round 6 on the second machine:** as above, decided before any run of it.
- **hyprmasq again:** its rows were run again on 23 December, as `act` waits less since
  [#209](https://github.com/nyrda/hyprmasq/pull/209), [#211](https://github.com/nyrda/hyprmasq/pull/211),
  [#213](https://github.com/nyrda/hyprmasq/pull/213) and [#215](https://github.com/nyrda/hyprmasq/pull/215). The tasks,
  prompt, models, harnesses and machines are the same, and none of its 192 runs was excluded. It was decided before the
  first of them that they replace the earlier ones whatever their result. Those passed 190 of 192 and stay in
  [the data](comparison/data) as `v4-hyprmasq-2a76215`.

[The exclusion log](comparison/data/v4-exclusions.json) has all 111 excluded runs with their outcomes, all of 22
December: 68 of hypruse, 23 of Cua Driver and 20 of hyprmasq. 108 of them had passed. The 3 that had failed were 2 of
Cua Driver's and 1 of hypruse's, all with Astra. Every passed run was also checked against what its prompt asks and its
checker does not grade, such as a second mail sent or a tab closed, with 0 violations.

The runs of November and December before these, with Opus 5.5 and GPT-6.2 Sol, stay in [the data](comparison/data) as
`v3-*`, with [their rules](../bench/comparison-series-v3.json).

</details>

<details><summary>Side checks</summary>

Both side checks ran in November with Opus 5.5 on eager MCP schemas and GPT-6.2 Sol, so they compare with the runs of
that time (`v3-eager-*`), the first with Cua Driver 0.56.0.

- **Cua Driver with a debugging port:** starting Chromium with `--remote-debugging-port=0` on the 5 Chromium tasks
  raised Cua Driver 0.56.0 from 57/60 (95 %) to **60/60 (100 %)** and lifted view left alone from 10/60 to 31/60 (18/18
  for Opus on board and trace), though Forgejo still took focus on all 12 runs and dropped user typing on 4 of 12. Wall
  times (1.91–1.97× hyprmasq) and costs (2.73–4.56×) stayed similar.
- **hyprmasq in KVM VMs:** one full round of hyprmasq (32 runs, `n = 1` per task and agent) in the KVM VM setup that
  computer-use-linux had then (3 × 2 cores on a Ryzen 7 5800X3D) passed **32/32 (100 %)** at a per-unit geometric mean of
  **1.03× (Sol)** and **1.07× (Opus)** of its container wall time (1.06× and 1.11× tool time). Because hyprmasq does not
  walk AT-SPI trees, its small VM overhead does not measure the VM cost for AT-SPI-heavy tools.

[The numbers](comparison-numbers.md#side-checks) have both tables.

</details>

## More

- [All the numbers](comparison-numbers.md): every table behind this page, per task, tool and agent.
- [The tasks on macOS](comparison-macos.md): OpenAI's and Claude's computer use and Cua Driver on a Mac, beside
  hyprmasq in the VM.
- [CuaDriverBench on Omarchy](comparison-cua-driver-bench.md): hyprmasq 0.5.1 beside Cua Driver 0.62.1 inside Scale AI's
  AgentEnv harness on Omarchy 4.5.
- [The data](comparison/data): every published run and both reviews of every failed run above.
