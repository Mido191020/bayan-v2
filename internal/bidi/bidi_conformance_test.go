package bidi

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/ucd"
)

func TestBidiCharacterTestConformance(t *testing.T) {
	path := filepath.Join("testdata", "BidiCharacterTest.txt")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()

	var scr Scratch
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	total, lineNo := 0, 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) != 5 {
			t.Fatalf("malformed line %d", lineNo)
		}
		cpStrs := strings.Fields(fields[0])
		runes := make([]rune, len(cpStrs))
		for i, s := range cpStrs {
			v, err := strconv.ParseUint(s, 16, 32)
			if err != nil || v > 0x10ffff {
				t.Fatalf("invalid code point %q at line %d", s, lineNo)
			}
			runes[i] = rune(v)
		}
		paraDirVal, err := strconv.Atoi(strings.TrimSpace(fields[1]))
		if err != nil || paraDirVal < 0 || paraDirVal > 2 {
			t.Fatalf("invalid direction at line %d", lineNo)
		}
		dir := DirAuto
		switch paraDirVal {
		case 0:
			dir = DirLTR
		case 1:
			dir = DirRTL
		}
		wantPara, err := strconv.Atoi(strings.TrimSpace(fields[2]))
		if err != nil {
			t.Fatalf("invalid paragraph level at line %d", lineNo)
		}

		scr.classes = growSlice(scr.classes, len(runes))
		for i, r := range runes {
			scr.classes[i] = ucd.LookupBidi(r)
		}
		// The fixtures specify L2 order, before display-specific cluster handling.
		levels, order, gotPara := reorderWithClasses(runes, scr.classes, dir, &scr)
		checkVector(t, lineNo, dir, levels, order, strings.Fields(fields[3]), strings.Fields(fields[4]))
		if int(gotPara) != wantPara {
			t.Fatalf("line %d: paraLevel=%d, want %d (runes=%q)", lineNo, gotPara, wantPara, fields[0])
		}
		total++
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	if total == 0 {
		t.Fatal("no vectors parsed from BidiCharacterTest.txt")
	}
	t.Logf("verified %d BidiCharacterTest.txt vectors", total)
}

func TestBidiTestConformance(t *testing.T) {
	path := filepath.Join("testdata", "BidiTest.txt")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()

	classMap := map[string]ucd.BidiClass{
		"L": ucd.BidiL, "R": ucd.BidiR, "AL": ucd.BidiAL,
		"EN": ucd.BidiEN, "ES": ucd.BidiES, "ET": ucd.BidiET,
		"AN": ucd.BidiAN, "CS": ucd.BidiCS, "NSM": ucd.BidiNSM,
		"BN": ucd.BidiBN, "B": ucd.BidiB, "S": ucd.BidiS,
		"WS": ucd.BidiWS, "ON": ucd.BidiON,
		"LRE": ucd.BidiLRE, "LRO": ucd.BidiLRO, "RLE": ucd.BidiRLE,
		"RLO": ucd.BidiRLO, "PDF": ucd.BidiPDF,
		"LRI": ucd.BidiLRI, "RLI": ucd.BidiRLI, "FSI": ucd.BidiFSI,
		"PDI": ucd.BidiPDI,
	}

	var scr Scratch
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	total, lineNo := 0, 0
	var wantLevels, wantOrder []string
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "@Levels:"):
			wantLevels = strings.Fields(strings.TrimPrefix(line, "@Levels:"))
			continue
		case strings.HasPrefix(line, "@Reorder:"):
			wantOrder = strings.Fields(strings.TrimPrefix(line, "@Reorder:"))
			continue
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "@"):
			continue
		}
		input, mask, _ := strings.Cut(line, ";")
		bitset, err := strconv.ParseUint(strings.TrimSpace(mask), 16, 8)
		if err != nil || bitset == 0 || bitset > 7 {
			t.Fatalf("invalid mask at line %d", lineNo)
		}
		toks := strings.Fields(input)
		classes := make([]ucd.BidiClass, len(toks))
		for i, tok := range toks {
			c, ok := classMap[tok]
			if !ok {
				t.Fatalf("unknown class %q at line %d", tok, lineNo)
			}
			classes[i] = c
		}
		for bit, dir := range []ParagraphDir{DirAuto, DirLTR, DirRTL} {
			if bitset&(1<<bit) != 0 {
				levels, order, _ := ReorderClasses(classes, dir, &scr)
				checkVector(t, lineNo, dir, levels, order, wantLevels, wantOrder)
				total++
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Fatal("no vectors parsed from BidiTest.txt")
	}
	t.Logf("verified %d BidiTest.txt vectors", total)
}

func checkVector(t *testing.T, line int, dir ParagraphDir, levels []uint8, order []int, wantLevels, wantOrder []string) {
	if len(levels) != len(wantLevels) || len(order) != len(levels) {
		t.Fatalf("line %d: wrong result size", line)
	}
	for i, w := range wantLevels {
		if w != "x" && strconv.Itoa(int(levels[i])) != w {
			t.Fatalf("line %d dir %d: levels %v want %v", line, dir, levels, wantLevels)
		}
	}
	j := 0
	for _, i := range order {
		if wantLevels[i] == "x" {
			continue
		}
		if j >= len(wantOrder) || strconv.Itoa(i) != wantOrder[j] {
			t.Fatalf("line %d dir %d: order %v want %v excluding X9", line, dir, order, wantOrder)
		}
		j++
	}
	if j != len(wantOrder) {
		t.Fatalf("line %d: incomplete order %v want %v", line, order, wantOrder)
	}
}

func TestScratchOrder(t *testing.T) {
	var s Scratch
	ReorderLogicalToVisual([]rune("א\u2066\u202a\u2069ב"), DirLTR, &s)
	var visible []int
	for _, i := range s.VisualOrder() {
		if i != 2 {
			visible = append(visible, i)
		}
	}
	if !slices.Equal(visible, []int{4, 3, 1, 0}) {
		t.Errorf("isolate order %v", visible)
	}
	for _, input := range []string{"abc", "", "a", "abcdefgh", "abc", "abcdef", "سلام", "a", "فارسی", "", "אב", "abc", ""} {
		var fresh Scratch
		r := []rune(input)
		ReorderLogicalToVisual(r, DirAuto, &s)
		ReorderLogicalToVisual(r, DirAuto, &fresh)
		if len(s.order) != len(r) || !slices.Equal(s.order, fresh.order) {
			t.Errorf("%q: order %v fresh %v", input, s.order, fresh.order)
		}
		if IsASCIIRunes(r) {
			inv := VisualToLogical(r, DirAuto, &s)
			if len(inv) != len(r) {
				t.Errorf("%q: inverse %v", input, inv)
			}
			for i, v := range inv {
				if i != v || s.order[i] != i {
					t.Errorf("%q: nonidentity %v", input, inv)
					break
				}
			}
		}
	}

	// Non-ASCII mixed BiDi round-trip (including non-involution permutations like "ab سلام").
	for _, tc := range []struct {
		text string
		dir  ParagraphDir
	}{
		{"ab سلام", DirRTL},
		{"Hello سلام 123", DirAuto},
		{"אב xy גד", DirRTL},
		{"سلام world", DirAuto},
	} {
		r := []rune(tc.text)
		vis, _ := ReorderLogicalToVisual(r, tc.dir, &s)
		visCopy := slices.Clone(vis)
		v2l := VisualToLogical(r, tc.dir, &s)
		if len(v2l) != len(r) {
			t.Fatalf("%q: VisualToLogical len=%d want %d", tc.text, len(v2l), len(r))
		}
		l2v := make([]int, len(r))
		for vIdx, lIdx := range v2l {
			l2v[lIdx] = vIdx
			if r[lIdx] != visCopy[vIdx] {
				t.Fatalf("%q (dir=%d): v2l[%d]=%d -> %U, want visual %U (v2l=%v)", tc.text, tc.dir, vIdx, lIdx, r[lIdx], visCopy[vIdx], v2l)
			}
		}
		for lIdx := range r {
			if v2l[l2v[lIdx]] != lIdx {
				t.Fatalf("%q: VisualToLogical(LogicalToVisual(%d)) = %d, want %d", tc.text, lIdx, v2l[l2v[lIdx]], lIdx)
			}
		}
	}
}
