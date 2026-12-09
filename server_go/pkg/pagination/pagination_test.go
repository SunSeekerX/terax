package pagination

import (
	"math"
	"testing"
)

func TestOffsetNeverOverflows(t *testing.T) {
	for _, test := range []struct{ page, size, want int }{{1, 20, 0}, {3, 20, 40}, {math.MaxInt, 20, MaxOffset}, {math.MaxInt, math.MaxInt, MaxOffset}, {5002, 20, MaxOffset}, {2, 100001, MaxOffset}, {2, 0, 0}, {-1, 20, 0}} {
		if got := Offset(test.page, test.size); got != test.want {
			t.Fatalf("Offset(%d,%d)=%d want %d", test.page, test.size, got, test.want)
		}
	}
}
