package events

import (
	"slices"
	"unsafe"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type Emitter struct {
	subscriptions []*subscription
	lastID        uint64
}

type subscription struct {
	id       uint64
	name     string
	callback func(...any)
	removed  bool
}

func (e *Emitter) On(name string, callback func(...any)) obsidian.EventRef {
	e.lastID++
	e.subscriptions = append(e.subscriptions, &subscription{id: e.lastID, name: name, callback: callback})
	return obsidian.EventRef{Source: e, ID: e.lastID}
}

func (e *Emitter) Off(name string, callback func(...any)) {
	e.remove(func(s *subscription) bool {
		return s.name == name && closurePointer(s.callback) == closurePointer(callback)
	})
}

func (e *Emitter) Offref(ref obsidian.EventRef) {
	e.remove(func(s *subscription) bool { return ref.Source == e && s.id == ref.ID })
}

func (e *Emitter) Trigger(name string, data ...any) {
	var named []*subscription
	for _, s := range e.subscriptions {
		if s.name == name {
			named = append(named, s)
		}
	}
	callEvenAfterPanic(named, data)
}

func (e *Emitter) TryTrigger(evt obsidian.EventRef, args []any) {
	for _, s := range e.subscriptions {
		if evt.Source == e && s.id == evt.ID {
			s.callback(args...)
			return
		}
	}
}

func (e *Emitter) remove(match func(*subscription) bool) {
	e.subscriptions = slices.DeleteFunc(e.subscriptions, func(s *subscription) bool {
		s.removed = match(s)
		return s.removed
	})
}

func callEvenAfterPanic(subscriptions []*subscription, data []any) {
	if len(subscriptions) == 0 {
		return
	}
	defer callEvenAfterPanic(subscriptions[1:], data)
	if s := subscriptions[0]; !s.removed {
		s.callback(data...)
	}
}

func closurePointer(callback func(...any)) uintptr {
	return *(*uintptr)(unsafe.Pointer(&callback))
}
