package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRatePolicyAndConvergence(t *testing.T) {
	a := "11111111-1111-4111-8111-111111111111"
	path := filepath.Join(t.TempDir(), "engine-rates.json")
	good := `{"default":{"download":5,"upload":0},"global":{"download":10,"upload":3},"users":{"` + a + `":{"download":8,"upload":1}}}`
	for i, data := range []string{good, strings.Replace(good, "8,", "null,", 1), strings.Replace(good, "8,", "-1,", 1), strings.Replace(good, `"upload":1`, `"Upload":1`, 1), strings.Replace(good, a, "alice", 1)} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := loadRates(path)
		if (err == nil) != (i == 0) || i == 0 && (p.personal(a).Download != 8 || p.personal("other").Download != 5) {
			t.Fatal(i, err)
		}
	}
	for _, v := range []struct{ speed, last, want []int64 }{
		{[]int64{100, 20}, []int64{0, 35}, []int64{80, 35}},
		{[]int64{79, 18}, []int64{80, 35}, []int64{80, 35}},
		{[]int64{12, 1}, []int64{80, 35}, []int64{0, 35}},
	} {
		if got := capRates(100, v.speed, []int64{0, 35}, v.last); !slices.Equal(got, v.want) {
			t.Fatal(got)
		}
	}
}

func TestCappedPeersNearTotalLimit(t *testing.T) {
	own := []int64{80, 70}
	last := capRates(100, own, own, own)
	for _, sample := range [][]int64{{49, 53}, {52, 49}, {51, 50}, {48, 48}} {
		last = capRates(100, sample, own, last)
		if !slices.Equal(last, []int64{50, 50}) {
			t.Fatalf("speed %v caused limit oscillation: %v", sample, last)
		}
	}
	if got := capRates(100, []int64{0, 49}, own, last); !slices.Equal(got, own) {
		t.Fatalf("personal rates did not recover: %v", got)
	}
}
