package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			wd, _ := os.Getwd()
			t.Fatalf("go.mod not found walking up from %s", wd)
		}
		dir = parent
	}
}

func writeInput(t *testing.T, path string) {
	t.Helper()
	yml := strings.TrimSpace(`
server:
  server: example.com
  port: 443
  sni: example.com
  public_key: UHVibGljS2V5X1BMQWNlYm9vb2s=
  short_id: abcd1234
  flow: xtls-rprx-vision
  fingerprint: chrome
friends:
  - label: alice
    uuid: 11111111-1111-4111-8111-111111111111
`) + "\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCLI_RefusesExistingFriendDirWithoutForceOverwrite(t *testing.T) {
	root := findRepoRoot(t)
	tmp := t.TempDir()
	writeInput(t, filepath.Join(tmp, "in.yml"))
	out := filepath.Join(tmp, "out")
	existing := filepath.Join(out, "alice-111111111111") // SafeDirectory for sample input
	if err := os.MkdirAll(existing, 0o700); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "run", "./cmd/share-reality", "-input", filepath.Join(tmp, "in.yml"), "-output", out)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatalf("expected non-zero exit, stderr=%s", stderr.String())
	}
}

func TestCLI_WritesWhenForceOverwriteWithExistingDir(t *testing.T) {
	root := findRepoRoot(t)
	tmp := t.TempDir()
	writeInput(t, filepath.Join(tmp, "in.yml"))
	out := filepath.Join(tmp, "out")
	existing := filepath.Join(out, "alice-111111111111")
	if err := os.MkdirAll(existing, 0o700); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "run", "./cmd/share-reality", "-input", filepath.Join(tmp, "in.yml"), "-output", out, "-force-overwrite")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v stderr=%s", err, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(existing, "client.json")); err != nil {
		t.Fatalf("client.json: %v", err)
	}
}

func TestCLI_DryRunSummaryOmitsRawSecrets(t *testing.T) {
	root := findRepoRoot(t)
	tmp := t.TempDir()
	writeInput(t, filepath.Join(tmp, "in.yml"))

	cmd := exec.Command("go", "run", "./cmd/share-reality", "-input", filepath.Join(tmp, "in.yml"), "-dry-run")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("run: %v stderr=%s", err, string(ee.Stderr))
		}
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "UHVibGljS2V5X1BMQWNlYm9vb2s=") {
		t.Fatalf("dry-run summary leaked base64 material")
	}
	if !strings.Contains(s, `friend_label="alice"`) {
		t.Fatalf("expected label in summary")
	}
}
