package claudecli

import (
	"slices"
	"testing"
)

func TestArgs(t *testing.T) {
	base := []string{"-p", "P", "--output-format", "text"}
	for _, tc := range []struct {
		r    Runner
		want []string
	}{
		{Runner{}, base},
		{Runner{Model: "haiku"}, append(slices.Clone(base), "--model", "haiku")},
		{Runner{Model: "opus", Effort: "max"}, append(slices.Clone(base), "--model", "opus", "--effort", "max")},
	} {
		if got := tc.r.args("P"); !slices.Equal(got, tc.want) {
			t.Errorf("args(%+v) = %q, want %q", tc.r, got, tc.want)
		}
	}
}
