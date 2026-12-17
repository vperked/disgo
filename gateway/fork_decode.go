package gateway

// Fork (FORK.md): decode a gateway frame in one pass, straight into the
// event's type.
//
// disgo v0.20.0 read a frame with json.Decoder (a full scan), decoded the
// envelope with "d" as a json.RawMessage (with encoding/json's v1 options
// that is a validating scan, a decode and a copy of "d"), then decoded
// the copy into the event type (another validating scan and a decode):
// about five passes over every event and an allocation the size of it.
// Now the frame is read as before (one scan, which also validates it,
// and which keeps stream transports exactly in step), then decoded once
// from those bytes, field by field, with "d" going straight into its
// type. The v1 options stay, so values decode exactly as before; only
// the per-value validation is off, since the frame was validated whole.

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"

	"github.com/disgoorg/json/v2"

	stdjson "encoding/json"
)

// v1Options are encoding/json's own (what json.Unmarshal uses), except
// that values aren't validated again before decoding: the whole frame
// already was. Only how errors are reported depends on that.
var v1Options = jsonv2.JoinOptions(stdjson.DefaultOptionsV1(), stdjson.ReportErrorsWithLegacySemantics(false))

// source is where a payload's "d" is decoded from: bytes (disgo's own
// path, UnmarshalEventData) or the frame's decoder.
type source interface {
	unmarshal(v any) error
}

type bytesSource []byte

func (b bytesSource) unmarshal(v any) error { return json.Unmarshal(b, v) }

// fastBytes decodes bytes the decoder already checked, without checking
// them again; any error falls back to encoding/json for its exact result.
type fastBytes []byte

func (b fastBytes) unmarshal(v any) error {
	if jsonv2.Unmarshal(b, v, v1Options) == nil {
		return nil
	}
	reflect.ValueOf(v).Elem().SetZero() // undo a partial decode
	return json.Unmarshal(b, v)
}

// unmarshal is fastBytes for the UnmarshalJSON methods in this package.
func unmarshal(data []byte, v any) error { return fastBytes(data).unmarshal(v) }

// errSlowPath sends a frame to UnmarshalMessageRaw.
var errSlowPath = errors.New("gateway: frame needs the full decoder")

// decoderSource decodes from the frame's decoder; used records whether
// anything read "d" (some opcodes and events ignore it).
type decoderSource struct {
	dec  *jsontext.Decoder
	used bool
}

func (d *decoderSource) unmarshal(v any) error {
	d.used = true
	return jsonv2.UnmarshalDecode(d.dec, v) // the decoder has v1Options
}

// decoders are reused: a jsontext.Decoder carries a few KiB of state,
// which a new one per frame would allocate every time (json.Unmarshal
// pools its own the same way).
var decoders = sync.Pool{New: func() any { return new(jsontext.Decoder) }}

// frameDecoders read frames from the connection, with json.Decoder's
// options; they are reused the same way.
var frameDecoders = sync.Pool{New: func() any { return new(jsontext.Decoder) }}

// readFrame reads the next JSON value from r, as json.Decoder did, and
// decodes it with decode while the bytes are valid: they are the reading
// decoder's own buffer, which goes back to the pool after.
func readFrame(r io.Reader, decode func([]byte) error) error {
	if _, ok := r.(*bytes.Buffer); ok {
		r = struct{ io.Reader }{r} // as json.NewDecoder: no bytes.Buffer shortcut
	}
	dec := frameDecoders.Get().(*jsontext.Decoder)
	dec.Reset(r, stdjson.DefaultOptionsV1())
	// Put back as is: Reset on the next Get replaces the reader and keeps
	// the buffer (pools are emptied by the collector, so a stale reader
	// is held only briefly).
	defer frameDecoders.Put(dec)
	data, err := dec.ReadValue()
	if err != nil {
		return err
	}
	return decode(data)
}

// decodeMessage decodes a frame already read and validated whole. "d" is
// decoded straight into its type when "op" (and "t", for a dispatch) came
// before it, as Discord sends them; otherwise it is decoded from its own
// bytes once the rest is known.
//
// Any error, or a frame it doesn't expect, goes to disgo's own decoder
// (UnmarshalMessageRaw), so the result and errors are always exactly what
// disgo's would be; RawD stays empty either way.
//
// A panic while decoding (upstream disgo panics on a few payloads Discord
// shouldn't send, such as a text display inside an action row) becomes an
// error wrapping ErrDecodePanic, so the transport logs and skips the frame
// instead of the program crashing.
func decodeMessage(data []byte, e *Message) (err error) {
	defer recoverDecode(&err)
	if fastDecode(data, e) == nil {
		return nil
	}
	var m Message
	if err := UnmarshalMessageRaw(data, &m); err != nil {
		return err
	}
	m.RawD = nil
	*e = m
	return nil
}

// ErrDecodePanic is wrapped by the error for a frame whose decoding
// panicked (Fork).
var ErrDecodePanic = errors.New("gateway: decoding the frame panicked")

func recoverDecode(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%w: %v", ErrDecodePanic, r)
	}
}

// fastDecode is decodeMessageFast, with a panic sending the frame to
// disgo's own decoder like any other error.
func fastDecode(data []byte, e *Message) (err error) {
	defer func() {
		if recover() != nil {
			err = errSlowPath
		}
	}()
	return decodeMessageFast(data, e)
}

func decodeMessageFast(data []byte, e *Message) error {
	dec := decoders.Get().(*jsontext.Decoder)
	dec.Reset(bytes.NewBuffer(data), v1Options)
	// Put back as is: the next Reset sees a bytes.Buffer was read and
	// starts without its bytes, so frames never share memory.
	defer decoders.Put(dec)
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	if tok.Kind() != '{' {
		return errSlowPath
	}
	var (
		op     Opcode
		s      int
		t      EventType
		haveOp bool
		haveD  bool
		d      MessageData
		late   []byte // "d", when it came before "op"
	)
	for dec.PeekKind() != '}' {
		name, err := dec.ReadToken()
		if err != nil {
			return err
		}
		switch name.String() {
		case "op":
			err = jsonv2.UnmarshalDecode(dec, &op)
			haveOp = true
		case "s":
			err = jsonv2.UnmarshalDecode(dec, &s)
		case "t":
			err = jsonv2.UnmarshalDecode(dec, &t)
		case "d":
			haveD = true
			if haveOp && (op != OpcodeDispatch || t != "") {
				src := &decoderSource{dec: dec}
				if d, err = unmarshalMessageData(src, op, t); err == nil && !src.used {
					err = dec.SkipValue() // nothing read it
				}
			} else {
				var v jsontext.Value
				if v, err = dec.ReadValue(); err == nil {
					late = v // data outlives dec: no copy needed
				}
			}
		default:
			switch k := strings.ToLower(name.String()); k {
			case "op", "s", "t", "d":
				return errSlowPath // "OP" and the like: json matches them too
			}
			err = dec.SkipValue()
		}
		if err != nil {
			return err
		}
	}
	if !haveD || late != nil {
		if d, err = unmarshalMessageData(fastBytes(late), op, t); err != nil {
			return err
		}
	}
	e.Op, e.S, e.T, e.D, e.RawD = op, s, t, d, nil
	return nil
}
