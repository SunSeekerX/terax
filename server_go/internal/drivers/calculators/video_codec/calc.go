package video_codec

import (
	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
)

type CodecSupport struct {
	Codec    string `json:"codec"`
	DecodeHW bool   `json:"decodeHw"`
	EncodeHW bool   `json:"encodeHw"`
	Provider string `json:"provider"`
	Notes    string `json:"notes,omitempty"`
}

type Result struct {
	Matrix         []CodecSupport `json:"matrix"`
	WorkflowAdvice []string       `json:"workflowAdvice"`
}

func Evaluate(gpu *contract.EffectiveHardwareItem, cpu *contract.EffectiveHardwareItem) Result {
	hasGPU := gpu != nil
	hasCPU := cpu != nil
	gpu422 := hasGPU && canonical.Bool(gpu.Specs, "decode_422_10bit")
	gpuAV1Enc := hasGPU && canonical.Bool(gpu.Specs, "encode_av1")
	gpuNVENC := 0
	if hasGPU {
		gpuNVENC = canonical.Int(gpu.Specs, "nvenc_count")
	}
	cpuQS422 := hasCPU && canonical.Bool(cpu.Specs, "quicksync_422_10bit")

	hevc422Decode := gpu422 || cpuQS422
	hevc422Provider := "CPU 软解"
	if gpu422 {
		hevc422Provider = gpu.DisplayName + " 原生硬解"
	} else if cpuQS422 {
		hevc422Provider = cpu.DisplayName + " QuickSync 核显硬解"
	}

	av1Provider := "软件编码"
	if gpuAV1Enc {
		av1Provider = gpu.DisplayName + " 硬件编码"
	}

	matrix := []CodecSupport{
		{Codec: "H.264 8-bit 4:2:0", DecodeHW: hasGPU || hasCPU, EncodeHW: hasGPU || hasCPU, Provider: providerLabel(gpu, cpu)},
		{Codec: "H.265 (HEVC) 10-bit 4:2:0", DecodeHW: hasGPU || hasCPU, EncodeHW: hasGPU || hasCPU, Provider: providerLabel(gpu, cpu)},
		{Codec: "H.265 (HEVC) 10-bit 4:2:2", DecodeHW: hevc422Decode, EncodeHW: gpu422, Provider: hevc422Provider, Notes: "索尼/松下/佳能微单 10bit 4:2:2 剪辑刚需"},
		{Codec: "AV1 10-bit", DecodeHW: hasGPU && canonical.Float64(gpu.Specs, "vram_gb") >= 8, EncodeHW: gpuAV1Enc, Provider: av1Provider},
	}

	var advice []string
	if hevc422Decode {
		advice = append(advice, "支持 10-bit 4:2:2 硬件解码，PR / 达芬奇时间线拖动 4K 相机素材无需生成代理。")
	} else {
		advice = append(advice, "当前组合不支持 H.265 4:2:2 10bit 硬解，剪辑索尼/佳能 4:2:2 素材建议搭配带核显 Intel CPU 或 RTX 50 系显卡。")
	}
	if gpuNVENC >= 2 {
		advice = append(advice, "具备双路及以上硬件编码器，达芬奇 Studio / 剪映多轨导出吞吐翻倍。")
	}
	return Result{Matrix: matrix, WorkflowAdvice: advice}
}

func providerLabel(gpu, cpu *contract.EffectiveHardwareItem) string {
	if gpu != nil {
		return gpu.DisplayName
	}
	if cpu != nil {
		return cpu.DisplayName
	}
	return "未选择硬件"
}
