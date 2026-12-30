package bases

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

const (
	ValueType   = "value"
	BooleanType = "boolean"
	NumberType  = "number"
	StringType  = "string"
	ListType    = "list"
	ObjectType  = "object"
)

type (
	Null    struct{}
	String  struct{ Text string }
	Number  struct{ Number float64 }
	Boolean struct{ Bool bool }
	List    struct{ Values []obsidian.Value }
	Object  struct{ entries map[string]any }
	Link    struct{ String }
	Tag     struct{ String }
	URL     struct{ String }
	HTML    struct{ String }
	Icon    struct{ String }
	Image   struct{ String }
	File    struct{ File *obsidian.TFile }
	RegExp  struct{ Pattern *regexp.Regexp }
)

func Equals(a, b obsidian.Value) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equals(b)
}

func LooseEquals(a, b obsidian.Value) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.LooseEquals(b)
}

func orNull(v obsidian.Value) obsidian.Value {
	if v == nil {
		return Null{}
	}
	return v
}

func sameText(a, b obsidian.Value) bool {
	if _, null := orNull(b).(Null); null {
		return false
	}
	return a.ToString() == b.ToString()
}

func (n Null) ToString() string { return "null" }

func (n Null) IsTruthy() bool { return false }

func (n Null) Equals(other obsidian.Value) bool {
	_, ok := other.(Null)
	return ok
}

func (n Null) LooseEquals(other obsidian.Value) bool { return n.Equals(other) }

func (s String) ToString() string { return s.Text }

func (s String) IsTruthy() bool { return s.Text != "" }

func (s String) Equals(other obsidian.Value) bool {
	o, ok := other.(String)
	return ok && o == s
}

func (s String) LooseEquals(other obsidian.Value) bool {
	switch other.(type) {
	case Date, RelativeDate, Duration:
		return other.LooseEquals(s)
	}
	return sameText(s, other)
}

func (l Link) Equals(other obsidian.Value) bool {
	o, ok := other.(Link)
	return ok && o == l
}

func (t Tag) Equals(other obsidian.Value) bool {
	o, ok := other.(Tag)
	return ok && o == t
}

func (u URL) Equals(other obsidian.Value) bool {
	o, ok := other.(URL)
	return ok && o == u
}

func (h HTML) Equals(other obsidian.Value) bool {
	o, ok := other.(HTML)
	return ok && o == h
}

func (i Icon) Equals(other obsidian.Value) bool {
	o, ok := other.(Icon)
	return ok && o == i
}

func (i Image) Equals(other obsidian.Value) bool {
	o, ok := other.(Image)
	return ok && o == i
}

func ParseLink(input string) *Link {
	links := note.Parse(input).Cache.Links
	if len(links) != 1 || links[0].Original != input || !strings.HasPrefix(input, "[[") {
		return nil
	}
	return &Link{String{input}}
}

func (n Number) ToString() string {
	switch {
	case math.IsInf(n.Number, 1):
		return "Infinity"
	case math.IsInf(n.Number, -1):
		return "-Infinity"
	}
	return strconv.FormatFloat(n.Number, 'f', -1, 64)
}

func (n Number) IsTruthy() bool { return n.Number != 0 && !math.IsNaN(n.Number) }

func (n Number) Equals(other obsidian.Value) bool {
	o, ok := other.(Number)
	return ok && o == n
}

func (n Number) LooseEquals(other obsidian.Value) bool { return sameText(n, other) }

func (b Boolean) ToString() string { return strconv.FormatBool(b.Bool) }

func (b Boolean) IsTruthy() bool { return b.Bool }

func (b Boolean) Equals(other obsidian.Value) bool {
	o, ok := other.(Boolean)
	return ok && o == b
}

func (b Boolean) LooseEquals(other obsidian.Value) bool { return sameText(b, other) }

func (l List) ToString() string {
	parts := make([]string, len(l.Values))
	for i := range l.Values {
		parts[i] = l.Get(i).ToString()
	}
	return strings.Join(parts, ", ")
}

func (l List) IsTruthy() bool { return len(l.Values) > 0 }

func (l List) Equals(other obsidian.Value) bool { return l.same(other, Equals) }

func (l List) LooseEquals(other obsidian.Value) bool { return l.same(other, LooseEquals) }

func (l List) same(other obsidian.Value, equal func(a, b obsidian.Value) bool) bool {
	o, ok := other.(List)
	return ok && slices.EqualFunc(l.Values, o.Values, func(a, b obsidian.Value) bool {
		return equal(orNull(a), orNull(b))
	})
}

func (l List) Includes(value obsidian.Value) bool {
	return slices.ContainsFunc(l.Values, func(v obsidian.Value) bool { return orNull(v).LooseEquals(value) })
}

func (l List) Length() int { return len(l.Values) }

func (l List) Get(index int) obsidian.Value {
	if index < 0 || index >= len(l.Values) {
		return Null{}
	}
	return orNull(l.Values[index])
}

func (l List) Concat(other List) List { return List{slices.Concat(l.Values, other.Values)} }

func NewObject(entries map[string]any) Object { return Object{entries} }

func (o Object) Get(key string) obsidian.Value { return wrap(o.entries[key]) }

func (o Object) IsEmpty() bool { return len(o.entries) == 0 }

func (o Object) IsTruthy() bool { return !o.IsEmpty() }

func (o Object) ToString() string {
	parts := make([]string, 0, len(o.entries))
	for _, key := range slices.Sorted(maps.Keys(o.entries)) {
		parts = append(parts, key+": "+o.Get(key).ToString())
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func (o Object) Equals(other obsidian.Value) bool { return o.same(other, Equals) }

func (o Object) LooseEquals(other obsidian.Value) bool { return o.same(other, LooseEquals) }

func (o Object) same(other obsidian.Value, equal func(a, b obsidian.Value) bool) bool {
	p, ok := other.(Object)
	if !ok || len(o.entries) != len(p.entries) {
		return false
	}
	for key := range o.entries {
		if _, ok := p.entries[key]; !ok || !equal(o.Get(key), p.Get(key)) {
			return false
		}
	}
	return true
}

func wrap(v any) obsidian.Value {
	switch v := v.(type) {
	case nil:
		return Null{}
	case obsidian.Value:
		return v
	case string:
		return String{v}
	case bool:
		return Boolean{v}
	case int:
		return Number{float64(v)}
	case int64:
		return Number{float64(v)}
	case uint64:
		return Number{float64(v)}
	case float64:
		return Number{v}
	case time.Time:
		return Date{Time: v, HasTime: !v.Equal(dateOnly(v))}
	case []any:
		values := make([]obsidian.Value, len(v))
		for i, item := range v {
			values[i] = wrap(item)
		}
		return List{values}
	case map[string]any:
		return Object{v}
	case *obsidian.TFile:
		return File{v}
	case *regexp.Regexp:
		return RegExp{v}
	default:
		return String{fmt.Sprint(v)}
	}
}

func (f File) ToString() string {
	if f.File == nil {
		return ""
	}
	return f.File.Path
}

func (f File) IsTruthy() bool { return f.File != nil }

func (f File) Equals(other obsidian.Value) bool {
	o, ok := other.(File)
	return ok && f.ToString() == o.ToString()
}

func (f File) LooseEquals(other obsidian.Value) bool { return sameText(f, other) }

func (r RegExp) ToString() string {
	if r.Pattern == nil {
		return ""
	}
	return "/" + r.Pattern.String() + "/"
}

func (r RegExp) IsTruthy() bool { return r.Pattern != nil }

func (r RegExp) Equals(other obsidian.Value) bool {
	o, ok := other.(RegExp)
	return ok && r.ToString() == o.ToString()
}

func (r RegExp) LooseEquals(other obsidian.Value) bool { return sameText(r, other) }
