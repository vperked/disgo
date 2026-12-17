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
		{"text display in an action row",
			`{"op":0,"s":1,"t":"MESSAGE_CREATE","d":{"id":"1","channel_id":"2","components":[{"type":1,"components":[{"type":10,"content":"x"}]}]}}`,
			discord.ErrComponentNotAllowed},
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
