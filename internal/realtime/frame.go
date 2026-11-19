package realtime

import (
	"bytes"
	"encoding/json"
	"strconv"

	"baseball-sim/internal/engine/events"
)

// SSE event names (§11.3).
const (
	EventSnapshot  = "snapshot"
	EventPlay      = "play"
	EventGameStart = "game_start"
	EventGameEnd   = "game_end"
	EventSlot      = "slot"
)

// EncodeFrame builds one SSE message:
//
//	id: <seq>        (only when id is not nil)
//	event: <name>
//	data: <data>
//	<blank line>
//
// JSON from encoding/json is one line; any newline that does slip into
// data is split over several data: lines, which SSE joins back with "\n".
func EncodeFrame(event string, id *int64, data []byte) []byte {
	var b bytes.Buffer
	b.Grow(len(data) + len(event) + 32)
	if id != nil {
		b.WriteString("id: ")
		b.WriteString(strconv.FormatInt(*id, 10))
		b.WriteByte('\n')
	}
	b.WriteString("event: ")
	b.WriteString(event)
	b.WriteByte('\n')
	for _, line := range bytes.Split(data, []byte("\n")) {
		b.WriteString("data: ")
		b.Write(bytes.TrimSuffix(line, []byte("\r")))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	return b.Bytes()
}

// eventName is the SSE event name for an envelope: game_start and
// game_end have their own, everything else is a play.
func eventName(t events.Type) string {
	switch t {
	case events.TypeGameStart:
		return EventGameStart
	case events.TypeGameEnd:
		return EventGameEnd
	}
	return EventPlay
}

// EncodeGameFrame is the game stream's frame for an envelope: id = seq,
// the envelope's event name, and the envelope as JSON. The hub builds its
// live frames the same way, so an envelope read back from the store makes
// the same bytes as the one published live (E5.4).
func EncodeGameFrame(env events.Envelope) ([]byte, error) {
	data, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	return gameFrame(env, data), nil
}

func gameFrame(env events.Envelope, data []byte) []byte {
	seq := env.Seq
	return EncodeFrame(eventName(env.Type), &seq, data)
}

// GameSnapshot is the data of the game stream's snapshot frame: the
// current state (null before the first event), the latest envelopes, and
// the status (live or final from the hub; scheduled, live, final, failed
// or aborted when built from the store).
type GameSnapshot struct {
	State  *events.StateSnapshot `json:"state"`
	Events []json.RawMessage     `json:"events"`
	Status string                `json:"status"`
}
