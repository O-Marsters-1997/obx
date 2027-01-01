package canvas_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/canvas"
)

const board = `{
	"nodes":[
		{"id":"f","type":"file","file":"Note.md","subpath":"#Top","x":-40,"y":0,"width":400,"height":300.5,"color":"1","nodeExtra":{"big":12345678901234567890}},
		{"id":"t","type":"text","text":"a <b> & c","x":0,"y":0,"width":1,"height":1,"url":"kept on a text node"},
		{"id":"l","type":"link","url":"https://example.com","x":0,"y":0,"width":1,"height":1,"color":null},
		{"id":"g","type":"group","label":"G","background":"bg.png","backgroundStyle":"ratio","x":0,"y":0,"width":1,"height":1}
	],
	"edges":[
		{"id":"e","fromNode":"f","fromSide":"right","fromEnd":"none","toNode":"t","toSide":"left","toEnd":"arrow","color":"#ff0000","label":"to","edgeExtra":true}
	],
	"canvasExtra":[1,2]
}`

func parse(t *testing.T, data string) *canvas.Canvas {
	t.Helper()
	c, err := canvas.Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse(%q): %v", data, err)
	}
	return c
}

func encode(t *testing.T, c *canvas.Canvas) string {
	t.Helper()
	data, err := c.Encode()
	if err != nil {
		t.Fatalf("Encode(): %v", err)
	}
	return string(data)
}

func TestParse(t *testing.T) {
	t.Parallel()

	t.Run("fields", func(t *testing.T) {
		t.Parallel()
		got := parse(t, `{"nodes":[{"id":"t","type":"text","text":"hi","url":"u","x":1,"y":2,"width":3,"height":4}]}`)
		text := "hi"
		want := &canvas.Canvas{Nodes: []canvas.Node{{
			ID: "t", Type: canvas.NodeText, Text: &text, X: 1, Y: 2, Width: 3, Height: 4,
			Extra: map[string]json.RawMessage{"url": json.RawMessage(`"u"`)},
		}}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Parse() (-want +got):\n%s", diff)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		t.Parallel()
		if diff := cmp.Diff(&canvas.Canvas{}, parse(t, "")); diff != "" {
			t.Errorf("Parse() (-want +got):\n%s", diff)
		}
	})

	rejected := []struct{ name, data string }{
		{"not JSON", `{`},
		{"not an object", `[]`},
		{"nodes not a list", `{"nodes":{}}`},
		{"node not an object", `{"nodes":[1]}`},
		{"null node", `{"nodes":[null]}`},
		{"field of the wrong type", `{"nodes":[{"id":"a","type":"text","x":"left"}]}`},
		{"edge field of the wrong type", `{"edges":[{"id":1}]}`},
		{"node without a type", `{"nodes":[{"id":"a","x":0,"y":0,"width":1,"height":1}]}`},
		{"node with a null position", `{"nodes":[{"id":"a","type":"text","x":null,"y":0,"width":1,"height":1}]}`},
		{"edge without its ends", `{"edges":[{"id":"e"}]}`},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := canvas.Parse([]byte(tt.data)); err == nil {
				t.Errorf("Parse(%q) succeeded, want error", tt.data)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(board))
	f.Add([]byte(`{"nodes":null,"edges":[],"a":{"b":null}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := canvas.Parse(data)
		if err != nil {
			return
		}
		first := encode(t, c)
		if second := encode(t, parse(t, first)); second != first {
			t.Errorf("Encode(Parse(%q)) = %q, want it unchanged", first, second)
		}
	})
}

func TestCanvas_Encode(t *testing.T) {
	t.Parallel()

	t.Run("unchanged canvas", func(t *testing.T) {
		t.Parallel()
		if diff := cmp.Diff(board, encode(t, parse(t, board))); diff != "" {
			t.Errorf("Encode() (-want +got):\n%s", diff)
		}
	})

	t.Run("one changed node", func(t *testing.T) {
		t.Parallel()
		c := parse(t, board)
		c.Nodes[0].X = 100
		want := strings.Replace(board, `"x":-40`, `"x":100`, 1)
		if diff := cmp.Diff(want, encode(t, c)); diff != "" {
			t.Errorf("Encode() (-want +got):\n%s", diff)
		}
	})

	unchanged := []struct{ name, data string }{
		{"empty object", `{}`},
		{"empty lists", "{\n\t\"nodes\":[],\n\t\"edges\":[]\n}"},
		{"null lists", "{\n\t\"edges\":null,\n\t\"nodes\":null\n}"},
	}
	for _, tt := range unchanged {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := encode(t, parse(t, tt.data)); got != tt.data {
				t.Errorf("Encode() = %q, want %q", got, tt.data)
			}
		})
	}
}
