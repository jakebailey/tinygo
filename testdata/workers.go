package main

// Tests for schedulers that run goroutines on multiple threads. The output
// must not depend on GOMAXPROCS.

import (
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	burst()
	blockingCalls()
	parallelGC()
	timers()
	lockedParallelism()
	dynamicGOMAXPROCS()
	shutdown()
}

func dynamicGOMAXPROCS() {
	orig := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(orig)

	// Raise GOMAXPROCS to at least 2 and verify two goroutines can run at once.
	if runtime.GOMAXPROCS(2) != orig {
		panic("unexpected previous GOMAXPROCS")
	}
	if runtime.GOMAXPROCS(0) != 2 {
		panic("GOMAXPROCS did not change to 2")
	}
	var ready atomic.Bool
	done := make(chan struct{})
	go func() {
		ready.Store(true)
		for ready.Load() {
		}
		close(done)
	}()
	for !ready.Load() {
		runtime.Gosched()
	}
	ready.Store(false)
	<-done

	// Shrink GOMAXPROCS to 1 while a goroutine is active and verify slots drain.
	if runtime.GOMAXPROCS(1) != 2 {
		panic("unexpected previous GOMAXPROCS when shrinking")
	}
	if runtime.GOMAXPROCS(0) != 1 {
		panic("GOMAXPROCS did not change to 1")
	}
	var running atomic.Int32
	var overlap atomic.Bool
	var wg sync.WaitGroup
	wg.Add(2)
	for range 2 {
		go func() {
			defer wg.Done()
			running.Add(1)
			end := time.Now().Add(50 * time.Millisecond)
			for time.Now().Before(end) {
				if running.Load() > 1 {
					overlap.Store(true)
					break
				}
			}
			running.Add(-1)
		}()
	}
	wg.Wait()
	if overlap.Load() {
		panic("goroutines exceeded shrunk GOMAXPROCS=1")
	}
	println("dynamic GOMAXPROCS: ok")
}

func lockedParallelism() {
	if runtime.GOMAXPROCS(0) == 1 {
		var running atomic.Int32
		var overlap atomic.Bool
		var wg sync.WaitGroup
		wg.Add(2)
		for range 2 {
			go func() {
				defer wg.Done()
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				running.Add(1)
				end := time.Now().Add(100 * time.Millisecond)
				for time.Now().Before(end) {
					if running.Load() > 1 {
						overlap.Store(true)
						break
					}
				}
				running.Add(-1)
			}()
		}
		wg.Wait()
		if overlap.Load() {
			panic("locked goroutines exceeded GOMAXPROCS")
		}
	}
	println("locked goroutines obey GOMAXPROCS")
}

// Start many goroutines at once.
func burst() {
	const n = 2000
	results := make(chan int, 100)
	for i := 0; i < n; i++ {
		go func(i int) {
			results <- i
		}(i)
	}
	sum := 0
	for i := 0; i < n; i++ {
		sum += <-results
	}
	println("burst:", sum)
}

// Block more goroutines in system calls than GOMAXPROCS allows to run. The
// goroutine that unblocks them must still run.
func blockingCalls() {
	r, w, err := os.Pipe()
	if err != nil {
		panic(err)
	}
	n := runtime.GOMAXPROCS(0) + 2
	var wg sync.WaitGroup
	var total atomic.Int32
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(locked bool) {
			defer wg.Done()
			if locked {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
			}
			var buf [1]byte
			if _, err := r.Read(buf[:]); err != nil {
				panic(err)
			}
			total.Add(int32(buf[0]))
		}(i == 0)
	}
	time.Sleep(10 * time.Millisecond)
	go func() {
		for i := 0; i < n; i++ {
			w.Write([]byte{1})
		}
	}()
	wg.Wait()
	println("blocking calls:", total.Load() == int32(n))
	r.Close()
	w.Close()
}

type node struct {
	next  *node
	value int
}

// Allocate and collect garbage from many goroutines at the same time.
func parallelGC() {
	var wg sync.WaitGroup
	var ok atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for round := 0; round < 20; round++ {
				var head *node
				for j := 0; j < 1000; j++ {
					head = &node{next: head, value: j}
				}
				if i == 0 && round%5 == 0 {
					runtime.GC()
				}
				sum := 0
				for p := head; p != nil; p = p.next {
					sum += p.value
				}
				if sum != 999*1000/2 {
					panic("corrupted list")
				}
			}
			ok.Add(1)
		}(i)
	}
	wg.Wait()
	println("parallel GC:", ok.Load())
}

// Wake many sleeping goroutines and timers.
func timers() {
	var wg sync.WaitGroup
	var fired atomic.Int32
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			time.Sleep(time.Duration(i%10) * time.Millisecond)
			fired.Add(1)
		}(i)
		time.AfterFunc(time.Duration(i%7)*time.Millisecond, func() {
			fired.Add(1)
			wg.Done()
		})
	}
	ticker := time.NewTicker(time.Millisecond)
	for i := 0; i < 5; i++ {
		<-ticker.C
	}
	ticker.Stop()
	wg.Wait()
	println("timers:", fired.Load())
}

// Exit while other goroutines still run or block.
func shutdown() {
	for i := 0; i < 4; i++ {
		go func() {
			for {
				runtime.Gosched()
			}
		}()
	}
	go func() {
		select {}
	}()
	println("shutdown")
}
