package ai_llm

import (
	"fmt"
	"math"
	"strings"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
)

type DeviceSlot struct {
	Item  contract.EffectiveHardwareItem
	Count int
}

type Input struct {
	Devices    []DeviceSlot
	Model      contract.AIModelProfile
	Quant      string // q4_k_m | q5_k_m | q6_k | q8_0 | fp8 | fp16 | fp4
	ContextLen int
	BatchSize  int
	KVQuant    string // fp16 | fp8 | q8_0
}

type Result struct {
	ModelSlug          string   `json:"modelSlug"`
	ModelName          string   `json:"modelName"`
	Quant              string   `json:"quant"`
	ContextLen         int      `json:"contextLen"`
	TotalVRAMGB        float64  `json:"totalVramGb"`
	TotalBandwidthGBs  float64  `json:"totalBandwidthGbs"`
	TotalTDPWatts      float64  `json:"totalTdpWatts"`
	WeightsVRAMGB      float64  `json:"weightsVramGb"`
	KVCacheVRAMGB      float64  `json:"kvCacheVramGb"`
	OverheadVRAMGB     float64  `json:"overheadVramGb"`
	RequiredVRAMGB     float64  `json:"requiredVramGb"`
	HeadroomGB         float64  `json:"headroomGb"`
	FitStatus          string   `json:"fitStatus"` // ok | tight | offload_required | oom
	EstTokPerSecLow    float64  `json:"estTokPerSecLow"`
	EstTokPerSecHigh   float64  `json:"estTokPerSecHigh"`
	FP8HardwareAccel   bool     `json:"fp8HardwareAccel"`
	FP4HardwareAccel   bool     `json:"fp4HardwareAccel"`
	ElecCostPerHourCNY float64  `json:"elecCostPerHourCny"`
	Advice             []string `json:"advice"`
}

func Evaluate(in Input) (Result, error) {
	if len(in.Devices) == 0 {
		return Result{}, fmt.Errorf("ai_llm: at least one compute device is required")
	}
	quant := strings.ToLower(strings.TrimSpace(in.Quant))
	if quant == "" {
		quant = "q4_k_m"
	}
	ctxLen := in.ContextLen
	if ctxLen <= 0 {
		ctxLen = in.Model.DefaultContext
	}
	if ctxLen <= 0 {
		ctxLen = 8192
	}
	batch := in.BatchSize
	if batch <= 0 {
		batch = 1
	}

	bpp := quantBytesPerParam(quant)
	kvBytes := kvBytesPerElem(in.KVQuant)

	var totalVRAM, totalBW, totalTDP float64
	totalCards := 0
	fp8All := true
	fp4All := true
	hasUnified := false
	for _, slot := range in.Devices {
		cnt := slot.Count
		if cnt <= 0 {
			cnt = 1
		}
		vram := canonical.Float64(slot.Item.Specs, "vram_gb")
		if vram <= 0 {
			vram = canonical.Float64(slot.Item.Specs, "unified_memory_gb") * 0.75
			if vram > 0 {
				hasUnified = true
			}
		}
		bw := canonical.Float64(slot.Item.Specs, "memory_bandwidth_gbs")
		if canonical.Float64(slot.Item.Specs, "fp8_tops") <= 0 {
			fp8All = false
		}
		if canonical.Float64(slot.Item.Specs, "fp4_tops") <= 0 {
			fp4All = false
		}
		totalVRAM += vram * float64(cnt)
		totalBW += bw * float64(cnt)
		totalTDP += slot.Item.TDPWatts * float64(cnt)
		totalCards += cnt
	}

	weightsGB := in.Model.ParamsBillions * bpp
	kvGB := estimateKVCacheGB(in.Model, ctxLen, batch, kvBytes)
	overheadGB := 1.15 + math.Max(0, float64(totalCards-1))*0.40
	requiredGB := weightsGB + kvGB + overheadGB
	headroom := totalVRAM - requiredGB

	status := "ok"
	var advice []string
	switch {
	case headroom >= 2.0:
		status = "ok"
		advice = append(advice, "显存充裕，可全量常驻 GPU 满速推理，还可适当调大上下文窗口。")
	case headroom >= 0:
		status = "tight"
		advice = append(advice, "显存刚刚装下，建议开启 KV Cache 量化(q8_0/fp8)并避免后台占用显存。")
	case requiredGB <= totalVRAM*1.45:
		status = "offload_required"
		advice = append(advice, "单靠显存略微超出，需部分层卸载至系统内存(CPU Offload)或降低一档量化精度。")
	default:
		status = "oom"
		advice = append(advice, "显存严重不足，建议增加大显存卡(如双卡魔改 2080Ti 22G / 4090 48G)或改用更小参数模型。")
	}

	activeB := in.Model.ActiveBillions
	if activeB <= 0 {
		activeB = in.Model.ParamsBillions
	}
	activeReadGB := activeB*bpp + kvGB*0.5
	if activeReadGB < 0.2 {
		activeReadGB = 0.2
	}

	// 多卡并行带宽缩放系数
	scale := 1.0
	if totalCards > 1 {
		scale = math.Pow(0.86, float64(totalCards-1))
	}
	utilLow, utilHigh := 0.58, 0.76
	if hasUnified {
		utilLow, utilHigh = 0.55, 0.72
	}
	tokLow := (totalBW * scale * utilLow) / activeReadGB
	tokHigh := (totalBW * scale * utilHigh) / activeReadGB
	if status == "offload_required" {
		tokLow *= 0.28
		tokHigh *= 0.42
	} else if status == "oom" {
		tokLow = 0
		tokHigh = 0
	}
	if quant == "fp8" && !fp8All {
		advice = append(advice, "当前设备不支持原生 FP8 Tensor Core，将回退反量化执行，推荐改用 Q4_K_M 或 Q8_0。")
	}
	if quant == "fp4" && !fp4All {
		advice = append(advice, "当前设备不支持 Blackwell 原生 FP4 加速，将走软件解包路径。")
	}
	if totalCards >= 2 {
		advice = append(advice, fmt.Sprintf("检测到 %d 卡并行：请确保主板支持 PCIe x8+x8 拆分并预留充足散热风道与电源余量。", totalCards))
	}

	elecCost := (totalTDP / 1000.0) * 0.65

	return Result{
		ModelSlug:          in.Model.Slug,
		ModelName:          in.Model.Name,
		Quant:              quant,
		ContextLen:         ctxLen,
		TotalVRAMGB:        round2(totalVRAM),
		TotalBandwidthGBs:  round2(totalBW),
		TotalTDPWatts:      round2(totalTDP),
		WeightsVRAMGB:      round2(weightsGB),
		KVCacheVRAMGB:      round2(kvGB),
		OverheadVRAMGB:     round2(overheadGB),
		RequiredVRAMGB:     round2(requiredGB),
		HeadroomGB:         round2(headroom),
		FitStatus:          status,
		EstTokPerSecLow:    round1(tokLow),
		EstTokPerSecHigh:   round1(tokHigh),
		FP8HardwareAccel:   fp8All,
		FP4HardwareAccel:   fp4All,
		ElecCostPerHourCNY: round2(elecCost),
		Advice:             advice,
	}, nil
}

func quantBytesPerParam(q string) float64 {
	switch q {
	case "fp16", "bf16":
		return 2.0
	case "q8_0", "fp8", "int8":
		return 1.05
	case "q6_k":
		return 0.82
	case "q5_k_m":
		return 0.72
	case "fp4", "nvfp4":
		return 0.55
	case "q3_k_m":
		return 0.46
	default: // q4_k_m
		return 0.58
	}
}

func kvBytesPerElem(kv string) float64 {
	switch strings.ToLower(strings.TrimSpace(kv)) {
	case "fp8", "q8_0", "int8":
		return 1.0
	case "q4_0":
		return 0.55
	default:
		return 2.0
	}
}

func estimateKVCacheGB(m contract.AIModelProfile, ctxLen, batch int, kvBytes float64) float64 {
	if m.NumLayers > 0 && m.NumKVHeads > 0 && m.HeadDim > 0 {
		bytes := 2.0 * float64(m.NumLayers) * float64(m.NumKVHeads) * float64(m.HeadDim) * kvBytes * float64(ctxLen) * float64(batch)
		return bytes / (1024 * 1024 * 1024)
	}
	// 无头数时按经验系数近似
	return (m.ParamsBillions * 0.008) * (float64(ctxLen) / 8192.0) * (kvBytes / 2.0) * float64(batch)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
