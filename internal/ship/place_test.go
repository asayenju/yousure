package ship

import (
	"slices"
	"testing"
)

func TestFit(t *testing.T) {
	ranges := [][2]int{{5, 12}, {30, 40}}
	for _, c := range []struct {
		start, end, from, to int
		ok                   bool
	}{
		{6, 8, 6, 8, true},
		{1, 6, 5, 6, true},
		{10, 35, 10, 12, true},
		{20, 25, 0, 0, false},
	} {
		from, to, ok := fit(c.start, c.end, ranges)
		if from != c.from || to != c.to || ok != c.ok {
			t.Errorf("%d-%d: %d, %d, %v", c.start, c.end, from, to, ok)
		}
	}
}

func TestPatchRanges(t *testing.T) {
	patch := "@@ -1,3 +1,4 @@ def f():\n a\n+@@ -9 +9 @@\n b\n@@ -20 +21 @@\n-x\n+y\n@@ -30,2 +30,0 @@\n-z\n-z"
	if got := patchRanges(patch); !slices.Equal(got, [][2]int{{1, 4}, {21, 21}}) {
		t.Errorf("got %v", got)
	}
}
