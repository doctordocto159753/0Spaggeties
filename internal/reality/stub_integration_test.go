//go:build !noxray

package reality

import (
	"encoding/json"
	"net"
	"sync"
	"testing"

	"falafel/internal/config"
	"falafel/internal/secrets"
	"falafel/internal/xray"
)

func sampleProfileForEmbeddedXray() config.RealityProfile {
	return config.RealityProfile{
		Base: config.RealityBase{
			Server:       "127.0.0.1",
			Port:         8443,
			SNI:          "example.internal",
			UUIDEnv:      "FAKE_UUID",
			PublicKeyEnv: "FAKE_PUB",
			ShortIDEnv:   "FAKE_SID",
			Flow:         "xtls-rprx-vision",
		},
		Advanced: config.RealityAdvanced{
			Xray: config.RealityXray{
				Fingerprint: "chrome",
				Network:     "tcp",
				Security:    "reality",
				Encryption:  "none",
			},
		},
	}
}

func sampleSecretsEmbedded() (secrets.Secret, secrets.Secret, secrets.Secret) {
	return secrets.FromValue(
			"FAKE_UUID",
			"00000000-0000-4000-8000-000000000055",
		),
		secrets.FromValue(
			"FAKE_PUB",
			"mD6WvbR7ZgQZwjbphBjeEEOVcdOIFN/QAS9O1xiIVps=",
		),
		secrets.FromValue(
			"FAKE_SID",
			"abcd1234abcd5678",
		)
}

func stubInboundPort(tb testing.TB, d *Dialer) int {
	tb.Helper()
	var root map[string]any
	if err := json.Unmarshal(d.conf, &root); err != nil {
		tb.Fatal(err)
	}
	in0 := root["inbounds"].([]any)[0].(map[string]any)
	return int(in0["port"].(float64))
}

func TestOccupied38447_DialerUsesDifferentStubPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:38447")
	if err != nil {
		t.Skipf("occupy 38447: %v", err)
	}
	defer ln.Close()

	cfg := sampleConfig()
	uuid, pub, sid := sampleSecrets()
	fake := &fakeEngine{}
	d, err := newWithStart(cfg, uuid, pub, sid, func(c []byte) (xray.Engine, error) {
		return fake, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	port := stubInboundPort(t, d)
	if port == 38447 {
		t.Fatalf("stub reused historical port while 38447 held: got %d", port)
	}
}

func TestOccupied38447_RealXrayStarts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:38447")
	if err != nil {
		t.Skipf("occupy 38447: %v", err)
	}
	defer ln.Close()

	cfg := sampleProfileForEmbeddedXray()
	uuid, pub, sid := sampleSecretsEmbedded()
	d, err := newWithStart(cfg, uuid, pub, sid, func(c []byte) (xray.Engine, error) {
		return &fakeEngine{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	eng, err := xray.StartEngine(d.conf)
	if err != nil {
		t.Fatalf("embedded xray: %v", err)
	}
	if err := eng.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestTwoEmbeddedXRayStartConcurrentlyWithoutBindError(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(2)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			defer wg.Done()
			cfg := sampleProfileForEmbeddedXray()
			uuid, pub, sid := sampleSecretsEmbedded()
			d, err := newWithStart(cfg, uuid, pub, sid, func(c []byte) (xray.Engine, error) {
				return &fakeEngine{}, nil
			})
			if err != nil {
				errs <- err
				return
			}
			eng, err := xray.StartEngine(d.conf)
			if err != nil {
				errs <- err
				return
			}
			errs <- eng.Close()
			_ = d.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent engine: %v", err)
		}
	}
}
