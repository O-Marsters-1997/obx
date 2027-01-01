package vault

import (
	"maps"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type state struct {
	path string
	stat obsidian.FileStats
	note *note.Note
}

type triggerer interface {
	Trigger(name string, data ...any)
}

func (x *index) states() map[obsidian.TAbstractFile]state {
	out := make(map[obsidian.TAbstractFile]state, len(x.files)+len(x.folders))
	for p, f := range x.files {
		out[f] = state{path: p, stat: f.Stat, note: x.notes[p]}
	}
	for p, f := range x.folders {
		out[f] = state{path: p}
	}
	return out
}

func (x *index) announce() {
	before, written := x.announced, x.written
	after := x.states()
	x.announced, x.written = after, map[string]bool{}
	if before != nil {
		x.queue = append(x.queue, x.eventsBetween(before, after, written)...)
		x.deliverInOrder()
	}
}

func (x *index) deliverInOrder() {
	if x.delivering {
		return
	}
	x.delivering = true
	defer func() {
		x.delivering = false
		if len(x.queue) > 0 {
			x.deliverInOrder()
		}
	}()
	for len(x.queue) > 0 {
		next := x.queue[0]
		x.queue = x.queue[1:]
		next()
	}
}

func (x *index) eventsBetween(before, after map[obsidian.TAbstractFile]state, written map[string]bool) []func() {
	var files, metadata, resolves []func()
	raise := func(to *[]func(), on triggerer, name string, data ...any) {
		*to = append(*to, func() { on.Trigger(name, data...) })
	}
	resolved := false

	gone := byPath(before)
	slices.Reverse(gone)
	for _, f := range gone {
		if _, ok := after[f]; ok {
			continue
		}
		raise(&files, x.vault, "delete", f)
		if file, ok := f.(*obsidian.TFile); ok {
			resolved = true
			raise(&metadata, x.cache, "deleted", file, cacheOf(before[f].note))
		}
	}
	for _, f := range byPath(after) {
		now := after[f]
		old, existed := before[f]
		file, isFile := f.(*obsidian.TFile)
		renamed := existed && old.path != now.path
		modified := isFile && existed &&
			(written[now.path] || old.stat.Mtime != now.stat.Mtime || old.stat.Size != now.stat.Size)
		if !existed {
			raise(&files, x.vault, "create", f)
		}
		if renamed {
			raise(&files, x.vault, "rename", f, old.path)
		}
		if modified {
			raise(&files, x.vault, "modify", f)
		}
		if !isFile || existed && !renamed && !modified {
			continue
		}
		resolved = true
		if now.note != nil && (!existed || modified || old.note == nil) {
			raise(&metadata, x.cache, "changed", file, now.note.Raw, cacheOf(now.note))
			raise(&resolves, x.cache, "resolve", file)
		}
	}
	if resolved {
		raise(&resolves, x.cache, "resolved")
	}
	return slices.Concat(files, metadata, resolves)
}

func byPath(states map[obsidian.TAbstractFile]state) []obsidian.TAbstractFile {
	return slices.SortedFunc(maps.Keys(states), func(a, b obsidian.TAbstractFile) int {
		return strings.Compare(states[a].path, states[b].path)
	})
}
