package server

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// A paste action puts its text on the agent clipboard, which the plugin holds and which pastes only in windows that
// emulated input reaches, and presses Shift+Insert, which GTK, Qt, Chromium, Electron, Firefox and LibreOffice paste the
// clipboard on. It sets neither the user's clipboard nor the agent's primary selection: GTK drops a text selection whose
// source gets a cancel, so a primary selection of the paste's own would undo the selection that the paste replaces.

const (
	// pasteKeys is the chord that pastes the clipboard.
	pasteKeys = "shift+Insert"
	// pasteChunkBytes is the most text of one clipboard set, which goes to the plugin in hex, within hypr.MaxRequest. A
	// longer paste pastes chunk by chunk.
	pasteChunkBytes = 16000
	// pasteSyncMaxMs is the sender's longest wait at a paste's syncs: a sync that runs out goes on without an answer,
	// so these wait until act answers, or stops the sender when setting the text failed.
	pasteSyncMaxMs = 3600000
	// How long a paste waits for the plugin to set the text, and for the app to read it after Shift+Insert.
	pasteSetTimeout  = 2 * time.Second
	pasteReadTimeout = 3 * time.Second
	pasteReadPoll    = 20 * time.Millisecond
)

// pasteChunks splits a paste's text into chunks of at most pasteChunkBytes, at character boundaries.
func pasteChunks(text string) []string {
	var chunks []string
	for len(text) > pasteChunkBytes {
		cut := pasteChunkBytes
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		chunks, text = append(chunks, text[:cut]), text[cut:]
	}
	return append(chunks, text)
}

// X11 apps paste the X CLIPBOARD, which the plugin lends the agent's text for the window's app alone. It cannot while that
// is a copy that the user made in an X11 app, which a paste would end: the window then lacks the paste capability.

// noPaste says why a window lacks the paste capability, as a clause of a message.
const noPaste = "this X11 window takes no paste now, as while the user's clipboard is a copy in an X11 app, which the paste would end"

// typePastes turns the pastes of a batch for a window that lacks the paste capability into typing, which puts the same
// text into the app. Not those with control characters, whose keys may send a message, leave the field or
// delete text half-way: checkPaste refuses them.
func typePastes(batch []action) {
	for i := range batch {
		if a := &batch[i]; a.Kind == "paste" && !typesKeys(a.Text) {
			a.Kind, a.TypedPaste = "type", true
		}
	}
}

// typesKeys tells whether typing the text presses keys that insert no text, which the sender does for control characters:
// Enter for a line break, and Tab, BackSpace, Escape and Delete for theirs.
func typesKeys(text string) bool {
	return strings.ContainsFunc(text, unicode.IsControl)
}

// typedPasteNote names the paste actions that typePastes made typing, also where nothing was sent.
func typedPasteNote(batch []action) string {
	var typed []int
	for i, a := range batch {
		if a.TypedPaste {
			typed = append(typed, i)
		}
	}
	if len(typed) == 0 {
		return ""
	}
	return fmt.Sprintf("act types the text of the paste at actions %v key by key, since %s.", typed, noPaste)
}

// checkPaste refuses a paste into a window that lacks the paste capability. One that typePastes would have made typing
// is left only when the window lost the capability since.
func checkPaste(batch []action, st hypr.State) error {
	for i, a := range batch {
		if a.Kind == "paste" && !st.Pastes() {
			if !typesKeys(a.Text) {
				return &toolError{Code: "unsupported", Message: fmt.Sprintf("%s: %s", describe(i, a), noPaste),
					Hint: "The user copied while the call waited. Retry, and act types the text instead."}
			}
			return &toolError{Code: "unsupported",
				Message: fmt.Sprintf("%s: %s, and typing its line breaks, tabs or other control characters would press keys such as Enter and Tab", describe(i, a), noPaste),
				Hint:    `Where the line breaks and tabs may press Enter and Tab, as in a text editor, send the text with ["type",text]. Where Enter submits, type the lines apart, with the app's key for a new line between them, such as ["key","shift+enter"].`}
		}
	}
	return nil
}

// setPaste makes the text of a part of the paste action at index the agent clipboard, before its Shift+Insert, and
// returns the text's serial. When that fails after earlier parts of the paste went in, the error says so, as pasting
// the whole text again would insert them twice.
func (s *Server) setPaste(ctx context.Context, r *actRequest, xwayland bool, index int, step inputStep) (uint64, error) {
	setCtx, cancel := context.WithTimeout(ctx, pasteSetTimeout)
	defer cancel()
	x11Window := ""
	if xwayland {
		x11Window = r.window
	}
	serial, err := s.hypr.SetClipboard(setCtx, *step.PasteText, x11Window)
	if err == nil {
		return serial, nil
	}
	// The plugin's reasons, such as a hook that another plugin holds, keep their codes.
	code, hint := "internal", ""
	switch te := asToolError(err); te.Code {
	case "window_gone":
		return 0, te
	case "unsupported":
		code = te.Code
	case "hook_held":
		code, hint = te.Code, hintHookHeld
	}
	if step.PastePart == 0 {
		return 0, &toolError{Code: code, Message: fmt.Sprintf("%s: setting the agent clipboard failed, so nothing was pasted: %v", describe(index, r.batch[index]), err),
			Hint: joinHints(hint, `Type the text with ["type",text] instead, or retry.`)}
	}
	return 0, &toolError{Code: code,
		Message: fmt.Sprintf("%s: setting the agent clipboard for part %d of %d of the text failed, so only the parts before it were pasted: %v",
			describe(index, r.batch[index]), step.PastePart+1, step.PasteParts, err),
		Hint: joinHints(hint, "Look at the window before you paste again: pasting the whole text again would insert its first parts twice. Paste or type only what is missing.")}
}

// pasteRead waits until the pastes of the text of serial have ended, so that what comes after the Shift+Insert, another
// part or other input, comes after the text. It reports whether one of them got all of the text: not when no paste
// asked for it in time, as when the app does not paste on Shift+Insert or no text field had the focus, nor when the
// app closed its pipe early.
func (s *Server) pasteRead(ctx context.Context, serial uint64) bool {
	until := time.Now().Add(pasteReadTimeout)
	for {
		c, err := s.hypr.Clipboard(ctx)
		if err != nil || c.Serial != serial || !c.Held {
			return false
		}
		if c.Asked > 0 && c.Ended == c.Asked {
			return c.Complete > 0
		}
		if time.Now().After(until) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(pasteReadPoll):
		}
	}
}

// unreadPasteHint names the paste actions whose text no app read.
func unreadPasteHint(unread []int) string {
	if len(unread) == 0 {
		return ""
	}
	return fmt.Sprintf("No app read all of the text of the paste at actions %v within %v of its Shift+Insert: the focused widget may not take text, the app may not paste on Shift+Insert, as terminals paste the primary selection there, or a copy in another window replaced the agent clipboard first. Look at the shot; type the text with [\"type\",text] where paste does not work.", unread, pasteReadTimeout)
}
