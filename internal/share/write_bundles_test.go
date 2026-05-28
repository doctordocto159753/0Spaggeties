package share_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"falafel/internal/share"
)

func TestGenerate_TraversalLabelWritesOnlyUnderRoot(t *testing.T) {
	p := share.ServerProfile{
		Server: "ex.com", Port: 443, SNI: "ex.com",
		PublicKey: "EXAMPLE_PUBLIC_KEY_BASE64", ShortID: "abcd1234abcd5678",
		Flow: "xtls-rprx-vision", Fingerprint: "chrome",
	}
	bundles, err := share.Generate(p, []share.Friend{{Label: "../../escape", UUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := share.WriteFriendBundles(root, bundles, false); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, bundles[0].SafeDirectory)
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(sub))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rel, "..") || filepath.IsAbs(rel) {
		t.Fatalf("escaped root: rel=%q", rel)
	}
	if filepath.Clean(filepath.Dir(sub)) != filepath.Clean(root) {
		t.Fatalf("expected immediate child of root, got %q", sub)
	}
}

func TestSafeFriendDestination_RejectsUnsafeSlug(t *testing.T) {
	root := t.TempDir()
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = share.SafeFriendDestination(abs, "../x")
	if err == nil {
		t.Fatal("expected error for ../x")
	}
	_, err = share.SafeFriendDestination(abs, "a/b")
	if err == nil {
		t.Fatal("expected error for a/b")
	}
}

func TestWriteFriendBundles_DistinctSafeDirectories(t *testing.T) {
	p := share.ServerProfile{
		Server: "ex.com", Port: 443, SNI: "ex.com",
		PublicKey: "EXAMPLE_PUBLIC_KEY_BASE64", ShortID: "abcd1234abcd5678",
		Flow: "xtls-rprx-vision", Fingerprint: "chrome",
	}
	bundles, err := share.Generate(p, []share.Friend{
		{Label: "ali/1", UUID: "33333333-3333-4333-8333-333333333333"},
		{Label: "ali_1", UUID: "44444444-4444-4444-8444-444444444444"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bundles[0].SafeDirectory == bundles[1].SafeDirectory {
		t.Fatalf("collision: %s", bundles[0].SafeDirectory)
	}
	root := t.TempDir()
	if err := share.WriteFriendBundles(root, bundles, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, bundles[0].SafeDirectory, "client.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, bundles[1].SafeDirectory, "client.json")); err != nil {
		t.Fatal(err)
	}
}

func TestWriteFriendBundles_RefusesExistingUnlessForce(t *testing.T) {
	p := share.ServerProfile{
		Server: "ex.com", Port: 443, SNI: "ex.com",
		PublicKey: "EXAMPLE_PUBLIC_KEY_BASE64", ShortID: "abcd1234abcd5678",
		Flow: "xtls-rprx-vision", Fingerprint: "chrome",
	}
	bundles, err := share.Generate(p, []share.Friend{{Label: "a", UUID: "55555555-5555-4555-8555-555555555555"}})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := share.WriteFriendBundles(root, bundles, false); err != nil {
		t.Fatal(err)
	}
	if err := share.WriteFriendBundles(root, bundles, false); err == nil {
		t.Fatal("expected refuse second write")
	}
	if err := share.WriteFriendBundles(root, bundles, true); err != nil {
		t.Fatal(err)
	}
}

func TestWriteFriendBundles_ClientJSONShape(t *testing.T) {
	p := share.ServerProfile{
		Server: "ex.com", Port: 443, SNI: "ex.com",
		PublicKey: "EXAMPLE_PUBLIC_KEY_BASE64", ShortID: "abcd1234abcd5678",
		Flow: "xtls-rprx-vision", Fingerprint: "chrome",
	}
	bundles, err := share.Generate(p, []share.Friend{{Label: "u", UUID: "66666666-6666-4666-8666-666666666666"}})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := share.WriteFriendBundles(root, bundles, false); err != nil {
		t.Fatal(err)
	}
	b := bundles[0]
	path := filepath.Join(root, b.SafeDirectory, "client.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rootJS map[string]any
	if err := json.Unmarshal(raw, &rootJS); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("publicKey")) && !bytes.Contains(raw, []byte(`"publicKey"`)) {
		t.Fatal("expected publicKey in client json")
	}
	if bytes.Contains(raw, []byte("privateKey")) || bytes.Contains(raw, []byte(`"password"`)) {
		t.Fatal("client json must not contain private key/password tokens")
	}
	mf, err := os.ReadFile(filepath.Join(root, b.SafeDirectory, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(mf, []byte(b.UUID)) {
		t.Fatal("manifest must not leak raw uuid")
	}
}
