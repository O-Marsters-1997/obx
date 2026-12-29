package vault

import (
	"iter"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/obx/api"
)

type resolver struct {
	byPath map[string][]string
	byName map[string][]string
}

func newResolver(paths iter.Seq[string]) resolver {
	r := resolver{byPath: map[string][]string{}, byName: map[string][]string{}}
	for p := range paths {
		r.byPath[strings.ToLower(p)] = append(r.byPath[strings.ToLower(p)], p)
		name := strings.ToLower(path.Base(p))
		r.byName[name] = append(r.byName[name], p)
	}
	return r
}

func (r resolver) resolve(link, source string) (string, api.Reason) {
	if link == "" {
		return source, ""
	}
	target := strings.TrimPrefix(link, "/")
	if isRelative(link) {
		target = path.Join(path.Dir(source), link)
	}
	for _, p := range []string{target, target + ".md"} {
		if dest, reason := pick(r.byPath[strings.ToLower(p)], func(c string) bool { return c == p }); reason != api.ReasonMissing {
			return dest, reason
		}
	}
	if strings.Contains(link, "/") {
		return "", api.ReasonMissing
	}
	for _, name := range []string{link, link + ".md"} {
		if dest, reason := pick(r.byName[strings.ToLower(name)], func(c string) bool { return path.Base(c) == name }); reason != api.ReasonMissing {
			return dest, reason
		}
	}
	return "", api.ReasonMissing
}

func pick(candidates []string, sameCase func(string) bool) (string, api.Reason) {
	if len(candidates) > 1 {
		if exact := slices.DeleteFunc(slices.Clone(candidates), func(c string) bool { return !sameCase(c) }); len(exact) == 1 {
			candidates = exact
		}
	}
	switch len(candidates) {
	case 0:
		return "", api.ReasonMissing
	case 1:
		return candidates[0], ""
	default:
		return "", api.ReasonAmbiguous
	}
}

func (r resolver) shortest(dest, source string, omitExt bool) string {
	name, full := path.Base(dest), dest
	if omitExt {
		name, full = trimMarkdown(name), trimMarkdown(full)
	}
	if got, _ := r.resolve(name, source); got == dest {
		return name
	}
	return full
}

func (r resolver) restyle(old, dest, source string) string {
	omitExt := !isMarkdown(old)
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
		return r.shortest(dest, source, omitExt)
	}
}

func isRelative(link string) bool {
	return strings.HasPrefix(link, "./") || strings.HasPrefix(link, "../")
}

func trimMarkdown(p string) string {
	if isMarkdown(p) {
		return p[:len(p)-len(".md")]
	}
	return p
}
