package events_test

import (
	"encoding/json"
	"testing"

	"baseball-sim/internal/engine/events"
)

// A fixed amount is always in the JSON, even 0; a scaled one never is (E24.4).
func TestAbilityEffectJSON(t *testing.T) {
	for _, c := range []struct {
		e    events.AbilityEffect
		want string
	}{
		{events.AbilityEffect{Attr: "Contact", Op: "add", Amount: 8, Duration: "ThisPA", Target: "self"},
			`{"attr":"Contact","op":"add","amount":8,"duration":"ThisPA","target":"self"}`},
		{events.AbilityEffect{Attr: "Contact", Op: "add", Duration: "ThisPA", Target: "self"},
			`{"attr":"Contact","op":"add","amount":0,"duration":"ThisPA","target":"self"}`},
		{events.AbilityEffect{Attr: "Contact", Op: "add", Duration: "ThisPA", Target: "team", Scaled: true},
			`{"attr":"Contact","op":"add","duration":"ThisPA","target":"team","scaled":true}`},
	} {
		b, err := json.Marshal(c.e)
		if err != nil || string(b) != c.want {
			t.Errorf("%+v: %s %v, want %s", c.e, b, err, c.want)
		}
	}
}
