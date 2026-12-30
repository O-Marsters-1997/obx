package bases_test

import (
	"math"
	"regexp"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/bases"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func str(s string) bases.String { return bases.String{Text: s} }

func num(n float64) bases.Number { return bases.Number{Number: n} }

func list(v ...obsidian.Value) bases.List { return bases.List{Values: v} }

func tfile(path string) *obsidian.TFile {
	return &obsidian.TFile{AbstractFile: obsidian.AbstractFile{Path: path}}
}

func TestValue_ToStringAndIsTruthy(t *testing.T) {
	t.Parallel()
	file := tfile("a/b.md")
	tests := []struct {
		name   string
		value  obsidian.Value
		text   string
		truthy bool
	}{
		{"null", bases.Null{}, "null", false},
		{"string", str("hi"), "hi", true},
		{"empty string", str(""), "", false},
		{"number", num(1.5), "1.5", true},
		{"whole number", num(3), "3", true},
		{"zero", num(0), "0", false},
		{"not a number", num(math.NaN()), "NaN", false},
		{"infinity", num(math.Inf(-1)), "-Infinity", true},
		{"true", bases.Boolean{Bool: true}, "true", true},
		{"false", bases.Boolean{}, "false", false},
		{"list", list(num(1), str("a"), nil), "1, a, null", true},
		{"empty list", list(), "", false},
		{"object", bases.NewObject(map[string]any{"b": []any{1, true}, "a": nil}), "{a: null, b: 1, true}", true},
		{"empty object", bases.NewObject(nil), "{}", false},
		{"link", bases.Link{String: str("[[a]]")}, "[[a]]", true},
		{"tag", bases.Tag{String: str("#a")}, "#a", true},
		{"url", bases.URL{String: str("https://a.b")}, "https://a.b", true},
		{"html", bases.HTML{String: str("<b>")}, "<b>", true},
		{"icon", bases.Icon{String: str("star")}, "star", true},
		{"image", bases.Image{String: str("a.png")}, "a.png", true},
		{"file", bases.File{File: file}, "a/b.md", true},
		{"no file", bases.File{}, "", false},
		{"regexp", bases.RegExp{Pattern: regexp.MustCompile("a+")}, "/a+/", true},
		{"no regexp", bases.RegExp{}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.value.ToString(); got != tt.text {
				t.Errorf("ToString() = %q, want %q", got, tt.text)
			}
			if got := tt.value.IsTruthy(); got != tt.truthy {
				t.Errorf("IsTruthy() = %v, want %v", got, tt.truthy)
			}
		})
	}
}

func TestEquals(t *testing.T) {
	t.Parallel()
	object := func(v any) bases.Object { return bases.NewObject(map[string]any{"k": v}) }
	tests := []struct {
		name         string
		a, b         obsidian.Value
		equal, loose bool
	}{
		{"both nil", nil, nil, true, true},
		{"one nil", str("a"), nil, false, false},
		{"null", bases.Null{}, bases.Null{}, true, true},
		{"null and text", bases.Null{}, str("null"), false, false},
		{"text and null", str("null"), bases.Null{}, false, false},
		{"string", str("a"), str("a"), true, true},
		{"different strings", str("a"), str("b"), false, false},
		{"number and string", num(1), str("1"), false, true},
		{"boolean and string", bases.Boolean{Bool: true}, str("true"), false, true},
		{"number", num(2), num(2), true, true},
		{"boolean", bases.Boolean{}, bases.Boolean{}, true, true},
		{"link", bases.Link{String: str("a")}, bases.Link{String: str("a")}, true, true},
		{"link and tag", bases.Link{String: str("a")}, bases.Tag{String: str("a")}, false, true},
		{"tag", bases.Tag{String: str("a")}, bases.Tag{String: str("a")}, true, true},
		{"url", bases.URL{String: str("a")}, bases.URL{String: str("a")}, true, true},
		{"html", bases.HTML{String: str("a")}, bases.HTML{String: str("a")}, true, true},
		{"icon", bases.Icon{String: str("a")}, bases.Icon{String: str("a")}, true, true},
		{"image", bases.Image{String: str("a")}, bases.Image{String: str("a")}, true, true},
		{"list", list(num(1)), list(num(1)), true, true},
		{"list of mixed types", list(num(1)), list(str("1")), false, true},
		{"list of another length", list(num(1)), list(), false, false},
		{"object", object(1), object(1), true, true},
		{"object of mixed types", object(1), object("1"), false, true},
		{"object with another key", object(1), bases.NewObject(map[string]any{"j": 1}), false, false},
		{"object and string", object(1), str("{k: 1}"), false, false},
		{"list and string", list(num(1)), str("1"), false, false},
		{"list and object", list(), bases.NewObject(nil), false, false},
		{"parsed link", bases.Link{String: str("[[a]]")}, bases.ParseLink("[[a]]"), true, true},
		{"file", bases.File{File: tfile("a")}, bases.File{File: tfile("a")}, true, true},
		{"file and path", bases.File{File: tfile("a")}, str("a"), false, true},
		{"regexp", bases.RegExp{Pattern: regexp.MustCompile("a")}, bases.RegExp{Pattern: regexp.MustCompile("a")}, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := bases.Equals(tt.a, tt.b); got != tt.equal {
				t.Errorf("Equals(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.equal)
			}
			for _, pair := range [][2]obsidian.Value{{tt.a, tt.b}, {tt.b, tt.a}} {
				if got := bases.LooseEquals(pair[0], pair[1]); got != tt.loose {
					t.Errorf("LooseEquals(%v, %v) = %v, want %v", pair[0], pair[1], got, tt.loose)
				}
			}
		})
	}
}

func TestNull_LooseEquals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		other obsidian.Value
		want  bool
	}{
		{"null", bases.Null{}, true},
		{"the word null", str("null"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (bases.Null{}).LooseEquals(tt.other); got != tt.want {
				t.Errorf("Null.LooseEquals(%v) = %v, want %v", tt.other, got, tt.want)
			}
		})
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	l := list(num(1), str("b"))

	t.Run("includes loosely", func(t *testing.T) {
		t.Parallel()
		if !l.Includes(str("1")) || l.Includes(str("c")) {
			t.Errorf("Includes(1), Includes(c) = %v, %v, want true, false", l.Includes(str("1")), l.Includes(str("c")))
		}
	})
	t.Run("get", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name  string
			index int
			want  obsidian.Value
		}{
			{"negative", -1, bases.Null{}},
			{"first", 0, num(1)},
			{"past the end", 2, bases.Null{}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				if diff := cmp.Diff(tt.want, l.Get(tt.index)); diff != "" {
					t.Errorf("Get(%d) mismatch (-want +got):\n%s", tt.index, diff)
				}
			})
		}
	})
	t.Run("concat leaves both lists alone", func(t *testing.T) {
		t.Parallel()
		got := l.Concat(list(num(3)))
		if got.Length() != 3 || l.Length() != 2 || got.ToString() != "1, b, 3" {
			t.Errorf("Concat() = %q of %d, original %d", got.ToString(), got.Length(), l.Length())
		}
	})
}

func TestObject(t *testing.T) {
	t.Parallel()
	o := bases.NewObject(map[string]any{
		"text": "a", "number": 2, "nested": map[string]any{"x": false}, "value": bases.Tag{String: str("#t")},
	})

	t.Run("get wraps the entry", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			key  string
			want obsidian.Value
		}{
			{"text", str("a")},
			{"number", num(2)},
			{"value", bases.Tag{String: str("#t")}},
			{"missing", bases.Null{}},
		}
		for _, tt := range tests {
			t.Run(tt.key, func(t *testing.T) {
				t.Parallel()
				if diff := cmp.Diff(tt.want, o.Get(tt.key)); diff != "" {
					t.Errorf("Get(%q) mismatch (-want +got):\n%s", tt.key, diff)
				}
			})
		}
		if got := o.Get("nested").ToString(); got != "{x: false}" {
			t.Errorf("Get(nested) = %q, want {x: false}", got)
		}
	})
	t.Run("get wraps what YAML and Go hold", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name  string
			entry any
			want  string
		}{
			{"int64", int64(1), "1"},
			{"uint64", uint64(2), "2"},
			{"float64", 2.5, "2.5"},
			{"day", time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), "2025-01-02"},
			{"datetime", time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), "2025-01-02T03:04:05"},
			{"file", tfile("a.md"), "a.md"},
			{"regexp", regexp.MustCompile("a"), "/a/"},
			{"anything else", int32(7), "7"},
			{"nil value pointer", (*bases.Date)(nil), "null"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				got := bases.NewObject(map[string]any{"k": tt.entry}).Get("k").ToString()
				if got != tt.want {
					t.Errorf("Get(k).ToString() of %v = %q, want %q", tt.entry, got, tt.want)
				}
			})
		}
	})
	t.Run("is empty", func(t *testing.T) {
		t.Parallel()
		if o.IsEmpty() || !bases.NewObject(nil).IsEmpty() {
			t.Error("IsEmpty() is true for a filled object or false for an empty one")
		}
	})
}

func FuzzParseLink(f *testing.F) {
	for _, seed := range []string{"[[a]]", "[[a|b]]", "[[", "---\n[[a]]"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if got := bases.ParseLink(input); got != nil && got.ToString() != input {
			t.Errorf("ParseLink(%q).ToString() = %q, want the input", input, got.ToString())
		}
	})
}

func TestParseLink(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"[[Welcome]]", "[[Welcome|Example Link]]", "[[a#b]]"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			got := bases.ParseLink(input)
			if got == nil || got.ToString() != input {
				t.Errorf("ParseLink(%q) = %v", input, got)
			}
		})
	}
	for _, input := range []string{"", "Welcome", "![[a]]", "see [[a]]", "[[a]][[b]]", "[a](b.md)", "`[[a]]`"} {
		t.Run("rejects "+input, func(t *testing.T) {
			t.Parallel()
			if got := bases.ParseLink(input); got != nil {
				t.Errorf("ParseLink(%q) = %v, want nil", input, got)
			}
		})
	}
}
