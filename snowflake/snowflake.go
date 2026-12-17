package snowflake

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Epoch is the discord epoch in milliseconds.
const Epoch = 1420070400000

var AllowUnquoted = false

var (
	nullBytes = []byte("null")
	zeroBytes = []byte("0")
)

// Parse parses a string into a snowflake ID.
// returns ID(0) if the string is "null"
func Parse(str string) (ID, error) {
	if str == "null" {
		return 0, nil
	}
	id, err := strconv.ParseUint(str, 10, 64)
	if err != nil {
		return 0, err
	}
	return ID(id), nil
}

// MustParse parses a string into a snowflake ID and panics on error.
// returns ID(0) if the string is "null"
func MustParse(str string) ID {
	id, err := Parse(str)
	if err != nil {
		panic(err)
	}
	return id
}

// GetEnv returns the value of the environment variable named by the key and parses it as a snowflake.
// returns ID(0) if the environment variable is not set.
func GetEnv(key string) ID {
	snowflake, _ := LookupEnv(key)
	return snowflake
}

// LookupEnv returns the value of the environment variable named by the key and parses it as a snowflake.
// returns false if the environment variable is not set.
func LookupEnv(key string) (ID, bool) {
	env, found := os.LookupEnv(key)
	if !found {
		return 0, false
	}
	snowflake, _ := Parse(env)
	return snowflake, true
}

// New creates a new snowflake ID from the provided timestamp with worker id and sequence 0.
func New(timestamp time.Time) ID {
	return ID((timestamp.UnixMilli() - Epoch) << 22)
}

// ID represents a unique snowflake ID.
type ID uint64

// MarshalJSON marshals the snowflake ID into a JSON string.
func (id ID) MarshalJSON() ([]byte, error) {
	// Fork: one allocation, not three (the digits need no escaping).
	b := make([]byte, 0, 22)
	b = append(b, '"')
	b = strconv.AppendUint(b, uint64(id), 10)
	return append(b, '"'), nil
}

// UnmarshalJSON unmarshals the snowflake ID from a JSON string.
func (id *ID) UnmarshalJSON(data []byte) error {
	// Fork: a quoted decimal, which is every ID Discord sends, is parsed
	// in place without allocating; anything else takes the original path
	// below (escapes, unquoted IDs, errors).
	if v, ok := parseQuoted(data); ok {
		*id = ID(v)
		return nil
	}
	if bytes.Equal(data, nullBytes) || bytes.Equal(data, zeroBytes) {
		return nil
	}

	s := string(data)
	snowflake, err := strconv.Unquote(s)
	if err != nil {
		if !AllowUnquoted {
			return fmt.Errorf("failed to unquote snowflake: %w", err)
		}
		snowflake = s
	}

	i, err := strconv.ParseUint(snowflake, 10, 64)
	if err != nil {
		return fmt.Errorf("failed to parse snowflake as uint64: %w", err)
	}

	*id = ID(i)
	return nil
}

// String returns a string representation of the snowflake ID.
func (id ID) String() string {
	return strconv.FormatUint(uint64(id), 10)
}

// Time returns the time.Time the snowflake was created.
func (id ID) Time() time.Time {
	return time.UnixMilli(int64(id>>22 + Epoch))
}

// WorkerID returns the id of the worker the snowflake was created on.
func (id ID) WorkerID() uint8 {
	return uint8(id & 0x3E0000 >> 17)
}

func (id ID) ProcessID() uint8 {
	return uint8(id & 0x3E0000 >> 12)
}

// Sequence returns the sequence of the snowflake.
func (id ID) Sequence() uint16 {
	return uint16(id & 0xFFF)
}

// Deconstruct returns DeconstructedID (https://discord.com/developers/docs/reference#snowflakes-snowflake-id-format-structure-left-to-right).
func (id ID) Deconstruct() DeconstructedSnowflake {
	return DeconstructedSnowflake{
		Time:      id.Time(),
		WorkerID:  id.WorkerID(),
		ProcessID: id.ProcessID(),
		Sequence:  id.Sequence(),
	}
}

// DeconstructedSnowflake contains the properties used by Discord for each snowflake ID.
type DeconstructedSnowflake struct {
	Time      time.Time
	WorkerID  uint8
	ProcessID uint8
	Sequence  uint16
}

// parseQuoted parses `"123"`: a quoted run of 1 to 20 ASCII digits whose
// value fits in a uint64. ok is false for anything else.
func parseQuoted(data []byte) (uint64, bool) {
	n := len(data)
	if n < 3 || n > 22 || data[0] != '"' || data[n-1] != '"' {
		return 0, false
	}
	var v uint64
	for _, c := range data[1 : n-1] {
		d := uint64(c - '0')
		if d > 9 {
			return 0, false
		}
		if v > (1<<64-1-d)/10 {
			return 0, false // overflow: the original path reports it
		}
		v = v*10 + d
	}
	return v, true
}
