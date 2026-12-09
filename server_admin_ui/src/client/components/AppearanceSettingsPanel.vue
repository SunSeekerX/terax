<template>
  <div class="space-y-4 select-none" :class="compact ? '' : 'pb-6'">
    <!-- 顶部栏（全页模式展示标题，抽屉模式由 drawer header 提供） -->
    <div v-if="!compact" class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <div class="flex items-center gap-2.5">
          <h1 class="m-0 text-lg font-bold tracking-tight">外观、主题与显示偏好设置</h1>
          <span class="tx-pill tx-pill-accent">{{ currentPresetMeta.name }} · 共 {{ THEME_PRESETS.length }} 套</span>
          <span v-if="changedCount > 0" class="tx-pill tx-pill-cyan tx-mono">已定制 {{ changedCount }} 项</span>
        </div>
        <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
          全部调节实时生效并自动持久化到本地浏览器；含 17 套日夜双模主题、亮度、缩放、字号字体、毛玻璃材质、圆角密度与无障碍开关。
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="tx-btn-ghost" @click="copyConfig">
          <Icon icon="lucide:copy" class="w-3.5 h-3.5" />
          <span>{{ copyStatus || '复制配置 JSON' }}</span>
        </button>
        <button type="button" class="tx-btn-ghost" @click="showImportBox = !showImportBox">
          <Icon icon="lucide:download" class="w-3.5 h-3.5" />
          <span>导入配置</span>
        </button>
        <button
          type="button"
          data-testid="settings-reset-all"
          class="tx-btn-ghost"
          :disabled="changedCount === 0"
          @click="resetDisplayPrefs"
        >
          <Icon icon="lucide:rotate-ccw" class="w-3.5 h-3.5" />
          <span>恢复全部默认</span>
        </button>
      </div>
    </div>

    <!-- 抽屉模式下的顶部状态条 + 展开完整设置页入口 -->
    <div v-else class="flex flex-wrap items-center justify-between gap-2 pb-1">
      <div class="flex items-center gap-1.5 text-xs" style="color: var(--tx-text-muted);">
        <span class="w-2 h-2 rounded-full" style="background: var(--tx-success);" />
        <span>实时生效 · 已定制 {{ changedCount }} 项</span>
      </div>
      <div class="flex items-center gap-1.5">
        <button type="button" class="tx-btn-ghost !py-1 !px-2 text-xs" @click="$emit('open-full-page')">
          <Icon icon="lucide:maximize-2" class="w-3.5 h-3.5" />
          <span>打开完整设置页</span>
        </button>
        <button
          type="button"
          data-testid="settings-reset-all"
          class="tx-btn-ghost !py-1 !px-2 text-xs"
          :disabled="changedCount === 0"
          @click="resetDisplayPrefs"
        >
          <Icon icon="lucide:rotate-ccw" class="w-3.5 h-3.5" />
          <span>重置</span>
        </button>
      </div>
    </div>

    <!-- 可选 JSON 导入框 -->
    <div v-if="showImportBox" class="tx-card p-3.5 space-y-2">
      <div class="flex items-center justify-between text-xs font-semibold">
        <span>粘贴 TeraX 显示配置 JSON</span>
        <span v-if="importError" style="color: var(--tx-danger)">{{ importError }}</span>
      </div>
      <textarea
        v-model="importDraft"
        rows="3"
        placeholder='{"themePreset":"liquid_glass","fontSize":16,"brightness":100}'
        class="w-full rounded-lg border p-2.5 text-xs tx-mono outline-none select-text"
        style="background: var(--tx-input); border-color: var(--tx-border); color: var(--tx-text);"
      />
      <div class="flex justify-end gap-2">
        <button type="button" class="tx-btn-ghost !py-1 text-xs" @click="showImportBox = false">取消</button>
        <button type="button" class="tx-btn-primary !py-1 text-xs" @click="applyImport">应用导入</button>
      </div>
    </div>

    <!-- 主体布局：全页模式双栏（左：主题/亮度/强调色，右：缩放/字号/材质/实时预览），抽屉模式单列顺排 -->
    <div :class="compact ? 'space-y-3.5' : 'grid grid-cols-1 xl:grid-cols-12 gap-4 items-start'">
      <!-- 左栏（全页 7 列）：外观模式 + 亮度 + 17 套主题 + 强调色覆盖 -->
      <div :class="compact ? 'space-y-3.5' : 'xl:col-span-7 space-y-4'">
        <!-- 1. 护眼外观模式 & 主题亮度 -->
        <section class="tx-card p-4 space-y-4">
          <div class="space-y-2">
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm">护眼外观模式</span>
              <span class="text-[11px]" style="color: var(--tx-text-muted)">快捷键 T 快速切日夜</span>
            </div>
            <div class="grid grid-cols-3 gap-2">
              <button
                v-for="m in COLOR_MODE_OPTIONS"
                :key="m.id"
                type="button"
                :data-testid="`color-mode-${m.id}`"
                class="py-2 px-3 rounded-xl border text-xs font-semibold cursor-pointer flex items-center justify-center gap-1.5 transition"
                :style="prefs.colorMode === m.id ? activeChipStyle : idleChipStyle"
                @click="setColorMode(m.id)"
              >
                <Icon :icon="m.icon" class="w-4 h-4 shrink-0" />
                <span>{{ m.label }}</span>
              </button>
            </div>
          </div>

          <div class="pt-3 border-t space-y-2.5" style="border-color: var(--tx-divider);">
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm">主题亮度</span>
              <span class="tx-pill tx-pill-accent tx-mono">{{ prefs.brightness }}%</span>
            </div>
            <div class="px-1">
              <el-slider
                v-model="brightnessModel"
                :min="BRIGHTNESS_MIN"
                :max="BRIGHTNESS_MAX"
                :step="1"
                :show-tooltip="false"
                size="small"
              />
            </div>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="bp in BRIGHTNESS_PRESETS"
                :key="bp.value"
                type="button"
                class="px-2.5 py-1 rounded-full border text-[11.5px] font-medium cursor-pointer transition"
                :style="prefs.brightness === bp.value ? activeChipStyle : idleChipStyle"
                @click="setBrightness(bp.value)"
              >
                {{ bp.label }}
              </button>
            </div>
          </div>
        </section>

        <!-- 2. 17 套主题风格（现代质感 / 国风雅韵 / 管理端经典） -->
        <section class="tx-card p-4 space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div class="font-bold text-sm">主题风格（全 17 套日夜双模）</div>
              <div class="text-[11px] mt-0.5" style="color: var(--tx-text-muted)">
                {{ currentPresetMeta.hint }}
              </div>
            </div>
            <span class="tx-pill tx-pill-accent">当前：{{ currentPresetMeta.name }}</span>
          </div>

          <div v-for="grp in THEME_GROUPS" :key="grp.id" class="space-y-2">
            <div class="flex items-center justify-between text-[11.5px]" style="color: var(--tx-text-muted)">
              <span class="font-semibold">{{ grp.label }}</span>
              <span class="hidden sm:inline opacity-80">{{ grp.desc }}</span>
            </div>
            <div class="flex flex-wrap gap-2">
              <button
                v-for="t in themesByGroup(grp.id)"
                :key="t.id"
                type="button"
                :data-testid="`theme-preset-${t.id}`"
                class="px-2.5 py-1.5 rounded-xl border cursor-pointer flex items-center gap-2 transition text-xs font-semibold"
                :style="prefs.themePreset === t.id ? activeThemeChipStyle : idleChipStyle"
                :title="`${t.name} · ${t.hint}`"
                @click="setThemePreset(t.id)"
              >
                <!-- 双色预览胶囊 -->
                <span
                  class="inline-flex items-center justify-end w-7 h-4 rounded-full p-0.5 border shrink-0"
                  :style="{ background: t.preview.bg, borderColor: 'rgba(128,128,128,0.28)' }"
                >
                  <span class="w-2.5 h-2.5 rounded-full shadow-sm" :style="{ background: t.preview.accent }" />
                </span>
                <span>{{ t.name }}</span>
              </button>
            </div>
          </div>

          <!-- 强调色自由覆盖 -->
          <div class="pt-3 border-t space-y-2" style="border-color: var(--tx-divider);">
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold text-xs" style="color: var(--tx-text-secondary)">强调色覆盖（可独立于主题自由换色）</span>
              <span class="text-[11px] tx-mono" style="color: var(--tx-accent)">{{ accentLabel }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
              <button
                v-for="a in presetAccents"
                :key="a.id"
                type="button"
                class="px-2.5 py-1 rounded-full border text-[11.5px] font-medium cursor-pointer flex items-center gap-1.5 transition"
                :style="prefs.accentOverride === a.id ? activeChipStyle : idleChipStyle"
                @click="setAccentOverride(a.id)"
              >
                <span class="w-3 h-3 rounded-full shrink-0 border border-black/15" :style="{ background: a.swatch }" />
                <span>{{ a.label }}</span>
              </button>

              <!-- 任意 Hex 拾色器 -->
              <label
                class="px-2.5 py-1 rounded-full border text-[11.5px] font-medium cursor-pointer inline-flex items-center gap-1.5 transition"
                :style="prefs.accentOverride === 'custom' ? activeChipStyle : idleChipStyle"
              >
                <input
                  type="color"
                  :value="prefs.customAccentHex"
                  class="w-3.5 h-3.5 p-0 border-0 bg-transparent cursor-pointer"
                  @input="setCustomAccentHex($event.target.value)"
                />
                <span>自定义色</span>
              </label>
            </div>
          </div>
        </section>

        <!-- 3. 材质、圆角、布局与无障碍开关 -->
        <section class="tx-card p-4 space-y-4">
          <div class="font-bold text-sm">材质、布局与交互细节</div>

          <!-- 毛玻璃材质 -->
          <div class="space-y-1.5">
            <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">卡片材质与毛玻璃</div>
            <div class="grid grid-cols-2 sm:grid-cols-4 gap-1.5">
              <button
                v-for="g in GLASS_MODE_OPTIONS"
                :key="g.id"
                type="button"
                class="py-1.5 px-2 rounded-lg border text-xs font-medium cursor-pointer transition text-center"
                :style="prefs.glassMode === g.id ? activeChipStyle : idleChipStyle"
                @click="setGlassMode(g.id)"
              >
                {{ g.label }}
              </button>
            </div>
          </div>

          <!-- 圆角轮廓 & 排布密度 -->
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">圆角轮廓</div>
              <div class="grid grid-cols-2 gap-1.5">
                <button
                  v-for="r in RADIUS_STYLE_OPTIONS"
                  :key="r.id"
                  type="button"
                  class="py-1.5 px-2 rounded-lg border text-xs font-medium cursor-pointer transition text-center"
                  :style="prefs.radiusStyle === r.id ? activeChipStyle : idleChipStyle"
                  @click="setRadiusStyle(r.id)"
                >
                  {{ r.label }}
                </button>
              </div>
            </div>
            <div class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">排布密度</div>
              <div class="grid grid-cols-3 gap-1.5">
                <button
                  v-for="d in DENSITY_OPTIONS"
                  :key="d.id"
                  type="button"
                  class="py-1.5 px-2 rounded-lg border text-xs font-medium cursor-pointer transition text-center"
                  :style="prefs.density === d.id ? activeChipStyle : idleChipStyle"
                  @click="setDensity(d.id)"
                >
                  {{ d.label }}
                </button>
              </div>
            </div>
          </div>

          <!-- 内容宽度 & 卡片网格列密 -->
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">内容阅读宽度</div>
              <div class="grid grid-cols-3 gap-1.5">
                <button
                  v-for="w in CONTENT_WIDTH_OPTIONS"
                  :key="w.id"
                  type="button"
                  class="py-1.5 px-1.5 rounded-lg border text-[11.5px] font-medium cursor-pointer transition text-center truncate"
                  :style="prefs.contentWidth === w.id ? activeChipStyle : idleChipStyle"
                  :title="w.label"
                  @click="setContentWidth(w.id)"
                >
                  {{ w.label.split(' ')[0] }}
                </button>
              </div>
            </div>
            <div class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">图谱卡片列宽</div>
              <div class="grid grid-cols-3 gap-1.5">
                <button
                  v-for="c in CARD_GRID_OPTIONS"
                  :key="c.id"
                  type="button"
                  class="py-1.5 px-1.5 rounded-lg border text-[11.5px] font-medium cursor-pointer transition text-center truncate"
                  :style="prefs.cardGrid === c.id ? activeChipStyle : idleChipStyle"
                  @click="setCardGrid(c.id)"
                >
                  {{ c.label }}
                </button>
              </div>
            </div>
          </div>

          <!-- 无障碍与交互开关 -->
          <div class="pt-3 border-t grid grid-cols-1 sm:grid-cols-3 gap-2.5" style="border-color: var(--tx-divider);">
            <label
              class="flex items-center justify-between gap-2 px-3 py-2 rounded-xl border cursor-pointer"
              style="background: var(--tx-surface-sub); border-color: var(--tx-border);"
            >
              <span class="text-xs font-medium">增强对比度</span>
              <el-switch
                :model-value="prefs.contrast === 'enhanced'"
                size="small"
                @change="(v) => setContrast(v ? 'enhanced' : 'standard')"
              />
            </label>
            <label
              class="flex items-center justify-between gap-2 px-3 py-2 rounded-xl border cursor-pointer"
              style="background: var(--tx-surface-sub); border-color: var(--tx-border);"
            >
              <span class="text-xs font-medium">卡片悬浮微抬</span>
              <el-switch :model-value="prefs.hoverElevation" size="small" @change="setHoverElevation" />
            </label>
            <label
              class="flex items-center justify-between gap-2 px-3 py-2 rounded-xl border cursor-pointer"
              style="background: var(--tx-surface-sub); border-color: var(--tx-border);"
            >
              <span class="text-xs font-medium">减少页面动效</span>
              <el-switch :model-value="prefs.reducedMotion" size="small" @change="setReducedMotion" />
            </label>
          </div>
        </section>
      </div>

      <!-- 右栏（全页 5 列）：缩放、字号、字体、字重行距 + 实时视觉预览卡 -->
      <div :class="compact ? 'space-y-3.5' : 'xl:col-span-5 space-y-4'">
        <!-- 4. 显示大小（全局缩放）& 全局字号 -->
        <section class="tx-card p-4 space-y-4">
          <div class="space-y-2">
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm">显示大小（全局缩放）</span>
              <span class="tx-pill tx-pill-accent tx-mono">{{ prefs.uiScale }}%</span>
            </div>
            <div class="px-1">
              <el-slider
                v-model="uiScaleModel"
                :min="UI_SCALE_MIN"
                :max="UI_SCALE_MAX"
                :step="5"
                :show-tooltip="false"
                size="small"
              />
            </div>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="sc in UI_SCALE_PRESETS"
                :key="sc"
                type="button"
                class="px-2.5 py-1 rounded-full border text-[11.5px] font-semibold tx-mono cursor-pointer transition"
                :style="prefs.uiScale === sc ? activeChipStyle : idleChipStyle"
                @click="setUiScale(sc)"
              >
                {{ sc }}%
              </button>
            </div>
          </div>

          <div class="pt-3 border-t space-y-2.5" style="border-color: var(--tx-divider);">
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm">字体大小</span>
              <span class="tx-pill tx-pill-accent tx-mono">{{ fontSizeLabel }}</span>
            </div>
            <div class="grid grid-cols-7 gap-1">
              <button
                v-for="p in FONT_SIZE_PRESETS"
                :key="p.size"
                type="button"
                class="py-1.5 px-0 rounded-lg border text-[11.5px] font-semibold tx-mono cursor-pointer transition text-center"
                :style="prefs.fontSize === p.size ? activeChipStyle : idleChipStyle"
                :title="`${p.size}px (${p.label})`"
                @click="setFontSize(p.size)"
              >
                {{ p.size }}
              </button>
            </div>
            <div class="flex items-center gap-2.5 px-0.5">
              <span class="text-xs font-bold tx-mono" style="color: var(--tx-text-muted)">A</span>
              <el-slider
                v-model="fontSizeModel"
                :min="FONT_SIZE_MIN"
                :max="FONT_SIZE_MAX"
                :step="1"
                :show-tooltip="false"
                size="small"
                class="flex-1"
              />
              <span class="text-base font-bold tx-mono">A</span>
            </div>
            <label
              class="flex items-center justify-between gap-2 px-3 py-2 rounded-xl border cursor-pointer"
              style="background: var(--tx-surface-sub); border-color: var(--tx-border);"
            >
              <div class="min-w-0">
                <div class="text-xs font-medium">顶栏显示快捷字号条 (A- / A+)</div>
                <div class="text-[11px]" style="color: var(--tx-text-muted)">默认收起以保持顶栏简洁；快捷键 [ / ] / 0 始终可用</div>
              </div>
              <el-switch
                :model-value="prefs.showTopbarFontControl"
                data-testid="toggle-topbar-font-control"
                size="small"
                @change="setShowTopbarFontControl"
              />
            </label>
          </div>
        </section>

        <!-- 5. 字体家族、等宽字体、字重与行距 -->
        <section class="tx-card p-4 space-y-3.5">
          <div class="font-bold text-sm">字体与排版</div>

          <div class="space-y-1.5">
            <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">界面正文与标题字体</div>
            <div class="grid grid-cols-2 gap-1.5">
              <button
                v-for="opt in FONT_STYLE_OPTIONS"
                :key="opt.id"
                type="button"
                class="px-2.5 py-1.5 rounded-lg border text-xs font-medium cursor-pointer transition text-left truncate"
                :style="[prefs.fontStyle === opt.id ? activeChipStyle : idleChipStyle, { fontFamily: opt.stack }]"
                :title="opt.label"
                @click="setFontStyle(opt.id)"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <div class="space-y-1.5">
            <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">参数 / 代码等宽字体</div>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="opt in CODE_FONT_OPTIONS"
                :key="opt.id"
                type="button"
                class="px-2.5 py-1 rounded-lg border text-xs font-medium cursor-pointer transition"
                :style="[prefs.codeFont === opt.id ? activeChipStyle : idleChipStyle, { fontFamily: opt.stack }]"
                @click="setCodeFont(opt.id)"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">正文字重</div>
              <div class="grid grid-cols-2 gap-1.5">
                <button
                  v-for="w in FONT_WEIGHT_OPTIONS"
                  :key="w.id"
                  type="button"
                  class="py-1.5 px-2 rounded-lg border text-[11.5px] cursor-pointer transition text-center"
                  :style="[prefs.fontWeight === w.id ? activeChipStyle : idleChipStyle, { fontWeight: w.id }]"
                  @click="setFontWeight(w.id)"
                >
                  {{ w.label }}
                </button>
              </div>
            </div>
            <div class="space-y-1.5">
              <div class="text-xs font-semibold" style="color: var(--tx-text-secondary)">正文行距</div>
              <div class="grid grid-cols-2 gap-1.5">
                <button
                  v-for="l in LINE_HEIGHT_OPTIONS"
                  :key="l.id"
                  type="button"
                  class="py-1.5 px-2 rounded-lg border text-[11.5px] cursor-pointer transition text-center"
                  :style="prefs.lineHeight === l.id ? activeChipStyle : idleChipStyle"
                  @click="setLineHeight(l.id)"
                >
                  {{ l.label }}
                </button>
              </div>
            </div>
          </div>
        </section>

        <!-- 6. 实时视觉效果预览卡（全页模式醒目展示） -->
        <section v-if="!compact" class="tx-card p-4 space-y-3">
          <div class="flex items-center justify-between">
            <span class="font-bold text-sm">实时视觉预览</span>
            <span class="tx-pill tx-pill-cyan tx-mono">{{ currentPresetMeta.name }} · {{ prefs.fontSize }}px</span>
          </div>
          <div class="tx-card tx-card-interactive p-3.5 space-y-2.5">
            <div class="flex items-center justify-between gap-2">
              <div>
                <div class="font-bold text-sm">NVIDIA RTX 5090 32GB</div>
                <div class="text-xs" style="color: var(--tx-text-muted)">GB202 · Blackwell · PCIe 5.0 x16 · 1792 GB/s</div>
              </div>
              <span class="tx-pill tx-pill-danger">旗舰</span>
            </div>
            <div class="grid grid-cols-3 gap-2 pt-2 border-t tx-tabular" style="border-color: var(--tx-divider);">
              <div>
                <div class="text-[11px]" style="color: var(--tx-text-muted)">天梯分</div>
                <div class="font-bold tx-mono text-sm" style="color: var(--tx-accent)">440</div>
              </div>
              <div>
                <div class="text-[11px]" style="color: var(--tx-text-muted)">标称功耗</div>
                <div class="font-bold tx-mono text-sm" style="color: var(--tx-cyan)">575W</div>
              </div>
              <div>
                <div class="text-[11px]" style="color: var(--tx-text-muted)">参考市价</div>
                <div class="font-bold tx-mono text-sm" style="color: var(--tx-success)">¥19,800</div>
              </div>
            </div>
            <div class="flex items-center gap-2 pt-1">
              <button type="button" class="tx-btn-primary !py-1 text-xs">主按钮样式</button>
              <button type="button" class="tx-btn-ghost !py-1 text-xs">次级按钮</button>
              <span class="ml-auto text-[11px] tx-mono" style="color: var(--tx-text-muted)">FP4 3352 TOPS</span>
            </div>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import {
  ACCENT_OVERRIDES,
  BRIGHTNESS_MAX,
  BRIGHTNESS_MIN,
  BRIGHTNESS_PRESETS,
  CARD_GRID_OPTIONS,
  CODE_FONT_OPTIONS,
  COLOR_MODE_OPTIONS,
  CONTENT_WIDTH_OPTIONS,
  DENSITY_OPTIONS,
  FONT_SIZE_MAX,
  FONT_SIZE_MIN,
  FONT_SIZE_PRESETS,
  FONT_STYLE_OPTIONS,
  FONT_WEIGHT_OPTIONS,
  GLASS_MODE_OPTIONS,
  LINE_HEIGHT_OPTIONS,
  RADIUS_STYLE_OPTIONS,
  THEME_GROUPS,
  THEME_PRESETS,
  UI_SCALE_MAX,
  UI_SCALE_MIN,
  UI_SCALE_PRESETS,
  useDisplayPrefs,
} from '../displayPrefs.js'

defineProps({
  compact: { type: Boolean, default: false },
})

defineEmits(['open-full-page'])

const {
  prefs,
  currentPresetMeta,
  fontSizeLabel,
  accentLabel,
  changedCount,
  setColorMode,
  setThemePreset,
  setBrightness,
  setAccentOverride,
  setCustomAccentHex,
  setUiScale,
  setFontSize,
  setFontStyle,
  setCodeFont,
  setFontWeight,
  setLineHeight,
  setDensity,
  setRadiusStyle,
  setGlassMode,
  setContentWidth,
  setCardGrid,
  setContrast,
  setReducedMotion,
  setHoverElevation,
  setShowTopbarFontControl,
  resetDisplayPrefs,
  exportPrefsJSON,
  importPrefsJSON,
} = useDisplayPrefs()

const brightnessModel = computed({
  get: () => prefs.brightness,
  set: (v) => setBrightness(v),
})
const uiScaleModel = computed({
  get: () => prefs.uiScale,
  set: (v) => setUiScale(v),
})
const fontSizeModel = computed({
  get: () => prefs.fontSize,
  set: (v) => setFontSize(v),
})

const presetAccents = computed(() => ACCENT_OVERRIDES.filter((a) => a.id !== 'custom'))
const themesByGroup = (groupId) => THEME_PRESETS.filter((t) => t.group === groupId)

const activeChipStyle = {
  background: 'var(--tx-accent-soft)',
  color: 'var(--tx-accent)',
  borderColor: 'var(--tx-accent-border)',
}
const activeThemeChipStyle = {
  background: 'var(--tx-accent-soft)',
  color: 'var(--tx-accent)',
  borderColor: 'var(--tx-accent)',
  boxShadow: '0 0 0 1px var(--tx-accent-border)',
}
const idleChipStyle = {
  background: 'var(--tx-surface-sub)',
  color: 'var(--tx-text-secondary)',
  borderColor: 'var(--tx-border)',
}

const copyStatus = ref('')
const showImportBox = ref(false)
const importDraft = ref('')
const importError = ref('')

async function copyConfig() {
  try {
    await navigator.clipboard.writeText(exportPrefsJSON())
    copyStatus.value = '已复制!'
    setTimeout(() => { copyStatus.value = '' }, 1600)
  } catch {
    copyStatus.value = '复制失败'
    setTimeout(() => { copyStatus.value = '' }, 1600)
  }
}

function applyImport() {
  importError.value = ''
  try {
    importPrefsJSON(importDraft.value)
    showImportBox.value = false
    importDraft.value = ''
  } catch {
    importError.value = 'JSON 格式无效，请检查后重试'
  }
}
</script>
