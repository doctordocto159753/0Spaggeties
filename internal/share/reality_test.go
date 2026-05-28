package share_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"falafel/internal/share"
)

func sampleProfile() share.ServerProfile {
	return share.ServerProfile{
		Server:      "reality.example.com",
		Port:        443,
		SNI:         "www.example.com",
		PublicKey:   "EXAMPLE_PUBLIC_KEY_BASE64",
		ShortID:     "abcd",
		Flow:        "xtls-rprx-vision",
		Fingerprint: "chrome",
	}
}

func TestGenerate_PerFriendUniqueUUID(t *testing.T) {
	bundles, err := share.Generate(sampleProfile(), []share.Friend{
		{Label: "alice"},
		{Label: "bob"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(bundles) != 2 {
		t.Fatalf("expected 2 bundles")
	}
	if bundles[0].UUID == bundles[1].UUID {
		t.Fatalf("expected unique UUIDs")
	}
}

func TestGenerate_RejectsDuplicateUUIDs(t *testing.T) {
	const same = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	_, err := share.Generate(sampleProfile(), []share.Friend{
		{Label: "alice", UUID: same},
		{Label: "bob", UUID: same},
	})
	if err == nil {
		t.Fatal("expected duplicate UUID rejection")
	}
}

func TestGenerate_ContainsNoPrivateKey(t *testing.T) {
	bundles, err := share.Generate(sampleProfile(), []share.Friend{
		{Label: "alice"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	body := bundles[0].ClientJSON
	for _, banned := range []string{"privateKey", "private_key", "-----BEGIN"} {
		if bytes.Contains(body, []byte(banned)) {
			t.Fatalf("client config contained banned token %q", banned)
		}
	}
	if !bytes.Contains(body, []byte("EXAMPLE_PUBLIC_KEY_BASE64")) {
		t.Fatalf("client config missing public key (it must contain only the public key, not the private key)")
	}
}

func TestGenerate_RejectsPrivateKeyInProfile(t *testing.T) {
	p := sampleProfile()
	p.PublicKey = "-----BEGIN PRIVATE KEY----- abcd -----END PRIVATE KEY-----"
	_, err := share.Generate(p, []share.Friend{{Label: "alice"}})
	if err == nil {
		t.Fatal("expected private key in public_key to be rejected")
	}
}

func TestGenerate_VLESSURIIsImportable(t *testing.T) {
	bundles, err := share.Generate(sampleProfile(), []share.Friend{{Label: "alice"}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	u := bundles[0].VLESSURI
	if !strings.HasPrefix(u, "vless://") {
		t.Fatalf("expected vless:// URI, got %q", u)
	}
	if !strings.Contains(u, "security=reality") {
		t.Fatalf("expected security=reality in URI, got %q", u)
	}
	if !strings.Contains(u, "pbk=EXAMPLE_PUBLIC_KEY_BASE64") {
		t.Fatalf("expected pbk in URI, got %q", u)
	}
}

func TestManifest_StoresOnlyHashes(t *testing.T) {
	bundles, err := share.Generate(sampleProfile(), []share.Friend{{Label: "alice"}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	m := bundles[0].Manifest
	buf, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if bytes.Contains(buf, []byte(bundles[0].UUID)) {
		t.Fatalf("manifest leaked raw UUID")
	}
}

func TestGenerate_RejectsDuplicateLabels(t *testing.T) {
	_, err := share.Generate(sampleProfile(), []share.Friend{
		{Label: "alice"},
		{Label: "alice"},
	})
	if err == nil {
		t.Fatal("expected duplicate label rejection")
	}
}

func TestGenerate_RejectsInvalidUUID(t *testing.T) {
	_, err := share.Generate(sampleProfile(), []share.Friend{
		{Label: "alice", UUID: "not-a-real-uuid"},
	})
	if err == nil {
		t.Fatal("expected invalid UUID rejection")
	}
}

func TestGenerate_SafeDirectoryDistinctForSanitizeCollidingLabels(t *testing.T) {
	bundles, err := share.Generate(sampleProfile(), []share.Friend{
		{Label: "ali/1", UUID: "33333333-3333-4333-8333-333333333333"},
		{Label: "ali_1", UUID: "44444444-4444-4444-8444-444444444444"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if bundles[0].SafeDirectory == bundles[1].SafeDirectory {
		t.Fatalf("directories must differ: %q vs %q", bundles[0].SafeDirectory, bundles[1].SafeDirectory)
	}
}

func TestGenerate_AutoIssuedUUIDsUniqueForManyFriends(t *testing.T) {
	friends := make([]share.Friend, 100)
	for i := range friends {
		friends[i] = share.Friend{Label: fmt.Sprintf("friend-%03d", i)}
	}
	bundles, err := share.Generate(sampleProfile(), friends)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(bundles) != 100 {
		t.Fatalf("bundles: %d", len(bundles))
	}
	seen := make(map[string]struct{}, len(bundles))
	for _, b := range bundles {
		if _, dup := seen[b.UUID]; dup {
			t.Fatalf("duplicate UUID %s", b.UUID)
		}
		seen[b.UUID] = struct{}{}
	}
}

func TestRevoke_ProducesRemovalPatch(t *testing.T) {
	patch := share.Revoke("uid-1", "alice")
	if patch.Action != "revoke" {
		t.Fatalf("expected revoke action")
	}
	if patch.User.ID != "uid-1" {
		t.Fatalf("expected uid preserved")
	}
}

func TestGenerate_RequiresFriends(t *testing.T) {
	_, err := share.Generate(sampleProfile(), nil)
	if err == nil {
		t.Fatal("expected empty friend list to fail")
	}
}

func TestGenerate_ClientJSON_RealitySettingsUsesPublicKeyNotPassword(t *testing.T) {
	bundles, err := share.Generate(share.ServerProfile{
		Server:      "example.com",
		Port:        443,
		SNI:         "example.com",
		PublicKey:   "TEST_PUBLIC_KEY_DO_NOT_USE",
		ShortID:     "abcd1234",
		Flow:        "xtls-rprx-vision",
		Fingerprint: "chrome",
	}, []share.Friend{
		{Label: "friend1", UUID: "11111111-1111-1111-1111-111111111111"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(bundles[0].ClientJSON, &root); err != nil {
		t.Fatalf("client JSON unmarshal: %v", err)
	}
	outs := root["outbounds"].([]any)
	out := outs[0].(map[string]any)
	if out["protocol"].(string) != "vless" {
		t.Fatalf("protocol: %v", out["protocol"])
	}
	ss := out["streamSettings"].(map[string]any)
	if ss["network"].(string) != "tcp" || ss["security"].(string) != "reality" {
		t.Fatalf("streamSettings: %#v", ss)
	}
	rs := ss["realitySettings"].(map[string]any)
	if _, bad := rs["password"]; bad {
		t.Fatal("friend client JSON must not have realitySettings.password")
	}
	if got := rs["publicKey"].(string); got != "TEST_PUBLIC_KEY_DO_NOT_USE" {
		t.Fatalf("publicKey: want TEST_PUBLIC_KEY_DO_NOT_USE got %q", got)
	}
	if rs["serverName"].(string) != "example.com" {
		t.Fatalf("serverName: %v", rs["serverName"])
	}
	if rs["shortId"].(string) != "abcd1234" {
		t.Fatalf("shortId: %v", rs["shortId"])
	}
	if rs["fingerprint"].(string) != "chrome" {
		t.Fatalf("fingerprint: %v", rs["fingerprint"])
	}
	settings := out["settings"].(map[string]any)
	vnext := settings["vnext"].([]any)
	v0 := vnext[0].(map[string]any)
	users := v0["users"].([]any)
	user0 := users[0].(map[string]any)
	if user0["id"].(string) != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("vless user id: %v", user0["id"])
	}
}

func TestGenerate_ClientJSON_VnextAddressSeparateFromSNISeparateFields(t *testing.T) {
	bundles, err := share.Generate(share.ServerProfile{
		Server:      "203.0.113.59",
		Port:        443,
		SNI:         "www.cdn.example.net",
		PublicKey:   "PUBLIC_KEY_MARKER",
		ShortID:     "abcd1234",
		Flow:        "xtls-rprx-vision",
		Fingerprint: "chrome",
	}, []share.Friend{
		{Label: "friend1", UUID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(bundles[0].ClientJSON, &root); err != nil {
		t.Fatal(err)
	}
	out := root["outbounds"].([]any)[0].(map[string]any)
	rs := out["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	if rs["serverName"].(string) != "www.cdn.example.net" {
		t.Fatalf("serverName: %v", rs["serverName"])
	}
	v0 := out["settings"].(map[string]any)["vnext"].([]any)[0].(map[string]any)
	if v0["address"].(string) != "203.0.113.59" {
		t.Fatalf("vnext.address: %v", v0["address"])
	}
	if int(v0["port"].(float64)) != 443 {
		t.Fatalf("vnext.port: %v", v0["port"])
	}
	if _, bad := rs["privateKey"]; bad {
		t.Fatal("must not expose privateKey to friend client JSON")
	}
}

func TestGenerate_ClientJSON_FingerprintDefaultsToChromeWhenEmpty(t *testing.T) {
	p := sampleProfile()
	p.Fingerprint = ""
	bundles, err := share.Generate(p, []share.Friend{{Label: "alice", UUID: "22222222-2222-2222-2222-222222222222"}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(bundles[0].ClientJSON, &root); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out := root["outbounds"].([]any)[0].(map[string]any)
	rs := out["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	if rs["fingerprint"].(string) != "chrome" {
		t.Fatalf("expected default fingerprint chrome, got %v", rs["fingerprint"])
	}
}
