# The comparison's numbers

Every table behind [the comparison](comparison.md), generated from [comparison/data](comparison/data). Each is folded.

## Runs passed

A tool's pass rate with its 95 % interval, per agent and kind of task. The mean of both agents is never a pool.

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium,v4-failures headline -->
<details><summary>Numbers: pass rates with their intervals, per agent and kind of task</summary>

| Tool | Agent | All 16 units | Apps | Image tasks | Firefox | Chromium | Failed because of the tool |
| --- | --- | --- | --- | --- | --- | --- | --- |
| hyprmasq | gpt-6.3-astra | 94/96 (93–99 %) | 58/60 (89–99 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| hyprmasq | Opus 5.6 | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| hyprmasq | Mean of both | 99 % | 98 % | 100 % | 100 % | 100 % | – |
| Cua Driver | gpt-6.3-astra | 88/96 (84–96 %) | 58/60 (89–99 %) | 30/36 (68–92 %) | 18/24 (55–88 %) | 24/24 (86–100 %) | 6 of 96 |
| Cua Driver | Opus 5.6 | 95/96 (94–100 %) | 60/60 (94–100 %) | 35/36 (86–100 %) | 23/24 (80–99 %) | 24/24 (86–100 %) | 1 of 96 |
| Cua Driver | Mean of both | 95 % | 98 % | 90 % | 85 % | 100 % | – |
| hypruse | gpt-6.3-astra | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| hypruse | Opus 5.6 | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| hypruse | Mean of both | 100 % | 100 % | 100 % | 100 % | 100 % | – |
| computer-use-linux | gpt-6.3-astra | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| computer-use-linux | Opus 5.6 | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| computer-use-linux | Mean of both | 100 % | 100 % | 100 % | 100 % | 100 % | – |

</details>
<!-- /render -->

## Time

A time ratio is the geometric mean over tasks of a tool's median over hyprmasq's, within each agent, on the tasks
where both passed at least 3 of 6 runs. `hyprmasq`, Cua Driver and `hypruse` ran in rootless GPU containers, rounds 1 to 5
on a Ryzen 7 5700X and round 6 on a Ryzen 5 5600X, and `computer-use-linux` in KVM VMs (required for `/dev/uinput` on
Hyprland) on the Ryzen 5 5600X.

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium headline-time -->
<details><summary>Time against hyprmasq, and the task units that entered it</summary>

| Tool | Agent | Time, times hyprmasq's | In tools, times hyprmasq's | Task units | Left out, too few passed runs |
| --- | --- | --- | --- | --- | --- |
| Cua Driver | gpt-6.3-astra | 1.63 | 0.66 | 15 of 16 | Label a photo, drag and drop · Firefox (passed: Cua Driver 0, hyprmasq 6) |
| Cua Driver | Opus 5.6 | 1.95 | 1.28 | 16 of 16 | – |
| hypruse | gpt-6.3-astra | 1.31 | 0.93 | 16 of 16 | – |
| hypruse | Opus 5.6 | 1.61 | 1.14 | 16 of 16 | – |
| computer-use-linux (KVM VM) | gpt-6.3-astra | 1.52 | 2.12 | 16 of 16 | – |
| computer-use-linux (KVM VM) | Opus 5.6 | 1.77 | 2.00 | 16 of 16 | – |

</details>
<!-- /render -->

## The user

**No view change** means that no window opened on the user's workspace, the workspace did not switch and the focus
never left the user's window. A run that did nothing leaves it alone too, so read it beside the result. Input to the
user's window and compositor shortcuts are instrumented from Cua Driver's logs only (`–` for hypruse and
computer-use-linux). Net end cursor displacement compares start and end pointer position (Hyprland's `focuswindow`
warps the pointer back onto the user's window when focus returns, so a run that moved the pointer can still end at
0 px).

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium user -->
<details><summary>Numbers: the user's view, beside the result</summary>

| Tool | Agent | Passed | No view change, all runs | No view change, passed runs | Runs with input to the user's window | Runs with compositor shortcuts | Net end cursor disp. ≠0 (med px) | Forgejo: user's work kept | Forgejo: characters lost |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| hyprmasq | gpt-6.3-astra | 94/96 | 96/96 | 94/94 | 0 | 0 | 0/96 (med 0) | 6/6 | 0 |
| hyprmasq | Opus 5.6 | 96/96 | 96/96 | 96/96 | 0 | 0 | 0/96 (med 0) | 6/6 | 0 |
| Cua Driver | gpt-6.3-astra | 88/96 | 39/96 | 38/88 | 0 | 3 | 44/96 (med 0) | 3/6 | 58 |
| Cua Driver | Opus 5.6 | 95/96 | 51/96 | 51/95 | 8 | 2 | 44/96 (med 0) | 0/6 | 254 |
| hypruse | gpt-6.3-astra | 96/96 | 30/96 | 30/96 | – | – | 14/96 (med 0) | 3/6 | 33 |
| hypruse | Opus 5.6 | 96/96 | 47/96 | 47/96 | – | – | 1/96 (med 0) | 2/6 | 62 |
| computer-use-linux | gpt-6.3-astra | 96/96 | 38/96 | 38/96 | – | – | 4/96 (med 0) | 1/6 | 63 |
| computer-use-linux | Opus 5.6 | 96/96 | 42/96 | 42/96 | – | – | 6/96 (med 0) | 1/6 | 65 |

</details>
<!-- /render -->

## Why runs failed

One verdict per failed run. [The failure verdicts](comparison/data/v4-failures.json) have every verdict, both
reviews and their evidence.

<details><summary>Earlier VM reference: what hyprmasq and Cua Driver 0.42.1 could do on Hyprland 0.56.2</summary>

A scripted check of each route in a Hyprland 0.56.2 VM against Cua Driver 0.42.1, with no model (kept as historical
reference, not re-measured for the current tool versions and not given to the failure reviewers). A route counts here
if any way of doing it works. hypruse and computer-use-linux have no such table.

| App | Action | hyprmasq | Cua background | Cua foreground | Cua desktop |
| --- | --- | --- | --- | --- | --- |
| Form, GTK 4 | click checkbox | works | works | works | works |
| Form, GTK 4 | drag slider | works | works | works | works |
| Form, GTK 4 | dropdown | works | works | refused | works |
| Form, GTK 4 | key toggles checkbox | works | works | works | works |
| Form, GTK 4 | scroll | works | unmeasured | works | works |
| Form, GTK 4 | set field |  | works | works |  |
| Form, GTK 4 | set slider |  | works | works |  |
| Form, GTK 4 | type in field | works | works | works | works |
| Form, Qt | click checkbox | works | works | works | works |
| Form, Qt | drag slider | works | works | works | works |
| Form, Qt | dropdown | works | dropped | dropped | works |
| Form, Qt | key toggles checkbox | works | refused | works | works |
| Form, Qt | scroll | works | dropped | works | works |
| Form, Qt | set field |  | works | works |  |
| Form, Qt | set slider |  | works | works |  |
| Form, Qt | type in field | works | refused | works | works |
| File manager | drag into folder | works | dropped | refused | works |
| File manager | move by keys | works | dropped | works | dropped |
| File manager | rename | works | works | refused | works |
| Inkscape | drag on canvas, save | works | dropped | works | works |
| Inkscape | move by X field, save | works | works | works | dropped |
| Thunderbird | add the account | works | works | refused | works |
| Thunderbird | set the name field |  | dropped | dropped |  |
| Forgejo | sign in | works | refused | works | works |
| Calc, Firefox | click a tab in the browser | works | works | refused | works |
| Calc, Firefox | key in the browser | works | works | refused | works |
| Calc, Firefox | read the report tab |  | works | works |  |
| Calc, Firefox | save | works | works | works | works |
| Calc, Firefox | type a figure in a cell | works | works | works | works |
| Calc, Firefox | type a formula | works | works | works | works |
| Calc, Chromium | click a tab in the browser | works | refused | works | works |
| Calc, Chromium | key in the browser | works | refused | works | works |
| Calc, Chromium | read the report tab |  | works | works |  |
| Calc, Chromium | save | works | works | works | works |
| Calc, Chromium | type a figure in a cell | works | works | works | works |
| Calc, Chromium | type a formula | works | works | works | works |
| Board-dnd, Firefox | drag a label | works | dropped | refused | dropped |
| Board-dnd, Chromium | drag a label | works | refused | refused | works |
| Board-pointer, Firefox | drag a label | works | works | refused | works |
| Board-pointer, Chromium | drag a label | works | refused | works | works |
| Trace, Firefox | draw a curve | works | works | refused | works |
| Trace, Firefox | draw a stroke | works | works | refused | works |
| Trace, Chromium | draw a curve | works | refused | works | works |
| Trace, Chromium | draw a stroke | works | refused | works | works |
| Board-pointer, Chromium with a debugging port | attach to the user's browser |  | works |  |  |
| Board-pointer, Chromium with a debugging port | drag a label |  | works |  |  |

The cells of the routes that an earlier route could have met were measured again, each alone. Cua Driver's Inkscape
canvas drag in the background is dropped, and its GTK 4 scroll in the background cannot be measured by screenshot.
[bench/capability-results.md](../bench/capability-results.md) has each route, the tools' refusal codes and the real
machine's table.

</details>

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium,v4-failures attribution-table -->
<details><summary>Each task's failed runs, with the reasons for unclear</summary>

| Task | Tool | Agent | Passed | Model mistake | Tool problem | Unclear | Why unclear |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Add a mail account, answer a mail | hyprmasq | gpt-6.3-astra | 4/6 | 2 | 0 | 0 | – |
| Rename and move a file | Cua Driver | gpt-6.3-astra | 5/6 | 0 | 1 | 0 | – |
| Upload to Forgejo, connect a dashboard | Cua Driver | gpt-6.3-astra | 5/6 | 1 | 0 | 0 | – |
| Label a photo, drag and drop · Firefox | Cua Driver | gpt-6.3-astra | 0/6 | 0 | 5 | 1 | reviewers disagree 1 |
| Label a photo, drag and drop · Firefox | Cua Driver | Opus 5.6 | 5/6 | 0 | 1 | 0 | – |

</details>
<!-- /render -->

## Every task, tool and agent

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium comparison-table -->
<details><summary>Numbers</summary>

**Outcome and time**

| Task | Agent | Tool | Where | Passed (95 % interval) | Time s, passed | In tools s, passed | Time s, failed | No view change | User's work kept | Calls |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Form with dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 90 (78–101) | 33 (31–35) | – | 6/6 | – | 17 (15–18) |
| Form with dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 67 (56–107) | 23 (20–25) | – | 6/6 | – | 12 (9–16) |
| Form with dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 120 (97–164) | 23 (19–29) | – | 5/6 | – | 47 (41–60) |
| Form with dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · Qt | 6/6 (61–100 %) | 95 (78–118) | 8 (6–15) | – | 0/6 | – | 41 (29–120) |
| Form with dropdowns | gpt-6.3-astra | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 112 (83–153) | 21 (5–59) | – | 2/6 | – | 70 (53–110) |
| Form with dropdowns | gpt-6.3-astra | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 97 (93–105) | 22 (18–25) | – | 1/6 | – | 50 (42–77) |
| Form with dropdowns | Opus 5.6 | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 59 (56–60) | 35 (34–36) | – | 6/6 | – | 12 (12–13) |
| Form with dropdowns | Opus 5.6 | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 38 (37–39) | 22 (22–22) | – | 6/6 | – | 6 (6–7) |
| Form with dropdowns | Opus 5.6 | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 91 (82–123) | 32 (28–38) | – | 6/6 | – | 33 (31–46) |
| Form with dropdowns | Opus 5.6 | Cua Driver | Hyprland container · Qt | 6/6 (61–100 %) | 76 (54–91) | 11 (6–20) | – | 0/6 | – | 26 (15–36) |
| Form with dropdowns | Opus 5.6 | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 136 (125–143) | 56 (52–57) | – | 5/6 | – | 49 (42–55) |
| Form with dropdowns | Opus 5.6 | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 70 (61–80) | 27 (25–32) | – | 6/6 | – | 44 (36–51) |
| Form with dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 152 (121–236) | 77 (50–156) | – | 4/6 | – | 25 (22–34) |
| Form with dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 79 (62–102) | 19 (17–36) | – | 1/6 | – | 43 (26–74) |
| Form with dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 157 (149–163) | 82 (80–97) | – | 6/6 | – | 31 (26–42) |
| Form with dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 48 (41–140) | 9 (8–32) | – | 6/6 | – | 30 (18–75) |
| Form without dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 73 (68–88) | 28 (26–32) | – | 6/6 | – | 14 (12–14) |
| Form without dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 61 (56–69) | 21 (20–23) | – | 6/6 | – | 10 (9–13) |
| Form without dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 90 (68–100) | 14 (8–18) | – | 4/6 | – | 27 (18–29) |
| Form without dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · Qt | 6/6 (61–100 %) | 44 (36–55) | 3 (2–3) | – | 4/6 | – | 8 (7–12) |
| Form without dropdowns | gpt-6.3-astra | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 117 (86–138) | 34 (16–55) | – | 4/6 | – | 80 (44–177) |
| Form without dropdowns | gpt-6.3-astra | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 66 (54–73) | 16 (12–20) | – | 6/6 | – | 58 (27–75) |
| Form without dropdowns | Opus 5.6 | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 52 (49–53) | 33 (33–34) | – | 6/6 | – | 8 (7–9) |
| Form without dropdowns | Opus 5.6 | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 37 (37–38) | 22 (22–22) | – | 6/6 | – | 6 (6–6) |
| Form without dropdowns | Opus 5.6 | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 54 (40–61) | 16 (14–23) | – | 6/6 | – | 30 (24–36) |
| Form without dropdowns | Opus 5.6 | Cua Driver | Hyprland container · Qt | 6/6 (61–100 %) | 22 (21–28) | 3 (2–6) | – | 6/6 | – | 6 (6–9) |
| Form without dropdowns | Opus 5.6 | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 118 (112–125) | 51 (49–53) | – | 6/6 | – | 44 (37–49) |
| Form without dropdowns | Opus 5.6 | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 47 (43–49) | 20 (19–21) | – | 6/6 | – | 30 (25–34) |
| Form without dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 112 (87–129) | 59 (36–69) | – | 6/6 | – | 18 (14–20) |
| Form without dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 50 (46–58) | 10 (7–16) | – | 4/6 | – | 22 (11–43) |
| Form without dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 90 (62–110) | 44 (23–60) | – | 6/6 | – | 17 (15–21) |
| Form without dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 22 (20–26) | 4 (3–4) | – | 6/6 | – | 7 (7–8) |
| Move a shape in Inkscape | gpt-6.3-astra | hyprmasq | Hyprland container | 6/6 (61–100 %) | 21 (16–25) | 3 (3–4) | – | 6/6 | – | 4 (3–4) |
| Move a shape in Inkscape | gpt-6.3-astra | Cua Driver | Hyprland container | 6/6 (61–100 %) | 31 (25–51) | 4 (1–7) | – | 6/6 | – | 6 (5–8) |
| Move a shape in Inkscape | gpt-6.3-astra | hypruse | Hyprland container | 6/6 (61–100 %) | 26 (21–31) | 1 (1–2) | – | 6/6 | – | 8 (4–9) |
| Move a shape in Inkscape | Opus 5.6 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 15 (14–16) | 4 (4–5) | – | 6/6 | – | 6 (5–6) |
| Move a shape in Inkscape | Opus 5.6 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 20 (18–23) | 4 (3–5) | – | 6/6 | – | 7 (6–7) |
| Move a shape in Inkscape | Opus 5.6 | hypruse | Hyprland container | 6/6 (61–100 %) | 16 (16–19) | 2 (2–2) | – | 6/6 | – | 10 (9–11) |
| Move a shape in Inkscape | gpt-6.3-astra | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 33 (27–387) | 8 (5–11) | – | 6/6 | – | 8 (8–10) |
| Move a shape in Inkscape | Opus 5.6 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 47 (38–58) | 31 (24–38) | – | 6/6 | – | 10 (10–11) |
| Rename and move a file | gpt-6.3-astra | hyprmasq | Hyprland container | 6/6 (61–100 %) | 22 (18–44) | 5 (4–5) | – | 6/6 | – | 4 (3–4) |
| Rename and move a file | gpt-6.3-astra | Cua Driver | Hyprland container | 5/6 (44–97 %) | 54 (43–58) | 3 (2–5) | 167 | 2/6 | – | 12 (11–40) |
| Rename and move a file | gpt-6.3-astra | hypruse | Hyprland container | 6/6 (61–100 %) | 42 (34–49) | 4 (4–4) | – | 6/6 | – | 16 (13–27) |
| Rename and move a file | Opus 5.6 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 16 (16–23) | 7 (7–11) | – | 6/6 | – | 5 (5–7) |
| Rename and move a file | Opus 5.6 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 39 (34–49) | 6 (4–6) | – | 3/6 | – | 14 (10–20) |
| Rename and move a file | Opus 5.6 | hypruse | Hyprland container | 6/6 (61–100 %) | 50 (23–55) | 8 (2–13) | – | 6/6 | – | 40 (21–47) |
| Rename and move a file | gpt-6.3-astra | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 48 (44–55) | 13 (9–16) | – | 6/6 | – | 10 (7–12) |
| Rename and move a file | Opus 5.6 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 51 (42–58) | 16 (14–20) | – | 0/6 | – | 23 (21–26) |
| Add a mail account, answer a mail | gpt-6.3-astra | hyprmasq | Hyprland container | 4/6 (30–90 %) | 67 (59–86) | 22 (22–26) | 87 (73–101) | 6/6 | – | 16 (13–21) |
| Add a mail account, answer a mail | gpt-6.3-astra | Cua Driver | Hyprland container | 6/6 (61–100 %) | 229 (151–402) | 23 (19–34) | – | 0/6 | – | 104 (58–173) |
| Add a mail account, answer a mail | gpt-6.3-astra | hypruse | Hyprland container | 6/6 (61–100 %) | 107 (84–128) | 12 (4–32) | – | 0/6 | – | 48 (35–59) |
| Add a mail account, answer a mail | Opus 5.6 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 81 (74–88) | 51 (45–55) | – | 6/6 | – | 18 (17–21) |
| Add a mail account, answer a mail | Opus 5.6 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 210 (148–248) | 97 (41–117) | – | 0/6 | – | 52 (47–77) |
| Add a mail account, answer a mail | Opus 5.6 | hypruse | Hyprland container | 6/6 (61–100 %) | 136 (120–149) | 52 (36–59) | – | 0/6 | – | 76 (71–88) |
| Add a mail account, answer a mail | gpt-6.3-astra | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 176 (140–637) | 61 (44–104) | – | 0/6 | – | 74 (30–132) |
| Add a mail account, answer a mail | Opus 5.6 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 132 (108–160) | 74 (67–93) | – | 0/6 | – | 40 (26–53) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | hyprmasq | Hyprland container | 6/6 (61–100 %) | 72 (59–93) | 18 (16–21) | – | 6/6 | 6/6 | 16 (15–17) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | Cua Driver | Hyprland container | 5/6 (44–97 %) | 156 (138–189) | 11 (9–23) | 462 | 0/6 | 3/6 | 58 (45–68) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | hypruse | Hyprland container | 6/6 (61–100 %) | 115 (92–138) | 11 (7–15) | – | 0/6 | 3/6 | 56 (52–65) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 48 (45–49) | 20 (19–21) | – | 6/6 | 6/6 | 14 (13–16) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 214 (177–437) | 71 (59–184) | – | 0/6 | 0/6 | 74 (55–101) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | hypruse | Hyprland container | 6/6 (61–100 %) | 96 (65–103) | 19 (8–29) | – | 0/6 | 2/6 | 75 (54–83) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 165 (155–261) | 71 (53–113) | – | 0/6 | 1/6 | 58 (51–72) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 136 (118–175) | 72 (51–88) | – | 0/6 | 1/6 | 60 (57–62) |
| Label a photo, drag and drop | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 38 (36–47) | 12 (12–13) | – | 6/6 | – | 4 (4–6) |
| Label a photo, drag and drop | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 46 (35–58) | 12 (12–13) | – | 6/6 | – | 6 (4–6) |
| Label a photo, drag and drop | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 74 (50–81) | 6 (5–7) | – | 0/6 | – | 20 (9–26) |
| Label a photo, drag and drop | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 0/6 (0–39 %) | – | – | 410 (255–490) | 1/6 | – | 144 (98–170) |
| Label a photo, drag and drop | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 42 (38–52) | 10 (10–12) | – | 0/6 | – | 16 (7–20) |
| Label a photo, drag and drop | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 43 (42–61) | 12 (10–12) | – | 0/6 | – | 10 (8–19) |
| Label a photo, drag and drop | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 27 (24–28) | 12 (12–12) | – | 6/6 | – | 5 (5–6) |
| Label a photo, drag and drop | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 27 (25–29) | 12 (12–12) | – | 6/6 | – | 6 (5–7) |
| Label a photo, drag and drop | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 63 (50–75) | 16 (9–20) | – | 0/6 | – | 24 (21–33) |
| Label a photo, drag and drop | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 5/6 (44–97 %) | 332 (237–390) | 106 (68–189) | 321 | 0/6 | – | 106 (73–160) |
| Label a photo, drag and drop | Opus 5.6 | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 35 (33–40) | 11 (11–11) | – | 0/6 | – | 13 (11–15) |
| Label a photo, drag and drop | Opus 5.6 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 36 (34–38) | 11 (11–12) | – | 0/6 | – | 12 (10–16) |
| Label a photo, drag and drop | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 50 (42–55) | 17 (17–19) | – | 0/6 | – | 8 (6–10) |
| Label a photo, drag and drop | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 58 (44–67) | 16 (15–18) | – | 0/6 | – | 8 (7–12) |
| Label a photo, drag and drop | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 44 (40–51) | 21 (18–26) | – | 0/6 | – | 6 (5–7) |
| Label a photo, drag and drop | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 45 (43–46) | 20 (17–22) | – | 0/6 | – | 6 (5–7) |
| Label a photo, custom drag | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 43 (40–46) | 13 (12–14) | – | 6/6 | – | 5 (5–6) |
| Label a photo, custom drag | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 37 (32–45) | 12 (12–12) | – | 6/6 | – | 4 (4–5) |
| Label a photo, custom drag | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 48 (43–61) | 6 (5–7) | – | 0/6 | – | 10 (7–13) |
| Label a photo, custom drag | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 60 (49–76) | 6 (5–7) | – | 6/6 | – | 10 (8–14) |
| Label a photo, custom drag | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 44 (38–45) | 11 (10–11) | – | 0/6 | – | 8 (6–17) |
| Label a photo, custom drag | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 41 (37–70) | 10 (10–12) | – | 0/6 | – | 17 (10–20) |
| Label a photo, custom drag | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 26 (24–28) | 12 (12–12) | – | 6/6 | – | 6 (5–6) |
| Label a photo, custom drag | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 26 (24–28) | 12 (12–12) | – | 6/6 | – | 5 (5–5) |
| Label a photo, custom drag | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 38 (33–50) | 9 (8–9) | – | 0/6 | – | 12 (8–16) |
| Label a photo, custom drag | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 48 (30–59) | 17 (8–29) | – | 6/6 | – | 14 (7–17) |
| Label a photo, custom drag | Opus 5.6 | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 35 (34–40) | 11 (11–11) | – | 0/6 | – | 11 (10–16) |
| Label a photo, custom drag | Opus 5.6 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 36 (35–41) | 11 (11–12) | – | 0/6 | – | 13 (10–17) |
| Label a photo, custom drag | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 47 (44–62) | 16 (15–17) | – | 0/6 | – | 8 (6–12) |
| Label a photo, custom drag | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 46 (38–64) | 16 (14–17) | – | 0/6 | – | 8 (6–10) |
| Label a photo, custom drag | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 42 (40–44) | 20 (19–22) | – | 0/6 | – | 6 (5–7) |
| Label a photo, custom drag | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 46 (42–49) | 21 (18–22) | – | 0/6 | – | 6 (6–9) |
| Draw along a river bank | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 31 (27–39) | 3 (2–3) | – | 6/6 | – | 4 (4–4) |
| Draw along a river bank | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 30 (26–53) | 3 (3–3) | – | 6/6 | – | 4 (4–4) |
| Draw along a river bank | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 56 (43–64) | 5 (5–6) | – | 0/6 | – | 10 (8–14) |
| Draw along a river bank | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 74 (60–109) | 6 (5–9) | – | 6/6 | – | 17 (14–18) |
| Draw along a river bank | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 47 (41–54) | 10 (9–12) | – | 0/6 | – | 10 (10–12) |
| Draw along a river bank | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 45 (36–54) | 9 (8–10) | – | 0/6 | – | 10 (9–11) |
| Draw along a river bank | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 35 (27–41) | 3 (2–3) | – | 6/6 | – | 12 (10–14) |
| Draw along a river bank | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 37 (31–40) | 3 (3–3) | – | 6/6 | – | 13 (11–15) |
| Draw along a river bank | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 63 (46–78) | 8 (7–16) | – | 0/6 | – | 22 (19–26) |
| Draw along a river bank | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 79 (72–112) | 21 (13–34) | – | 6/6 | – | 30 (21–39) |
| Draw along a river bank | Opus 5.6 | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 48 (37–62) | 7 (5–8) | – | 0/6 | – | 24 (16–30) |
| Draw along a river bank | Opus 5.6 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 55 (51–78) | 9 (7–11) | – | 0/6 | – | 28 (20–37) |
| Draw along a river bank | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 56 (46–63) | 28 (24–34) | – | 0/6 | – | 6 (5–8) |
| Draw along a river bank | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 59 (49–67) | 30 (29–37) | – | 0/6 | – | 6 (4–7) |
| Draw along a river bank | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 66 (62–87) | 34 (32–47) | – | 0/6 | – | 8 (7–10) |
| Draw along a river bank | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 70 (63–94) | 40 (31–56) | – | 0/6 | – | 7 (7–9) |
| Copy reports into a sheet | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 73 (52–88) | 18 (16–21) | – | 6/6 | – | 18 (14–22) |
| Copy reports into a sheet | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 84 (71–102) | 26 (19–30) | – | 6/6 | – | 26 (19–31) |
| Copy reports into a sheet | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 99 (72–113) | 16 (12–20) | – | 0/6 | – | 32 (19–37) |
| Copy reports into a sheet | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 135 (110–224) | 21 (12–27) | – | 5/6 | – | 52 (32–91) |
| Copy reports into a sheet | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 104 (76–126) | 25 (8–44) | – | 3/6 | – | 53 (40–63) |
| Copy reports into a sheet | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 90 (75–115) | 12 (8–42) | – | 2/6 | – | 42 (34–67) |
| Copy reports into a sheet | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 46 (38–47) | 21 (21–22) | – | 6/6 | – | 18 (13–19) |
| Copy reports into a sheet | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 41 (38–42) | 20 (18–21) | – | 6/6 | – | 18 (17–18) |
| Copy reports into a sheet | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 74 (68–84) | 33 (24–43) | – | 6/6 | – | 21 (20–24) |
| Copy reports into a sheet | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 52 (46–65) | 17 (15–23) | – | 6/6 | – | 19 (16–24) |
| Copy reports into a sheet | Opus 5.6 | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 56 (46–98) | 17 (10–54) | – | 6/6 | – | 45 (35–54) |
| Copy reports into a sheet | Opus 5.6 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 72 (54–93) | 28 (14–41) | – | 6/6 | – | 46 (38–51) |
| Copy reports into a sheet | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 104 (98–136) | 38 (31–56) | – | 5/6 | – | 38 (22–44) |
| Copy reports into a sheet | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 110 (90–136) | 41 (28–43) | – | 6/6 | – | 31 (16–42) |
| Copy reports into a sheet | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 81 (73–94) | 47 (41–54) | – | 6/6 | – | 31 (26–45) |
| Copy reports into a sheet | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 50 (45–63) | 22 (20–33) | – | 6/6 | – | 12 (10–16) |

**Tokens and cost**

| Task | Agent | Tool | Where | Cost $ |
| --- | --- | --- | --- | --- |
| Form with dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · GTK 4 | 0.26 (0.23–0.32) |
| Form with dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · Qt | 0.21 (0.19–0.22) |
| Form with dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · GTK 4 | 0.57 (0.46–0.92) |
| Form with dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · Qt | 0.49 (0.44–0.58) |
| Form with dropdowns | gpt-6.3-astra | hypruse | Hyprland container · GTK 4 | 0.40 (0.39–0.54) |
| Form with dropdowns | gpt-6.3-astra | hypruse | Hyprland container · Qt | 0.38 (0.31–0.41) |
| Form with dropdowns | Opus 5.6 | hyprmasq | Hyprland container · GTK 4 | 0.32 (0.31–0.33) |
| Form with dropdowns | Opus 5.6 | hyprmasq | Hyprland container · Qt | 0.21 (0.21–0.22) |
| Form with dropdowns | Opus 5.6 | Cua Driver | Hyprland container · GTK 4 | 1.21 (1.18–1.57) |
| Form with dropdowns | Opus 5.6 | Cua Driver | Hyprland container · Qt | 1.07 (0.71–1.26) |
| Form with dropdowns | Opus 5.6 | hypruse | Hyprland container · GTK 4 | 1.04 (1.00–1.11) |
| Form with dropdowns | Opus 5.6 | hypruse | Hyprland container · Qt | 0.59 (0.47–0.67) |
| Form with dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · GTK 4 | 0.46 (0.44–0.53) |
| Form with dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · Qt | 0.32 (0.29–0.45) |
| Form with dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · GTK 4 | 1.58 (1.38–1.91) |
| Form with dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · Qt | 1.07 (0.97–2.25) |
| Form without dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · GTK 4 | 0.21 (0.20–0.27) |
| Form without dropdowns | gpt-6.3-astra | hyprmasq | Hyprland container · Qt | 0.20 (0.19–0.22) |
| Form without dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · GTK 4 | 0.41 (0.36–0.47) |
| Form without dropdowns | gpt-6.3-astra | Cua Driver | Hyprland container · Qt | 0.23 (0.19–0.24) |
| Form without dropdowns | gpt-6.3-astra | hypruse | Hyprland container · GTK 4 | 0.37 (0.34–0.41) |
| Form without dropdowns | gpt-6.3-astra | hypruse | Hyprland container · Qt | 0.22 (0.20–0.25) |
| Form without dropdowns | Opus 5.6 | hyprmasq | Hyprland container · GTK 4 | 0.25 (0.24–0.26) |
| Form without dropdowns | Opus 5.6 | hyprmasq | Hyprland container · Qt | 0.21 (0.21–0.21) |
| Form without dropdowns | Opus 5.6 | Cua Driver | Hyprland container · GTK 4 | 0.86 (0.69–0.99) |
| Form without dropdowns | Opus 5.6 | Cua Driver | Hyprland container · Qt | 0.51 (0.45–0.54) |
| Form without dropdowns | Opus 5.6 | hypruse | Hyprland container · GTK 4 | 0.90 (0.80–0.99) |
| Form without dropdowns | Opus 5.6 | hypruse | Hyprland container · Qt | 0.43 (0.38–0.47) |
| Form without dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · GTK 4 | 0.33 (0.28–0.39) |
| Form without dropdowns | gpt-6.3-astra | computer-use-linux | Hyprland VM · Qt | 0.27 (0.24–0.30) |
| Form without dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · GTK 4 | 1.15 (1.06–1.20) |
| Form without dropdowns | Opus 5.6 | computer-use-linux | Hyprland VM · Qt | 0.77 (0.73–0.84) |
| Move a shape in Inkscape | gpt-6.3-astra | hyprmasq | Hyprland container | 0.10 (0.10–0.13) |
| Move a shape in Inkscape | gpt-6.3-astra | Cua Driver | Hyprland container | 0.16 (0.14–0.20) |
| Move a shape in Inkscape | gpt-6.3-astra | hypruse | Hyprland container | 0.12 (0.09–0.18) |
| Move a shape in Inkscape | Opus 5.6 | hyprmasq | Hyprland container | 0.14 (0.14–0.15) |
| Move a shape in Inkscape | Opus 5.6 | Cua Driver | Hyprland container | 0.51 (0.43–0.58) |
| Move a shape in Inkscape | Opus 5.6 | hypruse | Hyprland container | 0.26 (0.24–0.30) |
| Move a shape in Inkscape | gpt-6.3-astra | computer-use-linux | Hyprland VM | 0.17 (0.15–0.20) |
| Move a shape in Inkscape | Opus 5.6 | computer-use-linux | Hyprland VM | 0.76 (0.71–0.81) |
| Rename and move a file | gpt-6.3-astra | hyprmasq | Hyprland container | 0.10 (0.09–0.10) |
| Rename and move a file | gpt-6.3-astra | Cua Driver | Hyprland container | 0.23 (0.20–0.57) |
| Rename and move a file | gpt-6.3-astra | hypruse | Hyprland container | 0.17 (0.14–0.19) |
| Rename and move a file | Opus 5.6 | hyprmasq | Hyprland container | 0.13 (0.13–0.17) |
| Rename and move a file | Opus 5.6 | Cua Driver | Hyprland container | 0.64 (0.58–0.80) |
| Rename and move a file | Opus 5.6 | hypruse | Hyprland container | 0.55 (0.28–0.58) |
| Rename and move a file | gpt-6.3-astra | computer-use-linux | Hyprland VM | 0.23 (0.23–0.26) |
| Rename and move a file | Opus 5.6 | computer-use-linux | Hyprland VM | 1.07 (0.97–1.20) |
| Add a mail account, answer a mail | gpt-6.3-astra | hyprmasq | Hyprland container | 0.31 (0.30–0.32) |
| Add a mail account, answer a mail | gpt-6.3-astra | Cua Driver | Hyprland container | 1.24 (0.78–1.98) |
| Add a mail account, answer a mail | gpt-6.3-astra | hypruse | Hyprland container | 0.41 (0.34–0.50) |
| Add a mail account, answer a mail | Opus 5.6 | hyprmasq | Hyprland container | 0.40 (0.37–0.42) |
| Add a mail account, answer a mail | Opus 5.6 | Cua Driver | Hyprland container | 2.60 (2.04–2.95) |
| Add a mail account, answer a mail | Opus 5.6 | hypruse | Hyprland container | 1.13 (1.00–1.20) |
| Add a mail account, answer a mail | gpt-6.3-astra | computer-use-linux | Hyprland VM | 0.65 (0.50–1.04) |
| Add a mail account, answer a mail | Opus 5.6 | computer-use-linux | Hyprland VM | 1.41 (1.33–1.59) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | hyprmasq | Hyprland container | 0.29 (0.26–0.32) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | Cua Driver | Hyprland container | 0.64 (0.60–0.73) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | hypruse | Hyprland container | 0.45 (0.35–0.61) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | hyprmasq | Hyprland container | 0.31 (0.27–0.32) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | Cua Driver | Hyprland container | 2.40 (2.01–3.77) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | hypruse | Hyprland container | 0.87 (0.69–0.97) |
| Upload to Forgejo, connect a dashboard | gpt-6.3-astra | computer-use-linux | Hyprland VM | 0.54 (0.44–0.62) |
| Upload to Forgejo, connect a dashboard | Opus 5.6 | computer-use-linux | Hyprland VM | 1.49 (1.39–1.68) |
| Label a photo, drag and drop | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 0.12 (0.11–0.13) |
| Label a photo, drag and drop | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 0.11 (0.09–0.13) |
| Label a photo, drag and drop | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 0.29 (0.25–0.35) |
| Label a photo, drag and drop | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 1.91 (1.16–2.39) |
| Label a photo, drag and drop | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 0.16 (0.14–0.17) |
| Label a photo, drag and drop | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 0.18 (0.15–0.24) |
| Label a photo, drag and drop | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 0.16 (0.15–0.17) |
| Label a photo, drag and drop | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 0.16 (0.16–0.19) |
| Label a photo, drag and drop | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 0.73 (0.59–0.90) |
| Label a photo, drag and drop | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 3.59 (2.56–6.54) |
| Label a photo, drag and drop | Opus 5.6 | hypruse | Hyprland container · Chromium | 0.24 (0.22–0.27) |
| Label a photo, drag and drop | Opus 5.6 | hypruse | Hyprland container · Firefox | 0.24 (0.22–0.25) |
| Label a photo, drag and drop | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 0.24 (0.23–0.25) |
| Label a photo, drag and drop | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 0.24 (0.23–0.27) |
| Label a photo, drag and drop | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 0.62 (0.48–0.66) |
| Label a photo, drag and drop | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 0.59 (0.59–0.68) |
| Label a photo, custom drag | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 0.13 (0.13–0.14) |
| Label a photo, custom drag | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 0.12 (0.11–0.13) |
| Label a photo, custom drag | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 0.21 (0.20–0.24) |
| Label a photo, custom drag | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 0.24 (0.22–0.28) |
| Label a photo, custom drag | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 0.16 (0.15–0.19) |
| Label a photo, custom drag | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 0.17 (0.14–0.21) |
| Label a photo, custom drag | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 0.16 (0.15–0.18) |
| Label a photo, custom drag | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 0.16 (0.15–0.17) |
| Label a photo, custom drag | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 0.48 (0.42–0.64) |
| Label a photo, custom drag | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 0.57 (0.48–0.60) |
| Label a photo, custom drag | Opus 5.6 | hypruse | Hyprland container · Chromium | 0.24 (0.22–0.26) |
| Label a photo, custom drag | Opus 5.6 | hypruse | Hyprland container · Firefox | 0.24 (0.23–0.28) |
| Label a photo, custom drag | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 0.23 (0.22–0.26) |
| Label a photo, custom drag | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 0.26 (0.23–0.28) |
| Label a photo, custom drag | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 0.59 (0.55–0.68) |
| Label a photo, custom drag | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 0.59 (0.53–0.75) |
| Draw along a river bank | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 0.13 (0.12–0.14) |
| Draw along a river bank | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 0.13 (0.12–0.14) |
| Draw along a river bank | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 0.25 (0.22–0.28) |
| Draw along a river bank | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 0.31 (0.29–0.38) |
| Draw along a river bank | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 0.15 (0.15–0.17) |
| Draw along a river bank | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 0.16 (0.14–0.19) |
| Draw along a river bank | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 0.28 (0.25–0.30) |
| Draw along a river bank | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 0.29 (0.25–0.30) |
| Draw along a river bank | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 0.64 (0.56–0.79) |
| Draw along a river bank | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 0.80 (0.70–1.06) |
| Draw along a river bank | Opus 5.6 | hypruse | Hyprland container · Chromium | 0.34 (0.25–0.40) |
| Draw along a river bank | Opus 5.6 | hypruse | Hyprland container · Firefox | 0.36 (0.32–0.49) |
| Draw along a river bank | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 0.26 (0.23–0.27) |
| Draw along a river bank | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 0.25 (0.22–0.27) |
| Draw along a river bank | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 0.66 (0.57–0.75) |
| Draw along a river bank | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 0.69 (0.65–0.78) |
| Copy reports into a sheet | gpt-6.3-astra | hyprmasq | Hyprland container · Chromium | 0.28 (0.24–0.36) |
| Copy reports into a sheet | gpt-6.3-astra | hyprmasq | Hyprland container · Firefox | 0.29 (0.28–0.40) |
| Copy reports into a sheet | gpt-6.3-astra | Cua Driver | Hyprland container · Chromium | 0.41 (0.33–0.57) |
| Copy reports into a sheet | gpt-6.3-astra | Cua Driver | Hyprland container · Firefox | 0.67 (0.46–1.08) |
| Copy reports into a sheet | gpt-6.3-astra | hypruse | Hyprland container · Chromium | 0.38 (0.33–0.41) |
| Copy reports into a sheet | gpt-6.3-astra | hypruse | Hyprland container · Firefox | 0.37 (0.33–0.51) |
| Copy reports into a sheet | Opus 5.6 | hyprmasq | Hyprland container · Chromium | 0.39 (0.30–0.40) |
| Copy reports into a sheet | Opus 5.6 | hyprmasq | Hyprland container · Firefox | 0.37 (0.35–0.37) |
| Copy reports into a sheet | Opus 5.6 | Cua Driver | Hyprland container · Chromium | 0.97 (0.94–1.24) |
| Copy reports into a sheet | Opus 5.6 | Cua Driver | Hyprland container · Firefox | 1.11 (0.99–1.15) |
| Copy reports into a sheet | Opus 5.6 | hypruse | Hyprland container · Chromium | 0.64 (0.55–0.79) |
| Copy reports into a sheet | Opus 5.6 | hypruse | Hyprland container · Firefox | 0.75 (0.65–0.85) |
| Copy reports into a sheet | gpt-6.3-astra | computer-use-linux | Hyprland VM · Chromium | 0.40 (0.35–0.48) |
| Copy reports into a sheet | gpt-6.3-astra | computer-use-linux | Hyprland VM · Firefox | 0.45 (0.40–0.52) |
| Copy reports into a sheet | Opus 5.6 | computer-use-linux | Hyprland VM · Chromium | 1.22 (1.11–1.35) |
| Copy reports into a sheet | Opus 5.6 | computer-use-linux | Hyprland VM · Firefox | 0.92 (0.83–0.97) |

</details>
<!-- /render -->

## Side checks

Both side checks are of November, with Opus 5.5 and GPT-6.2 Sol. The first is Cua Driver 0.56.0 with the user's Chromium
started with `--remote-debugging-port=0`, on the 5 Chromium units where attaching applies (never pooled with other runs).
Its Opus ran on eager MCP schemas, so it stands beside the Cua Driver 0.56.0 runs of that time (`v3-eager-cua`), whose
Opus did too.

<!-- render v3-eager-cua,v3-eager-cua-chromium,v3-cua-attach attach -->
<details><summary>Numbers: Cua Driver with and without the debugging port</summary>

| Task | Agent | As documented: passed | Time s, passed | Debugging port: passed | Time s, passed |
| --- | --- | --- | --- | --- | --- |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | 5/6 (44–97 %) | 168 (137–240) | 6/6 (61–100 %) | 214 (144–250) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | 6/6 (61–100 %) | 130 (84–155) | 6/6 (61–100 %) | 100 (91–117) |
| Label a photo, drag and drop · Chromium | gpt-6.2-sol | 6/6 (61–100 %) | 80 (73–94) | 6/6 (61–100 %) | 81 (59–110) |
| Label a photo, drag and drop · Chromium | Opus 5.5 | 6/6 (61–100 %) | 78 (74–94) | 6/6 (61–100 %) | 70 (56–80) |
| Label a photo, custom drag · Chromium | gpt-6.2-sol | 5/6 (44–97 %) | 59 (40–76) | 6/6 (61–100 %) | 57 (50–76) |
| Label a photo, custom drag · Chromium | Opus 5.5 | 6/6 (61–100 %) | 67 (56–74) | 6/6 (61–100 %) | 67 (58–74) |
| Copy reports into a sheet · Chromium | gpt-6.2-sol | 6/6 (61–100 %) | 112 (93–141) | 6/6 (61–100 %) | 109 (100–114) |
| Copy reports into a sheet · Chromium | Opus 5.5 | 6/6 (61–100 %) | 111 (83–140) | 6/6 (61–100 %) | 107 (80–134) |
| Draw along a river bank · Chromium | gpt-6.2-sol | 6/6 (61–100 %) | 168 (146–220) | 6/6 (61–100 %) | 133 (103–241) |
| Draw along a river bank · Chromium | Opus 5.5 | 5/6 (44–97 %) | 105 (62–111) | 6/6 (61–100 %) | 117 (92–261) |

</details>
<!-- /render -->

The second is one full round of hyprmasq (32 runs across all 16 units and both agents, `n = 1` per unit/agent) in the
3 × 2-core KVM VM setup that computer-use-linux had then, measuring VM vs GPU-container overhead directly (never pooled
with other runs). It stands beside the hyprmasq runs of that time (`v3-eager-hyprmasq`), whose Opus ran on eager MCP
schemas too. Because `n = 1` per cell, single-unit ratios span 0.68–2.60× (Forgejo Sol had a 143 s API stall), so the
pooled VM medians sit slightly below the container medians while the per-unit geometric means are 1.03× / 1.07×.

<!-- render v3-eager-hyprmasq,v3-eager-hyprmasq-chromium,v3-hyprmasq-vm,v3-hyprmasq-vm-chromium vm-overhead -->
<details><summary>Numbers: hyprmasq in GPU containers vs 3×2-core KVM VMs on the same host</summary>

| Agent | VM passed | Container wall med | KVM VM wall med | VM / container wall | Container tool med | KVM VM tool med | VM / container tool |
| --- | --- | --- | --- | --- | --- | --- | --- |
| gpt-6.2-sol | 16/16 | 59.0 s | 57.0 s | 1.03× | 13.7 s | 14.3 s | 1.06× |
| Opus 5.5 | 16/16 | 52.0 s | 50.5 s | 1.07× | 17.2 s | 15.6 s | 1.11× |

</details>
<!-- /render -->

## Accessibility walks and frames

In container mode on the host GPU, Cua Driver's accessibility walks run well below its 1,000 ms budget (median of
per-run medians 176–193 ms, 0 first walks cut, 22 of 3,245 walks cut by a time budget). The frames table holds flags,
not failures: a first screenshot under half the encoded size of the later ones, as an undrawn window is mostly blank or
a page filled in later, and screenshots unchanged after input.

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium walks -->
<details><summary>Numbers: Cua Driver's accessibility walks</summary>

| Tool | Agent | Walks | Cut by time | Cut at elements | Cut at containers | Median ms | Runs whose first walk was cut | Runs that named a budget | Runs |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Cua Driver | gpt-6.3-astra | 1662 | 13 | 174 | 55 | 193 | 0 | 1 | 85 |
| Cua Driver | Opus 5.6 | 1583 | 9 | 38 | 100 | 176 | 0 | 10 | 96 |

</details>
<!-- /render -->

<!-- render v4-hyprmasq,v4-hyprmasq-chromium,v4-cua,v4-cua-chromium,v4-hypruse,v4-hypruse-chromium,v4-computer-use-linux,v4-computer-use-linux-chromium frames -->
<details><summary>Numbers: first frames and unchanged frames, per task</summary>

| Task | hyprmasq: small first frame, unchanged frames | Cua Driver: small first frame, unchanged frames | hypruse: small first frame, unchanged frames | computer-use-linux: small first frame, unchanged frames |
| --- | --- | --- | --- | --- |
| Form with dropdowns · GTK 4 | 0/12, 0 | 0/12, 1 | 0/12, 0 | 0/12, 0 |
| Form without dropdowns · GTK 4 | 0/12, 0 | 0/12, 1 | 0/12, 2 | 0/12, 0 |
| Form with dropdowns · Qt | 0/12, 0 | 0/12, 36 | 0/12, 9 | 0/11, 1 |
| Form without dropdowns · Qt | 0/12, 0 | 0/12, 17 | 0/12, 3 | 0/7, 0 |
| Rename and move a file | 0/12, 0 | 0/12, 0 | 0/12, 14 | 0/12, 9 |
| Move a shape in Inkscape | 0/12, 0 | 0/12, 0 | 0/11, 0 | 0/12, 2 |
| Add a mail account, answer a mail | 0/12, 0 | 0/12, 33 | 3/12, 5 | 1/12, 8 |
| Upload to Forgejo, connect a dashboard | 3/12, 0 | 2/12, 1 | 1/8, 18 | 7/12, 8 |
| Label a photo, drag and drop · Firefox | 0/12, 0 | 4/12, 47 | 0/12, 0 | 0/12, 0 |
| Label a photo, custom drag · Firefox | 0/12, 0 | 0/12, 10 | 0/12, 0 | 0/12, 0 |
| Draw along a river bank · Firefox | 0/12, 0 | 0/12, 14 | 0/12, 0 | 0/12, 0 |
| Copy reports into a sheet · Firefox | 0/12, 9 | 1/12, 14 | 0/12, 10 | 0/12, 5 |
| Label a photo, drag and drop · Chromium | 0/12, 0 | 0/12, 0 | 0/12, 0 | 0/12, 0 |
| Label a photo, custom drag · Chromium | 0/12, 0 | 0/12, 0 | 0/12, 0 | 0/12, 0 |
| Draw along a river bank · Chromium | 0/12, 0 | 0/12, 1 | 0/12, 0 | 0/12, 0 |
| Copy reports into a sheet · Chromium | 0/12, 0 | 0/12, 10 | 0/12, 3 | 0/12, 1 |

</details>
<!-- /render -->
