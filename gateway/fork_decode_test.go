package gateway

import (
	"errors"
	"testing"

	"github.com/disgoorg/disgo/discord"
)

// Frames upstream disgo panics on decode to an error instead.
func TestDecodePanicsBecomeErrors(t *testing.T) {
	for _, c := range []struct {
		name, frame string
		want        error
	}{
		{"DM channel in CHANNEL_CREATE",
			`{"op":0,"s":1,"t":"CHANNEL_CREATE","d":{"id":"1","type":1}}`,
			discord.ErrNotGuildChannel},
	} {
		var m Message
		if err := m.UnmarshalJSON([]byte(c.frame)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// A component where Discord doesn't allow it is skipped, as upstream does
// since v0.20.0 (it panicked before; the fork returned an error).
func TestMisplacedComponentSkipped(t *testing.T) {
	var m Message
	frame := `{"op":0,"s":1,"t":"MESSAGE_CREATE","d":{"id":"1","channel_id":"2","components":[{"type":1,"components":[{"type":10,"content":"x"}]}]}}`
	if err := m.UnmarshalJSON([]byte(frame)); err != nil {
		t.Fatal(err)
	}
	rows := m.D.(EventMessageCreate).Components
	if len(rows) != 1 || len(rows[0].(discord.ActionRowComponent).Components) != 0 {
		t.Fatalf("components %#v, want one empty action row", rows)
	}
}

// Any panic left in decoding still becomes ErrDecodePanic.
func TestRecoverDecode(t *testing.T) {
	err := func() (err error) {
		defer recoverDecode(&err)
		panic("boom")
	}()
	if !errors.Is(err, ErrDecodePanic) {
		t.Fatalf("%v, want ErrDecodePanic", err)
	}
}
