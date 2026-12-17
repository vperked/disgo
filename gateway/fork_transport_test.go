package gateway

import (
	"bytes"
	"compress/zlib"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/klauspost/compress/zstd"
)

var transportFrames = []string{
	`{"op":10,"d":{"heartbeat_interval":41250}}`,
	`{"t":"MESSAGE_DELETE","s":1,"op":0,"d":{"id":"5","channel_id":"4","guild_id":"3"}}`,
	`{"op":11}`,
	`{"t":"MESSAGE_DELETE","s":2,"op":0,"d":{"id":"6","channel_id":"4","guild_id":"3","pad":"` + strings.Repeat("x", 70000) + `"}}`,
	`{"t":"MESSAGE_DELETE","s":3,"op":0,"d":{"id":"7","channel_id":"4","guild_id":"3"}}`,
}

// serve starts a websocket server that sends each of msgs as a binary
// message, and returns a client connection to it.
func serve(t *testing.T, msgs [][]byte) *websocket.Conn {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for _, m := range msgs {
			if err := c.WriteMessage(websocket.BinaryMessage, m); err != nil {
				return
			}
		}
		_, _, _ = c.ReadMessage() // wait for the client to hang up
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func receiveAll(t *testing.T, tr transport) {
	t.Helper()
	for i, f := range transportFrames {
		m, err := tr.ReceiveMessage()
		if err != nil || m == nil {
			t.Fatalf("frame %d: %v %v", i, m, err)
		}
		var want Message
		if err := want.UnmarshalJSON([]byte(f)); err != nil {
			t.Fatal(err)
		}
		if m.Op != want.Op || m.S != want.S || m.T != want.T {
			t.Errorf("frame %d: op %d s %d t %q, want op %d s %d t %q", i, m.Op, m.S, m.T, want.Op, want.S, want.T)
		}
	}
}

// zstd-stream: one websocket message per frame, one stream for all.
func TestZstdStreamTransport(t *testing.T) {
	var out bytes.Buffer
	enc, _ := zstd.NewWriter(&out)
	var msgs [][]byte
	for _, f := range transportFrames {
		_, _ = enc.Write([]byte(f))
		_ = enc.Flush()
		msgs = append(msgs, bytes.Clone(out.Bytes()))
		out.Reset()
	}
	receiveAll(t, newTransport(CompressionZstdStream, serve(t, msgs), slog.Default(), false))
}

// zlib-stream: a frame may span several websocket messages, and ends with
// the sync flush marker.
func TestZlibStreamTransport(t *testing.T) {
	var out bytes.Buffer
	zw := zlib.NewWriter(&out)
	var msgs [][]byte
	for _, f := range transportFrames {
		_, _ = zw.Write([]byte(f))
		_ = zw.Flush()
		b := bytes.Clone(out.Bytes())
		out.Reset()
		// Split each frame over several messages (long ones every 1000
		// bytes, and a 7-byte last piece); the marker always ends the
		// frame's last message, as Discord sends it.
		for len(b) > 1000 {
			msgs = append(msgs, b[:1000])
			b = b[1000:]
		}
		if len(b) > 8 {
			msgs = append(msgs, b[:len(b)-7], b[len(b)-7:])
		} else {
			msgs = append(msgs, b)
		}
	}
	receiveAll(t, newTransport(CompressionZlibStream, serve(t, msgs), slog.Default(), false))
}
