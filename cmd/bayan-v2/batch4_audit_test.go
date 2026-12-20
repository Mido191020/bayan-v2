package main

import "testing"

func TestAuditBatch4_CLIDirValidation(t *testing.T) {
	if code := run([]string{"--dir=bogus", "--version"}); code == 0 {
		t.Fatalf("F-1: expected non-zero exit for --dir=bogus, got 0")
	}
}

func TestReviewRound2_BareDirFlag(t *testing.T) {
	if code := run([]string{"--dir"}); code == 0 {
		t.Fatalf("bare --dir should return non-zero exit code")
	}
}
