package discord

import (
	"bytes"
	"encoding/binary"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"math/bits"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"
)

// Fork: generated decoders (FORK.md). fork_decoders_gen.go decodes Message,
// Embed and the types under them straight from the token stream, with a
// switch on field names, where encoding/json walks its reflected struct
// layout. They decode exactly as encoding/json does with disgo's options;
// the helpers below copy its rules, and anything they don't cover is handed
// to encoding/json before any of the value has been read.

// genDecoders turns the generated decoders on. Tests turn it off to compare
// them with encoding/json.
var genDecoders = true

var errGenTrailing = errors.New("discord: data after the JSON value")

type genSource struct {
	dec jsontext.Decoder
	buf bytes.Buffer
}

var genSources = sync.Pool{New: func() any { return new(genSource) }}

// genDecoder is the state the generated decoders share: the stream, and a
// cache of short strings like encoding/json's own (kept with the pooled
// genDecoder, so repeated strings such as a chatter's name aren't
// allocated each time).
type genDecoder struct {
	dec  *jsontext.Decoder
	strs [256]string
}

var genDecoderPool = sync.Pool{New: func() any { return new(genDecoder) }}

// withGenDecoder runs decode with a pooled genDecoder over dec.
func withGenDecoder(dec *jsontext.Decoder, decode func(d *genDecoder) error) error {
	d := genDecoderPool.Get().(*genDecoder)
	d.dec = dec
	err := decode(d)
	d.dec = nil
	genDecoderPool.Put(d)
	return err
}

// decodeData runs decode over data, which must hold one JSON value.
func decodeData(data []byte, decode func(d *genDecoder) error) error {
	s := genSources.Get().(*genSource)
	defer genSources.Put(s)
	s.buf = *bytes.NewBuffer(data)
	s.dec.Reset(&s.buf, v1Options)
	if err := withGenDecoder(&s.dec, decode); err != nil {
		return err
	}
	if _, err := s.dec.ReadToken(); err != io.EOF {
		return errGenTrailing
	}
	return nil
}

// string returns b as a string, from d's cache when it's there.
// (encoding/json's makeString, with the same hash.)
func (d *genDecoder) string(b []byte) string {
	if len(b) < 2 || len(b) > 256 {
		return string(b)
	}
	var h uint32
	switch {
	case len(b) >= 8:
		lo := binary.LittleEndian.Uint64(b[:8])
		hi := binary.LittleEndian.Uint64(b[len(b)-8:])
		h = hash64(uint32(lo), uint32(lo>>32)) ^ hash64(uint32(hi), uint32(hi>>32))
	case len(b) >= 4:
		h = hash64(binary.LittleEndian.Uint32(b[:4]), binary.LittleEndian.Uint32(b[len(b)-4:]))
	default:
		h = hash64(uint32(binary.LittleEndian.Uint16(b[:2])), uint32(binary.LittleEndian.Uint16(b[len(b)-2:])))
	}
	i := h % uint32(len(d.strs))
	if s := d.strs[i]; s == string(b) {
		return s
	}
	s := string(b)
	d.strs[i] = s
	return s
}

func hash64(lo, hi uint32) uint32 {
	h := uint32(0x165667b1) + 8
	h += lo * 0xc2b2ae3d
	h = bits.RotateLeft32(h, 17) * 0x27d4eb2f
	h += hi * 0xc2b2ae3d
	return bits.RotateLeft32(h, 17) * 0x27d4eb2f
}

// genUnquote returns the text of a JSON string (raw, with its quotes) as
// encoding/json does: escapes decoded, invalid UTF-8 replaced. The result
// may point into raw.
func genUnquote(raw jsontext.Value) []byte {
	b := raw[1 : len(raw)-1]
	if bytes.IndexByte(b, '\\') < 0 && utf8.Valid(b) {
		return b
	}
	out, _ := jsontext.AppendUnquote(nil, raw)
	return out
}

// genLookup returns the index of the field a member name (raw, quoted)
// goes to, or -1, for names the generated switch didn't match as they
// stand: escaped, or in another case. As encoding/json: the exact name,
// else one matching case-insensitively (strings.EqualFold, v1's rule; the
// generator checks no two names of a type fold together).
func genLookup(raw jsontext.Value, names []string) int {
	name := genUnquote(raw)
	for i, n := range names {
		if string(name) == n {
			return i
		}
	}
	for i, n := range names {
		if strings.EqualFold(string(name), n) {
			return i
		}
	}
	return -1
}

// genString decodes a string-kinded value: a string, null (no change, as
// v1), or anything else through encoding/json (an error).
func genString[T ~string](d *genDecoder, p *T) error {
	dec := d.dec
	switch dec.PeekKind() {
	case '"':
		raw, err := dec.ReadValue()
		if err != nil {
			return err
		}
		*p = T(d.string(genUnquote(raw)))
		return nil
	case 'n':
		_, err := dec.ReadToken()
		return err
	}
	return jsonv2.UnmarshalDecode(dec, p)
}

// genBool decodes a bool-kinded value as genString does a string.
func genBool[T ~bool](dec *jsontext.Decoder, p *T) error {
	switch dec.PeekKind() {
	case 't', 'f':
		tok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		*p = T(tok.Bool())
		return nil
	case 'n':
		_, err := dec.ReadToken()
		return err
	}
	return jsonv2.UnmarshalDecode(dec, p)
}

// genInt decodes a signed-integer-kinded value. Numbers must be integers in
// range, as encoding/json requires (1.0, 1e2 and overflow are errors there
// too); null leaves the value as it is.
func genInt[T ~int | ~int8 | ~int16 | ~int32 | ~int64](dec *jsontext.Decoder, p *T) error {
	switch dec.PeekKind() {
	case '0':
		raw, err := dec.ReadValue()
		if err != nil {
			return err
		}
		neg := raw[0] == '-'
		digits := raw
		if neg {
			digits = raw[1:]
		}
		var n uint64
		for _, c := range digits {
			if c < '0' || c > '9' || n > (1<<64-1-9)/10 {
				return genNumberError[T](raw)
			}
			n = n*10 + uint64(c-'0')
		}
		limit := uint64(1) << (unsafe.Sizeof(*p)*8 - 1)
		if (neg && n > limit) || (!neg && n >= limit) {
			return genNumberError[T](raw)
		}
		if neg {
			*p = T(-int64(n))
		} else {
			*p = T(n)
		}
		return nil
	case 'n':
		_, err := dec.ReadToken()
		return err
	}
	return jsonv2.UnmarshalDecode(dec, p)
}

func genNumberError[T any](raw jsontext.Value) error {
	return &jsonv2.SemanticError{JSONKind: '0', JSONValue: raw.Clone(), GoType: reflect.TypeFor[T](), Err: strconv.ErrRange}
}

// genMethod decodes into a type with an UnmarshalJSON method (and no
// UnmarshalJSONFrom) as encoding/json does: the method gets the raw value,
// null included.
func genMethod(dec *jsontext.Decoder, u stdjson.Unmarshaler) error {
	raw, err := dec.ReadValue()
	if err != nil {
		return err
	}
	return u.UnmarshalJSON(raw)
}
