package reality

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"falafel/internal/config"
	"falafel/internal/secrets"
	"falafel/internal/transport"
	"falafel/internal/xray"
)

// nopRWC is a minimal io.ReadWriteCloser used as a successful dial result.
type nopRWC struct{}

func (nopRWC) Read([]byte) (int, error)    { return 0, io.EOF }
func (nopRWC) Write(p []byte) (int, error) { return len(p), nil }
func (nopRWC) Close() error                { return nil }

// fakeEngine implements xray.Engine without touching xray-core.
type fakeEngine struct {
	mu      sync.Mutex
	dialed  int
	closed  bool
	dialErr error
}

func (f *fakeEngine) DialTarget(ctx context.Context, host string, port int) (io.ReadWriteCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, errors.New("engine closed")
	}
	f.dialed++
	if f.dialErr != nil {
		return nil, f.dialErr
	}
	return nopRWC{}, nil
}

func (f *fakeEngine) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeEngine) Mode() string { return "fake" }

func sampleConfig() config.RealityProfile {
	return config.RealityProfile{
		Base: config.RealityBase{
			Server:       "reality.example.com",
			Port:         443,
			SNI:          "www.example.com",
			UUIDEnv:      "FAKE_UUID",
			PublicKeyEnv: "FAKE_PUB",
			ShortIDEnv:   "FAKE_SID",
			Flow:         "xtls-rprx-vision",
		},
	}
}

func sampleSecrets() (secrets.Secret, secrets.Secret, secrets.Secret) {
	return secrets.FromValue("FAKE_UUID", "00000000-0000-0000-0000-000000000000"),
		secrets.FromValue("FAKE_PUB", "exampleBase64Pub"),
		secrets.FromValue("FAKE_SID", "abcd")
}

func TestDialer_LazyStartHappensOnce(t *testing.T) {
	cfg := sampleConfig()
	uuid, pub, sid := sampleSecrets()
	var starts atomic.Int32
	fake := &fakeEngine{}
	start := func(conf []byte) (xray.Engine, error) {
		starts.Add(1)
		return fake, nil
	}
	d, err := newWithStart(cfg, uuid, pub, sid, start)
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	if starts.Load() != 0 {
		t.Fatalf("expected engine not yet started, got %d", starts.Load())
	}
	if mode := d.Mode(); mode != "uninitialised" {
		t.Fatalf("expected uninitialised mode before first dial, got %q", mode)
	}
	for i := 0; i < 3; i++ {
		if _, err := d.DialStream(context.Background(), transport.Target{Host: "x", Port: 1}); err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
	}
	if got := starts.Load(); got != 1 {
		t.Fatalf("expected exactly one start, got %d", got)
	}
	if mode := d.Mode(); mode != "fake" {
		t.Fatalf("expected fake mode after start, got %q", mode)
	}
}

func TestDialer_ConcurrentFirstDialIsSafe(t *testing.T) {
	cfg := sampleConfig()
	uuid, pub, sid := sampleSecrets()
	var starts atomic.Int32
	fake := &fakeEngine{}
	start := func(conf []byte) (xray.Engine, error) {
		starts.Add(1)
		return fake, nil
	}
	d, err := newWithStart(cfg, uuid, pub, sid, start)
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	const N = 32
	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() {
			defer wg.Done()
			if _, err := d.DialStream(context.Background(), transport.Target{Host: "x", Port: 1}); err != nil {
				t.Errorf("dial: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := starts.Load(); got != 1 {
		t.Fatalf("expected exactly one start under concurrent first dial, got %d", got)
	}
}

func TestDialer_StartErrorIsCachedAcrossCalls(t *testing.T) {
	cfg := sampleConfig()
	uuid, pub, sid := sampleSecrets()
	start := func(conf []byte) (xray.Engine, error) {
		return nil, errors.New("engine boom")
	}
	d, err := newWithStart(cfg, uuid, pub, sid, start)
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	for i := 0; i < 3; i++ {
		_, err := d.DialStream(context.Background(), transport.Target{Host: "x", Port: 1})
		if err == nil {
			t.Fatalf("attempt %d: expected start error", i)
		}
	}
}

func TestDialer_CloseBeforeFirstDialRejectsDials(t *testing.T) {
	cfg := sampleConfig()
	uuid, pub, sid := sampleSecrets()
	var starts atomic.Int32
	fake := &fakeEngine{}
	start := func(conf []byte) (xray.Engine, error) {
		starts.Add(1)
		return fake, nil
	}
	d, err := newWithStart(cfg, uuid, pub, sid, start)
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := d.DialStream(context.Background(), transport.Target{Host: "x", Port: 1}); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed, got %v", err)
	}
	if got := starts.Load(); got != 0 {
		t.Fatalf("expected engine never started after close-before-dial, got %d starts", got)
	}
}

func TestDialer_CloseAfterStartReleasesEngine(t *testing.T) {
	cfg := sampleConfig()
	uuid, pub, sid := sampleSecrets()
	fake := &fakeEngine{}
	start := func(conf []byte) (xray.Engine, error) { return fake, nil }
	d, err := newWithStart(cfg, uuid, pub, sid, start)
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	if _, err := d.DialStream(context.Background(), transport.Target{Host: "x", Port: 1}); err != nil {
		t.Fatalf("first dial: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	fake.mu.Lock()
	closed := fake.closed
	fake.mu.Unlock()
	if !closed {
		t.Fatalf("expected engine closed after Close")
	}
	if _, err := d.DialStream(context.Background(), transport.Target{Host: "x", Port: 1}); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed after Close, got %v", err)
	}
}
