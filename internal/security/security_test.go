package security

import (
	"reflect"
	"strings"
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

func TestNestedClosures(t *testing.T) {
	for in, want := range map[string]string{
		"\u202e\u2066":                     "\u202e\u2066\u2069\u202c",
		"\u2066\u202e\u2069":               "\u2066\u202e\u2069",
		"\u202e\u2068\u202c":               "\u202e\u2068\u202c\u2069\u202c",
		"a\U000e0000\U000e0041\U000e007fb": "ab",
	} {
		if got := string(SanitizeRunes([]rune(in), nil)); got != want {
			t.Errorf("%q => %q want %q", in, got, want)
		}
	}
}

func TestOSC8Bounds(t *testing.T) {
	for _, uri := range []string{"HTTPS://a", "Http://a", "MAILTO:x", "file:///tmp/a", "file://LOCALHOST/a", "https://" + strings.Repeat("a", 2075)} {
		if !ValidateOSC8URI(uri) {
			t.Errorf("rejected %.30q", uri)
		}
	}
	for _, uri := range []string{"https://a b", "http://a\\b", "file://attacker/share", "file:////host/share", "https://" + strings.Repeat("a", 2076)} {
		if ValidateOSC8URI(uri) {
			t.Errorf("accepted %.30q", uri)
		}
	}
	for _, id := range []string{"x:y", "x;y", "\x1b", "é", strings.Repeat("a", 250)} {
		if ValidateOSC8ID(id) {
			t.Errorf("accepted ID %.20q", id)
		}
	}
	if !ValidateOSC8ID(strings.Repeat("a", 249)) || !ValidateOSC8ID("") {
		t.Error("valid ID rejected")
	}
}

func TestBoundedNesting(t *testing.T) {
	in := []rune(strings.Repeat("\u2066", 126))
	want := strings.Repeat("\u2066", 125) + strings.Repeat("\u2069", 125)
	if got := string(SanitizeRunes(in, in)); got != want {
		t.Fatalf("excess nesting: %q", got)
	}
}
