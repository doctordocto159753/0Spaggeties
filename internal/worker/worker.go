// Package worker implements the Worker selection layer used by the
// national_server profile (and reused by postchiha for its national and
// edge pools).
//
// The pool is deliberately small and explicit:
//
//   - Workers are configured by URL; the pool never discovers endpoints.
//   - Each Worker has a typed state (Unknown, Healthy, Degraded, Unhealthy)
//     plus deterministic counters (failures, recoveries, average latency).
//   - Selection strategies are pure functions over the pool snapshot; the
//     scoring used by `health_aware` is exported as a separate function so
//     it can be unit-tested without spinning up a real pool.
//   - A stream selection pins one Worker. Failover happens only before a
//     stream is established. Health updates never erase endpoint metadata.
//
// This package contains no network I/O. The HTTP/2 transport that consumes
// a selected Worker lives in internal/transport.
package worker

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// State describes the health state of a single Worker.
type State int

const (
	StateUnknown State = iota
	StateHealthy
	StateDegraded
	StateUnhealthy
)

func (s State) String() string {
	switch s {
	case StateHealthy:
		return "healthy"
	case StateDegraded:
		return "degraded"
	case StateUnhealthy:
		return "unhealthy"
	default:
		return "unknown"
	}
}

// Strategy enumerates the supported load-balancing strategies. The set is
// closed; advanced config validation rejects anything outside it.
type Strategy string

const (
	StrategyFailover           Strategy = "failover"
	StrategyRoundRobin         Strategy = "round_robin"
	StrategyWeightedRoundRobin Strategy = "weighted_round_robin"
	StrategyHealthAware        Strategy = "health_aware"
)

// ParseStrategy validates and returns a typed Strategy.
func ParseStrategy(raw string) (Strategy, error) {
	switch Strategy(raw) {
	case StrategyFailover, StrategyRoundRobin, StrategyWeightedRoundRobin, StrategyHealthAware:
		return Strategy(raw), nil
	}
	return "", fmt.Errorf("unsupported worker strategy %q", raw)
}

// Spec describes one Worker entry in the pool. The fields are immutable
// after the pool is constructed; runtime state lives separately so endpoint
// metadata can never be erased by a health update.
type Spec struct {
	Name      string
	Endpoint  EndpointIdentity
	HealthURL string
	Weight    int
}

// Selection is the result of a Worker pick. It is the only authoritative
// link a stream has to its origin and is opaque to callers; they should pass
// it back into Report* helpers when the stream ends.
type Selection struct {
	Spec  Spec
	state State
}

func (s Selection) State() State { return s.state }

// Pool is the runtime data structure. It is safe for concurrent use.
type Pool struct {
	mu        sync.RWMutex
	strategy  Strategy
	specs     []Spec
	entries   []*entry
	rr        uint64
	wrr       uint64
	clock     func() time.Time
	failureT  int
	recoveryT int
}

// entry holds the mutable health state for a single Worker.
type entry struct {
	spec             Spec
	state            State
	consecFailures   int
	consecSuccesses  int
	totalSamples     uint64
	avgLatencyNanos  int64
	lastTransitionAt time.Time
}

// Options configures a Pool.
type Options struct {
	Strategy          Strategy
	FailureThreshold  int
	RecoveryThreshold int
	Clock             func() time.Time
}

// ErrEmpty is returned by Pool.Pick when no Workers exist.
var ErrEmpty = errors.New("worker pool is empty")

// ErrNoCandidate is returned by Pool.Pick when no Worker is selectable.
// The caller may surface a 502-equivalent to its client.
var ErrNoCandidate = errors.New("no healthy worker available")

// NewPool constructs a Pool. The slice of specs must be non-empty and is
// copied internally; callers may freely mutate the input afterwards.
func NewPool(specs []Spec, opts Options) (*Pool, error) {
	if len(specs) == 0 {
		return nil, ErrEmpty
	}
	if opts.Strategy == "" {
		opts.Strategy = StrategyFailover
	}
	if _, err := ParseStrategy(string(opts.Strategy)); err != nil {
		return nil, err
	}
	if opts.FailureThreshold <= 0 {
		opts.FailureThreshold = 3
	}
	if opts.RecoveryThreshold <= 0 {
		opts.RecoveryThreshold = 2
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	entries := make([]*entry, len(specs))
	for i, s := range specs {
		entries[i] = &entry{spec: s, state: StateUnknown}
	}
	return &Pool{
		strategy:  opts.Strategy,
		specs:     append([]Spec(nil), specs...),
		entries:   entries,
		clock:     opts.Clock,
		failureT:  opts.FailureThreshold,
		recoveryT: opts.RecoveryThreshold,
	}, nil
}

// Strategy returns the configured strategy.
func (p *Pool) Strategy() Strategy { return p.strategy }

// Size returns the number of Worker entries (including unhealthy ones).
func (p *Pool) Size() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.entries)
}

// Snapshot returns a read-only copy of pool state suitable for diagnostics.
// It does not expose mutable pointers.
type SnapshotEntry struct {
	Name           string
	State          State
	ConsecFailures int
	ConsecSucceeds int
	Samples        uint64
	AvgLatency     time.Duration
}

func (p *Pool) Snapshot() []SnapshotEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]SnapshotEntry, len(p.entries))
	for i, e := range p.entries {
		out[i] = SnapshotEntry{
			Name:           e.spec.Name,
			State:          e.state,
			ConsecFailures: e.consecFailures,
			ConsecSucceeds: e.consecSuccesses,
			Samples:        e.totalSamples,
			AvgLatency:     time.Duration(e.avgLatencyNanos),
		}
	}
	return out
}

// Pick returns the next Worker according to the configured strategy. The
// selection is final for the duration of the resulting stream; callers must
// not switch Workers mid-stream.
func (p *Pool) Pick(ctx context.Context) (Selection, error) {
	return p.PickExcluding(ctx, nil)
}

// PickExcluding behaves like Pick but skips any Worker whose name is in
// the exclude set. Callers use this for per-dial pre-stream retry so that
// a transient failure on Worker A produces a second attempt on Worker B
// even when A's failure count is still below the unhealthy threshold.
func (p *Pool) PickExcluding(ctx context.Context, exclude map[string]struct{}) (Selection, error) {
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.entries) == 0 {
		return Selection{}, ErrEmpty
	}
	switch p.strategy {
	case StrategyFailover:
		return p.pickFailover(exclude)
	case StrategyRoundRobin:
		return p.pickRoundRobin(exclude)
	case StrategyWeightedRoundRobin:
		return p.pickWeightedRoundRobin(exclude)
	case StrategyHealthAware:
		return p.pickHealthAware(exclude)
	}
	return Selection{}, fmt.Errorf("internal: unknown strategy %q", p.strategy)
}

func (p *Pool) pickFailover(exclude map[string]struct{}) (Selection, error) {
	for _, e := range p.entries {
		if !isSelectable(e.state) {
			continue
		}
		if _, skip := exclude[e.spec.Name]; skip {
			continue
		}
		return Selection{Spec: e.spec, state: e.state}, nil
	}
	return Selection{}, ErrNoCandidate
}

func (p *Pool) pickRoundRobin(exclude map[string]struct{}) (Selection, error) {
	n := uint64(len(p.entries))
	for i := uint64(0); i < n; i++ {
		idx := (atomic.AddUint64(&p.rr, 1) - 1) % n
		e := p.entries[idx]
		if !isSelectable(e.state) {
			continue
		}
		if _, skip := exclude[e.spec.Name]; skip {
			continue
		}
		return Selection{Spec: e.spec, state: e.state}, nil
	}
	return Selection{}, ErrNoCandidate
}

func (p *Pool) pickWeightedRoundRobin(exclude map[string]struct{}) (Selection, error) {
	totalWeight := 0
	for _, e := range p.entries {
		w := e.spec.Weight
		if w <= 0 {
			w = 1
		}
		totalWeight += w
	}
	if totalWeight == 0 {
		return Selection{}, ErrNoCandidate
	}
	for attempt := 0; attempt < totalWeight; attempt++ {
		cursor := int((atomic.AddUint64(&p.wrr, 1) - 1) % uint64(totalWeight))
		acc := 0
		for _, e := range p.entries {
			w := e.spec.Weight
			if w <= 0 {
				w = 1
			}
			acc += w
			if cursor < acc {
				if isSelectable(e.state) {
					if _, skip := exclude[e.spec.Name]; !skip {
						return Selection{Spec: e.spec, state: e.state}, nil
					}
				}
				break
			}
		}
	}
	return Selection{}, ErrNoCandidate
}

func (p *Pool) pickHealthAware(exclude map[string]struct{}) (Selection, error) {
	type scored struct {
		entry *entry
		score float64
	}
	scoredEntries := make([]scored, 0, len(p.entries))
	for _, e := range p.entries {
		if !isSelectable(e.state) {
			continue
		}
		if _, skip := exclude[e.spec.Name]; skip {
			continue
		}
		scoredEntries = append(scoredEntries, scored{entry: e, score: Score(e.spec.Weight, e.state, time.Duration(e.avgLatencyNanos), e.consecFailures)})
	}
	if len(scoredEntries) == 0 {
		return Selection{}, ErrNoCandidate
	}
	sort.SliceStable(scoredEntries, func(i, j int) bool {
		if scoredEntries[i].score == scoredEntries[j].score {
			return scoredEntries[i].entry.spec.Name < scoredEntries[j].entry.spec.Name
		}
		return scoredEntries[i].score > scoredEntries[j].score
	})
	e := scoredEntries[0].entry
	return Selection{Spec: e.spec, state: e.state}, nil
}

func isSelectable(s State) bool {
	switch s {
	case StateHealthy, StateUnknown, StateDegraded:
		return true
	default:
		return false
	}
}

// ReportSuccess records a successful interaction with the Worker. The
// pool uses the running sample count to compute an exponential-style
// moving average over latency.
func (p *Pool) ReportSuccess(sel Selection, latency time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.findEntryLocked(sel.Spec.Name)
	if e == nil {
		return
	}
	e.consecFailures = 0
	e.consecSuccesses++
	e.totalSamples++
	if e.avgLatencyNanos == 0 {
		e.avgLatencyNanos = int64(latency)
	} else {
		e.avgLatencyNanos = (e.avgLatencyNanos*7 + int64(latency)) / 8
	}
	if e.state != StateHealthy && e.consecSuccesses >= recoveryThreshold(p) {
		e.state = StateHealthy
		e.lastTransitionAt = p.clock()
	}
}

// ReportFailure records a pre-stream failure. The pool transitions the
// Worker to Degraded once the failure threshold is reached, and to
// Unhealthy after a further failure.
func (p *Pool) ReportFailure(sel Selection) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.findEntryLocked(sel.Spec.Name)
	if e == nil {
		return
	}
	e.consecFailures++
	e.consecSuccesses = 0
	e.totalSamples++
	threshold := failureThreshold(p)
	switch {
	case e.consecFailures >= 2*threshold && e.state != StateUnhealthy:
		e.state = StateUnhealthy
		e.lastTransitionAt = p.clock()
	case e.consecFailures >= threshold && e.state == StateHealthy:
		e.state = StateDegraded
		e.lastTransitionAt = p.clock()
	case e.consecFailures >= threshold && e.state == StateUnknown:
		e.state = StateDegraded
		e.lastTransitionAt = p.clock()
	}
}

func (p *Pool) findEntryLocked(name string) *entry {
	for _, e := range p.entries {
		if e.spec.Name == name {
			return e
		}
	}
	return nil
}

func failureThreshold(p *Pool) int {
	if p.failureT > 0 {
		return p.failureT
	}
	return 3
}

func recoveryThreshold(p *Pool) int {
	if p.recoveryT > 0 {
		return p.recoveryT
	}
	return 2
}
