package voice

import (
	"context"
	"encoding/binary"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/disgoorg/godave"
	"github.com/disgoorg/snowflake/v2"
)

// discoveryServer answers IP discovery on a local UDP socket after
// ignoring the first drop requests, as a lossy network would. It returns
// its port and a count of the requests it got.
func discoveryServer(t *testing.T, drop int) (int, func() int) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	got := make(chan int, 64)
	go func() {
		buf := make([]byte, 74)
		for n := 1; ; n++ {
			_, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			got <- n
			if n <= drop {
				continue
			}
			rb := make([]byte, 74)
			binary.BigEndian.PutUint16(rb[0:2], 2)
			binary.BigEndian.PutUint16(rb[2:4], 70)
			copy(rb[4:8], buf[4:8])
			copy(rb[8:], "203.0.113.7")
			binary.BigEndian.PutUint16(rb[72:74], 50000)
			_, _ = pc.WriteTo(rb, addr)
		}
	}()
	count := func() int {
		n := 0
		for {
			select {
			case n = <-got:
			default:
				return n
			}
		}
	}
	return pc.LocalAddr().(*net.UDPAddr).Port, count
}

func newTestUDPConn() UDPConn {
	return NewUDPConn(godave.NewNoopSession(slog.New(slog.DiscardHandler), "", nil), func(uint32) snowflake.ID { return 0 })
}

// A lost discovery packet is sent again instead of failing the join after
// 5 seconds.
func TestIPDiscoveryResends(t *testing.T) {
	port, count := discoveryServer(t, 2)
	u := newTestUDPConn()
	defer u.Close()
	start := time.Now()
	ip, gotPort, err := u.Open(context.Background(), "127.0.0.1", port, 42)
	if err != nil {
		t.Fatal(err)
	}
	if ip != "203.0.113.7" || gotPort != 50000 {
		t.Fatalf("got %s:%d", ip, gotPort)
	}
	if n := count(); n != 3 {
		t.Fatalf("%d requests, want 3", n)
	}
	if took := time.Since(start); took > 3*DiscoveryResend {
		t.Fatalf("took %s", took)
	}
}

// With no answer at all it still gives up, by ctx's deadline.
func TestIPDiscoveryGivesUp(t *testing.T) {
	port, count := discoveryServer(t, 1000)
	u := newTestUDPConn()
	defer u.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := u.Open(ctx, "127.0.0.1", port, 42); err == nil {
		t.Fatal("no error")
	}
	if took := time.Since(start); took < time.Second || took > 2*time.Second {
		t.Fatalf("took %s", took)
	}
	if n := count(); n < 2 {
		t.Fatalf("%d requests, want it resent", n)
	}
}
