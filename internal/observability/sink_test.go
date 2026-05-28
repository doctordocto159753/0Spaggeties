package observability_test

import (
	"testing"

	"falafel/internal/observability"
)

func TestChannelSinkEmits(t *testing.T) {
	s := observability.NewChannelSink(4, true)
	s.Emit(observability.NewEvent(observability.LevelInfo, "runtime", "runtime.started", "ok", nil))
	select {
	case <-s.C():
	default:
		t.Fatal("expected event in channel sink")
	}
}

func TestRingBufferKeepsLastN(t *testing.T) {
	s := observability.NewRingBufferSink(2, false)
	s.Emit(observability.NewEvent(observability.LevelInfo, "a", "a1", "1", nil))
	s.Emit(observability.NewEvent(observability.LevelInfo, "a", "a2", "2", nil))
	s.Emit(observability.NewEvent(observability.LevelInfo, "a", "a3", "3", nil))
	events := s.Snapshot()
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Code != "a2" || events[1].Code != "a3" {
		t.Fatalf("unexpected ring order: %#v", events)
	}
}

func TestRingBufferDropsDebugWhenFull(t *testing.T) {
	s := observability.NewRingBufferSink(1, true)
	s.Emit(observability.NewEvent(observability.LevelInfo, "a", "a1", "1", nil))
	s.Emit(observability.NewEvent(observability.LevelDebug, "a", "debug", "2", nil))
	events := s.Snapshot()
	if len(events) != 1 || events[0].Code != "a1" {
		t.Fatalf("expected debug drop, got %#v", events)
	}
}

func TestMultiSinkEmitsToAll(t *testing.T) {
	a := observability.NewRingBufferSink(4, false)
	b := observability.NewRingBufferSink(4, false)
	m := observability.NewMultiSink(a, b)
	m.Emit(observability.NewEvent(observability.LevelInfo, "runtime", "runtime.started", "ok", nil))
	if len(a.Snapshot()) != 1 || len(b.Snapshot()) != 1 {
		t.Fatal("expected event in both sinks")
	}
}
