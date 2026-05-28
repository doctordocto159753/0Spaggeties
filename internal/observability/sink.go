package observability

import (
	"sync"
)

type Sink interface {
	Emit(Event)
}

type NoopSink struct{}

func (NoopSink) Emit(Event) {}

type ChannelSink struct {
	ch                chan Event
	dropDebugWhenFull bool
}

func NewChannelSink(size int, dropDebugWhenFull bool) *ChannelSink {
	if size <= 0 {
		size = 1
	}
	return &ChannelSink{
		ch:                make(chan Event, size),
		dropDebugWhenFull: dropDebugWhenFull,
	}
}

func (s *ChannelSink) Emit(e Event) {
	select {
	case s.ch <- e:
	default:
		if s.dropDebugWhenFull && e.Level == LevelDebug {
			return
		}
		select {
		case <-s.ch:
		default:
		}
		select {
		case s.ch <- e:
		default:
		}
	}
}

func (s *ChannelSink) C() <-chan Event { return s.ch }

type RingBufferSink struct {
	mu                sync.Mutex
	events            []Event
	head              int
	count             int
	dropDebugWhenFull bool
}

func NewRingBufferSink(size int, dropDebugWhenFull bool) *RingBufferSink {
	if size <= 0 {
		size = 1
	}
	return &RingBufferSink{
		events:            make([]Event, size),
		dropDebugWhenFull: dropDebugWhenFull,
	}
}

func (s *RingBufferSink) Emit(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count == len(s.events) {
		if s.dropDebugWhenFull && e.Level == LevelDebug {
			return
		}
		s.events[s.head] = e
		s.head = (s.head + 1) % len(s.events)
		return
	}
	idx := (s.head + s.count) % len(s.events)
	s.events[idx] = e
	s.count++
}

func (s *RingBufferSink) Snapshot() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, 0, s.count)
	for i := 0; i < s.count; i++ {
		idx := (s.head + i) % len(s.events)
		out = append(out, s.events[idx])
	}
	return out
}

type MultiSink struct {
	sinks []Sink
}

func NewMultiSink(sinks ...Sink) *MultiSink {
	filtered := make([]Sink, 0, len(sinks))
	for _, s := range sinks {
		if s != nil {
			filtered = append(filtered, s)
		}
	}
	return &MultiSink{sinks: filtered}
}

func (s *MultiSink) Emit(e Event) {
	for _, sink := range s.sinks {
		sink.Emit(e)
	}
}
