package share

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrFriendPathTraversal is returned when a bundle directory name cannot be
// placed safely inside the output root (path traversal / invalid segment).
var ErrFriendPathTraversal = errors.New("friend directory escapes output root or is unsafe")

// SafeFriendDestination returns an absolute path under outputRootAbs for the
// given SafeDirectory from Generate. The slug must be a single filesystem
// segment (no path separators / "..").
func SafeFriendDestination(outputRootAbs, safeDirectory string) (string, error) {
	sd := strings.TrimSpace(safeDirectory)
	if sd == "" || sd == "." || sd == ".." || !flatSafeSlug(sd) {
		return "", fmt.Errorf("%w: invalid directory slug %q", ErrFriendPathTraversal, safeDirectory)
	}
	dest := filepath.Join(outputRootAbs, sd)
	cleanDest := filepath.Clean(dest)
	rel, err := filepath.Rel(filepath.Clean(outputRootAbs), cleanDest)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrFriendPathTraversal, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: path %q", ErrFriendPathTraversal, cleanDest)
	}
	return cleanDest, nil
}

func flatSafeSlug(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// WriteFriendBundles writes artefacts for each bundle under outputRoot using
// only Bundle.SafeDirectory (never Label alone). Paths are containment-checked,
// directories are chmod 0700, files 0600. Existing per-friend directories are
// rejected unless forceOverwrite is true.
func WriteFriendBundles(outputRoot string, bundles []Bundle, forceOverwrite bool) error {
	if len(bundles) == 0 {
		return errors.New("no bundles to write")
	}
	absRoot, err := filepath.Abs(outputRoot)
	if err != nil {
		return fmt.Errorf("output root: %w", err)
	}
	absRoot = filepath.Clean(absRoot)
	if err := os.MkdirAll(absRoot, 0o700); err != nil {
		return fmt.Errorf("mkdir output: %w", err)
	}
	for _, b := range bundles {
		dir, err := SafeFriendDestination(absRoot, b.SafeDirectory)
		if err != nil {
			return fmt.Errorf("friend %q: %w", b.Label, err)
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			if !forceOverwrite {
				return fmt.Errorf("refusing to write into existing directory %q (friend %q, use force overwrite)",
					dir, b.Label)
			}
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("mkdir %q: %w", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "client.json"), b.ClientJSON, 0o600); err != nil {
			return fmt.Errorf("friend %q client.json: %w", b.Label, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "vless.uri"), []byte(b.VLESSURI+"\n"), 0o600); err != nil {
			return fmt.Errorf("friend %q vless.uri: %w", b.Label, err)
		}
		patchJSON, err := json.MarshalIndent(b.ServerPatch, "", "  ")
		if err != nil {
			return fmt.Errorf("friend %q server patch: %w", b.Label, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "server-patch.json"), patchJSON, 0o600); err != nil {
			return fmt.Errorf("friend %q server-patch.json: %w", b.Label, err)
		}
		manifestJSON, err := json.MarshalIndent(b.Manifest, "", "  ")
		if err != nil {
			return fmt.Errorf("friend %q manifest: %w", b.Label, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifestJSON, 0o600); err != nil {
			return fmt.Errorf("friend %q manifest.json: %w", b.Label, err)
		}
	}
	return nil
}
