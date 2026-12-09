<template>
  <div class="flex items-center gap-1.5 shrink-0" data-client-fixed-spacing>
    <!-- 顶部快捷字号调节条 (A- / 当前字号点击开设置抽屉 / A+) -->
    <div
      class="flex items-center p-0.5 rounded-[9px] border shrink-0"
      style="background: var(--tx-input); border-color: var(--tx-border);"
    >
      <button
        type="button"
        data-testid="font-dec"
        class="px-2 py-1 rounded-[7px] border-0 cursor-pointer text-[12px] font-bold tx-mono leading-none transition disabled:opacity-35 disabled:cursor-not-allowed"
        style="background: transparent; color: var(--tx-text-secondary);"
        title="缩小字号 ([)"
        :disabled="prefs.fontSize <= FONT_SIZE_MIN"
        @click="stepFontSize(-1)"
      >
        A-
      </button>

      <button
        type="button"
        data-testid="display-prefs-trigger"
        class="px-2 py-1 rounded-[7px] border-0 cursor-pointer text-[11.5px] font-semibold tx-mono leading-none flex items-center gap-1 transition"
        style="background: var(--tx-card); color: var(--tx-accent); box-shadow: var(--tx-shadow-card);"
        title="打开外观、17套主题与显示偏好设置"
        @click="$emit('open-settings')"
      >
        <span>{{ prefs.fontSize }}px</span>
      </button>

      <button
        type="button"
        data-testid="font-inc"
        class="px-2 py-1 rounded-[7px] border-0 cursor-pointer text-[12px] font-bold tx-mono leading-none transition disabled:opacity-35 disabled:cursor-not-allowed"
        style="background: transparent; color: var(--tx-text-secondary);"
        title="放大字号 (])"
        :disabled="prefs.fontSize >= FONT_SIZE_MAX"
        @click="stepFontSize(1)"
      >
        A+
      </button>
    </div>
  </div>
</template>

<script setup>
import { FONT_SIZE_MAX, FONT_SIZE_MIN, useDisplayPrefs } from '../displayPrefs.js'

defineEmits(['open-settings'])

const { prefs, stepFontSize } = useDisplayPrefs()
</script>
