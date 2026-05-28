package gateway

import "testing"

func TestParseConnectLine_Valid(t *testing.T) {
	host, port, err := parseConnectLine("CONNECT example.com:443 HTTP/1.1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if host != "example.com" || port != 443 {
		t.Fatalf("expected example.com:443, got %s:%d", host, port)
	}
}

func TestParseConnectLine_Invalid(t *testing.T) {
	cases := []string{
		"BAD / HTTP/1.1",
		"CONNECT missingport HTTP/1.1",
		"",
	}
	for _, c := range cases {
		if _, _, err := parseConnectLine(c); err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}
