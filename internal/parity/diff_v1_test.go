package parity

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDifferentialV1Parity(t *testing.T) {
	v1Bin := os.Getenv("BAYAN_V1_BIN")
	if v1Bin == "" {
		t.Skip("BAYAN_V1_BIN not set; skipping live v1 vs v2 differential parity")
	}

	raw, err := os.ReadFile("../../testdata/torture_100.json")
	if err != nil {
		t.Fatalf("read torture_100.json: %v", err)
	}
	var tf tortureFile
	if err := json.Unmarshal(raw, &tf); err != nil {
		t.Fatalf("unmarshal torture_100.json: %v", err)
	}

	for _, fx := range tf.Fixtures {
		t.Run(fx.ID, func(t *testing.T) {
			t2Start := time.Now()
			v2Out := bytes.TrimRight(RunChunkedWithDir([]byte(fx.In), 64, false, fx.Dir), "\n\x00 ")
			v2Dur := time.Since(t2Start)

			t1Start := time.Now()
			cmd := exec.Command(v1Bin)
			cmd.Stdin = bytes.NewReader([]byte(fx.In))
			v1Raw, err := cmd.Output()
			v1Dur := time.Since(t1Start)
			if err != nil {
				t.Logf("%s: v1 err=%v (v1=%v, v2=%v)", fx.ID, err, v1Dur, v2Dur)
				return
			}
			v1Out := bytes.TrimRight(v1Raw, "\r\n\x00 ")
			diff := !bytes.Equal(v1Out, v2Out)
			if diff {
				t.Errorf("%s: v1 vs v2 mismatch:\nv1: %q\nv2: %q", fx.ID, v1Out, v2Out)
			}
			t.Logf("%s: diff=%v v1=%v v2=%v delta=%v", fx.ID, diff, v1Dur, v2Dur, v1Dur-v2Dur)
		})
	}
}
