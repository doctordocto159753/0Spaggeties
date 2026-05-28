package telebridge

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"falafel/internal/transport"
)

type SessionState string

const (
	SessionOpening  SessionState = "opening"
	SessionActive   SessionState = "active"
	SessionDraining SessionState = "draining"
	SessionClosed   SessionState = "closed"
	SessionFailed   SessionState = "failed"
)

type Session struct {
	ID       string
	Target   transport.Target
	ClientID string
	Ingress  string

	CreatedAt time.Time
	UpdatedAt atomic.Int64
	State     atomic.Value

	BytesUp   atomic.Uint64
	BytesDown atomic.Uint64

	cancel context.CancelFunc
}

func (s *Session) SetState(state SessionState) {
	s.State.Store(state)
	s.UpdatedAt.Store(time.Now().UnixNano())
}

func (s *Session) CurrentState() SessionState {
	raw := s.State.Load()
	if raw == nil {
		return SessionOpening
	}
	state, ok := raw.(SessionState)
	if !ok {
		return SessionFailed
	}
	return state
}

type SessionLimits struct {
	MaxConcurrent int
	OpenTimeout   time.Duration
	IdleTimeout   time.Duration
	DrainTimeout  time.Duration
	MaxLifetime   time.Duration
}

type StreamRequest struct {
	Target   transport.Target
	ClientID string
	Ingress  string
}

type SessionManager struct {
	mu       sync.Mutex
	sessions map[string]*Session
	limits   SessionLimits
}

func NewSessionManager(limits SessionLimits) *SessionManager {
	if limits.MaxConcurrent <= 0 {
		limits.MaxConcurrent = 512
	}
	if limits.OpenTimeout <= 0 {
		limits.OpenTimeout = 8 * time.Second
	}
	if limits.IdleTimeout <= 0 {
		limits.IdleTimeout = 5 * time.Minute
	}
	if limits.DrainTimeout <= 0 {
		limits.DrainTimeout = 10 * time.Second
	}
	if limits.MaxLifetime <= 0 {
		limits.MaxLifetime = 30 * time.Minute
	}
	return &SessionManager{
		sessions: make(map[string]*Session),
		limits:   limits,
	}
}

func (m *SessionManager) Open(ctx context.Context, req StreamRequest) (*Session, context.Context, error) {
	m.mu.Lock()
	if len(m.sessions) >= m.limits.MaxConcurrent {
		m.mu.Unlock()
		return nil, nil, ErrSessionLimit
	}
	sessionCtx, cancel := context.WithTimeout(ctx, m.limits.MaxLifetime)
	session := &Session{
		ID:        uuid.NewString(),
		Target:    req.Target,
		ClientID:  req.ClientID,
		Ingress:   req.Ingress,
		CreatedAt: time.Now(),
		cancel:    cancel,
	}
	session.SetState(SessionOpening)
	m.sessions[session.ID] = session
	m.mu.Unlock()
	return session, sessionCtx, nil
}

func (m *SessionManager) Close(id string, state SessionState, _ error) {
	m.mu.Lock()
	session, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	session.SetState(state)
	session.cancel()
}

func (m *SessionManager) SetState(id string, state SessionState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if session, ok := m.sessions[id]; ok {
		session.SetState(state)
	}
}

func (m *SessionManager) AddBytes(id string, up, down uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if session, ok := m.sessions[id]; ok {
		if up > 0 {
			session.BytesUp.Add(up)
		}
		if down > 0 {
			session.BytesDown.Add(down)
		}
	}
}

func (m *SessionManager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

func (m *SessionManager) CleanupExpired(now time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := 0
	for id, session := range m.sessions {
		if now.Sub(session.CreatedAt) > m.limits.MaxLifetime {
			session.cancel()
			delete(m.sessions, id)
			removed++
		}
	}
	return removed
}
