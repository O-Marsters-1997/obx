package events_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/events"
)

func TestEmitter(t *testing.T) {
	var got []string
	record := func(who string) func(...any) {
		return func(data ...any) { got = append(got, who+":"+data[0].(string)) }
	}
	expect := func(t *testing.T, want ...string) {
		t.Helper()
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("calls (-want +got):\n%s", diff)
		}
		got = nil
	}

	t.Run("Off removes only that callback", func(t *testing.T) {
		var e events.Emitter
		a, b := record("a"), record("b")
		e.On("x", a)
		e.On("x", b)
		e.On("y", a)
		e.Off("x", a)
		e.Trigger("x", "1")
		e.Trigger("y", "2")
		expect(t, "b:1", "a:2")
	})
	t.Run("Offref and TryTrigger", func(t *testing.T) {
		var e, other events.Emitter
		ref := e.On("x", record("a"))
		other.On("x", record("other"))
		other.Offref(ref)
		other.TryTrigger(ref, []any{"no"})
		e.TryTrigger(ref, []any{"1"})
		e.Offref(ref)
		e.TryTrigger(ref, []any{"2"})
		e.Trigger("x", "3")
		other.Trigger("x", "4")
		expect(t, "a:1", "other:4")
	})
	t.Run("a callback removed during a trigger does not run", func(t *testing.T) {
		var e events.Emitter
		b := record("b")
		e.On("x", func(...any) { e.Off("x", b) })
		e.On("x", b)
		e.Trigger("x", "1")
		expect(t)
	})
	t.Run("a panic does not stop the later callbacks", func(t *testing.T) {
		var e events.Emitter
		e.On("x", func(...any) { panic("boom") })
		e.On("x", record("b"))
		func() {
			defer func() {
				if r := recover(); r != "boom" {
					t.Errorf("recover() = %v, want boom", r)
				}
			}()
			e.Trigger("x", "1")
		}()
		expect(t, "b:1")
	})
}
