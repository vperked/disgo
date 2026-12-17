package discord

import (
	"bytes"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync"
)

// Fork: faster decoding for the UnmarshalJSON methods in this package (see
// FORK.md). Their data has always been checked by the decoder that called
// them, so checking it again before decoding (encoding/json's legacy
// behaviour, a full scan each time) is skipped. Any error falls back to
// encoding/json itself, so the result is always exactly what json.Unmarshal
// gives: the options differ from v1 only in what happens on errors.

var v1Options = jsonv2.JoinOptions(stdjson.DefaultOptionsV1(), stdjson.ReportErrorsWithLegacySemantics(false))

var decoders = sync.Pool{New: func() any { return new(jsontext.Decoder) }}

// unmarshal decodes data into v (a pointer to a fresh value) as
// json.Unmarshal does.
func unmarshal(data []byte, v any) error {
	if jsonv2.Unmarshal(data, v, v1Options) == nil {
		return nil
	}
	reflect.ValueOf(v).Elem().SetZero() // undo a partial decode
	return stdjson.Unmarshal(data, v)
}

// peekType decodes the "type" field of the object in data into t, as
// json.Unmarshal into struct{ Type T `json:"type"` } does, but stops there
// instead of reading the rest of the object. (Objects with "type" twice,
// which Discord never sends, give the first, where json gives the last.)
func peekType[T any](data []byte, t *T) error {
	if ok, err := peekTypeFast(data, t); ok {
		return err
	}
	var s struct {
		Type T `json:"type"`
	}
	err := stdjson.Unmarshal(data, &s)
	*t = s.Type
	return err
}

// peekTypeFast reports ok false when the slow path must decide: not an
// object, a name matching "type" only case-insensitively, or any error.
func peekTypeFast[T any](data []byte, t *T) (ok bool, err error) {
	dec := decoders.Get().(*jsontext.Decoder)
	dec.Reset(bytes.NewBuffer(data), v1Options)
	defer decoders.Put(dec)
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '{' {
		return false, nil
	}
	for dec.PeekKind() == '"' {
		name, err := dec.ReadValue()
		if err != nil {
			return false, nil
		}
		switch {
		case string(name) == `"type"`:
			var v T
			if jsonv2.UnmarshalDecode(dec, &v) != nil {
				return false, nil
			}
			*t = v
			return true, nil
		case len(name) == 6 && bytes.EqualFold(name, []byte(`"type"`)), bytes.IndexByte(name, '\\') >= 0:
			return false, nil // "Type", or escaped: leave it to encoding/json
		}
		if dec.SkipValue() != nil {
			return false, nil
		}
	}
	if _, err := dec.ReadToken(); err != nil { // '}'
		return false, nil
	}
	if _, err := dec.ReadToken(); err != io.EOF {
		return false, nil // trailing data
	}
	var zero T
	*t = zero
	return true, nil
}

// ErrNotGuildChannel is returned where a server channel was expected and
// Discord sent another kind (upstream disgo panicked).
var ErrNotGuildChannel = errors.New("discord: expected a server channel")

// AsGuildChannel returns c as a GuildChannel, or ErrNotGuildChannel.
func AsGuildChannel(c Channel) (GuildChannel, error) {
	if gc, ok := c.(GuildChannel); ok {
		return gc, nil
	}
	return nil, fmt.Errorf("%w: got %T", ErrNotGuildChannel, c)
}

// ErrComponentNotAllowed is returned for a component Discord doesn't allow
// where it was found, such as an action row in an action row (upstream
// disgo panicked).
var ErrComponentNotAllowed = errors.New("discord: component not allowed here")

// asComponent returns c as a T, or ErrComponentNotAllowed.
func asComponent[T Component](c Component) (T, error) {
	if t, ok := c.(T); ok {
		return t, nil
	}
	var zero T
	return zero, fmt.Errorf("%w: %T", ErrComponentNotAllowed, c)
}
