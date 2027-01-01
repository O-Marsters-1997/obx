package events_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/events"
)

func TestComponent(t *testing.T) {
	var log []string
	note := func(s string) func() { return func() { log = append(log, s) } }
	component := func(name string) *events.Component {
		return events.NewComponent(events.Hooks{Onload: note("load " + name), Onunload: note("unload " + name)})
	}
	expect := func(t *testing.T, want ...string) {
		t.Helper()
		if diff := cmp.Diff(want, log); diff != "" {
			t.Errorf("calls (-want +got):\n%s", diff)
		}
		log = nil
	}

	t.Run("loads and unloads children with their registrations", func(t *testing.T) {
		var e events.Emitter
		parent, child, grandchild := component("parent"), component("child"), component("grandchild")
		child.AddChild(grandchild)
		parent.AddChild(child)
		parent.Load()
		parent.Load()
		expect(t, "load parent", "load child", "load grandchild")

		grandchild.RegisterEvent(e.On("x", func(...any) { log = append(log, "event") }))
		parent.Register(note("cleanup"))
		parent.Unload()
		parent.Unload()
		e.Trigger("x")
		expect(t, "unload grandchild", "unload child", "cleanup", "unload parent")
	})
	t.Run("adding to a loaded component loads, removing unloads", func(t *testing.T) {
		parent, child := component("parent"), component("child")
		parent.Load()
		parent.AddChild(child)
		parent.RemoveChild(child)
		parent.RemoveChild(child)
		parent.Unload()
		expect(t, "load parent", "load child", "unload child", "unload parent")
	})
	t.Run("does not load a child released while loading", func(t *testing.T) {
		parent := component("parent")
		parent.AddChild(events.NewComponent(events.Hooks{Onload: parent.Unload}))
		parent.AddChild(component("sibling"))
		parent.Load()
		expect(t, "load parent", "unload parent")
	})
	t.Run("releases registrations of a component that never loaded", func(t *testing.T) {
		c := events.NewComponent(events.Hooks{})
		c.Register(note("cleanup"))
		c.Unload()
		expect(t, "cleanup")
	})
}
