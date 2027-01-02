package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/pkg/docbidi"
)

func TestBayanDiagEndToEndAndBaselineDrift(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "cases.csv")
	jsonOut := filepath.Join(dir, "report.json")
	htmlOut := filepath.Join(dir, "report.html")

	csvContent := "id,input,check\n" +
		"01,\"الإجمالي (15%): SAR 1,250.50\",\"preserve amount\"\n" +
		"02,\"Refund USD 42.50 / SKU-108\",\"english control\"\n"
	if err := os.WriteFile(csvPath, []byte(csvContent), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rc := run([]string{"-in", csvPath, "-json", jsonOut, "-html", htmlOut, "-cols", "24"}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("expected exit 0, got %d (stderr=%s)", rc, stderr.String())
	}

	htmlBytes, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(htmlBytes), "Font: U+FE70-FEFF") {
		t.Fatalf("HTML report missing Font coverage tag")
	}

	// Same baseline passes exit 0.
	stderr.Reset()
	rc = run([]string{"-in", csvPath, "-baseline", jsonOut, "-fail-on-drift", "-cols", "24"}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("expected 0 drift, got exit %d (stderr=%s)", rc, stderr.String())
	}

	// Tampered baseline triggers exit 2.
	raw, err := os.ReadFile(jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	var results []docbidi.DiagResult
	if err := json.Unmarshal(raw, &results); err != nil {
		t.Fatal(err)
	}
	results[0].Visual = "TAMPERED"
	tampered, _ := json.Marshal(results)
	badBaseline := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badBaseline, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	rc = run([]string{"-in", csvPath, "-baseline", badBaseline, "-fail-on-drift", "-cols", "24"}, &stdout, &stderr)
	if rc != 2 {
		t.Fatalf("expected exit 2 on baseline drift, got %d (stderr=%s)", rc, stderr.String())
	}
}

func TestS17ABaselineDriftChecksAllFieldsDeletedAndDuplicates(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "cases.csv")
	jsonOut := filepath.Join(dir, "golden.json")

	csvContent := "id,input\n" +
		"01,\"الإجمالي (15%): SAR 1,250.50\"\n" +
		"02,\"Refund USD 42.50 / SKU-108\"\n"
	if err := os.WriteFile(csvPath, []byte(csvContent), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if rc := run([]string{"-in", csvPath, "-json", jsonOut, "-cols", "24"}, &stdout, &stderr); rc != 0 {
		t.Fatalf("golden generation failed: rc=%d stderr=%s", rc, stderr.String())
	}

	raw, err := os.ReadFile(jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	var base []docbidi.DiagResult
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}

	writeBaseline := func(name string, rows []docbidi.DiagResult) string {
		p := filepath.Join(dir, name)
		b, _ := json.Marshal(rows)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// 1. Wrapped drift must trigger exit 2.
	wMod := append([]docbidi.DiagResult(nil), base...)
	wMod[0].Wrapped = []string{"TAMPERED_WRAP"}
	stderr.Reset()
	if rc := run([]string{"-in", csvPath, "-baseline", writeBaseline("wrap.json", wMod), "-fail-on-drift", "-cols", "24"}, &stdout, &stderr); rc != 2 {
		t.Errorf("expected exit 2 on Wrapped drift, got %d (stderr=%s)", rc, stderr.String())
	}

	// 2. HadSpoofingControls drift must trigger exit 2.
	sMod := append([]docbidi.DiagResult(nil), base...)
	sMod[0].HadSpoofingControls = !sMod[0].HadSpoofingControls
	stderr.Reset()
	if rc := run([]string{"-in", csvPath, "-baseline", writeBaseline("spoof.json", sMod), "-fail-on-drift", "-cols", "24"}, &stdout, &stderr); rc != 2 {
		t.Errorf("expected exit 2 on HadSpoofingControls drift, got %d (stderr=%s)", rc, stderr.String())
	}

	// 3. RequiresPresentationFormsFont drift must trigger exit 2.
	fMod := append([]docbidi.DiagResult(nil), base...)
	fMod[0].RequiresPresentationFormsFont = !fMod[0].RequiresPresentationFormsFont
	stderr.Reset()
	if rc := run([]string{"-in", csvPath, "-baseline", writeBaseline("font.json", fMod), "-fail-on-drift", "-cols", "24"}, &stdout, &stderr); rc != 2 {
		t.Errorf("expected exit 2 on RequiresPresentationFormsFont drift, got %d (stderr=%s)", rc, stderr.String())
	}

	// 4. Deleted baseline row (input missing ID 02) must trigger exit 2.
	shortCSV := filepath.Join(dir, "short.csv")
	if err := os.WriteFile(shortCSV, []byte("id,input\n01,\"الإجمالي (15%): SAR 1,250.50\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if rc := run([]string{"-in", shortCSV, "-baseline", jsonOut, "-fail-on-drift", "-cols", "24"}, &stdout, &stderr); rc != 2 {
		t.Errorf("expected exit 2 on deleted baseline ID, got %d (stderr=%s)", rc, stderr.String())
	}

	// 5. Duplicate input ID must trigger exit 2.
	dupCSV := filepath.Join(dir, "dup.csv")
	if err := os.WriteFile(dupCSV, []byte("id,input\n01,\"الإجمالي (15%): SAR 1,250.50\"\n01,\"الإجمالي (15%): SAR 1,250.50\"\n02,\"Refund USD 42.50 / SKU-108\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if rc := run([]string{"-in", dupCSV, "-baseline", jsonOut, "-fail-on-drift", "-cols", "24"}, &stdout, &stderr); rc != 2 {
		t.Errorf("expected exit 2 on duplicate input ID, got %d (stderr=%s)", rc, stderr.String())
	}
}
