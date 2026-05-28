package privacycore

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

type ScheduledFrame struct {
	Type    FrameType
	Payload []byte
	ack     chan error
}

type Scheduler struct {
	cfg       TimingConfig
	in        chan scheduledItem
	out       chan ScheduledFrame
	done      chan struct{}
	closedCh  chan struct{}
	once      sync.Once
	mu        sync.Mutex
	queued    int64
	closed    bool
	randomJit func(time.Duration, time.Duration) time.Duration
}

type scheduledItem struct {
	frame ScheduledFrame
	size  int64
}

func NewScheduler(cfg TimingConfig) *Scheduler {
	if cfg.MinDelay == 0 && cfg.MaxDelay == 0 {
		def := DefaultConfig().Timing
		cfg.MinDelay = def.MinDelay
		cfg.MaxDelay = def.MaxDelay
		cfg.MaxQueueBytes = def.MaxQueueBytes
		cfg.BypassControlFrames = def.BypassControlFrames
	}
	if cfg.MaxQueueBytes <= 0 {
		cfg.MaxQueueBytes = DefaultConfig().Timing.MaxQueueBytes
	}
	s := &Scheduler{
		cfg:      cfg,
		in:       make(chan scheduledItem, 64),
		out:      make(chan ScheduledFrame, 64),
		done:     make(chan struct{}),
		closedCh: make(chan struct{}),
		randomJit: func(minDelay, maxDelay time.Duration) time.Duration {
			if maxDelay <= minDelay {
				return minDelay
			}
			return minDelay + time.Duration(rand.Int64N(int64(maxDelay-minDelay)+1))
		},
	}
	go s.run()
	return s
}

func (s *Scheduler) Enqueue(ctx context.Context, frame ScheduledFrame) error {
	return s.enqueue(ctx, frame, false)
}

func (s *Scheduler) EnqueueWait(ctx context.Context, frame ScheduledFrame) error {
	return s.enqueue(ctx, frame, true)
}

func (s *Scheduler) enqueue(ctx context.Context, frame ScheduledFrame, wait bool) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return ErrClosed
	default:
	}
	size := int64(len(frame.Payload))
	if size == 0 {
		size = 1
	}
	if wait && frame.ack == nil {
		frame.ack = make(chan error, 1)
	}
	for {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return ErrClosed
		}
		if s.queued+size <= s.cfg.MaxQueueBytes {
			s.queued += size
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()
		timer := time.NewTimer(5 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-s.done:
			timer.Stop()
			return ErrClosed
		case <-timer.C:
		}
	}
	item := scheduledItem{frame: frame, size: size}
	select {
	case <-ctx.Done():
		s.release(size)
		return ctx.Err()
	case <-s.done:
		s.release(size)
		return ErrClosed
	case s.in <- item:
		if !wait {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.done:
			return ErrClosed
		case err := <-frame.ack:
			return err
		}
	}
}

func (f ScheduledFrame) acknowledge(err error) {
	if f.ack == nil {
		return
	}
	select {
	case f.ack <- err:
	default:
	}
}

func (s *Scheduler) Frames() <-chan ScheduledFrame {
	return s.out
}

func (s *Scheduler) Flush(ctx context.Context) error {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		queued := s.queued
		s.mu.Unlock()
		if queued == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.closedCh:
			return nil
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) Close() {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.done)
		<-s.closedCh
	})
}

func (s *Scheduler) Cancel() {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.done)
	})
}

func (s *Scheduler) delayFor(t FrameType) time.Duration {
	if !s.cfg.Enabled {
		return 0
	}
	if s.cfg.EffectiveBypassControlFrames() && t.Control() {
		return 0
	}
	return s.randomJit(s.cfg.MinDelay, s.cfg.MaxDelay)
}

func (s *Scheduler) run() {
	defer close(s.out)
	defer close(s.closedCh)
	for {
		select {
		case <-s.done:
			return
		case item := <-s.in:
			if !s.deliver(item) {
				return
			}
		}
	}
}

func (s *Scheduler) deliver(item scheduledItem) bool {
	delay := s.delayFor(item.frame.Type)
	if delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-s.done:
			timer.Stop()
			s.release(item.size)
			return false
		case <-timer.C:
		}
	}
	select {
	case <-s.done:
		s.release(item.size)
		return false
	case s.out <- item.frame:
		s.release(item.size)
		return true
	}
}

func (s *Scheduler) release(size int64) {
	s.mu.Lock()
	s.queued -= size
	if s.queued < 0 {
		s.queued = 0
	}
	s.mu.Unlock()
}
