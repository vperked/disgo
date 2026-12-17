package bot

import (
	"sync"
	"sync/atomic"
	"testing"
)

type testEvent struct{}

func (testEvent) Client() *Client     { return nil }
func (testEvent) SequenceNumber() int { return 0 }

// Listeners can be added and removed while events are dispatched, from
// other goroutines and from inside a listener (upstream deadlocked).
func TestEventListenersCopyOnWrite(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		var opts []EventManagerConfigOpt
		if concurrent {
			opts = append(opts, WithConcurrentDispatch())
		}
		testListeners(t, NewEventManager(nil, opts...))
	}
}

// Without WithConcurrentDispatch, a listener never runs twice at once.
func TestDispatchOneAtATime(t *testing.T) {
	m := NewEventManager(nil)
	var in, most atomic.Int64
	m.AddEventListeners(NewListenerFunc(func(testEvent) {
		n := in.Add(1)
		if n > most.Load() {
			most.Store(n)
		}
		in.Add(-1)
	}))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 2000 {
				m.DispatchEvent(testEvent{})
			}
		})
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Errorf("%d listener calls at once", most.Load())
	}
}

func testListeners(t *testing.T, m EventManager) {
	var calls atomic.Int64
	counter := NewListenerFunc(func(testEvent) { calls.Add(1) })
	var added EventListener
	adder := NewListenerFunc(func(testEvent) {
		if added == nil {
			added = NewListenerFunc(func(testEvent) {})
			m.AddEventListeners(added) // inside a listener
		}
	})
	m.AddEventListeners(counter, adder)
	m.DispatchEvent(testEvent{})
	if calls.Load() != 1 || added == nil {
		t.Fatalf("calls %d, added %v", calls.Load(), added)
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 1000 {
				m.DispatchEvent(testEvent{})
			}
		})
	}
	wg.Go(func() {
		for range 200 {
			l := NewListenerFunc(func(testEvent) {})
			m.AddEventListeners(l)
			m.RemoveEventListeners(l)
		}
	})
	wg.Wait()
	if calls.Load() != 4001 {
		t.Errorf("counter called %d times, want 4001", calls.Load())
	}
	m.RemoveEventListeners(counter)
	m.DispatchEvent(testEvent{})
	if calls.Load() != 4001 {
		t.Error("removed listener still called")
	}
}

func BenchmarkDispatchEvent(b *testing.B) {
	m := NewEventManager(nil, WithConcurrentDispatch())
	m.AddEventListeners(NewListenerFunc(func(testEvent) {}), NewListenerFunc(func(testEvent) {}))
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			m.DispatchEvent(testEvent{})
		}
	})
}
