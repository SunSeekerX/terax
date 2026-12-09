package types

const MaxBatchIDs = 500

type BatchIDsRequest struct {
	IDs []IntID `json:"ids" binding:"required,min=1,max=500,dive,min=1"`
}

type BatchItemResult struct {
	ID      int    `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type BatchResult struct {
	Total     int               `json:"total"`
	Succeeded int               `json:"succeeded"`
	Failed    int               `json:"failed"`
	Skipped   int               `json:"skipped"`
	Unknown   int               `json:"unknown"`
	Results   []BatchItemResult `json:"results"`
}

// NewBatchResult 仅汇总已确认结果;可选映射依次为 skipped 和 unknown.未知写入不得当成未写入重试.
func NewBatchResult(ids, succeeded []int, failures map[int]string, outcomes ...map[int]string) BatchResult {
	ok := make(map[int]bool, len(succeeded))
	for _, id := range succeeded {
		ok[id] = true
	}
	seen := make(map[int]bool, len(ids))
	result := BatchResult{Results: make([]BatchItemResult, 0, len(ids))}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		var skippedMessage, unknownMessage string
		var isSkipped, isUnknown bool
		if len(outcomes) > 0 {
			skippedMessage, isSkipped = outcomes[0][id]
		}
		if len(outcomes) > 1 {
			unknownMessage, isUnknown = outcomes[1][id]
		}
		item := BatchItemResult{ID: id, Status: "error", Message: "记录不存在或无权操作"}
		if message, exists := failures[id]; exists {
			item.Message = message
		} else if isUnknown {
			item.Status, item.Message = "unknown", unknownMessage
		} else if isSkipped {
			item.Status, item.Message = "skipped", skippedMessage
		} else if ok[id] {
			item.Status, item.Message = "success", "已完成"
		}
		result.Results = append(result.Results, item)
		if item.Status == "success" {
			result.Succeeded++
		} else if item.Status == "skipped" {
			result.Skipped++
		} else if item.Status == "unknown" {
			result.Unknown++
		} else {
			result.Failed++
		}
	}
	result.Total = len(result.Results)
	return result
}
