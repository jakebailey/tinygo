//go:build !scheduler.none

package runtime_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

var (
	benchSeed atomic.Uint64
	benchSink atomic.Uint64
)

func init() {
	benchSeed.Store(0x9e3779b97f4a7c15)
}

func burnWork(x uint64, iters int) uint64 {
	for i := 0; i < iters; i++ {
		x ^= x >> 12
		x ^= x << 25
		x ^= x >> 27
		x *= 2685821657736338717
	}
	return x
}

func BenchmarkSchedulerPingPong(b *testing.B) {
	a := make(chan struct{})
	c := make(chan struct{})
	done := make(chan struct{})
	go func() {
		for range a {
			c <- struct{}{}
		}
		close(done)
	}()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a <- struct{}{}
		<-c
	}
	b.StopTimer()
	close(a)
	<-done
}

func BenchmarkSchedulerWakeBriefWork(b *testing.B) {
	req := make(chan uint64)
	rep := make(chan uint64)
	done := make(chan struct{})
	go func() {
		for v := range req {
			rep <- burnWork(v, 200)
		}
		close(done)
	}()

	acc := benchSeed.Load()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req <- acc
		acc = <-rep
	}
	b.StopTimer()
	benchSink.Store(acc)
	close(req)
	<-done
}

func BenchmarkSchedulerSpawn(b *testing.B) {
	done := make(chan struct{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		go func() {
			done <- struct{}{}
		}()
		<-done
	}
}

func BenchmarkSchedulerParallelWork(b *testing.B) {
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	seed := benchSeed.Load()
	var next atomic.Int64
	n := int64(b.N)

	b.ResetTimer()
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(id int) {
			defer wg.Done()
			acc := seed ^ uint64(id+1)
			for {
				i := next.Add(16) - 16
				if i >= n {
					break
				}
				end := i + 16
				if end > n {
					end = n
				}
				for ; i < end; i++ {
					acc = burnWork(acc, 1000)
				}
			}
			benchSink.Add(acc)
		}(w)
	}
	wg.Wait()
}
