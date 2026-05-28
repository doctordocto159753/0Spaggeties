// Package postchiha implements the private multi-hop profile.
//
// The envelope model is the heart of the profile. Postchiha is the only
// profile that uses two layers of AEAD: an outer envelope visible to the
// national/edge nodes for replay validation, and an inner payload visible
// only to the foreign finalizer.
//
// The two-layer split is mandatory for the profile to provide its claimed
// privacy: a national postchi worker must be able to drop a stale/replayed
// request without seeing the destination, and a malicious or compromised
// edge must not learn the destination at all (unless direct-edge mode is
// explicitly enabled in advanced config).
package postchiha

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EnvelopeVersion identifies the outer/inner JSON layout version. Bump this
// whenever a field is added that changes normalization or AEAD bindings.
const EnvelopeVersion = 2

// OuterEnvelope is the on-wire structure that national postchi workers and
// optionally edges see. It does not contain the final target or any
// finalizer-only metadata. The outer AEAD tag binds every visible field
// plus the inner ciphertext, so an attacker cannot swap pieces between
// envelopes.
//
// Inner layout on the wire: inner_nonce(12) || inner_ciphertext_with_tag.
// The nonce is in the clear because AEAD nonces do not need to be secret.
type OuterEnvelope struct {
	Version     int    `json:"v"`
	ChainID     string `json:"chain_id"`
	TraceID     string `json:"trace_id"`
	TrackingID  string `json:"tracking_id"`
	Timestamp   int64  `json:"ts"`
	Expiry      int64  `json:"exp"`
	Nonce       []byte `json:"nonce"`
	EdgeHint    string `json:"edge_hint,omitempty"`
	EdgeRouteID string `json:"edge_route_id,omitempty"`
	Inner       []byte `json:"inner"`
	OuterTag    []byte `json:"outer_tag"`
}

// InnerPayload is the structure encrypted under the finalizer key. Only
// the originating Falafel laptop and the finalizer can read it.
type InnerPayload struct {
	Version     int      `json:"v"`
	TargetHost  string   `json:"target_host"`
	TargetPort  int      `json:"target_port"`
	Network     string   `json:"network"`
	Timestamp   int64    `json:"ts"`
	TrackingID  string   `json:"tracking_id"`
	PolicyHints []string `json:"policy,omitempty"`
}

// ErrEnvelope is the common sentinel for envelope failures. Callers must
// not distinguish more precisely than this so error responses do not leak
// validation state to the wire.
var ErrEnvelope = errors.New("postchiha envelope rejected")

// Sealer turns a request into a sealed OuterEnvelope. It owns the keys for
// both the outer integrity layer and the inner AEAD layer.
type Sealer struct {
	outer cipher.AEAD
	inner cipher.AEAD
	now   func() time.Time
	rnd   io.Reader
}

// NewSealer builds a Sealer from two raw secrets. The secrets are run
// through SHA-256 so any reasonable input length produces a 32-byte key.
func NewSealer(outerSecret, innerSecret []byte) (*Sealer, error) {
	outerAEAD, err := newAEAD(outerSecret)
	if err != nil {
		return nil, fmt.Errorf("outer key: %w", err)
	}
	innerAEAD, err := newAEAD(innerSecret)
	if err != nil {
		return nil, fmt.Errorf("inner key: %w", err)
	}
	return &Sealer{
		outer: outerAEAD,
		inner: innerAEAD,
		now:   time.Now,
		rnd:   rand.Reader,
	}, nil
}

// SetClock overrides the clock for tests.
func (s *Sealer) SetClock(now func() time.Time) { s.now = now }

// SetRandom overrides the random source for tests.
func (s *Sealer) SetRandom(r io.Reader) { s.rnd = r }

// Seal builds an OuterEnvelope wrapping the given target.
//
// chainID/edgeHint edgeRouteID are routing hints visible to national/edge
// nodes only; they must not encode finalizer location or target.
func (s *Sealer) Seal(chainID, edgeHint, edgeRouteID, targetHost string, targetPort int, network string, outerTTL, innerTTL time.Duration) (*OuterEnvelope, error) {
	if chainID == "" {
		return nil, errors.New("chainID is required")
	}
	if err := ValidateOpaqueRouteID(edgeRouteID); err != nil {
		return nil, err
	}
	if targetHost == "" || targetPort <= 0 {
		return nil, errors.New("target host/port required")
	}
	if outerTTL <= 0 || innerTTL <= 0 {
		return nil, errors.New("ttl must be > 0")
	}
	now := s.now().Unix()
	tracking := uuid.NewString()
	trace := uuid.NewString()

	innerNonce := make([]byte, s.inner.NonceSize())
	if _, err := io.ReadFull(s.rnd, innerNonce); err != nil {
		return nil, fmt.Errorf("inner nonce: %w", err)
	}
	inner := InnerPayload{
		Version:    EnvelopeVersion,
		TargetHost: targetHost,
		TargetPort: targetPort,
		Network:    network,
		Timestamp:  now,
		TrackingID: tracking,
	}
	innerJSON, err := json.Marshal(&inner)
	if err != nil {
		return nil, err
	}
	innerCipher := s.inner.Seal(nil, innerNonce, innerJSON, []byte(tracking))

	wireInner := make([]byte, 0, len(innerNonce)+len(innerCipher))
	wireInner = append(wireInner, innerNonce...)
	wireInner = append(wireInner, innerCipher...)

	outerNonce := make([]byte, s.outer.NonceSize())
	if _, err := io.ReadFull(s.rnd, outerNonce); err != nil {
		return nil, fmt.Errorf("outer nonce: %w", err)
	}

	env := OuterEnvelope{
		Version:     EnvelopeVersion,
		ChainID:     chainID,
		TraceID:     trace,
		TrackingID:  tracking,
		Timestamp:   now,
		Expiry:      now + int64(outerTTL.Seconds()),
		Nonce:       outerNonce,
		EdgeHint:    edgeHint,
		EdgeRouteID: edgeRouteID,
		Inner:       wireInner,
	}
	env.OuterTag = s.outer.Seal(nil, env.Nonce, []byte{0}, outerAAD(&env))
	return &env, nil
}

// Verifier validates the outer envelope without decrypting the inner
// payload. National postchi workers and the edge use this entry point.
type Verifier struct {
	outer cipher.AEAD
	cache *ReplayCache
	now   func() time.Time
	skew  time.Duration
}

// NewVerifier wires an outer key plus a replay cache. The cache must
// outlive the Verifier; it can be shared across requests.
func NewVerifier(outerSecret []byte, cache *ReplayCache, allowedSkew time.Duration) (*Verifier, error) {
	a, err := newAEAD(outerSecret)
	if err != nil {
		return nil, err
	}
	if cache == nil {
		return nil, errors.New("replay cache is required")
	}
	return &Verifier{outer: a, cache: cache, now: time.Now, skew: allowedSkew}, nil
}

// SetClock overrides the verifier clock for tests.
func (v *Verifier) SetClock(now func() time.Time) { v.now = now }

// VerifyOuter validates the OuterEnvelope and updates the replay cache.
// Successful verification returns nil; any failure returns ErrEnvelope.
func (v *Verifier) VerifyOuter(env *OuterEnvelope) error {
	if env == nil || env.Version != EnvelopeVersion {
		return ErrEnvelope
	}
	if len(env.OuterTag) == 0 || len(env.Nonce) != v.outer.NonceSize() {
		return ErrEnvelope
	}
	now := v.now().Unix()
	if env.Timestamp > now+int64(v.skew.Seconds()) {
		return ErrEnvelope
	}
	if env.Expiry <= now {
		return ErrEnvelope
	}
	if _, err := v.outer.Open(nil, env.Nonce, env.OuterTag, outerAAD(env)); err != nil {
		return ErrEnvelope
	}
	if !v.cache.Add(env.TrackingID, time.Unix(env.Expiry, 0)) {
		return ErrEnvelope
	}
	return nil
}

// Opener is the finalizer-side counterpart of Sealer. It decrypts the
// inner payload after VerifyOuter has succeeded on the outer envelope.
type Opener struct {
	inner cipher.AEAD
	cache *ReplayCache
	now   func() time.Time
	skew  time.Duration
}

// NewOpener builds an inner-side verifier.
func NewOpener(innerSecret []byte, cache *ReplayCache, allowedSkew time.Duration) (*Opener, error) {
	a, err := newAEAD(innerSecret)
	if err != nil {
		return nil, err
	}
	if cache == nil {
		return nil, errors.New("inner replay cache is required")
	}
	return &Opener{inner: a, cache: cache, now: time.Now, skew: allowedSkew}, nil
}

// SetClock overrides the clock for tests.
func (o *Opener) SetClock(now func() time.Time) { o.now = now }

// Open decrypts the inner payload from an OuterEnvelope. The caller must
// invoke VerifyOuter on a Verifier first; this function only checks the
// inner AEAD, timestamps and inner replay.
func (o *Opener) Open(env *OuterEnvelope, innerTTL time.Duration) (*InnerPayload, error) {
	if env == nil || len(env.Inner) < o.inner.NonceSize() {
		return nil, ErrEnvelope
	}
	nonce := env.Inner[:o.inner.NonceSize()]
	ct := env.Inner[o.inner.NonceSize():]
	plain, err := o.inner.Open(nil, nonce, ct, []byte(env.TrackingID))
	if err != nil {
		return nil, ErrEnvelope
	}
	var inner InnerPayload
	if err := json.Unmarshal(plain, &inner); err != nil {
		return nil, ErrEnvelope
	}
	if inner.Version != EnvelopeVersion {
		return nil, ErrEnvelope
	}
	now := o.now().Unix()
	if inner.Timestamp > now+int64(o.skew.Seconds()) {
		return nil, ErrEnvelope
	}
	if inner.Timestamp+int64(innerTTL.Seconds()) <= now {
		return nil, ErrEnvelope
	}
	if !o.cache.Add(inner.TrackingID, time.Unix(inner.Timestamp+int64(innerTTL.Seconds()), 0)) {
		return nil, ErrEnvelope
	}
	return &inner, nil
}

// outerAAD builds deterministic additional data so sealing and verification
// agree on bytes. It binds version, timestamps, ids, edge hint and the
// inner ciphertext.
func outerAAD(env *OuterEnvelope) []byte {
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(env.Timestamp))
	var exp [8]byte
	binary.BigEndian.PutUint64(exp[:], uint64(env.Expiry))
	buf := make([]byte, 0, 64+len(env.ChainID)+len(env.TrackingID)+len(env.EdgeHint)+len(env.EdgeRouteID)+len(env.Inner))
	buf = append(buf, byte(env.Version))
	buf = append(buf, ts[:]...)
	buf = append(buf, exp[:]...)
	buf = append(buf, []byte(env.ChainID)...)
	buf = append(buf, 0)
	buf = append(buf, []byte(env.TrackingID)...)
	buf = append(buf, 0)
	buf = append(buf, []byte(env.EdgeHint)...)
	buf = append(buf, 0)
	buf = append(buf, []byte(env.EdgeRouteID)...)
	buf = append(buf, 0)
	buf = append(buf, env.Inner...)
	return buf
}

func newAEAD(secret []byte) (cipher.AEAD, error) {
	if len(secret) == 0 {
		return nil, errors.New("empty secret")
	}
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
