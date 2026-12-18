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
		var r render.Renderer
		out := string(r.RenderANSI(g, nil))
		first, second, _ := strings.Cut(out, "\x1b[2;1H")
		parts := strings.Split(second, "\x1b]8;id=")
		if len(parts) != 3 {
			t.Errorf("missing fragment %q", out)
			continue
		}
		id, _, _ := strings.Cut(parts[1], ";")
		if id == "" || !strings.HasPrefix(parts[2], id+";") || strings.Contains(prefix, "id="+id+";") {
			t.Errorf("wrong generated ID %q", out)
		}
		if prefix == open+"xxxx" {
			if !strings.Contains(first, "\x1b]8;id="+id+";https://a\x1b\\xxxx") {
				t.Errorf("wrapped head missing shared ID: %q", out)
			}
		} else {
			g.CursorY = 0
			g.EraseInLine(2)
			g.MarkDirty(1)
			if got := string(r.RenderANSI(g, nil)); strings.Count(got, "\x1b]8;id="+id+";") != 2 {
				t.Errorf("erasing explicit ID changed generated ID: %q", got)
			}
		}
	}
}

func TestOSC8WrappedASCII(t *testing.T) {
	g := grid.New(4, 3)
	p := vt.NewParser(g)
	var r render.Renderer
	p.Feed([]byte("\x1b]8;;https://a\axxxx"))
	r.RenderANSI(g, nil) // The head is clean when the next write wraps.
	p.Feed([]byte("yyyyzz"))
	out := string(r.RenderANSI(g, nil))
	_, rest, ok := strings.Cut(out, "\x1b]8;id=")
	id, _, _ := strings.Cut(rest, ";")
	if !ok || id == "" {
		t.Fatalf("missing wrapped link: %q", out)
	}
	open := "\x1b]8;id=" + id + ";https://a\x1b\\"
	for _, part := range []string{"xxxx", "yyyy", "zz"} {
		if !strings.Contains(out, open+part) {
			t.Errorf("missing fragment %q in %q", part, out)
		}
	}
	g.MarkDirty(2)
	if got := string(r.RenderANSI(g, nil)); !strings.Contains(got, open+"zz") {
		t.Fatalf("partial repaint changed ID: %q", got)
	}
}

func TestBackgroundResetBeforeEmptyRowErase(t *testing.T) {
	g := grid.New(8, 2)
	vt.NewParser(g).Feed([]byte("\x1b[41mX"))
	g.MarkDirty(1)
	out := string(new(render.Renderer).RenderANSI(g, nil))
	if !strings.Contains(out, "\x1b[0m\x1b[2;1H\x1b[0K") {
		t.Fatalf("background not reset before erase: %q", out)
	}
}

func TestOSC8DirtyHeadReservesCleanClientID(t *testing.T) {
	const uri = "https://example.com"
	const closeLink = "\x1b]8;;\x1b\\"
	g := grid.New(4, 3)
	p := vt.NewParser(g)
	var r render.Renderer
	// The linked prefix of אAB is contiguous in LTR but splits in RTL (ABא).
	p.Feed([]byte("abcd\x1b]8;;" + uri + "\aאA" + closeLink + "B\r\n\x1b]8;id=b1;" + uri + "\aX" + closeLink))
	initial := string(r.RenderANSI(g, nil))
	if g.ParagraphStart(1) != 0 || !strings.Contains(initial, "\x1b]8;;"+uri+"\x1b\\אA") || !strings.Contains(initial, "\x1b]8;id=b1;"+uri+"\x1b\\X") {
		t.Fatalf("unexpected initial links: %q", initial)
	}
	p.Feed([]byte("\x1b[1;1Hأبجد"))
	if !g.IsDirty(0) || g.IsDirty(1) || g.IsDirty(2) {
		t.Fatal("only the paragraph head should be dirty")
	}
	out := string(r.RenderANSI(g, nil))
	parts := strings.Split(out, "\x1b]8;id=")
	if len(parts) != 3 {
		t.Fatalf("expected two fragments: %q", out)
	}
	id, _, _ := strings.Cut(parts[1], ";")
	if id == "" || id == "b1" || strings.Count(out, "\x1b]8;id="+id+";"+uri+"\x1b\\") != 2 {
		t.Fatalf("expected a shared ID distinct from b1: %q", out)
	}
}
