## What it does

<!-- The change as it is now: what it does and why. -->

## How it was tested

<!-- CI evaluates the flake, builds the plugin for each Hyprland it targets and the MCP server, runs all Go tests, checks
C/C++ and Go formatting, and runs the bench unit tests including Calc/LibreOffice.
Record any additional checks here. -->

## Test gate

CI runs the checks listed above. The test gate is local and runs on the author's machine on the PR's head commit before the PR is opened.
It picks the areas of the test that the change can affect, and runs none for a change such as one of docs alone:

```sh
./dev.sh gate
```

After new commits, an amend, a rebase or a force-push, run it again before the PR is merged, for what changed since the commit it passed on:

```sh
./dev.sh gate --since COMMIT
```

- [ ] Passed on the PR's head commit: <!-- the last line that the gate printed -->
- [ ] On Hyprland main, `./dev.sh gate --hyprland main`, or not needed: <!-- its last line, or why the PR does not need it -->
- [ ] Before merging: the head commit is still the one above, or the gate passed for what changed since: <!-- its last line -->

Where you named the areas yourself, say here why they are enough. A PR that changes how the test itself runs in the VM or the container passes both tests whole. A PR that moves `hyprland-main` or changes code that only Hyprland main builds also passes the gate on Hyprland main, see "Hyprland main" in `docs/development.md`.

## Notes for reviewers

<!-- What a reviewer must know. Remove this section when there is nothing. -->
