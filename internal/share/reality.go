// Package share contains the shared-access generator used by the
// `share-reality` command. It produces standard Xray/V2Ray-compatible
// REALITY client configs for trusted friends without exposing any server
// secret material.
//
// The generator is intentionally a library so callers can write their own
// CLIs, scripted issuance flows, or tests around it. It never writes to
// disk by itself; the surrounding CLI handles I/O.
package share

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"falafel/internal/xray"
)

// ServerProfile carries the public-facing REALITY parameters required to
// build a client config. The private key is intentionally absent — this
// type is what the operator hands to the generator, and it never contains
// anything the friend should not have.
type ServerProfile struct {
	Server      string
	Port        int
	SNI         string
	PublicKey   string
	ShortID     string
	Flow        string
	Fingerprint string
}

// Friend describes a per-user issuance request.
type Friend struct {
	Label string
	// UUID, when empty, triggers automatic generation.
	UUID string
	// CreatedAt is overridden by the generator for tests; production
	// callers leave it as the zero value.
	CreatedAt time.Time
}

// Bundle is the package of artefacts produced for one friend.
type Bundle struct {
	Label         string
	UUID          string
	SafeDirectory string // collision-resistant directory name (never label alone)
	ClientJSON    []byte
	VLESSURI      string
	Manifest      Manifest
	ServerPatch   ServerPatch
}

// Manifest is the local record an operator keeps. It deliberately stores
// only hashes of sensitive material so the file itself is safe to commit
// or sync between trusted machines.
type Manifest struct {
	Label      string     `json:"label"`
	UUIDHash   string     `json:"uuid_hash"`
	ConfigHash string     `json:"config_hash"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// ServerPatch is the JSON fragment the operator merges into the REALITY
// server config to authorise a friend. It contains exactly the fields the
// server needs and nothing else.
type ServerPatch struct {
	Action string         `json:"action"` // "add" or "revoke"
	User   ServerPatchUser `json:"user"`
}

// ServerPatchUser is the embedded entry. Flow defaults to xtls-rprx-vision
// when unset.
type ServerPatchUser struct {
	ID    string `json:"id"`
	Flow  string `json:"flow,omitempty"`
	Email string `json:"email,omitempty"`
}

// Validate checks server-side fields without leaking detail in error text.
func (p ServerProfile) Validate() error {
	switch {
	case strings.TrimSpace(p.Server) == "":
		return errors.New("server is required")
	case p.Port < 1 || p.Port > 65535:
		return errors.New("port must be between 1 and 65535")
	case strings.TrimSpace(p.SNI) == "":
		return errors.New("sni is required")
	case strings.TrimSpace(p.PublicKey) == "":
		return errors.New("public_key is required")
	case strings.TrimSpace(p.ShortID) == "":
		return errors.New("short_id is required")
	}
	return nil
}

// containsPrivateKeyMarker returns true if the input looks like a private
// key encoded as a PEM block. The generator rejects such inputs.
func containsPrivateKeyMarker(value string) bool {
	lc := strings.ToLower(value)
	return strings.Contains(lc, "private key") || strings.Contains(lc, "-----begin")
}

func sanitizeLabelForPath(label string) string {
	out := make([]rune, 0, len(label))
	for _, r := range label {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-' || r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	s := strings.Trim(strings.TrimSpace(string(out)), "_-")
	return s
}

// safeFriendDirectoryName returns a stable filesystem-friendly directory base
// name: sanitized label + hyphen + compact UUID prefix (avoids collisions
// when distinct labels sanitize identically, e.g. "ali/1" vs "ali_1").
func safeFriendDirectoryName(label, canonicalUUID string) string {
	slug := sanitizeLabelForPath(label)
	if slug == "" {
		slug = "friend"
	}
	compact := strings.ReplaceAll(strings.ToLower(canonicalUUID), "-", "")
	suf := compact
	if len(suf) > 12 {
		suf = suf[:12]
	}
	return slug + "-" + suf
}

// Generate produces the per-friend bundle. The function is the single
// integration point; the CLI is just a thin shell around it.
func Generate(profile ServerProfile, friends []Friend) ([]Bundle, error) {
	if err := profile.Validate(); err != nil {
		return nil, err
	}
	if containsPrivateKeyMarker(profile.PublicKey) {
		return nil, errors.New("public_key field appears to contain private key material; refusing to generate")
	}
	if len(friends) == 0 {
		return nil, errors.New("no friends supplied")
	}
	out := make([]Bundle, 0, len(friends))
	seenLabels := make(map[string]struct{}, len(friends))
	seenUUIDs := make(map[string]struct{}, len(friends))
	seenDir := make(map[string]string, len(friends))

	for i, f := range friends {
		lab := strings.TrimSpace(f.Label)
		if lab == "" {
			return nil, fmt.Errorf("friend[%d] label is required", i)
		}
		if _, dup := seenLabels[lab]; dup {
			return nil, fmt.Errorf("duplicate friend label %q", lab)
		}
		seenLabels[lab] = struct{}{}

		uid := strings.TrimSpace(f.UUID)
		if uid != "" {
			parsed, err := uuid.Parse(uid)
			if err != nil {
				return nil, fmt.Errorf("friend %q: uuid: %w", lab, err)
			}
			uid = parsed.String()
		} else {
			uid = uuid.NewString()
		}
		if _, dup := seenUUIDs[uid]; dup {
			return nil, fmt.Errorf("duplicate UUID shared by friends (%s)", uid)
		}
		seenUUIDs[uid] = struct{}{}

		dirSlug := safeFriendDirectoryName(lab, uid)
		if prior, clash := seenDir[dirSlug]; clash {
			return nil, fmt.Errorf("output directory slug collision between %q and %q (%q)", prior, lab, dirSlug)
		}
		seenDir[dirSlug] = lab
		clientJSON, err := buildClientJSON(profile, uid)
		if err != nil {
			return nil, fmt.Errorf("friend %q client config: %w", lab, err)
		}
		if bytesContainPrivateKey(clientJSON) {
			return nil, fmt.Errorf("friend %q generated config contained suspicious key material; aborting", lab)
		}
		vless := buildVLESSURI(profile, uid, lab)
		createdAt := f.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now().UTC()
		}
		bundle := Bundle{
			Label:         lab,
			UUID:          uid,
			SafeDirectory: dirSlug,
			ClientJSON:    clientJSON,
			VLESSURI:      vless,
			Manifest: Manifest{
				Label:      lab,
				UUIDHash:   hashString(uid),
				ConfigHash: hashBytes(clientJSON),
				CreatedAt:  createdAt,
			},
			ServerPatch: ServerPatch{
				Action: "add",
				User: ServerPatchUser{
					ID:    uid,
					Flow:  flowFor(profile),
					Email: lab,
				},
			},
		}
		out = append(out, bundle)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out, nil
}

// Revoke produces a ServerPatch that removes the named UUID. Operators
// apply it to their REALITY server config and then rotate the file.
func Revoke(uuidValue, label string) ServerPatch {
	return ServerPatch{
		Action: "revoke",
		User: ServerPatchUser{
			ID:    uuidValue,
			Email: label,
		},
	}
}

func buildClientJSON(profile ServerProfile, friendUUID string) ([]byte, error) {
	opts := xray.RealityOptions{
		Server:      profile.Server,
		Port:        profile.Port,
		UUID:        friendUUID,
		PublicKey:   profile.PublicKey,
		ShortID:     profile.ShortID,
		SNI:         profile.SNI,
		Flow:        flowFor(profile),
		Fingerprint: fingerprintFor(profile),
		Network:     "tcp",
		Security:    "reality",
		Encryption:  "none",
		StubInboundPort: 38447,
	}
	return xray.BuildRealityClientConfig(opts)
}

func buildVLESSURI(profile ServerProfile, friendUUID, label string) string {
	q := url.Values{}
	q.Set("encryption", "none")
	q.Set("security", "reality")
	q.Set("sni", profile.SNI)
	q.Set("pbk", profile.PublicKey)
	q.Set("sid", profile.ShortID)
	q.Set("fp", fingerprintFor(profile))
	q.Set("flow", flowFor(profile))
	q.Set("type", "tcp")
	u := url.URL{
		Scheme:   "vless",
		User:     url.User(friendUUID),
		Host:     fmt.Sprintf("%s:%d", profile.Server, profile.Port),
		RawQuery: q.Encode(),
		Fragment: label,
	}
	return u.String()
}

func flowFor(profile ServerProfile) string {
	if strings.TrimSpace(profile.Flow) == "" {
		return "xtls-rprx-vision"
	}
	return profile.Flow
}

func fingerprintFor(profile ServerProfile) string {
	if strings.TrimSpace(profile.Fingerprint) == "" {
		return "chrome"
	}
	return profile.Fingerprint
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// bytesContainPrivateKey scans the generated JSON for accidental inclusion
// of private-key material. It is a belt-and-braces check; the structured
// builders should already prevent it.
func bytesContainPrivateKey(b []byte) bool {
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		return false
	}
	return scanForPrivateKey(raw)
}

func scanForPrivateKey(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			lc := strings.ToLower(k)
			if lc == "privatekey" || lc == "private_key" || lc == "priv_key" {
				return true
			}
			if scanForPrivateKey(val) {
				return true
			}
		}
	case []any:
		for _, item := range t {
			if scanForPrivateKey(item) {
				return true
			}
		}
	case string:
		if containsPrivateKeyMarker(t) {
			return true
		}
	}
	return false
}
