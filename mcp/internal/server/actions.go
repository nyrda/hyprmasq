package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// An action of an act batch, checked and with canonical names.
type action struct {
	Kind string
	// Shot pixels, for click, move and scroll.
	X, Y float64
	// Shot pixels, for path, and its curve: line or spline.
	Points    [][2]float64
	Curve     string
	Button    string
	Count     int
	Modifiers []string
	DX, DY    float64
	Unit      string
	Text      string
	// A paste that act types, see typePastes.
	TypedPaste bool
	Keys       []string
	Repeat     int
	Ms         int
	// The page scroll that next_page asks for, which messages name as next_page: it is no member of actions.
	NextPage bool
	// The shot whose pixels X and Y are, for a next_page that names a shot of its own, or nil for the batch's shot.
	Shot *shot
	// For a look that holds a button, the window's centre in window-local logical pixels, where the button goes down.
	// resolveLooks sets it.
	CX, CY float64
}

// in returns the shot whose pixels the action's coordinates are: its own, or sh, the batch's.
func (a *action) in(sh *shot) *shot {
	if a.Shot != nil {
		return a.Shot
	}
	return sh
}

func (a *action) hasCoordinates() bool {
	switch a.Kind {
	case "click", "move", "path", "scroll":
		return true
	}
	return false
}

// pressesKeys tells whether the action presses a chord: a key, or a hold, which keeps it pressed for a time.
func (a *action) pressesKeys() bool {
	return a.Kind == "key" || a.Kind == "hold"
}

// holdsButton tells whether the action holds a button down while the pointer moves, as a path with a button does: a
// drag, which can start an app's drag-and-drop. A look whose button is auto counts, since it may hold one.
func (a *action) holdsButton() bool {
	return (a.Kind == "path" || a.Kind == "look") && a.Button != "none"
}

// lookAuto is the button of a look that names none: the left one, unless the window's app has the pointer locked when
// the look goes out, which turns the view without a button. resolveLooks decides it for the looks whose answer the
// window's state before the batch gives, and the sender for the others, from act's answer to the sync before them.
const lookAuto = "auto"

// points returns the shot coordinates of the action, named for messages.
func (a *action) points() []namedPoint {
	switch a.Kind {
	case "click", "move", "scroll":
		return []namedPoint{{"", a.X, a.Y}}
	case "path":
		out := make([]namedPoint, len(a.Points))
		for i, p := range a.Points {
			out[i] = namedPoint{fmt.Sprintf("points[%d] ", i), p[0], p[1]}
		}
		return out
	}
	return nil
}

type namedPoint struct {
	Name string
	X, Y float64
}

var actionFields = map[string][]string{
	"click":  {"x", "y", "button", "count", "modifiers"},
	"move":   {"x", "y"},
	"path":   {"points", "curve", "button", "modifiers"},
	"look":   {"dx", "dy", "button"},
	"scroll": {"x", "y", "dx", "dy", "unit"},
	"type":   {"text"},
	"paste":  {"text"},
	"key":    {"keys", "repeat"},
	"hold":   {"keys", "ms"},
	"pause":  {"ms"},
}

// The click actions of Anthropic's computer use tool, which Claude models reach for: clicks with their button
// and count. The schema leaves them out, so they cost the model nothing.
var clickAliases = map[string]struct {
	button string
	count  int
}{
	"left_click":   {"left", 1},
	"double_click": {"left", 2},
	"triple_click": {"left", 3},
	"right_click":  {"right", 1},
	"middle_click": {"middle", 1},
}

// The names of a drag that models reach for, the action that path replaced, and that of Anthropic's computer use tool.
// act refuses them with how to send the same input as a path.
var dragNames = map[string]bool{"drag": true, "left_click_drag": true}

// dragRefused refuses a drag, which is a path of two points, saying how to send it.
func dragRefused(path, name string) *toolError {
	return &toolError{Code: "invalid_arguments", Message: fmt.Sprintf(`%s: %s is a path of two points: ["path",[from,to]]`, path, name), Hint: hintDragIsPath}
}

var actionRequired = map[string][]string{
	"click":  {"x", "y"},
	"move":   {"x", "y"},
	"path":   {"points"},
	"look":   {"dx", "dy"},
	"scroll": {"x", "y"},
	"type":   {"text"},
	"paste":  {"text"},
	"key":    {"keys"},
	"hold":   {"keys", "ms"},
	"pause":  {"ms"},
}

// holdKeyName is the hold action of Anthropic's computer use tool, which Claude models reach for: its text is the
// chord and its duration the seconds. The schema leaves it out, as it does the click aliases.
const holdKeyName = "hold_key"

// holdKeyFields turns the fields of a hold_key into those of a hold: text into keys and duration, in seconds, into ms.
// A field that is not the type it should be, or null, stays as it is, so that the checks of hold name it.
func holdKeyFields(fields map[string]json.RawMessage) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for name, raw := range fields {
		// Unmarshal takes a null for any type and leaves the value as it was.
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			out[name] = raw
			continue
		}
		switch name {
		case "action":
			out[name] = json.RawMessage(`"hold"`)
		case "text":
			var text string
			if _, given := fields["keys"]; !given && json.Unmarshal(raw, &text) == nil {
				out["keys"], _ = json.Marshal([]string{text})
				continue
			}
			out[name] = raw
		case "duration":
			var seconds float64
			if n := numberText(raw); n != nil {
				raw = n
			}
			if _, given := fields["ms"]; !given && json.Unmarshal(raw, &seconds) == nil && !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && math.Abs(seconds) < 1e6 {
				out["ms"] = json.RawMessage(strconv.Itoa(int(math.Round(seconds * 1000))))
				continue
			}
			out[name] = raw
		default:
			out[name] = raw
		}
	}
	return out
}

// Limits within those of hyprmasq-input, which gets every action on its command line.
const (
	// The longest pause that the longest deadline has time for, in whole seconds, with sendMargin to spare
	// (TestSuggestedDeadlinesFit). A shorter one is as long as the call's deadline leaves time for, which fitsDeadline
	// checks for the whole batch.
	maxPauseMs = 24000
	// A hold shares the ms of a pause, and its limit.
	maxHoldMs = maxPauseMs
	// The sender's MAX_REPEAT: 500 repeated plain keys take about half a second and fit the default deadline, and those of a
	// chord with modifiers 20 s, which fit the longest.
	maxRepeat  = 500
	maxNotches = 100
	// The sender's MAX_LOOK: the most that a look turns on an axis.
	maxLook = 100000
	// A chord of hyprmasq-input has at most nine keys, with names under 64 bytes and 256 bytes in all.
	maxChordKeys  = 9
	maxKeyName    = 63
	maxChordBytes = 255
	maxActions    = 1000
	// The text of a batch, well within Linux's 128 KiB limit for one argument.
	maxTextBytes = 65536
)

// parseActions checks the shape of every action. Errors name the field, for example actions[2].count.
func parseActions(raw []json.RawMessage) ([]action, error) {
	if len(raw) > maxActions {
		return nil, invalidf("actions has %d actions, at most %d", len(raw), maxActions)
	}
	actions := make([]action, 0, len(raw))
	text := 0
	for i, r := range raw {
		a, err := parseAction(r, fmt.Sprintf("actions[%d]", i))
		if err != nil {
			return nil, err
		}
		if text += len(a.Text); text > maxTextBytes {
			return nil, invalidf("actions[%d].text: the batch types and pastes more than %d bytes of text", i, maxTextBytes)
		}
		actions = append(actions, a)
	}
	return actions, nil
}

func parseAction(raw json.RawMessage, path string) (action, error) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || b[0] != '[' {
		return parseNamedAction(raw, path)
	}
	expanded, form, err := expandAction(b, path)
	if err != nil {
		return action{}, err
	}
	a, err := parseNamedAction(expanded, path)
	// The checks name the fields of the named form, which an array has no names for: say which item is which.
	var te *toolError
	if errors.As(err, &te) && te.Code == "invalid_arguments" {
		te.Message += "; the array is " + form
	}
	return a, err
}

func parseNamedAction(raw json.RawMessage, path string) (action, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return action{}, invalidf("%s must be an action array such as [10,20] or [\"type\",\"hello\"]", path)
	}
	var a action
	kindRaw, ok := fields["action"]
	if !ok {
		return a, invalidf("%s.action is missing; it is one of %s", path, actionNames)
	}
	var named string
	err := json.Unmarshal(kindRaw, &named)
	if err == nil && named == holdKeyName {
		fields, named = holdKeyFields(fields), "hold"
	}
	alias, isAlias := clickAliases[named]
	if dragNames[named] {
		return a, dragRefused(path, named)
	}
	if err != nil || actionFields[named] == nil && !isAlias {
		return a, invalidf("%s.action must be one of %s, not %s", path, actionNames, kindRaw)
	}
	a.Kind = named
	allowed := actionFields[a.Kind]
	if isAlias {
		// The alias names the button and count.
		a.Kind, allowed = "click", []string{"x", "y", "modifiers"}
	}
	for name := range fields {
		if name != "action" && !slices.Contains(allowed, name) {
			return a, invalidf("%s.%s is not a field of %s, which takes %s", path, name, named, strings.Join(allowed, ", "))
		}
	}
	if b, ok := fields["button"]; ok {
		name, err := buttonNumber(b, a.Kind, path)
		if err != nil {
			return a, err
		}
		if name != "" {
			fields["button"] = json.RawMessage(strconv.Quote(name))
		}
	}
	required := actionRequired[a.Kind]
	for _, name := range required {
		if _, ok := fields[name]; !ok {
			return a, invalidf("%s.%s is missing", path, name)
		}
	}

	field := func(name string, out any) error {
		r, ok := fields[name]
		if !ok {
			return nil
		}
		r = unquoteNumbers(r, reflect.TypeOf(out).Elem())
		if err := checkJSON(r, reflect.TypeOf(out), path+"."+name, slices.Contains(required, name)); err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(r))
		if err := dec.Decode(out); err != nil {
			return invalidf("%s.%s must be %s, not %s", path, name, jsonType(reflect.TypeOf(out)), r)
		}
		return nil
	}
	a.Button, a.Count, a.Repeat, a.Unit, a.Curve = "left", 1, 1, "notch", "line"
	if a.Kind == "look" {
		a.Button = lookAuto
	}
	var modifiers []string
	var points [][]float64
	errs := []error{
		field("x", &a.X), field("y", &a.Y), field("points", &points), field("curve", &a.Curve),
		field("button", &a.Button), field("count", &a.Count), field("modifiers", &modifiers),
		field("dx", &a.DX), field("dy", &a.DY), field("unit", &a.Unit), field("text", &a.Text),
		field("repeat", &a.Repeat), field("ms", &a.Ms),
	}
	for _, err := range errs {
		if err != nil {
			return a, err
		}
	}
	if isAlias {
		a.Button, a.Count = alias.button, alias.count
	}

	if a.Kind == "path" {
		if len(points) < 2 || len(points) > maxPathPoints {
			return a, invalidf("%s.points must have 2 to %d points [x, y] in shot pixels, not %d", path, maxPathPoints, len(points))
		}
		for i, p := range points {
			if len(p) != 2 {
				given, _ := json.Marshal(p)
				return a, invalidf("%s.points[%d] must be [x, y] in shot pixels, not %s", path, i, given)
			}
			a.Points = append(a.Points, [2]float64{p[0], p[1]})
		}
		if a.Curve != "line" && a.Curve != "spline" {
			return a, invalidf("%s.curve must be line or spline, not %q", path, a.Curve)
		}
	}
	switch a.Kind {
	case "click", "path":
		switch {
		case a.Kind == "path" && a.Button == "none":
		case a.Kind == "path" && a.Button != "left" && a.Button != "right" && a.Button != "middle":
			return a, invalidf("%s.button must be left, right, middle or none, not %q", path, a.Button)
		case a.Button != "left" && a.Button != "right" && a.Button != "middle":
			return a, invalidf("%s.button must be left, right or middle, not %q", path, a.Button)
		}
		if a.Count < 1 || a.Count > 3 {
			return a, invalidf("%s.count must be 1 to 3, not %d", path, a.Count)
		}
		mods, err := canonicalModifiers(modifiers, path+".modifiers")
		if err != nil {
			return a, err
		}
		a.Modifiers = mods
	case "look":
		if _, given := fields["button"]; given && a.Button != "left" && a.Button != "right" && a.Button != "middle" && a.Button != "none" {
			return a, invalidf("%s.button must be left, right, middle or none, not %q", path, a.Button)
		}
		if a.DX == 0 && a.DY == 0 {
			return a, invalidf("%s: dx and dy are both 0; positive dx turns right and positive dy down", path)
		}
		if math.Abs(a.DX) > maxLook || math.Abs(a.DY) > maxLook {
			return a, invalidf("%s: dx and dy are at most %d", path, maxLook)
		}
	case "scroll":
		if unitAliases[a.Unit] != "" {
			a.Unit = unitAliases[a.Unit]
		}
		switch a.Unit {
		case "notch":
			if a.DX != math.Trunc(a.DX) || a.DY != math.Trunc(a.DY) {
				return a, invalidf("%s: dx and dy count whole wheel notches with unit notch; use unit px for smooth scrolling", path)
			}
			if math.Abs(a.DX) > maxNotches || math.Abs(a.DY) > maxNotches {
				return a, invalidf("%s: dx and dy are at most %d wheel notches", path, maxNotches)
			}
		case "px":
		case "page":
			if a.DX != 0 || math.Abs(a.DY) != 1 {
				return a, invalidf("%s: unit page takes dy 1 or -1 and no dx", path)
			}
		default:
			return a, invalidf("%s.unit must be notch, px or page, not %q", path, a.Unit)
		}
		if a.DX == 0 && a.DY == 0 {
			return a, invalidf("%s: dx and dy are both 0; positive dy scrolls down", path)
		}
	case "type", "paste":
		if a.Text == "" {
			return a, invalidf("%s.text is empty", path)
		}
		if !utf8.ValidString(a.Text) {
			return a, invalidf("%s.text is not valid UTF-8", path)
		}
		if strings.ContainsRune(a.Text, 0) {
			return a, invalidf("%s.text contains a NUL character, which cannot be %s", path, map[string]string{"type": "typed", "paste": "pasted"}[a.Kind])
		}
	case "key", "hold":
		var keys []string
		if err := field("keys", &keys); err != nil || len(keys) == 0 {
			// An error about an element of the array names that element.
			if raw := bytes.TrimSpace(fields["keys"]); err != nil && len(raw) > 0 && raw[0] == '[' {
				return a, err
			}
			return a, invalidf("%s.keys must be a non-empty array of key names, such as [\"ctrl\",\"l\"] or [\"enter\"]", path)
		}
		chord, err := canonicalChord(keys, path+".keys")
		if err != nil {
			return a, err
		}
		a.Keys = chord
		if a.Repeat < 1 || a.Repeat > maxRepeat {
			return a, invalidf("%s.repeat must be 1 to %d, not %d", path, maxRepeat, a.Repeat)
		}
		if a.Kind == "hold" && (a.Ms < 0 || a.Ms > maxHoldMs) {
			return a, invalidf("%s.ms must be 0 to %d, the longest that one call has time for, not %d", path, maxHoldMs, a.Ms)
		}
	case "pause":
		if a.Ms < 0 || a.Ms > maxPauseMs {
			return a, invalidf("%s.ms must be 0 to %d, the longest that one call has time for, not %d", path, maxPauseMs, a.Ms)
		}
	}
	return a, nil
}

// actionKinds are the actions in the order that messages list them, and actionNames that list.
var actionKinds = []string{"click", "move", "path", "look", "scroll", "type", "paste", "key", "hold", "pause"}

var actionNames = strings.Join(actionKinds, ", ")

// compactForms are the array forms of the actions, the names of their items in order after the action name.
var compactForms = map[string][]string{
	"click":  {"x", "y", "button", "count", "modifiers"},
	"move":   {"x", "y"},
	"path":   {"points", "curve", "button", "modifiers"},
	"look":   {"dx", "dy", "button"},
	"scroll": {"x", "y", "dy", "unit", "dx"},
	"type":   {"text"},
	"paste":  {"text"},
	"key":    {"keys", "repeat"},
	"hold":   {"keys", "ms"},
	"pause":  {"ms"},
}

// compactOptional are the items an array may leave out at its end.
var compactOptional = map[string]bool{"button": true, "count": true, "modifiers": true, "curve": true, "unit": true, "dx": true, "repeat": true}

// pointForm is the form of a click without its name, which starts with x, as no action name is a number.
const pointForm = "[x,y,button?,count?,modifiers?], such as [10,20] for a left click or [10,20,\"left\",2] for a double click"

// compactForm spells kind's array form, such as [move,x,y].
func compactForm(kind string) string {
	items := []string{kind}
	for _, name := range compactForms[kind] {
		// A look's dx is no option, as a scroll's is.
		if compactOptional[name] && !slices.Contains(actionRequired[kind], name) {
			name += "?"
		}
		items = append(items, name)
	}
	return "[" + strings.Join(items, ",") + "]"
}

// allCompactForms lists every array form, for an action whose name is missing or unknown.
func allCompactForms() string {
	forms := []string{"[x,y,button?,count?,modifiers?]"}
	for _, kind := range actionKinds {
		forms = append(forms, compactForm(kind))
	}
	return strings.Join(forms, ", ")
}

// Arrays are a shorter spelling of named actions. Expanding them first keeps
// validation, coordinate checks and input delivery identical for both forms.
// expandAction also returns the array's form, for the errors of the later checks.
func expandAction(raw json.RawMessage, path string) (json.RawMessage, string, error) {
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil || len(parts) == 0 {
		return nil, "", invalidf("%s is an empty action; an action is one of %s", path, allCompactForms())
	}
	// An array that starts with a number is a click: [x,y] a left click, and [x,y,button,count,modifiers] any other.
	// It goes through the ordinary click parser, so bounds, required numbers and stale checks are shared.
	var x *float64
	if json.Unmarshal(parts[0], &x) == nil && x != nil || numberText(parts[0]) != nil {
		if len(parts) < 2 || len(parts) > 5 {
			return nil, "", invalidf("%s has %d items: a click is %s", path, len(parts), pointForm)
		}
		object := map[string]json.RawMessage{"action": json.RawMessage(`"click"`)}
		for i, p := range parts {
			object[compactForms["click"][i]] = p
		}
		out, err := json.Marshal(object)
		return out, pointForm, err
	}
	var kind string
	if err := json.Unmarshal(parts[0], &kind); err != nil {
		return nil, "", invalidf("%s[0] must be an action name or a click's x, not %s; an action is one of %s", path, parts[0], allCompactForms())
	}
	if dragNames[kind] {
		return nil, "", dragRefused(path, kind)
	}
	fields := compactForms[kind]
	if fields == nil {
		return nil, "", invalidf("%s[0] is no action: %q; an action is one of %s", path, kind, allCompactForms())
	}
	if len(parts) > len(fields)+1 {
		return nil, "", invalidf("%s has %d items, too many for %s", path, len(parts), compactForm(kind))
	}
	object := map[string]json.RawMessage{"action": parts[0]}
	for i, p := range parts[1:] {
		if (kind == "key" || kind == "hold") && i == 0 && len(bytes.TrimSpace(p)) > 0 && bytes.TrimSpace(p)[0] == '"' {
			p = append(append(json.RawMessage{'['}, p...), ']')
		}
		object[fields[i]] = p
	}
	out, err := json.Marshal(object)
	return out, compactForm(kind), err
}

// numberText returns the number that a string spells, such as "412" or "-1.5", or nil for any other value. Some
// models send the numbers of an array whose items the schema leaves untyped as strings, as MiniMax M4 does through
// OpenRouter, so act takes a number given as a string wherever it takes a number.
func numberText(raw json.RawMessage) json.RawMessage {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	s = strings.TrimSpace(s)
	if s == "" || s[0] != '-' && (s[0] < '0' || s[0] > '9') || !json.Valid([]byte(s)) {
		return nil
	}
	return json.RawMessage(s)
}

// unquoteNumbers turns the strings that spell numbers into those numbers where t, or the elements of t's arrays, are
// numbers, and leaves the rest of raw as it is.
func unquoteNumbers(raw json.RawMessage, t reflect.Type) json.RawMessage {
	switch {
	case isNumber(t):
		if n := numberText(raw); n != nil {
			return n
		}
	case t.Kind() == reflect.Slice:
		var elements []json.RawMessage
		if json.Unmarshal(raw, &elements) != nil {
			return raw
		}
		changed := false
		for i, element := range elements {
			if n := unquoteNumbers(element, t.Elem()); !bytes.Equal(n, element) {
				elements[i], changed = n, true
			}
		}
		if out, err := json.Marshal(elements); changed && err == nil {
			return out
		}
	}
	return raw
}

// buttonNames are the X11 numbers of the buttons, which models write for them, taken as their names without a word,
// as the scroll units' aliases are.
var buttonNames = map[float64]string{1: "left", 2: "middle", 3: "right"}

// buttonNumber returns the name of a button given as its X11 number, or "" for a button given otherwise.
func buttonNumber(raw json.RawMessage, kind, path string) (string, error) {
	if n := numberText(raw); n != nil {
		raw = n
	}
	var n float64
	if t := bytes.TrimSpace(raw); len(t) == 0 || (t[0] != '-' && (t[0] < '0' || t[0] > '9')) || json.Unmarshal(t, &n) != nil {
		return "", nil
	}
	if name := buttonNames[n]; name != "" {
		return name, nil
	}
	names := "left, right or middle"
	if kind == "path" || kind == "look" {
		names = "left, right, middle or none"
	}
	return "", invalidf("%s.button must be %s, not %s", path, names, bytes.TrimSpace(raw))
}

// unitAliases are scroll units that models write for px and notch, taken as them without a word, as a key's names are.
var unitAliases = map[string]string{"pixels": "px", "pixel": "px", "notches": "notch", "wheel": "notch", "step": "notch", "steps": "notch",
	"click": "notch", "clicks": "notch", "tick": "notch", "ticks": "notch"}

var keyAliases = map[string]string{
	"ctrl": "ctrl", "control": "ctrl",
	"alt":   "alt",
	"shift": "shift",
	"super": "super", "meta": "super", "win": "super", "cmd": "super",
	"enter": "enter", "return": "enter",
	"esc": "esc", "escape": "esc",
	"backspace": "backspace",
	"delete":    "delete", "del": "delete",
	"tab": "tab", "space": "space",
	"up": "up", "down": "down", "left": "left", "right": "right",
	"home": "home", "end": "end", "pageup": "pageup", "pagedown": "pagedown",
	"plus": "plus",
}

var modifierNames = []string{"ctrl", "alt", "shift", "super"}

// The keysyms of keys that set, latch or lock modifiers or the layout group, in lower case, since key names ignore case.
var modifierKeysyms = map[string]bool{
	"shift_l": true, "shift_r": true, "control_l": true, "control_r": true, "caps_lock": true, "shift_lock": true,
	"meta_l": true, "meta_r": true, "alt_l": true, "alt_r": true, "super_l": true, "super_r": true, "hyper_l": true, "hyper_r": true,
	"num_lock": true, "mode_switch": true, "script_switch": true, "iso_lock": true,
	"iso_level2_latch": true, "iso_level3_shift": true, "iso_level3_latch": true, "iso_level3_lock": true,
	"iso_level5_shift": true, "iso_level5_latch": true, "iso_level5_lock": true,
	"iso_group_shift": true, "iso_group_latch": true, "iso_group_lock": true,
	"iso_next_group": true, "iso_next_group_lock": true, "iso_prev_group": true, "iso_prev_group_lock": true,
	"iso_first_group": true, "iso_first_group_lock": true, "iso_last_group": true, "iso_last_group_lock": true,
}

// heldKey returns the first key of a chord that stays pressed while a later key goes down and is not a modifier, or
// "". Without the hold capability, the plugin may release such a key between input frames, when the user's own input
// takes the keyboard back: it keeps only the modifier state, which it sends again with every frame.
func heldKey(chord []string) string {
	for _, key := range chord[:max(0, len(chord)-1)] {
		if !slices.Contains(modifierNames, key) && !modifierKeysyms[strings.ToLower(key)] {
			return key
		}
	}
	return ""
}

// canonicalKey returns the canonical name of a key. Names that are neither aliases, function keys nor single
// characters are passed on as XKB keysym names, which hyprmasq-input checks before it sends anything.
func canonicalKey(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, " \t\n\x00") {
		return "", false
	}
	lower := strings.ToLower(name)
	if alias, ok := keyAliases[lower]; ok {
		return alias, true
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(lower, "f")); err == nil && strings.HasPrefix(lower, "f") && n >= 1 && n <= 24 {
		return "f" + strconv.Itoa(n), true
	}
	return name, true
}

func splitKeys(elements []string) []string {
	var keys []string
	for _, element := range elements {
		// The plus key itself is "plus", but a lone "+" can only mean it.
		if element == "+" {
			keys = append(keys, "plus")
			continue
		}
		keys = append(keys, strings.Split(element, "+")...)
	}
	return keys
}

func canonicalChord(elements []string, path string) ([]string, error) {
	var chord []string
	for _, key := range splitKeys(elements) {
		name, ok := canonicalKey(key)
		if !ok {
			return nil, invalidf("%s has an empty or malformed key name in %q; the plus key itself is \"plus\"", path, strings.Join(elements, ","))
		}
		if len(name) > maxKeyName {
			return nil, invalidf("%s: the key name %q is longer than %d bytes", path, name, maxKeyName)
		}
		chord = append(chord, name)
	}
	if len(chord) > maxChordKeys || len(strings.Join(chord, "+")) > maxChordBytes {
		return nil, invalidf("%s: a chord has at most %d keys", path, maxChordKeys)
	}
	return chord, nil
}

func canonicalModifiers(elements []string, path string) ([]string, error) {
	var mods []string
	for _, key := range splitKeys(elements) {
		name, _ := canonicalKey(key)
		if !slices.Contains(modifierNames, name) {
			return nil, invalidf("%s: %q is not a modifier; modifiers are ctrl, alt, shift and super", path, key)
		}
		if !slices.Contains(mods, name) {
			mods = append(mods, name)
		}
	}
	return mods, nil
}

// inputStep is one hyprmasq-input action and the batch action it belongs to.
type inputStep struct {
	Batch int
	Argv  []string
	// For the sync before a paste's Shift+Insert, the text that act makes the agent clipboard there, and for the sync
	// after it, true: act waits there until the app has read the text.
	PasteText *string
	PasteRead bool
	// For the sync after a click whose keys keysSooner let go once the window has answered: the milliseconds that they
	// wait after all when the app turns out to need them.
	settleMs int
	// For the sync between the motion and the press of a click, see checkPresses.
	checksPress bool
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}

func joinModifiers(mods []string) string {
	if len(mods) == 0 {
		return "-"
	}
	return strings.Join(mods, "+")
}

// translate turns one action into hyprmasq-input actions. toLogical maps shot pixels to window-local logical pixels.
func translate(index int, a action, toLogical func(x, y float64) (float64, float64)) []inputStep {
	step := func(argv ...string) inputStep { return inputStep{Batch: index, Argv: argv} }
	point := func(x, y float64) []string {
		lx, ly := toLogical(x, y)
		return []string{formatNumber(lx), formatNumber(ly)}
	}
	switch a.Kind {
	case "click":
		return []inputStep{
			step(append([]string{"move"}, point(a.X, a.Y)...)...),
			step("click", a.Button, strconv.Itoa(a.Count), joinModifiers(a.Modifiers)),
		}
	case "move":
		return []inputStep{step(append([]string{"move"}, point(a.X, a.Y)...)...)}
	case "path":
		points := pathInput(a, toLogical)
		argv := []string{"path", strconv.Itoa(len(points))}
		for _, p := range points {
			argv = append(argv, formatNumber(p[0]), formatNumber(p[1]))
		}
		return []inputStep{step(append(argv, a.Button, joinModifiers(a.Modifiers))...)}
	case "look":
		turn := step("look", formatNumber(a.DX), formatNumber(a.DY), a.Button)
		if a.Button == "none" {
			return []inputStep{turn}
		}
		// The button goes down at the window's centre. An app that has the pointer locked gets no motion to a point,
		// and the button where the pointer is locked.
		return []inputStep{step("move", formatNumber(a.CX), formatNumber(a.CY)), turn}
	case "scroll":
		verb := "wheel"
		if a.Unit == "px" {
			verb = "scroll"
		}
		return []inputStep{
			step(append([]string{"move"}, point(a.X, a.Y)...)...),
			step(verb, formatNumber(a.DX), formatNumber(a.DY)),
		}
	case "key":
		return []inputStep{step("keys", strings.Join(a.Keys, "+"), strconv.Itoa(a.Repeat))}
	case "hold":
		return []inputStep{step("hold", strings.Join(a.Keys, "+"), strconv.Itoa(a.Ms))}
	case "type":
		return []inputStep{step("text", a.Text)}
	case "paste":
		sync := []string{"sync", "0", strconv.Itoa(pasteSyncMaxMs)}
		return []inputStep{{Batch: index, Argv: sync, PasteText: &a.Text}, step("keys", pasteKeys, "1"), {Batch: index, Argv: sync, PasteRead: true}}
	case "pause":
		return []inputStep{step("sleep", strconv.Itoa(a.Ms))}
	}
	return nil
}

// describe names an action for messages, such as "action 2 (click)". Indexes in messages start at 0, as in
// failed_index.
func describe(index int, a action) string {
	if a.NextPage {
		return "next_page"
	}
	if a.TypedPaste {
		return fmt.Sprintf("actions[%d] (paste, typed)", index)
	}
	return fmt.Sprintf("actions[%d] (%s)", index, a.Kind)
}
