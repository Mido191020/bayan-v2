package security

import (
	"reflect"
	"testing"
)

func TestSanitizeControlRunesStripsC0C1(t *testing.T) {
	in := []rune{'a', 0x07, '\t', 0x1B, 'b', 0x7F, 0x9B, '\n', 'c'}
	want := []rune{'a', '\t', 'b', '\n', 'c'}
	got := SanitizeControlRunes(in, nil)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SanitizeControlRunes = %v, want %v", got, want)
	}
}

func TestSanitizeRunesTrojanAndCombiningCap(t *testing.T) {
	// Trojan Source unbalanced RLO
	in := []rune{0x202E, 'a', 'b'}
	got := SanitizeRunes(in, nil)
	if got[len(got)-1] != 0x202C {
		t.Fatalf("expected closing PDF 0x202C, got %U", got[len(got)-1])
	}

	// Combining mark cap (16)
	var comb []rune
	comb = append(comb, 'a')
	for i := 0; i < 25; i++ {
		comb = append(comb, 0x064E)
	}
	gotComb := SanitizeRunes(comb, nil)
	if len(gotComb) != 1+MaxCombining {
		t.Fatalf("expected %d runes, got %d", 1+MaxCombining, len(gotComb))
	}
}

func TestValidateOSC8URI(t *testing.T) {
	if !ValidateOSC8URI("https://example.com") || !ValidateOSC8URI("") {
		t.Fatal("expected valid URIs to pass")
	}
	if ValidateOSC8URI("javascript:alert(1)") || ValidateOSC8URI("https://a\x07b") {
		t.Fatal("expected invalid URIs to fail")
	}
}
