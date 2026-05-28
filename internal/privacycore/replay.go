package privacycore

import (
	"encoding/hex"
	"sync"
	"time"
)

type ReplayGuard struct {
	mu             sync.Mutex
	window         time.Duration
	maxEntries     int
	sequenceWindow uint64
	seenTracking   map[string]time.Time
	seenSeq        map[uint64]struct{}
	maxSeq         uint64
	closed         bool
}

func NewReplayGuard(cfg ReplayConfig) *ReplayGuard {
	if cfg.Window <= 0 {
		cfg.Window = 2 * time.Minute
	}
	if cfg.MaxEntries <= 0 {
		cfg.MaxEntries = 100000
	}
	if cfg.SequenceWindow == 0 {
		cfg.SequenceWindow = 4096
	}
	return &ReplayGuard{
		window:         cfg.Window,
		maxEntries:     cfg.MaxEntries,
		sequenceWindow: cfg.SequenceWindow,
		seenTracking:   make(map[string]time.Time),
		seenSeq:        make(map[uint64]struct{}),
	}
}

func (g *ReplayGuard) Check(frame Frame, now time.Time, skew time.Duration) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed && (frame.Type == FrameData || frame.Type == FramePAD || frame.Type == FrameCover) {
		return ErrClosed
	}
	if frame.IssuedAt.Add(g.window).Before(now) {
		return ErrExpired
	}
	if frame.IssuedAt.After(now.Add(skew)) {
		return ErrFuture
	}
	g.cleanup(now)
	tracking := hex.EncodeToString(frame.TrackingID[:])
	if _, ok := g.seenTracking[tracking]; ok {
		return ErrReplay
	}
	if _, ok := g.seenSeq[frame.Sequence]; ok {
		return ErrReplay
	}
	if g.maxSeq > 0 && frame.Sequence+g.sequenceWindow < g.maxSeq {
		return ErrReplay
	}
	g.seenTracking[tracking] = now.Add(g.window)
	g.seenSeq[frame.Sequence] = struct{}{}
	if frame.Sequence > g.maxSeq {
		g.maxSeq = frame.Sequence
	}
	if len(g.seenTracking) > g.maxEntries {
		g.cleanup(now.Add(g.window + time.Second))
	}
	if frame.Type == FrameClose || frame.Type == FrameReset {
		g.closed = true
	}
	return nil
}

func (g *ReplayGuard) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	g.seenTracking = make(map[string]time.Time)
	g.seenSeq = make(map[uint64]struct{})
}

func (g *ReplayGuard) cleanup(now time.Time) {
	for key, exp := range g.seenTracking {
		if exp.Before(now) {
			delete(g.seenTracking, key)
		}
	}
	if g.maxSeq > g.sequenceWindow {
		min := g.maxSeq - g.sequenceWindow
		for seq := range g.seenSeq {
			if seq < min {
				delete(g.seenSeq, seq)
			}
		}
	}
}
