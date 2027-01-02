package server

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// gameKeyMs is how long a key that act presses stays down in a game, and how long it stays up before its next press. Many
// games read which keys are down once a frame, so a press and its release that both come between two frames do nothing
// there, and the 5 ms that other apps get are less than a frame. 50 ms are longer than one at more than 20 frames a
// second, and as long as a click holds its button.
const gameKeyMs = 50

// maxKeyMs is the largest key_ms, MAX_KEY_MS in tools/hyprmasq-input.c. An action that holds a key for longer is hold.
const maxKeyMs = 80

// keyPace is how long each press of the key actions and of text holds its key, and how long it waits before the next, in
// milliseconds. 0 leaves the sender's usual pace.
type keyPace struct {
	keys, text int
	// The agent set it with key_ms.
	given bool
}

// isGame tells whether the window is one of a game. Steam names the game to every program it starts for it, and umu,
// with which other launchers start Proton, does so too. Proton's windows on Wayland have a tag of their own, and Hyprland
// has the content type from the app or from a rule of the user's.
func (s *Server) isGame(w *hypr.Window) bool {
	if w == nil {
		return false
	}
	if w.ContentType == "game" || w.XDGTag == "proton-game" {
		return true
	}
	if w.PID <= 0 {
		return false
	}
	environ, err := s.cfg.Environ(w.PID)
	return err == nil && environValue(environ, "SteamAppId") != ""
}

// paceOf is the pace of the keys that the call sends to its window: the one that key_ms sets there, or
// that of a game for the window of one, and for one whose app has had a pointer lock in this session, as a game has to
// turn its view, also while it shows a menu without one. Text keeps its usual pace in a game: it goes into a
// field, which takes every key as it comes. Without a key_ms of its own, the call gets the one that rememberKeyMs kept.
func (s *Server) paceOf(r *actRequest, st hypr.State) keyPace {
	key := st.Address + "/" + st.StableID
	s.mu.Lock()
	ms := s.keyMs[key]
	if r.keyMs != nil {
		ms = *r.keyMs
	}
	// The plugin counts a lock only once it has had pointer input or a lease to grant it for, so it misses one that the
	// first key ends.
	if st.PointerLocked() {
		if s.lockSeen == nil {
			s.lockSeen = map[string]bool{}
		}
		s.lockSeen[key] = true
	}
	locked := s.lockSeen[key] || st.PointerLocks() > 0
	s.mu.Unlock()
	switch {
	case ms > 0:
		return keyPace{keys: ms, text: ms, given: true}
	case locked || r.game:
		return keyPace{keys: gameKeyMs}
	}
	return keyPace{}
}

// rememberKeyMs keeps the call's key_ms, unless it is nil, for the calls after it on the window in this session. A call whose
// input was refused leaves the one before.
func (s *Server) rememberKeyMs(r *actRequest, st hypr.State) {
	if r.keyMs == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keyMs == nil {
		s.keyMs = map[string]int{}
	}
	s.keyMs[st.Address+"/"+st.StableID] = *r.keyMs
}

// pacedSteps is the steps of the batch with the pace of the call's keys. The keys of a paste keep theirs.
func pacedSteps(steps []inputStep, batch []action, pace keyPace) []inputStep {
	steps = slices.Clone(steps)
	for i, step := range steps {
		ms := 0
		switch {
		case step.Argv[0] == "keys" && batch[step.Batch].Kind == "key":
			ms = pace.keys
		case step.Argv[0] == "text":
			ms = pace.text
		}
		if ms > 0 {
			steps[i].Argv = append(slices.Clone(step.Argv), strconv.Itoa(ms))
		}
	}
	return steps
}

// paceHint follows the hint of a batch that the deadline does not fit when its keys go at another pace than the usual one,
// or "".
func paceHint(batch []action, pace keyPace) string {
	slow := slices.ContainsFunc(batch, func(a action) bool { return a.Kind == "key" && pace.keys > 0 || a.Kind == "type" && pace.text > 0 })
	switch {
	case !slow:
		return ""
	case pace.given:
		return fmt.Sprintf("Since key_ms is %d, each key is held for %[1]d ms here, and the next one comes %[1]d ms later.", pace.keys)
	}
	return fmt.Sprintf("Each press of key is held for %d ms here, and a repeat comes %[1]d ms later, as games need it. A smaller key_ms makes them faster.", pace.keys)
}

// missedKeyHint tells an agent once for a window that redraws all the time, as a game does that isGame did not tell, why a
// key may have done nothing there, or "". sent is the actions that were delivered.
func (s *Server) missedKeyHint(r *actRequest, sent []action, st hypr.State) string {
	if r.pace.keys > 0 || !slices.ContainsFunc(sent, func(a action) bool { return a.Kind == "key" }) {
		return ""
	}
	s.drawingMu.Lock()
	known, drawing := s.drawing[r.window]
	s.drawingMu.Unlock()
	if !drawing || known.stableID != st.StableID {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := r.window + "/" + st.StableID
	if s.keysTold[key] {
		return ""
	}
	if s.keysTold == nil {
		s.keysTold = map[string]bool{}
	}
	s.keysTold[key] = true
	return hintMissedKey
}

const hintMissedKey = "The window redraws all the time, as a game does. If a key did nothing, the app may read its keys once a frame and miss a short press: key_ms 50 holds each long enough."
