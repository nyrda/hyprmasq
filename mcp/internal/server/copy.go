package server

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// maxCopiedBytes is the most of a copy's text that a result returns.
const maxCopiedBytes = 16384

// copiedOut is what the agent clipboard holds after a copy that the window's app made: an app's copy through emulated
// input goes to the agent clipboard, never the user's, and act returns its text, which the agent could not read
// otherwise. See "Clipboard and selections" in docs/automation.md.
type copiedOut struct {
	// The text, at most maxCopiedBytes of it, absent when the copy offers no text.
	Text *string `json:"text,omitempty"`
	// The bytes of Text.
	Bytes int `json:"bytes"`
	// Present only when true: the copy is longer than Text.
	Truncated bool `json:"truncated,omitempty"`
	// Present only when true: the app did not write all of its text within a second, so Text may lack its end.
	Incomplete bool `json:"incomplete,omitempty"`
	// For a copy without text, the types it offers, such as image/png.
	Types []string `json:"types,omitempty"`
}

// text is the summary's line about the copy.
func (c *copiedOut) text() string {
	switch {
	case c.Text == nil && len(c.Types) == 0:
		return "copied to the agent clipboard, no text"
	case c.Text == nil:
		return "copied to the agent clipboard, no text but " + strings.Join(c.Types, ", ")
	case c.Truncated:
		return fmt.Sprintf("copied to the agent clipboard, its first %d bytes: %s", c.Bytes, strconv.Quote(*c.Text))
	case c.Incomplete:
		return fmt.Sprintf("copied to the agent clipboard, %d bytes the app gave within a second: %s", c.Bytes, strconv.Quote(*c.Text))
	}
	return fmt.Sprintf("copied to the agent clipboard, %d bytes: %s", c.Bytes, strconv.Quote(*c.Text))
}

// copiedHint tells where the copy is, since an agent looks for it on the user's clipboard otherwise.
func copiedHint(c *copiedOut) string {
	switch {
	case c == nil:
		return ""
	case c.Text == nil:
		return "The copy is on the agent clipboard, not the user's, and has no text: paste or ctrl+v in a window you drive pastes it. wl-paste does not see it."
	}
	return "The copy is on the agent clipboard, not the user's: the summary has its text, and paste or ctrl+v in a window you drive pastes it. wl-paste does not see it."
}

// copyBaseline is the serial of the agent's last copy that this act does not report: the one when the session's last
// act on the window ended, so that a copy that its app made after that act had returned comes with this result, or
// else the one now. A serial below the last act's is of a plugin that was loaded again since, whose serials start
// anew. It is not known when the plugin does not answer.
func (s *Server) copyBaseline(ctx context.Context, window, stableID string) (uint64, bool) {
	key := window + "/" + stableID
	c, err := s.hypr.Clipboard(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	seen, ok := s.copySeen[key]
	switch {
	case err != nil:
		return seen, ok
	case ok && c.Copy.Serial >= seen:
		return seen, true
	}
	s.copySeen[key] = c.Copy.Serial
	return c.Copy.Serial, true
}

// copyReadTimeout is how long act waits for the text of a copy: the second that the plugin gives the copy's app, and
// its reply. It may take act past its deadline, as a capture may, when the app is slow to write.
const copyReadTimeout = 1500 * time.Millisecond

// copied reads the text of a copy that the window's app made the agent clipboard since the act's baseline, or returns
// nil without one. The agent clipboard is one for all windows and agents, so only a copy of the window's own app
// counts, and another window of that app may have made it. A copy that it could not read in time comes with the next
// act on the window.
func (s *Server) copied(ctx context.Context, r *actRequest, stableID string) *copiedOut {
	if !r.copyKnown {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, copyReadTimeout)
	defer cancel()
	key := r.window + "/" + stableID
	s.sawCopy(key, r.copyBase)
	c, err := s.hypr.Clipboard(ctx)
	if err != nil {
		return nil
	}
	latest := c.Copy
	if latest.Serial <= r.copyBase || !latest.Held || r.pid == 0 || latest.PID != r.pid {
		s.sawCopy(key, latest.Serial)
		return nil
	}
	t, err := s.hypr.ReadCopy(ctx, latest.Serial, maxCopiedBytes)
	var he *hypr.Error
	switch {
	case errors.As(err, &he) && he.Code == "unsupported":
		s.sawCopy(key, latest.Serial)
		return &copiedOut{Types: latest.Types}
	case errors.As(err, &he) && he.Code == "invalid_arguments":
		// The user's input or another copy ended it meanwhile.
		s.sawCopy(key, latest.Serial)
		return nil
	case err != nil:
		// The plugin did not answer in time, so the next act on the window tries again.
		return nil
	}
	// The user's input may have ended the copy while its app wrote, which may then have stopped early.
	after, err := s.hypr.Clipboard(ctx)
	if err != nil {
		return nil
	}
	s.sawCopy(key, latest.Serial)
	if after.Copy.Serial != latest.Serial || !after.Copy.Held {
		return nil
	}
	text := t.Text
	if t.Truncated {
		// A cut may split the last character, which starts within its last few bytes.
		for cut := len(text) - 1; cut >= 0 && len(text)-cut < utf8.UTFMax; cut-- {
			if utf8.RuneStart(text[cut]) {
				if !utf8.FullRuneInString(text[cut:]) {
					text = text[:cut]
				}
				break
			}
		}
	}
	text = strings.ToValidUTF8(text, "\uFFFD")
	truncated := t.Truncated
	// A replacement character is longer than the byte it replaces.
	if len(text) > maxCopiedBytes {
		cut := maxCopiedBytes
		for !utf8.RuneStart(text[cut]) {
			cut--
		}
		text, truncated = text[:cut], true
	}
	return &copiedOut{Text: &text, Bytes: len(text), Truncated: truncated, Incomplete: !t.Complete && !truncated}
}

// sawCopy records that the window's acts have dealt with the agent's copies up to that serial.
func (s *Server) sawCopy(key string, serial uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seen, ok := s.copySeen[key]; !ok || serial > seen {
		s.copySeen[key] = serial
	}
}
