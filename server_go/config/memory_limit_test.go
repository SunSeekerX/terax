package config

import "testing"

func TestRequestBodyAutoBudgetReservesInstanceHeadroom(t *testing.T) {
	if got := requestBodyBudgetForLimit(256 << 20); got != 128<<20 {
		t.Fatalf("small instance budget=%d", got)
	}
	if got := requestBodyBudgetForLimit(16 << 30); got != 8<<30 {
		t.Fatalf("large instance budget=%d", got)
	}
	if got := requestBodyBudgetForLimit(3400 << 20); got != 1700<<20 {
		t.Fatalf("3400MiB instance budget=%d", got)
	}
	if got := requestBodyBudgetForLimit(0); got != 1<<30 {
		t.Fatalf("unknown limit fallback=%d", got)
	}
}
