package gas

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ScriptEntry struct {
	ID            string
	Enabled       bool
	HardFailed    bool
	CooldownUntil time.Time
	LastStatus    int
	LastError     string
}

type ScriptPool struct {
	mu      sync.RWMutex
	scripts []ScriptEntry
	idx     atomic.Uint64
	now     func() time.Time
}

func NewScriptPool(ids []string) (*ScriptPool, error) {
	if len(ids) == 0 {
		return nil, ErrScriptPoolExhausted
	}
	uniq := dedupe(ids)
	scripts := make([]ScriptEntry, 0, len(uniq))
	for _, id := range uniq {
		scripts = append(scripts, ScriptEntry{ID: id, Enabled: true})
	}
	return &ScriptPool{scripts: scripts, now: time.Now}, nil
}

func (p *ScriptPool) Next() (ScriptEntry, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.scripts) == 0 {
		return ScriptEntry{}, ErrScriptPoolExhausted
	}
	start := int(p.idx.Add(1)-1) % len(p.scripts)
	now := p.now()
	for i := 0; i < len(p.scripts); i++ {
		s := p.scripts[(start+i)%len(p.scripts)]
		if !s.Enabled || s.HardFailed {
			continue
		}
		if !s.CooldownUntil.IsZero() && s.CooldownUntil.After(now) {
			continue
		}
		return s, nil
	}
	return ScriptEntry{}, ErrScriptPoolExhausted
}

func (p *ScriptPool) ReportFailure(id string, status int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.scripts {
		if p.scripts[i].ID != id {
			continue
		}
		p.scripts[i].LastStatus = status
		if err != nil {
			p.scripts[i].LastError = err.Error()
		}
		now := p.now()
		switch {
		case status == 403:
			p.scripts[i].HardFailed = true
		case status == 429:
			p.scripts[i].CooldownUntil = now.Add(10 * time.Minute)
		case status >= 500:
			p.scripts[i].CooldownUntil = now.Add(30 * time.Second)
		default:
			p.scripts[i].CooldownUntil = now.Add(15 * time.Second)
		}
		return
	}
}

func (p *ScriptPool) ReportSuccess(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.scripts {
		if p.scripts[i].ID != id {
			continue
		}
		p.scripts[i].CooldownUntil = time.Time{}
		p.scripts[i].HardFailed = false
		p.scripts[i].LastStatus = 200
		p.scripts[i].LastError = ""
		return
	}
}

func (p *ScriptPool) Snapshot() []ScriptEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]ScriptEntry, len(p.scripts))
	copy(out, p.scripts)
	return out
}

func MaskScriptID(id string) string {
	raw := strings.TrimSpace(id)
	if raw == "" {
		return ""
	}
	if len(raw) <= 8 {
		return raw[:1] + "***" + raw[len(raw)-1:]
	}
	return raw[:4] + "***" + raw[len(raw)-4:]
}

func dedupe(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		v := strings.TrimSpace(value)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

var ErrNoTicket = errors.New("gas ticket missing")
var ErrScriptPoolExhausted = errors.New("mhr_bridge: script pool exhausted")
