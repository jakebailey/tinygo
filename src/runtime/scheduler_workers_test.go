//go:build scheduler.unified && exec.workers

package runtime_test

import (
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestIdleWorkerReaping(t *testing.T) {
	prevTimeout := runtime.SetIdleWorkerTimeoutForTest(int64(25 * time.Millisecond))
	defer runtime.SetIdleWorkerTimeoutForTest(prevTimeout)
	prevProcs := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(prevProcs)

	const burst = 10
	readers := make([]*os.File, burst)
	writers := make([]*os.File, burst)
	for i := 0; i < burst; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		readers[i] = r
		writers[i] = w
	}

	var wg sync.WaitGroup
	wg.Add(burst)
	for i := 0; i < burst; i++ {
		go func(r *os.File) {
			defer wg.Done()
			var buf [1]byte
			_, _ = r.Read(buf[:])
			_ = r.Close()
		}(readers[i])
	}

	deadline := time.Now().Add(2 * time.Second)
	for runtime.WorkerCountForTest() < burst && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	peak := runtime.WorkerCountForTest()
	if peak < burst {
		for _, w := range writers {
			_ = w.Close()
		}
		wg.Wait()
		t.Fatalf("expected at least %d workers during blocking syscall burst, got %d", burst, peak)
	}

	for _, w := range writers {
		_ = w.Close()
	}
	wg.Wait()

	// After the burst finishes, excess idle workers beyond GOMAXPROCS (2) should
	// exit once idleWorkerTimeoutNs elapses.
	const maxSteady = 4
	deadline = time.Now().Add(2 * time.Second)
	for runtime.WorkerCountForTest() > maxSteady && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	after := runtime.WorkerCountForTest()
	if after > maxSteady {
		t.Fatalf("expected idle workers to be reaped to <= %d (peak %d), still have %d", maxSteady, peak, after)
	}

	// Verify goroutines still run cleanly after reaping.
	done := make(chan struct{})
	go func() {
		close(done)
	}()
	<-done
}
