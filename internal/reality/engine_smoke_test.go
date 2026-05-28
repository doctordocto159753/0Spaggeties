//go:build !noxray

package reality_test

import (
	"net"
	"testing"

	"falafel/internal/xray"
)

// TestRealityEngine_EmbeddedXraySmoke ensures the REALITY builder output is accepted
// by embedded xray-core (same path used by lazily-started reality Dialer logic).
func TestRealityEngine_EmbeddedXraySmoke(t *testing.T) {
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
		t.Fatalf("StartEngine: %v", err)
	}
	if err := eng.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
