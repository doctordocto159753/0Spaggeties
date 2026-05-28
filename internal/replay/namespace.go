package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

type NamespaceParts struct {
	Root     string
	Profile  string
	Purpose  string
	Audience string
	KeyID    string
	Kind     string
}

func Namespace(p NamespaceParts) string {
	root := p.Root
	if root == "" {
		root = "0spaggeties"
	}
	kind := p.Kind
	if kind == "" {
		kind = "route_token"
	}
	return strings.Join([]string{root, p.Profile, p.Purpose, p.Audience, p.KeyID, kind}, "/")
}

func SafeReplayKey(namespace, rawID string) string {
	sum := sha256.Sum256([]byte(namespace + "|" + rawID))
	return namespace + "|" + hex.EncodeToString(sum[:])
}

func SafeID(rawID string) string {
	sum := sha256.Sum256([]byte(rawID))
	return fmt.Sprintf("sha256:%s", hex.EncodeToString(sum[:8]))
}
