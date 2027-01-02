package engine_test

import (
	"testing"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

func mapEnv(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func TestS18MultiplexerGuardBlocksInheritedVTEAndMintty(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{
			name: "plain-vte-enables-explicit",
			env:  map[string]string{"VTE_VERSION": "7600"},
			want: true,
		},
		{
			name: "tmux-blocks-inherited-vte",
			env:  map[string]string{"TMUX": "/tmp/tmux-1000/default,123,0", "VTE_VERSION": "7600"},
			want: false,
		},
		{
			name: "screen-sty-blocks-inherited-mintty",
			env:  map[string]string{"STY": "1234.pts-0.host", "TERM_PROGRAM": "mintty"},
			want: false,
		},
		{
			name: "explicit-override-wins-inside-tmux",
			env:  map[string]string{"TMUX": "/tmp/tmux-1000/default,123,0", "BAYAN_EXPLICIT_BIDI": "1"},
			want: true,
		},
		{
			name: "plain-windows-terminal-stays-false",
			env:  map[string]string{"WT_SESSION": "abc-123"},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := engine.SupportsExplicitBidiEnv(mapEnv(tc.env)); got != tc.want {
				t.Fatalf("SupportsExplicitBidiEnv(%v) = %v, want %v", tc.env, got, tc.want)
			}
		})
	}
}
