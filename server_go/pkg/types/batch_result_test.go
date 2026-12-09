package types

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestBatchResultPreservesInputOrderAndSeparatesUnknownFromRetryableErrors(t *testing.T) {
	result := NewBatchResult([]int{5, 2, 5, 8, 3, 9}, []int{2, 5, 8}, map[int]string{5: "referenced"}, map[int]string{8: "no endpoints"}, map[int]string{3: "outcome unknown"})
	if result.Total != 5 || result.Succeeded != 1 || result.Failed != 2 || result.Skipped != 1 || result.Unknown != 1 {
		t.Fatalf("unexpected counters: %+v", result)
	}
	ids := []int{}
	statuses := []string{}
	for _, row := range result.Results {
		ids = append(ids, row.ID)
		statuses = append(statuses, row.Status)
	}
	if !reflect.DeepEqual(ids, []int{5, 2, 8, 3, 9}) || !reflect.DeepEqual(statuses, []string{"error", "success", "skipped", "unknown", "error"}) {
		t.Fatalf("results: %+v", result.Results)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var contract map[string]interface{}
	if err = json.Unmarshal(encoded, &contract); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"total", "succeeded", "failed", "skipped", "unknown", "results"} {
		if _, ok := contract[field]; !ok {
			t.Fatalf("missing JSON field %s", field)
		}
	}
}
