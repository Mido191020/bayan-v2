package parity

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

func TestOSC8VisualFragments(t *testing.T) {
	const uri = "https://example.com"
	const open = "\x1b]8;;" + uri + "\x1b\\"
	const closeLink = "\x1b]8;;\x1b\\"
	g := grid.New(40, 2)
	p := vt.NewParser(g)
	for _, b := range []byte(open + "Aא" + closeLink + "ב\r\n" + open + "Aא" + closeLink + "ב") {
		p.Feed([]byte{b})
	}
	var r render.Renderer
	out := string(r.RenderANSI(g, nil))
	ids := strings.Split(out, "\x1b]8;id=")
	if len(ids) != 5 {
		t.Fatalf("want two visual fragments per span, got %q", out)
	}
	var prev string
	for i, part := range ids[1:] {
		id, body, found := strings.Cut(part, ";"+uri+"\x1b\\")
		if !found || len(id) == 0 || len(id) >= 250 || !strings.HasPrefix(body, []string{"A" + closeLink + "ב", "א" + closeLink}[i%2]) {
			t.Fatalf("fragment %d: %q", i, part)
		}
		if (id == prev) != (i%2 == 1) {
			t.Fatalf("wrong ID grouping: %q", out)
		}
		prev = id
	}
	g.MarkDirty(0)
	g.MarkDirty(1)
	if got := string(r.RenderANSI(g, nil)); got != out {
		t.Fatalf("redraw changed links: %q", got)
	}
	p.Feed([]byte("\x1bc"))
	if got := string(r.RenderANSI(g, nil)); !strings.Contains(got, closeLink) {
		t.Fatalf("reset did not close link: %q", got)
	}
}

func TestOSC8Bounds(t *testing.T) {
	for _, tc := range []struct {
		uri, id string
		valid   bool
	}{
		{"https://" + strings.Repeat("a", 2075), "client", true},
		{"https://" + strings.Repeat("a", 2076), "client", false},
		{"https://go.dev", strings.Repeat("x", 250), false},
		{"https://go.dev", "bad\tid", false},
		{"https://go.dev/\u009c", "client", false},
	} {
		g := grid.New(20, 1)
		p := vt.NewParser(g)
		p.Feed([]byte("\x1b]8;id=old;https://old\aA\x1b]8;id=" + tc.id + ";" + tc.uri + "\aB"))
		lk := g.Cells[1].Link.Value()
		if tc.valid {
			if lk.URI != tc.uri || lk.ID != tc.id {
				t.Errorf("lost valid link of length %d", len(tc.uri))
			}
		} else if lk.URI != "" {
			t.Errorf("accepted invalid link or leaked previous link: %+v", lk)
		}
	}
}

func TestOSC8ContinuationAndClientID(t *testing.T) {
	const open = "\x1b]8;;https://a\a"
	const closeLink = "\x1b]8;;\a"
	for _, prefix := range []string{open + "xxxx", "\x1b]8;id=b1;https://a\axxxx" + closeLink + open} {
		g := grid.New(4, 2)
		vt.NewParser(g).Feed([]byte(prefix + "Aא" + closeLink + "ב"))
		out := string(new(render.Renderer).RenderANSI(g, nil))
		_, second, _ := strings.Cut(out, "\x1b[2;1H")
		parts := strings.Split(second, "\x1b]8;id=")
		if len(parts) != 3 {
			t.Errorf("missing fragment %q", out)
			continue
		}
		id, _, _ := strings.Cut(parts[1], ";")
		if id == "" || !strings.HasPrefix(parts[2], id+";") || strings.Contains(prefix, "id="+id+";") {
			t.Errorf("wrong generated ID %q", out)
		}
	}
}
