# The comparison's numbers

Every table behind [the comparison](comparison.md), generated from [comparison/data](comparison/data). Each is folded.

## Runs passed

A tool's pass rate with its 95 % interval, per agent and kind of task. The mean of both agents is never a pool.

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium,v3-failures headline -->
<details><summary>Numbers: pass rates with their intervals, per agent and kind of task</summary>

| Tool | Agent | All 16 units | Apps | Image tasks | Firefox | Chromium | Failed because of the tool |
| --- | --- | --- | --- | --- | --- | --- | --- |
| hyprmasq | gpt-6.2-sol | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| hyprmasq | Opus 5.5 | 94/96 (93–99 %) | 60/60 (94–100 %) | 34/36 (82–98 %) | 24/24 (86–100 %) | 22/24 (74–98 %) | 0 of 96 |
| hyprmasq | Mean of both | 99 % | 100 % | 97 % | 100 % | 96 % | – |
| Cua Driver | gpt-6.2-sol | 83/96 (78–92 %) | 54/60 (80–95 %) | 29/36 (65–90 %) | 18/24 (55–88 %) | 23/24 (80–99 %) | 10 of 96 |
| Cua Driver | Opus 5.5 | 78/96 (72–88 %) | 53/60 (78–94 %) | 25/36 (53–82 %) | 16/24 (47–82 %) | 21/24 (69–96 %) | 10 of 96 |
| Cua Driver | Mean of both | 84 % | 89 % | 75 % | 71 % | 92 % | – |
| hypruse | gpt-6.2-sol | 95/96 (94–100 %) | 60/60 (94–100 %) | 35/36 (86–100 %) | 23/24 (80–99 %) | 24/24 (86–100 %) | 0 of 96 |
| hypruse | Opus 5.5 | 92/96 (90–98 %) | 58/60 (89–99 %) | 34/36 (82–98 %) | 24/24 (86–100 %) | 22/24 (74–98 %) | 0 of 96 |
| hypruse | Mean of both | 97 % | 98 % | 96 % | 98 % | 96 % | – |
| computer-use-linux | gpt-6.2-sol | 96/96 (96–100 %) | 60/60 (94–100 %) | 36/36 (90–100 %) | 24/24 (86–100 %) | 24/24 (86–100 %) | 0 of 96 |
| computer-use-linux | Opus 5.5 | 85/96 (81–93 %) | 59/60 (91–100 %) | 26/36 (56–84 %) | 20/24 (64–93 %) | 18/24 (55–88 %) | 0 of 96 |
| computer-use-linux | Mean of both | 94 % | 99 % | 86 % | 92 % | 88 % | – |

</details>
<!-- /render -->

## Time

A time ratio is the geometric mean over tasks of a tool's median over hyprmasq's, within each agent, on the tasks
where both passed at least 3 of 6 runs. `hyprmasq`, Cua Driver and `hypruse` ran in rootless GPU containers on one host
(Ryzen 7 5800X3D), and `computer-use-linux` in KVM VMs (required for `/dev/uinput` on Hyprland): on that host for Sol,
and on a second host (Ryzen 5 5600X) for Opus.

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium headline-time -->
<details><summary>Time against hyprmasq, and the task units that entered it</summary>

| Tool | Agent | Time, times hyprmasq's | In tools, times hyprmasq's | Task units | Left out, too few passed runs |
| --- | --- | --- | --- | --- | --- |
| Cua Driver | gpt-6.2-sol | 1.74 | 0.83 | 14 of 16 | Form with dropdowns · Qt (passed: Cua Driver 1, hyprmasq 6); Label a photo, drag and drop · Firefox (passed: Cua Driver 0, hyprmasq 6) |
| Cua Driver | Opus 5.5 | 1.78 | 1.03 | 14 of 16 | Add a mail account, answer a mail (passed: Cua Driver 2, hyprmasq 6); Label a photo, drag and drop · Firefox (passed: Cua Driver 0, hyprmasq 6) |
| hypruse | gpt-6.2-sol | 1.29 | 0.85 | 16 of 16 | – |
| hypruse | Opus 5.5 | 1.38 | 0.78 | 16 of 16 | – |
| computer-use-linux (KVM VM) | gpt-6.2-sol | 2.13 | 2.93 | 16 of 16 | – |
| computer-use-linux (KVM VM) | Opus 5.5 | 1.64 | 1.09 | 14 of 16 | Draw along a river bank · Firefox (passed: computer-use-linux 2, hyprmasq 6); Draw along a river bank · Chromium (passed: computer-use-linux 0, hyprmasq 4) |

</details>
<!-- /render -->

## The user

**No view change** means that no window opened on the user's workspace, the workspace did not switch and the focus
never left the user's window. A run that did nothing leaves it alone too, so read it beside the result. Input to the
user's window and compositor shortcuts are instrumented from Cua Driver's logs only (`–` for hypruse and
computer-use-linux). Net end cursor displacement compares start and end pointer position (Hyprland's `focuswindow`
warps the pointer back onto the user's window when focus returns, so a run that moved the pointer can still end at
0 px).

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium user -->
<details><summary>Numbers: the user's view, beside the result</summary>

| Tool | Agent | Passed | No view change, all runs | No view change, passed runs | Runs with input to the user's window | Runs with compositor shortcuts | Net end cursor disp. ≠0 (med px) | Forgejo: user's work kept | Forgejo: characters lost |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| hyprmasq | gpt-6.2-sol | 96/96 | 96/96 | 96/96 | 0 | 0 | 0/96 (med 0) | 6/6 | 0 |
| hyprmasq | Opus 5.5 | 94/96 | 96/96 | 94/94 | 0 | 0 | 0/96 (med 0) | 6/6 | 0 |
| Cua Driver | gpt-6.2-sol | 83/96 | 45/96 | 40/83 | 2 | 14 | 48/96 (med 127) | 5/6 | 22 |
| Cua Driver | Opus 5.5 | 78/96 | 52/96 | 38/78 | 0 | 0 | 36/96 (med 0) | 4/6 | 24 |
| hypruse | gpt-6.2-sol | 95/96 | 13/96 | 13/95 | – | – | 18/96 (med 0) | 4/6 | 28 |
| hypruse | Opus 5.5 | 92/96 | 10/96 | 10/92 | – | – | 18/96 (med 0) | 3/6 | 18 |
| computer-use-linux | gpt-6.2-sol | 96/96 | 23/96 | 23/96 | – | – | 15/96 (med 0) | 3/6 | 78 |
| computer-use-linux | Opus 5.5 | 85/96 | 28/96 | 27/85 | – | – | 13/96 (med 0) | 4/6 | 5 |

</details>
<!-- /render -->

## Why runs failed

One verdict per failed run. [The failure verdicts](comparison/data/v3-failures.json) have every verdict, both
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

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium,v3-cua-attach,v3-failures attribution-table -->
<details><summary>Each task's failed runs, with the reasons for unclear</summary>

| Task | Tool | Agent | Passed | Model mistake | Tool problem | Unclear | Why unclear |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Draw along a river bank · Chromium | hyprmasq | Opus 5.5 | 4/6 | 2 | 0 | 0 | – |
| Upload to Forgejo, connect a dashboard | Cua Driver | gpt-6.2-sol | 5/6 | 1 | 0 | 0 | – |
| Form with dropdowns · Qt | Cua Driver | gpt-6.2-sol | 1/6 | 0 | 4 | 1 | reviewers disagree 1 |
| Form with dropdowns · Qt | Cua Driver | Opus 5.5 | 3/6 | 1 | 0 | 2 | reviewers disagree 2 |
| Add a mail account, answer a mail | Cua Driver | Opus 5.5 | 2/6 | 1 | 3 | 0 | – |
| Label a photo, drag and drop · Firefox | Cua Driver | gpt-6.2-sol | 0/6 | 0 | 6 | 0 | – |
| Label a photo, drag and drop · Firefox | Cua Driver | Opus 5.5 | 0/6 | 0 | 6 | 0 | – |
| Label a photo, custom drag · Firefox | Cua Driver | Opus 5.5 | 5/6 | 0 | 1 | 0 | – |
| Draw along a river bank · Firefox | Cua Driver | Opus 5.5 | 5/6 | 1 | 0 | 0 | – |
| Label a photo, custom drag · Chromium | Cua Driver | gpt-6.2-sol | 5/6 | 1 | 0 | 0 | – |
| Draw along a river bank · Chromium | Cua Driver | Opus 5.5 | 3/6 | 3 | 0 | 0 | – |
| Label a photo, custom drag · Firefox | hypruse | gpt-6.2-sol | 5/6 | 1 | 0 | 0 | – |
| Upload to Forgejo, connect a dashboard | hypruse | Opus 5.5 | 5/6 | 1 | 0 | 0 | – |
| Move a shape in Inkscape | hypruse | Opus 5.5 | 5/6 | 1 | 0 | 0 | – |
| Label a photo, drag and drop · Chromium | hypruse | Opus 5.5 | 5/6 | 1 | 0 | 0 | – |
| Draw along a river bank · Chromium | hypruse | Opus 5.5 | 5/6 | 1 | 0 | 0 | – |
| Form with dropdowns · Qt | computer-use-linux | Opus 5.5 | 5/6 | 1 | 0 | 0 | – |
| Draw along a river bank · Firefox | computer-use-linux | Opus 5.5 | 2/6 | 4 | 0 | 0 | – |
| Draw along a river bank · Chromium | computer-use-linux | Opus 5.5 | 0/6 | 6 | 0 | 0 | – |

</details>
<!-- /render -->

## Every task, tool and agent

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium comparison-table -->
<details><summary>Numbers</summary>

**Outcome and time**

| Task | Agent | Tool | Where | Passed (95 % interval) | Time s, passed | In tools s, passed | Time s, failed | No view change | User's work kept | Calls |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Form with dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 85 (72–110) | 34 (34–39) | – | 6/6 | – | 14 (13–18) |
| Form with dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 66 (60–124) | 26 (26–27) | – | 6/6 | – | 12 (11–13) |
| Form with dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 148 (112–190) | 26 (20–30) | – | 3/6 | – | 36 (23–40) |
| Form with dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · Qt | 1/6 (3–56 %) | – | – | 62 (56–67) | 5/6 | – | 9 (7–29) |
| Form with dropdowns | gpt-6.2-sol | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 103 (81–232) | 26 (22–38) | – | 1/6 | – | 32 (24–240) |
| Form with dropdowns | gpt-6.2-sol | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 100 (81–120) | 14 (12–21) | – | 0/6 | – | 60 (29–84) |
| Form with dropdowns | Opus 5.5 | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 84 (82–90) | 40 (39–41) | – | 6/6 | – | 20 (19–21) |
| Form with dropdowns | Opus 5.5 | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 74 (68–79) | 31 (30–33) | – | 6/6 | – | 21 (18–24) |
| Form with dropdowns | Opus 5.5 | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 200 (171–218) | 39 (24–42) | – | 4/6 | – | 64 (60–77) |
| Form with dropdowns | Opus 5.5 | Cua Driver | Hyprland container · Qt | 3/6 (19–81 %) | 145 (133–184) | 19 (19–25) | 62 (59–84) | 3/6 | – | 28 (11–55) |
| Form with dropdowns | Opus 5.5 | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 111 (101–124) | 21 (16–28) | – | 0/6 | – | 70 (37–73) |
| Form with dropdowns | Opus 5.5 | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 107 (100–118) | 11 (11–16) | – | 0/6 | – | 62 (46–70) |
| Form with dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 149 (129–161) | 56 (46–66) | – | 0/6 | – | 58 (51–78) |
| Form with dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 141 (118–151) | 38 (31–55) | – | 0/6 | – | 96 (61–101) |
| Form with dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 169 (130–229) | 48 (43–74) | – | 0/6 | – | 64 (53–154) |
| Form with dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · Qt | 5/6 (44–97 %) | 188 (154–192) | 19 (14–28) | 94 | 5/6 | – | 86 (40–115) |
| Form without dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 72 (69–102) | 30 (28–37) | – | 6/6 | – | 12 (12–14) |
| Form without dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 59 (54–71) | 24 (23–25) | – | 6/6 | – | 9 (7–10) |
| Form without dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 86 (66–96) | 11 (7–16) | – | 2/6 | – | 17 (14–24) |
| Form without dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · Qt | 6/6 (61–100 %) | 43 (40–84) | 6 (6–7) | – | 5/6 | – | 6 (6–8) |
| Form without dropdowns | gpt-6.2-sol | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 95 (81–110) | 22 (20–30) | – | 0/6 | – | 32 (24–76) |
| Form without dropdowns | gpt-6.2-sol | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 68 (59–80) | 11 (11–12) | – | 6/6 | – | 60 (55–64) |
| Form without dropdowns | Opus 5.5 | hyprmasq | Hyprland container · GTK 4 | 6/6 (61–100 %) | 78 (71–83) | 36 (34–37) | – | 6/6 | – | 18 (17–21) |
| Form without dropdowns | Opus 5.5 | hyprmasq | Hyprland container · Qt | 6/6 (61–100 %) | 59 (53–66) | 27 (27–28) | – | 6/6 | – | 14 (13–17) |
| Form without dropdowns | Opus 5.5 | Cua Driver | Hyprland container · GTK 4 | 6/6 (61–100 %) | 100 (86–228) | 16 (10–117) | – | 3/6 | – | 32 (28–37) |
| Form without dropdowns | Opus 5.5 | Cua Driver | Hyprland container · Qt | 6/6 (61–100 %) | 37 (30–48) | 6 (6–6) | – | 6/6 | – | 6 (4–7) |
| Form without dropdowns | Opus 5.5 | hypruse | Hyprland container · GTK 4 | 6/6 (61–100 %) | 109 (93–119) | 19 (17–26) | – | 0/6 | – | 50 (30–70) |
| Form without dropdowns | Opus 5.5 | hypruse | Hyprland container · Qt | 6/6 (61–100 %) | 140 (77–224) | 39 (10–46) | – | 5/6 | – | 63 (56–97) |
| Form without dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 122 (90–215) | 45 (34–78) | – | 1/6 | – | 72 (50–150) |
| Form without dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 60 (48–452) | 11 (7–58) | – | 6/6 | – | 40 (39–43) |
| Form without dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · GTK 4 | 6/6 (61–100 %) | 109 (94–127) | 28 (25–32) | – | 0/6 | – | 47 (43–56) |
| Form without dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · Qt | 6/6 (61–100 %) | 69 (58–88) | 3 (3–4) | – | 6/6 | – | 39 (38–42) |
| Move a shape in Inkscape | gpt-6.2-sol | hyprmasq | Hyprland container | 6/6 (61–100 %) | 25 (24–28) | 4 (4–4) | – | 6/6 | – | 5 (4–6) |
| Move a shape in Inkscape | gpt-6.2-sol | Cua Driver | Hyprland container | 6/6 (61–100 %) | 42 (34–46) | 7 (6–8) | – | 4/6 | – | 6 (6–8) |
| Move a shape in Inkscape | gpt-6.2-sol | hypruse | Hyprland container | 6/6 (61–100 %) | 27 (23–32) | 2 (2–3) | – | 6/6 | – | 8 (7–11) |
| Move a shape in Inkscape | Opus 5.5 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 23 (20–24) | 5 (4–5) | – | 6/6 | – | 5 (4–5) |
| Move a shape in Inkscape | Opus 5.5 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 31 (30–35) | 6 (4–6) | – | 6/6 | – | 6 (6–7) |
| Move a shape in Inkscape | Opus 5.5 | hypruse | Hyprland container | 5/6 (44–97 %) | 41 (26–47) | 4 (1–4) | 36 | 5/6 | – | 14 (8–16) |
| Move a shape in Inkscape | gpt-6.2-sol | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 46 (37–73) | 13 (10–20) | – | 6/6 | – | 9 (8–9) |
| Move a shape in Inkscape | Opus 5.5 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 71 (56–80) | 25 (16–27) | – | 6/6 | – | 12 (11–13) |
| Rename and move a file | gpt-6.2-sol | hyprmasq | Hyprland container | 6/6 (61–100 %) | 29 (27–32) | 6 (5–6) | – | 6/6 | – | 7 (6–7) |
| Rename and move a file | gpt-6.2-sol | Cua Driver | Hyprland container | 6/6 (61–100 %) | 40 (35–41) | 4 (2–8) | – | 3/6 | – | 8 (6–8) |
| Rename and move a file | gpt-6.2-sol | hypruse | Hyprland container | 6/6 (61–100 %) | 50 (46–97) | 6 (5–8) | – | 0/6 | – | 17 (13–31) |
| Rename and move a file | Opus 5.5 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 24 (16–26) | 6 (5–7) | – | 6/6 | – | 7 (5–7) |
| Rename and move a file | Opus 5.5 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 38 (31–41) | 6 (5–6) | – | 6/6 | – | 8 (7–9) |
| Rename and move a file | Opus 5.5 | hypruse | Hyprland container | 6/6 (61–100 %) | 44 (39–52) | 5 (4–8) | – | 0/6 | – | 19 (17–21) |
| Rename and move a file | gpt-6.2-sol | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 97 (72–112) | 35 (20–43) | – | 2/6 | – | 18 (12–23) |
| Rename and move a file | Opus 5.5 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 52 (43–72) | 9 (7–12) | – | 2/6 | – | 16 (9–26) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | hyprmasq | Hyprland container | 6/6 (61–100 %) | 82 (65–111) | 17 (17–19) | – | 6/6 | 6/6 | 17 (15–18) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | Cua Driver | Hyprland container | 5/6 (44–97 %) | 168 (137–240) | 21 (17–33) | 451 | 0/6 | 5/6 | 32 (27–42) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | hypruse | Hyprland container | 6/6 (61–100 %) | 134 (107–148) | 12 (7–16) | – | 0/6 | 4/6 | 60 (55–69) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 61 (49–69) | 22 (17–22) | – | 6/6 | 6/6 | 15 (14–18) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | Cua Driver | Hyprland container | 6/6 (61–100 %) | 152 (132–180) | 20 (10–23) | – | 0/6 | 4/6 | 43 (35–53) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | hypruse | Hyprland container | 5/6 (44–97 %) | 161 (104–201) | 28 (18–53) | 174 | 0/6 | 3/6 | 66 (49–102) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 303 (248–436) | 124 (100–195) | – | 0/6 | 3/6 | 76 (51–114) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 178 (139–208) | 49 (40–56) | – | 0/6 | 4/6 | 60 (51–62) |
| Add a mail account, answer a mail | gpt-6.2-sol | hyprmasq | Hyprland container | 6/6 (61–100 %) | 92 (78–122) | 25 (21–26) | – | 6/6 | – | 20 (18–25) |
| Add a mail account, answer a mail | gpt-6.2-sol | Cua Driver | Hyprland container | 6/6 (61–100 %) | 184 (119–469) | 20 (14–40) | – | 0/6 | – | 47 (32–59) |
| Add a mail account, answer a mail | gpt-6.2-sol | hypruse | Hyprland container | 6/6 (61–100 %) | 116 (84–132) | 20 (15–34) | – | 0/6 | – | 48 (27–64) |
| Add a mail account, answer a mail | Opus 5.5 | hyprmasq | Hyprland container | 6/6 (61–100 %) | 90 (82–112) | 38 (31–48) | – | 6/6 | – | 20 (19–23) |
| Add a mail account, answer a mail | Opus 5.5 | Cua Driver | Hyprland container | 2/6 (10–70 %) | – | – | 69 (57–317) | 3/6 | – | 41 (14–72) |
| Add a mail account, answer a mail | Opus 5.5 | hypruse | Hyprland container | 6/6 (61–100 %) | 104 (95–154) | 25 (18–32) | – | 0/6 | – | 42 (37–46) |
| Add a mail account, answer a mail | gpt-6.2-sol | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 228 (206–307) | 70 (63–109) | – | 0/6 | – | 72 (55–86) |
| Add a mail account, answer a mail | Opus 5.5 | computer-use-linux | Hyprland VM | 6/6 (61–100 %) | 138 (105–165) | 32 (28–36) | – | 0/6 | – | 51 (35–64) |
| Label a photo, drag and drop | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 46 (42–57) | 12 (12–12) | – | 6/6 | – | 5 (5–6) |
| Label a photo, drag and drop | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 44 (41–57) | 12 (12–12) | – | 6/6 | – | 5 (3–6) |
| Label a photo, drag and drop | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 80 (73–94) | 6 (5–7) | – | 0/6 | – | 14 (10–19) |
| Label a photo, drag and drop | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 0/6 (0–39 %) | – | – | 329 (293–501) | 0/6 | – | 46 (43–60) |
| Label a photo, drag and drop | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 52 (46–64) | 11 (9–23) | – | 0/6 | – | 10 (7–17) |
| Label a photo, drag and drop | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 57 (48–77) | 11 (10–28) | – | 0/6 | – | 10 (8–16) |
| Label a photo, drag and drop | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 53 (45–64) | 14 (13–16) | – | 6/6 | – | 7 (5–11) |
| Label a photo, drag and drop | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 52 (46–68) | 13 (13–16) | – | 6/6 | – | 7 (5–10) |
| Label a photo, drag and drop | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 92 (77–140) | 13 (9–18) | – | 0/6 | – | 22 (15–30) |
| Label a photo, drag and drop | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 0/6 (0–39 %) | – | – | 133 (94–157) | 6/6 | – | 29 (19–33) |
| Label a photo, drag and drop | Opus 5.5 | hypruse | Hyprland container · Chromium | 5/6 (44–97 %) | 56 (54–58) | 11 (11–11) | 56 | 0/6 | – | 10 (8–18) |
| Label a photo, drag and drop | Opus 5.5 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 54 (42–78) | 10 (9–12) | – | 0/6 | – | 17 (15–28) |
| Label a photo, drag and drop | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 83 (64–100) | 37 (22–40) | – | 0/6 | – | 16 (14–24) |
| Label a photo, drag and drop | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 71 (62–83) | 22 (22–29) | – | 0/6 | – | 20 (14–24) |
| Label a photo, drag and drop | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 56 (51–60) | 15 (15–16) | – | 0/6 | – | 13 (13–14) |
| Label a photo, drag and drop | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 65 (54–70) | 16 (16–18) | – | 0/6 | – | 13 (13–14) |
| Label a photo, custom drag | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 45 (38–51) | 12 (11–13) | – | 6/6 | – | 5 (3–6) |
| Label a photo, custom drag | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 44 (38–59) | 12 (12–13) | – | 6/6 | – | 5 (4–5) |
| Label a photo, custom drag | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 5/6 (44–97 %) | 59 (40–76) | 6 (5–7) | 76 | 0/6 | – | 9 (6–13) |
| Label a photo, custom drag | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 79 (64–86) | 7 (4–12) | – | 5/6 | – | 12 (9–22) |
| Label a photo, custom drag | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 50 (49–60) | 10 (10–22) | – | 0/6 | – | 17 (9–19) |
| Label a photo, custom drag | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 5/6 (44–97 %) | 48 (44–80) | 12 (10–31) | 48 | 0/6 | – | 10 (7–21) |
| Label a photo, custom drag | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 51 (43–59) | 13 (13–15) | – | 6/6 | – | 7 (5–9) |
| Label a photo, custom drag | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 51 (48–60) | 14 (13–16) | – | 6/6 | – | 7 (6–10) |
| Label a photo, custom drag | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 71 (59–88) | 9 (8–11) | – | 0/6 | – | 12 (11–16) |
| Label a photo, custom drag | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 5/6 (44–97 %) | 105 (76–139) | 20 (10–30) | 106 | 6/6 | – | 19 (13–24) |
| Label a photo, custom drag | Opus 5.5 | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 50 (44–57) | 10 (9–11) | – | 0/6 | – | 16 (8–17) |
| Label a photo, custom drag | Opus 5.5 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 59 (50–60) | 11 (9–12) | – | 0/6 | – | 15 (9–20) |
| Label a photo, custom drag | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 74 (70–107) | 23 (20–45) | – | 0/6 | – | 16 (15–18) |
| Label a photo, custom drag | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 68 (60–93) | 23 (21–27) | – | 0/6 | – | 16 (14–17) |
| Label a photo, custom drag | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 57 (52–66) | 15 (15–16) | – | 0/6 | – | 13 (12–13) |
| Label a photo, custom drag | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 59 (53–65) | 16 (16–17) | – | 0/6 | – | 14 (13–14) |
| Copy reports into a sheet | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 68 (65–78) | 16 (15–18) | – | 6/6 | – | 16 (15–18) |
| Copy reports into a sheet | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 72 (66–76) | 16 (15–17) | – | 6/6 | – | 17 (15–18) |
| Copy reports into a sheet | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 112 (93–141) | 17 (15–18) | – | 6/6 | – | 22 (18–26) |
| Copy reports into a sheet | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 139 (124–192) | 20 (18–25) | – | 6/6 | – | 27 (23–41) |
| Copy reports into a sheet | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 83 (65–94) | 8 (8–9) | – | 0/6 | – | 32 (29–37) |
| Copy reports into a sheet | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 91 (75–107) | 10 (9–13) | – | 0/6 | – | 35 (23–48) |
| Copy reports into a sheet | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 71 (70–77) | 20 (18–21) | – | 6/6 | – | 20 (19–22) |
| Copy reports into a sheet | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 73 (66–77) | 19 (18–20) | – | 6/6 | – | 21 (20–22) |
| Copy reports into a sheet | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 131 (86–165) | 20 (15–27) | – | 1/6 | – | 32 (21–38) |
| Copy reports into a sheet | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 125 (65–169) | 18 (11–68) | – | 2/6 | – | 24 (13–35) |
| Copy reports into a sheet | Opus 5.5 | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 97 (80–106) | 11 (10–15) | – | 0/6 | – | 40 (34–49) |
| Copy reports into a sheet | Opus 5.5 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 80 (73–90) | 10 (8–12) | – | 0/6 | – | 28 (24–31) |
| Copy reports into a sheet | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 206 (156–270) | 81 (40–113) | – | 4/6 | – | 52 (48–69) |
| Copy reports into a sheet | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 165 (133–210) | 43 (29–88) | – | 4/6 | – | 52 (40–103) |
| Copy reports into a sheet | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 123 (113–203) | 35 (26–55) | – | 4/6 | – | 44 (38–107) |
| Copy reports into a sheet | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 101 (80–120) | 21 (8–26) | – | 5/6 | – | 32 (20–38) |
| Draw along a river bank | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 6/6 (61–100 %) | 48 (31–49) | 3 (2–3) | – | 6/6 | – | 6 (5–8) |
| Draw along a river bank | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 58 (40–76) | 4 (3–8) | – | 6/6 | – | 7 (5–9) |
| Draw along a river bank | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 6/6 (61–100 %) | 168 (146–220) | 6 (5–13) | – | 0/6 | – | 20 (16–27) |
| Draw along a river bank | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 6/6 (61–100 %) | 209 (129–253) | 9 (7–11) | – | 6/6 | – | 22 (16–29) |
| Draw along a river bank | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 6/6 (61–100 %) | 66 (61–102) | 9 (7–10) | – | 0/6 | – | 16 (10–33) |
| Draw along a river bank | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 83 (53–165) | 9 (5–18) | – | 0/6 | – | 10 (9–14) |
| Draw along a river bank | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 4/6 (30–90 %) | 34 (29–73) | 2 (2–6) | 37 (33–40) | 6/6 | – | 5 (5–13) |
| Draw along a river bank | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 6/6 (61–100 %) | 36 (29–43) | 3 (3–3) | – | 6/6 | – | 6 (5–7) |
| Draw along a river bank | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 3/6 (19–81 %) | 117 (94–123) | 16 (7–16) | 112 (109–147) | 0/6 | – | 18 (16–22) |
| Draw along a river bank | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 5/6 (44–97 %) | 114 (54–139) | 12 (4–26) | 199 | 6/6 | – | 20 (9–39) |
| Draw along a river bank | Opus 5.5 | hypruse | Hyprland container · Chromium | 5/6 (44–97 %) | 52 (45–56) | 5 (4–5) | 52 | 0/6 | – | 10 (8–12) |
| Draw along a river bank | Opus 5.5 | hypruse | Hyprland container · Firefox | 6/6 (61–100 %) | 38 (35–44) | 4 (1–5) | – | 0/6 | – | 8 (7–27) |
| Draw along a river bank | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 6/6 (61–100 %) | 155 (120–216) | 40 (21–58) | – | 0/6 | – | 30 (18–63) |
| Draw along a river bank | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 6/6 (61–100 %) | 164 (125–1755) | 42 (30–48) | – | 0/6 | – | 34 (28–39) |
| Draw along a river bank | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 0/6 (0–39 %) | – | – | 106 (87–114) | 0/6 | – | 24 (22–30) |
| Draw along a river bank | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 2/6 (10–70 %) | – | – | 83 (79–91) | 0/6 | – | 17 (12–25) |

**Tokens and cost**

| Task | Agent | Tool | Where | Cost $ |
| --- | --- | --- | --- | --- |
| Form with dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · GTK 4 | 0.10 (0.08–0.21) |
| Form with dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · Qt | 0.08 (0.06–0.11) |
| Form with dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · GTK 4 | 0.33 (0.22–0.39) |
| Form with dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · Qt | 0.16 (0.10–0.28) |
| Form with dropdowns | gpt-6.2-sol | hypruse | Hyprland container · GTK 4 | 0.26 (0.19–0.51) |
| Form with dropdowns | gpt-6.2-sol | hypruse | Hyprland container · Qt | 0.24 (0.19–0.27) |
| Form with dropdowns | Opus 5.5 | hyprmasq | Hyprland container · GTK 4 | 0.42 (0.41–0.45) |
| Form with dropdowns | Opus 5.5 | hyprmasq | Hyprland container · Qt | 0.40 (0.37–0.44) |
| Form with dropdowns | Opus 5.5 | Cua Driver | Hyprland container · GTK 4 | 2.14 (2.08–2.33) |
| Form with dropdowns | Opus 5.5 | Cua Driver | Hyprland container · Qt | 1.14 (0.72–1.87) |
| Form with dropdowns | Opus 5.5 | hypruse | Hyprland container · GTK 4 | 0.88 (0.84–1.03) |
| Form with dropdowns | Opus 5.5 | hypruse | Hyprland container · Qt | 0.87 (0.83–0.98) |
| Form with dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · GTK 4 | 0.30 (0.28–0.35) |
| Form with dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · Qt | 0.21 (0.19–0.25) |
| Form with dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · GTK 4 | 2.62 (2.14–3.51) |
| Form with dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · Qt | 2.93 (1.49–3.78) |
| Form without dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · GTK 4 | 0.12 (0.08–0.15) |
| Form without dropdowns | gpt-6.2-sol | hyprmasq | Hyprland container · Qt | 0.08 (0.05–0.14) |
| Form without dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · GTK 4 | 0.17 (0.15–0.21) |
| Form without dropdowns | gpt-6.2-sol | Cua Driver | Hyprland container · Qt | 0.11 (0.09–0.15) |
| Form without dropdowns | gpt-6.2-sol | hypruse | Hyprland container · GTK 4 | 0.19 (0.17–0.25) |
| Form without dropdowns | gpt-6.2-sol | hypruse | Hyprland container · Qt | 0.14 (0.12–0.20) |
| Form without dropdowns | Opus 5.5 | hyprmasq | Hyprland container · GTK 4 | 0.38 (0.34–0.43) |
| Form without dropdowns | Opus 5.5 | hyprmasq | Hyprland container · Qt | 0.31 (0.29–0.33) |
| Form without dropdowns | Opus 5.5 | Cua Driver | Hyprland container · GTK 4 | 1.11 (1.01–1.33) |
| Form without dropdowns | Opus 5.5 | Cua Driver | Hyprland container · Qt | 0.53 (0.47–0.57) |
| Form without dropdowns | Opus 5.5 | hypruse | Hyprland container · GTK 4 | 0.76 (0.65–0.84) |
| Form without dropdowns | Opus 5.5 | hypruse | Hyprland container · Qt | 0.75 (0.50–1.35) |
| Form without dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · GTK 4 | 0.20 (0.18–0.29) |
| Form without dropdowns | gpt-6.2-sol | computer-use-linux | Hyprland VM · Qt | 0.15 (0.12–0.24) |
| Form without dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · GTK 4 | 1.74 (1.40–2.10) |
| Form without dropdowns | Opus 5.5 | computer-use-linux | Hyprland VM · Qt | 1.11 (1.00–1.34) |
| Move a shape in Inkscape | gpt-6.2-sol | hyprmasq | Hyprland container | 0.04 (0.03–0.11) |
| Move a shape in Inkscape | gpt-6.2-sol | Cua Driver | Hyprland container | 0.09 (0.07–0.15) |
| Move a shape in Inkscape | gpt-6.2-sol | hypruse | Hyprland container | 0.09 (0.06–0.13) |
| Move a shape in Inkscape | Opus 5.5 | hyprmasq | Hyprland container | 0.13 (0.13–0.14) |
| Move a shape in Inkscape | Opus 5.5 | Cua Driver | Hyprland container | 0.58 (0.54–0.68) |
| Move a shape in Inkscape | Opus 5.5 | hypruse | Hyprland container | 0.33 (0.19–0.42) |
| Move a shape in Inkscape | gpt-6.2-sol | computer-use-linux | Hyprland VM | 0.10 (0.08–0.16) |
| Move a shape in Inkscape | Opus 5.5 | computer-use-linux | Hyprland VM | 1.18 (0.97–1.33) |
| Rename and move a file | gpt-6.2-sol | hyprmasq | Hyprland container | 0.05 (0.04–0.07) |
| Rename and move a file | gpt-6.2-sol | Cua Driver | Hyprland container | 0.11 (0.08–0.16) |
| Rename and move a file | gpt-6.2-sol | hypruse | Hyprland container | 0.13 (0.09–0.19) |
| Rename and move a file | Opus 5.5 | hyprmasq | Hyprland container | 0.15 (0.11–0.16) |
| Rename and move a file | Opus 5.5 | Cua Driver | Hyprland container | 0.44 (0.40–0.48) |
| Rename and move a file | Opus 5.5 | hypruse | Hyprland container | 0.39 (0.32–0.43) |
| Rename and move a file | gpt-6.2-sol | computer-use-linux | Hyprland VM | 0.18 (0.14–0.29) |
| Rename and move a file | Opus 5.5 | computer-use-linux | Hyprland VM | 0.76 (0.55–1.05) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | hyprmasq | Hyprland container | 0.14 (0.12–0.20) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | Cua Driver | Hyprland container | 0.36 (0.27–0.45) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | hypruse | Hyprland container | 0.30 (0.24–0.39) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | hyprmasq | Hyprland container | 0.30 (0.28–0.35) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | Cua Driver | Hyprland container | 1.69 (1.33–2.08) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | hypruse | Hyprland container | 0.99 (0.71–1.64) |
| Upload to Forgejo, connect a dashboard | gpt-6.2-sol | computer-use-linux | Hyprland VM | 0.47 (0.34–0.59) |
| Upload to Forgejo, connect a dashboard | Opus 5.5 | computer-use-linux | Hyprland VM | 3.20 (2.05–4.53) |
| Add a mail account, answer a mail | gpt-6.2-sol | hyprmasq | Hyprland container | 0.15 (0.10–0.21) |
| Add a mail account, answer a mail | gpt-6.2-sol | Cua Driver | Hyprland container | 0.50 (0.31–0.54) |
| Add a mail account, answer a mail | gpt-6.2-sol | hypruse | Hyprland container | 0.28 (0.20–0.38) |
| Add a mail account, answer a mail | Opus 5.5 | hyprmasq | Hyprland container | 0.45 (0.43–0.52) |
| Add a mail account, answer a mail | Opus 5.5 | Cua Driver | Hyprland container | 1.72 (0.58–3.60) |
| Add a mail account, answer a mail | Opus 5.5 | hypruse | Hyprland container | 0.75 (0.67–1.05) |
| Add a mail account, answer a mail | gpt-6.2-sol | computer-use-linux | Hyprland VM | 0.44 (0.36–0.55) |
| Add a mail account, answer a mail | Opus 5.5 | computer-use-linux | Hyprland VM | 2.46 (1.42–3.73) |
| Label a photo, drag and drop | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 0.06 (0.04–0.10) |
| Label a photo, drag and drop | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 0.06 (0.03–0.12) |
| Label a photo, drag and drop | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 0.16 (0.12–0.16) |
| Label a photo, drag and drop | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 0.48 (0.38–0.68) |
| Label a photo, drag and drop | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 0.09 (0.07–0.10) |
| Label a photo, drag and drop | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 0.11 (0.08–0.16) |
| Label a photo, drag and drop | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 0.22 (0.18–0.27) |
| Label a photo, drag and drop | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 0.21 (0.19–0.28) |
| Label a photo, drag and drop | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 0.66 (0.51–0.97) |
| Label a photo, drag and drop | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 1.08 (0.80–1.26) |
| Label a photo, drag and drop | Opus 5.5 | hypruse | Hyprland container · Chromium | 0.29 (0.28–0.35) |
| Label a photo, drag and drop | Opus 5.5 | hypruse | Hyprland container · Firefox | 0.30 (0.26–0.42) |
| Label a photo, drag and drop | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 0.13 (0.11–0.24) |
| Label a photo, drag and drop | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 0.16 (0.12–0.19) |
| Label a photo, drag and drop | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 0.58 (0.53–0.59) |
| Label a photo, drag and drop | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 0.67 (0.56–0.69) |
| Label a photo, custom drag | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 0.05 (0.05–0.07) |
| Label a photo, custom drag | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 0.06 (0.04–0.09) |
| Label a photo, custom drag | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 0.10 (0.07–0.14) |
| Label a photo, custom drag | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 0.16 (0.10–0.20) |
| Label a photo, custom drag | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 0.10 (0.08–0.15) |
| Label a photo, custom drag | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 0.12 (0.09–0.14) |
| Label a photo, custom drag | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 0.21 (0.18–0.24) |
| Label a photo, custom drag | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 0.22 (0.19–0.27) |
| Label a photo, custom drag | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 0.53 (0.48–0.64) |
| Label a photo, custom drag | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 0.74 (0.59–0.96) |
| Label a photo, custom drag | Opus 5.5 | hypruse | Hyprland container · Chromium | 0.29 (0.24–0.33) |
| Label a photo, custom drag | Opus 5.5 | hypruse | Hyprland container · Firefox | 0.32 (0.28–0.35) |
| Label a photo, custom drag | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 0.15 (0.13–0.20) |
| Label a photo, custom drag | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 0.13 (0.12–0.14) |
| Label a photo, custom drag | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 0.59 (0.54–0.62) |
| Label a photo, custom drag | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 0.62 (0.60–0.65) |
| Copy reports into a sheet | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 0.11 (0.09–0.17) |
| Copy reports into a sheet | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 0.14 (0.10–0.16) |
| Copy reports into a sheet | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 0.23 (0.20–0.29) |
| Copy reports into a sheet | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 0.34 (0.26–0.52) |
| Copy reports into a sheet | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 0.20 (0.16–0.36) |
| Copy reports into a sheet | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 0.23 (0.19–0.27) |
| Copy reports into a sheet | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 0.43 (0.40–0.43) |
| Copy reports into a sheet | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 0.42 (0.39–0.43) |
| Copy reports into a sheet | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 1.49 (0.93–1.99) |
| Copy reports into a sheet | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 1.38 (0.87–1.64) |
| Copy reports into a sheet | Opus 5.5 | hypruse | Hyprland container · Chromium | 0.90 (0.68–1.07) |
| Copy reports into a sheet | Opus 5.5 | hypruse | Hyprland container · Firefox | 0.63 (0.59–0.76) |
| Copy reports into a sheet | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 0.25 (0.21–0.31) |
| Copy reports into a sheet | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 0.28 (0.18–0.33) |
| Copy reports into a sheet | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 2.40 (2.31–3.38) |
| Copy reports into a sheet | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 2.28 (1.55–2.65) |
| Draw along a river bank | gpt-6.2-sol | hyprmasq | Hyprland container · Chromium | 0.07 (0.05–0.12) |
| Draw along a river bank | gpt-6.2-sol | hyprmasq | Hyprland container · Firefox | 0.07 (0.06–0.11) |
| Draw along a river bank | gpt-6.2-sol | Cua Driver | Hyprland container · Chromium | 0.27 (0.21–0.34) |
| Draw along a river bank | gpt-6.2-sol | Cua Driver | Hyprland container · Firefox | 0.36 (0.27–0.40) |
| Draw along a river bank | gpt-6.2-sol | hypruse | Hyprland container · Chromium | 0.12 (0.09–0.17) |
| Draw along a river bank | gpt-6.2-sol | hypruse | Hyprland container · Firefox | 0.14 (0.10–0.22) |
| Draw along a river bank | Opus 5.5 | hyprmasq | Hyprland container · Chromium | 0.17 (0.16–0.35) |
| Draw along a river bank | Opus 5.5 | hyprmasq | Hyprland container · Firefox | 0.19 (0.16–0.21) |
| Draw along a river bank | Opus 5.5 | Cua Driver | Hyprland container · Chromium | 0.70 (0.64–0.83) |
| Draw along a river bank | Opus 5.5 | Cua Driver | Hyprland container · Firefox | 0.79 (0.44–1.28) |
| Draw along a river bank | Opus 5.5 | hypruse | Hyprland container · Chromium | 0.26 (0.24–0.28) |
| Draw along a river bank | Opus 5.5 | hypruse | Hyprland container · Firefox | 0.23 (0.18–0.26) |
| Draw along a river bank | gpt-6.2-sol | computer-use-linux | Hyprland VM · Chromium | 0.19 (0.18–0.33) |
| Draw along a river bank | gpt-6.2-sol | computer-use-linux | Hyprland VM · Firefox | 0.24 (0.18–0.29) |
| Draw along a river bank | Opus 5.5 | computer-use-linux | Hyprland VM · Chromium | 0.85 (0.72–0.98) |
| Draw along a river bank | Opus 5.5 | computer-use-linux | Hyprland VM · Firefox | 0.74 (0.66–0.85) |

</details>
<!-- /render -->

## Side checks

Cua Driver with the user's Chromium started with `--remote-debugging-port=0`, on the 5 Chromium units where attaching
applies (never pooled with the primary runs). Its Opus ran on eager MCP schemas, so it stands beside the Cua Driver runs
of the earlier headline (`v3-eager-cua`), whose Opus did too.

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

One full round of hyprmasq (32 runs across all 16 units and both agents, `n = 1` per unit/agent) in the exact same
3 × 2-core KVM VM setup as computer-use-linux, measuring VM vs GPU-container overhead directly (never pooled with the
primary runs). Its Opus ran on eager MCP schemas, so it stands beside the hyprmasq runs of the earlier headline
(`v3-eager-hyprmasq`), whose Opus did too. Because `n = 1` per cell, single-unit ratios span 0.68–2.60× (Forgejo Sol had a 143 s API stall), so the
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
per-run medians 170–176 ms, 0 first walks cut, 38 of 2,205 walks cut by a time budget). The frames table holds flags, not failures: a
first screenshot under half the encoded size of the later ones, as an undrawn window is mostly blank or a page filled
in later, and screenshots unchanged after input.

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium walks -->
<details><summary>Numbers: Cua Driver's accessibility walks</summary>

| Tool | Agent | Walks | Cut by time | Cut at elements | Cut at containers | Median ms | Runs whose first walk was cut | Runs that named a budget | Runs |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Cua Driver | gpt-6.2-sol | 1131 | 22 | 45 | 81 | 176 | 0 | 5 | 96 |
| Cua Driver | Opus 5.5 | 1074 | 16 | 30 | 46 | 170 | 0 | 26 | 96 |

</details>
<!-- /render -->

<!-- render v3-hyprmasq,v3-hyprmasq-chromium,v3-cua,v3-cua-chromium,v3-hypruse,v3-hypruse-chromium,v3-computer-use-linux,v3-computer-use-linux-chromium frames -->
<details><summary>Numbers: first frames and unchanged frames, per task</summary>

| Task | hyprmasq: small first frame, unchanged frames | Cua Driver: small first frame, unchanged frames | hypruse: small first frame, unchanged frames | computer-use-linux: small first frame, unchanged frames |
| --- | --- | --- | --- | --- |
| Upload to Forgejo, connect a dashboard | 0/12, 0 | 7/12, 0 | 1/12, 2 | 8/12, 15 |
| Rename and move a file | 0/12, 0 | 0/12, 0 | 1/12, 0 | 0/12, 3 |
| Form with dropdowns · GTK 4 | 0/12, 0 | 0/12, 4 | 0/12, 0 | 0/12, 1 |
| Form without dropdowns · GTK 4 | 0/12, 0 | 0/12, 1 | 0/12, 0 | 0/12, 0 |
| Form with dropdowns · Qt | 0/12, 0 | 0/12, 26 | 0/12, 2 | 0/12, 2 |
| Form without dropdowns · Qt | 0/12, 0 | 0/12, 13 | 0/12, 2 | 0/6, 0 |
| Move a shape in Inkscape | 0/12, 0 | 0/12, 0 | 0/12, 0 | 2/12, 4 |
| Add a mail account, answer a mail | 0/12, 0 | 5/12, 13 | 4/12, 2 | 2/12, 7 |
| Label a photo, drag and drop · Firefox | 0/12, 0 | 0/12, 24 | 0/12, 0 | 0/12, 0 |
| Label a photo, custom drag · Firefox | 0/12, 0 | 0/12, 14 | 0/12, 0 | 0/12, 0 |
| Copy reports into a sheet · Firefox | 0/12, 0 | 0/12, 15 | 0/12, 3 | 2/12, 3 |
| Draw along a river bank · Firefox | 0/12, 0 | 0/12, 17 | 0/12, 0 | 2/12, 0 |
| Label a photo, drag and drop · Chromium | 0/12, 0 | 0/12, 0 | 0/12, 0 | 0/12, 0 |
| Label a photo, custom drag · Chromium | 0/12, 0 | 0/12, 0 | 0/12, 0 | 0/12, 0 |
| Copy reports into a sheet · Chromium | 0/12, 0 | 0/12, 16 | 0/12, 5 | 0/12, 4 |
| Draw along a river bank · Chromium | 0/12, 0 | 0/12, 0 | 0/12, 0 | 5/12, 0 |

</details>
<!-- /render -->
