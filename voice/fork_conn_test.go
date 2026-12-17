package voice

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/disgoorg/godave"
	"github.com/disgoorg/snowflake/v2"
	"github.com/gorilla/websocket"

	"github.com/disgoorg/disgo/discord"
	botgateway "github.com/disgoorg/disgo/gateway"
)

// recordingGateway is a voice gateway that records what it is asked to do.
type recordingGateway struct {
	mu     sync.Mutex
	closes int
	opened []State
	sent   []GatewayMessageData
}

func (*recordingGateway) SSRC() uint32 { return 77 }

func (g *recordingGateway) Open(_ context.Context, state State) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.opened = append(g.opened, state)
	return nil
}

func (g *recordingGateway) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closes++
}

func (*recordingGateway) CloseWithCode(int, string) {}
func (*recordingGateway) Status() Status            { return StatusReady }
func (*recordingGateway) Latency() time.Duration    { return 0 }

func (g *recordingGateway) Send(_ context.Context, _ Opcode, d GatewayMessageData) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sent = append(g.sent, d)
	return nil
}

func (g *recordingGateway) counts() (closes, opened int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closes, len(g.opened)
}

// testConn is a conn in channel 3 of guild 1 with a finished voice session.
// It records voice state updates sent to the main gateway; one with a
// channel completes Open, as Discord's answer would.
type testConn struct {
	*connImpl
	gateway *recordingGateway
	udp     *udpConnStub

	mu      sync.Mutex
	updates []*snowflake.ID
	removed bool
}

func newMoveTestConn(t *testing.T) *testConn {
	t.Helper()
	old := handshakeWait
	handshakeWait = 50 * time.Millisecond
	t.Cleanup(func() { handshakeWait = old })

	tc := &testConn{gateway: &recordingGateway{}, udp: &udpConnStub{}}
	tc.connImpl = &connImpl{
		config:  testConnConfig(),
		state:   State{GuildID: 1, UserID: 2, ChannelID: 3, SessionID: "s", Token: "t", Endpoint: "e.discord.media"},
		gateway: tc.gateway,
		udp:     tc.udp,
		dave:    godave.NewNoopSession(slog.New(slog.DiscardHandler), "", nil),
		ssrcs:   map[uint32]snowflake.ID{},
	}
	tc.voiceStateUpdateFunc = func(_ context.Context, _ snowflake.ID, channelID *snowflake.ID, _ bool, _ bool) error {
		tc.mu.Lock()
		tc.updates = append(tc.updates, channelID)
		tc.mu.Unlock()
		if channelID != nil {
			go func() {
				time.Sleep(time.Millisecond)
				if f := tc.openedFunc; f != nil {
					f()
				}
			}()
		}
		return nil
	}
	tc.removeConnFunc = func() {
		tc.mu.Lock()
		tc.removed = true
		tc.mu.Unlock()
	}
	tc.audioReady.Store(true)
	return tc
}

func (tc *testConn) snapshot() (updates []*snowflake.ID, removed bool) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return append([]*snowflake.ID(nil), tc.updates...), tc.removed
}

func ptr(id snowflake.ID) *snowflake.ID { return &id }

func closeErr(code GatewayCloseEventCode) error {
	return &websocket.CloseError{Code: code.Code}
}

// Moved to another channel: the old voice session is closed and a new one
// opens for the new channel once both updates arrive. Upstream kept the old
// one, so opening failed ("already connected") and the bot went silent.
func TestMoveOpensNewSession(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.HandleVoiceStateUpdate(botgateway.EventVoiceStateUpdate{VoiceState: discord.VoiceState{GuildID: 1, UserID: 2, ChannelID: ptr(4), SessionID: "s2"}})
	if closes, _ := tc.gateway.counts(); closes != 1 || tc.udp.closeCalls != 1 {
		t.Fatalf("old session: %d gateway closes, %d udp closes, want 1 and 1", closes, tc.udp.closeCalls)
	}
	if tc.readyForAudio() {
		t.Fatal("audio still marked ready after the move")
	}
	endpoint := "new.discord.media"
	tc.HandleVoiceServerUpdate(botgateway.EventVoiceServerUpdate{GuildID: 1, Token: "t2", Endpoint: &endpoint})
	time.Sleep(20 * time.Millisecond)
	tc.gateway.mu.Lock()
	opened := append([]State(nil), tc.gateway.opened...)
	tc.gateway.mu.Unlock()
	if len(opened) != 1 || opened[0].ChannelID != 4 || opened[0].Endpoint != endpoint || opened[0].SessionID != "s2" {
		t.Fatalf("opened %+v, want one session in channel 4", opened)
	}
	tc.handleMessage(tc.gateway, OpcodeSessionDescription, 0, GatewayMessageDataSessionDescription{Mode: EncryptionModeAEADXChaCha20Poly1305RTPSize, SecretKey: make([]byte, 32)})
	time.Sleep(2 * handshakeWait)
	if updates, removed := tc.snapshot(); len(updates) != 0 || removed {
		t.Fatalf("after the new session: updates %v, removed %v; want none", updates, removed)
	}
	if !tc.readyForAudio() {
		t.Fatal("audio not ready after the new session")
	}
}

// A 4014 close followed by the main gateway's "no channel" closes the conn,
// once, and nothing reconnects later.
func TestDisconnectedCloseThenLeave(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.handleGatewayClose(tc.gateway, closeErr(GatewayCloseEventCodeDisconnected))
	if updates, removed := tc.snapshot(); len(updates) != 0 || removed {
		t.Fatalf("closed at once on 4014: updates %v, removed %v", updates, removed)
	}
	tc.HandleVoiceStateUpdate(botgateway.EventVoiceStateUpdate{VoiceState: discord.VoiceState{GuildID: 1, UserID: 2}})
	time.Sleep(3 * handshakeWait)
	if updates, removed := tc.snapshot(); len(updates) != 0 || !removed {
		t.Fatalf("after leaving: updates %v, removed %v; want none and removed", updates, removed)
	}
	// A late close from the old session changes nothing.
	tc.handleGatewayClose(tc.gateway, closeErr(GatewayCloseEventCodeSessionNoLongerValid))
	if updates, _ := tc.snapshot(); len(updates) != 0 {
		t.Fatalf("reconnected after leaving: %v", updates)
	}
}

// A 4022 close with no voice state update after it: the conn connects anew
// in its channel after handshakeWait, instead of leaving as upstream did.
func TestCallTerminatedReconnects(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.handleGatewayClose(tc.gateway, closeErr(GatewayCloseEventCodeCallTerminated))
	time.Sleep(3 * handshakeWait)
	updates, removed := tc.snapshot()
	if len(updates) != 1 || updates[0] == nil || *updates[0] != 3 || removed {
		t.Fatalf("updates %v, removed %v; want one rejoin of channel 3", updates, removed)
	}
	if tc.udp.closeCalls == 0 {
		t.Fatal("the old UDP conn was not closed")
	}
}

// A new session arriving within handshakeWait cancels the fallback.
func TestNewSessionCancelsReconnect(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.handleGatewayClose(tc.gateway, closeErr(GatewayCloseEventCodeDisconnected))
	tc.handleMessage(tc.gateway, OpcodeSessionDescription, 0, GatewayMessageDataSessionDescription{Mode: EncryptionModeAEADXChaCha20Poly1305RTPSize, SecretKey: make([]byte, 32)})
	time.Sleep(3 * handshakeWait)
	if updates, removed := tc.snapshot(); len(updates) != 0 || removed {
		t.Fatalf("updates %v, removed %v; want none", updates, removed)
	}
}

// Speaking is sent again on each new voice session.
func TestSpeakingRestoredOnNewSession(t *testing.T) {
	tc := newMoveTestConn(t)
	desc := GatewayMessageDataSessionDescription{Mode: EncryptionModeAEADXChaCha20Poly1305RTPSize, SecretKey: make([]byte, 32)}
	tc.handleMessage(tc.gateway, OpcodeSessionDescription, 0, desc)
	if len(tc.gateway.sent) != 0 {
		t.Fatalf("speaking sent before it was ever set: %v", tc.gateway.sent)
	}
	if err := tc.SetSpeaking(context.Background(), SpeakingFlagMicrophone); err != nil {
		t.Fatal(err)
	}
	tc.handleMessage(tc.gateway, OpcodeSessionDescription, 0, desc)
	tc.gateway.mu.Lock()
	defer tc.gateway.mu.Unlock()
	last, ok := tc.gateway.sent[len(tc.gateway.sent)-1].(GatewayMessageDataSpeaking)
	if len(tc.gateway.sent) != 2 || !ok || last.Speaking != SpeakingFlagMicrophone || last.SSRC != 77 {
		t.Fatalf("sent %v, want speaking (microphone, SSRC 77) again", tc.gateway.sent)
	}
}

// countingProvider hands out frames and counts them.
type countingProvider struct {
	frames atomic.Int64
	closed atomic.Bool
}

func (p *countingProvider) ProvideOpusFrame() ([]byte, error) {
	p.frames.Add(1)
	return []byte{1, 2, 3}, nil
}

func (p *countingProvider) Close() { p.closed.Store(true) }

// closedUDP fails every write as a closed socket does mid-reconnect.
type closedUDP struct{ udpConnStub }

func (*closedUDP) Write([]byte) (int, error) { return 0, net.ErrClosed }

func (*closedUDP) ReadPacket() (*Packet, error) { return nil, net.ErrClosed }

// The audio sender keeps going through a reconnect: writes to a closed UDP
// conn drop frames instead of closing it and its provider (upstream), and
// while the conn isn't ready no frames are pulled, so playback pauses.
func TestAudioSenderSurvivesReconnect(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.connImpl.udp = &closedUDP{}
	p := &countingProvider{}
	tc.SetOpusFrameProvider(p)
	defer tc.closeAudioLocked()

	time.Sleep(150 * time.Millisecond)
	if p.closed.Load() || p.frames.Load() < 3 {
		t.Fatalf("after failed writes: provider closed %v, %d frames pulled", p.closed.Load(), p.frames.Load())
	}
	tc.audioReady.Store(false)
	time.Sleep(40 * time.Millisecond)
	paused := p.frames.Load()
	time.Sleep(150 * time.Millisecond)
	if n := p.frames.Load(); n != paused {
		t.Fatalf("%d frames pulled while not ready", n-paused)
	}
	tc.audioReady.Store(true)
	time.Sleep(100 * time.Millisecond)
	if p.frames.Load() == paused {
		t.Fatal("sending didn't resume once ready")
	}
}

type nopReceiver struct{ closed atomic.Bool }

func (*nopReceiver) ReceiveOpusFrame(snowflake.ID, *Packet) error { return nil }
func (*nopReceiver) CleanupUser(snowflake.ID)                     {}
func (r *nopReceiver) Close()                                     { r.closed.Store(true) }

// The receiver waits out a closed UDP conn instead of closing for good.
func TestAudioReceiverSurvivesReconnect(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.connImpl.udp = &closedUDP{}
	r := &nopReceiver{}
	tc.SetOpusFrameReceiver(r)
	time.Sleep(100 * time.Millisecond)
	if r.closed.Load() {
		t.Fatal("receiver closed on a closed UDP conn")
	}
	tc.closeAudioLocked()
	if !r.closed.Load() {
		t.Fatal("receiver not closed with the conn")
	}
}

// Close right after Open, or before it, doesn't panic (upstream set the
// cancel func inside the goroutine).
func TestAudioLoopsCloseRightAway(t *testing.T) {
	tc := newMoveTestConn(t)
	tc.connImpl.udp = &closedUDP{} // the shared stub reads nil packets, which no real conn does
	for range 200 {
		s := NewAudioSender(slog.New(slog.DiscardHandler), &countingProvider{}, tc)
		s.Open()
		s.Close()
		r := NewAudioReceiver(slog.New(slog.DiscardHandler), &nopReceiver{}, tc)
		r.Open()
		r.Close()
	}
	NewAudioSender(slog.New(slog.DiscardHandler), &countingProvider{}, tc).Close()
	NewAudioReceiver(slog.New(slog.DiscardHandler), &nopReceiver{}, tc).Close()
}

// Writing or reading a UDP conn that was never opened is an error, not a
// nil-pointer panic.
func TestUDPBeforeOpen(t *testing.T) {
	u := NewUDPConn(godave.NewNoopSession(slog.New(slog.DiscardHandler), "", nil), func(uint32) snowflake.ID { return 0 })
	if _, err := u.Write([]byte{1}); err == nil {
		t.Fatal("write before open succeeded")
	}
	if _, err := u.ReadPacket(); err == nil {
		t.Fatal("read before open succeeded")
	}
	var _ io.Writer = u
}
