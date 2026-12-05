// Package par is the worker pool the file-scanning checks share, returning
// results in input order so parallelism never changes output.
package par

import (
	"context"
	"iter"
	"runtime"
	"sync"
)

// Map runs fn over the indices 0..n-1 on a bounded worker pool and returns
// the results in index order. Zero or negative workers means NumCPU.
func Map[T any](n, workers int, fn func(i int) T) []T {
	workers = clampWorkers(workers, n)
	out := make([]T, n)
	if n == 0 {
		return out
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go worker(&wg, next, out, fn)
	}
	for i := 0; i < n; i++ {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

// MapErr runs fn over 0..n-1 like Map, each call under its own context from
// ctx. When call i fails, later calls are cancelled or skipped while earlier
// ones finish, so the returned error is always the lowest-index one.
func MapErr[T any](ctx context.Context, n, workers int, fn func(ctx context.Context, i int) (T, error)) ([]T, error) {
	s := &stopper{parent: ctx, failed: n, cancels: make([]context.CancelFunc, n)}
	errs := make([]error, n)
	out := Map(n, workers, func(i int) T {
		var zero T
		c, ok := s.start(i)
		if !ok {
			return zero
		}
		v, err := fn(c, i)
		s.finish(i, err)
		errs[i] = err
		return v
	})
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// stopper hands each MapErr call a context and cancels the calls after the
// lowest-index failure.
type stopper struct {
	mu      sync.Mutex
	parent  context.Context
	failed  int
	cancels []context.CancelFunc
}

// start returns call i's context, or false when an earlier call failed.
func (s *stopper) start(i int) (context.Context, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i > s.failed {
		return nil, false
	}
	ctx, cancel := context.WithCancel(s.parent)
	s.cancels[i] = cancel
	return ctx, true
}

// finish releases call i's context and, on its failure, cancels later calls.
func (s *stopper) finish(i int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancels[i]()
	if err == nil || i >= s.failed {
		return
	}
	s.failed = i
	for _, cancel := range s.cancels[i+1:] {
		if cancel != nil {
			cancel()
		}
	}
}

// Ordered runs fn over the indices 0..n-1 on a bounded worker pool and
// yields the results in index order as they are ready. At most window
// results exist at once, so a long input never sits in memory whole.
func Ordered[T any](n, workers, window int, fn func(i int) T) iter.Seq[T] {
	return func(yield func(T) bool) {
		calls := make(chan call[T])
		results := make(chan chan T, max(window, 1))
		stop := make(chan struct{})
		defer close(stop)
		for range clampWorkers(workers, n) {
			go answer(calls, fn)
		}
		go queue(n, calls, results, stop)
		for out := range results {
			if !yield(<-out) {
				return
			}
		}
	}
}

// call is one index Ordered hands a worker, and where its result goes.
type call[T any] struct {
	i   int
	out chan T
}

// answer runs fn for each call and sends its result.
func answer[T any](calls <-chan call[T], fn func(i int) T) {
	for c := range calls {
		c.out <- fn(c.i)
	}
}

// queue lines up each index's result in order before a worker takes its
// call, so results never holds more than its window.
func queue[T any](n int, calls chan<- call[T], results chan<- chan T, stop <-chan struct{}) {
	defer close(calls)
	defer close(results)
	for i := range n {
		c := call[T]{i: i, out: make(chan T, 1)}
		if !offer(results, c.out, stop) || !offer(calls, c, stop) {
			return
		}
	}
}

// offer sends v unless stop closes first, and reports whether it was sent.
func offer[V any](to chan<- V, v V, stop <-chan struct{}) bool {
	select {
	case to <- v:
		return true
	case <-stop:
		return false
	}
}

// Processes is the pool size for work that starts child processes, with one
// process for every core.
func Processes() int { return runtime.NumCPU() }

// clampWorkers bounds the pool: NumCPU by default, never more than items.
func clampWorkers(workers, n int) int {
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > n {
		return n
	}
	return workers
}

// worker drains indices from next, storing each result at its own index.
func worker[T any](wg *sync.WaitGroup, next <-chan int, out []T, fn func(i int) T) {
	defer wg.Done()
	for i := range next {
		out[i] = fn(i)
	}
}
