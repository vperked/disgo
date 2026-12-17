package discord

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// peekType gives what json.Unmarshal into struct{ Type T } gives for valid
// JSON (all its callers get).
func TestPeekTypeMatchesJSON(t *testing.T) {
	for _, in := range []string{
		`{"type":2,"id":"1"}`, `{"id":"1","x":{"type":9},"type":4}`, `{"id":"1"}`, `{}`, `{"Type":5}`, `{"TYPE":6,"id":"1"}`,
		`{"type":3}`, `{"type":"zero"}`, `{"type":null}`, `{"type":1.5}`, `[1]`, `null`, `"s"`, `{"type":1} x`, `{"type":1`,
		`{"id":[1,{"a":"}"}],"type":15}`, ` {"type" : 13 } `,
	} {
		if !json.Valid([]byte(in)) {
			// peekType may stop before the fault; the full decode after it
			// (here, of a channel) still fails, as with json.
			var c UnmarshalChannel
			if err := c.UnmarshalJSON([]byte(in)); err == nil {
				t.Errorf("%s: decoded a channel from broken JSON", in)
			}
			continue
		}
		var got ChannelType
		errGot := peekType([]byte(in), &got)
		var want struct {
			Type ChannelType `json:"type"`
		}
		errWant := json.Unmarshal([]byte(in), &want)
		if (errGot == nil) != (errWant == nil) || got != want.Type {
			t.Errorf("%s: %d, %v; json gives %d, %v", in, got, errGot, want.Type, errWant)
		}
	}
}

// unmarshal gives what json.Unmarshal gives, errors included.
func TestUnmarshalMatchesJSON(t *testing.T) {
	for _, in := range []string{
		`{"id":"1","name":"a","position":2}`, `{"id":"1","position":"high"}`, `{"id":1}`, `{"ID":"5","NAME":"caps"}`, `{"id":"1"`, `[]`, `null`,
	} {
		var got, want guildTextChannel
		errGot, errWant := unmarshal([]byte(in), &got), json.Unmarshal([]byte(in), &want)
		if (errGot == nil) != (errWant == nil) || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v; json gives %+v, %v", in, got, errGot, want, errWant)
		}
		if errWant != nil && errGot.Error() != errWant.Error() {
			t.Errorf("%s: error %q, json's %q", in, errGot, errWant)
		}
	}
}

func TestAsGuildChannel(t *testing.T) {
	if _, err := AsGuildChannel(GuildTextChannel{}); err != nil {
		t.Error(err)
	}
	if _, err := AsGuildChannel(DMChannel{}); !errors.Is(err, ErrNotGuildChannel) {
		t.Errorf("DM channel: %v", err)
	}
}

func BenchmarkUnmarshalChannel(b *testing.B) {
	data := []byte(`{"version":1,"type":0,"topic":"hi","rate_limit_per_user":0,"position":3,"permission_overwrites":[{"type":0,"id":"1","deny":"0","allow":"1024"},{"type":1,"id":"7","deny":"8","allow":"0"}],"parent_id":"5","nsfw":false,"name":"general","last_message_id":"99","id":"10","flags":0,"guild_id":"1000"}`)
	b.ReportAllocs()
	for b.Loop() {
		var c UnmarshalChannel
		if err := json.Unmarshal(data, &c); err != nil {
			b.Fatal(err)
		}
	}
}
