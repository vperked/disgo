package discord

import (
	"bufio"
	"bytes"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The generated decoders (fork_decoders_gen.go) must decode exactly as
// encoding/json does: on every input both succeed with equal values, or
// both fail. Each input is decoded with them on and off, through each way a
// Message gets decoded: UnmarshalJSON, json.Unmarshal (which calls
// UnmarshalJSONFrom with v1's legacy options) and the gateway's v1Options.

func decodeAllWays(data []byte) (out [3]Message, errs [3]error) {
	errs[0] = noPanic(func() error { return out[0].UnmarshalJSON(data) })
	errs[1] = noPanic(func() error { return stdjson.Unmarshal(data, &out[1]) })
	errs[2] = noPanic(func() error { return jsonv2.Unmarshal(data, &out[2], v1Options) })
	return
}

// noPanic counts a panic as an error, so a panic on one side only fails.
func noPanic(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return f()
}

func checkSame(t *testing.T, data []byte) {
	t.Helper()
	genDecoders = false
	want, wantErr := decodeAllWays(data)
	genDecoders = true
	got, gotErr := decodeAllWays(data)
	for i, way := range []string{"UnmarshalJSON", "json.Unmarshal", "v1Options"} {
		if (wantErr[i] == nil) != (gotErr[i] == nil) {
			t.Fatalf("%s: error %v, encoding/json gives %v\ninput: %s", way, gotErr[i], wantErr[i], data)
		}
		if wantErr[i] == nil && !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("%s: decoded differently\ninput: %s\ngot:  %+v\nwant: %+v", way, data, got[i], want[i])
		}
	}
}

// messageSeeds are the message objects in forkcheck's frames.
func messageSeeds(t testing.TB) [][]byte {
	f, err := os.Open("../forkcheck/frames.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var seeds [][]byte
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if _, ok := v["author"]; ok {
				if _, ok := v["channel_id"]; ok {
					b, _ := stdjson.Marshal(v)
					seeds = append(seeds, b)
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var v any
		if stdjson.Unmarshal(sc.Bytes(), &v) == nil {
			walk(v)
		}
	}
	if len(seeds) < 10 {
		t.Fatalf("only %d message seeds", len(seeds))
	}
	return seeds
}

func TestGeneratedDecodersSeeds(t *testing.T) {
	for _, s := range messageSeeds(t) {
		checkSame(t, s)
	}
}

// Hand-picked edge cases, each also inside a message nested in a message.
var genEdgeCases = []string{
	`{"id":"1","ID":"2","Id":"3"}`,
	`{"tts":true,"TTS":false}`,
	`{"id":"5","content":"aé😀\n"}`,
	`{"content":"` + "\x80\xff" + `ok"}`,
	`{"author":{"ſystem":true,"ID":"9","USERNAME":"x","discriminator":null}}`,
	`{"author":{"id":"1"},"author":{"username":"u"}}`,
	`{"member":{"nick":"a"},"member":{"deaf":true}}`,
	`{"member":{"nick":"a"},"member":null}`,
	`{"member":null}`,
	`{"author":null,"tts":null,"type":null,"content":null,"position":null}`,
	`{"mentions":[],"mention_roles":[],"attachments":[],"embeds":[],"reactions":[]}`,
	`{"mentions":null,"mention_roles":null,"attachments":null}`,
	`{"mentions":[{"id":"1"}],"mentions":[{"username":"b"},{"id":"3"}]}`,
	`{"mentions":[null,{"id":"2"}]}`,
	`{"embeds":[null,{"title":"t","components":[{"type":10,"content":"x"}]}]}`,
	`{"embeds":[{"fields":[{"name":"a","value":"b","inline":true}],"footer":null,"image":{"url":"u","height":5}}]}`,
	`{"type":1.0}`, `{"type":1e2}`, `{"type":-0}`, `{"type":"1"}`, `{"type":true}`,
	`{"position":9223372036854775807}`, `{"position":9223372036854775808}`,
	`{"position":-9223372036854775808}`, `{"position":-9223372036854775809}`,
	`{"position":99999999999999999999999}`,
	`{"attachments":[{"size":1.5}]}`, `{"attachments":[{"size":"1"}]}`,
	`{"content":5}`, `{"content":{}}`, `{"content":[]}`, `{"tts":"true"}`, `{"tts":1}`,
	`{"author":"x"}`, `{"author":[]}`, `{"author":5}`, `{"mentions":{}}`, `{"mentions":"x"}`,
	`{"id":5}`, `{"id":"x"}`, `{"id":null}`, `{"guild_id":null}`, `{"guild_id":"7"}`,
	`{"timestamp":"2024-01-01T00:00:00Z","edited_timestamp":null}`,
	`{"timestamp":"2024-01-01T00:00:00.123456+02:00","edited_timestamp":"2024-01-01T00:00:00Z"}`,
	`{"timestamp":"bad"}`, `{"timestamp":null}`,
	`{"nonce":"abc"}`, `{"nonce":123}`, `{"nonce":"a\"b"}`, `{"nonce":null}`,
	`{"referenced_message":{"id":"1","author":{"id":"2"},"referenced_message":null}}`,
	`{"referenced_message":null}`,
	`{"components":[{"type":1,"components":[{"type":2,"style":1,"custom_id":"a","label":"b"}]}]}`,
	`{"components":null}`, `{"components":[]}`, `{"COMPONENTS":[{"type":10,"content":"x"}]}`,
	`{"reactions":[{"count":1,"emoji":{"id":null,"name":"x"},"count_details":{"burst":0,"normal":1}}]}`,
	`{"unknown":{"a":[1,2,{"b":null}]},"id":"1"}`,
	`{"message_reference":{"message_id":"1","type":0},"message_reference":{"guild_id":"2"}}`,
	`{"member":{"user":{"id":"1"},"roles":["1","2"],"joined_at":"2024-01-01T00:00:00Z","flags":0}}`,
	`{"author":{"avatar_decoration_data":{"asset":"a","sku_id":"1"},"collectibles":{"nameplate":{"sku_id":"1","asset":"x"}},"primary_guild":{"tag":"T","identity_enabled":true}}}`,
	`{}`, `null`, `[]`, `"x"`, `5`, `{"id":"1"} x`, `{"id":"1"}{}`, `{"id":}`, `{"id":"1",}`,
	`{"id":"1","id":"2"}`, `{"":"x"}`, `{"\u0000":1}`,
	// null after a value: no change for strings, bools, numbers and
	// structs, nil for pointers and slices.
	`{"content":"a","content":null,"tts":true,"tts":null,"type":5,"type":null,"id":"1","id":null}`,
	`{"author":{"id":"1","username":"u","bot":true},"author":null}`,
	`{"author":{"username":"u","username":null,"global_name":"g","global_name":null}}`,
	`{"mentions":[{"id":"1"}],"mentions":null,"guild_id":"1","guild_id":null}`,
	`{"attachments":[{"size":5,"size":null,"filename":"f","filename":null}]}`,
	`{"embeds":[{"title":"t","title":null,"color":5,"color":null,"footer":{"text":"x"},"footer":null}]}`,
}

func TestGeneratedDecodersEdgeCases(t *testing.T) {
	for _, c := range genEdgeCases {
		checkSame(t, []byte(c))
		if len(c) > 1 && c[0] == '{' {
			checkSame(t, []byte(`{"id":"1","referenced_message":`+c+`}`))
		}
	}
}

// TestGeneratedDecodersRandom mutates the seeds at random: other values in
// place of values, names in other cases, escaped, repeated or unknown, and
// members dropped.
func TestGeneratedDecodersRandom(t *testing.T) {
	seeds := messageSeeds(t)
	n := 20000
	if testing.Short() {
		n = 2000
	}
	r := rand.New(rand.NewPCG(1, 2))
	if s := os.Getenv("FORK_SEED"); s != "" {
		v, _ := strconv.ParseUint(s, 10, 64)
		r = rand.New(rand.NewPCG(v, v))
	}
	for range n {
		root, err := parseNode(seeds[r.IntN(len(seeds))])
		if err != nil {
			t.Fatal(err)
		}
		for range 1 + r.IntN(4) {
			mutate(r, root)
		}
		var b bytes.Buffer
		root.write(&b)
		checkSame(t, b.Bytes())
	}
}

func FuzzGeneratedDecoders(f *testing.F) {
	for _, s := range messageSeeds(f) {
		f.Add(s)
	}
	for _, c := range genEdgeCases {
		f.Add([]byte(c))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkSame(t, data)
	})
}

// node is a JSON value that keeps member order, duplicates and the raw
// text of names and scalars.
type node struct {
	kind    byte // '{', '[' or a scalar's kind
	raw     string
	names   []string // raw, quoted
	members []*node
}

func parseNode(data []byte) (*node, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	return readNode(dec)
}

func readNode(dec *jsontext.Decoder) (*node, error) {
	switch k := dec.PeekKind(); k {
	case '{', '[':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		n := &node{kind: byte(k)}
		end := jsontext.Kind('}')
		if k == '[' {
			end = ']'
		}
		for dec.PeekKind() != end {
			if k == '{' {
				name, err := dec.ReadValue()
				if err != nil {
					return nil, err
				}
				n.names = append(n.names, string(name))
			}
			m, err := readNode(dec)
			if err != nil {
				return nil, err
			}
			n.members = append(n.members, m)
		}
		_, err := dec.ReadToken()
		return n, err
	default:
		v, err := dec.ReadValue()
		return &node{kind: byte(k), raw: string(v)}, err
	}
}

func (n *node) write(b *bytes.Buffer) {
	switch n.kind {
	case '{', '[':
		b.WriteByte(n.kind)
		for i, m := range n.members {
			if i > 0 {
				b.WriteByte(',')
			}
			if n.kind == '{' {
				b.WriteString(n.names[i] + ":")
			}
			m.write(b)
		}
		b.WriteByte(n.kind + 2) // '}' or ']'
	default:
		b.WriteString(n.raw)
	}
}

// all lists n and every value under it.
func (n *node) all(out []*node) []*node {
	out = append(out, n)
	for _, m := range n.members {
		out = m.all(out)
	}
	return out
}

var genValues = []string{
	`null`, `""`, `"abc"`, `"aé😀"`, `"A\n"`, "\"\x80\xff\"", `"123"`, `"-1"`,
	`"2024-01-01T00:00:00Z"`, `"2024-01-01T00:00:00.000000+00:00"`, `0`, `-0`, `1`, `-1`, `7`, `1.0`, `1e2`, `0.5`,
	`127`, `128`, `2147483648`, `9223372036854775807`, `9223372036854775808`, `-9223372036854775809`,
	`18446744073709551616`, `true`, `false`, `[]`, `{}`, `[null]`, `[1,2]`, `["1","2"]`, `[{}]`, `[{"id":"1"}]`,
	`{"id":"1","username":"u"}`, `{"type":10,"content":"x"}`, `[{"type":1,"components":[]}]`,
}

func mutate(r *rand.Rand, root *node) {
	all := root.all(nil)
	n := all[r.IntN(len(all))]
	if n.kind != '{' || len(n.members) == 0 {
		// Replace a scalar or array with another value, or a copy of
		// another part of the message.
		var v *node
		if r.IntN(4) == 0 {
			v = clone(all[r.IntN(len(all))])
		} else {
			v, _ = parseNode([]byte(genValues[r.IntN(len(genValues))]))
		}
		*n = *v
		return
	}
	i := r.IntN(len(n.members))
	name := n.names[i]
	switch r.IntN(8) {
	case 0: // upper case
		n.names[i] = strings.ToUpper(name)
	case 1: // one letter flipped
		n.names[i] = flipOne(r, name)
	case 2: // Unicode letters that fold to ASCII ones
		n.names[i] = strings.NewReplacer("s", "ſ", "k", "K").Replace(name)
	case 3: // escaped
		if len(name) > 2 {
			n.names[i] = fmt.Sprintf(`"\u%04x%s`, name[1], name[2:])
		}
	case 4: // repeated with another value, often null
		v, _ := parseNode([]byte(genValues[r.IntN(len(genValues))]))
		switch r.IntN(3) {
		case 0:
			v = clone(n.members[i])
		case 1:
			v = &node{kind: 'n', raw: "null"}
		}
		n.names = append(n.names, name)
		n.members = append(n.members, v)
	case 5: // dropped
		n.names = append(n.names[:i], n.names[i+1:]...)
		n.members = append(n.members[:i], n.members[i+1:]...)
	case 6: // unknown
		n.names = append(n.names, `"x_`+strconv.Itoa(r.IntN(100))+`"`)
		n.members = append(n.members, clone(all[r.IntN(len(all))]))
	case 7: // another name of the same object
		n.names[i] = n.names[r.IntN(len(n.names))]
	}
}

func flipOne(r *rand.Rand, name string) string {
	b := []byte(name)
	for range 4 {
		j := 1 + r.IntN(max(1, len(b)-2))
		if c := b[j]; c >= 'a' && c <= 'z' {
			b[j] = c - 32
			break
		}
	}
	return string(b)
}

func clone(n *node) *node {
	c := &node{kind: n.kind, raw: n.raw, names: append([]string(nil), n.names...)}
	for _, m := range n.members {
		c.members = append(c.members, clone(m))
	}
	return c
}

// BenchmarkMessageDecode decodes seed messages as the gateway does, with
// the generated decoders and without: a plain chat message (the smallest
// seed) and the rich one with every kind of component (the largest).
func BenchmarkMessageDecode(b *testing.B) {
	seeds := messageSeeds(b)
	plain, rich := seeds[0], seeds[0]
	for _, s := range seeds {
		if len(s) < len(plain) {
			plain = s
		}
		if len(s) > len(rich) {
			rich = s
		}
	}
	for _, in := range []struct {
		name string
		data []byte
	}{{"plain", plain}, {"rich", rich}} {
		for _, gen := range []bool{true, false} {
			b.Run(in.name+"/"+map[bool]string{true: "generated", false: "reflective"}[gen], func(b *testing.B) {
				genDecoders = gen
				defer func() { genDecoders = true }()
				b.SetBytes(int64(len(in.data)))
				b.ReportAllocs()
				for b.Loop() {
					var m Message
					if err := jsonv2.Unmarshal(in.data, &m, v1Options); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
