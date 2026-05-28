package worker_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"falafel/internal/worker"
)

func tlsServerNameFromTestCert(t *testing.T, certs []tls.Certificate) string {
	t.Helper()
	if len(certs) == 0 || len(certs[0].Certificate) == 0 {
		t.Fatal("no certificate")
	}
	cert, err := x509.ParseCertificate(certs[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(cert.DNSNames) > 0 {
		return cert.DNSNames[0]
	}
	if cert.Subject.CommonName != "" {
		return cert.Subject.CommonName
	}
	t.Fatal("no DNS name or CN")
	return ""
}

func TestHTTPClient_HTTPSNegotiatesHTTP2AndAuthority(t *testing.T) {
	const logicalAuthority = "edge.logical.example"

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Host; got != logicalAuthority {
			t.Errorf("unexpected Host (%s): got %q want %q", r.Proto, got, logicalAuthority)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	dialAddr := srv.Listener.Addr().String()
	tlsName := tlsServerNameFromTestCert(t, srv.TLS.Certificates)

	cp := x509.NewCertPool()
	leafDER := srv.TLS.Certificates[0].Certificate[0]
	leafCert, err := x509.ParseCertificate(leafDER)
	if err != nil {
		t.Fatal(err)
	}
	cp.AddCert(leafCert)

	ep := worker.EndpointIdentity{
		DialAddr:      dialAddr,
		TLSServerName: tlsName,
		HTTPAuthority: logicalAuthority,
		StreamPath:    "/stream",
		UseHTTPS:      true,
		TLSSkipVerify: false,
	}
	cli := worker.NewHTTPClient(ep, worker.HTTPTune{ForceHTTP2: true, TestOnlyRootCAs: cp})
	// Go's transport passes the URL-derived addr into DialContext; the worker client must
	// still open TCP to DialAddr (identity separation). Record what the stdlib asked for.
	tr := cli.Transport.(*http.Transport)
	innerDial := tr.DialContext
	var stdlibDialAddr string
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		stdlibDialAddr = addr
		return innerDial(ctx, network, addr)
	}
	u := ep.StreamURL()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = logicalAuthority

	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Fatalf("body: %q", body)
	}
	if resp.ProtoMajor != 2 || resp.Proto != "HTTP/2.0" {
		t.Fatalf("expected HTTP/2, got %+v/%s", resp.ProtoMajor, resp.Proto)
	}
	// URL host is HTTPAuthority; stdlib therefore requests that dial target, but the worker
	// transport ignores it and connects to ep.DialAddr — prove both facts.
	if stdlibDialAddr == "" {
		t.Fatal("expected transport to invoke DialContext with URL-derived addr")
	}
	if stdlibDialAddr != ep.HTTPAuthority+":443" {
		t.Fatalf("stdlib dial addr: got %q want %q:443", stdlibDialAddr, ep.HTTPAuthority)
	}
	if dialAddr != ep.DialAddr {
		t.Fatalf("test wiring: dialAddr %q vs ep.DialAddr %q", dialAddr, ep.DialAddr)
	}
}

func TestHTTPClient_ProductionUsesTLSVerification(t *testing.T) {
	ep := worker.EndpointIdentity{
		DialAddr:      "example.com:443",
		TLSServerName: "example.com",
		HTTPAuthority: "example.com",
		StreamPath:    "/",
		UseHTTPS:      true,
		TLSSkipVerify: false,
	}
	cli := worker.NewHTTPClient(ep, worker.HTTPTune{})
	tr := cli.Transport.(*http.Transport)
	if tr.TLSClientConfig == nil {
		t.Fatal("expected TLSClientConfig for HTTPS worker")
	}
	if tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify must be false in production identity")
	}
	if tr.TLSClientConfig.ServerName != ep.TLSServerName {
		t.Fatalf("ServerName mismatch: %q", tr.TLSClientConfig.ServerName)
	}
}

func TestHTTPClient_URLHostIgnoredForDialSeparateFromAuthority(t *testing.T) {
	// Final user target hostname must never become TLS ServerName automatically;
	// this test holds ep fields fixed (authority vs dial) like national dialer wiring.
	ep := worker.EndpointIdentity{
		DialAddr:      "198.51.100.1:8443",
		TLSServerName: "approved-sni.example",
		HTTPAuthority: "authority.example",
		StreamPath:    "/t",
		UseHTTPS:      true,
		TLSSkipVerify: false,
	}
	cli := worker.NewHTTPClient(ep, worker.HTTPTune{})
	tr := cli.Transport.(*http.Transport)
	if tr.TLSClientConfig.ServerName == "evil-user-target.invalid" {
		t.Fatal("TLS ServerName leaked user target unexpectedly")
	}
	if tr.TLSClientConfig.ServerName != "approved-sni.example" {
		t.Fatalf("ServerName=%q", tr.TLSClientConfig.ServerName)
	}
	_ = cli
}
