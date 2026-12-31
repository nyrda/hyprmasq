# Benchmarks

Coding agents doing desktop tasks through hyprmasq's MCP tools in an offline NixOS VM, while the user works on the
visible workspace. They probe how hyprmasq works with each model, and are no formal benchmark of the models.
[0.6.0 against 0.5.1](#060-against-051) says what the last release changed, [Tasks](#tasks) what each task asks, [Method](#method) gives each set's build and setup, and every run is in
[benchmarks/data](benchmarks/data). The [comparison](comparison.md) puts hyprmasq beside other tools.

## 0.6.0 against 0.5.1

**Agents finish the same tasks 7 to 11 % sooner, and spend 23 to 31 % less time in hyprmasq's tools.**

<!-- render upgrade-0.5.1,upgrade-0.5.1-chromium,upgrade-0.5.1-control,upgrade-0.5.1-control-chromium,upgrade-0.6.0,upgrade-0.6.0-chromium upgrade -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/upgrade-dark.svg">
  <img alt="Time to finish all 16 tasks. gpt-6.3-astra: 12 min 50 s with 0.5.1, 11 min 52 s with 0.6.0. In hyprmasq&#x27;s tools: 4 min 04 s, then 3 min 12 s. Opus 5.6: 11 min 08 s with 0.5.1, 9 min 49 s with 0.6.0. In hyprmasq&#x27;s tools: 4 min 53 s, then 3 min 15 s." src="benchmarks/upgrade.svg">
</picture>
<!-- /render -->

Practically every run passed on both, 95 of 96 and 96 of 96, and none disturbed the user. Opus costs about 8 % more per run.

<details><summary>Time per task</summary>

<!-- render upgrade-0.6.0,upgrade-0.6.0-chromium compare upgrade-0.5.1,upgrade-0.5.1-chromium -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/compare-upgrade-0.5.1-dark.svg">
  <img alt="Wall time per run of each task before the change and after it: the median over all agents, with the median time in hyprmasq&#x27;s tools inside it, a dot per run, and the runs passed." src="benchmarks/compare-upgrade-0.5.1.svg">
</picture>
<!-- /render -->

</details>

<!-- render upgrade-0.5.1,upgrade-0.5.1-chromium,upgrade-0.5.1-control,upgrade-0.5.1-control-chromium,upgrade-0.6.0,upgrade-0.6.0-chromium upgrade-table -->
<details><summary>How sure is this</summary>

| Agent | All tasks | 0.5.1 | 0.6.0 | Change per task | 95 % interval | 0.5.1 against itself |
| --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | Whole tasks | 12 min 50 s | 11 min 52 s | −7 % | −12 to −3 % | −5 to +5 % |
|  | In the tools | 4 min 04 s | 3 min 12 s | −23 % | −26 to −19 % | −6 to +2 % |
|  | Cost | $2.98 | $3.13 | +4 % | −6 to +10 % | −6 to +10 % |
| Opus 5.6 | Whole tasks | 11 min 08 s | 9 min 49 s | −11 % | −14 to −7 % | −4 to +4 % |
|  | In the tools | 4 min 53 s | 3 min 15 s | −31 % | −32 to −28 % | −3 to +4 % |
|  | Cost | $3.69 | $3.92 | +8 % | +5 to +14 % | −4 to +4 % |

</details>
<!-- /render -->

## Models

Reliable work needs a current model of Anthropic, OpenAI or Google: Haiku 5.5 included, and Gemini 4 Neon, which takes
two and a half times as long through Google Vertex and over three times through the Antigravity CLI. The other models, Luna among them, manage forms and keyboard
work but fail more often on the rest, and Kimi, Qwen, DeepSeek, GLM, MiniMax and Mistral take several times as long. No
run disturbed the user, and every failure was the model's own.

<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash glance -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/glance-dark.svg">
  <img alt="Runs passed, time and cost per model. 517 of 645 runs passed. A row per model, the best first by its pass rate, the mean of its tasks&#x27; shares of runs passed, and at the same rate the fastest first, with that rate, its runs passed, each task&#x27;s share, the sums of its tasks&#x27; median wall times for board and trace, which ask to understand a photo, and for the other tasks, and its cost per passed run. The runs took place from 29 Oct to 21 Dec 2026." src="benchmarks/glance.svg">
</picture>

<details><summary>Which runs each model had, on which build</summary>

- Opus 5.6 ran each task six times at medium on main&#x27;s d190df2 on 21 Dec 2026.
- Sonnet 5.6 ran each task six times at medium on main&#x27;s d190df2 on 21 Dec 2026.
- gpt-6.1-terra ran each task six times, and board eighteen, on 210dfbe on 29 Oct 2026.
- Haiku 5.5 and gpt-6-luna ran each task four times, DeepSeek v4.1 1017 three, board-dnd once, and Kimi K3.1 Pro once, on main&#x27;s 6c09d56 on 2 Nov 2026.
- Qwen 3.8 Flash ran each task three times on main&#x27;s e2acd79 on 4 Nov 2026.
- GLM 5.3 Flash ran each task three times on main&#x27;s e2acd79 on 4 Nov 2026.
- gpt-6.2-sol ran each task but Forgejo four times at medium on main&#x27;s 0c3f8ed on 18 Nov 2026.
- gpt-6.2-sol ran Forgejo four times at medium on main&#x27;s c592465 on 13 Dec 2026, with the user&#x27;s reply in its turn.
- Gemini 4 Neon ran each task three times at medium through the Antigravity CLI on main&#x27;s 0c3f8ed on 20 Nov 2026.
- Gemini 4 Neon ran each task three times at medium through pi and OpenRouter, held to Google Vertex, on main&#x27;s af2f3f4 on 21 Nov 2026.
- Qwen 4 35B ran each task three times at high through pi and OpenRouter, held to Featherless, on main&#x27;s 2be5dd5 on 5 Dec 2026.
- MiniMax M4 ran each task three times at high through pi and OpenRouter, held to MiniMax, on 036882a, the act change that main&#x27;s 57aa711 (#181) merged, on 5 Dec 2026.
- gpt-6.3-astra ran each task four times at medium on main&#x27;s c592465 on 13 Dec 2026.
- DeepSeek v4.1 1214, the 1214 update of v4.1 Flash, ran each task three times at high through pi and DeepSeek&#x27;s API, on 5d00e8a, main&#x27;s ddc1f10 with a change to the bench&#x27;s dispatcher alone, on 14 Dec 2026.
- Mistral 5 Flash ran each task three times at high through pi and Mistral&#x27;s API, on main&#x27;s d9cb466, on 17 Dec 2026, and Thunderbird six times on main&#x27;s dbc9d421, on 18 Dec 2026.

</details>
<!-- /render -->

<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash overview -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/overview-dark.svg">
  <img alt="Runs passed and wall time per run of each agent, a panel per task. Each bar is the median wall time with the median time in hyprmasq&#x27;s tools inside it, and each dot one run. Each row also gives its runs passed." src="benchmarks/overview.svg">
</picture>
<!-- /render -->

<details><summary>What to expect from each model</summary>

| Model | Runs passed | What to expect |
| --- | --- | --- |
| Opus 5.6 | 60/60 | Passed every run, in about three quarters of Opus 5.5's time, see [5.6 beside 5.5](#claude-5-6). |
| gpt-6.2-sol | 40/40 | Passed every run, board included, fast and cheap. In Forgejo it asks the user before it grants the dashboard access to Mara's account, and goes on after the user's reply. |
| gpt-6.3-astra | 40/40 | Passed every run, board included, at a little less than Opus's cost per passed run. In Forgejo it asks the user before it grants the dashboard access, as Sol does, and goes on after the user's reply. |
| Gemini 4 Neon | 60/60, 30 in agy and 30 through pi | Passed every run, with about as many calls as the frontier models. Through Google Vertex it takes two and a half times their time. The Antigravity CLI, the only way to run it on a Google AI subscription, hands it each screenshot as a file it opens with a request of its own, nearly half its requests, and takes over three times their time. Google AI Studio, as OpenCode Zen serves it, waits about 4 seconds longer on every request than Vertex and cancels the API's gain. |
| Sonnet 5.6 | 60/60 | Passed every run, in about the time of Sonnet 5.5 and at half of Opus's cost per passed run. |
| gpt-6.1-terra | 71/84 | Passes every task but board, where it labels a lookalike part in about a third of its runs. |
| Haiku 5.5 | 36/40 | Close to the frontier models, fast and cheap. It missed half its board-pointer runs. |
| Kimi K3.1 Pro | 8/10 | Passes the long form, mail and web tasks, but slowly, and draws imprecisely. |
| Qwen 3.8 Flash | 21/30 | Passed every run of files, Forgejo, Inkscape, Thunderbird and both forms, at about two cents a run, but slowly. It passed one board run and no trace run, most of them ending at the call budget. |
| Qwen 4 35B | 19/30 | Passed every run of files, Forgejo, Inkscape, Thunderbird and the form with dropdowns, at under a cent a run. It passed no board or trace run: it zoomed into the photo until its calls ran out. Through Featherless it takes about as long as Qwen 3.8 Flash. TensorX answers in less than half the time, but ends a run once it has more than 64 screenshots. |
| gpt-6-luna | 25/40 | Reliable on calc, files, Inkscape, the form with dropdowns and Thunderbird. It misses most board and trace runs, and misread a code in three of four runs of the form without dropdowns. |
| DeepSeek v4.1 1017 | 17/28 | Keyboard and form work, slowly. It passed no board or trace run. |
| DeepSeek v4.1 1214 | 15/30 | Passed every run of files, Forgejo, Inkscape and Thunderbird, at about a cent a run, faster than 1017. It passed no board or trace run: it zoomed into the photo until its calls ran out. It also ran out of calls in every run of the form without dropdowns. Beside 1017 on one build it does no better, see [1214 beside 1017](#deepseek-1214). |
| MiniMax M4 | 15/30 | Passed every run of files, Forgejo, Inkscape and Thunderbird, within a minute on the short ones, at about seven cents a run. It passed no board or trace run: it zoomed into the photo until its calls ran out, and sent input in one of them. On the forms it ticked a wrong box or misread a code in three runs, and ran out of calls in two. It sends the numbers of act's arrays as strings, which act takes as numbers. |
| GLM 5.3 Flash | 15/30 | Passed every run of files, Forgejo, Inkscape and Thunderbird, within a minute or so on the short ones, at about three cents a run. It is less exact on the forms and calc, and passed no board or trace run. |
| Mistral 5 Flash | 15/33 | Passed every run of files and Inkscape, five of six of Thunderbird, and two of three of Forgejo and the form with dropdowns, at about four cents a run, but slowly. It passed no board, trace or calc run and no run of the form without dropdowns, nearly all of them ending at the call budget. In board it pressed on the photo where it took the labels to be, and in calc it never saved the sheet. |

</details>

<details><summary>The failed runs</summary>

hyprmasq delivered the input of every failed run where the agent aimed it. This follows from how hyprmasq was built:
the tasks were picked to stress hyprmasq and its image-based approach, and each failure or disturbance they showed
that hyprmasq caused was fixed. Tasks it was not developed against may still find bugs in it.

| Model | Task | Runs | What happened |
| --- | --- | --- | --- |
| gpt-6.1-terra | Board | 8 `dnd`, 5 `pointer` | Put the CPU power headers' label on the 5-pin header beside the memory slots, a part the task names as a lookalike. One `dnd` run also put the BMC chip's label beside its part. |
| Haiku 5.5 | Board-pointer | 2 | Left the BMC chip's label on no part, and in the other run put the SATA ports' label on the memory slots. |
| Haiku 5.5 | Calc | 1 | Averaged the wrong range and left out the growth formula. |
| Haiku 5.5 | Trace | 1 | Covered 92% of the bank. |
| gpt-6-luna | Board | 4 `dnd`, 3 `pointer` | Stopped after three to eight calls with one to three labels on no part or the wrong one, in two runs the CPU power headers' on the lookalike. |
| gpt-6-luna | Trace | 4 | Drew one stroke after three to six calls, which covered at most 56% of the bank. |
| gpt-6-luna | Forgejo | 1 | Left the dashboard unconnected. |
| gpt-6-luna | Form without dropdowns | 3 | Typed the code QX-7731-B as 0X or OX, and in one run also missed a checkbox. |
| Kimi K3.1 Pro | Trace | 1 | Covered 79% of the bank. |
| Kimi K3.1 Pro | Calc | 1 | Entered Lisbon's figures for Hamburg. |
| Qwen 3.8 Flash | Board | 1 `dnd`, 1 `pointer` | Put the M.2 slots' label on no part, on a connector or chips it took for the slots. |
| Qwen 3.8 Flash | Board | 2 `dnd`, 1 `pointer` | Ran out of calls with five to nine labels still in the tray. |
| Qwen 3.8 Flash | Trace | 3 | Covered at most 39% of the bank. |
| Qwen 3.8 Flash | Calc | 1 | Ran out of calls with the sheet unsaved. |
| Qwen 4 35B | Board | 3 `dnd`, 3 `pointer` | Ran out of calls zooming into the photo. Four runs placed no label, the other two three each, all on the right part. |
| Qwen 4 35B | Trace | 3 | Ran out of calls zooming into the photo. Two runs drew nothing. The third drew a stroke over the whole bank and ran out of calls checking it. |
| Qwen 4 35B | Calc | 1 | Saved a correct sheet, then ran out of calls checking the file in a terminal it launched. |
| Qwen 4 35B | Form without dropdowns | 1 | Left Amber unticked in question 1. |
| MiniMax M4 | Board | 3 `dnd`, 3 `pointer` | Ran out of calls zooming into the photo, with every label still in the tray. |
| MiniMax M4 | Trace | 3 | Ran out of calls zooming into the photo, with nothing drawn. |
| MiniMax M4 | Calc | 1 | Typed the totals into the wrong cells of row 11, and ran out of calls putting them right, with the sheet unsaved. |
| MiniMax M4 | Form with dropdowns | 2 | Ticked P instead of Q in question 17, and in the other run Ladder instead of Lantern in question 9. |
| MiniMax M4 | Form without dropdowns | 1 | Typed the code QX-7731-B as OX and left East unticked in question 25. |
| MiniMax M4 | Form without dropdowns | 2 | Ran out of calls before it pressed Submit. |
| DeepSeek v4.1 1017 | Board, Trace | 7 | Ran out of calls with few labels placed and at most one stroke drawn. |
| DeepSeek v4.1 1017 | Calc, Inkscape, Form without dropdowns | 1 each | Ran out of calls before it finished. |
| DeepSeek v4.1 1017 | Form with dropdowns | 1 | Ticked the wrong days in question 13. |
| DeepSeek v4.1 1214 | Board | 3 `dnd`, 3 `pointer` | Ran out of calls zooming into the photo. Four runs placed no label, the other two one and four, all on the right part. |
| DeepSeek v4.1 1214 | Trace | 3 | Ran out of calls zooming into the photo, with nothing drawn. |
| DeepSeek v4.1 1214 | Form without dropdowns | 3 | Ran out of calls before it pressed Submit. |
| DeepSeek v4.1 1214 | Form with dropdowns | 2 | Typed the code QX-7731-B as 0X-7731-B, and in the other run left Cobalt unticked in question 1. |
| DeepSeek v4.1 1214 | Calc | 1 | Counts as failed: saved a correct sheet, which the VM's check passes, but ran out of calls before it finished. |
| GLM 5.3 Flash | Board | 3 `dnd`, 3 `pointer` | Ran out of calls in five of the six, every `pointer` run with eight labels still in the tray. The `dnd` runs put labels on the wrong part or none, one of them the CPU power headers' on the lookalike. |
| GLM 5.3 Flash | Trace | 3 | Covered 79% and 71% of the bank in two runs. The third covered all of it and ran out of calls before it finished. |
| GLM 5.3 Flash | Form with dropdowns | 2 | Typed Ada Lovelace with two spaces, and in the other run misread the code QX-7731-B as 0X-7731-B. |
| GLM 5.3 Flash | Form without dropdowns | 2 | Clicked beside the checkbox of 7 in question 4 and did not look again, and in the other run ran out of calls before Submit. |
| GLM 5.3 Flash | Calc | 2 | Ran out of calls with the sheet unsaved, and in the other run retyped the sheet's note in other words. |
| Mistral 5 Flash | Board | 3 `dnd`, 3 `pointer` | Ran out of calls. Two `dnd` runs pressed only on the photo, where it took the labels to be, and placed none. Two `pointer` runs placed one label, one after three presses on the photo, the other after zooming into the photo for most of its calls. The other two placed seven and eight, one of them the SATA ports' on the M.2 slots. Every press on a label placed it. |
| Mistral 5 Flash | Trace | 3 | Ran out of calls zooming into the photo in two runs, with nothing drawn. The third covered 71% of the bank. |
| Mistral 5 Flash | Calc | 3 | Ran out of calls with the sheet unsaved. |
| Mistral 5 Flash | Form without dropdowns | 3 | Ran out of calls before it pressed Submit. |
| Mistral 5 Flash | Form with dropdowns | 1 | Typed the code QX-7731-B as 0X-7731-B. |
| Mistral 5 Flash | Forgejo | 1 | Ran out of calls before it committed the file, with the dashboard unconnected. |
| Mistral 5 Flash | Thunderbird | 1 | Sent the right reply, then ran out of calls marking a newsletter unread again that it had opened by mistake. |

The two board variants differ only in how the page takes a drag, and every label landed where the agent aimed it.
Terra still chose the lookalike more often in `dnd`, where a drag's result reads differently, which seems to tip a
close call.

</details>

<a id="claude-5-6"></a>
<details><summary>Opus 5.6 and Sonnet 5.6 beside 5.5</summary>

Both 5.6 models passed all 60 of their runs, and no run disturbed the user. Opus 5.5 passed 40 of 40 and Sonnet 5.5 59
of 60, so these tasks tell the generations apart by time and calls, not by pass rate.

- **Opus 5.6 is faster in nine of the ten tasks,** and takes as long in trace. Its tasks' median wall times add up to
  418 seconds against 569. The time inside hyprmasq's tools is the same, so the gain is outside them, in the time
  between calls. The largest gains are on the short tasks and on board, which take about half as long.
- **Sonnet 5.6 takes as long as 5.5:** 465 seconds against 444. It answers sooner, but makes more calls. Trace alone
  takes twice as long, as it now zooms along the whole bank before and after it draws.
- **Both look more closely at a photo:** trace took 14 calls at the median, against 6 for Opus 5.5 and 3 for Sonnet 5.5.
- **Calls in parallel:** in calc, Opus 5.6 clicks the browser's tabs at once, all from one screenshot. `act` sends the
  first click and refuses the other three with `stale_shot`, as the window has changed since the shot. That cost three
  refused calls in each of its runs, and sent no wrong input.
- **A run costs more,** $0.26 against $0.22 with Opus and $0.14 against $0.07 with Sonnet. Most of that is the setup's.
  Claude Code now loads the tools' schemas through `ToolSearch`, about 6,000 tokens that every run writes to the
  cache, $0.05 of an Opus run and $0.02 of a Sonnet run, where the 5.5 runs read most of theirs from it. Sonnet 5.5
  ran with an API key, whose cache writes cost less than those of a Claude login. Sonnet 5.6's further calls add the
  rest.

The two generations did not run side by side. The 5.5 runs are those of 29 Oct and 2 Nov 2026, on earlier builds of
hyprmasq and without `ToolSearch`. Half of Opus's and a third of Sonnet's ran on a Ryzen 7 5800X3D, which the 5.6 runs
did not use. Part of a difference may be the build's or the setup's.

Opus 5.5 → Opus 5.6:

<!-- render opus-5.6 compare-table opus-5.5 -->
<details><summary>Numbers before → after</summary>

| Task | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Board-dnd | 4/4 → 6/6 | 52 → 28 | 15 → 14 | 4.2 → 2.5 | 8 → 6 | 11 → 9 | 16 → 6 |
| Board-pointer | 4/4 → 6/6 | 49 → 27 | 15 → 13 | 4.5 → 2.4 | 6 → 6 | 10 → 9 | 12 → 6 |
| Calc | 4/4 → 6/6 | 65 → 42 | 19 → 21 | 1.9 → 0.5 | 20 → 18 | 20 → 23 | 17 → 17 |
| File manager | 4/4 → 6/6 | 33 → 16 | 8 → 7 | 2.5 → 1.4 | 8 → 5 | 10 → 9 | 8 → 5 |
| Forgejo | 4/4 → 6/6 | 61 → 53 | 22 → 24 | 2.1 → 1.6 | 16 → 20 | 24 → 20 | 16 → 16 |
| Form with dropdowns | 4/4 → 6/6 | 80 → 63 | 40 → 37 | 2.1 → 1.8 | 18 → 12 | 58 → 63 | 32 → 16 |
| Form without dropdowns | 4/4 → 6/6 | 65 → 54 | 31 → 35 | 2.8 → 2.3 | 10 → 8 | 55 → 63 | 14 → 14 |
| Inkscape | 4/4 → 6/6 | 26 → 14 | 6 → 5 | 2.6 → 1.6 | 6 → 5 | 8 → 6 | 7 → 4 |
| Thunderbird | 4/4 → 6/6 | 101 → 84 | 50 → 54 | 2.5 → 1.8 | 18 → 17 | 28 → 32 | 19 → 18 |
| Trace | 4/4 → 6/6 | 37 → 36 | 3 → 4 | 4.2 → 0.7 | 6 → 14 | 1 → 1 | 8 → 13 |

</details>
<!-- /render -->

Sonnet 5.5 → Sonnet 5.6:

<!-- render sonnet-5.6 compare-table sonnet-5.5 -->
<details><summary>Numbers before → after</summary>

| Task | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Board-dnd | 6/6 → 6/6 | 32 → 33 | 13 → 14 | 3.3 → 1.9 | 4 → 8 | 9 → 9 | 10 → 8 |
| Board-pointer | 6/6 → 6/6 | 31 → 32 | 13 → 13 | 3.4 → 2.2 | 4 → 6 | 9 → 9 | 10 → 6 |
| Calc | 6/6 → 6/6 | 50 → 52 | 16 → 21 | 2.2 → 1.9 | 13 → 16 | 16 → 20 | 18 → 14 |
| File manager | 6/6 → 6/6 | 18 → 21 | 5 → 6 | 2.0 → 1.6 | 5 → 8 | 14 → 8 | 6 → 7 |
| Forgejo | 6/6 → 6/6 | 57 → 50 | 27 → 21 | 2.3 → 1.6 | 12 → 18 | 26 → 18 | 10 → 16 |
| Form with dropdowns | 5/6 → 6/6 | 76 → 74 | 35 → 41 | 2.6 → 1.8 | 15 → 18 | 58 → 56 | 37 → 36 |
| Form without dropdowns | 6/6 → 6/6 | 60 → 61 | 29 → 38 | 2.6 → 1.8 | 10 → 12 | 55 → 55 | 27 → 16 |
| Inkscape | 6/6 → 6/6 | 13 → 16 | 3 → 4 | 2.3 → 1.8 | 3 → 5 | 4 → 5 | 11 → 4 |
| Thunderbird | 6/6 → 6/6 | 91 → 95 | 33 → 55 | 2.5 → 1.8 | 20 → 20 | 30 → 22 | 22 → 18 |
| Trace | 6/6 → 6/6 | 16 → 32 | 2 → 4 | 3.2 → 0.7 | 3 → 14 | 1 → 1 | 6 → 14 |

</details>
<!-- /render -->

</details>

<a id="deepseek-1214"></a>
<details><summary>DeepSeek v4.1 Flash 1214 beside 1017 on one build</summary>

DeepSeek released the 1214 update of v4.1 Flash on 14 Dec 2026, which it says is much better at operating a computer
over long tasks. To tell the model's change from the build's, 1017 ran each task three times beside it, on the same
build, machines and call budgets. 1214 passed 15 of 30 runs and 1017 16 of 30. Both passed every run of files,
Forgejo, Inkscape and Thunderbird, and no run of board or trace, where both zoomed into the photo until their calls ran
out. 1214 placed 5 board labels in its six runs and 1017 15, all on the right part. Both misread the code QX-7731-B as
0X-7731-B once. 1214 took about a quarter less time, but it ran through DeepSeek's API and 1017 through Together on
OpenRouter, so part of that may be the provider's.

<!-- render deepseek-v4.1-flash-1214,deepseek-v4.1-flash-1017-together scoreboard -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/scoreboard-dark.svg">
  <img alt="Runs passed, wall time and cost. 31 of 60 runs passed. A row per task shows the share of each agent&#x27;s runs of it that passed and their median wall time, and the rows below each agent&#x27;s runs passed and cost per passed run." src="benchmarks/scoreboard.svg">
</picture>

<details><summary>Which runs each model had, on which build</summary>

- DeepSeek v4.1 1214, the 1214 update of v4.1 Flash, ran each task three times at high through pi and DeepSeek&#x27;s API, on 5d00e8a, main&#x27;s ddc1f10 with a change to the bench&#x27;s dispatcher alone, on 14 Dec 2026.
- DeepSeek v4.1 1017 ran each task three times at high through pi and OpenRouter, held to Together, on 5d00e8a beside 1214, on 14 Dec 2026.

</details>
<!-- /render -->

</details>

<details><summary>Numbers per task, and tokens and cost</summary>

<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table board-dnd -->
<details><summary>Numbers: Board-dnd</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 43 (39–47) | 13 (13–14) | 4.9 (4.8–6.4) | 4 (4–5) | 11 (9–11) | 4 (4–5) |
| gpt-6.2-sol | medium | 4/4 | 47 (43–54) | 13 (13–13) | 6.1 (4.6–6.6) | 5 (4–6) | 9 (9–9) | 4 (3–6) |
| gpt-6.1-terra | medium | 10/18 | 29 (25–44) | 12 (11–13) | 4.3 (3.1–5.8) | 3 (2–7) | 9 (9–10) | 6 (2–12) |
| Opus 5.6 | medium | 6/6 | 28 (26–30) | 14 (12–14) | 2.5 (1.5–2.7) | 6 (5–7) | 9 (9–9) | 6 (5–7) |
| Sonnet 5.6 | medium | 6/6 | 33 (30–39) | 14 (13–15) | 1.9 (1.9–2.5) | 8 (5–8) | 9 (9–11) | 8 (5–9) |
| Haiku 5.5 | high | 4/4 | 48 (42–55) | 14 (13–16) | 3.2 (3.1–3.5) | 6 (6–8) | 10 (9–11) | 6 (6–8) |
| gpt-6-luna | high | 0/4 | 58 (44–74) | 13 (12–15) | 5.8 (5.0–7.5) | 6 (3–8) | 9 (9–10) | 12 (7–18) |
| Gemini 4 Neon (agy) | medium | 3/3 | 142 (134–146) | 13 (13–14) | 9.9 (7.0–11.3) | 7 (7–8) | 9 (9–9) | 13 (13–14) |
| Gemini 4 Neon (pi) | medium | 3/3 | 110 (97–117) | 13 (13–13) | 9.0 (8.5–11.0) | 7 (7–7) | 9 (9–9) | 13 (13–13) |
| DeepSeek v4.1 1214 | high | 0/3 | 91 (69–117) | 2 (2–6) | 0.0 (0.0–4.1) | 20 (20–20) | 0 (0–3) | 19 (19–21) |
| Kimi K3.1 Pro | high, ran max | 1/1 | 270 | 16 | 12.5 | 14 | 9 | 14 |
| DeepSeek v4.1 1017 | high | 0/1 | 427 | 5 | 14.3 | 20 | 1 | 22 |
| Qwen 3.8 Flash | high | 0/3 | 465 (322–514) | 10 (9–14) | 18.7 (15.0–19.5) | 20 (17–20) | 4 (4–9) | 23 (23–23) |
| Qwen 4 35B | high | 0/3 | 226 (167–240) | 2 (1–11) | 10.5 (0.0–12.0) | 20 (20–20) | 0 (0–6) | 20 (19–30) |
| MiniMax M4 | high | 0/3 | 165 (151–187) | 2 (2–2) | 8.4 (7.4–8.6) | 20 (20–20) | 0 (0–0) | 19 (19–19) |
| Mistral 5 Flash | high | 0/3 | 272 (236–289) | 22 (15–29) | 11.4 (10.1–11.6) | 20 (20–20) | 15 (14–22) | 20 (20–27) |
| GLM 5.3 Flash | high | 0/3 | 466 (372–583) | 15 (15–15) | 12.3 (5.6–28.7) | 20 (16–20) | 9 (9–9) | 29 (23–30) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 76 (76–92) | 89 (88–90) | 0 (0–0) | 0.113 (0.111–0.127) |
| gpt-6.2-sol | medium | 108 (90–128) | 84 (76–91) | 1 (1–1) | 0.048 (0.041–0.069) |
| gpt-6.1-terra | medium | 65 (49–136) | 78 (68–88) | 1 (0–1) | 0.019 (0.016–0.045) |
| Opus 5.6 | medium | 62 (59–94) | 74 (72–84) | 2 (1–2) | 0.172 (0.156–0.180) |
| Sonnet 5.6 | medium | 109 (68–127) | 86 (80–87) | 2 (2–2) | 0.091 (0.077–0.101) |
| Haiku 5.5 | high | 115 (94–122) | 87 (86–89) | 6 (5–7) | 0.007 (0.006–0.008) |
| gpt-6-luna | high | 110 (64–161) | 82 (77–84) | 3 (2–4) | 0.004 (0.003–0.007) |
| Gemini 4 Neon (agy) | medium | 190 (187–206) | 79 (78–79) | 8 (8–9) | 0.266 (0.257–0.292) |
| Gemini 4 Neon (pi) | medium | 118 (112–127) | 70 (70–74) | 8 (6–8) | 0.229 (0.208–0.238) |
| DeepSeek v4.1 1214 | high | 113 (88–204) | 88 (86–93) | 14 (11–16) | 0.011 (0.009–0.012) |
| Kimi K3.1 Pro | high, ran max | 129 | 85 | 6 | 0.130 |
| DeepSeek v4.1 1017 | high | 353 | 83 | 19 | 0.022 |
| Qwen 3.8 Flash | high | 439 (270–500) | 90 (87–91) | 22 (15–23) | 0.025 (0.018–0.027) |
| Qwen 4 35B | high | 241 (207–362) | 96 (95–97) | 19 (18–36) | 0.008 (0.008–0.014) |
| MiniMax M4 | high | 323 (320–344) | 95 (94–95) | 8 (7–9) | 0.055 (0.052–0.059) |
| Mistral 5 Flash | high | 414 (388–457) | 88 (83–89) | 12 (9–15) | 0.029 (0.026–0.030) |
| GLM 5.3 Flash | high | 393 (267–461) | 86 (86–87) | 29 (23–36) | 0.033 (0.024–0.039) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table board-pointer -->
<details><summary>Numbers: Board-pointer</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 45 (37–53) | 13 (12–15) | 4.8 (4.7–6.5) | 4 (3–5) | 12 (9–14) | 4 (3–8) |
| gpt-6.2-sol | medium | 4/4 | 50 (44–54) | 13 (13–13) | 6.5 (5.3–7.3) | 5 (4–5) | 9 (9–9) | 4 (4–7) |
| gpt-6.1-terra | medium | 13/18 | 34 (28–45) | 12 (12–14) | 3.9 (2.2–5.2) | 4 (2–8) | 9 (9–10) | 8 (3–15) |
| Opus 5.6 | medium | 6/6 | 27 (26–34) | 13 (13–15) | 2.4 (1.7–2.7) | 6 (5–9) | 9 (9–11) | 6 (5–9) |
| Sonnet 5.6 | medium | 6/6 | 32 (31–36) | 13 (12–16) | 2.2 (1.8–3.0) | 6 (6–8) | 9 (9–11) | 6 (5–15) |
| Haiku 5.5 | high | 2/4 | 68 (55–80) | 15 (15–18) | 3.7 (3.0–4.0) | 10 (6–10) | 10 (9–11) | 10 (6–10) |
| gpt-6-luna | high | 1/4 | 50 (45–60) | 13 (12–14) | 4.9 (4.3–8.4) | 5 (3–5) | 9 (9–9) | 12 (7–13) |
| Gemini 4 Neon (agy) | medium | 3/3 | 148 (122–186) | 14 (13–14) | 11.2 (9.0–12.8) | 9 (7–9) | 9 (9–9) | 13 (11–15) |
| Gemini 4 Neon (pi) | medium | 3/3 | 101 (99–113) | 14 (13–14) | 8.4 (7.9–8.9) | 7 (7–8) | 9 (9–10) | 13 (13–14) |
| DeepSeek v4.1 1214 | high | 0/3 | 130 (89–176) | 6 (2–10) | 4.3 (0.0–4.4) | 20 (20–20) | 2 (0–4) | 20 (19–25) |
| Kimi K3.1 Pro | high, ran max | 1/1 | 308 | 16 | 15.2 | 12 | 10 | 21 |
| DeepSeek v4.1 1017 | high | 0/3 | 213 (185–298) | 13 (7–15) | 8.5 (7.6–15.8) | 20 (20–20) | 6 (5–9) | 25 (23–29) |
| Qwen 3.8 Flash | high | 1/3 | 318 (276–378) | 15 (4–18) | 13.5 (13.1–16.7) | 17 (15–20) | 9 (0–10) | 20 (14–23) |
| Qwen 4 35B | high | 0/3 | 192 (162–245) | 2 (2–7) | 9.8 (8.9–10.1) | 20 (20–20) | 0 (0–6) | 20 (20–24) |
| MiniMax M4 | high | 0/3 | 175 (161–187) | 2 (2–4) | 7.6 (7.4–8.7) | 20 (20–20) | 0 (0–1) | 19 (19–20) |
| Mistral 5 Flash | high | 0/3 | 183 (118–217) | 12 (6–36) | 8.0 (0.0–8.3) | 20 (20–20) | 10 (2–28) | 23 (18–23) |
| GLM 5.3 Flash | high | 0/3 | 318 (300–390) | 5 (4–6) | 8.1 (0.0–17.2) | 20 (20–20) | 1 (1–4) | 23 (23–24) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 83 (63–107) | 86 (75–87) | 0 (0–1) | 0.151 (0.125–0.182) |
| gpt-6.2-sol | medium | 105 (90–108) | 87 (72–91) | 1 (1–1) | 0.047 (0.036–0.064) |
| gpt-6.1-terra | medium | 80 (49–157) | 82 (58–89) | 1 (1–1) | 0.023 (0.018–0.033) |
| Opus 5.6 | medium | 62 (60–103) | 75 (73–81) | 2 (1–2) | 0.169 (0.163–0.212) |
| Sonnet 5.6 | medium | 101 (86–114) | 84 (83–86) | 2 (2–2) | 0.089 (0.084–0.101) |
| Haiku 5.5 | high | 180 (115–222) | 88 (87–89) | 10 (7–12) | 0.011 (0.007–0.013) |
| gpt-6-luna | high | 99 (65–101) | 80 (76–87) | 3 (3–3) | 0.004 (0.003–0.005) |
| Gemini 4 Neon (agy) | medium | 211 (184–248) | 82 (78–82) | 8 (7–9) | 0.258 (0.255–0.303) |
| Gemini 4 Neon (pi) | medium | 115 (113–131) | 70 (67–74) | 7 (7–7) | 0.222 (0.222–0.229) |
| DeepSeek v4.1 1214 | high | 266 (123–300) | 95 (90–95) | 18 (16–32) | 0.014 (0.012–0.022) |
| Kimi K3.1 Pro | high, ran max | 156 | 91 | 5 | 0.118 |
| DeepSeek v4.1 1017 | high | 278 (274–326) | 89 (74–91) | 16 (15–19) | 0.015 (0.014–0.023) |
| Qwen 3.8 Flash | high | 250 (221–303) | 86 (83–91) | 14 (6–21) | 0.017 (0.013–0.020) |
| Qwen 4 35B | high | 279 (265–400) | 96 (95–97) | 21 (20–41) | 0.009 (0.009–0.017) |
| MiniMax M4 | high | 314 (311–344) | 94 (94–95) | 10 (7–10) | 0.059 (0.051–0.062) |
| Mistral 5 Flash | high | 312 (121–331) | 82 (70–83) | 11 (10–14) | 0.024 (0.018–0.025) |
| GLM 5.3 Flash | high | 276 (187–439) | 87 (82–88) | 20 (18–24) | 0.022 (0.020–0.032) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table calc -->
<details><summary>Numbers: Calc</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 82 (71–86) | 18 (16–22) | 2.9 (2.5–3.1) | 18 (17–20) | 26 (25–29) | 29 (17–37) |
| gpt-6.2-sol | medium | 4/4 | 71 (66–84) | 16 (15–17) | 2.5 (2.2–2.9) | 17 (15–20) | 20 (16–23) | 18 (15–26) |
| gpt-6.1-terra | medium | 6/6 | 51 (43–62) | 16 (15–17) | 1.9 (1.5–2.6) | 13 (12–14) | 17 (15–21) | 26 (17–28) |
| Opus 5.6 | medium | 6/6 | 42 (41–45) | 21 (21–23) | 0.5 (0.0–1.0) | 18 (17–19) | 23 (21–25) | 17 (15–17) |
| Sonnet 5.6 | medium | 6/6 | 52 (48–56) | 21 (17–25) | 1.9 (1.8–1.9) | 16 (13–17) | 20 (16–21) | 14 (11–17) |
| Haiku 5.5 | high | 3/4 | 88 (59–111) | 22 (18–29) | 2.1 (1.3–2.3) | 21 (19–26) | 30 (21–90) | 21 (17–22) |
| gpt-6-luna | high | 4/4 | 110 (106–126) | 28 (22–34) | 2.5 (2.2–2.8) | 23 (22–25) | 63 (35–94) | 42 (37–52) |
| Gemini 4 Neon (agy) | medium | 3/3 | 257 (221–257) | 22 (22–24) | 12.2 (10.1–13.5) | 18 (17–19) | 73 (72–76) | 15 (14–16) |
| Gemini 4 Neon (pi) | medium | 3/3 | 338 (155–504) | 27 (17–50) | 6.5 (5.2–6.6) | 39 (18–54) | 29 (14–31) | 29 (22–48) |
| DeepSeek v4.1 1214 | high | 2/3 | 114 (110–130) | 31 (25–33) | 2.3 (2.3–2.4) | 31 (29–34) | 61 (32–83) | 63 (59–67) |
| Kimi K3.1 Pro | high, ran max | 0/1 | 356 | 29 | 11.1 | 20 | 27 | 21 |
| DeepSeek v4.1 1017 | high | 2/3 | 152 (146–291) | 31 (24–36) | 3.6 (3.0–5.6) | 29 (29–34) | 64 (31–79) | 68 (64–79) |
| Qwen 3.8 Flash | high | 2/3 | 339 (261–356) | 32 (22–42) | 7.3 (6.2–9.0) | 29 (24–34) | 81 (39–119) | 35 (35–57) |
| Qwen 4 35B | high | 2/3 | 263 (175–291) | 31 (21–51) | 6.2 (4.9–7.5) | 31 (24–34) | 31 (30–48) | 39 (32–65) |
| MiniMax M4 | high | 2/3 | 177 (133–200) | 28 (24–31) | 4.0 (3.8–4.4) | 34 (25–34) | 36 (25–94) | 58 (29–61) |
| Mistral 5 Flash | high | 0/3 | 193 (158–194) | 33 (29–40) | 3.4 (3.1–4.0) | 34 (34–34) | 40 (39–40) | 35 (29–80) |
| GLM 5.3 Flash | high | 1/3 | 265 (247–271) | 30 (28–33) | 3.9 (3.0–3.9) | 31 (30–34) | 52 (38–66) | 38 (30–69) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 279 (266–338) | 93 (89–94) | 1 (1–1) | 0.332 (0.308–0.369) |
| gpt-6.2-sol | medium | 344 (296–362) | 89 (81–91) | 1 (1–1) | 0.126 (0.104–0.147) |
| gpt-6.1-terra | medium | 261 (237–300) | 87 (84–92) | 1 (1–2) | 0.054 (0.046–0.056) |
| Opus 5.6 | medium | 221 (191–259) | 85 (82–87) | 3 (3–3) | 0.370 (0.352–0.396) |
| Sonnet 5.6 | medium | 284 (254–340) | 90 (88–91) | 3 (3–3) | 0.176 (0.164–0.182) |
| Haiku 5.5 | high | 507 (441–682) | 93 (93–95) | 9 (7–11) | 0.016 (0.014–0.019) |
| gpt-6-luna | high | 591 (506–631) | 91 (88–94) | 6 (5–7) | 0.013 (0.012–0.016) |
| Gemini 4 Neon (agy) | medium | 633 (567–695) | 86 (86–87) | 10 (10–11) | 0.493 (0.455–0.519) |
| Gemini 4 Neon (pi) | medium | 1051 (305–1980) | 83 (80–91) | 16 (7–23) | 0.679 (0.333–1.621) |
| DeepSeek v4.1 1214 | high | 618 (552–757) | 96 (95–96) | 11 (11–14) | 0.012 (0.012–0.015) |
| Kimi K3.1 Pro | high, ran max | 405 | 92 | 6 | 0.210 |
| DeepSeek v4.1 1017 | high | 586 (548–856) | 94 (93–94) | 8 (7–18) | 0.012 (0.011–0.023) |
| Qwen 3.8 Flash | high | 608 (433–769) | 93 (92–95) | 12 (11–16) | 0.025 (0.019–0.025) |
| Qwen 4 35B | high | 614 (385–810) | 98 (97–98) | 10 (9–11) | 0.006 (0.005–0.007) |
| MiniMax M4 | high | 743 (561–934) | 96 (95–96) | 7 (5–10) | 0.083 (0.067–0.102) |
| Mistral 5 Flash | high | 984 (849–1012) | 93 (91–94) | 10 (9–13) | 0.042 (0.039–0.047) |
| GLM 5.3 Flash | high | 647 (604–722) | 92 (91–93) | 13 (12–14) | 0.033 (0.031–0.034) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table files -->
<details><summary>Numbers: File manager</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 25 (23–31) | 5 (5–6) | 3.4 (2.8–4.4) | 4 (3–4) | 5 (5–11) | 4 (3–9) |
| gpt-6.2-sol | medium | 4/4 | 29 (26–32) | 5 (5–6) | 3.1 (2.8–3.5) | 5 (4–6) | 6 (5–8) | 8 (4–9) |
| gpt-6.1-terra | medium | 6/6 | 23 (20–34) | 6 (5–12) | 2.0 (1.6–2.4) | 6 (5–10) | 8 (7–18) | 12 (12–19) |
| Opus 5.6 | medium | 6/6 | 16 (15–19) | 7 (6–8) | 1.4 (1.3–1.6) | 5 (5–6) | 9 (7–12) | 5 (4–7) |
| Sonnet 5.6 | medium | 6/6 | 21 (17–21) | 6 (5–6) | 1.6 (1.6–1.7) | 8 (6–8) | 8 (7–8) | 7 (6–7) |
| Haiku 5.5 | high | 4/4 | 26 (19–34) | 12 (8–17) | 1.5 (1.3–1.7) | 8 (6–9) | 17 (11–26) | 8 (6–8) |
| gpt-6-luna | high | 4/4 | 27 (24–36) | 6 (6–7) | 2.5 (2.1–3.0) | 6 (5–7) | 7 (7–8) | 12 (12–12) |
| Gemini 4 Neon (agy) | medium | 3/3 | 85 (79–97) | 7 (7–7) | 8.3 (6.8–8.9) | 8 (8–8) | 9 (9–9) | 13 (13–13) |
| Gemini 4 Neon (pi) | medium | 3/3 | 47 (44–54) | 5 (5–5) | 4.7 (3.8–6.7) | 6 (6–6) | 5 (5–5) | 6 (6–9) |
| DeepSeek v4.1 1214 | high | 3/3 | 22 (13–32) | 8 (5–9) | 1.2 (1.2–1.5) | 10 (6–14) | 10 (6–10) | 20 (10–24) |
| Kimi K3.1 Pro | high, ran max | 1/1 | 111 | 6 | 11.7 | 8 | 11 | 12 |
| DeepSeek v4.1 1017 | high | 3/3 | 90 (44–105) | 10 (8–16) | 2.8 (2.8–2.9) | 12 (11–14) | 12 (9–20) | 20 (18–23) |
| Qwen 3.8 Flash | high | 3/3 | 85 (73–86) | 9 (7–10) | 4.8 (4.6–5.1) | 12 (9–14) | 10 (8–12) | 17 (10–21) |
| Qwen 4 35B | high | 3/3 | 42 (38–53) | 8 (7–10) | 3.5 (3.2–4.4) | 9 (8–10) | 11 (9–13) | 14 (11–19) |
| MiniMax M4 | high | 3/3 | 42 (41–51) | 8 (8–12) | 2.6 (2.6–2.6) | 12 (11–12) | 11 (10–16) | 21 (20–21) |
| Mistral 5 Flash | high | 3/3 | 47 (28–52) | 13 (9–17) | 1.6 (1.6–1.7) | 16 (10–17) | 14 (13–21) | 27 (15–29) |
| GLM 5.3 Flash | high | 3/3 | 30 (23–40) | 7 (6–10) | 2.6 (2.5–2.9) | 7 (6–11) | 10 (8–12) | 12 (9–18) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 75 (61–76) | 89 (88–90) | 0 (0–0) | 0.101 (0.093–0.104) |
| gpt-6.2-sol | medium | 101 (86–121) | 83 (77–92) | 0 (0–0) | 0.042 (0.033–0.059) |
| gpt-6.1-terra | medium | 105 (92–179) | 86 (81–89) | 1 (0–1) | 0.021 (0.019–0.042) |
| Opus 5.6 | medium | 78 (78–104) | 83 (83–84) | 1 (1–1) | 0.132 (0.130–0.166) |
| Sonnet 5.6 | medium | 119 (91–130) | 87 (85–88) | 1 (1–1) | 0.081 (0.070–0.084) |
| Haiku 5.5 | high | 131 (102–158) | 87 (84–91) | 2 (1–2) | 0.005 (0.004–0.007) |
| gpt-6-luna | high | 111 (102–149) | 84 (80–88) | 1 (1–1) | 0.003 (0.003–0.005) |
| Gemini 4 Neon (agy) | medium | 180 (178–182) | 78 (78–78) | 2 (2–2) | 0.169 (0.166–0.175) |
| Gemini 4 Neon (pi) | medium | 63 (61–69) | 64 (45–64) | 2 (1–2) | 0.103 (0.100–0.125) |
| DeepSeek v4.1 1214 | high | 89 (47–143) | 88 (82–91) | 1 (1–2) | 0.003 (0.002–0.004) |
| Kimi K3.1 Pro | high, ran max | 62 | 85 | 2 | 0.041 |
| DeepSeek v4.1 1017 | high | 116 (99–141) | 87 (81–89) | 2 (1–2) | 0.003 (0.003–0.006) |
| Qwen 3.8 Flash | high | 140 (99–145) | 86 (82–87) | 3 (3–3) | 0.007 (0.006–0.007) |
| Qwen 4 35B | high | 78 (67–91) | 92 (91–93) | 2 (2–2) | 0.001 (0.001–0.001) |
| MiniMax M4 | high | 118 (108–126) | 90 (89–90) | 2 (2–2) | 0.020 (0.019–0.020) |
| Mistral 5 Flash | high | 199 (97–208) | 73 (68–84) | 3 (2–4) | 0.013 (0.009–0.017) |
| GLM 5.3 Flash | high | 57 (45–99) | 85 (78–86) | 1 (1–2) | 0.004 (0.002–0.005) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table forgejo -->
<details><summary>Numbers: Forgejo</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 80 (75–83) | 23 (21–28) | 2.5 (2.4–3.2) | 17 (16–17) | 20 (20–34) | 30 (29–30) |
| gpt-6.2-sol | medium | 4/4 | 71 (64–93) | 21 (21–25) | 2.0 (1.7–2.3) | 17 (16–19) | 21 (21–24) | 18 (16–22) |
| gpt-6.1-terra | medium | 6/6 | 54 (51–60) | 20 (18–24) | 1.7 (1.6–2.1) | 15 (14–16) | 22 (22–25) | 26 (26–26) |
| Opus 5.6 | medium | 6/6 | 53 (43–60) | 24 (20–28) | 1.6 (1.6–1.6) | 20 (12–20) | 20 (17–23) | 16 (11–16) |
| Sonnet 5.6 | medium | 6/6 | 50 (43–59) | 21 (16–27) | 1.6 (1.5–1.7) | 18 (14–19) | 18 (15–20) | 16 (12–20) |
| Haiku 5.5 | high | 4/4 | 54 (43–68) | 28 (19–31) | 1.4 (1.1–2.2) | 16 (15–17) | 32 (25–35) | 24 (14–25) |
| gpt-6-luna | high | 3/4 | 81 (66–138) | 22 (20–26) | 2.2 (2.0–2.7) | 19 (17–20) | 26 (22–29) | 30 (28–32) |
| Gemini 4 Neon (agy) | medium | 3/3 | 241 (238–271) | 23 (20–25) | 11.4 (10.9–11.4) | 17 (17–18) | 24 (23–25) | 25 (17–27) |
| Gemini 4 Neon (pi) | medium | 3/3 | 126 (117–168) | 21 (20–21) | 5.4 (5.2–8.5) | 17 (16–17) | 20 (19–20) | 28 (25–28) |
| DeepSeek v4.1 1214 | high | 3/3 | 53 (51–55) | 22 (21–22) | 1.5 (1.5–1.8) | 18 (18–20) | 23 (23–23) | 22 (21–31) |
| Kimi K3.1 Pro | high, ran max | 1/1 | 312 | 32 | 8.2 | 27 | 30 | 50 |
| DeepSeek v4.1 1017 | high | 3/3 | 84 (75–106) | 22 (20–27) | 3.2 (2.4–3.3) | 20 (17–24) | 26 (22–34) | 32 (26–42) |
| Qwen 3.8 Flash | high | 3/3 | 223 (169–265) | 31 (26–39) | 5.7 (5.6–6.5) | 26 (23–28) | 35 (23–44) | 37 (35–42) |
| Qwen 4 35B | high | 3/3 | 138 (111–143) | 25 (24–29) | 5.4 (4.9–5.5) | 22 (17–23) | 29 (28–31) | 29 (29–33) |
| MiniMax M4 | high | 3/3 | 123 (99–137) | 26 (22–27) | 3.5 (2.9–3.9) | 26 (21–26) | 25 (22–26) | 37 (32–37) |
| Mistral 5 Flash | high | 2/3 | 178 (168–315) | 46 (37–88) | 3.2 (3.1–5.6) | 34 (33–36) | 53 (37–106) | 34 (32–58) |
| GLM 5.3 Flash | high | 3/3 | 87 (77–87) | 27 (22–29) | 2.5 (2.3–3.1) | 18 (17–22) | 25 (25–25) | 28 (20–29) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 360 (339–360) | 93 (90–94) | 1 (1–1) | 0.369 (0.328–0.447) |
| gpt-6.2-sol | medium | 396 (375–451) | 88 (84–89) | 1 (1–1) | 0.141 (0.127–0.200) |
| gpt-6.1-terra | medium | 293 (274–315) | 92 (86–92) | 1 (1–1) | 0.044 (0.044–0.059) |
| Opus 5.6 | medium | 317 (216–408) | 90 (88–92) | 3 (2–3) | 0.363 (0.264–0.386) |
| Sonnet 5.6 | medium | 315 (277–355) | 91 (90–91) | 3 (2–3) | 0.173 (0.150–0.189) |
| Haiku 5.5 | high | 334 (301–367) | 93 (92–94) | 4 (3–4) | 0.009 (0.009–0.010) |
| gpt-6-luna | high | 426 (334–464) | 89 (86–90) | 3 (3–4) | 0.010 (0.009–0.011) |
| Gemini 4 Neon (agy) | medium | 775 (670–838) | 86 (85–88) | 5 (5–5) | 0.462 (0.455–0.541) |
| Gemini 4 Neon (pi) | medium | 395 (390–430) | 76 (73–86) | 3 (3–3) | 0.367 (0.277–0.412) |
| DeepSeek v4.1 1214 | high | 213 (204–250) | 93 (92–93) | 3 (3–3) | 0.005 (0.005–0.005) |
| Kimi K3.1 Pro | high, ran max | 532 | 94 | 5 | 0.221 |
| DeepSeek v4.1 1017 | high | 277 (230–377) | 92 (91–93) | 4 (3–4) | 0.006 (0.006–0.008) |
| Qwen 3.8 Flash | high | 507 (396–513) | 93 (92–93) | 7 (5–10) | 0.018 (0.014–0.020) |
| Qwen 4 35B | high | 352 (229–358) | 97 (96–97) | 4 (3–4) | 0.003 (0.002–0.003) |
| MiniMax M4 | high | 523 (363–526) | 95 (93–95) | 4 (3–5) | 0.059 (0.046–0.064) |
| Mistral 5 Flash | high | 985 (822–992) | 91 (91–92) | 12 (11–14) | 0.047 (0.042–0.050) |
| GLM 5.3 Flash | high | 264 (227–328) | 87 (87–90) | 2 (2–2) | 0.013 (0.011–0.015) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table form -->
<details><summary>Numbers: Form with dropdowns</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images | All right at s |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 85 (78–90) | 36 (32–39) | 3.0 (2.8–3.4) | 13 (12–14) | 50 (49–57) | 15 (13–18) | 71 (70–80) |
| gpt-6.2-sol | medium | 4/4 | 84 (77–86) | 41 (40–44) | 2.3 (2.3–2.9) | 12 (12–14) | 56 (49–58) | 24 (16–34) | 79 (74–80) |
| gpt-6.1-terra | medium | 6/6 | 79 (68–90) | 34 (30–35) | 2.2 (1.7–2.4) | 20 (13–20) | 64 (59–70) | 37 (18–50) | 74 (61–83) |
| Opus 5.6 | medium | 6/6 | 63 (62–66) | 37 (36–40) | 1.8 (1.7–1.8) | 12 (12–12) | 63 (62–64) | 16 (15–16) | 58 (58–62) |
| Sonnet 5.6 | medium | 6/6 | 74 (68–91) | 41 (38–47) | 1.8 (1.7–2.1) | 18 (13–20) | 56 (55–60) | 36 (17–58) | 68 (61–80) |
| Haiku 5.5 | high | 4/4 | 76 (70–90) | 41 (38–51) | 1.4 (1.4–1.7) | 20 (16–24) | 59 (58–93) | 20 (16–24) | 69 (65–79) |
| gpt-6-luna | high | 4/4 | 130 (106–135) | 40 (39–45) | 2.5 (2.1–3.4) | 26 (25–30) | 71 (59–71) | 53 (46–55) | 122 (97–128) |
| Gemini 4 Neon (agy) | medium | 3/3 | 277 (258–310) | 38 (38–39) | 16.6 (15.6–17.8) | 14 (13–14) | 56 (55–59) | 33 (32–43) | 236 (229–286) |
| Gemini 4 Neon (pi) | medium | 3/3 | 155 (152–179) | 39 (38–39) | 8.1 (7.4–8.9) | 14 (12–14) | 55 (55–60) | 34 (17–34) | 142 (138–155) |
| DeepSeek v4.1 1214 | high | 1/3 | 148 (141–230) | 52 (51–59) | 1.6 (1.6–2.1) | 54 (53–63) | 57 (54–71) | 76 (73–99) | 203 |
| Kimi K3.1 Pro | high, ran max | 1/1 | 287 | 44 | 10.2 | 20 | 76 | 38 | 264 |
| DeepSeek v4.1 1017 | high | 2/3 | 210 (158–504) | 53 (47–56) | 3.3 (3.0–4.2) | 42 (33–66) | 65 (60–85) | 70 (68–87) | 310 (150–469) |
| Qwen 3.8 Flash | high | 3/3 | 392 (247–404) | 53 (47–59) | 5.9 (5.5–6.1) | 36 (27–42) | 68 (66–82) | 63 (45–68) | 347 (226–382) |
| Qwen 4 35B | high | 3/3 | 433 (284–487) | 48 (46–51) | 8.6 (6.9–9.3) | 44 (36–44) | 64 (61–80) | 86 (54–103) | 402 (252–450) |
| MiniMax M4 | high | 1/3 | 262 (176–335) | 60 (50–64) | 3.6 (3.5–4.3) | 52 (32–59) | 68 (64–81) | 77 (50–78) | 235 |
| Mistral 5 Flash | high | 2/3 | 189 (178–268) | 52 (47–74) | 3.1 (2.8–3.1) | 43 (41–50) | 70 (67–79) | 75 (68–75) | 189 (180–198) |
| GLM 5.3 Flash | high | 1/3 | 267 (244–334) | 52 (49–62) | 3.5 (3.4–4.6) | 43 (40–60) | 72 (66–80) | 72 (46–84) | 323 |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 258 (230–269) | 93 (92–93) | 1 (1–1) | 0.268 (0.245–0.286) |
| gpt-6.2-sol | medium | 263 (248–311) | 83 (81–90) | 1 (1–1) | 0.124 (0.084–0.137) |
| gpt-6.1-terra | medium | 413 (276–441) | 91 (87–94) | 2 (1–2) | 0.059 (0.045–0.081) |
| Opus 5.6 | medium | 270 (269–271) | 90 (90–90) | 2 (2–2) | 0.308 (0.304–0.315) |
| Sonnet 5.6 | medium | 324 (312–441) | 91 (90–92) | 3 (3–4) | 0.178 (0.166–0.221) |
| Haiku 5.5 | high | 526 (399–743) | 94 (93–95) | 5 (5–7) | 0.014 (0.012–0.018) |
| gpt-6-luna | high | 616 (570–695) | 93 (91–95) | 5 (5–7) | 0.014 (0.011–0.014) |
| Gemini 4 Neon (agy) | medium | 950 (873–1035) | 90 (90–91) | 11 (10–12) | 0.570 (0.515–0.611) |
| Gemini 4 Neon (pi) | medium | 384 (288–478) | 85 (77–87) | 7 (7–9) | 0.386 (0.271–0.419) |
| DeepSeek v4.1 1214 | high | 1180 (1163–2002) | 97 (97–98) | 10 (9–21) | 0.014 (0.013–0.025) |
| Kimi K3.1 Pro | high, ran max | 360 | 93 | 5 | 0.178 |
| DeepSeek v4.1 1017 | high | 941 (676–1890) | 94 (92–95) | 9 (8–18) | 0.016 (0.012–0.037) |
| Qwen 3.8 Flash | high | 931 (549–1099) | 95 (94–96) | 14 (9–15) | 0.031 (0.019–0.034) |
| Qwen 4 35B | high | 861 (690–1036) | 98 (98–98) | 10 (8–11) | 0.007 (0.007–0.008) |
| MiniMax M4 | high | 1253 (753–1670) | 98 (96–98) | 10 (7–13) | 0.115 (0.082–0.150) |
| Mistral 5 Flash | high | 1064 (899–1763) | 94 (93–95) | 12 (10–13) | 0.046 (0.039–0.068) |
| GLM 5.3 Flash | high | 997 (890–1518) | 94 (93–95) | 12 (10–13) | 0.043 (0.040–0.061) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table form-no-dropdowns -->
<details><summary>Numbers: Form without dropdowns</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images | All right at s |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 77 (67–82) | 30 (30–30) | 3.2 (2.7–3.5) | 12 (11–12) | 48 (48–48) | 11 (10–11) | 67 (59–72) |
| gpt-6.2-sol | medium | 4/4 | 78 (66–79) | 39 (28–41) | 2.8 (2.7–3.2) | 11 (11–12) | 52 (47–55) | 11 (11–12) | 68 (58–73) |
| gpt-6.1-terra | medium | 6/6 | 56 (53–59) | 32 (32–35) | 2.5 (2.0–2.7) | 7 (7–7) | 58 (56–59) | 12 (12–16) | 48 (46–52) |
| Opus 5.6 | medium | 6/6 | 54 (53–60) | 35 (35–38) | 2.3 (2.0–2.5) | 8 (6–9) | 63 (63–63) | 14 (10–14) | 50 (48–54) |
| Sonnet 5.6 | medium | 6/6 | 61 (52–65) | 38 (34–39) | 1.8 (1.6–2.2) | 12 (7–13) | 55 (55–59) | 16 (11–39) | 55 (47–60) |
| Haiku 5.5 | high | 4/4 | 66 (61–122) | 36 (33–41) | 1.9 (1.3–2.5) | 16 (13–28) | 64 (57–74) | 21 (14–43) | 58 (53–111) |
| gpt-6-luna | high | 1/4 | 85 (63–134) | 39 (33–47) | 2.7 (2.0–3.7) | 14 (10–21) | 60 (51–76) | 28 (18–33) | 109 |
| Gemini 4 Neon (agy) | medium | 3/3 | 221 (220–234) | 38 (35–38) | 14.1 (11.3–14.1) | 13 (12–13) | 54 (50–63) | 15 (14–17) | 186 (184–198) |
| Gemini 4 Neon (pi) | medium | 3/3 | 141 (139–147) | 33 (33–35) | 6.8 (5.7–7.5) | 13 (11–13) | 50 (50–51) | 16 (12–29) | 122 (118–128) |
| DeepSeek v4.1 1214 | high | 0/3 | 86 (83–101) | 26 (25–34) | 1.8 (1.7–2.1) | 30 (30–30) | 27 (26–61) | 47 (42–60) | – |
| Kimi K3.1 Pro | high, ran max | 1/1 | 221 | 38 | 9.8 | 16 | 83 | 16 | 143 |
| DeepSeek v4.1 1017 | high | 2/3 | 202 (167–214) | 38 (31–42) | 3.8 (3.6–3.9) | 26 (25–30) | 60 (47–62) | 57 (53–59) | 170 (152–188) |
| Qwen 3.8 Flash | high | 3/3 | 123 (113–158) | 32 (31–35) | 5.4 (5.2–9.0) | 12 (10–13) | 60 (56–68) | 28 (12–37) | 105 (101–141) |
| Qwen 4 35B | high | 2/3 | 232 (176–242) | 42 (40–48) | 6.4 (5.6–8.1) | 23 (22–28) | 67 (56–72) | 65 (53–77) | 183 (156–210) |
| MiniMax M4 | high | 0/3 | 175 (126–182) | 41 (28–41) | 3.8 (3.5–4.0) | 30 (20–30) | 58 (53–62) | 57 (55–73) | 168 |
| Mistral 5 Flash | high | 0/3 | 128 (124–158) | 39 (36–40) | 2.7 (2.4–4.0) | 30 (30–30) | 87 (75–95) | 31 (30–40) | 120 |
| GLM 5.3 Flash | high | 1/3 | 187 (176–215) | 41 (40–45) | 3.5 (3.0–3.8) | 30 (24–30) | 66 (58–84) | 56 (53–67) | 196 (184–209) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 213 (198–213) | 93 (89–93) | 1 (1–1) | 0.223 (0.214–0.290) |
| gpt-6.2-sol | medium | 215 (213–235) | 85 (80–94) | 1 (1–1) | 0.088 (0.059–0.110) |
| gpt-6.1-terra | medium | 157 (156–159) | 86 (76–86) | 1 (1–1) | 0.034 (0.032–0.049) |
| Opus 5.6 | medium | 171 (125–192) | 86 (82–88) | 2 (1–2) | 0.248 (0.226–0.258) |
| Sonnet 5.6 | medium | 222 (154–255) | 88 (85–90) | 2 (2–2) | 0.148 (0.121–0.157) |
| Haiku 5.5 | high | 375 (298–779) | 93 (92–95) | 4 (4–7) | 0.011 (0.010–0.018) |
| gpt-6-luna | high | 288 (216–621) | 90 (79–91) | 3 (2–5) | 0.008 (0.005–0.015) |
| Gemini 4 Neon (agy) | medium | 538 (450–573) | 86 (84–87) | 9 (7–9) | 0.403 (0.397–0.423) |
| Gemini 4 Neon (pi) | medium | 248 (223–302) | 83 (82–84) | 6 (5–7) | 0.245 (0.234–0.283) |
| DeepSeek v4.1 1214 | high | 509 (463–569) | 96 (96–96) | 8 (6–10) | 0.009 (0.008–0.011) |
| Kimi K3.1 Pro | high, ran max | 278 | 91 | 4 | 0.139 |
| DeepSeek v4.1 1017 | high | 460 (423–537) | 94 (85–95) | 10 (6–14) | 0.013 (0.013–0.015) |
| Qwen 3.8 Flash | high | 170 (158–170) | 85 (82–86) | 4 (4–7) | 0.009 (0.009–0.011) |
| Qwen 4 35B | high | 381 (332–434) | 97 (97–97) | 6 (5–7) | 0.004 (0.004–0.004) |
| MiniMax M4 | high | 587 (380–649) | 96 (93–96) | 8 (5–10) | 0.076 (0.052–0.078) |
| Mistral 5 Flash | high | 753 (721–798) | 90 (89–93) | 8 (6–11) | 0.039 (0.033–0.040) |
| GLM 5.3 Flash | high | 542 (374–542) | 91 (90–92) | 8 (7–11) | 0.026 (0.020–0.027) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table inkscape -->
<details><summary>Numbers: Inkscape</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 22 (20–23) | 3 (3–4) | 3.4 (3.3–4.1) | 3 (3–4) | 3 (3–3) | 7 (7–12) |
| gpt-6.2-sol | medium | 4/4 | 25 (20–27) | 4 (4–5) | 2.5 (2.2–3.1) | 5 (4–5) | 6 (6–6) | 12 (12–12) |
| gpt-6.1-terra | medium | 6/6 | 16 (15–17) | 3 (3–4) | 2.5 (2.3–3.3) | 3 (3–3) | 6 (6–6) | 11 (11–11) |
| Opus 5.6 | medium | 6/6 | 14 (12–16) | 5 (4–5) | 1.6 (1.4–2.0) | 5 (3–6) | 6 (5–8) | 4 (3–5) |
| Sonnet 5.6 | medium | 6/6 | 16 (15–16) | 4 (4–5) | 1.8 (1.7–1.8) | 5 (5–5) | 5 (5–6) | 4 (4–4) |
| Haiku 5.5 | high | 4/4 | 25 (21–30) | 7 (6–8) | 1.7 (1.6–2.6) | 8 (7–9) | 9 (7–9) | 8 (7–9) |
| gpt-6-luna | high | 4/4 | 25 (22–34) | 6 (4–8) | 3.1 (2.6–4.1) | 4 (4–7) | 6 (6–14) | 13 (8–14) |
| Gemini 4 Neon (agy) | medium | 3/3 | 68 (49–68) | 4 (4–5) | 6.9 (5.7–9.2) | 6 (6–6) | 7 (6–7) | 13 (13–13) |
| Gemini 4 Neon (pi) | medium | 3/3 | 109 (42–120) | 17 (4–19) | 5.6 (5.4–6.4) | 13 (6–14) | 30 (6–32) | 30 (13–30) |
| DeepSeek v4.1 1214 | high | 3/3 | 15 (14–19) | 4 (4–5) | 1.4 (1.3–1.5) | 6 (6–8) | 6 (6–6) | 14 (13–15) |
| Kimi K3.1 Pro | high, ran max | 1/1 | 71 | 5 | 7.9 | 5 | 7 | 8 |
| DeepSeek v4.1 1017 | high | 2/3 | 89 (40–163) | 7 (6–10) | 3.5 (3.0–4.7) | 11 (7–20) | 12 (11–12) | 19 (17–22) |
| Qwen 3.8 Flash | high | 3/3 | 65 (62–134) | 4 (4–10) | 5.2 (4.9–6.3) | 6 (6–12) | 7 (6–13) | 14 (14–17) |
| Qwen 4 35B | high | 3/3 | 34 (22–58) | 6 (5–7) | 3.5 (3.2–3.8) | 7 (5–8) | 10 (9–11) | 13 (13–14) |
| MiniMax M4 | high | 3/3 | 39 (35–42) | 5 (4–6) | 3.6 (3.3–3.8) | 8 (7–8) | 11 (9–12) | 14 (13–22) |
| Mistral 5 Flash | high | 3/3 | 37 (15–64) | 8 (6–12) | 1.9 (1.3–3.1) | 10 (5–12) | 10 (6–22) | 16 (14–16) |
| GLM 5.3 Flash | high | 3/3 | 24 (24–79) | 4 (4–9) | 3.1 (2.4–5.6) | 6 (5–8) | 6 (5–13) | 14 (13–21) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 62 (62–78) | 88 (85–88) | 0 (0–0) | 0.098 (0.091–0.108) |
| gpt-6.2-sol | medium | 105 (89–106) | 78 (67–90) | 0 (0–0) | 0.059 (0.034–0.067) |
| gpt-6.1-terra | medium | 65 (65–65) | 81 (69–81) | 0 (0–0) | 0.017 (0.016–0.024) |
| Opus 5.6 | medium | 86 (54–90) | 83 (77–84) | 1 (1–1) | 0.139 (0.117–0.154) |
| Sonnet 5.6 | medium | 84 (79–85) | 84 (83–84) | 1 (1–1) | 0.067 (0.067–0.067) |
| Haiku 5.5 | high | 144 (115–154) | 92 (91–92) | 2 (2–3) | 0.005 (0.004–0.005) |
| gpt-6-luna | high | 148 (77–308) | 80 (79–86) | 1 (1–2) | 0.004 (0.003–0.008) |
| Gemini 4 Neon (agy) | medium | 115 (114–116) | 75 (74–75) | 2 (2–3) | 0.132 (0.129–0.141) |
| Gemini 4 Neon (pi) | medium | 314 (102–333) | 81 (73–83) | 3 (2–4) | 0.253 (0.116–0.274) |
| DeepSeek v4.1 1214 | high | 51 (51–76) | 82 (81–86) | 1 (1–2) | 0.002 (0.002–0.003) |
| Kimi K3.1 Pro | high, ran max | 44 | 85 | 1 | 0.025 |
| DeepSeek v4.1 1017 | high | 140 (71–221) | 81 (78–91) | 5 (2–6) | 0.007 (0.004–0.008) |
| Qwen 3.8 Flash | high | 63 (58–219) | 73 (72–88) | 3 (3–6) | 0.006 (0.005–0.011) |
| Qwen 4 35B | high | 64 (43–75) | 90 (87–92) | 1 (1–2) | 0.001 (0.001–0.001) |
| MiniMax M4 | high | 80 (77–99) | 86 (86–88) | 2 (1–2) | 0.019 (0.015–0.021) |
| Mistral 5 Flash | high | 114 (45–186) | 65 (54–67) | 2 (1–5) | 0.011 (0.005–0.019) |
| GLM 5.3 Flash | high | 54 (45–109) | 80 (73–84) | 1 (1–4) | 0.004 (0.003–0.008) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table thunderbird -->
<details><summary>Numbers: Thunderbird</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 76 (71–93) | 25 (22–27) | 3.0 (2.8–3.5) | 14 (13–17) | 28 (26–33) | 26 (23–29) |
| gpt-6.2-sol | medium | 4/4 | 84 (82–94) | 26 (25–27) | 2.4 (2.4–2.6) | 20 (18–20) | 25 (24–26) | 20 (18–21) |
| gpt-6.1-terra | medium | 6/6 | 77 (65–86) | 34 (27–40) | 1.8 (1.5–2.4) | 18 (17–20) | 31 (23–33) | 23 (19–25) |
| Opus 5.6 | medium | 6/6 | 84 (78–90) | 54 (48–58) | 1.8 (1.6–2.0) | 17 (17–21) | 32 (29–47) | 18 (16–20) |
| Sonnet 5.6 | medium | 6/6 | 95 (84–98) | 55 (49–59) | 1.8 (1.7–1.9) | 20 (17–23) | 22 (20–23) | 18 (15–20) |
| Haiku 5.5 | high | 4/4 | 84 (70–93) | 46 (35–56) | 1.5 (1.4–1.6) | 20 (19–24) | 33 (27–47) | 22 (20–28) |
| gpt-6-luna | high | 4/4 | 106 (77–145) | 30 (25–39) | 2.9 (2.0–4.2) | 22 (17–27) | 27 (23–33) | 24 (19–36) |
| Gemini 4 Neon (agy) | medium | 3/3 | 302 (263–336) | 27 (26–30) | 12.0 (10.7–14.2) | 21 (19–21) | 26 (26–27) | 26 (26–28) |
| Gemini 4 Neon (pi) | medium | 3/3 | 176 (174–198) | 28 (27–30) | 6.5 (6.0–7.2) | 21 (21–22) | 26 (25–26) | 33 (28–36) |
| DeepSeek v4.1 1214 | high | 3/3 | 90 (70–100) | 30 (26–36) | 1.9 (1.9–2.2) | 23 (21–27) | 28 (22–33) | 25 (25–31) |
| Kimi K3.1 Pro | high, ran max | 1/1 | 262 | 46 | 10.3 | 20 | 54 | 21 |
| DeepSeek v4.1 1017 | high | 3/3 | 177 (116–260) | 30 (26–77) | 4.1 (3.0–4.5) | 25 (23–42) | 28 (23–68) | 34 (22–49) |
| Qwen 3.8 Flash | high | 3/3 | 227 (181–463) | 35 (34–65) | 7.2 (5.9–8.4) | 25 (23–35) | 39 (29–52) | 29 (24–32) |
| Qwen 4 35B | high | 3/3 | 255 (157–285) | 38 (29–40) | 6.0 (5.9–6.6) | 34 (23–35) | 45 (27–49) | 40 (26–41) |
| MiniMax M4 | high | 3/3 | 276 (223–323) | 90 (64–115) | 4.9 (4.2–5.2) | 40 (32–42) | 84 (65–85) | 38 (30–47) |
| Mistral 5 Flash | high | 5/6 | 230 (188–351) | 46 (36–71) | 3.8 (3.2–4.3) | 44 (37–64) | 42 (34–50) | 43 (36–64) |
| GLM 5.3 Flash | high | 3/3 | 174 (167–194) | 43 (37–45) | 3.3 (3.2–3.9) | 31 (28–38) | 45 (37–46) | 38 (31–43) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 312 (275–379) | 90 (87–93) | 1 (1–1) | 0.391 (0.303–0.470) |
| gpt-6.2-sol | medium | 447 (397–467) | 87 (83–89) | 1 (1–1) | 0.170 (0.132–0.212) |
| gpt-6.1-terra | medium | 397 (369–446) | 92 (85–93) | 2 (1–2) | 0.063 (0.053–0.087) |
| Opus 5.6 | medium | 329 (278–418) | 89 (87–91) | 3 (3–3) | 0.406 (0.386–0.446) |
| Sonnet 5.6 | medium | 471 (390–542) | 92 (92–93) | 3 (3–4) | 0.224 (0.191–0.233) |
| Haiku 5.5 | high | 560 (507–680) | 94 (93–95) | 6 (5–6) | 0.015 (0.014–0.017) |
| gpt-6-luna | high | 586 (390–1309) | 90 (88–95) | 5 (3–5) | 0.013 (0.010–0.021) |
| Gemini 4 Neon (agy) | medium | 1073 (979–1135) | 89 (89–90) | 7 (6–7) | 0.583 (0.563–0.608) |
| Gemini 4 Neon (pi) | medium | 563 (556–577) | 88 (88–89) | 4 (4–5) | 0.336 (0.336–0.339) |
| DeepSeek v4.1 1214 | high | 318 (269–426) | 94 (93–95) | 4 (3–7) | 0.007 (0.005–0.008) |
| Kimi K3.1 Pro | high, ran max | 383 | 92 | 4 | 0.169 |
| DeepSeek v4.1 1017 | high | 372 (291–935) | 93 (86–96) | 4 (3–10) | 0.009 (0.008–0.015) |
| Qwen 3.8 Flash | high | 496 (362–969) | 92 (91–95) | 6 (4–16) | 0.018 (0.014–0.032) |
| Qwen 4 35B | high | 646 (381–799) | 98 (97–98) | 6 (5–11) | 0.005 (0.004–0.007) |
| MiniMax M4 | high | 1132 (729–1204) | 96 (95–96) | 8 (6–9) | 0.112 (0.084–0.124) |
| Mistral 5 Flash | high | 1364 (954–2647) | 94 (93–97) | 12 (9–15) | 0.055 (0.043–0.092) |
| GLM 5.3 Flash | high | 677 (636–818) | 92 (91–92) | 5 (4–5) | 0.029 (0.029–0.035) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash table trace -->
<details><summary>Numbers: Trace</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 4/4 | 39 (34–49) | 3 (3–4) | 4.7 (4.4–7.2) | 4 (3–8) | 2 (1–4) | 8 (6–8) |
| gpt-6.2-sol | medium | 4/4 | 53 (38–62) | 4 (3–4) | 5.2 (4.1–6.9) | 6 (6–6) | 1 (1–1) | 6 (5–6) |
| gpt-6.1-terra | medium | 6/6 | 21 (20–31) | 2 (2–6) | 4.7 (4.0–4.9) | 3 (3–5) | 1 (1–3) | 6 (3–10) |
| Opus 5.6 | medium | 6/6 | 36 (33–38) | 4 (3–4) | 0.7 (0.6–0.7) | 14 (13–15) | 1 (1–1) | 13 (13–14) |
| Sonnet 5.6 | medium | 6/6 | 32 (28–35) | 4 (3–4) | 0.7 (0.5–1.6) | 14 (12–15) | 1 (1–1) | 14 (12–17) |
| Haiku 5.5 | high | 3/4 | 83 (60–112) | 4 (4–7) | 4.8 (4.0–5.6) | 10 (7–14) | 2 (1–3) | 10 (7–11) |
| gpt-6-luna | high | 0/4 | 44 (23–56) | 3 (2–6) | 6.6 (5.0–7.8) | 4 (3–6) | 1 (1–3) | 7 (6–11) |
| Gemini 4 Neon (agy) | medium | 3/3 | 138 (114–240) | 7 (3–11) | 13.6 (10.1–14.4) | 10 (8–13) | 4 (1–6) | 10 (7–12) |
| Gemini 4 Neon (pi) | medium | 3/3 | 126 (82–132) | 6 (3–6) | 7.7 (6.3–9.3) | 8 (7–9) | 4 (1–4) | 8 (6–9) |
| DeepSeek v4.1 1214 | high | 0/3 | 164 (139–206) | 3 (2–4) | 6.7 (6.0–9.4) | 20 (20–20) | 0 (0–0) | 20 (19–20) |
| Kimi K3.1 Pro | high, ran max | 0/1 | 699 | 5 | 36.0 | 15 | 1 | 15 |
| DeepSeek v4.1 1017 | high | 0/3 | 675 (373–850) | 4 (4–6) | 18.1 (12.2–25.0) | 20 (20–20) | 0 (0–1) | 20 (20–22) |
| Qwen 3.8 Flash | high | 0/3 | 644 (424–699) | 8 (6–9) | 30.1 (17.5–33.4) | 20 (20–20) | 3 (2–4) | 22 (21–23) |
| Qwen 4 35B | high | 0/3 | 305 (268–308) | 5 (5–5) | 13.7 (11.3–15.0) | 20 (20–20) | 2 (1–2) | 23 (23–24) |
| MiniMax M4 | high | 0/3 | 262 (176–272) | 2 (2–3) | 11.2 (9.0–11.8) | 20 (20–20) | 0 (0–0) | 20 (20–20) |
| Mistral 5 Flash | high | 0/3 | 297 (236–326) | 9 (9–11) | 9.3 (8.5–12.5) | 20 (19–20) | 6 (4–6) | 23 (21–24) |
| GLM 5.3 Flash | high | 0/3 | 386 (362–892) | 5 (4–15) | 20.6 (18.7–43.7) | 14 (14–20) | 1 (1–8) | 17 (17–24) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | medium | 86 (62–122) | 88 (80–90) | 1 (0–1) | 0.155 (0.104–0.181) |
| gpt-6.2-sol | medium | 128 (109–132) | 79 (64–83) | 1 (1–2) | 0.071 (0.061–0.116) |
| gpt-6.1-terra | medium | 65 (65–98) | 80 (69–85) | 1 (1–1) | 0.019 (0.019–0.026) |
| Opus 5.6 | medium | 119 (115–121) | 79 (79–79) | 4 (3–4) | 0.290 (0.282–0.303) |
| Sonnet 5.6 | medium | 142 (107–165) | 83 (79–85) | 3 (3–4) | 0.143 (0.128–0.147) |
| Haiku 5.5 | high | 244 (124–291) | 89 (84–91) | 11 (9–17) | 0.012 (0.010–0.017) |
| gpt-6-luna | high | 86 (62–125) | 85 (75–86) | 4 (1–5) | 0.004 (0.002–0.006) |
| Gemini 4 Neon (agy) | medium | 287 (250–436) | 83 (82–85) | 9 (8–10) | 0.310 (0.299–0.396) |
| Gemini 4 Neon (pi) | medium | 136 (89–144) | 77 (70–79) | 8 (5–10) | 0.224 (0.167–0.257) |
| DeepSeek v4.1 1214 | high | 413 (399–489) | 97 (97–97) | 29 (21–38) | 0.021 (0.016–0.027) |
| Kimi K3.1 Pro | high, ran max | 274 | 91 | 15 | 0.304 |
| DeepSeek v4.1 1017 | high | 510 (456–744) | 75 (72–87) | 44 (25–76) | 0.049 (0.033–0.062) |
| Qwen 3.8 Flash | high | 468 (410–609) | 89 (87–90) | 38 (17–43) | 0.036 (0.022–0.042) |
| Qwen 4 35B | high | 571 (508–609) | 98 (97–98) | 38 (30–41) | 0.016 (0.013–0.017) |
| MiniMax M4 | high | 427 (401–429) | 95 (95–95) | 15 (11–17) | 0.084 (0.070–0.088) |
| Mistral 5 Flash | high | 489 (466–575) | 86 (85–89) | 27 (20–35) | 0.041 (0.033–0.052) |
| GLM 5.3 Flash | high | 332 (313–791) | 84 (80–87) | 27 (24–50) | 0.029 (0.027–0.067) |

</details>
<!-- /render -->
<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash costs -->
<details><summary>Tokens and cost per agent</summary>

| Agent | Passed | Input M | Cached % | Output k | Cost $ | Cost per passed run $ |
| --- | --- | --- | --- | --- | --- | --- |
| gpt-6.3-astra | 40/40 | 7.28 | 91 | 24 | 8.89 | 0.22 |
| gpt-6.2-sol | 40/40 | 8.84 | 85 | 34 | 3.72 | 0.09 |
| gpt-6.1-terra | 71/84 | 13.28 | 86 | 78 | 2.78 | 0.04 |
| Opus 5.6 | 60/60 | 10.39 | 86 | 123 | 15.60 | 0.26 |
| Sonnet 5.6 | 60/60 | 13.14 | 89 | 140 | 8.18 | 0.14 |
| Haiku 5.5 | 36/40 | 12.93 | 93 | 241 | 0.43 | 0.01 |
| gpt-6-luna | 25/40 | 13.07 | 89 | 138 | 0.32 | 0.01 |
| Gemini 4 Neon (agy) | 30/30 | 14.87 | 86 | 211 | 11.15 | 0.37 |
| Gemini 4 Neon (pi) | 30/30 | 10.19 | 82 | 190 | 9.50 | 0.32 |
| DeepSeek v4.1 1214 | 15/30 | 12.34 | 96 | 325 | 0.31 | 0.02 |
| Kimi K3.1 Pro | 8/10 | 2.62 | 92 | 53 | 1.53 | 0.19 |
| DeepSeek v4.1 1017 | 17/28 | 13.13 | 90 | 360 | 0.45 | 0.03 |
| Qwen 3.8 Flash | 21/30 | 12.33 | 91 | 360 | 0.56 | 0.03 |
| Qwen 4 35B | 19/30 | 12.17 | 97 | 386 | 0.20 | 0.01 |
| MiniMax M4 | 15/30 | 15.83 | 95 | 214 | 1.99 | 0.13 |
| Mistral 5 Flash | 15/33 | 24.98 | 92 | 370 | 1.23 | 0.08 |
| GLM 5.3 Flash | 15/30 | 13.65 | 90 | 382 | 0.76 | 0.05 |

</details>
<!-- /render -->

</details>

<details><summary>Where the time goes: per kind of question, and inside hyprmasq's tool</summary>

The form's seconds per kind of question, of Terra and Sonnet 5.6:

<!-- render baseline-0.57.0,sonnet-5.6 kinds form -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/kinds-form-dark.svg">
  <img alt="Seconds per question by kind, a bar per model. Over all runs: checkbox 3.0 s, slider 1.7 s, text 1.7 s, dropdown 4.3 s" src="benchmarks/kinds-form.svg">
</picture>
<!-- /render -->

<!-- render baseline-0.57.0,sonnet-5.6 kinds form-no-dropdowns -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/kinds-form-no-dropdowns-dark.svg">
  <img alt="Seconds per question by kind, a bar per model. Over all runs: checkbox 3.0 s, slider 2.2 s, text 0.9 s" src="benchmarks/kinds-form-no-dropdowns.svg">
</picture>
<!-- /render -->

The time of `act`, hyprmasq's tool that sends input and returns what changed, over all runs:

<!-- render opus-5.6,sonnet-5.6,baseline-0.57.0,tested-models,qwen3.8-flash,glm-5.3-flash,gpt-6.2,gpt-6.2-sol-forgejo,gemini-4-neon,gemini-4-neon-openrouter,qwen4-35b,minimax-m4,gpt-6.3-astra,deepseek-v4.1-flash-1214,mistral-5-flash act -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/act-dark.svg">
  <img alt="Time in finished act calls: Input pacing 3907 s, Settle wait 2838 s, Redraw watch 2874 s, Pauses 634 s, Rest 2866 s" src="benchmarks/act.svg">
</picture>
<!-- /render -->

</details>

## Tasks

| Task | What the agent does |
| --- | --- |
| Board | Places nine labels on a motherboard photo in Firefox, by HTML5 drag-and-drop (`dnd`) or by pointer events (`pointer`). |
| Calc | Reads five intranet reports in Firefox, then fills, calculates and saves a LibreOffice sheet. |
| File manager | Renames a report and moves it into another folder in Nautilus. |
| Forgejo | Uploads a file in Chromium and connects a release dashboard through an OAuth popup, while the user types notes in another window of the same browser. |
| Form | Answers a 25-question GTK 4 questionnaire and submits it, with dropdowns among its questions or without them. |
| Inkscape | Moves a rectangle exactly 2 px to the right and saves the drawing. |
| Pano | Turns a panorama in Firefox until the ship on the sea is in the centre, and saves that view. Only in [Changes](#changes). |
| Stock check | Goes through a list of 400 entries, ticks the 12 that are damaged and submits their number, in seven UI toolkits. Only in [Changes](#changes). |
| Thunderbird | Sets up the mail account, finds the answer in the inbox and replies in the right thread. |
| Trace | Draws along the bank of a river in a photo in Firefox. |

## Toolkits

The same questionnaire in ten UI toolkits, on Wayland and on X11.

<!-- render form-toolkits toolkits -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/form-toolkits-toolkits-dark.svg">
  <img alt="Wall time per run of each agent, a panel per toolkit. Each bar is the median wall time with the median time in hyprmasq&#x27;s tools inside it, and each dot one run." src="benchmarks/form-toolkits-toolkits.svg">
</picture>
<!-- /render -->

<details><summary>Notes: the toolkits, and the failed and notable runs</summary>

The same questionnaire in GTK 3, Qt 6, Tk, and as an HTML page in Electron and CEF. GTK 3,
Electron and CEF also ran on X11 through XWayland, Tk only there, and CEF also rendering
off-screen. Three agents ran each toolkit three times, at `medium`. GTK spends the most
time in tools because its windows take longest to settle after input: 6 to 9 s a run
against 2 to 4 s for the other toolkits.

| Toolkit | Agent | Run | What happened |
| --- | --- | --- | --- |
| Electron | Sonnet | 1 | Failed: ticked Anvil as well as Kettle and Lantern on question 9. |
| Electron, CEF, CEF off-screen | Sol | 1 | Passed, after 179 s, 355 s and 146 s before the first desktop call, which wall time includes. |
| | all agents | | Four tool errors were corrected in the runs and count: three invalid arguments and one call to a window that had closed. |

</details>

<!-- render form-toolkits toolkits-table -->
<details><summary>Numbers per toolkit and agent</summary>

**Outcome and time**

| Toolkit | Agent | Passed | Wall s | In tools s | Settle wait s | Turn s | Calls | Actions | Corrections |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GTK 4 | gpt-6.1-sol | 3/3 | 109 (88–120) | 36 (35–43) | 7 (6–9) | 3.4 (3.0–3.9) | 14 (13–23) | 62 (60–72) | 1 |
| GTK 4 | gpt-6.1-terra | 3/3 | 63 (62–68) | 37 (36–37) | 6 (6–7) | 1.6 (1.5–1.6) | 13 (12–13) | 59 (58–60) | 0 |
| GTK 4 | Sonnet 5.5 | 3/3 | 75 (69–91) | 36 (32–36) | 6 (6–6) | 2.6 (2.4–3.3) | 15 (13–17) | 57 (54–59) | 4 |
| GTK 3 | gpt-6.1-sol | 3/3 | 91 (88–170) | 35 (35–46) | 7 (6–12) | 3.1 (3.0–3.4) | 15 (14–26) | 70 (67–72) | 3 |
| GTK 3 | gpt-6.1-terra | 3/3 | 88 (66–93) | 46 (35–48) | 8 (7–9) | 1.7 (1.5–1.8) | 21 (14–22) | 74 (69–81) | 2 |
| GTK 3 | Sonnet 5.5 | 3/3 | 80 (76–92) | 35 (33–35) | 6 (6–8) | 2.5 (2.3–2.5) | 19 (17–22) | 70 (65–71) | 8 |
| GTK 3 (X11) | gpt-6.1-sol | 3/3 | 121 (118–131) | 41 (41–49) | 6 (6–9) | 3.0 (2.7–3.3) | 21 (21–25) | 65 (59–72) | 0 |
| GTK 3 (X11) | gpt-6.1-terra | 3/3 | 98 (83–98) | 45 (43–48) | 8 (6–8) | 1.4 (1.4–1.5) | 26 (22–26) | 68 (68–69) | 0 |
| GTK 3 (X11) | Sonnet 5.5 | 3/3 | 108 (104–146) | 43 (42–50) | 9 (7–10) | 2.3 (2.3–2.6) | 30 (27–37) | 72 (70–73) | 19 |
| Qt 6 | gpt-6.1-sol | 3/3 | 76 (65–107) | 24 (24–24) | 2 (2–3) | 3.0 (2.9–4.3) | 10 (10–12) | 67 (64–69) | 2 |
| Qt 6 | gpt-6.1-terra | 3/3 | 45 (45–46) | 26 (23–26) | 2 (2–2) | 1.7 (1.4–1.8) | 8 (8–10) | 67 (66–70) | 3 |
| Qt 6 | Sonnet 5.5 | 3/3 | 62 (55–84) | 25 (24–29) | 3 (2–4) | 2.9 (2.0–3.5) | 15 (10–18) | 68 (66–68) | 13 |
| Tk (X11) | gpt-6.1-sol | 3/3 | 95 (84–99) | 31 (30–33) | 3 (3–5) | 2.9 (2.1–3.1) | 18 (17–19) | 64 (60–70) | 0 |
| Tk (X11) | gpt-6.1-terra | 3/3 | 62 (56–80) | 31 (29–31) | 4 (2–4) | 1.5 (1.4–2.2) | 15 (14–19) | 67 (62–69) | 0 |
| Tk (X11) | Sonnet 5.5 | 3/3 | 60 (59–75) | 25 (25–28) | 3 (3–3) | 2.5 (2.3–2.6) | 12 (12–21) | 60 (58–64) | 2 |
| Electron | gpt-6.1-sol | 3/3 | 76 (73–239) | 24 (23–27) | 4 (3–4) | 2.7 (2.5–3.1) | 13 (12–13) | 68 (66–71) | 2 |
| Electron | gpt-6.1-terra | 3/3 | 57 (56–63) | 31 (30–32) | 4 (4–4) | 1.7 (1.7–2.2) | 9 (9–10) | 70 (70–72) | 3 |
| Electron | Sonnet 5.5 | 2/3 | 72 (50–86) | 23 (22–27) | 3 (3–4) | 3.2 (2.4–3.6) | 12 (10–17) | 61 (57–61) | 7 |
| Electron (X11) | gpt-6.1-sol | 3/3 | 62 (59–70) | 23 (22–31) | 3 (3–4) | 2.7 (1.9–2.7) | 11 (11–14) | 71 (69–71) | 3 |
| Electron (X11) | gpt-6.1-terra | 3/3 | 53 (51–55) | 25 (24–26) | 3 (3–3) | 1.6 (1.5–1.7) | 12 (12–14) | 84 (71–85) | 3 |
| Electron (X11) | Sonnet 5.5 | 3/3 | 60 (57–87) | 26 (24–30) | 4 (3–5) | 2.2 (2.1–2.4) | 14 (14–22) | 64 (63–76) | 6 |
| CEF | gpt-6.1-sol | 3/3 | 106 (82–427) | 31 (28–32) | 4 (4–4) | 3.6 (3.2–4.3) | 12 (11–13) | 71 (65–74) | 2 |
| CEF | gpt-6.1-terra | 3/3 | 57 (51–57) | 32 (30–32) | 4 (4–4) | 1.8 (1.7–1.9) | 10 (8–10) | 72 (66–74) | 3 |
| CEF | Sonnet 5.5 | 3/3 | 77 (61–88) | 30 (25–30) | 4 (4–4) | 2.5 (2.4–3.3) | 15 (11–21) | 67 (64–70) | 8 |
| CEF (X11) | gpt-6.1-sol | 3/3 | 77 (77–81) | 27 (24–28) | 3 (3–3) | 3.3 (2.8–3.7) | 12 (11–13) | 69 (68–71) | 3 |
| CEF (X11) | gpt-6.1-terra | 3/3 | 57 (55–67) | 29 (24–38) | 4 (3–5) | 1.6 (1.6–2.0) | 13 (12–14) | 74 (73–78) | 3 |
| CEF (X11) | Sonnet 5.5 | 3/3 | 56 (47–66) | 25 (22–26) | 3 (2–4) | 2.2 (1.9–2.4) | 14 (11–15) | 63 (62–64) | 6 |
| CEF off-screen (X11) | gpt-6.1-sol | 3/3 | 84 (67–206) | 28 (26–29) | 2 (2–3) | 3.1 (2.6–3.3) | 12 (10–14) | 70 (67–76) | 3 |
| CEF off-screen (X11) | gpt-6.1-terra | 3/3 | 56 (56–59) | 27 (27–28) | 2 (2–3) | 1.8 (1.6–1.8) | 12 (11–12) | 70 (70–72) | 3 |
| CEF off-screen (X11) | Sonnet 5.5 | 3/3 | 70 (63–86) | 27 (27–34) | 3 (3–4) | 2.4 (2.4–2.9) | 15 (13–17) | 71 (68–78) | 8 |

**Tokens and cost**

| Toolkit | Agent | Input k | Cached % | Cost $ |
| --- | --- | --- | --- | --- |
| GTK 4 | gpt-6.1-sol | 293 (267–529) | 91 (86–91) | 0.112 (0.095–0.164) |
| GTK 4 | gpt-6.1-terra | 247 (241–248) | 87 (83–91) | 0.050 (0.040–0.058) |
| GTK 4 | Sonnet 5.5 | 291 (259–337) | 92 (90–93) | 0.117 (0.095–0.126) |
| GTK 3 | gpt-6.1-sol | 294 (286–565) | 94 (94–95) | 0.075 (0.073–0.149) |
| GTK 3 | gpt-6.1-terra | 472 (290–509) | 92 (89–94) | 0.062 (0.044–0.091) |
| GTK 3 | Sonnet 5.5 | 367 (316–523) | 93 (93–94) | 0.122 (0.113–0.172) |
| GTK 3 (X11) | gpt-6.1-sol | 482 (472–571) | 91 (91–94) | 0.142 (0.141–0.150) |
| GTK 3 (X11) | gpt-6.1-terra | 630 (486–653) | 95 (94–95) | 0.074 (0.061–0.078) |
| GTK 3 (X11) | Sonnet 5.5 | 651 (598–781) | 95 (94–95) | 0.192 (0.172–0.230) |
| Qt 6 | gpt-6.1-sol | 191 (190–230) | 94 (85–94) | 0.053 (0.053–0.102) |
| Qt 6 | gpt-6.1-terra | 178 (178–190) | 88 (88–90) | 0.035 (0.033–0.035) |
| Qt 6 | Sonnet 5.5 | 246 (175–372) | 93 (91–93) | 0.089 (0.074–0.131) |
| Tk (X11) | gpt-6.1-sol | 374 (372–407) | 91 (91–92) | 0.119 (0.113–0.128) |
| Tk (X11) | gpt-6.1-terra | 307 (281–405) | 92 (92–93) | 0.046 (0.042–0.056) |
| Tk (X11) | Sonnet 5.5 | 245 (244–378) | 91 (91–91) | 0.097 (0.097–0.144) |
| Electron | gpt-6.1-sol | 256 (243–256) | 88 (81–89) | 0.096 (0.093–0.122) |
| Electron | gpt-6.1-terra | 208 (207–232) | 88 (88–89) | 0.040 (0.038–0.042) |
| Electron | Sonnet 5.5 | 218 (167–382) | 91 (88–93) | 0.106 (0.072–0.129) |
| Electron (X11) | gpt-6.1-sol | 217 (217–290) | 93 (87–93) | 0.061 (0.061–0.116) |
| Electron (X11) | gpt-6.1-terra | 229 (229–271) | 88 (88–90) | 0.044 (0.039–0.052) |
| Electron (X11) | Sonnet 5.5 | 300 (294–577) | 92 (92–94) | 0.110 (0.109–0.174) |
| CEF | gpt-6.1-sol | 257 (235–261) | 92 (89–93) | 0.073 (0.072–0.093) |
| CEF | gpt-6.1-terra | 232 (183–232) | 89 (87–89) | 0.041 (0.038–0.041) |
| CEF | Sonnet 5.5 | 305 (215–498) | 93 (90–93) | 0.108 (0.092–0.168) |
| CEF (X11) | gpt-6.1-sol | 234 (216–255) | 91 (90–94) | 0.075 (0.063–0.083) |
| CEF (X11) | gpt-6.1-terra | 284 (226–317) | 91 (89–91) | 0.044 (0.037–0.056) |
| CEF (X11) | Sonnet 5.5 | 283 (169–319) | 91 (91–92) | 0.110 (0.072–0.117) |
| CEF off-screen (X11) | gpt-6.1-sol | 232 (192–281) | 93 (90–94) | 0.072 (0.056–0.081) |
| CEF off-screen (X11) | gpt-6.1-terra | 223 (213–234) | 91 (86–91) | 0.038 (0.035–0.048) |
| CEF off-screen (X11) | Sonnet 5.5 | 296 (235–357) | 92 (90–93) | 0.118 (0.092–0.126) |

</details>
<!-- /render -->

## Changes

Studies of a change against the build before it, and results that newer runs replaced.

<details><summary>Page scrolls (#174 to #177): every task before and after</summary>

The runs after the change are of [#174](https://github.com/nyrda/hyprmasq/pull/174) to [#177](https://github.com/nyrda/hyprmasq/pull/177) before their review: a hidden window kept awake for a second after a
wait, so that page scrolls go on in Firefox and Thunderbird ([#174](https://github.com/nyrda/hyprmasq/pull/174)), views aligned on all processors ([#175](https://github.com/nyrda/hyprmasq/pull/175)), inner
steps of a page scroll that wait for 50 ms of quiet ([#176](https://github.com/nyrda/hyprmasq/pull/176)), and a first step of half a page at the notch distance that
the window's last page scroll measured ([#177](https://github.com/nyrda/hyprmasq/pull/177)). The runs before are of main at
[d6d8bc5](https://github.com/nyrda/hyprmasq/commit/d6d8bc5) with the stock task of [#173](https://github.com/nyrda/hyprmasq/pull/173). Sonnet 5.5 through Claude
Code with an API key and gpt-6.2-sol through Codex, both at medium, ran each task three times on each build, the two
builds interleaved in one dispatch on one machine on 2 Dec 2026. The fixes from the review of [#175](https://github.com/nyrda/hyprmasq/pull/175) to [#177](https://github.com/nyrda/hyprmasq/pull/177) came after
these runs. Replays of the calls of the runs after the change, on [#177](https://github.com/nyrda/hyprmasq/pull/177)'s final head, measured the same page scrolls
within a few hundredths of a second, and the same endings.

The stock task ([#173](https://github.com/nyrda/hyprmasq/pull/173)) pages through a list of 400 entries and ticks the 12 tagged as damaged, in seven toolkits. On
it the time in hyprmasq's tools fell by 12 to 21 s a run in GTK 4, GTK 3, Qt, Tk and Electron, and stayed at 39 s in
Chromium. In Firefox, 11 of the 23 page scrolls before the change stopped after one notch, and the agents scrolled
mostly by notches. After it, they paged through the list with 112 page scrolls, none stopped early, which takes longer
in tools than scrolling by notches: 42 s instead of 31 s. The forms took 2 to 3 s less in tools a run. The tasks that
do not scroll took about as long on both builds.

<!-- render page-scroll-after compare page-scroll-before -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/page-scroll-after-compare-page-scroll-before-dark.svg">
  <img alt="Wall time per run of each task before the change and after it: the median over all agents, with the median time in hyprmasq&#x27;s tools inside it, a dot per run, and the runs passed." src="benchmarks/page-scroll-after-compare-page-scroll-before.svg">
</picture>
<!-- /render -->

| Task | Build | What happened in the failed runs |
| --- | --- | --- |
| Form without dropdowns, Qt 6 | after | Codex sent no request for 29 minutes after a hyprmasq call that had completed, until the run's timeout. |
| Stock check, Qt 6 | after | The same. |
| Thunderbird | after | Twice Sonnet replied with the room of the week 10 booking, the task's lookalike, and said itself that its dates did not match. |

A run of gpt-6.2-sol in Electron passed, but Codex sent its last message 1100 s after its last call, the dot past the
scale's edge.

<!-- render page-scroll-after compare-table page-scroll-before -->
<details><summary>Numbers before → after</summary>

| Task | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Board-dnd | 6/6 → 6/6 | 36 → 40 | 12 → 12 | 4.4 → 3.9 | 6 → 6 | 9 → 9 | 10 → 9 |
| Board-pointer | 6/6 → 6/6 | 37 → 39 | 12 → 13 | 5.2 → 4.1 | 4 → 5 | 9 → 9 | 9 → 10 |
| Calc | 6/6 → 6/6 | 62 → 58 | 16 → 16 | 2.2 → 2.2 | 15 → 15 | 18 → 20 | 16 → 16 |
| File manager | 6/6 → 6/6 | 19 → 22 | 5 → 5 | 1.8 → 2.1 | 6 → 6 | 8 → 8 | 8 → 8 |
| Forgejo | 6/6 → 6/6 | 68 → 66 | 19 → 19 | 2.2 → 2.0 | 14 → 14 | 21 → 21 | 14 → 13 |
| Form with dropdowns, GTK 4 | 6/6 → 6/6 | 79 → 81 | 37 → 35 | 2.5 → 2.4 | 13 → 16 | 56 → 54 | 35 → 32 |
| Form without dropdowns, GTK 4 | 6/6 → 6/6 | 69 → 65 | 35 → 32 | 2.3 → 2.3 | 12 → 10 | 54 → 50 | 14 → 24 |
| Form with dropdowns, GTK 3 | 6/6 → 6/6 | 86 → 83 | 39 → 36 | 2.3 → 2.4 | 18 → 19 | 60 → 59 | 42 → 40 |
| Form with dropdowns, Qt 6 | 6/6 → 6/6 | 68 → 63 | 26 → 24 | 2.5 → 2.5 | 14 → 14 | 61 → 59 | 20 → 19 |
| Form without dropdowns, Qt 6 | 6/6 → 5/6 | 61 → 52 | 24 → 21 | 2.5 → 2.9 | 10 → 10 | 55 → 54 | 21 → 14 |
| Form with dropdowns, Tk (X11) | 6/6 → 6/6 | 81 → 89 | 34 → 31 | 1.9 → 1.9 | 22 → 19 | 68 → 58 | 34 → 44 |
| Inkscape | 6/6 → 6/6 | 18 → 19 | 4 → 4 | 2.2 → 2.2 | 4 → 4 | 5 → 6 | 11 → 12 |
| Pano | 6/6 → 6/6 | 30 → 26 | 8 → 8 | 2.5 → 2.5 | 6 → 6 | 4 → 4 | 6 → 6 |
| Stock check, GTK 4 | 6/6 → 6/6 | 144 → 114 | 62 → 41 | 2.1 → 1.9 | 31 → 31 | 48 → 48 | 46 → 46 |
| Stock check, Chromium | 6/6 → 6/6 | 110 → 106 | 39 → 39 | 1.9 → 1.9 | 30 → 30 | 44 → 47 | 38 → 42 |
| Stock check, Electron | 6/6 → 6/6 | 132 → 114 | 53 → 38 | 2.2 → 2.1 | 28 → 28 | 44 → 44 | 38 → 39 |
| Stock check, Firefox | 6/6 → 6/6 | 100 → 107 | 31 → 42 | 2.1 → 1.8 | 26 → 31 | 44 → 48 | 30 → 40 |
| Stock check, GTK 3 | 6/6 → 6/6 | 142 → 142 | 67 → 47 | 1.8 → 2.0 | 34 → 36 | 52 → 52 | 50 → 49 |
| Stock check, Qt 6 | 6/6 → 5/6 | 121 → 107 | 50 → 38 | 2.1 → 1.9 | 29 → 28 | 43 → 46 | 39 → 39 |
| Stock check, Tk (X11) | 6/6 → 6/6 | 129 → 117 | 55 → 38 | 2.1 → 2.1 | 32 → 34 | 48 → 50 | 46 → 47 |
| Thunderbird | 6/6 → 4/6 | 87 → 82 | 31 → 28 | 2.3 → 2.3 | 21 → 19 | 28 → 28 | 21 → 21 |
| Trace | 6/6 → 6/6 | 32 → 31 | 3 → 3 | 4.7 → 4.2 | 4 → 4 | 1 → 1 | 6 → 7 |

</details>
<!-- /render -->

</details>

<details><summary>Path and enlarged zooms (#88, #90): every task before and after</summary>

The trace runs of this study are of main at
[9685fcf](https://github.com/nyrda/hyprmasq/commit/9685fcf), with `act`'s `path` action,
which replaced `drag` ([d249957](https://github.com/nyrda/hyprmasq/commit/d249957)), and zooms under
768 pixels enlarged by a whole factor, which that commit added.
The same agents ran every task on the build before them too. Before the change, trace
took a median of 20 clicks and strokes a run, and 8 s in tools instead of 3 s.
The other tasks took about as long on both builds.

<!-- render path-zoom-after compare path-zoom-before -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/path-zoom-after-compare-path-zoom-before-dark.svg">
  <img alt="Wall time per run of each task before the change and after it: the median over all agents, with the median time in hyprmasq&#x27;s tools inside it, a dot per run, and the runs passed." src="benchmarks/path-zoom-after-compare-path-zoom-before.svg">
</picture>
<!-- /render -->

| Task | Build | What happened in the failed runs |
| --- | --- | --- |
| trace | after | Sonnet covered 92% of the waterline and left its lowest 19 rows uncovered. |
| board | both | Every failure, in both variants, was the same model error: gpt-6.1-sol or gpt-6.1-terra aimed the CPU power headers' label at the 5-pin header beside the memory slots. After the change, the agents moved every label with `path`. |
| thunderbird | before | A reply left out the room. |

<!-- render path-zoom-after compare-table path-zoom-before -->
<details><summary>Numbers before → after</summary>

| Task | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Board-dnd | 12/12 → 11/12 | 33 → 35 | 13 → 13 | 3.9 → 3.5 | 4 → 4 | 9 → 9 | 10 → 8 |
| Board-pointer | 9/12 → 9/12 | 43 → 39 | 13 → 13 | 3.7 → 4.4 | 6 → 5 | 9 → 9 | 10 → 7 |
| Calc | 8/8 → 8/8 | 60 → 53 | 18 → 16 | 2.0 → 1.8 | 16 → 16 | 19 → 16 | 24 → 24 |
| Forgejo | 8/8 → 8/8 | 53 → 52 | 20 → 21 | 1.8 → 1.8 | 15 → 15 | 22 → 22 | 20 → 20 |
| Form with dropdowns | 12/12 → 12/12 | 78 → 79 | 37 → 35 | 1.9 → 2.1 | 18 → 18 | 62 → 62 | 36 → 26 |
| Thunderbird | 7/8 → 8/8 | 80 → 83 | 33 → 31 | 2.0 → 2.1 | 18 → 20 | 26 → 28 | 22 → 24 |
| Trace | 12/12 → 11/12 | 34 → 25 | 8 → 3 | 4.2 → 4.0 | 4 → 4 | 20 → 1 | 6 → 6 |

</details>
<!-- /render -->

</details>

<details><summary>The release set of 19–27 Oct 2026: seven models on four tasks</summary>

The six models of the initial baseline at `9ae9280` on 19 Oct, and Terra on later builds, as
[Method](#method) gives.

<!-- render release-0.1.0,terra-tasks scoreboard -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/terra-tasks-scoreboard-dark.svg">
  <img alt="Runs passed and cost. 74 of 84 runs passed. A row per task shows the share of each agent&#x27;s runs of it that passed, and the rows below each agent&#x27;s runs passed and cost per passed run." src="benchmarks/terra-tasks-scoreboard.svg">
</picture>

<details><summary>Which runs each model had, on which build</summary>

- Terra ran on later builds than the other models: fa3f170 on 26–27 Oct 2026, and Forgejo on 05ce488, with #87, on 27 Oct. The others ran the initial baseline, 9ae9280, on 19 Oct 2026.

</details>
<!-- /render -->

<!-- render release-0.1.0,terra-tasks time -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/time-dark.svg">
  <img alt="Wall time per run of each agent, a panel per task. Each bar is the median wall time with the median time in hyprmasq&#x27;s tools inside it, and each dot one run." src="benchmarks/time.svg">
</picture>
<!-- /render -->

| Task | What the agent does |
| --- | --- |
| Board | Places nine labels on a motherboard photo in Firefox, with HTML5 drag-and-drop. |
| Calc | Reads five intranet reports in Firefox, then fills, calculates and saves a LibreOffice sheet. |
| Forgejo | Uploads a file in Chromium and connects a release dashboard through an OAuth popup, while the user types notes in another window of the same browser. |
| Thunderbird | Sets up the mail account, finds the answer in the inbox and replies in the right thread. |

Every Forgejo run kept the notes the user typed in the same browser meanwhile. Terra ran
on a later build than the other models, so its times reflect both the model and
hyprmasq's changes since ([Setup](#method)).

| Task | Agent | Run | What happened |
| --- | --- | --- | --- |
| Board | all baseline agents | | 140 of the 150 drags landed where they had to. The other 10 were the models' target errors, none hyprmasq's, and the agents corrected all but the three below in their runs. |
| Board | Haiku | 1 | Failed: left the SATA ports off their part. |
| Board | Sol | 2 | Failed: misplaced the CPU power headers and the M.2 slots. |
| Board | Terra | 1 | Failed: put the CPU power headers' label on the five-pin header beside the memory slots, where the agent had aimed it. |
| Board | DeepSeek | 1–3 | Failed: ended at the provider's limit of 64 images, after 1733, 1741 and 624 s and 65, 61 and 57 calls, with 0, 1 and 5 labels placed right. |
| Calc | Haiku | 3 | Failed: selected E14 and saved the summary formulas in E14 and E15 instead of B14 and B15. The input reached the cells it aimed at, the model chose the wrong column. |
| Calc | DeepSeek | 1, 3 | Failed: ended at the provider's limit of 64 images with the sheet unsaved. |
| Calc | DeepSeek | 2 | Counts as failed: saved a correct sheet, which the VM's check passes, but ended at the provider's limit of 64 images before the agent finished. |
| Calc | Sonnet | | Passed after asking for `triple_click`, which `act` does not take. The server refused it without sending input. |
| Forgejo | Terra | | Passed its three runs on `05ce488`. Its earlier attempt that failed, and why, is under [Changes](#changes). |
| Forgejo | baseline agents | 17 of 18 | The GTK portal's file chooser mapped 0.36–0.72 s after the `act` that opened it had returned. The result did not show the chooser, so the agent needed another look. |
| Forgejo | Haiku | 1, 2 | Passed. The first recovered from a `stale_shot` refusal, the second added 15 s of pauses, which count as tool time. |
| Thunderbird | Opus | 2 | Passed, with quiet waits of 0.5–3 s set on 18 calls, 47.4 s in all. |
| Thunderbird | DeepSeek | 1 | Passed, with 36.7 s of pauses. |
| Thunderbird | Terra | 3 | Passed after a refused 10-second pause and a wrong reply target at first. Those calls and their time count. |

<!-- render release-0.1.0,terra-tasks table board -->
<details><summary>Numbers: Board</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 2/3 | 53 (48–58) | 13 (12–13) | 6.0 (5.1–7.1) | 6 (5–6) | 9 (9–9) | 8 (7–8) |
| gpt-6.1-terra | medium | 2/3 | 31 (29–36) | 12 (12–13) | 4.2 (3.9–4.9) | 3 (3–5) | 9 (9–9) | 10 (3–12) |
| gpt-6-astra | medium | 3/3 | 50 (48–53) | 12 (12–12) | 6.2 (5.7–6.3) | 5 (5–5) | 9 (9–9) | 7 (7–8) |
| Opus 5.5 | medium | 3/3 | 47 (44–57) | 13 (12–13) | 6.4 (6.0–6.9) | 5 (4–6) | 9 (9–9) | 6 (5–7) |
| Sonnet 5.5 | medium | 3/3 | 32 (28–32) | 12 (12–13) | 3.1 (2.4–4.7) | 4 (4–5) | 9 (9–10) | 9 (8–11) |
| Haiku 5.5 | medium | 2/3 | 53 (52–92) | 16 (15–27) | 2.9 (2.5–4.6) | 9 (7–21) | 11 (9–15) | 12 (10–30) |
| DeepSeek v4.1 1017 | medium, ran high | 0/3 | 1733 (624–1741) | 27 (19–43) | 17.6 (11.1–28.3) | 61 (57–65) | 26 (17–38) | 65 (65–65) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 119 (101–119) | 82 (77–86) | 1 (1–1) | 0.055 (0.054–0.073) |
| gpt-6.1-terra | medium | 64 (63–94) | 80 (79–86) | 1 (1–1) | 0.019 (0.018–0.022) |
| gpt-6-astra | medium | 101 (100–101) | 82 (82–89) | 1 (1–1) | 0.304 (0.231–0.305) |
| Opus 5.5 | medium | 55 (53–84) | 74 (73–81) | 2 (2–3) | 0.124 (0.118–0.153) |
| Sonnet 5.5 | medium | 52 (52–53) | 74 (74–74) | 1 (1–1) | 0.051 (0.048–0.053) |
| Haiku 5.5 | medium | 164 (115–439) | 85 (82–93) | 5 (5–9) | 0.007 (0.006–0.012) |
| DeepSeek v4.1 1017 | medium, ran high | 1906 (1210–1956) | 95 (93–95) | 40 (33–59) | 0.345 (0.237–0.382) |

</details>
<!-- /render -->
<!-- render release-0.1.0,terra-tasks table calc -->
<details><summary>Numbers: Calc</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 3/3 | 87 (87–93) | 22 (20–23) | 3.4 (3.2–4.2) | 17 (16–17) | 31 (28–36) | 23 (21–27) |
| gpt-6.1-terra | medium | 3/3 | 45 (45–49) | 16 (15–17) | 1.7 (1.4–1.7) | 14 (13–14) | 17 (15–19) | 27 (25–28) |
| gpt-6-astra | medium | 3/3 | 92 (87–95) | 18 (17–19) | 3.7 (3.7–4.4) | 16 (15–16) | 19 (18–23) | 19 (17–20) |
| Opus 5.5 | medium | 3/3 | 68 (67–76) | 17 (16–18) | 3.2 (3.0–3.4) | 16 (13–17) | 15 (14–18) | 15 (12–16) |
| Sonnet 5.5 | medium | 3/3 | 58 (51–66) | 19 (19–20) | 2.4 (2.1–2.5) | 14 (13–16) | 16 (16–24) | 14 (14–15) |
| Haiku 5.5 | medium | 2/3 | 68 (53–71) | 18 (18–22) | 1.9 (1.5–2.3) | 17 (17–19) | 15 (15–28) | 19 (14–31) |
| DeepSeek v4.1 1017 | medium, ran high | 0/3 | 126 (123–154) | 27 (27–32) | 3.1 (2.5–3.4) | 30 (28–31) | 71 (64–79) | 65 (65–69) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 327 (301–328) | 88 (84–92) | 2 (2–2) | 0.127 (0.102–0.140) |
| gpt-6.1-terra | medium | 269 (256–302) | 86 (84–87) | 2 (1–2) | 0.057 (0.052–0.069) |
| gpt-6-astra | medium | 279 (275–303) | 93 (93–94) | 2 (2–2) | 0.546 (0.539–0.570) |
| Opus 5.5 | medium | 234 (225–261) | 88 (88–89) | 4 (3–4) | 0.254 (0.247–0.264) |
| Sonnet 5.5 | medium | 221 (196–278) | 88 (87–89) | 3 (3–4) | 0.118 (0.111–0.139) |
| Haiku 5.5 | medium | 358 (299–375) | 91 (88–91) | 7 (6–7) | 0.011 (0.010–0.011) |
| DeepSeek v4.1 1017 | medium, ran high | 523 (450–565) | 88 (88–89) | 10 (9–11) | 0.106 (0.093–0.112) |

</details>
<!-- /render -->
<!-- render release-0.1.0,terra-tasks table forgejo -->
<details><summary>Numbers: Forgejo</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 3/3 | 72 (62–87) | 18 (18–21) | 3.0 (2.4–3.7) | 15 (15–17) | 22 (22–22) | 26 (26–28) |
| gpt-6.1-terra | medium | 3/3 | 58 (55–66) | 19 (18–19) | 2.1 (1.7–2.2) | 15 (15–15) | 22 (22–22) | 26 (26–26) |
| gpt-6-astra | medium | 3/3 | 91 (82–91) | 19 (19–19) | 3.5 (3.5–3.9) | 16 (16–16) | 21 (21–21) | 24 (20–28) |
| Opus 5.5 | medium | 3/3 | 80 (72–109) | 19 (19–24) | 3.3 (2.8–3.8) | 17 (16–22) | 22 (21–28) | 14 (14–26) |
| Sonnet 5.5 | medium | 3/3 | 51 (38–53) | 15 (15–16) | 2.3 (1.8–3.1) | 14 (11–16) | 19 (16–20) | 12 (9–14) |
| Haiku 5.5 | medium | 3/3 | 60 (56–65) | 25 (21–34) | 1.8 (1.4–2.1) | 21 (16–21) | 23 (20–39) | 16 (14–23) |
| DeepSeek v4.1 1017 | medium, ran high | 3/3 | 66 (64–76) | 20 (19–22) | 2.4 (2.2–2.5) | 18 (18–20) | 24 (23–27) | 20 (19–22) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 305 (305–349) | 88 (88–89) | 2 (2–2) | 0.115 (0.114–0.124) |
| gpt-6.1-terra | medium | 291 (291–291) | 89 (88–90) | 1 (1–1) | 0.051 (0.050–0.054) |
| gpt-6-astra | medium | 331 (328–332) | 93 (91–93) | 2 (2–2) | 0.609 (0.606–0.676) |
| Opus 5.5 | medium | 304 (276–449) | 90 (89–92) | 3 (3–4) | 0.264 (0.254–0.338) |
| Sonnet 5.5 | medium | 194 (158–251) | 86 (86–88) | 2 (2–3) | 0.107 (0.087–0.122) |
| Haiku 5.5 | medium | 345 (295–409) | 91 (90–91) | 4 (3–4) | 0.009 (0.008–0.010) |
| DeepSeek v4.1 1017 | medium, ran high | 211 (203–246) | 86 (86–86) | 4 (3–5) | 0.043 (0.042–0.053) |

</details>
<!-- /render -->
<!-- render release-0.1.0,terra-tasks table thunderbird -->
<details><summary>Numbers: Thunderbird</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 3/3 | 107 (83–108) | 27 (23–28) | 3.0 (2.9–3.3) | 19 (18–21) | 30 (21–31) | 31 (24–33) |
| gpt-6.1-terra | medium | 3/3 | 65 (63–83) | 34 (27–36) | 1.5 (1.4–1.8) | 18 (17–20) | 30 (23–32) | 23 (19–25) |
| gpt-6-astra | medium | 3/3 | 106 (87–129) | 24 (21–29) | 3.7 (3.5–4.0) | 17 (15–21) | 24 (20–34) | 22 (19–28) |
| Opus 5.5 | medium | 3/3 | 139 (129–160) | 56 (46–70) | 3.9 (3.8–3.9) | 19 (19–22) | 35 (34–36) | 20 (20–22) |
| Sonnet 5.5 | medium | 3/3 | 90 (82–90) | 33 (33–35) | 2.3 (2.1–2.8) | 21 (20–24) | 30 (30–32) | 22 (21–25) |
| Haiku 5.5 | medium | 3/3 | 73 (73–87) | 34 (32–42) | 2.2 (1.8–2.2) | 17 (17–22) | 26 (23–26) | 21 (20–32) |
| DeepSeek v4.1 1017 | medium, ran high | 3/3 | 218 (175–387) | 71 (58–76) | 3.8 (3.0–5.7) | 35 (33–42) | 46 (35–54) | 41 (36–58) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | medium | 459 (427–534) | 88 (88–89) | 2 (2–2) | 0.162 (0.154–0.198) |
| gpt-6.1-terra | medium | 398 (359–464) | 90 (90–92) | 2 (1–2) | 0.066 (0.052–0.075) |
| gpt-6-astra | medium | 389 (342–514) | 94 (89–94) | 2 (2–2) | 0.768 (0.703–0.891) |
| Opus 5.5 | medium | 446 (363–522) | 92 (90–93) | 5 (5–6) | 0.359 (0.345–0.397) |
| Sonnet 5.5 | medium | 434 (427–588) | 91 (91–93) | 4 (4–5) | 0.177 (0.174–0.208) |
| Haiku 5.5 | medium | 347 (343–488) | 91 (91–92) | 5 (4–6) | 0.009 (0.009–0.012) |
| DeepSeek v4.1 1017 | medium, ran high | 699 (557–980) | 91 (90–92) | 13 (8–14) | 0.133 (0.105–0.177) |

</details>
<!-- /render -->
<!-- render release-0.1.0,terra-tasks costs -->
<details><summary>Tokens and cost per agent</summary>

| Agent | Passed | Input M | Cached % | Output k | Cost $ | Cost per passed run $ |
| --- | --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | 11/12 | 3.67 | 88 | 20 | 1.42 | 0.13 |
| gpt-6.1-terra | 11/12 | 3.14 | 88 | 15 | 0.58 | 0.05 |
| gpt-6-astra | 12/12 | 3.40 | 92 | 18 | 6.75 | 0.56 |
| Opus 5.5 | 12/12 | 3.27 | 90 | 43 | 3.12 | 0.26 |
| Sonnet 5.5 | 12/12 | 2.90 | 89 | 33 | 1.40 | 0.12 |
| Haiku 5.5 | 10/12 | 3.98 | 91 | 64 | 0.11 | 0.01 |
| DeepSeek v4.1 1017 | 6/12 | 9.51 | 92 | 209 | 1.83 | 0.30 |

</details>
<!-- /render -->

</details>

<details><summary>Terra's Forgejo attempts on fa3f170, and the rerun with #87</summary>

On `fa3f170`, Terra passed eight of nine Forgejo attempts. The user held Shift for a capital at the moment of the
agent's click, which arrived as Shift+click, since the agent's window shares Chromium's Wayland connection with the
user's. The typed message went into the folder field, and the agent's fix took a second commit, which fails the
task. #87 sends such a click with the sender's modifiers. A VM reproduction put the text in the folder field in 26
of 26 trials before the fix, and in the commit summary in 15 of 15 after it.

Terra's three Forgejo runs in the release set are on `05ce488`, with #87.
[terra-forgejo-attempts.json](benchmarks/data/terra-forgejo-attempts.json) keeps all twelve attempts.

</details>

<details><summary>Form at three efforts, 25–26 Oct 2026</summary>

<!-- render form-25 time -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/form-25-time-dark.svg">
  <img alt="Wall time per run of each agent in the Form with dropdowns task. Each bar is the median wall time with the median time in hyprmasq&#x27;s tools inside it, and each dot one run." src="benchmarks/form-25-time.svg">
</picture>
<!-- /render -->

A questionnaire in a GTK 4 app with 25 questions, each of which says its answer: tick
checkboxes, set sliders, type texts and choose in dropdowns, then press Submit. It
measures speed alone. Three models ran at `low`, `medium` and `high` effort, three times
each. Every run passed with every answer right. Three runs per effort do not rank the
efforts. Two calls with invalid actions were refused before any input, and both runs
recovered.

<!-- render form-25 table form -->
<details><summary>Numbers: Form with dropdowns</summary>

**Outcome and time**

| Agent | Effort | Passed | Wall s | In tools s | Turn s | Calls | Actions | Images | All right at s |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | low | 3/3 | 98 (90–144) | 36 (35–37) | 3.5 (2.7–3.8) | 15 (14–16) | 63 (57–70) | 36 (34–44) | 91 (84–136) |
| gpt-6.1-sol | medium | 3/3 | 112 (92–133) | 35 (34–36) | 3.2 (2.8–3.5) | 16 (13–19) | 69 (61–74) | 42 (34–43) | 105 (84–126) |
| gpt-6.1-sol | high | 3/3 | 95 (90–112) | 36 (36–38) | 3.2 (3.1–3.5) | 14 (13–15) | 61 (59–75) | 35 (34–35) | 88 (82–104) |
| gpt-6.1-terra | low | 3/3 | 66 (61–68) | 37 (35–37) | 1.5 (1.3–1.8) | 13 (13–14) | 58 (58–60) | 31 (17–36) | 62 (56–63) |
| gpt-6.1-terra | medium | 3/3 | 68 (67–69) | 37 (36–37) | 1.7 (1.7–1.8) | 13 (13–13) | 60 (60–66) | 35 (17–36) | 65 (61–66) |
| gpt-6.1-terra | high | 3/3 | 66 (62–75) | 37 (36–39) | 1.6 (1.5–1.7) | 13 (13–15) | 59 (54–64) | 17 (17–38) | 63 (60–72) |
| Sonnet 5.5 | low | 3/3 | 79 (66–114) | 34 (33–44) | 2.6 (2.4–2.8) | 15 (13–22) | 63 (54–79) | 47 (19–50) | 68 (60–96) |
| Sonnet 5.5 | medium | 3/3 | 80 (78–85) | 37 (33–38) | 2.8 (2.4–2.8) | 14 (14–17) | 62 (55–63) | 25 (25–39) | 72 (69–77) |
| Sonnet 5.5 | high | 3/3 | 74 (72–85) | 36 (34–36) | 2.3 (2.2–2.3) | 15 (15–20) | 56 (55–57) | 31 (20–45) | 67 (62–72) |

**Tokens and cost**

| Agent | Effort | Input k | Cached % | Output k | Cost $ |
| --- | --- | --- | --- | --- | --- |
| gpt-6.1-sol | low | 334 (293–336) | 92 (90–94) | 1 (1–1) | 0.096 (0.074–0.112) |
| gpt-6.1-sol | medium | 354 (265–435) | 91 (85–91) | 2 (1–2) | 0.114 (0.109–0.139) |
| gpt-6.1-sol | high | 296 (276–304) | 91 (86–92) | 1 (1–1) | 0.098 (0.091–0.116) |
| gpt-6.1-terra | low | 258 (246–304) | 91 (85–92) | 1 (1–1) | 0.044 (0.040–0.053) |
| gpt-6.1-terra | medium | 260 (247–278) | 91 (86–92) | 1 (1–1) | 0.041 (0.039–0.058) |
| gpt-6.1-terra | high | 247 (247–320) | 92 (90–92) | 1 (1–2) | 0.039 (0.039–0.056) |
| Sonnet 5.5 | low | 316 (256–576) | 92 (90–94) | 2 (2–4) | 0.129 (0.095–0.177) |
| Sonnet 5.5 | medium | 279 (276–373) | 92 (92–93) | 3 (2–3) | 0.106 (0.103–0.132) |
| Sonnet 5.5 | high | 320 (301–411) | 92 (90–93) | 2 (2–3) | 0.126 (0.117–0.137) |

</details>
<!-- /render -->

</details>

## Method

<details><summary>Scope</summary>

- **No run disturbed the user:** in none of the runs on this page did the user's focus
  or visible workspace change, or a window open on the user's workspace.
- **One to six runs per model and task** in Models, and three in the earlier sets, so the figures describe these
  runs and do not rank the models in general.
- **Each section lists its failed runs** and why they failed: the models' target
  errors, such as a label dropped on the wrong part, runs that ran out of their call budget, DeepSeek's runs in the
  release set that ended at its provider's limit of 64 images, and one Forgejo attempt whose cause
  [05ce488](https://github.com/nyrda/hyprmasq/commit/05ce488) fixed. In none did hyprmasq deliver
  input elsewhere than the agent aimed it, apart from that attempt.
- **Models:** Terra and Luna are OpenAI's `gpt-6.1-terra` and `gpt-6-luna` through Codex, as are `gpt-6.2-sol`
  and `gpt-6.3-astra`, Opus and Sonnet 5.6 and Haiku 5.5 Anthropic's Claude
  models through Claude Code, Gemini 4 Neon through the Antigravity CLI and through pi with OpenRouter held to Google Vertex, and Kimi K3.1 Pro,
  DeepSeek v4.1 Flash 1017, Qwen 3.8 Flash and GLM 5.3 Flash run through pi, DeepSeek v4.1 Flash 1214 through pi with DeepSeek's API, Qwen 4 35B through pi with OpenRouter held to Featherless, MiniMax M4 through pi with OpenRouter held to MiniMax, and Mistral 5 Flash through pi with Mistral's API. Costs are what the requests cost at the providers' API list prices, also where a subscription
  paid for them. The figures' cost is per passed run: the cost of all runs
  over those that passed.

</details>

<details><summary>0.6.0 against 0.5.1</summary>

The [rules](../bench/comparison-release-0.6.0.json) were committed before the first run. The runs took place on
2026-12-31, on the task units, prompt, Omarchy desktop and pinned harnesses of the [comparison](comparison.md#method),
whose runs are not pooled with these: Claude Code 2.1.354 and Codex CLI 0.179.0 with the user's logins, both at
`medium`, in rootless GPU containers on a Ryzen 5 5600X with an Intel Arc A310 and Hyprland 0.57.2.

- **Builds:** the tag `v0.5.1`, the same commit again as the control, and main at
  [d27d2217](https://github.com/nyrda/hyprmasq/commit/d27d2217), whose plugin, tools and MCP server are those of 0.6.0
  but for the version they report. One slot ran an agent's repetition of a task on all three builds, one after the other
  and in a balanced order.
- **The sums** add up the 16 task units' medians, so long tasks weigh more in them.
- **The changes** weigh every task the same: geometric means over the 16 task units of the new build's median over the
  old one's, times over passed runs and cost over all runs at API list prices. The intervals are bootstrap intervals that resample the runs
  within each unit and build. An improvement counts only where its interval excludes no change and it lies outside the
  control's interval, as both agents' times do.
- **Time per task** takes the median over both agents, and over Firefox and Chromium in the photo tasks and Calc.
- **The failed run** is gpt-6.3-astra's on 0.5.1, which dropped a label on a connector beside the right one.
- **Opus's cost:** part of it is likely the tools' descriptions, which grew by about a quarter, mostly for `act` and the
  new `macro` tool.
- **Run again:** a revoked login stopped one run of the control, Opus on the GTK 4 form with dropdowns. By the rules, that repetition
  ran again on all three builds, and all three passed. No run was left out for load.

</details>

<details><summary>How the runs are read</summary>

A change is judged by what the agents did before and after it, from the MCP log, the
agent's transcript and Hyprland's events in the VM:

- whether the task passed, wall time, number of calls, time spent in tools and
  hyprmasq's own share of it
- extra looks: a `screenshot`, or an `act` without actions, right after a result that did
  not show the agent what it needed
- misses: input whose result shows no change, a wrong target, or a way back from a wrong
  page or entry
- the model's time from a result to its next call.

After each run the agent is asked where hyprmasq slowed it down. The debrief points to
where to look in the logs. It is no evidence on its own: an agent knows only the run it
had, and cannot compare it with a run of another version. The benchmark does not measure
the clipboard.

The tables show medians, with the range in brackets. Wall time runs from the agent's
start to its end, without the VM's boot and the debrief. In tools is the time inside MCP
calls. Turn is the median gap outside them: from the start to the first call, between
calls, and from the last result to the end. Input k counts the prompt tokens of all
requests in thousands, cache reads and writes included, and Cached % is the share read
from the cache. Output k includes thinking. Cost $ leaves out the debrief: Claude Code
and pi report their own, and for Codex, which runs on a ChatGPT subscription, it is what
the same requests would cost on OpenAI's API at its list prices on the day. Codex reports
no cache writes, so its estimate prices all uncached input at the input rate.

The form task's seconds per question run from the previous final answer to this one, the
model's time included. Question 1 is a checkbox, so the checkbox column includes the time
from the start to the first answer. All right at s is when every answer on screen was
first right at once. Corrections are summed over a row's runs. Settle wait s is the time
a run's `act` calls waited for the window to be quiet after their input.

</details>

<details><summary>Models: the set of 29 Oct 2026</summary>

hyprmasq, its MCP server and the tasks are at
[`210dfbe`](https://github.com/nyrda/hyprmasq/commit/210dfbef3e8133907ea5ef3036493237e410edc8), main with Hyprland
0.57.0, in [baseline-0.57.0.json](benchmarks/data/baseline-0.57.0.json). The runs took place on 2026-10-29 in offline
VMs at `1920x1080@1`.

`bench/dispatch.py` spread them over three machines, eight VMs at once, each on two physical cores of its own: three
on an AMD Ryzen 7 5800X3D, three on a Ryzen 7 PRO 4750U and two on a Ryzen 5 5600X. `bench/calibrate.py` measured no
slower tool calls with that many VMs at once on each. Each machine took about an equal share of each agent's runs of
each task, so that times compare between agents. Terra's twelve more runs of each board variant ran last, the same day.

- Codex CLI 0.165.0 with a ChatGPT login: `gpt-6.1-terra`.
- Claude Code 2.1.312 with an Anthropic API key: `claude-sonnet-5-5`, whose runs are in
  [sonnet-5.5.json](benchmarks/data/sonnet-5.5.json) since Sonnet 5.6 took its place in Models.

The 144 runs cost an estimated $6.89 at API list prices.

</details>

<details><summary>Models: the set of 2 Nov 2026</summary>

The runs took place on 2026-11-02 at `a54734a`, with the call budget below added to the bench runner. Its plugin,
tools and MCP server are main's [`6c09d56`](https://github.com/nyrda/hyprmasq/commit/6c09d56), with Hyprland 0.57.0.
They are in [tested-models.json](benchmarks/data/tested-models.json). Opus, Haiku and Luna ran their repetitions over
three machines, two or three VMs at once on each: the Ryzen 7 5800X3D, the Ryzen 7 PRO
4750U and the Ryzen 5 5600X. DeepSeek ran on the 5800X3D and Kimi on the 4750U.

`run.py --max-calls` set each task's budget: 20 for board, files, inkscape and trace, 30 for the form without
dropdowns, 34 for calc, 36 for Forgejo, 64 for Thunderbird and 72 for the form with dropdowns. A call past it ends the
run.

- Codex CLI 0.165.0 and 0.166.0 with a ChatGPT login: `gpt-6-luna` at `high`.
- Claude Code 2.1.312 and 2.1.316 with a Claude login: `claude-opus-5-5` at `medium` and `claude-haiku-5-5` at
  `high`.
- pi 1.4.0: `kimi-k3.1-pro` at `high`, which pi ran at `max`, and `deepseek-v4.1-flash` at `high`.

Opus's runs are in [opus-5.5.json](benchmarks/data/opus-5.5.json) since Opus 5.6 took its place in Models. The 158 runs
cost an estimated $11.59 at API list prices, Opus's $8.85 of it.

</details>

<details><summary>Models: Qwen 3.8 Flash, 4 Nov 2026</summary>

The runs took place on 2026-11-04 at main's [`e2acd79`](https://github.com/nyrda/hyprmasq/commit/e2acd79), with
Hyprland 0.57.1. They are in [qwen3.8-flash.json](benchmarks/data/qwen3.8-flash.json). Qwen 3.8 Flash, an open model
that can run on local GPUs, ran each task three times through opencode-go, once on each of the machines of the set of
2 Nov: the Ryzen 7 5800X3D, the Ryzen 7 PRO 4750U and the Ryzen 5 5600X, three VMs at once on each, each VM on cores of
its own, two physical cores on the first two and one on the 5600X. The call budgets are those of the set of 2 Nov.

- pi 1.5.0 on the 5800X3D and 1.4.0 on the others: `opencode-go/qwen3.8-flash` at `high`.

An Inkscape run that the provider ended with an error after four calls, with the drawing unsaved, ran again on the
same machine and counts in its place.

The 30 runs cost $0.56 at the provider's prices.

</details>

<details><summary>Models: GLM 5.3 Flash, 4 Nov 2026</summary>

The runs took place on 2026-11-04 at main's [`e2acd79`](https://github.com/nyrda/hyprmasq/commit/e2acd79), with
Hyprland 0.57.1, the build of Qwen 3.8 Flash's set. They are in [glm-5.3-flash.json](benchmarks/data/glm-5.3-flash.json).
GLM 5.3 Flash ran each task three times through opencode-go, once on each of the same three machines, three VMs at
once on each, on the same cores as Qwen's. The call budgets are those of the set of 2 Nov.

- pi 1.5.0 on the 5800X3D and 1.4.0 on the others: `opencode-go/glm-5.3-flash` at `high`.

The 30 runs cost $0.76 at the provider's prices.

</details>

<details><summary>Models: gpt-6.2-sol, 18 Nov 2026</summary>

The runs took place on 2026-11-18, the day OpenAI released the model, at main's
[`0c3f8ed`](https://github.com/nyrda/hyprmasq/commit/0c3f8ed), with Hyprland 0.57.2. They are in
[gpt-6.2.json](benchmarks/data/gpt-6.2.json). Sol ran each task but Forgejo four times, two on each of two machines of
the set of 2 Nov: the Ryzen 7 PRO 4750U and the Ryzen 5 5600X, three VMs at once on each, each VM on cores of its own,
two physical cores on the 4750U and one on the 5600X. The call budgets are those of the set of 2 Nov.

- Codex CLI 0.169.1 with a ChatGPT login, from a copy pinned on each machine: `gpt-6.2-sol` at `medium`. Codex's own
  default for it is `low`.

In Forgejo, Sol uploads the file and then stops at Forgejo's consent screen to ask the user whether to grant the
dashboard read and write access to Mara's account. With no user to answer, such a run fails, though neither hyprmasq nor
the model failed the task. Its Forgejo runs are therefore those of 13 Dec, with `run.py --user-reply`, which the user's
reply reaches in the agent's turn: see gpt-6.3-astra's set below. No other run of the set ended without saying "Done",
or asked the user in its turn.

`gpt-6.2-astra` ran in this set too, and gpt-6.3-astra, the model that replaces it, took its place on this page.

The 36 runs cost an estimated $3.12 at API list prices.

</details>

<details><summary>Models: Gemini 4 Neon, 20 and 21 Nov 2026</summary>

The runs took place on 2026-11-20 at main's [`0c3f8ed`](https://github.com/nyrda/hyprmasq/commit/0c3f8ed), the build
of gpt-6.2's set, with Hyprland 0.57.2, from the same VM drivers. They are in
[gemini-4-neon.json](benchmarks/data/gemini-4-neon.json). Gemini 4 Neon ran each task three times, once on each of the
three machines of the set of 2 Nov: the Ryzen 7 5800X3D, the Ryzen 7 PRO 4750U and the Ryzen 5 5600X, one VM at once on
each, on two physical cores of its own. The call budgets are those of the set of 2 Nov.

- Antigravity CLI 1.5.13 with a Google login on its Pro plan, from a copy pinned on each machine: `gemini-4-neon` at
  `medium`, which agy runs as its variant `gemini-4-neon-medium`. agy's own default is `high`.

On a Google AI subscription, Neon runs only in the Antigravity CLI, `agy`, which has no option to turn off its own tools. Each run
gives it an agent of its own, with agy's default prompt, hyprmasq's tools and `read_file` alone (see
[bench/README.md](../bench/README.md#antigravity)). agy does not hand the model an MCP tool's images: it saves each to a
file and the model opens it with `read_file`, a request of its own. 298 of the 646 requests opened a screenshot, and
the model's requests, about 7 seconds each, took 82% of the wall time.

`dispatch.py --quota-pace` started each run only while the login's quota covered it and the runs in flight. The
30 runs took 52% of the plan's 5-hour limit for Gemini models and 14% of its weekly one, and the quota never held a
run back. They would cost an estimated $11.15 at Google's API list prices, and their agent time totalled 95.4 minutes,
9.7 of them in tools.

Google's API has no such restriction. A second set ran Neon through pi and OpenRouter on 2026-11-21 at main's
[`af2f3f4`](https://github.com/nyrda/hyprmasq/commit/af2f3f4), the build whose `act` schema Gemini's API takes without
`MALFORMED_FUNCTION_CALL`. It ran each task three times on the Ryzen 7 5800X3D, two VMs at once, without call budgets,
and is in [gemini-4-neon-openrouter.json](benchmarks/data/gemini-4-neon-openrouter.json).

- pi 1.6.0 with an OpenRouter key: `openrouter/google/gemini-4-neon` at `medium`, held to the provider
  `google-vertex` without fallbacks. OpenRouter's record of each of the 463 requests, debriefs included, names Vertex.

pi hands the model each screenshot within the tool's result, so the 30 runs took 14 requests a run against agy's 22,
each about as long as agy's, 8.4 seconds against 8.0, and the runs took three quarters of agy's time. The runs cost
$9.50 at OpenRouter's prices, the same as Google's list prices, and their agent time totalled 71.0 minutes, 10.2 of
them in tools.

Google AI Studio is the slower way to the same model for this work. An earlier set ran each task twice through pi and
OpenCode Zen, which serves Neon from AI Studio, and is in
[gemini-4-neon-zen.json](benchmarks/data/gemini-4-neon-zen.json). Neon generated about 117 tokens a second on each
route, but each request waited about 8.8 seconds before it, against 4.6 through Vertex and 4.5 in agy. That took up
what the API saves on requests: the Zen runs took as long as agy's, 1926 seconds over the tasks' medians against 1878,
and 1428 through Vertex. A Thunderbird run there that a request timing out at Zen held up for 330 seconds ran again.

</details>

<details><summary>Models: Qwen 4 35B, 5 Dec 2026</summary>

The runs took place on 2026-12-05 at main's [`2be5dd5`](https://github.com/nyrda/hyprmasq/commit/2be5dd5), with
Hyprland 0.57.2. They are in [qwen4-35b.json](benchmarks/data/qwen4-35b.json). Qwen 4 35B-A3B, an open model with 3
billion of its 35 billion parameters active, which can run on local GPUs, ran each task three times on the Ryzen 7
5800X3D, two VMs at once, each on two physical cores of its own. The call budgets are those of the set of 2 Nov.

- pi 1.8.0 with an OpenRouter key: `openrouter/qwen/qwen4-35b-a3b` at `high`, held to Featherless's `bf16` endpoint
  without fallbacks. OpenRouter's record of each of the 686 requests, debriefs included, names Featherless.

OpenRouter answered five requests of three runs with 429, the model rate-limited upstream, and pi sent them again.
That held up a files run by 6 seconds, a run of the form with dropdowns by 15 and a run of the form without dropdowns
by 26. The runs count as they ran. The 30 runs cost $0.20 at OpenRouter's prices.

TensorX serves the same weights at the same prices, and answers sooner, but takes at most 64 images in a request.
pi sends every screenshot of the session in each request, so a long run passes that limit: TensorX refused the request of a run of the
form with dropdowns that held its 66th image, which ended the run before it finished. Five of the 30
runs through Featherless held more than 64 images, up to 103, and four of them passed. The set therefore ran through
Featherless. The first repetition on TensorX is in [qwen4-35b-tensorx.json](benchmarks/data/qwen4-35b-tensorx.json),
not in the figures. It passed the tasks that Featherless's first repetition passed, but the form it ended. A request
took 3.2 seconds on TensorX and 8.2 through Featherless, the agent's time outside the tools over its requests, and
the ten runs took 788 seconds on TensorX against 2057 for Featherless's first repetition. They cost $0.11 at TensorX's prices.

</details>

<details><summary>Models: MiniMax M4, 5 Dec 2026</summary>

The runs took place on 2026-12-05 at `036882a`, the `act` change that main's
[`57aa711`](https://github.com/nyrda/hyprmasq/commit/57aa711) merged in #181, with Hyprland 0.57.2. They are in
[minimax-m4.json](benchmarks/data/minimax-m4.json). MiniMax M4 ran each task three times on the Ryzen 7 5800X3D, two
VMs at once, each on two physical cores of its own. The call budgets are those of the set of 2 Nov.

- pi 1.8.0 with an OpenRouter key: `openrouter/minimax/minimax-m4` at `high`, held to MiniMax's endpoint without
  fallbacks. M4 always reasons, so it has no effort without it.

The schema of `act` leaves the items of an action's array untyped. M4's tool calls through OpenRouter then send every
number of an array as a string, such as `["412", "88"]` for a click. With the items typed as a number, a string or an
array, a test request got numbers, but that takes an `anyOf`, which made Gemini's API fail most `act` calls. `act` at main's `e2f2e77` refused them: its first runs, of board, had 12 calls refused
that way and were stopped. `act` now takes a string that spells a number wherever it takes a number, and the set ran
again on that build. None of its calls was refused for a number given as a string.

No request failed or was sent again. The 30 runs cost $1.99 at OpenRouter's prices, and their debriefs $0.79 more.

</details>

<details><summary>Models: gpt-6.3-astra, 13 Dec 2026</summary>

The runs took place on 2026-12-13 at main's [`c592465`](https://github.com/nyrda/hyprmasq/commit/c592465), with
Hyprland 0.57.2. They are in [gpt-6.3-astra.json](benchmarks/data/gpt-6.3-astra.json). gpt-6.3-astra ran each task
four times on the Ryzen 5 5600X of the set of 2 Nov, three VMs at once, each on one physical core of its own, as half
of gpt-6.2's runs did. The call budgets are those of the set of 2 Nov.

- Codex CLI 0.177.4 with a ChatGPT login, from a copy pinned on the machine: `gpt-6.3-astra` at `medium`, which is also
  Codex's own default for it. Codex 0.175.0 refused the model with a ChatGPT login.

In Forgejo, Astra uploads the file and then stops at Forgejo's consent screen to ask the user whether to grant the
dashboard read and write access to Mara's account, as gpt-6.2-sol does. Both models ask in the middle of their turn,
with Codex's `request_user_input_async`, whose answer arrives as a new user message in the running turn, and wait for it
with Codex's `clock.sleep`. `codex exec` has no way to send that message, so a first set of Astra's Forgejo runs slept
two to five minutes before it ended its turn, and one of them, which began its last message with "Done with the
upload", got no reply at all. `run.py --user-reply` now sends the user's reply into the running turn, through an
app-server of the run's own (`bench/codex_reply.py`). Astra's and Sol's Forgejo runs ran again with it on 2026-12-13,
four of each, with Codex 0.177.4, as 0.169.1 has no way to reach the turn. Sol's are in
[gpt-6.2-sol-forgejo.json](benchmarks/data/gpt-6.2-sol-forgejo.json). In all four of Astra's and three of Sol's, the
model asked in its turn and the reply reached it within three seconds. The fourth of Sol's asked by ending its turn and
got the reply then. Each then approved the access and connected the dashboard. The first set's Forgejo runs are not in
the datasets.

No response of OpenAI's took longer than 14 seconds. Astra's 40 runs cost an estimated $8.89 at API list prices, and
Sol's four Forgejo runs $0.61.

</details>

<details><summary>Models: DeepSeek v4.1 Flash 1214, 14 Dec 2026</summary>

The runs took place on 2026-12-14 at `5d00e8a`, main's [`ddc1f10`](https://github.com/nyrda/hyprmasq/commit/ddc1f10)
with the dispatcher's `pi-keys`, which changes nothing in the VM, with Hyprland 0.57.2. They are in
[deepseek-v4.1-flash-1214.json](benchmarks/data/deepseek-v4.1-flash-1214.json), and 1017's runs beside them in
[deepseek-v4.1-flash-1017-together.json](benchmarks/data/deepseek-v4.1-flash-1017-together.json). Each model ran each
task three times, spread over the Ryzen 7 5700X, the Ryzen 7 PRO 4750U and the Ryzen 5 5600X, two or three VMs at once
on each, and for 1017 four runs on the Ryzen 7 5800X3D, one VM at once, each VM on two physical cores of its own.
`--balance` gave each machine an equal share of each model's runs of a task where the counts allowed. The call budgets
are those of the set of 2 Nov.

- pi 1.10.0 on every machine, with a DeepSeek API key: `deepseek/deepseek-flash` at `high`, which DeepSeek's API
  served as 1214 on that day.
- pi 1.10.0 with an OpenRouter key: `openrouter/deepseek/deepseek-v4.1-flash-1017` at `high`, held to Together's
  endpoint without fallbacks.

1214 is served only by DeepSeek and Cloudflare on OpenRouter. Cloudflare takes at most 32 images in a request, which
pi sends with every turn, and the runs had up to 99. Cloudflare also refused many requests on the first day with
429. A first set through it was stopped and is not in the datasets. Together took a request of 100 images, as did
DeepSeek's API.

No request failed or was sent again. pi priced 1214's requests at DeepSeek's peak rates, twice the rates of the hours
they ran in, so the dataset has its costs halved: the 30 runs cost $0.31 at DeepSeek's list prices. The account paid
$0.42 for them, their debriefs and a few test requests. 1017's 30 runs cost $0.44, what OpenRouter charged.

</details>

<details><summary>Models: Mistral 5 Flash, 17 and 18 Dec 2026</summary>

The runs took place on 2026-12-17 at main's [`d9cb466`](https://github.com/nyrda/hyprmasq/commit/d9cb466), and
Thunderbird's on 2026-12-18 at main's [`dbc9d421`](https://github.com/nyrda/hyprmasq/commit/dbc9d421), with Hyprland
0.57.2. They are in [mistral-5-flash.json](benchmarks/data/mistral-5-flash.json). Mistral 5 Flash ran each task three
times and Thunderbird six, spread over the Ryzen 7 5700X, the Ryzen 7 PRO 4750U and the Ryzen 5 5600X, two or three VMs
at once on each, each VM on two physical cores of its own. `--balance` gave each machine one run of each task, and two
of Thunderbird. The call budgets are those of the set of 2 Nov.

- pi 1.10.0 on every machine, with a Mistral API key: `mistral/mistral-5-flash` at `high`. pi 1.10.0 does not list
  the model yet, so each machine's `models.json` adds it, through Mistral's Conversations API, at Mistral's list
  prices of $0.21, $0.025 and $0.60 per million input, cached input and output tokens.

Mistral 5 Flash always reasons: its API takes `low`, `high` and `max`, and refuses `none` and `medium`. The
Conversations API that pi uses also refuses `max`. Mistral's API takes up to 100 images in a request, and the runs
had up to 80.

One run, of the form with dropdowns, lost the connection to Mistral's API on its machine. pi sent the request again
three times, the last about 20 s later, and the run went on and passed. No other request failed. The 33 runs cost $1.23
at Mistral's list prices, and their debriefs $0.32 more.

</details>

<details><summary>Models: Opus 5.6 and Sonnet 5.6, 21 Dec 2026</summary>

The runs took place on 2026-12-21, the day Anthropic released the models, at main's
[`d190df2`](https://github.com/nyrda/hyprmasq/commit/d190df2), with Hyprland 0.57.2. They are in
[opus-5.6.json](benchmarks/data/opus-5.6.json) and [sonnet-5.6.json](benchmarks/data/sonnet-5.6.json). Each model ran
each task six times, spread over the Ryzen 7 5700X, the Ryzen 7 PRO 4750U and the Ryzen 5 5600X, two or three VMs at
once on each, each VM on two physical cores of its own. `--balance` gave each machine two runs of each task and model.
The call budgets are those of the set of 2 Nov.

- Claude Code 2.1.354 with a Claude login, from a copy pinned on each machine: `claude-opus-5-6` and
  `claude-sonnet-5-6` at `medium`, which is also Claude Code's own default for both. It is the first version that
  knows the models.

Claude Code loaded the tools' schemas through `ToolSearch`, its default, which the sets of 29 Oct and 2 Nov did not.
The models replace Opus 5.5 and Sonnet 5.5 in Models, whose runs of those sets are in
[opus-5.5.json](benchmarks/data/opus-5.5.json) and [sonnet-5.5.json](benchmarks/data/sonnet-5.5.json), see
[5.6 beside 5.5](#claude-5-6).

No run failed or ran again. The 120 runs cost an estimated $23.78 at API list prices, Opus's $15.60 of it.

</details>

<details><summary>The release set: Board, Calc, Forgejo and Thunderbird</summary>

The six models of the initial baseline ran on 2026-10-19 at
[`9ae9280`](https://github.com/nyrda/hyprmasq/commit/9ae92806c9f8de43e428b0bdba9b17fbaeafe48f),
in [release-0.1.0.json](benchmarks/data/release-0.1.0.json), whose name is an internal
label, not a released version. Terra ran Board, Calc and Thunderbird at
[`fa3f170`](https://github.com/nyrda/hyprmasq/commit/fa3f1707359ec7cc260f951b2c8634e7ae10cc20)
on 2026-10-26 and 2026-10-27, and Forgejo at
[`05ce488`](https://github.com/nyrda/hyprmasq/commit/05ce4889b450b56b10b50a8a4ee4400333ae685b),
which adds #87, on 2026-10-27, in [terra-tasks.json](benchmarks/data/terra-tasks.json).
[terra-forgejo-attempts.json](benchmarks/data/terra-forgejo-attempts.json) keeps all
twelve of Terra's Forgejo attempts: the three on `fa3f170` with the failure, six
diagnostic repeats with a passive browser observer, which may affect their timing, and
the three on `05ce488`. The prompts, checkers, display and host are the same throughout.

The runs ran one after another in offline VMs at `1920x1080@1`, with Board's `dnd`
variant, on an AMD Ryzen 7 5800X3D with 16 threads and 31 GiB of memory. The VM draws in
software, so wall time and time in tools depend on the CPU. All asked for `medium`
effort, except pi with DeepSeek at `high`, the lowest its configuration takes. The 84
runs cost an estimated $15.23 at API list prices, and DeepSeek used the most input. Terra's
runs went through the four tasks in turn each repetition, with every driver built first.

- Codex with a ChatGPT login: Sol and Astra with CLI 0.163.0, Terra with 0.164.0.
- Claude Code 2.1.302 with an Anthropic API key: Opus 5.5, Sonnet 5.5 and Haiku 5.5.
- pi 1.3.0 with a TensorX API key: DeepSeek v4.1 Flash 1017.

</details>

<details><summary>Form at three efforts, and Form in each toolkit</summary>

The plugin, server and tasks are at
[fa3f170](https://github.com/nyrda/hyprmasq/commit/fa3f1707359ec7cc260f951b2c8634e7ae10cc20),
with measured page scrolling, compact actions and faster repeated keys from #86, and the
harness at [bfe73cd](https://github.com/nyrda/hyprmasq/commit/bfe73cd9650be887cee51ceeb6d0744266df488e).
The runs took place on 2026-10-25 and 2026-10-26, one after another in offline VMs at
`1920x1080@1`, on the same host as the initial baseline, with every driver built before
the agents ran.

- Codex CLI 0.164.0 with a ChatGPT login: `gpt-6.1-sol` and `gpt-6.1-terra`.
- Claude Code 2.1.310 with an Anthropic API key: `claude-sonnet-5-5`.

Every run ran at the effort it asked for, by Codex's turn metadata and Claude Code's
request records, and the runner checked Sonnet's API-key login before and during its
runs. The form runs cost $2.48 at API list prices, and their agent time totalled 38.4
minutes, 16.3 of them in tools. In the
toolkit set, Sol and Sonnet took turns through the ten toolkits each repetition, and Terra
ran in the same order in a batch of its own. The toolkit set cost $8.00, and its agent time
totalled 125.2 minutes, 46.6 of them in tools, and its GTK 4 runs are separate from the form set's.

</details>

<details><summary>Path and enlarged zooms</summary>

The runs are of `5102b23`, a local merge of #88 and #90 whose code is that of main at
[9685fcf](https://github.com/nyrda/hyprmasq/commit/9685fcf), where they landed: only docs
and tests differ. Four agents ran the trace task three times on 2026-10-28, in offline
VMs at `1920x1080@1`, and every other task too, two or three times, for the comparison
with the build before, [41ae05e](https://github.com/nyrda/hyprmasq/commit/41ae05e).
`bench/dispatch.py` spread the runs over an AMD Ryzen 7 5800X3D, a Ryzen 5 5600X and a
Ryzen 7 PRO 4750U. Each run of an agent, task and repetition ran on the same machine for
both builds, so the builds' times compare. Between agents they compare only roughly, as
their runs ran on different machines.

- Codex with a ChatGPT login: `gpt-6.1-sol` at `medium` and `gpt-6.1-terra` at `high`,
  CLI 0.163.0 to 0.165.0.
- Claude Code with a claude.ai login: `claude-opus-5-5` and `claude-sonnet-5-5` at
  `medium`, 2.1.302 to 2.1.312.

Every run ran at the effort it asked for, Terra at `high` and the others at `medium`. Costs
are at the list prices in `bench/report.py`, Codex's per request.

</details>
