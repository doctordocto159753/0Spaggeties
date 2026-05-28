package gas

import (
	"errors"
	"strings"
	"sync"
	"time"
)

var (
	ErrNoTicket            = errors.New("gas: missing ticket")
	ErrScriptPoolExhausted = errors.New("gas: script pool exhausted")
)

type ScriptPool struct {
	mu              sync.Mutex
	scripts         []scriptState
	next            int
	cooldown429     time.Duration
	cooldownTimeout time.Duration
}

type scriptState struct {
	id            string
	cooldownUntil time.Time
	hardFailed    bool
	lastStatus    int
	lastError     string
}

func NewScriptPool(ids []string, cooldown429, cooldownTimeout time.Duration) (*ScriptPool, error) {
	seen := make(map[string]struct{}, len(ids))
	scripts := make([]scriptState, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		scripts = append(scripts, scriptState{id: id})
	}
	if len(scripts) == 0 {
		return nil, ErrScriptPoolExhausted
	}
	return &ScriptPool{
		scripts:         scripts,
		cooldown429:     cooldown429,
		cooldownTimeout: cooldownTimeout,
	}, nil
}

func (p *ScriptPool) Pick(now time.Time) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.scripts) == 0 {
		return "", ErrScriptPoolExhausted
	}
	start := p.next % len(p.scripts)
	for i := 0; i < len(p.scripts); i++ {
		idx := (start + i) % len(p.scripts)
		s := &p.scripts[idx]
		if s.hardFailed {
			continue
		}
		if !s.cooldownUntil.IsZero() && now.Before(s.cooldownUntil) {
			continue
		}
		p.next = idx + 1
		return s.id, nil
	}
	return "", ErrScriptPoolExhausted
}

func (p *ScriptPool) Report(id string, status int, reqErr error, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.scripts {
		s := &p.scripts[i]
		if s.id != id {
			continue
		}
		s.lastStatus = status
		if reqErr != nil {
			s.lastError = reqErr.Error()
		} else {
			s.lastError = ""
		}
		if reqErr != nil {
			s.cooldownUntil = now.Add(p.cooldownTimeout)
			return
		}
		switch status {
		case 200:
			s.cooldownUntil = time.Time{}
		case 403:
			s.hardFailed = true
			s.cooldownUntil = time.Time{}
		case 429:
			s.cooldownUntil = now.Add(p.cooldown429)
		default:
			if status >= 500 {
				s.cooldownUntil = now.Add(p.cooldownTimeout)
			}
		}
		return
	}
}

func (p *ScriptPool) Snapshot(now time.Time) (total, active, cooldown int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	total = len(p.scripts)
	for i := range p.scripts {
		s := p.scripts[i]
		if s.hardFailed {
			continue
		}
		if !s.cooldownUntil.IsZero() && now.Before(s.cooldownUntil) {
			cooldown++
			continue
		}
		active++
	}
	return total, active, cooldown
}

func MaskScriptID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) <= 8 {
		return "****"
	}
	return id[:4] + "..." + id[len(id)-4:]
}
