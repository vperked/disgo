// Command forkcheck decodes every gateway frame in frames.jsonl and prints
// the result, field by field (unexported fields too). check.sh runs it
// against this fork and against upstream disgo and compares the two.
package main

import (
	"bufio"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/disgoorg/disgo/gateway"
)

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<24)
	n := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		n++
		var m gateway.Message
		err := m.UnmarshalJSON([]byte(line))
		var b strings.Builder
		fmt.Fprintf(&b, "frame %d: err=%v op=%d s=%d t=%q\n", n, err != nil, m.Op, m.S, m.T)
		if err == nil {
			dump(&b, reflect.ValueOf(&m.D).Elem(), 1)
		}
		fmt.Print(b.String())
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var timeType = reflect.TypeFor[time.Time]()

func dump(b *strings.Builder, v reflect.Value, depth int) {
	v = free(v)
	pad := strings.Repeat("  ", depth)
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			b.WriteString(pad + "nil\n")
			return
		}
		fmt.Fprintf(b, "%s%s\n", pad, v.Type())
		dump(b, v.Elem(), depth+1)
	case reflect.Struct:
		if v.Type() == timeType {
			t := reflect.NewAt(timeType, v.Addr().UnsafePointer()).Elem().Interface().(time.Time)
			fmt.Fprintf(b, "%stime %s\n", pad, t.UTC().Format(time.RFC3339Nano))
			return
		}
		fmt.Fprintf(b, "%s%s{\n", pad, v.Type())
		for i := range v.NumField() {
			fmt.Fprintf(b, "%s .%s:\n", pad, v.Type().Field(i).Name)
			dump(b, v.Field(i), depth+1)
		}
		b.WriteString(pad + "}\n")
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			b.WriteString(pad + "nil slice\n")
			return
		}
		if v.Type().Elem().Kind() == reflect.Uint8 {
			fmt.Fprintf(b, "%sbytes %q\n", pad, readable(v))
			return
		}
		fmt.Fprintf(b, "%s[%d]\n", pad, v.Len())
		for i := range v.Len() {
			dump(b, v.Index(i), depth+1)
		}
	case reflect.Map:
		if v.IsNil() {
			b.WriteString(pad + "nil map\n")
			return
		}
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return key(keys[i]) < key(keys[j]) })
		fmt.Fprintf(b, "%smap[%d]\n", pad, len(keys))
		for _, k := range keys {
			fmt.Fprintf(b, "%s key %s:\n", pad, key(k))
			dump(b, v.MapIndex(k), depth+1)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		fmt.Fprintf(b, "%s%s %d\n", pad, v.Type(), v.Int()) // raw: some String methods range over maps
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		fmt.Fprintf(b, "%s%s %d\n", pad, v.Type(), v.Uint())
	case reflect.String:
		fmt.Fprintf(b, "%s%s %q\n", pad, v.Type(), v.String())
	default:
		fmt.Fprintf(b, "%s%s %v\n", pad, v.Type(), readable(v))
	}
}

// free returns v readable and addressable, even when it came from an
// unexported field.
func free(v reflect.Value) reflect.Value {
	if v.CanAddr() {
		return reflect.NewAt(v.Type(), v.Addr().UnsafePointer()).Elem()
	}
	c := reflect.New(v.Type()).Elem()
	c.Set(v)
	return c
}

func readable(v reflect.Value) any { return free(v).Interface() }

func key(k reflect.Value) string {
	switch k.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fmt.Sprint(k.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fmt.Sprint(k.Uint())
	case reflect.String:
		return k.String()
	}
	return fmt.Sprint(readable(k))
}
