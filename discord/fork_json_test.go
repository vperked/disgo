package discord

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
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

// Permissions parse as upstream's UnmarshalJSON did.
func TestPermissionsMatchUpstream(t *testing.T) {
	upstream := func(data []byte) (Permissions, error) {
		if string(data) == "" || string(data) == "null" {
			return 0, nil
		}
		str, _ := strconv.Unquote(string(data))
		v, err := strconv.ParseInt(str, 10, 64)
		return Permissions(v), err
	}
	for _, in := range []string{`"0"`, `"8"`, `"2251799813685247"`, `"999999999999999999"`, `"9223372036854775807"`, `"9223372036854775808"`,
		`"-1"`, `"+5"`, `""`, `"1a"`, `"1"`, `null`, `123`, `"00012"`} {
		var got Permissions
		errGot := got.UnmarshalJSON([]byte(in))
		want, errWant := upstream([]byte(in))
		if (errGot == nil) != (errWant == nil) || (errGot == nil && got != want) {
			t.Errorf("%s: %d, %v; upstream %d, %v", in, got, errGot, want, errWant)
		}
	}
}

// Overwrites of every kind decode to the kind upstream gave.
func TestOverwritesMatchUpstream(t *testing.T) {
	for _, in := range []string{`{"id":"1","type":0,"allow":"8","deny":"0"}`, `{"type":1,"id":"7","allow":"0","deny":"1024"}`,
		`{"id":"9","type":5,"allow":"1","deny":"2"}`, `{"id":"3","allow":"1"}`} {
		var got UnmarshalPermissionOverwrite
		if err := json.Unmarshal([]byte(in), &got); err != nil {
			t.Fatal(err)
		}
		var typ struct {
			Type PermissionOverwriteType `json:"type"`
		}
		_ = json.Unmarshal([]byte(in), &typ)
		var want PermissionOverwrite
		switch typ.Type {
		case PermissionOverwriteTypeRole:
			var v RolePermissionOverwrite
			_ = json.Unmarshal([]byte(in), &v)
			want = v
		case PermissionOverwriteTypeMember:
			var v MemberPermissionOverwrite
			_ = json.Unmarshal([]byte(in), &v)
			want = v
		default:
			var v UnknownPermissionOverwrite
			_ = json.Unmarshal([]byte(in), &v)
			want = v
		}
		if !reflect.DeepEqual(got.PermissionOverwrite, want) {
			t.Errorf("%s: %#v, want %#v", in, got.PermissionOverwrite, want)
		}
	}
}

// Nonces decode as upstream's Unquote-based UnmarshalJSON did.
func TestNonceMatchesUpstream(t *testing.T) {
	upstream := func(b []byte) (Nonce, error) {
		if string(b) == "null" {
			return "", nil
		}
		u, err := strconv.Unquote(string(b))
		if err != nil {
			i, err := strconv.ParseInt(string(b), 10, 64)
			if err != nil {
				return "", err
			}
			return Nonce(strconv.FormatInt(i, 10)), nil
		}
		return Nonce(u), nil
	}
	for _, in := range []string{`"123"`, `""`, `"a b"`, `"é😀"`, "\"\xff\"", `"a\"b"`, `"a\\nb"`, "\"a\nb\"", `"A"`, `123`, `-5`, `null`, `"`, `"a"b"`, `x`} {
		var got Nonce
		errGot := got.UnmarshalJSON([]byte(in))
		want, errWant := upstream([]byte(in))
		if (errGot == nil) != (errWant == nil) || got != want {
			t.Errorf("%q: %q, %v; upstream %q, %v", in, got, errGot, want, errWant)
		}
	}
}
