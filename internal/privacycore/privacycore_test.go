package privacycore

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

func testKeys(t *testing.T) SessionKeys {
	t.Helper()
	keys, err := DeriveSessionKeys([]byte("01234567890123456789012345678901"), "k1", "session-1", "telebridge", "stream")
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestFrameEncodeDecodeAEAD(t *testing.T) {
	keys := testKeys(t)
	codec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	tracking, err := NewTrackingID()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := codec.Seal(Frame{Type: FrameData, Sequence: 7, TrackingID: tracking, Payload: []byte("hello")})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := codec.Open(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Type != FrameData || opened.Sequence != 7 || string(opened.Payload) != "hello" {
		t.Fatalf("unexpected frame: %#v", opened)
	}
}

func TestWrongKeyAndAssociatedDataRejected(t *testing.T) {
	keys := testKeys(t)
	codec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	tracking, _ := NewTrackingID()
	encoded, err := codec.Seal(Frame{Type: FrameData, Sequence: 1, TrackingID: tracking, Payload: []byte("secret")})
	if err != nil {
		t.Fatal(err)
	}
	otherKeys, err := DeriveSessionKeys([]byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), "k1", "session-1", "telebridge", "stream")
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewCodec(otherKeys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Open(encoded); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected auth failure for wrong key, got %v", err)
	}
	encoded[5] = byte(FramePAD)
	if _, err := codec.Open(encoded); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected auth failure for tampered AD, got %v", err)
	}
}

func TestIssuedAtAndTrackingIDAreAuthenticated(t *testing.T) {
	keys := testKeys(t)
	codec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	tracking, _ := NewTrackingID()
	encoded, err := codec.Seal(Frame{Type: FrameData, Sequence: 1, TrackingID: tracking, IssuedAt: time.Now().UTC(), Payload: []byte("secret")})
	if err != nil {
		t.Fatal(err)
	}
	tamperedTimestamp := append([]byte(nil), encoded...)
	tamperedTimestamp[25] ^= 0x01
	if _, err := codec.Open(tamperedTimestamp); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected auth failure for tampered issued_at, got %v", err)
	}
	tamperedTracking := append([]byte(nil), encoded...)
	tamperedTracking[26] ^= 0x01
	if _, err := codec.Open(tamperedTracking); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected auth failure for tampered tracking id, got %v", err)
	}
}

func TestDirectionNonceSaltsAreDerivedAndDistinct(t *testing.T) {
	keys := testKeys(t)
	if len(keys.ClientToServerNonce) != 4 || len(keys.ServerToClientNonce) != 4 {
		t.Fatalf("unexpected nonce salt lengths: %d/%d", len(keys.ClientToServerNonce), len(keys.ServerToClientNonce))
	}
	if bytes.Equal(keys.ClientToServerNonce, keys.ServerToClientNonce) {
		t.Fatal("direction nonce salts must differ")
	}
	if bytes.Equal(Nonce(keys.ClientToServerNonce, 1), Nonce(keys.ServerToClientNonce, 1)) {
		t.Fatal("direction nonces must differ for same sequence")
	}
}

func TestTamperedHeaderAndCiphertextRejected(t *testing.T) {
	keys := testKeys(t)
	codec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	tracking, _ := NewTrackingID()
	encoded, err := codec.Seal(Frame{Type: FrameData, Sequence: 1, TrackingID: tracking, Payload: []byte("secret")})
	if err != nil {
		t.Fatal(err)
	}
	badHeader := append([]byte(nil), encoded...)
	badHeader[0] = 'x'
	if _, err := codec.Open(badHeader); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("expected unsupported version, got %v", err)
	}
	badCT := append([]byte(nil), encoded...)
	badCT[len(badCT)-1] ^= 0xff
	if _, err := codec.Open(badCT); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected auth failure, got %v", err)
	}
	badReserved := append([]byte(nil), encoded...)
	badReserved[42] = 1
	if _, err := codec.Open(badReserved); !errors.Is(err, ErrProtocol) {
		t.Fatalf("expected protocol failure for reserved header bytes, got %v", err)
	}
}

func TestReplayGuardRejectsExpiredFutureDuplicateAndClosedData(t *testing.T) {
	cfg := DefaultConfig().Replay
	cfg.Window = time.Minute
	guard := NewReplayGuard(cfg)
	tracking, _ := NewTrackingID()
	now := time.Now().UTC()
	expired := Frame{Type: FrameData, Sequence: 1, TrackingID: tracking, IssuedAt: now.Add(-2 * time.Minute)}
	if err := guard.Check(expired, now, 10*time.Second); !errors.Is(err, ErrExpired) {
		t.Fatalf("expected expired, got %v", err)
	}
	future := Frame{Type: FrameData, Sequence: 2, TrackingID: tracking, IssuedAt: now.Add(time.Minute)}
	if err := guard.Check(future, now, 10*time.Second); !errors.Is(err, ErrFuture) {
		t.Fatalf("expected future, got %v", err)
	}
	okTracking, _ := NewTrackingID()
	ok := Frame{Type: FrameData, Sequence: 3, TrackingID: okTracking, IssuedAt: now}
	if err := guard.Check(ok, now, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := guard.Check(ok, now, 10*time.Second); !errors.Is(err, ErrReplay) {
		t.Fatalf("expected replay, got %v", err)
	}
	closeTracking, _ := NewTrackingID()
	if err := guard.Check(Frame{Type: FrameClose, Sequence: 4, TrackingID: closeTracking, IssuedAt: now}, now, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	dataTracking, _ := NewTrackingID()
	if err := guard.Check(Frame{Type: FrameData, Sequence: 5, TrackingID: dataTracking, IssuedAt: now}, now, 10*time.Second); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected closed, got %v", err)
	}
}

func TestReaderDiscardsPADAndCOVERAndDeliversDATA(t *testing.T) {
	keys := testKeys(t)
	writeCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	readCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	writer := NewWriter(&wire, writeCodec)
	if err := writer.WriteFrame(FramePAD, []byte("pad")); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteFrame(FrameCover, []byte("cover")); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	reader := NewReader(&wire, readCodec, NewReplayGuard(DefaultConfig().Replay))
	buf := make([]byte, 16)
	n, err := reader.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if string(buf[:n]) != "payload" {
		t.Fatalf("unexpected payload %q", string(buf[:n]))
	}
}

func TestStreamPairTransfersData(t *testing.T) {
	opts := StreamOptions{KeyID: "k1", SessionID: "s1", Profile: "telebridge", Purpose: "stream", Replay: DefaultConfig().Replay}
	client, server, err := NewTestStreamPair([]byte("01234567890123456789012345678901"), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		_, err := client.Write([]byte("abc"))
		done <- err
	}()
	buf := make([]byte, 3)
	if _, err := io.ReadFull(server, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "abc" {
		t.Fatalf("got %q", string(buf))
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestShapingWriterAutomaticallyEmitsPAD(t *testing.T) {
	keys := testKeys(t)
	writeCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	readCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Padding.Enabled = true
	cfg.Padding.MinPad = 8
	cfg.Padding.MaxPad = 8
	cfg.Padding.MaxOverheadRatio = 1
	var wire bytes.Buffer
	writer := NewShapingWriter(context.Background(), &wire, writeCodec, cfg)
	if _, err := writer.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	data, err := readCodec.ReadFrame(&wire)
	if err != nil {
		t.Fatal(err)
	}
	if data.Type != FrameData || string(data.Payload) != "payload" {
		t.Fatalf("unexpected data frame: %#v", data)
	}
	pad, err := readCodec.ReadFrame(&wire)
	if err != nil {
		t.Fatal(err)
	}
	if pad.Type != FramePAD || len(pad.Payload) != 8 {
		t.Fatalf("expected automatic 8-byte PAD, got type=%v len=%d", pad.Type, len(pad.Payload))
	}
}

func TestShapingWriterUsesJitterScheduler(t *testing.T) {
	keys := testKeys(t)
	codec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Timing.Enabled = true
	cfg.Timing.MinDelay = 10 * time.Millisecond
	cfg.Timing.MaxDelay = 20 * time.Millisecond
	cfg.Timing.MaxQueueBytes = 1024
	sink := newChannelWriter()
	writer := NewShapingWriter(context.Background(), sink, codec, cfg)
	defer writer.MarkClosed()
	start := time.Now()
	if _, err := writer.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.ch:
		if elapsed := time.Since(start); elapsed < cfg.Timing.MinDelay {
			t.Fatalf("jitter scheduler did not delay frame: %s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduled write did not reach sink")
	}
}

func TestConcurrentDataAndCoverWithoutSchedulerDoNotCorruptStream(t *testing.T) {
	keys := testKeys(t)
	writeCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	readCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	var wire bytes.Buffer
	writer := NewShapingWriter(context.Background(), &wire, writeCodec, cfg)

	const dataFrames = 64
	const coverFrames = 64
	var wg sync.WaitGroup
	errs := make(chan error, dataFrames+coverFrames)
	for i := 0; i < dataFrames; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- writer.WriteFrame(FrameData, []byte("data"))
		}()
	}
	for i := 0; i < coverFrames; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- writer.WriteFrame(FrameCover, []byte("cover"))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	reader := bytes.NewReader(wire.Bytes())
	seen := 0
	for reader.Len() > 0 {
		frame, err := readCodec.ReadFrame(reader)
		if err != nil {
			t.Fatalf("frame %d did not decode: %v", seen, err)
		}
		if frame.Sequence != uint64(seen) {
			t.Fatalf("sequence order mismatch: got %d want %d", frame.Sequence, seen)
		}
		if frame.Type != FrameData && frame.Type != FrameCover {
			t.Fatalf("unexpected frame type %v", frame.Type)
		}
		seen++
	}
	if seen != dataFrames+coverFrames {
		t.Fatalf("decoded %d frames, want %d", seen, dataFrames+coverFrames)
	}
}

func TestManyConcurrentWriteFrameCallsRemainDecodableInOrder(t *testing.T) {
	keys := testKeys(t)
	writeCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	readCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	writer := NewWriter(&wire, writeCodec)

	const frames = 200
	var wg sync.WaitGroup
	errs := make(chan error, frames)
	for i := 0; i < frames; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- writer.WriteFrame(FrameData, []byte("x"))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	reader := bytes.NewReader(wire.Bytes())
	for i := 0; i < frames; i++ {
		frame, err := readCodec.ReadFrame(reader)
		if err != nil {
			t.Fatalf("frame %d did not decode: %v", i, err)
		}
		if frame.Sequence != uint64(i) {
			t.Fatalf("sequence order mismatch: got %d want %d", frame.Sequence, i)
		}
	}
	if reader.Len() != 0 {
		t.Fatalf("unexpected trailing bytes: %d", reader.Len())
	}
}

func TestCoverEnabledWithoutTimingDoesNotCorruptStream(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cover.Enabled = true
	cfg.Cover.AllowCoverWithoutPadding = true
	cfg.Cover.Probability = 1
	cfg.Cover.MinInterval = time.Millisecond
	cfg.Cover.MaxInterval = time.Millisecond
	cfg.Timing.Enabled = false
	opts := StreamOptions{KeyID: "k1", SessionID: "s-cover-no-timing", Profile: "telebridge", Purpose: "stream", Replay: DefaultConfig().Replay, Config: cfg}
	client, server, err := NewTestStreamPair([]byte("01234567890123456789012345678901"), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer server.Close()

	payload := []byte("hello-through-cover")
	writeDone := make(chan error, 1)
	go func() {
		_, err := client.Write(payload)
		writeDone <- err
	}()

	readDone := make(chan error, 1)
	go func() {
		buf := make([]byte, len(payload))
		if _, err := io.ReadFull(server, buf); err != nil {
			readDone <- err
			return
		}
		if !bytes.Equal(buf, payload) {
			readDone <- errors.New("payload changed")
			return
		}
		readDone <- nil
	}()

	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("write failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("write blocked")
	}
	select {
	case err := <-readDone:
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("read blocked")
	}
}

func TestWriterCloseWithSchedulerWaitsForFrameCloseDelivery(t *testing.T) {
	keys := testKeys(t)
	codec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	readCodec, err := NewCodec(keys, ClientToServer)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Timing.Enabled = true
	cfg.Timing.MinDelay = 10 * time.Millisecond
	cfg.Timing.MaxDelay = 10 * time.Millisecond
	cfg.Timing.MaxQueueBytes = 1024
	cfg.Timing.BypassControlFrames = boolPtr(false)
	sink := newChannelWriter()
	writer := NewShapingWriter(context.Background(), sink, codec, cfg)
	defer writer.MarkClosed()

	start := time.Now()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < cfg.Timing.MinDelay {
		t.Fatalf("Close returned before scheduled delivery: %s", elapsed)
	}

	select {
	case encoded := <-sink.ch:
		frame, err := readCodec.Open(encoded)
		if err != nil {
			t.Fatal(err)
		}
		if frame.Type != FrameClose {
			t.Fatalf("expected close frame, got %v", frame.Type)
		}
	default:
		t.Fatal("Close returned before close frame reached raw writer")
	}
}

func TestSchedulerCloseWhileDelayedIsSafe(t *testing.T) {
	cfg := DefaultConfig().Timing
	cfg.Enabled = true
	cfg.MinDelay = 50 * time.Millisecond
	cfg.MaxDelay = 50 * time.Millisecond
	s := NewScheduler(cfg)
	if err := s.Enqueue(context.Background(), ScheduledFrame{Type: FrameData, Payload: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	select {
	case _, ok := <-s.Frames():
		if ok {
			t.Fatal("expected closed frames channel")
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not close")
	}
}

func TestScheduledWriteUnblocksOnStreamClose(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Timing.Enabled = true
	cfg.Timing.MinDelay = 200 * time.Millisecond
	cfg.Timing.MaxDelay = 200 * time.Millisecond
	cfg.Timing.MaxQueueBytes = 1
	opts := StreamOptions{KeyID: "k1", SessionID: "s-close", Profile: "telebridge", Purpose: "stream", Replay: DefaultConfig().Replay, Config: cfg}
	client, server, err := NewTestStreamPair([]byte("01234567890123456789012345678901"), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	go io.Copy(io.Discard, server)
	if _, err := client.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := client.Write([]byte("b"))
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	_ = client.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected blocked scheduled write to return an error after close")
		}
	case <-time.After(time.Second):
		t.Fatal("scheduled write did not unblock after stream close")
	}
}

func TestSchedulerQueueFullRespectsContextCancellation(t *testing.T) {
	cfg := DefaultConfig().Timing
	cfg.Enabled = true
	cfg.MinDelay = 200 * time.Millisecond
	cfg.MaxDelay = 200 * time.Millisecond
	cfg.MaxQueueBytes = 1
	s := NewScheduler(cfg)
	defer s.Close()
	if err := s.Enqueue(context.Background(), ScheduledFrame{Type: FrameData, Payload: []byte("a")}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Enqueue(ctx, ScheduledFrame{Type: FrameData, Payload: []byte("b")}); err == nil {
		t.Fatal("expected context cancellation while queue is full")
	}
}

func TestCloseWriteStopsCoverLoopAndScheduler(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cover.Enabled = true
	cfg.Cover.AllowCoverWithoutPadding = true
	cfg.Cover.Probability = 1
	cfg.Cover.MinInterval = time.Millisecond
	cfg.Cover.MaxInterval = time.Millisecond
	cfg.Timing.Enabled = true
	cfg.Timing.MinDelay = 5 * time.Millisecond
	cfg.Timing.MaxDelay = 5 * time.Millisecond
	opts := StreamOptions{KeyID: "k1", SessionID: "s-cover", Profile: "telebridge", Purpose: "stream", Replay: DefaultConfig().Replay, Config: cfg}
	client, server, err := NewTestStreamPair([]byte("01234567890123456789012345678901"), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer server.Close()
	go io.Copy(io.Discard, server)
	done := make(chan error, 1)
	go func() { done <- client.CloseWrite() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("close write: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("CloseWrite did not stop cover/scheduler promptly")
	}
}

func TestTimingBypassControlFramesExplicitFalseSurvivesDefaults(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Timing.BypassControlFrames = boolPtr(false)
	cfg.ApplyDefaults()
	if cfg.Timing.EffectiveBypassControlFrames() {
		t.Fatal("explicit bypass_control_frames=false must not be overridden")
	}
}

func TestSchedulerJitterAndCancellation(t *testing.T) {
	cfg := DefaultConfig().Timing
	cfg.Enabled = true
	cfg.MinDelay = 10 * time.Millisecond
	cfg.MaxDelay = 20 * time.Millisecond
	s := NewScheduler(cfg)
	defer s.Close()
	start := time.Now()
	if err := s.Enqueue(context.Background(), ScheduledFrame{Type: FrameData, Payload: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Frames():
		elapsed := time.Since(start)
		if elapsed < cfg.MinDelay || elapsed > 150*time.Millisecond {
			t.Fatalf("jitter outside expected range: %s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not deliver")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Enqueue(ctx, ScheduledFrame{Type: FrameData, Payload: []byte("x")}); err == nil {
		t.Fatal("expected cancellation/backpressure error")
	}
}

func TestNoJitterWhenDisabled(t *testing.T) {
	s := NewScheduler(TimingConfig{Enabled: false, MaxQueueBytes: 1024})
	defer s.Close()
	start := time.Now()
	if err := s.Enqueue(context.Background(), ScheduledFrame{Type: FrameData, Payload: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Frames():
		if time.Since(start) > 50*time.Millisecond {
			t.Fatal("disabled jitter delayed frame")
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not deliver")
	}
}

func TestPaddingOverheadBounded(t *testing.T) {
	p := NewPaddingPolicy(PaddingConfig{Enabled: true, MinPad: 0, MaxPad: 512, MaxOverheadRatio: 0.15})
	for i := 0; i < 50; i++ {
		pad, err := p.Generate(1000)
		if err != nil {
			t.Fatal(err)
		}
		if len(pad) > 150 {
			t.Fatalf("padding exceeded overhead bound: %d", len(pad))
		}
	}
}

func TestSafeLabelsRemoveForbiddenFields(t *testing.T) {
	labels := SafeLabels(map[string]string{"profile": "telebridge", "target_host": "example.com", "token": "secret"})
	if _, ok := labels["target_host"]; ok {
		t.Fatal("target_host label survived")
	}
	if _, ok := labels["token"]; ok {
		t.Fatal("token label survived")
	}
	if labels["profile"] != "telebridge" {
		t.Fatal("safe label lost")
	}
}

type channelWriter struct {
	ch chan []byte
}

func newChannelWriter() *channelWriter {
	return &channelWriter{ch: make(chan []byte, 8)}
}

func (w *channelWriter) Write(p []byte) (int, error) {
	cp := append([]byte(nil), p...)
	w.ch <- cp
	return len(p), nil
}
