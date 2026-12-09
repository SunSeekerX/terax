package compat_power

import (
	"fmt"
	"math"
	"strings"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
)

type PartEntry struct {
	Item  contract.EffectiveHardwareItem
	Count int
}

type Issue struct {
	Severity string `json:"severity"` // error | warn | ok
	Rule     string `json:"rule"`
	Message  string `json:"message"`
}

type Result struct {
	Status                string  `json:"status"` // ok | warn | error
	ContinuousWatts       int     `json:"continuousWatts"`
	TransientPeakWatts    int     `json:"transientPeakWatts"`
	RecommendedPSUWatts   int     `json:"recommendedPsuWatts"`
	SelectedPSUWatts      int     `json:"selectedPsuWatts"`
	TotalPriceCNY         float64 `json:"totalPriceCny"`
	Issues                []Issue `json:"issues"`
}

func Evaluate(parts []PartEntry) Result {
	var cpu, mobo, ram, psu, cooler, pcCase *contract.EffectiveHardwareItem
	var gpus []PartEntry
	var totalPrice, contWatts, peakExtra float64

	for i := range parts {
		p := &parts[i]
		cnt := p.Count
		if cnt <= 0 {
			cnt = 1
		}
		price := p.Item.RefStreetCNY
		if price <= 0 {
			price = p.Item.MsrpCNY
		}
		totalPrice += price * float64(cnt)

		switch p.Item.Category {
		case "cpu", "desktop_cpu", "laptop_cpu", "server_cpu":
			cpu = &p.Item
			contWatts += math.Max(p.Item.TDPWatts, 65)
		case "motherboard":
			mobo = &p.Item
			contWatts += 45
		case "ram":
			ram = &p.Item
			contWatts += 12 * float64(cnt)
		case "storage":
			contWatts += 8 * float64(cnt)
		case "gpu", "desktop_gpu", "laptop_gpu", "ai_gpu", "workstation_gpu":
			gpus = append(gpus, PartEntry{Item: p.Item, Count: cnt})
			gpuW := p.Item.TDPWatts
			if gpuW <= 0 {
				gpuW = 200
			}
			contWatts += gpuW * float64(cnt)
			// 高功耗显卡瞬时峰值拉载（ATX 3.0/3.1 重点）
			if gpuW >= 300 {
				peakExtra += gpuW * 0.65 * float64(cnt)
			} else {
				peakExtra += gpuW * 0.25 * float64(cnt)
			}
		case "psu":
			psu = &p.Item
		case "cooler":
			cooler = &p.Item
			contWatts += 15
		case "pc_case":
			pcCase = &p.Item
			contWatts += 15
		}
	}

	var issues []Issue
	// 1. CPU 与主板插槽校验
	if cpu != nil && mobo != nil {
		cs := canonical.String(cpu.Specs, "socket")
		ms := canonical.String(mobo.Specs, "socket")
		if cs != "" && ms != "" && !strings.EqualFold(cs, ms) {
			issues = append(issues, Issue{Severity: "error", Rule: "cpu_mobo_socket", Message: fmt.Sprintf("CPU 插槽(%s)与主板插槽(%s)不兼容。", cs, ms)})
		}
	}

	// 2. 主板与内存代数校验
	if mobo != nil && ram != nil {
		mt := canonical.String(mobo.Specs, "memory_type")
		rt := canonical.String(ram.Specs, "memory_type")
		if mt != "" && rt != "" && !strings.Contains(strings.ToUpper(mt), strings.ToUpper(rt)) {
			issues = append(issues, Issue{Severity: "error", Rule: "mobo_ram_type", Message: fmt.Sprintf("主板支持内存(%s)与所选内存(%s)代数冲突。", mt, rt)})
		}
		mSlots := canonical.Int(mobo.Specs, "memory_slots")
		rSticks := canonical.Int(ram.Specs, "sticks")
		if mSlots > 0 && rSticks > mSlots {
			issues = append(issues, Issue{Severity: "error", Rule: "mobo_ram_slots", Message: fmt.Sprintf("内存根数(%d)超出主板槽位(%d)。", rSticks, mSlots)})
		}
	}

	// 3. 显卡长度/多卡槽厚/PCIe拆分/供电接口校验
	totalGPUCount := 0
	totalGPUSlots := 0.0
	need12v2x6 := 0
	for _, g := range gpus {
		totalGPUCount += g.Count
		length := canonical.Float64(g.Item.Specs, "length_mm")
		slots := canonical.Float64(g.Item.Specs, "slot_width")
		if slots <= 0 {
			slots = 2.0
		}
		totalGPUSlots += slots * float64(g.Count)
		conn := strings.ToLower(canonical.String(g.Item.Specs, "power_connector"))
		if conn == "" {
			conn = strings.ToLower(canonical.String(g.Item.Specs, "power_connectors"))
		}
		if strings.Contains(conn, "12v") || strings.Contains(conn, "16pin") || strings.Contains(conn, "16-pin") {
			need12v2x6 += g.Count
		}
		if pcCase != nil {
			maxLen := canonical.Float64(pcCase.Specs, "max_gpu_length_mm")
			if maxLen > 0 && length > maxLen {
				sev, suffix := estimateSeverityPair(pcCase.Specs, "max_gpu_length_mm", g.Item.Specs, "length_mm", "机箱或显卡长度")
				issues = append(issues, Issue{Severity: sev, Rule: "case_gpu_length", Message: fmt.Sprintf("%s 长度 %.0fmm 超出机箱限长 %.0fmm%s。", g.Item.DisplayName, length, maxLen, suffix)})
			}
			maxSlots := canonical.Float64(pcCase.Specs, "max_gpu_thickness_slots")
			if maxSlots > 0 && slots > maxSlots {
				issues = append(issues, Issue{Severity: "warn", Rule: "case_gpu_thickness", Message: fmt.Sprintf("%s 占槽厚度 %.1f 槽超出机箱单卡限厚 %.1f 槽，存在侧板顶卡或风扇窒息风险。", g.Item.DisplayName, slots, maxSlots)})
			}
		}
		if g.Item.IsModded {
			issues = append(issues, Issue{Severity: "warn", Rule: "modded_hardware_notice", Message: fmt.Sprintf("包含魔改硬件 %s（风险:%s）：%s", g.Item.DisplayName, g.Item.ModRiskLevel, g.Item.DriverNotes)})
		}
	}
	if totalGPUCount >= 2 {
		if mobo != nil {
			bif := canonical.String(mobo.Specs, "pcie_bifurcation")
			if bif == "" || strings.EqualFold(bif, "none") {
				issues = append(issues, Issue{Severity: "warn", Rule: "multi_gpu_bifurcation", Message: "当前主板未标注支持 PCIe x8+x8 多卡拆分，第二张卡可能落到南桥 PCIe x4 通道影响多卡训练/通信速度。"})
			}
		}
		if pcCase != nil {
			caseSlots := canonical.Float64(pcCase.Specs, "pcie_expansion_slots")
			if caseSlots > 0 && totalGPUSlots > caseSlots {
				sev, suffix := estimateSeverity(pcCase.Specs, "pcie_expansion_slots", "机箱 PCIe 槽位")
				issues = append(issues, Issue{Severity: sev, Rule: "case_multi_gpu_slots", Message: fmt.Sprintf("多卡总厚度(%.1f 槽)超出机箱 PCIe 槽位(%.0f 槽)%s，建议改选涡轮双槽卡或开放式算力架。", totalGPUSlots, caseSlots, suffix)})
			}
		}
	}

	// 4. 散热器高度、双塔内存马甲避让、冷排尺寸与解热 TDP
	if cooler != nil && pcCase != nil {
		ch := canonical.Float64(cooler.Specs, "height_mm")
		maxH := canonical.Float64(pcCase.Specs, "max_cooler_height_mm")
		if ch > 0 && maxH > 0 && ch > maxH {
			sev, suffix := estimateSeverityPair(pcCase.Specs, "max_cooler_height_mm", cooler.Specs, "height_mm", "机箱限高或散热高度")
			issues = append(issues, Issue{Severity: sev, Rule: "case_cooler_height", Message: fmt.Sprintf("散热器高度 %.0fmm 超出机箱限高 %.0fmm%s。", ch, maxH, suffix)})
		}
		rad := canonical.Float64(cooler.Specs, "radiator_mm")
		if rad > 0 {
			topMax := canonical.Float64(pcCase.Specs, "radiator_top_mm")
			frontMax := canonical.Float64(pcCase.Specs, "radiator_front_mm")
			sideMax := canonical.Float64(pcCase.Specs, "radiator_side_mm")
			maxCaseRad := maxFloat(topMax, frontMax, sideMax)
			radEst := isAnyEstimatedField(pcCase.Specs, "radiator_top_mm", "radiator_front_mm", "radiator_side_mm", "radiator_support") ||
				isEstimatedField(cooler.Specs, "radiator_mm")
			if maxCaseRad > 0 && rad > maxCaseRad {
				sev, suffix := "error", ""
				if radEst {
					sev = "warn"
					suffix = "（注：该冷排位限值为≈估算值，装机请以实测规格核实）"
				}
				issues = append(issues, Issue{Severity: sev, Rule: "case_aio_radiator", Message: fmt.Sprintf("水冷冷排尺寸 %.0fmm 超出机箱最大冷排位 %.0fmm%s。", rad, maxCaseRad, suffix)})
			} else if topMax >= rad {
				topClear := canonical.Float64(pcCase.Specs, "radiator_top_clearance_mm")
				radStack := canonical.Float64(cooler.Specs, "total_rad_stack_mm")
				radThick := canonical.Float64(cooler.Specs, "radiator_thickness_mm")
				stackFallbackEst := false
				if radStack <= 0 && radThick > 0 {
					if fanThick := canonical.Float64(cooler.Specs, "fan_thickness_mm"); fanThick > 0 {
						radStack = radThick + fanThick
					} else {
						// 缺少含风扇总厚与风扇厚度时按标准 25mm 扇估算，显式标记为估算避免对 30mm 厚扇误判放行或硬报错
						radStack = radThick + 25
						stackFallbackEst = true
					}
				}
				altFits := frontMax >= rad || sideMax >= rad
				stackEst := radEst || stackFallbackEst ||
					isEstimatedField(pcCase.Specs, "radiator_top_clearance_mm") ||
					isAnyEstimatedField(cooler.Specs, "total_rad_stack_mm", "radiator_thickness_mm", "fan_thickness_mm")
				if topClear > 0 && radStack > topClear {
					if altFits {
						suffix := ""
						if stackFallbackEst {
							suffix = "（注：总厚按冷排厚+25mm标准扇估算）"
						}
						issues = append(issues, Issue{
							Severity: "warn",
							Rule:     "case_aio_radiator_thickness",
							Message:  fmt.Sprintf("水冷冷排+风扇总厚度 %.0fmm 超出机箱顶部冷排净空 %.0fmm%s，顶装会顶主板/内存，请改用前置或侧置 %.0fmm 冷排位。", radStack, topClear, suffix, rad),
						})
					} else {
						sev, suffix := "error", ""
						if stackEst {
							sev = "warn"
							suffix = "（注：冷排位、净空或总厚含≈估算值，装机请以实测核实）"
						}
						issues = append(issues, Issue{
							Severity: sev,
							Rule:     "case_aio_radiator_thickness",
							Message:  fmt.Sprintf("水冷冷排+风扇总厚度 %.0fmm 超出机箱唯一可装 %.0fmm 的顶部冷排净空 %.0fmm%s。", radStack, rad, topClear, suffix),
						})
					}
				} else if topClear > 0 && stackFallbackEst && radStack > 0 && radStack+5 > topClear {
					issues = append(issues, Issue{
						Severity: "warn",
						Rule:     "case_aio_radiator_thickness",
						Message:  fmt.Sprintf("水冷仅标注冷排厚度 %.0fmm 而缺含风扇总厚度，按标准 25mm 风扇估算总厚约 %.0fmm，与机箱顶部净空 %.0fmm 余量不足 5mm（若配备 28~30mm 厚扇将顶壳），请以实测总厚核实。", radThick, radStack, topClear),
					})
				}
			}
		}
	}
	if cooler != nil && ram != nil {
		ramH := canonical.Float64(ram.Specs, "height_mm")
		clearH := canonical.Float64(cooler.Specs, "ram_clearance_mm")
		if ramH > 0 && clearH > 0 && ramH > clearH {
			issues = append(issues, Issue{Severity: "warn", Rule: "cooler_ram_clearance", Message: fmt.Sprintf("内存马甲高度 %.1fmm 高于散热器前置内存避让 %.0fmm，需抬高前风扇或改选矮马甲内存。", ramH, clearH)})
		}
	}
	if cooler != nil && cpu != nil {
		maxTDP := canonical.Float64(cooler.Specs, "max_tdp_watts")
		if maxTDP > 0 && cpu.TDPWatts > maxTDP {
			estTag := ""
			if strings.EqualFold(canonical.String(cooler.Specs, "tdp_method"), "structural_class_calibrated") || isEstimatedField(cooler.Specs, "max_tdp_watts") {
				estTag = "（注：该散热器解热功耗为≈估算值，请以实测压测为准）"
			}
			issues = append(issues, Issue{Severity: "warn", Rule: "cooler_tdp", Message: fmt.Sprintf("CPU 满载功耗(%.0fW)高于散热器标称解热能力(%.0fW)，高负载可能降频%s。", cpu.TDPWatts, maxTDP, estTag)})
		}
	}

	if psu != nil && pcCase != nil {
		psuLen := canonical.Float64(psu.Specs, "length_mm")
		maxPsuLen := canonical.Float64(pcCase.Specs, "max_psu_length_mm")
		if psuLen > 0 && maxPsuLen > 0 && psuLen > maxPsuLen {
			sev, suffix := estimateSeverityPair(pcCase.Specs, "max_psu_length_mm", psu.Specs, "length_mm", "机箱或电源长度")
			issues = append(issues, Issue{Severity: sev, Rule: "case_psu_length", Message: fmt.Sprintf("电源长度 %.0fmm 超出机箱限长 %.0fmm%s。", psuLen, maxPsuLen, suffix)})
		}
	}

	// 5. 电源额定功率、瞬时拉载与 12V-2x6 / 12VHPWR 接口校验
	contInt := int(math.Ceil(contWatts))
	peakInt := int(math.Ceil(contWatts + peakExtra))
	recPSU := int(math.Ceil((contWatts*1.35)/50.0)) * 50
	if recPSU < 450 {
		recPSU = 450
	}
	selectedPSU := 0
	if psu != nil {
		selectedPSU = int(canonical.Float64(psu.Specs, "rated_watts"))
		if selectedPSU < contInt+100 {
			issues = append(issues, Issue{Severity: "error", Rule: "psu_underpowered", Message: fmt.Sprintf("所选电源额定 %dW 不足以支撑整机持续功耗 %dW（推荐 >= %dW）。", selectedPSU, contInt, recPSU)})
		} else if selectedPSU < recPSU {
			issues = append(issues, Issue{Severity: "warn", Rule: "psu_tight_headroom", Message: fmt.Sprintf("电源余量偏紧（所选 %dW < 推荐 %dW，瞬时峰值约 %dW）。", selectedPSU, recPSU, peakInt)})
		}
		native12v := canonical.Int(psu.Specs, "native_12v2x6_count") + canonical.Int(psu.Specs, "native_12vhpwr_count")
		if need12v2x6 > native12v {
			issues = append(issues, Issue{Severity: "warn", Rule: "psu_12v2x6_connector", Message: fmt.Sprintf("需要 %d 个原生 12V-2x6/12VHPWR 接口，当前电源仅提供 %d 个，建议使用 ATX 3.1 电源避免转接线过热风险。", need12v2x6, native12v)})
		}
	}

	status := "ok"
	for _, is := range issues {
		if is.Severity == "error" {
			status = "error"
			break
		}
		if is.Severity == "warn" {
			status = "warn"
		}
	}
	if len(issues) == 0 {
		issues = append(issues, Issue{Severity: "ok", Rule: "all_clear", Message: "全部物理尺寸、接口协议与电源余量校验通过。"})
	}

	return Result{
		Status:              status,
		ContinuousWatts:     contInt,
		TransientPeakWatts:  peakInt,
		RecommendedPSUWatts: recPSU,
		SelectedPSUWatts:    selectedPSU,
		TotalPriceCNY:       math.Round(totalPrice*100) / 100,
		Issues:              issues,
	}
}

func isEstimatedField(specs map[string]any, field string) bool {
	if specs == nil {
		return false
	}
	raw, ok := specs["estimated_fields"]
	if !ok || raw == nil {
		return false
	}
	target := strings.ToLower(strings.TrimSpace(field))
	switch v := raw.(type) {
	case string:
		tokens := strings.FieldsFunc(v, func(r rune) bool {
			return r == '/' || r == ',' || r == '、' || r == ' ' || r == '\t' || r == ';'
		})
		for _, tok := range tokens {
			if strings.EqualFold(strings.TrimSpace(tok), target) {
				return true
			}
		}
	case []string:
		for _, item := range v {
			if strings.EqualFold(strings.TrimSpace(item), target) {
				return true
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.EqualFold(strings.TrimSpace(s), target) {
				return true
			}
		}
	}
	return false
}

func isAnyEstimatedField(specs map[string]any, fields ...string) bool {
	for _, f := range fields {
		if isEstimatedField(specs, f) {
			return true
		}
	}
	return false
}

func estimateSeverity(specs map[string]any, field, label string) (string, string) {
	if isEstimatedField(specs, field) {
		return "warn", fmt.Sprintf("（注：该%s为≈估算值，装机请以实测规格核实）", label)
	}
	return "error", ""
}

func estimateSeverityPair(s1 map[string]any, f1 string, s2 map[string]any, f2, label string) (string, string) {
	if isEstimatedField(s1, f1) || isEstimatedField(s2, f2) {
		return "warn", fmt.Sprintf("（注：该%s含≈估算值，装机请以实测规格核实）", label)
	}
	return "error", ""
}

func maxFloat(vals ...float64) float64 {
	best := 0.0
	for _, v := range vals {
		if v > best {
			best = v
		}
	}
	return best
}
