package events

import (
	"slices"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type Component struct {
	hooks    Hooks
	loaded   bool
	children []obsidian.Component
	cleanups []func()
}

type Hooks struct {
	Onload   func()
	Onunload func()
}

func NewComponent(hooks Hooks) *Component {
	return &Component{hooks: hooks}
}

func (c *Component) Load() {
	if c.loaded {
		return
	}
	c.loaded = true
	c.Onload()
	for _, child := range slices.Clone(c.children) {
		if slices.Contains(c.children, child) {
			child.Load()
		}
	}
}

func (c *Component) Onload() {
	if c.hooks.Onload != nil {
		c.hooks.Onload()
	}
}

func (c *Component) Unload() {
	wasLoaded := c.loaded
	c.loaded = false
	for len(c.children) > 0 {
		child := c.children[len(c.children)-1]
		c.children = c.children[:len(c.children)-1]
		child.Unload()
	}
	for len(c.cleanups) > 0 {
		cleanup := c.cleanups[len(c.cleanups)-1]
		c.cleanups = c.cleanups[:len(c.cleanups)-1]
		cleanup()
	}
	if wasLoaded {
		c.Onunload()
	}
}

func (c *Component) Onunload() {
	if c.hooks.Onunload != nil {
		c.hooks.Onunload()
	}
}

func (c *Component) AddChild(child obsidian.Component) obsidian.Component {
	c.children = append(c.children, child)
	if c.loaded {
		child.Load()
	}
	return child
}

func (c *Component) RemoveChild(child obsidian.Component) obsidian.Component {
	if i := slices.Index(c.children, child); i >= 0 {
		c.children = slices.Delete(c.children, i, i+1)
		child.Unload()
	}
	return child
}

func (c *Component) Register(cleanup func()) {
	c.cleanups = append(c.cleanups, cleanup)
}

func (c *Component) RegisterEvent(eventRef obsidian.EventRef) {
	c.Register(func() { eventRef.Source.Offref(eventRef) })
}
