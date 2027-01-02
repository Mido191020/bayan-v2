package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/docbidi"
)

type inputCase struct {
	ID    string `json:"id"`
	Input string `json:"input"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bayan-diag", flag.ContinueOnError)
	fs.SetOutput(stderr)

	inPath := fs.String("in", "", "input CSV (id,input) or JSON array of {id,input}")
	outJSON := fs.String("json", "", "optional path to write diagnostic JSON report")
	outHTML := fs.String("html", "", "optional path to write zero-CDN diagnostic HTML report")
	baselinePath := fs.String("baseline", "", "optional golden JSON report path for regression check")
	failOnDrift := fs.Bool("fail-on-drift", false, "exit 2 if current output differs from --baseline")
	maxCols := fs.Int("cols", 0, "optional wrap width in display columns")
	dirFlag := fs.String("dir", "auto", "paragraph base direction: auto|ltr|rtl")

	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *inPath == "" {
		_, _ = fmt.Fprintln(stderr, "error: --in <cases.csv|cases.json> is required")
		return 1
	}

	dir := parseDir(*dirFlag)
	cases, err := loadCases(*inPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	results := make([]docbidi.DiagResult, 0, len(cases))
	for _, c := range cases {
		results = append(results, docbidi.DiagnoseLine(c.ID, c.Input, *maxCols, dir))
	}

	jsonBytes, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: marshal json: %v\n", err)
		return 1
	}
	jsonBytes = append(jsonBytes, '\n')

	if *outJSON != "" {
		if err := os.WriteFile(*outJSON, jsonBytes, 0o600); err != nil {
			_, _ = fmt.Fprintf(stderr, "error: write json: %v\n", err)
			return 1
		}
	}
	if *outHTML != "" {
		htmlStr := docbidi.RenderDiagnosticHTML(results)
		if err := os.WriteFile(*outHTML, []byte(htmlStr), 0o600); err != nil {
			_, _ = fmt.Fprintf(stderr, "error: write html: %v\n", err)
			return 1
		}
	}
	if *outJSON == "" && *outHTML == "" {
		_, _ = stdout.Write(jsonBytes)
	}

	if *baselinePath != "" {
		drift, err := checkBaseline(*baselinePath, results)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "error: baseline check: %v\n", err)
			return 1
		}
		if len(drift) > 0 {
			for _, d := range drift {
				_, _ = fmt.Fprintf(stderr, "DRIFT: %s\n", d)
			}
			if *failOnDrift {
				return 2
			}
		}
	}
	return 0
}

func parseDir(s string) bidi.ParagraphDir {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ltr":
		return bidi.DirLTR
	case "rtl":
		return bidi.DirRTL
	default:
		return bidi.DirAuto
	}
}

func loadCases(path string) ([]inputCase, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- CLI explicitly reads caller-supplied path.
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".json" {
		var out []inputCase
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, fmt.Errorf("parse json %s: %w", path, err)
		}
		return out, nil
	}
	r := csv.NewReader(strings.NewReader(string(data)))
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse csv %s: %w", path, err)
	}
	var out []inputCase
	for i, row := range rows {
		if len(row) < 2 {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(row[0]), "id") {
			continue
		}
		out = append(out, inputCase{ID: row[0], Input: row[1]})
	}
	return out, nil
}

func checkBaseline(path string, got []docbidi.DiagResult) ([]string, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- CLI explicitly reads caller-supplied baseline.
	if err != nil {
		return nil, err
	}
	var want []docbidi.DiagResult
	if err := json.Unmarshal(raw, &want); err != nil {
		return nil, fmt.Errorf("parse baseline json: %w", err)
	}
	wantByID := make(map[string]docbidi.DiagResult, len(want))
	var drift []string
	for _, w := range want {
		if _, dup := wantByID[w.ID]; dup {
			drift = append(drift, fmt.Sprintf("%s: duplicate ID in baseline", w.ID))
			continue
		}
		wantByID[w.ID] = w
	}
	seenGot := make(map[string]bool, len(got))
	for _, g := range got {
		if seenGot[g.ID] {
			drift = append(drift, fmt.Sprintf("%s: duplicate ID in input", g.ID))
			continue
		}
		seenGot[g.ID] = true
		w, ok := wantByID[g.ID]
		if !ok {
			drift = append(drift, fmt.Sprintf("%s: missing in baseline", g.ID))
			continue
		}
		if w.Visual != g.Visual ||
			!slices.Equal(w.Wrapped, g.Wrapped) ||
			w.NeedsShaping != g.NeedsShaping ||
			w.NeedsBidi != g.NeedsBidi ||
			w.RequiresPresentationFormsFont != g.RequiresPresentationFormsFont ||
			w.HadSpoofingControls != g.HadSpoofingControls {
			drift = append(drift, fmt.Sprintf("%s: output changed (want visual=%q wrapped=%q, got visual=%q wrapped=%q)", g.ID, w.Visual, w.Wrapped, g.Visual, g.Wrapped))
		}
	}
	for _, w := range want {
		if !seenGot[w.ID] {
			drift = append(drift, fmt.Sprintf("%s: baseline row missing in current input", w.ID))
		}
	}
	return drift, nil
}
