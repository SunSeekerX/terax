package base

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOperationParamAlwaysFitsValidUTF8JSON(t *testing.T) {
	for _, value := range []string{`{"body":{"name":"简短"}}`, `{"body":"` + strings.Repeat("汉", 3000) + `"}`, `{"body":"` + strings.Repeat(`\n`, 3000) + `"}`} {
		result := boundedOperationParam([]byte(value))
		if !json.Valid(result) || !utf8.Valid(result) || utf8.RuneCount(result) > 2000 {
			t.Fatalf("invalid audit snapshot: %s", result)
		}
	}
}
