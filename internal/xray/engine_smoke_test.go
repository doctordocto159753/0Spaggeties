//go:build !noxray

package xray_test

import (
	"encoding/json"
	"net"
	"testing"

	"falafel/internal/xray"
)

func testSmokeFreedomMinimalJSON(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err.Error())
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	root := map[string]any{
		"log": map[string]any{"loglevel": "error"},
		"inbounds": []any{
			map[string]any{
				"listen": "127.0.0.1", "port": port, "protocol": "socks",
				"settings": map[string]any{"auth": "noauth", "udp": false},
			},
		},
		"outbounds": []any{map[string]any{"protocol": "freedom", "tag": "direct"}},
	}
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := xray.StartEngine(raw)
	if err != nil {
		t.Fatalf("StartEngine minimal: %v", err)
	}
	if err := eng.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestEmbeddedXraySmoke_FreedomConfigLoads(t *testing.T) {
	testSmokeFreedomMinimalJSON(t)
}

// TestStartEngine_FreedomMinimalJSON aliases the CTO release-gate regex
// -run 'TestStartEngine|TestRealityEngine' (freedom inbound JSON path).
func TestStartEngine_FreedomMinimalJSON(t *testing.T) {
	testSmokeFreedomMinimalJSON(t)
}

// TestEmbeddedXraySmoke_StartAndClose proves BuildRealityClientConfig JSON loads
// in embedded Xray-core. It rewrites only the SOCKS stub inbound to a unique
// loopback port to avoid clashes when tests run concurrently.
func testSmokeRealBuildStartStop(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("stub inbound listener: %v", err)
	}
	stubPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	opts := xray.RealityOptions{
		Server:          "127.0.0.1",
		Port:            8443,
		UUID:            "00000000-0000-4000-8000-000000000055",
		PublicKey:       "mD6WvbR7ZgQZwjbphBjeEEOVcdOIFN/QAS9O1xiIVps=",
		ShortID:         "abcd1234abcd5678",
		SNI:             "example.internal",
		Flow:            "xtls-rprx-vision",
		Fingerprint:     "chrome",
		Network:         "tcp",
		Security:        "reality",
		Encryption:      "none",
		StubInboundPort: stubPort,
	}
	conf, err := xray.BuildRealityClientConfig(opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	eng, err := xray.StartEngine(conf)
	if err != nil {
		t.Fatalf("StartEngine: %v\nconfig:\n%s", err, string(conf))
	}
	if err := eng.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestEmbeddedXraySmoke_StartAndClose(t *testing.T) {
	testSmokeRealBuildStartStop(t)
}

// TestStartEngine_RealityBuildSmoke aliases the CTO release-gate regex
// -run 'TestStartEngine|TestRealityEngine'.