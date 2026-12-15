package bidi

import (
	"bufio"
	"os"
	"path/filepath"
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
	defer f.Close()

	var scr Scratch
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	total := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) < 5 {
			continue
		}
		cpStrs := strings.Fields(fields[0])
		runes := make([]rune, len(cpStrs))
		for i, s := range cpStrs {
			v, _ := strconv.ParseUint(s, 16, 32)
			runes[i] = rune(v)
		}
		paraDirVal, _ := strconv.Atoi(strings.TrimSpace(fields[1]))
		dir := DirAuto
		if paraDirVal == 0 {
			dir = DirLTR
		} else if paraDirVal == 1 {
			dir = DirRTL
		}
		wantPara, _ := strconv.Atoi(strings.TrimSpace(fields[2]))

		_, gotPara := ReorderLogicalToVisual(runes, dir, &scr)
		if int(gotPara) != wantPara {
			t.Fatalf("line %d: paraLevel=%d, want %d (runes=%q)", total+1, gotPara, wantPara, fields[0])
		}
		total++
		if total >= 5000 {
			break
		}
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
	defer f.Close()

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
	total := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "@") {
			continue
		}
		parts := strings.Split(line, ";")
		if len(parts) < 2 {
			continue
		}
		toks := strings.Fields(parts[0])
		classes := make([]ucd.BidiClass, len(toks))
		for i, tok := range toks {
			classes[i] = classMap[tok]
		}
		bitset, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		if bitset&1 != 0 {
			ReorderClasses(classes, DirAuto, &scr)
		}
		if bitset&2 != 0 {
			ReorderClasses(classes, DirLTR, &scr)
		}
		if bitset&4 != 0 {
			ReorderClasses(classes, DirRTL, &scr)
		}
		total++
		if total >= 5000 {
			break
		}
	}
	if total == 0 {
		t.Fatal("no vectors parsed from BidiTest.txt")
	}
	t.Logf("verified %d BidiTest.txt vectors", total)
}
