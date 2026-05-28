//go:build linux

package transport_test

import (
	"os"
	"runtime"
	"testing"
	"time"

	"falafel/internal/transport"
)

func procSelfFDCount(tb testing.TB) int {
	tb.Helper()
	ents, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		tb.Skipf("cannot enumerate /proc/self/fd: %v", err)
	}
	return len(ents)
}

// TestPump_NoFDLeakRepeatedCycles guards against regressions where Pump leaves
// relay descriptors open across idle tunnels. It runs only on Linux where a
// stable FD census exists via /proc/self/fd.
func TestPump_NoFDLeakRepeatedCycles(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skipf("/proc/self/fd unavailable: %v", err)
	}

	pool := transport.NewBufferPool(0)

	warmup := 16
	for i := 0; i < warmup; i++ {
		runNetPumpCycle(t, pool)
	}

	before := procSelfFDCount(t)

	const iterations = 512
	for i := 0; i < iterations; i++ {
		runNetPumpCycle(t, pool)
	}

	runtime.GC()
	time.Sleep(75 * time.Millisecond)

	after := procSelfFDCount(t)

	growth := after - before
	const allowance = 24 // tolerate scheduler/runtime jitter on shared CI runners

	if growth > allowance {
		t.Fatalf("FD monotonic growth detected: growth=%d before=%d after=%d iterations=%d allowance=%d",
			growth, before, after, iterations, allowance)
	}
}
