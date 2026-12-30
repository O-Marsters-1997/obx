package module

import (
	"sync"
	"time"
)

type Debouncer[T any] interface {
	Call(arg T)
	Cancel()
	Run()
}

type debouncer[T any] struct {
	cb         func(T)
	timeout    time.Duration
	resetTimer bool

	mu         sync.Mutex
	arg        T
	timer      *time.Timer
	generation uint64
}

func Debounce[T any](cb func(T), timeout time.Duration, resetTimer bool) Debouncer[T] {
	return &debouncer[T]{cb: cb, timeout: timeout, resetTimer: resetTimer}
}

func (d *debouncer[T]) Call(arg T) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.arg = arg
	if d.timer != nil {
		if !d.resetTimer {
			return
		}
		d.timer.Stop()
	}
	d.generation++
	generation := d.generation
	d.timer = time.AfterFunc(d.timeout, func() { d.fire(generation) })
}

func (d *debouncer[T]) Cancel() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
}

func (d *debouncer[T]) Run() {
	d.mu.Lock()
	pending, arg := d.timer != nil, d.arg
	d.stop()
	d.mu.Unlock()
	if pending {
		d.cb(arg)
	}
}

func (d *debouncer[T]) fire(generation uint64) {
	d.mu.Lock()
	if generation != d.generation {
		d.mu.Unlock()
		return
	}
	arg := d.arg
	d.stop()
	d.mu.Unlock()
	d.cb(arg)
}

func (d *debouncer[T]) stop() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.generation++
	var zero T
	d.arg = zero
}
