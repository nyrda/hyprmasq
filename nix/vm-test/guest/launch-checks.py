import json
import os
from pathlib import Path
import subprocess
import tempfile

with tempfile.TemporaryDirectory() as tmp:
    mock = Path(tmp) / "hyprctl"
    mock.write_text("""#!/bin/sh
if [ "$1" = hyprmasq ]; then
    if [ "$SCENARIO" = launch-failed ]; then echo 'plugin unloaded'; exit 1; fi
    if [ "$SCENARIO" = launch-refused ]; then echo 'launch refused'; exit 0; fi
    printf '%s' "$4" > "$TOKEN_FILE"
    echo 'launched pid 123'
else
    case $SCENARIO in
        invalid) echo 'plugin unloaded' ;;
        empty) : ;;
        query-failed) echo '{"windows":[]}'; exit 1 ;;
        no-window) echo '{"windows":[]}' ;;
        splash-alone) printf '{"windows":[{"token":"%s","address":"0xde","splash":true}]}\\n' "$(cat "$TOKEN_FILE")" ;;
        splash-beside) printf '{"windows":[{"token":"%s","address":"0xde","splash":true},{"token":"%s","address":"0xabc","splash":false}]}\\n' "$(cat "$TOKEN_FILE")" "$(cat "$TOKEN_FILE")" ;;
        ended*) printf '{"windows":[],"ended":[{"token":"ab","status":0},{"token":"%s","status":%s}]}\\n' "$(cat "$TOKEN_FILE")" "${SCENARIO#ended-}" ;;
        *) printf '{"windows":[{"token":"%s","address":"0xabc"}]}\\n' "$(cat "$TOKEN_FILE")" ;;
    esac
fi
""")
    mock.chmod(0o755)
    env = dict(os.environ, PATH=tmp + ":" + os.environ["PATH"], TOKEN_FILE=tmp + "/token")
    for scenario, message in [("invalid", "invalid JSON"), ("empty", "invalid JSON"), ("query-failed", "cannot query"), ("launch-failed", "launch failed"), ("launch-refused", "launch failed")]:
        env["SCENARIO"] = scenario
        p = subprocess.run(["hyprmasq-launch", "--timeout", "5", "true"], env=env, capture_output=True, text=True, timeout=10)
        assert p.returncode == 1 and not p.stdout and message in p.stderr, (scenario, p)
        assert "parse error" not in p.stderr, p
    # A launch that has ended ends the wait, with the exit status when the plugin knows it.
    for scenario, message in [("ended-127", "exited with status 127, and no window"), ("ended-0", "exited with status 0, and no window"), ("ended-null", "exited, and no window")]:
        env["SCENARIO"] = scenario
        p = subprocess.run(["hyprmasq-launch", "--timeout", "30", "true"], env=env, capture_output=True, text=True, timeout=10)
        assert p.returncode == 1 and not p.stdout and message in p.stderr, (scenario, p)
    # An older plugin does not tell, and the wait takes its time.
    env["SCENARIO"] = "no-window"
    p = subprocess.run(["hyprmasq-launch", "--timeout", "1", "true"], env=env, capture_output=True, text=True, timeout=10)
    assert p.returncode == 1 and not p.stdout and "within 1s" in p.stderr, p
    # A splash screen gives way to the window beside it, and is the window when no other follows, here before the timeout.
    for scenario, address in [("splash-beside", "0xabc\n"), ("splash-alone", "0xde\n")]:
        env["SCENARIO"] = scenario
        p = subprocess.run(["hyprmasq-launch", "--timeout", "1", "true"], env=env, capture_output=True, text=True, timeout=10)
        assert p.returncode == 0 and p.stdout == address and not p.stderr, (scenario, p)
    env["SCENARIO"] = "success"
    p = subprocess.run(["hyprmasq-launch", "--workspace", "-A.z_09", "--timeout", "00008", "--", "true"], env=env, capture_output=True, text=True, timeout=10)
    assert p.returncode == 0 and p.stdout == "0xabc\n" and not p.stderr, p
