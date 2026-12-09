package gaming

import (
	"fmt"
	"math"
	"strings"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
)

type Input struct {
	GPU        *contract.EffectiveHardwareItem
	CPU        *contract.EffectiveHardwareItem
	MobileSoC  *contract.EffectiveHardwareItem
	Game       contract.GameProfile
	Resolution string // 1080p | 1440p | 2160p
	Upscale    string // off | dlss_q | dlss_b | fsr_q
	FrameGen   bool
	PowerMode  string // mobile: 3w | 5w | 8w
}

type Result struct {
	GameSlug         string   `json:"gameSlug"`
	GameName         string   `json:"gameName"`
	Platform         string   `json:"platform"`
	Resolution       string   `json:"resolution"`
	EstAvgFPS        float64  `json:"estAvgFps"`
	Est1PctLowFPS    float64  `json:"est1PctLowFps"`
	RequiredVRAMGB   float64  `json:"requiredVramGb,omitempty"`
	AvailableVRAMGB  float64  `json:"availableVramGb,omitempty"`
	VRAMOverflow     bool     `json:"vramOverflow"`
	Bottleneck       string   `json:"bottleneck"` // balanced | gpu_bound | cpu_bound | vram_starved | thermal_limit
	BottleneckDetail string   `json:"bottleneckDetail"`
	Advice           []string `json:"advice"`
}

func Evaluate(in Input) (Result, error) {
	if in.Game.Platform == "mobile" {
		return evaluateMobile(in)
	}
	if in.GPU == nil {
		return Result{}, fmt.Errorf("gaming: PC game evaluation requires GPU")
	}
	res := strings.ToLower(strings.TrimSpace(in.Resolution))
	if res == "" {
		res = "1440p"
	}

	resScale := 1.0
	reqVRAM := in.Game.VRAM1080PGB
	switch res {
	case "1440p", "2k":
		res = "1440p"
		resScale = 0.72
		reqVRAM = in.Game.VRAM1440PGB
	case "2160p", "4k":
		res = "2160p"
		resScale = 0.43
		reqVRAM = in.Game.VRAM2160PGB
	default:
		res = "1080p"
	}

	gpuScore := in.GPU.TierScore
	if gpuScore <= 0 {
		gpuScore = 100
	}
	gpuFPS := 60.0 * (gpuScore / math.Max(in.Game.BaselineGPUScore, 1)) * resScale

	cpuFPS := gpuFPS * 1.35
	if in.CPU != nil && in.CPU.TierScore > 0 {
		// 3D V-Cache 对网游 CPU 帧率上限加成
		l3Bonus := 1.0
		if canonical.Bool(in.CPU.Specs, "has_3d_vcache") {
			l3Bonus = 1.18
		}
		cpuFPS = 60.0 * (in.CPU.TierScore / math.Max(in.Game.BaselineCPUScore, 1)) * l3Bonus
		// 分辨率越高，CPU 瓶颈相对减弱
		if res == "1440p" {
			cpuFPS *= 1.08
		} else if res == "2160p" {
			cpuFPS *= 1.16
		}
	}

	// 超分倍率
	upBoost := 1.0
	switch strings.ToLower(strings.TrimSpace(in.Upscale)) {
	case "dlss_q", "fsr_q":
		upBoost = 1.28
	case "dlss_b":
		upBoost = 1.45
	}
	gpuFPS *= upBoost

	// 综合瓶颈
	avgFPS := math.Min(gpuFPS, cpuFPS)
	bottleneck := "balanced"
	detail := "CPU 与显卡搭配较为均衡。"
	if gpuFPS < cpuFPS*0.82 {
		bottleneck = "gpu_bound"
		detail = fmt.Sprintf("显卡主导瓶颈（显卡上限约 %.0f fps，CPU 上限约 %.0f fps），符合高画质理想状态。", gpuFPS, cpuFPS)
	} else if cpuFPS < gpuFPS*0.82 {
		bottleneck = "cpu_bound"
		detail = fmt.Sprintf("CPU 限制了显卡发挥（CPU 上限约 %.0f fps < 显卡 %.0f fps），网游/低分辨率下尤为明显。", cpuFPS, gpuFPS)
	}

	availVRAM := canonical.Float64(in.GPU.Specs, "vram_gb")
	vramOverflow := availVRAM > 0 && availVRAM < reqVRAM
	low1Pct := avgFPS * 0.74
	var advice []string
	if vramOverflow {
		bottleneck = "vram_starved"
		avgFPS *= 0.65
		low1Pct = avgFPS * 0.42
		detail = fmt.Sprintf("显存不足预警：需要 %.1f GB，当前仅 %.1f GB，易出现严重卡顿/掉帧。", reqVRAM, availVRAM)
		advice = append(advice, "建议降低贴图质量一档或开启 DLSS/FSR 质量模式以减轻显存压力。")
	}
	if in.FrameGen && in.Game.SupportsFG {
		avgFPS *= 1.55
		low1Pct *= 1.15
		advice = append(advice, "已开启帧生成(FG)：显示流畅度显著提升，但基础输入延迟仍取决于原始帧率。")
	}
	if len(advice) == 0 {
		advice = append(advice, "当前画质与分辨率可流畅运行。")
	}

	return Result{
		GameSlug:         in.Game.Slug,
		GameName:         in.Game.Name,
		Platform:         "pc",
		Resolution:       res,
		EstAvgFPS:        math.Round(avgFPS),
		Est1PctLowFPS:    math.Round(low1Pct),
		RequiredVRAMGB:   reqVRAM,
		AvailableVRAMGB:  availVRAM,
		VRAMOverflow:     vramOverflow,
		Bottleneck:       bottleneck,
		BottleneckDetail: detail,
		Advice:           advice,
	}, nil
}

func evaluateMobile(in Input) (Result, error) {
	if in.MobileSoC == nil {
		return Result{}, fmt.Errorf("gaming: mobile game evaluation requires MobileSoC")
	}
	mode := strings.ToLower(strings.TrimSpace(in.PowerMode))
	if mode == "" {
		mode = "5w"
	}
	s5w := canonical.Float64(in.MobileSoC.Specs, "sustained_5w_score")
	if s5w <= 0 {
		s5w = in.MobileSoC.TierScore
	}
	mult := 1.0
	bottleneck := "balanced"
	detail := "5W 常规能效墙下稳帧运行。"
	switch mode {
	case "3w":
		mult = 0.74
		detail = "3W 省电模式，低温长续航但高负载场景有轻微降帧。"
	case "8w":
		mult = 1.18
		bottleneck = "thermal_limit"
		detail = "8W 满血释放模式，建议配合散热背夹防止高温降频。"
	}
	fps := math.Min(120, 60.0*(s5w/math.Max(in.Game.BaselineGPUScore, 1))*mult)
	return Result{
		GameSlug:         in.Game.Slug,
		GameName:         in.Game.Name,
		Platform:         "mobile",
		Resolution:       "native_mobile_" + mode,
		EstAvgFPS:        math.Round(fps*10) / 10,
		Est1PctLowFPS:    math.Round(fps*0.84*10) / 10,
		Bottleneck:       bottleneck,
		BottleneckDetail: detail,
		Advice:           []string{"手机芯片体验核心看 5W 稳态能效比与散热面积，而非瞬时峰值跑分。"},
	}, nil
}
