package snowflake

import (
	"encoding/json"
	"errors"
	"strconv"
	"testing"
)

func TestID_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name          string
		data          []byte
		expected      ID
		allowUnquoted bool
		err           error
	}{
		{
			name:          "null",
			data:          []byte("null"),
			expected:      0,
			allowUnquoted: false,
			err:           nil,
		},
		{
			name:          "valid id",
			data:          []byte(`"123456"`),
			expected:      123456,
			allowUnquoted: false,
			err:           nil,
		},
		{
			name:          "invalid id",
			data:          []byte(`"id"`),
			expected:      0,
			allowUnquoted: false,
			err:           strconv.ErrSyntax,
		},
		{
			name:          "unquoted 0",
			data:          []byte("0"),
			expected:      0,
			allowUnquoted: false,
			err:           nil,
		},
		{
			name:          "quoted 0",
			data:          []byte(`"0"`),
			expected:      0,
			allowUnquoted: false,
			err:           nil,
		},
		{
			name:          "unquoted 1 no allowUnquoted",
			data:          []byte("1"),
			expected:      0,
			allowUnquoted: false,
			err:           strconv.ErrSyntax,
		},
		{
			name:          "unquoted 1 allowUnquoted",
			data:          []byte("1"),
			expected:      1,
			allowUnquoted: true,
			err:           nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			AllowUnquoted = tt.allowUnquoted
			var id ID
			err := json.Unmarshal(tt.data, &id)

			if !errors.Is(err, tt.err) {
				t.Errorf("expected error %v, got %v", tt.err, err)
			}
			if id != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, id)
			}
		})
	}
}

// The fast path parses exactly what the original does, and leaves
// everything else (escapes, unquoted, overflow, junk) to it.
func TestUnmarshalJSONSameAsOriginal(t *testing.T) {
	original := func(data []byte) (ID, error) {
		if string(data) == "null" || string(data) == "0" {
			return 0, nil
		}
		s, err := strconv.Unquote(string(data))
		if err != nil {
			if !AllowUnquoted {
				return 0, err
			}
			s = string(data)
		}
		v, err := strconv.ParseUint(s, 10, 64)
		return ID(v), err
	}
	for _, in := range []string{`"0"`, `"1"`, `"123456789012345678"`, `"18446744073709551615"`, `"18446744073709551616"`,
		`"99999999999999999999"`, `"000123"`, `""`, `"-1"`, `"1a"`, `"1"`, `"12 "`, `null`, `0`, `123`, `"`, `"123`, `123"`} {
		for _, unquoted := range []bool{false, true} {
			AllowUnquoted = unquoted
			var got ID
			errGot := got.UnmarshalJSON([]byte(in))
			want, errWant := original([]byte(in))
			if (errGot == nil) != (errWant == nil) || (errGot == nil && got != want) {
				t.Errorf("%s (unquoted %v): got %d, %v; want %d, %v", in, unquoted, got, errGot, want, errWant)
			}
		}
	}
	AllowUnquoted = false
}

func TestMarshalJSONSameAsOriginal(t *testing.T) {
	for _, id := range []ID{0, 1, 1234567890123456789, 1<<64 - 1} {
		got, _ := id.MarshalJSON()
		if want := strconv.Quote(strconv.FormatUint(uint64(id), 10)); string(got) != want {
			t.Errorf("%d: %s, want %s", id, got, want)
		}
	}
}

func BenchmarkUnmarshalJSON(b *testing.B) {
	data := []byte(`"1234567890123456789"`)
	b.ReportAllocs()
	var id ID
	for b.Loop() {
		_ = id.UnmarshalJSON(data)
	}
}

func BenchmarkMarshalJSON(b *testing.B) {
	id := ID(1234567890123456789)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = id.MarshalJSON()
	}
}
