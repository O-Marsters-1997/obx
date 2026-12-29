package links

import (
	"iter"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type Reason string

const (
	Resolved  Reason = ""
	Missing   Reason = "missing"
	Ambiguous Reason = "ambiguous"
)

type Resolver struct {
	byPath map[string][]string
	byName map[string][]string
}

func NewResolver(paths iter.Seq[string]) Resolver {
	r := Resolver{byPath: map[string][]string{}, byName: map[string][]string{}}
	for p := range paths {
		r.byPath[strings.ToLower(p)] = append(r.byPath[strings.ToLower(p)], p)
		name := strings.ToLower(path.Base(p))
		r.byName[name] = append(r.byName[name], p)
	}
	return r
}

func (r Resolver) Resolve(link, source string) (string, Reason) {
	if link == "" {
		return source, Resolved
	}
	target := strings.TrimPrefix(link, "/")
	if isRelative(link) {
		target = path.Join(path.Dir(source), link)
	}
	for _, p := range []string{target, target + ".md"} {
		if dest, reason := pick(r.byPath[strings.ToLower(p)], func(c string) bool { return c == p }); reason != Missing {
			return dest, reason
		}
	}
	if strings.Contains(link, "/") {
		return "", Missing
	}
	for _, name := range []string{link, link + ".md"} {
		if dest, reason := pick(r.byName[strings.ToLower(name)], func(c string) bool { return path.Base(c) == name }); reason != Missing {
			return dest, reason
		}
	}
	return "", Missing
}

func pick(candidates []string, sameCase func(string) bool) (string, Reason) {
	if len(candidates) > 1 {
		if exact := slices.DeleteFunc(slices.Clone(candidates), func(c string) bool { return !sameCase(c) }); len(exact) == 1 {
			candidates = exact
		}
	}
	switch len(candidates) {
	case 0:
		return "", Missing
	case 1:
		return candidates[0], Resolved
	default:
		return "", Ambiguous
	}
}

func (r Resolver) Shortest(dest, source string, omitExt bool) string {
	name, full := path.Base(dest), dest
	if omitExt {
		name, full = trimMarkdown(name), trimMarkdown(full)
	}
	if got, _ := r.Resolve(name, source); got == dest {
		return name
	}
	return full
}

func (r Resolver) Restyle(old, dest, source string) string {
	omitExt := !IsMarkdown(old)
	full := dest
	if omitExt {
		full = trimMarkdown(full)
	}
	switch {
	case isRelative(old):
		rel, err := filepath.Rel(path.Dir(source), full)
		if err != nil {
			return full
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, "../") {
			rel = "./" + rel
		}
		return rel
	case strings.HasPrefix(old, "/"):
		return "/" + full
	case strings.Contains(old, "/"):
		return full
	default:
		return r.Shortest(dest, source, omitExt)
	}
}

func IsMarkdown(p string) bool {
	return strings.EqualFold(path.Ext(p), ".md")
}

func isRelative(link string) bool {
	return strings.HasPrefix(link, "./") || strings.HasPrefix(link, "../")
}

func trimMarkdown(p string) string {
	if IsMarkdown(p) {
		return p[:len(p)-len(".md")]
	}
	return p
}
