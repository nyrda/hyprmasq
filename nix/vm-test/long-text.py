# act types long text in fast blocks into apps on GTK and Qt and into the pages of Chromium and Firefox, each block once
# the app has handled the one before. nix/text-probe.py and guest/text.html log their text at every character, with its
# time.
text_random = random.Random(4)
text_words = "Moss Hill ballet needs coffee Books Letter success 4422 vacuum Yellow Kiwi 1007 Zoo ALL (a+b)*{c} \"so\" ~/x_y; #7 50% A&B".split()
text_windows = {}
# Browsers and Writer draw a frame for each block. Without a GPU, as in the VM, that is most of the time that their text
# takes, so it has no limit there, nor does that of an app that is slow with each key by itself.
text_draws_fast = nested
text_agent = Mcp("text")
text_agent.initialize()


def text_of_words(length):
    """Words with capitals, digits, symbols that need Shift, and doubled letters."""
    text = ""
    while len(text) < length:
        text += text_random.choice(text_words) + " "
    return text[: length - 1] + "."


def text_home():
    focus_workspace(4)
    dispatch(f'hl.dsp.focus({{ window = "address:{visible}" }})')
    wait_for("foot focus", lambda: snapshot() == (4, visible))


def text_open(title, command, log=None):
    """Opens a probe's window alone on a hidden workspace and waits until its field is ready."""
    focus_workspace(120 + len(text_windows))
    spawn(command, log or title)
    # Firefox puts its name after the page's title.
    found = lambda: [c["address"] for c in clients() if f"{c['title']} ".startswith(f"{title} ")]
    wait_for(title, lambda: len(found()) == 1, timeout=120)
    text_windows[title] = found()[0]
    machine.wait_until_succeeds(f"grep -q ' ready$' /tmp/hyprmasq-{title}.log", timeout=60)
    time.sleep(0.5)
    text_home()


def text_page(title, browser, **query):
    url = shlex.quote(f"http://127.0.0.1:8099/?name={title}" + "".join(f"&{key}={value}" for key, value in query.items()))
    if browser == "firefox":
        command = f"env MOZ_ENABLE_WAYLAND=1 firefox --profile /tmp/hm-text-firefox --new-window {url}"
    else:
        command = ("chromium --ozone-platform=wayland --user-data-dir=/tmp/hm-text-chromium --no-first-run "
                   f"--no-default-browser-check --disable-gpu --new-window --app={url}")
    text_open(title, command, log=f"{title}-out")


def text_typed(title, length, stop=None, given=None, then=()):
    """Types a text of that length, or the one given, into the field, and then sends the actions of then, with stop a pattern of a process to stop for 1.5 s meanwhile, and
    returns the ms that act took and how many characters the app had yet to handle when it returned. The text has to
    arrive as it is."""
    typed = [e for _, e in probe_events(title) if e.startswith("text ")]
    before = json.loads(typed[-1][5:]) if typed else ""
    start, text = len(probe_events(title)), given or text_of_words(length)
    arguments = {"window": text_windows[title], "actions": [["type", text], *then], "deadline_ms": 30000}
    if stop:
        call = text_agent.start("act", arguments)
        time.sleep(0.5)
        # The brackets of the pattern keep it from matching the shell that runs it.
        machine.succeed(f"pids=$(pgrep -f '{stop}'); kill -STOP $pids; sleep 1.5; kill -CONT $pids")
        result = text_agent.result(call)
    else:
        result = text_agent.call("act", arguments)
    assert not result.is_error and result.data["actions"]["delivery"] == "complete", result
    wait_for(f"the text of {title}", lambda: any(e.startswith("text ") for _, e in probe_events(title, start)), timeout=30)
    time.sleep(0.5)
    events = probe_events(title, start)
    got = json.loads([e for _, e in events if e.startswith("text ")][-1][5:])
    assert got == before + text, (title, text, got[len(before):])
    handled = [int(e.split()[1]) for t, e in events if e.startswith("length ") and t <= 1000 * result.received]
    assert snapshot() == (4, visible)
    took, missing = 1000 * (result.received - result.sent), len(got) - (handled[-1] if handled else len(before))
    print(f"long text: {title} took {took:.0f} ms for {length} characters, {missing} missing at the end")
    return took, missing


machine.succeed("install -d -o alice /tmp/hm-text-firefox && printf '%s\\n' 'user_pref(\"browser.aboutwelcome.enabled\", false);' "
                "'user_pref(\"datareporting.policy.dataSubmissionPolicyBypassNotification\", true);' 'user_pref(\"termsofuse.bypassNotification\", true);' "
                "'user_pref(\"browser.shell.checkDefaultBrowser\", false);' > /tmp/hm-text-firefox/user.js")
alice("nohup python3 /etc/hyprmasq-test/text-server.py > /tmp/hyprmasq-text-server.log 2>&1 &")
text_home()

with subtest("long text arrives whole and fast in GTK 3, GTK 4, Qt, Chromium and Firefox"):
    for text_kit in ["gtk3", "gtk4", "qt"]:
        text_open(f"hm-t-{text_kit}", f"hyprmasq-text-probe {text_kit} hm-t-{text_kit}")
    text_page("hm-t-chromium", "chromium", kind="area")
    text_page("hm-t-firefox", "firefox", kind="edit")
    for text_title in list(text_windows):
        # At 15 ms a key, the text takes 19 s.
        text_took, text_missing = text_typed(text_title, 1285)
        text_limited = text_draws_fast or text_title in ("hm-t-gtk3", "hm-t-gtk4", "hm-t-qt")
        assert (text_took < 8000 or not text_limited) and text_missing == 0, (text_title, text_took, text_missing)

with subtest("long text with characters of AltGr and Compose arrives as it is under a German keymap"):
    hypr("eval " + shlex.quote('hl.config({ input = { kb_layout = "de" } })'))
    # Qt puts a composed character before plain ones that wait in its queue, which made café a céaf in fast text.
    text_line = "Größe [x] {y} z\\y ~a |b 5€ Yacht @home über Zeit und Jazz, vier Kisten Quark dazu ALLES am 24. im café "
    text_line = " ".join([text_line, text_line.replace("café", "Büro"), text_line]) + "Ende"
    for text_title in ["hm-t-gtk3", "hm-t-qt", "hm-t-chromium", "hm-t-firefox"]:
        text_took, text_missing = text_typed(text_title, len(text_line), given=text_line)
        text_limited = text_draws_fast or text_title in ("hm-t-gtk3", "hm-t-qt")
        assert (text_took < len(text_line) * 15 or not text_limited) and text_missing == 0, (text_title, text_took, text_missing)
    hypr("eval " + shlex.quote('hl.config({ input = { kb_layout = "us" } })'))

with subtest("long text arrives whole and fast in LibreOffice Writer"):
    alice("mkdir -p ~/.config/libreoffice/4/user && cp /etc/hyprmasq-libreoffice.xcu ~/.config/libreoffice/4/user/registrymodifications.xcu && "
          "cd /tmp && echo > hm-t-writer.txt && timeout 120 soffice --headless --convert-to odt:writer8 hm-t-writer.txt > /tmp/hyprmasq-t-convert.log 2>&1")
    focus_workspace(141)
    spawn("soffice --nologo /tmp/hm-t-writer.odt", "t-writer")
    text_writer = lambda: [c["address"] for c in clients() if c["title"].startswith("hm-t-writer.odt")]
    wait_for("Writer", lambda: len(text_writer()) == 1, timeout=120)
    wait_drawn(text_writer()[0], 300)
    text_home()
    text_line = "Moss " + text_of_words(1280)
    text_result = text_agent.call("act", {"window": text_writer()[0], "actions": [["type", text_line]], "deadline_ms": 30000})
    assert not text_result.is_error and (text_result.received - text_result.sent < 8 or not text_draws_fast), text_result
    text_saved = "import html, re, zipfile; x = zipfile.ZipFile('/tmp/hm-t-writer.odt').read('content.xml').decode(); print(html.unescape(re.sub('<[^>]*>', '', x[x.index('<office:text'):])).strip())"
    text_agent.call("act", {"window": text_writer()[0], "actions": [["key", "ctrl+s"]]})
    # Its autocorrection turns the quotes.
    wait_for("the saved text", lambda: re.sub("[\u201c\u201d]", '"', machine.succeed(f"python3 -c {shlex.quote(text_saved)}").strip()) == text_line, timeout=15)
    assert snapshot() == (4, visible)
    machine.succeed("pkill -f '[s]office'")
    wait_for("Writer closed", lambda: not text_writer())

with subtest("a line break in long text acts as in short text, and what follows it comes at the usual pace"):
    # A list of suggestions opens 120 ms after the last key and a fetch, and takes Enter while it is open. The Enter
    # after the text comes before that, after long text as after short text, which goes at the usual pace.
    text_page("hm-t-suggest", "chromium", kind="suggest")
    for text_length, text_then, text_enter in [(40, [["key", "enter"]], "entered"), (300, [["key", "enter"]], "entered"), (40, [["pause", 600], ["key", "enter"]], "picked")]:
        text_start = len(probe_events("hm-t-suggest"))
        text_took, text_missing = text_typed("hm-t-suggest", text_length, then=text_then)
        assert (text_took < 4000 or not text_draws_fast) and text_missing == 0, (text_took, text_missing)
        text_enters = [e.split()[0] for _, e in probe_events("hm-t-suggest", text_start) if e.startswith(("entered", "picked"))]
        assert text_enters == [text_enter], (text_length, text_enters)
    # foot tells when each key reaches a program, as one that takes fast keys for a paste sees them.
    text_keys = foot("hm-t-keys", "python3 /etc/hyprmasq-test/key-times.py")
    text_home()
    text_socket = open_socket(text_keys)
    text_line = "a" * 210 + "\n" + "b" * 100
    # Lines that are no answers to the sender's question count for nothing.
    text_reply = json.loads(alice(f"python3 /etc/hyprmasq-test/fast-text.py {text_socket} garbled 0 {shlex.quote(text_line)}"))
    assert text_reply["outcome"]["ok"] and text_reply["status"] == 0, text_reply
    # Each question tells the events since the last ahead, a press and a release for each key, so together they tell of
    # all keys but the ten at the end. A block has 64 keys at most.
    assert sum(b["events"] for b in text_reply["blocks"]) == 2 * (311 - 10), text_reply
    assert [b.get("start", False) for b in text_reply["blocks"]].count(True) == 2 and max(b["events"] for b in text_reply["blocks"]) == 2 * 64, text_reply
    time.sleep(0.5)
    text_times = [json.loads(line) for line in machine.succeed("cat /tmp/hyprmasq-key-times.log").splitlines()]
    text_chars = [(at, char) for at, chars in text_times for char in chars]
    assert "".join(char for _, char in text_chars) == text_line.replace("\n", "\r"), text_chars
    text_enter = next(i for i, (_, char) in enumerate(text_chars) if char == "\r")
    text_fast = [i for i in range(1, len(text_chars)) if text_chars[i][0] - text_chars[i - 1][0] < 8]
    # Codex takes Enter for a line break of a paste within 120 ms of fast keys.
    assert len(text_fast) > 200 and text_chars[text_enter][0] - text_chars[max(i for i in text_fast if i < text_enter)][0] >= 120, text_chars
    machine.succeed("pkill -f '[k]ey-times.py'")

with subtest("an app that falls behind with long text has as much of it as at the usual pace when act returns"):
    # 20 ms of work for each character, of which the usual pace leaves 15: a quarter of the text is missing after it.
    text_open("hm-t-slow", "hyprmasq-text-probe gtk3 hm-t-slow --sleep 20")
    text_page("hm-t-slow-page", "chromium", kind="area", work=20)
    for text_title in ["hm-t-slow", "hm-t-slow-page"]:
        text_took, text_missing = text_typed(text_title, 200)
        assert text_took > 200 * 15 and text_missing <= 200 / 4 + 10, (text_title, text_took, text_missing)
    # An app that takes 5 ms sets the pace.
    text_open("hm-t-steady", "hyprmasq-text-probe gtk4 hm-t-steady --sleep 5")
    text_took, text_missing = text_typed("hm-t-steady", 600)
    assert (text_took < 600 * 15 or not text_draws_fast) and text_missing == 0, (text_took, text_missing)
    # One that shows nothing, as a password prompt can, is asked all the same.
    text_open("hm-t-silent", "hyprmasq-text-probe qt hm-t-silent --silent")
    text_took, text_missing = text_typed("hm-t-silent", 600)
    assert text_took < 600 * 15 and text_missing == 0, (text_took, text_missing)
    # A stopped app gets no more than a block of it, and the rest once it goes on.
    for text_title, text_process in [("hm-t-gtk4", "[t]ext-probe.py gtk4 hm-t-gtk4"), ("hm-t-firefox", "[f]irefox")]:
        text_took, text_missing = text_typed(text_title, 600, stop=text_process)
        assert text_missing == 0, (text_title, text_took, text_missing)

with subtest("long text goes at the usual pace into other apps, and into the app that the user is in"):
    text_foot = foot("hm-t-foot", "sh -c " + shlex.quote("stty -icanon; exec cat > /tmp/hyprmasq-t-foot.txt"))
    text_open("hm-t-tk", f"env {x_env} hyprmasq-text-probe tk hm-t-tk")
    text_line = text_of_words(200)
    text_result = text_agent.call("act", {"window": text_foot, "actions": [["type", text_line]]})
    assert not text_result.is_error and text_result.received - text_result.sent > 200 * 0.015, text_result
    machine.wait_until_succeeds("[ $(wc -c < /tmp/hyprmasq-t-foot.txt) = 200 ]", timeout=10)
    assert machine.succeed("cat /tmp/hyprmasq-t-foot.txt") == text_line
    text_took, _ = text_typed("hm-t-tk", 200)
    assert text_took > 200 * 15, text_took
    # The user's focus is in the other window of the app.
    focus_workspace(4)
    spawn("hyprmasq-text-probe gtk3 hm-t-second --second hm-t-user", "hm-t-second")
    wait_for("the windows", lambda: client("hm-t-second") and client("hm-t-user"))
    dispatch('hl.dsp.window.move({ window = "title:^hm-t-second$", workspace = "140", follow = false })')
    text_user = client("hm-t-user")["address"]
    dispatch(f'hl.dsp.focus({{ window = "address:{text_user}" }})')
    wait_for("the user in the app", lambda: snapshot() == (4, text_user))
    text_line = text_of_words(200)
    text_result = text_agent.call("act", {"window": client("hm-t-second")["address"], "actions": [["type", text_line]]})
    assert not text_result.is_error and text_result.received - text_result.sent > 200 * 0.015, text_result
    wait_for("the text", lambda: f"text {json.dumps(text_line)}" in [e for _, e in probe_events("hm-t-second")], timeout=10)
    assert snapshot() == (4, text_user)
    text_home()

with subtest("a signal ends long text at once, and the sender tells how many keys arrived"):
    text_before = len(json.loads([e for _, e in probe_events("hm-t-qt") if e.startswith("text ")][-1][5:]))
    text_socket = open_socket(text_windows["hm-t-qt"])
    text_start = len(probe_events("hm-t-qt"))
    text_reply = json.loads(alice(f"python3 /etc/hyprmasq-test/fast-text.py {text_socket} ahead 600 {shlex.quote(text_of_words(1285))}"))
    assert text_reply["status"] == 1 and text_reply["outcome"]["error"]["code"] == "cancelled" and text_reply["outcome"]["delivery"] == "partial", text_reply
    wait_for("the part of the text", lambda: any(e.startswith("text ") for _, e in probe_events("hm-t-qt", text_start)), timeout=10)
    text_got = len(json.loads([e for _, e in probe_events("hm-t-qt", text_start) if e.startswith("text ")][-1][5:])) - text_before
    assert text_got == text_reply["outcome"]["progress"]["keys"] and 200 <= text_got < 450, (text_got, text_reply)
    # A caller that answers nothing gets the usual pace.
    text_start = len(probe_events("hm-t-qt"))
    text_reply = json.loads(alice(f"python3 /etc/hyprmasq-test/fast-text.py {text_socket} none 0 {shlex.quote(text_of_words(300))}"))
    assert text_reply["outcome"]["ok"] and len(text_reply["blocks"]) == 3, text_reply
    text_lengths = [t for t, e in probe_events("hm-t-qt", text_start) if e.startswith("length ")]
    assert len(text_lengths) == 300 and text_lengths[-1] - text_lengths[0] >= 299 * 15 - 50, text_lengths
    # A question before a first block may take what the budget leaves over, and a wait before the text that lasted longer
    # than planned has taken that already. 100 characters take 1.5 s at the usual pace.
    for text_wait, text_questions in [(1, 1), (600, 0)]:
        text_reply = json.loads(alice(f"python3 /etc/hyprmasq-test/fast-text.py {text_socket} none 0 {'a' * 100} --budget 2000 sync 0 {text_wait}"))
        assert text_reply["outcome"]["ok"] and len(text_reply["blocks"]) == text_questions, (text_wait, text_reply)

machine.succeed("pkill -f '[h]yprmasq-text-probe.py'; pkill -f '[t]ext-server.py'; pkill -f '[h]m-text-chromium'; pkill -f '[h]m-text-firefox'; true")
assert text_agent.stop() == 0
