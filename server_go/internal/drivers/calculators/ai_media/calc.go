package ai_media

import (
	"fmt"
	"math"
	"strings"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
)

type Input struct {
	Device contract.EffectiveHardwareItem
	Model  contract.AIModelProfile
	Quant  string // bf16 | fp8 | gguf_q4
	Steps  int
}

type Result struct {
	ModelSlug      string   `json:"modelSlug"`
	ModelName      string   `json:"modelName"`
	TaskType       string   `json:"taskType"`
	Quant          string   `json:"quant"`
	AvailableVRAM  float64  `json:"availableVramGb"`
	RequiredVRAM   float64  `json:"requiredVramGb"`
	FitStatus      string   `json:"fitStatus"` // native | cpu_offload | unsupported
	EstSeconds     float64  `json:"estSeconds"`
	AcceleratedFP8 bool     `json:"acceleratedFp8"`
	Advice         []string `json:"advice"`
}

func Evaluate(in Input) (Result, error) {
	if in.Model.TaskType != "image" && in.Model.TaskType != "video" {
		return Result{}, fmt.Errorf("ai_media: model %s is not an image/video task", in.Model.Slug)
	}
	quant := strings.ToLower(strings.TrimSpace(in.Quant))
	if quant == "" {
		quant = "fp8"
	}
	steps := in.Steps
	if steps <= 0 {
		if in.Model.TaskType == "video" {
			steps = 30
		} else {
			steps = 20
		}
	}

	vram := canonical.Float64(in.Device.Specs, "vram_gb")
	if vram <= 0 {
		vram = canonical.Float64(in.Device.Specs, "unified_memory_gb") * 0.75
	}
	fp16 := canonical.Float64(in.Device.Specs, "fp16_tflops")
	if fp16 <= 0 {
		fp16 = 15
	}
	fp8Tops := canonical.Float64(in.Device.Specs, "fp8_tops")
	accelFP8 := quant == "fp8" && fp8Tops > 0 && in.Model.SupportsFP8

	factor := 1.0
	switch quant {
	case "fp8":
		factor = 0.60
	case "gguf_q4", "q4":
		factor = 0.42
	}
	reqVRAM := math.Max(in.Model.MinVRAMGB, in.Model.BaseVRAMGB*factor)

	fit := "native"
	var advice []string
	if vram >= reqVRAM {
		advice = append(advice, "显存满足全模型常驻，ComfyUI 默认开启快速推理。")
	} else if vram >= in.Model.MinVRAMGB*0.75 {
		fit = "cpu_offload"
		advice = append(advice, "显存偏紧，需在 ComfyUI 开启 --lowvram / sequential offload，耗时将明显增加。")
	} else {
		fit = "unsupported"
		advice = append(advice, fmt.Sprintf("低于最低显存门槛(%.1f GB)，建议至少升级至 16GB/22GB/24GB 及以上显存卡。", in.Model.MinVRAMGB))
	}

	// 基准：RTX 4090 (fp16≈165 TFLOPS) Flux 20步约 11s，Wan 14B 5s视频 30步约 140s
	baseRefSec := 11.0
	if in.Model.TaskType == "video" {
		baseRefSec = 140.0
	}
	effCompute := fp16
	if accelFP8 {
		effCompute = fp16 * 1.38
		advice = append(advice, "支持原生 FP8 硬件加速，推理速度提升约 35%–45%。")
	}
	estSec := baseRefSec * (165.0 / effCompute) * (float64(steps) / 20.0)
	if in.Model.TaskType == "video" {
		estSec = baseRefSec * (165.0 / effCompute) * (float64(steps) / 30.0)
	}
	if fit == "cpu_offload" {
		estSec *= 2.4
	} else if fit == "unsupported" {
		estSec = 0
	}

	return Result{
		ModelSlug:      in.Model.Slug,
		ModelName:      in.Model.Name,
		TaskType:       in.Model.TaskType,
		Quant:          quant,
		AvailableVRAM:  math.Round(vram*10) / 10,
		RequiredVRAM:   math.Round(reqVRAM*10) / 10,
		FitStatus:      fit,
		EstSeconds:     math.Round(estSec*10) / 10,
		AcceleratedFP8: accelFP8,
		Advice:         advice,
	}, nil
}
