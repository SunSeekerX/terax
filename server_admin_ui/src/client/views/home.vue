<template>
  <div class="h-dvh max-h-dvh flex flex-col overflow-hidden select-none" style="background: var(--tx-canvas-bg, var(--tx-canvas)); color: var(--tx-text);">
    <!-- 主体：左导航栏 + 右工作区 -->
    <div class="flex-1 min-h-0 flex overflow-hidden relative">
      <!-- 移动端遮罩 -->
      <div
        v-if="mobileNavOpen"
        class="fixed inset-0 z-40 bg-black/50 lg:hidden"
        @click="mobileNavOpen = false"
      />

      <!-- 左侧工作台导航栏 -->
      <aside
        class="shrink-0 flex flex-col border-r transition-all duration-200 z-50 lg:static fixed inset-y-0 left-0"
        :class="[
          railCollapsed ? 'lg:w-0 lg:overflow-hidden lg:border-r-0' : 'tx-sidebar-rail',
          mobileNavOpen ? 'translate-x-0 w-[260px]' : '-translate-x-full lg:translate-x-0',
        ]"
        style="background: var(--tx-rail); border-color: var(--tx-divider);"
        data-client-fixed-spacing
      >
        <!-- Brand Header -->
        <div class="min-h-[56px] py-2 px-3.5 flex items-center gap-2.5 shrink-0 border-b" style="border-color: var(--tx-divider);" data-client-fixed-spacing>
          <img
            src="/logo.webp"
            alt="TeraX"
            class="w-8 h-8 rounded-[9px] object-contain shrink-0 shadow-sm"
          />
          <div class="min-w-0">
            <div class="font-extrabold tracking-[0.06em] text-[13.5px] leading-tight">TERAX</div>
            <div class="text-[10px] tracking-wider uppercase truncate" style="color: var(--tx-text-muted)">
              HARDWARE GRAPH
            </div>
          </div>
        </div>

        <!-- 导航滚动区 -->
        <nav class="flex-1 min-h-0 overflow-y-auto px-2.5 py-3 space-y-4">
          <!-- 工作台 -->
          <div>
            <div class="px-2.5 mb-1.5 text-[11px] font-semibold tracking-wide" style="color: var(--tx-text-muted)">工作台</div>
            <div class="space-y-0.5">
              <button
                type="button"
                class="tx-nav-item"
                :class="{ 'is-active': activeView === 'catalog' && modFilter !== 'true' }"
                @click="switchCatalog(false)"
              >
                <Icon icon="lucide:layers" class="w-4 h-4 shrink-0" />
                <span class="truncate">全部硬件图谱</span>
                <span class="tx-nav-badge">{{ stats.totalItems || allItems.length }}</span>
              </button>
              <button
                type="button"
                class="tx-nav-item"
                :class="{ 'is-active': activeView === 'catalog' && modFilter === 'true' }"
                @click="switchCatalog(true)"
              >
                <Icon icon="lucide:flame" class="w-4 h-4 shrink-0" style="color: var(--tx-danger)" />
                <span class="truncate">魔改血统档案</span>
                <span class="tx-nav-badge">{{ stats.moddedItems || moddedCount }}</span>
              </button>
              <button
                type="button"
                class="tx-nav-item"
                :class="{ 'is-active': activeView === 'leaderboard' }"
                @click="setView('leaderboard')"
              >
                <Icon icon="lucide:trophy" class="w-4 h-4 shrink-0" />
                <span class="truncate">算力性价比天梯</span>
              </button>
              <button
                type="button"
                class="tx-nav-item"
                :class="{ 'is-active': activeView === 'compare' }"
                @click="setView('compare')"
              >
                <Icon icon="lucide:git-compare-arrows" class="w-4 h-4 shrink-0" />
                <span class="truncate">横向对比台</span>
                <span class="tx-nav-badge">{{ compareSlugs.length }}</span>
              </button>
            </div>
          </div>

          <!-- 计算与校验引擎 -->
          <div>
            <div class="px-2.5 mb-1.5 text-[11px] font-semibold tracking-wide" style="color: var(--tx-text-muted)">算力与校验引擎</div>
            <div class="space-y-0.5">
              <button type="button" class="tx-nav-item" :class="{ 'is-active': activeView === 'ai_lab' }" @click="setView('ai_lab')">
                <Icon icon="lucide:sparkles" class="w-4 h-4 shrink-0" />
                <span class="truncate">AI 算力实验室</span>
              </button>
              <button type="button" class="tx-nav-item" :class="{ 'is-active': activeView === 'gaming' }" @click="setView('gaming')">
                <Icon icon="lucide:gamepad-2" class="w-4 h-4 shrink-0" />
                <span class="truncate">游戏帧率推演</span>
              </button>
              <button type="button" class="tx-nav-item" :class="{ 'is-active': activeView === 'video_lab' }" @click="setView('video_lab')">
                <Icon icon="lucide:film" class="w-4 h-4 shrink-0" />
                <span class="truncate">视频编解码矩阵</span>
              </button>
              <button type="button" class="tx-nav-item" :class="{ 'is-active': activeView === 'pc_builder' }" @click="setView('pc_builder')">
                <Icon icon="lucide:wrench" class="w-4 h-4 shrink-0" />
                <span class="truncate">装机兼容 / 防烧</span>
              </button>
              <button type="button" class="tx-nav-item" :class="{ 'is-active': activeView === 'verify' }" @click="setView('verify')">
                <Icon icon="lucide:shield-check" class="w-4 h-4 shrink-0" />
                <span class="truncate">SN 验卡 / 矿潮</span>
              </button>
            </div>
          </div>

          <!-- 全部分组一级独立品类直达（显卡 / 处理器与手机SoC / 装机配件 / 显示与终端） -->
          <div v-for="grp in groupedRailCategories" :key="grp.key">
            <div class="px-2.5 mb-1 flex items-center justify-between gap-1 text-[11px] font-semibold tracking-wide" style="color: var(--tx-text-muted)">
              <span class="truncate">{{ grp.label }}</span>
              <button
                v-if="grp.aggregateKey"
                type="button"
                class="border-0 bg-transparent px-1.5 py-0 rounded text-[10.5px] font-semibold cursor-pointer transition shrink-0"
                :style="activeView === 'catalog' && catFilter === grp.aggregateKey && modFilter !== 'true'
                  ? { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)' }
                  : { color: 'var(--tx-text-muted)' }"
                :title="`查看${grp.aggregateLabel}（聚合全部细分品类）`"
                @click="selectCategoryFromRail(grp.aggregateKey)"
              >
                {{ grp.aggregateLabel }}
              </button>
            </div>
            <div class="space-y-0.5">
              <button
                v-for="cat in grp.items"
                :key="cat.key"
                type="button"
                class="tx-nav-item"
                :class="{ 'is-active': activeView === 'catalog' && catFilter === cat.key && modFilter !== 'true' }"
                @click="selectCategoryFromRail(cat.key)"
              >
                <Icon :icon="categoryIcon(cat.key)" class="w-3.5 h-3.5 shrink-0 opacity-80" />
                <span class="truncate text-[12.5px]">{{ cat.label }}</span>
                <span class="tx-nav-badge">{{ stats.byCategory?.[cat.key] || 0 }}</span>
              </button>
            </div>
          </div>
        </nav>

        <!-- 底部实用入口 -->
        <div class="p-2.5 border-t space-y-0.5 shrink-0" style="border-color: var(--tx-divider);" data-client-fixed-spacing>
          <button
            type="button"
            data-testid="nav-mobile-app-download"
            class="tx-nav-item"
            @click="mobileDownloadVisible = true; mobileNavOpen = false"
          >
            <Icon icon="lucide:smartphone" class="w-4 h-4 shrink-0" :style="{ color: 'var(--tx-accent)' }" />
            <span class="truncate">下载手机 App</span>
            <span class="tx-nav-badge">APK</span>
          </button>
          <a href="/admin" class="tx-nav-item no-underline">
            <Icon icon="lucide:sliders-horizontal" class="w-4 h-4 shrink-0" />
            <span>管理后台</span>
            <Icon icon="lucide:arrow-up-right" class="w-3.5 h-3.5 ml-auto opacity-60" />
          </a>
          <button
            type="button"
            data-testid="nav-settings-view"
            class="tx-nav-item"
            :class="{ 'is-active': activeView === 'settings' }"
            @click="setView('settings')"
          >
            <Icon icon="lucide:palette" class="w-4 h-4 shrink-0" :style="{ color: 'var(--tx-accent)' }" />
            <span class="truncate">外观与主题设置</span>
            <span class="tx-nav-badge">{{ currentPresetMeta.name.slice(0, 2) }}</span>
          </button>
          <button type="button" class="tx-nav-item" @click="toggleTheme">
            <Icon :icon="effectiveTheme === 'dark' ? 'lucide:sun' : 'lucide:moon'" class="w-4 h-4 shrink-0" />
            <span>{{ effectiveTheme === 'dark' ? '切至护眼日间' : '切至深邃夜间' }}</span>
          </button>
        </div>
      </aside>

      <!-- 右侧主工作区 -->
      <div class="flex-1 min-w-0 flex flex-col overflow-hidden">
        <!-- 顶部命令条（轻薄 46px 高度，留给工作区最大可视面积） -->
        <header
          class="min-h-[46px] py-1 shrink-0 px-3.5 flex items-center gap-2 border-b"
          style="background: var(--tx-topbar); border-color: var(--tx-divider);"
          data-client-fixed-spacing
        >
          <button
            type="button"
            class="tx-btn-ghost !px-2 !py-1 shrink-0"
            title="展开/收起侧栏"
            @click="toggleSidebar"
          >
            <Icon icon="lucide:panel-left" class="w-4 h-4" />
          </button>

          <!-- 全局搜索框（内嵌硬件品类选择器 + Ctrl+K，支持先选「全部显卡」等大类再搜 V100 / T10） -->
          <div
            class="flex items-center gap-1.5 flex-1 max-w-[580px] min-h-[32px] py-0.5 pl-1 pr-2.5 rounded-[8px] border transition-colors"
            style="background: var(--tx-input); border-color: var(--tx-border);"
          >
            <el-select
              :model-value="searchCategoryScope"
              size="small"
              filterable
              class="tx-search-scope-select shrink-0"
              data-testid="topbar-search-category"
              aria-label="搜索硬件品类范围"
              @change="onSearchCategoryChange"
            >
              <el-option label="全部硬件" value="">
                <div class="flex items-center justify-between gap-2 w-full">
                  <span>全部硬件</span>
                  <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(searchScopeCount('')) }}</span>
                </div>
              </el-option>
              <el-option-group label="按硬件大类">
                <el-option
                  v-for="grp in CATEGORY_GROUP_SCOPES"
                  :key="grp.key"
                  :label="grp.label"
                  :value="grp.key"
                >
                  <div class="flex items-center justify-between gap-2 w-full">
                    <span class="font-medium">{{ grp.label }}</span>
                    <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(searchScopeCount(grp.key)) }}</span>
                  </div>
                </el-option>
                <el-option label="魔改血统档案" value="__mod__">
                  <div class="flex items-center justify-between gap-2 w-full">
                    <span style="color: var(--tx-danger)">魔改血统档案</span>
                    <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(searchScopeCount('__mod__')) }}</span>
                  </div>
                </el-option>
              </el-option-group>
              <el-option-group
                v-for="grp in groupedRailCategories"
                :key="grp.key"
                :label="grp.label"
              >
                <el-option
                  v-for="cat in grp.items"
                  :key="cat.key"
                  :label="cat.label"
                  :value="cat.key"
                >
                  <div class="flex items-center justify-between gap-2 w-full">
                    <span>{{ cat.label }}</span>
                    <span class="tx-mono text-[11px] opacity-70">{{ formatFacetCount(searchScopeCount(cat.key)) }}</span>
                  </div>
                </el-option>
              </el-option-group>
            </el-select>
            <span class="w-px h-4 shrink-0" style="background: var(--tx-border);" />
            <Icon icon="lucide:search" class="w-4 h-4 shrink-0 ml-0.5" style="color: var(--tx-text-muted)" />
            <input
              ref="searchInputRef"
              :value="catalogFilters.keyword"
              type="text"
              :placeholder="searchPlaceholder"
              class="w-full min-w-0 bg-transparent border-0 outline-none text-[13px] select-text"
              style="color: var(--tx-text);"
              @input="onSearchInput($event.target.value)"
              @keydown.enter="onSearchEnter"
            />
            <button
              v-if="catalogFilters.keyword"
              type="button"
              class="border-0 bg-transparent p-0 cursor-pointer flex items-center"
              style="color: var(--tx-text-muted)"
              @click="clearSearch"
            >
              <Icon icon="lucide:x" class="w-3.5 h-3.5" />
            </button>
            <kbd
              v-else
              class="hidden sm:inline-block px-1.5 py-0.5 rounded text-[10px] tx-mono border shrink-0"
              style="background: var(--tx-card); border-color: var(--tx-border); color: var(--tx-text-muted);"
            >
              Ctrl+K
            </kbd>
          </div>

          <div class="ml-auto flex items-center gap-1.5">
            <!-- 网格/列表切换器 -->
            <div v-if="activeView === 'catalog'" class="tx-seg-track">
              <button
                type="button"
                class="tx-seg-item !px-2 !py-1"
                :class="{ 'is-active': viewMode === 'grid' }"
                title="卡片网格视图 (G)"
                @click="setViewMode('grid')"
              >
                <Icon icon="lucide:layout-grid" class="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                class="tx-seg-item !px-2 !py-1"
                :class="{ 'is-active': viewMode === 'list' }"
                title="高密度列表视图 (L)"
                @click="setViewMode('list')"
              >
                <Icon icon="lucide:list" class="w-3.5 h-3.5" />
              </button>
            </div>

            <!-- 字号快捷调节条（默认收起，可在外观与主题偏好设置中开启） -->
            <DisplayPrefsControl v-if="displayPrefs.showTopbarFontControl" @open-settings="settingsDrawerVisible = true" />

            <!-- 移动端 App 下载快捷按钮 -->
            <button
              type="button"
              data-testid="topbar-mobile-app-download"
              class="tx-btn-ghost !px-2.5 !py-1.5"
              title="下载 TeraX Android 手机 App"
              @click="mobileDownloadVisible = true"
            >
              <Icon icon="lucide:smartphone" class="w-4 h-4" :style="{ color: 'var(--tx-accent)' }" />
              <span class="hidden md:inline text-xs">手机 App</span>
            </button>

            <!-- 主题偏好抽屉按钮（显示当前主题色点） -->
            <button
              type="button"
              data-testid="open-settings-drawer"
              class="tx-btn-ghost !px-2.5 !py-1.5"
              :title="`外观与 17 套主题设置（当前：${currentPresetMeta.name}）`"
              @click="settingsDrawerVisible = true"
            >
              <span class="w-2.5 h-2.5 rounded-full shrink-0" :style="{ background: 'var(--tx-accent)' }" />
              <span class="hidden lg:inline text-xs">{{ currentPresetMeta.name }}</span>
              <Icon icon="lucide:palette" class="w-4 h-4" :style="{ color: 'var(--tx-accent)' }" />
            </button>

            <!-- 明暗切换 -->
            <button
              type="button"
              class="tx-btn-ghost !px-2 !py-1.5"
              :title="effectiveTheme === 'dark' ? '切换到护眼日间模式 (T)' : '切换到深邃夜间模式 (T)'"
              @click="toggleTheme"
            >
              <Icon :icon="effectiveTheme === 'dark' ? 'lucide:sun' : 'lucide:moon'" class="w-4 h-4" />
            </button>

            <!-- 对比台快捷入口 -->
            <button type="button" class="tx-btn-primary hidden sm:inline-flex" @click="setView('compare')">
              <Icon icon="lucide:git-compare-arrows" class="w-3.5 h-3.5" />
              <span>对比台</span>
              <span
                class="px-1.5 py-0 rounded-full text-[11px] tx-mono"
                style="background: color-mix(in srgb, var(--tx-accent-text) 16%, transparent);"
              >{{ compareSlugs.length }}</span>
            </button>
          </div>
        </header>

        <!-- 主画布容器：列表/天梯/对比/验卡视图锁定视口高度，仅内部表格或画布滚动，彻底杜绝整页滚动 -->
        <main
          class="flex-1 min-h-0 px-2.5 md:px-3.5 py-2 select-text"
          :class="isLockedViewportView ? 'tx-flex-fill-host flex flex-col overflow-hidden' : 'overflow-y-auto'"
        >
          <div
            class="tx-content-container"
            :class="isLockedViewportView ? 'flex-1 min-h-0 flex flex-col gap-1.5 overflow-hidden' : 'space-y-2'"
          >
            <!-- ==================== 1. 硬件图谱 & 魔改库 ==================== -->
            <template v-if="activeView === 'catalog'">
              <!-- 极简高密筛选栏 + 右侧内联紧凑分页（固定在顶部不随表格滚动） -->
              <CatalogFilterBar
                class="shrink-0"
                :category="catFilter"
                :category-label="currentCategoryLabel"
                :mod-filter="modFilter"
                :categories="categories"
                :stats="stats"
                :facets="catalogFacets"
                :filters="catalogFilters"
                :total="catalogTotal"
                :loading="catalogLoading"
                :view-mode="viewMode"
                :table-mode="tableMode"
                :content-width="displayPrefs.contentWidth"
                :table-columns="catalogTableColumns"
                :visible-columns="catalogVisibleColumns"
                :show-category-pills="railCollapsed"
                @update:filters="onFiltersUpdate"
                @update:view-mode="setViewMode"
                @update:table-mode="setTableMode"
                @update:visible-columns="catalogVisibleColumns = $event"
                @search="onFilterSearch"
                @reset="resetCatalogFilters"
                @refresh="refreshCatalog"
                @select-category="selectCategoryPill"
                @toggle-mod-only="toggleModOnlyPill"
                @toggle-full-width="toggleContentFullWidth"
              >
                <template #trailing>
                  <div class="flex flex-wrap items-center gap-1.5" data-testid="catalog-pagination-bar">
                    <el-select
                      :model-value="pageSize"
                      size="small"
                      class="tx-filter-w-pagesize"
                      data-testid="catalog-page-size"
                      @change="onPageSizeChange"
                    >
                      <el-option label="24/页" :value="24" />
                      <el-option label="48/页" :value="48" />
                      <el-option label="96/页" :value="96" />
                      <el-option label="200/页" :value="200" />
                      <el-option label="500/页" :value="500" />
                    </el-select>

                    <div class="flex items-center gap-0.5">
                      <button
                        type="button"
                        class="tx-btn-ghost !px-1.5 !py-[3px] !text-[11.5px] disabled:opacity-40 disabled:cursor-not-allowed"
                        :disabled="currentPage <= 1 || catalogLoading"
                        data-testid="catalog-page-prev"
                        title="上一页"
                        @click="goToPage(currentPage - 1)"
                      >
                        <Icon icon="lucide:chevron-left" class="w-3.5 h-3.5" />
                      </button>

                      <template v-if="totalPages > 1">
                        <template v-for="(p, idx) in visiblePageNumbers" :key="`${p}_${idx}`">
                          <span
                            v-if="p === '...'"
                            class="px-0.5 text-[11px] tx-mono select-none"
                            style="color: var(--tx-text-muted)"
                          >
                            …
                          </span>
                          <button
                            v-else
                            type="button"
                            class="min-w-[1.8em] py-[2px] px-1.5 rounded-md text-[11.5px] font-semibold tx-mono border cursor-pointer transition"
                            :style="p === currentPage ? activePillStyle : idlePillStyle"
                            :disabled="catalogLoading"
                            @click="goToPage(p)"
                          >
                            {{ p }}
                          </button>
                        </template>
                      </template>

                      <button
                        type="button"
                        class="tx-btn-ghost !px-1.5 !py-[3px] !text-[11.5px] disabled:opacity-40 disabled:cursor-not-allowed"
                        :disabled="currentPage >= totalPages || catalogLoading"
                        data-testid="catalog-page-next"
                        title="下一页"
                        @click="goToPage(currentPage + 1)"
                      >
                        <Icon icon="lucide:chevron-right" class="w-3.5 h-3.5" />
                      </button>
                    </div>

                    <span
                      class="hidden xl:inline text-[11px] tx-tabular tx-mono whitespace-nowrap"
                      style="color: var(--tx-text-muted)"
                    >
                      <template v-if="catalogTotal > 0">
                        {{ pageRangeStart.toLocaleString('en-US') }}~{{ pageRangeEnd.toLocaleString('en-US') }} / {{ catalogTotal.toLocaleString('en-US') }}
                      </template>
                      <template v-else>0 款</template>
                    </span>
                  </div>
                </template>
              </CatalogFilterBar>

              <!-- 高密度虚拟表格视图（默认「精简一览」，一键可切「完整参数」，仅表格内部滚动） -->
              <CatalogDataTable
                v-if="viewMode === 'list'"
                ref="catalogTableRef"
                :category="catFilter"
                :simple-mode="tableMode === 'simple'"
                :columns="activeCatalogColumns"
                :visible-keys="tableMode === 'simple' ? null : catalogVisibleColumns"
                :rows="catalogItems"
                :loading="catalogLoading"
                :sort-by="catalogFilters.sortBy"
                :compare-slugs="compareSlugs"
                :category-label-of="categoryLabelOf"
                :category-icon="categoryIcon"
                :brand-accent-color="brandAccentColor"
                @open-detail="openDetail"
                @toggle-compare="toggleCompare"
                @send-ai="sendToAILab"
                @change-sort="onTableSortChange"
              />

              <!-- 全宽自适应卡片网格视图（独立内部滚动区域，顶部筛选与分页始终固定不滚走） -->
              <div v-else ref="catalogGridScrollRef" class="flex-1 min-h-0 overflow-y-auto pr-0.5">
                <div v-if="catalogItems.length" class="tx-hw-grid pb-2">
                  <article
                    v-for="item in catalogItems"
                    :key="item.slug"
                    class="tx-card tx-card-interactive overflow-hidden flex flex-col cursor-pointer group"
                    @click="openDetail(item)"
                  >
                  <!-- 16:9 Studio WebP 图区 -->
                  <div
                    class="relative overflow-hidden border-b"
                    style="background: var(--tx-media-bg); border-color: var(--tx-divider); aspect-ratio: 16 / 9;"
                  >
                    <img
                      v-if="item.imageUrl && !failedImages[item.slug]"
                      :src="item.imageUrl"
                      :alt="item.displayName"
                      loading="lazy"
                      class="w-full h-full object-contain p-2.5 transition-transform duration-300 group-hover:scale-[1.04]"
                      @error="failedImages[item.slug] = true"
                    />
                    <div
                      v-else
                      class="w-full h-full relative flex flex-col items-center justify-center px-4 pt-5 pb-3 text-center overflow-hidden"
                      :style="{
                        background: `radial-gradient(circle at 50% 42%, ${brandAccentColor(item)}30 0%, ${brandAccentColor(item)}0d 46%, transparent 75%), linear-gradient(145deg, rgba(255,255,255,0.03) 0%, rgba(15,23,42,0.45) 100%)`,
                      }"
                    >
                      <div
                        class="absolute inset-0 opacity-[0.14] pointer-events-none"
                        :style="{
                          backgroundImage: 'radial-gradient(rgba(226,232,240,0.45) 1px, transparent 1px)',
                          backgroundSize: '14px 14px',
                        }"
                      />
                      <div
                        class="relative z-10 flex items-center gap-2.5 px-3.5 py-2 rounded-xl border backdrop-blur-sm transition-transform duration-300 group-hover:scale-[1.03]"
                        :style="{
                          background: 'rgba(15, 23, 42, 0.62)',
                          borderColor: `${brandAccentColor(item)}55`,
                          boxShadow: `0 6px 20px -8px ${brandAccentColor(item)}70, inset 0 1px 0 rgba(255,255,255,0.08)`,
                        }"
                      >
                        <div
                          class="w-9 h-9 rounded-lg flex items-center justify-center shrink-0 border"
                          :style="{
                            background: `${brandAccentColor(item)}24`,
                            borderColor: `${brandAccentColor(item)}48`,
                            color: brandAccentColor(item),
                          }"
                        >
                          <Icon :icon="categoryIcon(item.category)" class="w-5 h-5" />
                        </div>
                        <div class="text-left min-w-0 max-w-[175px]">
                          <div class="text-[13px] font-extrabold tracking-wide text-slate-100 leading-tight truncate">
                            {{ item.brand || categoryLabelOf(item.category) }}
                          </div>
                          <div class="text-[10.5px] tx-mono text-slate-200/90 leading-tight mt-0.5 truncate">
                            {{ item.series || item.architecture || item.dieCode || categoryLabelOf(item.category) }}
                          </div>
                        </div>
                      </div>
                      <div
                        v-if="item.architecture && item.series && item.architecture !== item.series"
                        class="relative z-10 mt-1.5 text-[10px] tx-mono tracking-wider uppercase text-slate-300/90 truncate max-w-[85%]"
                      >
                        {{ item.architecture }}
                      </div>
                    </div>

                    <!-- 左上品类 + Die 徽章 -->
                    <div class="absolute top-2 left-2 flex items-center gap-1">
                      <span class="px-2 py-0.5 rounded-md text-[10.5px] font-semibold bg-slate-900/75 text-slate-100 backdrop-blur-sm">
                        {{ categoryLabelOf(item.category) }}
                      </span>
                      <span v-if="item.dieCode" class="px-1.5 py-0.5 rounded-md text-[10px] tx-mono bg-sky-500/25 text-sky-200 backdrop-blur-sm border border-sky-400/20">
                        {{ item.dieCode }}
                      </span>
                    </div>

                    <!-- 右上形态标签 -->
                    <div class="absolute top-2 right-2">
                      <span v-if="item.isModded" class="px-2 py-0.5 rounded-md text-[10.5px] font-bold bg-rose-500/90 text-white shadow-sm">
                        魔改
                      </span>
                      <span v-else-if="item.kind === 'variant'" class="px-2 py-0.5 rounded-md text-[10.5px] font-semibold bg-blue-600/85 text-white">
                        非公
                      </span>
                    </div>
                  </div>

                  <!-- 卡片正文 -->
                  <div class="p-3.5 flex-1 flex flex-col gap-2.5">
                    <div>
                      <div class="font-bold text-[14px] leading-snug line-clamp-1" style="color: var(--tx-text)">
                        {{ item.displayName }}
                      </div>
                      <div class="flex items-center gap-1.5 mt-1 min-w-0">
                        <BrandBadge :brand="item.brand" size="xs" />
                        <span class="text-[11px] tx-mono truncate" style="color: var(--tx-text-muted)">
                          {{ item.architecture || item.series || item.category }}
                        </span>
                      </div>
                    </div>

                    <!-- 三项语义着色数字 (天梯蓝 / 功耗橙 / 金额绿) -->
                    <div
                      class="grid grid-cols-3 gap-2 px-2.5 py-2 rounded-[10px] tx-tabular border"
                      style="background: var(--tx-surface-sub); border-color: var(--tx-divider);"
                    >
                      <div>
                        <div class="text-[10px]" style="color: var(--tx-text-muted)">天梯分</div>
                        <div class="text-[13px] font-bold tx-mono" style="color: var(--tx-accent)">{{ item.tierScore || '-' }}</div>
                      </div>
                      <div>
                        <div class="text-[10px]" style="color: var(--tx-text-muted)">
                          {{ item.category === 'psu' ? '额定功率' : item.category === 'cooler' ? '解热上限' : '功耗' }}
                        </div>
                        <div class="text-[13px] font-bold tx-mono inline-flex items-center gap-1" style="color: var(--tx-orange)">
                          <span>{{ cardPowerWatts(item) > 0 ? `${cardPowerWatts(item)}W` : '-' }}</span>
                          <span
                            v-if="cardPowerWatts(item) > 0 && item.category === 'cooler' && isSpecEstimated(item.specs, 'max_tdp_watts')"
                            class="text-[9px] px-1 rounded font-semibold"
                            style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                          >≈估算</span>
                        </div>
                      </div>
                      <div class="text-right">
                        <div class="text-[10px]" style="color: var(--tx-text-muted)">参考市价</div>
                        <div class="text-[13px] font-bold tx-mono inline-flex items-center justify-end gap-1" style="color: var(--tx-success)">
                          <span>{{ item.refStreetCny > 0 ? `¥${item.refStreetCny.toLocaleString()}` : '-' }}</span>
                          <span
                            v-if="item.refStreetCny > 0 && isStreetPriceEstimated(item)"
                            class="text-[9px] px-1 rounded font-semibold"
                            style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                          >≈估算</span>
                        </div>
                      </div>
                    </div>

                    <!-- 多维结构化规格清单（全参数密度，不再截断为 3 个胶囊） -->
                    <div class="grid grid-cols-2 gap-x-2.5 gap-y-1 text-[11px] tx-mono">
                      <div
                        v-for="kv in buildCardSpecRows(item, 6)"
                        :key="kv.key"
                        class="flex items-baseline gap-1 min-w-0"
                        :title="`${kv.fullLabel}: ${kv.value}`"
                      >
                        <span class="shrink-0 text-[10px]" style="color: var(--tx-text-muted)">{{ kv.label }}</span>
                        <span class="truncate font-semibold" :style="{ color: kv.color }">{{ kv.value }}</span>
                        <span
                          v-if="kv.isEstimated"
                          class="shrink-0 text-[9px] px-1 rounded font-semibold"
                          style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                          title="结构规律估算值"
                        >≈估算</span>
                      </div>
                    </div>

                    <!-- 标签 + 底部快捷动作 -->
                    <div class="mt-auto pt-2 border-t flex items-center justify-between gap-2" style="border-color: var(--tx-divider);">
                      <div class="flex flex-wrap gap-1 min-w-0">
                        <span v-for="t in (item.tags || []).slice(0, 2)" :key="t" class="tx-pill tx-pill-neutral !text-[10.5px] !py-0">
                          {{ t }}
                        </span>
                      </div>
                      <button
                        type="button"
                        class="shrink-0 px-2.5 py-1 rounded-lg text-[11.5px] font-semibold border cursor-pointer transition"
                        :style="isCompared(item.slug) ? activePillStyle : idlePillStyle"
                        @click.stop="toggleCompare(item)"
                      >
                        {{ isCompared(item.slug) ? '已选对比' : '+ 对比' }}
                      </button>
                    </div>
                  </div>
                  </article>
                </div>

                <div v-else-if="!catalogLoading" class="tx-card p-10 text-center text-sm" style="color: var(--tx-text-muted)">
                  未找到匹配的硬件档案，试试清空筛选条件或更换关键词。
                </div>
              </div>
            </template>

            <!-- ==================== 2. 多列品牌/平台天梯图 ==================== -->
            <template v-else-if="activeView === 'leaderboard'">
              <TierLadderBoard
                :rank-cat="rankCat"
                :rank-metric="rankMetric"
                :metric-options="rankMetricOptions"
                :rank-list="rankList"
                :compare-slugs="compareSlugs"
                @update:rank-cat="onRankCategoryChange"
                @update:rank-metric="onRankMetricChange"
                @select-item="openDetail"
                @toggle-compare="toggleCompare"
              />
            </template>

            <!-- ==================== 3. 横向对比台（全量虚拟参数矩阵表 + 内部滚动） ==================== -->
            <template v-else-if="activeView === 'compare'">
              <div class="shrink-0 flex flex-wrap items-end justify-between gap-3">
                <div>
                  <h1 class="m-0 text-lg font-bold">硬件横向参数对比台</h1>
                  <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
                    已选 {{ compareItemsList.length }} 款硬件（建议 2~4 款同品类硬件横向 PK）；共展开 {{ compareMatrixRows.length }} 项对齐工程参数。
                  </p>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                  <label
                    v-if="compareItemsList.length > 1"
                    class="flex items-center gap-1.5 px-2.5 py-1 rounded-lg border text-xs cursor-pointer"
                    style="background: var(--tx-card); border-color: var(--tx-border); color: var(--tx-text-secondary);"
                  >
                    <el-switch v-model="compareDiffOnly" size="small" />
                    <span>仅看差异项</span>
                  </label>
                  <el-select
                    v-model="compareAddSlug"
                    filterable
                    placeholder="添加一款硬件到对比台..."
                    class="!w-[280px]"
                    @change="addCompareSlug"
                  >
                    <el-option v-for="i in allItems" :key="i.slug" :label="i.displayName" :value="i.slug" />
                  </el-select>
                  <button type="button" class="tx-btn-ghost" @click="compareSlugs = []">清空</button>
                </div>
              </div>

              <div v-if="compareItemsList.length" class="tx-card flex-1 min-h-0 flex flex-col overflow-hidden" data-testid="compare-virtual-table">
                <DataTable
                  ref="compareTableRef"
                  compact
                  :columns="compareTableColumns"
                  :rows="compareMatrixRows"
                  row-key="key"
                  fill-height
                  :estimate-size="42"
                  empty-text="所选硬件当前无差异参数"
                >
                  <template
                    v-for="item in compareItemsList"
                    :key="`hdr_${item.slug}`"
                    #[`header-item_${item.slug}`]
                  >
                    <div class="flex items-center gap-2 min-w-[180px] py-0.5 text-left">
                      <div
                        class="w-[56px] h-[42px] rounded-md overflow-hidden border shrink-0 flex items-center justify-center cursor-pointer"
                        style="background: var(--tx-media-bg); border-color: var(--tx-border);"
                        @click="openDetail(item)"
                      >
                        <img v-if="item.imageUrl" :src="item.imageUrl" :alt="item.displayName" decoding="async" class="w-full h-full object-contain p-0.5" />
                        <Icon v-else :icon="categoryIcon(item.category)" class="w-5 h-5" :style="{ color: brandAccentColor(item) }" />
                      </div>
                      <div class="min-w-0 flex-1 cursor-pointer" @click="openDetail(item)">
                        <div class="font-bold text-xs truncate max-w-[165px]" style="color: var(--tx-text)" :title="item.displayName">
                          {{ item.displayName }}
                        </div>
                        <div class="flex items-center gap-1 text-[10.5px] tx-mono font-normal mt-0.5 min-w-0" style="color: var(--tx-text-muted)">
                          <BrandBadge :brand="item.brand" variant="plain" size="xs" />
                          <span class="truncate">· {{ item.dieCode || categoryLabelOf(item.category) }}</span>
                        </div>
                      </div>
                      <button
                        type="button"
                        class="w-5 h-5 rounded-full border-0 cursor-pointer flex items-center justify-center shrink-0"
                        style="background: var(--tx-input); color: var(--tx-text-muted);"
                        title="移出对比"
                        @click.stop="toggleCompare(item)"
                      >
                        <Icon icon="lucide:x" class="w-3 h-3" />
                      </button>
                    </div>
                  </template>

                  <template #cell-group="{ row }">
                    <span class="text-[11px] font-semibold whitespace-nowrap" :style="{ color: row.groupColor }">
                      {{ row.groupLabel }}
                    </span>
                  </template>

                  <template #cell-label="{ row }">
                    <div class="flex items-center gap-1.5 whitespace-nowrap">
                      <span class="font-medium text-xs">{{ row.label }}</span>
                      <span v-if="row.hasDiff" class="w-1.5 h-1.5 rounded-full shrink-0" style="background: var(--tx-warning);" title="存在差异" />
                    </div>
                  </template>

                  <template
                    v-for="item in compareItemsList"
                    :key="`cell_${item.slug}`"
                    #[`cell-item_${item.slug}`]="{ row }"
                  >
                    <span
                      class="tx-mono text-xs font-semibold inline-flex items-center gap-1"
                      :style="{ color: row.cells[item.slug]?.color || 'var(--tx-text)' }"
                    >
                      <span>{{ row.cells[item.slug]?.text ?? '--' }}</span>
                      <span
                        v-if="row.cells[item.slug]?.isEstimated"
                        class="text-[9px] px-1 rounded font-semibold"
                        style="background: var(--tx-warning-soft); color: var(--tx-warning)"
                        title="结构规律估算值，装机请以实测规格核实"
                      >≈估算</span>
                    </span>
                  </template>
                </DataTable>
              </div>
              <div v-else class="tx-card p-10 text-center text-sm" style="color: var(--tx-text-muted)">
                还没有加入对比的硬件，请从上方下拉框添加或在硬件图谱点击「+ 对比」。
              </div>
            </template>

            <!-- ==================== 4. AI 算力实验室 ==================== -->
            <template v-else-if="activeView === 'ai_lab'">
              <div>
                <h1 class="m-0 text-lg font-bold">AI 算力实验室 (多卡 LLM & 生图/生视频)</h1>
                <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
                  基于真实显存带宽、权重与 KV Cache 占用、多卡张量并行通信损耗与 FP8/FP4 原生加速实时推演。
                </p>
              </div>
              <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
                <div class="tx-card p-4 space-y-3">
                  <div class="font-semibold text-sm flex items-center gap-2">
                    <Icon icon="lucide:cpu" class="w-4 h-4" style="color: var(--tx-accent)" />
                    <span>多卡 / 统一内存 LLM 推理配置</span>
                  </div>
                  <div class="grid grid-cols-3 gap-2">
                    <el-select v-model="llmForm.deviceSlug" filterable class="col-span-2" placeholder="选择显卡或 Mac Studio">
                      <el-option v-for="d in computeDevices" :key="d.slug" :label="`${d.displayName} (${d.specs?.vram_gb || 0}G)`" :value="d.slug" />
                    </el-select>
                    <el-input-number v-model="llmForm.count" :min="1" :max="8" />
                  </div>
                  <el-select v-model="llmForm.modelSlug" class="w-full" placeholder="选择开源模型">
                    <el-option v-for="m in llmModels" :key="m.slug" :label="`${m.name} (${m.paramsBillions}B)`" :value="m.slug" />
                  </el-select>
                  <div class="grid grid-cols-2 gap-2">
                    <el-select v-model="llmForm.quant">
                      <el-option label="Q4_K_M (最主流)" value="q4_k_m" />
                      <el-option label="Q6_K" value="q6_k" />
                      <el-option label="FP8 / Q8_0" value="fp8" />
                      <el-option label="FP16 / BF16" value="fp16" />
                      <el-option label="NVFP4 (Blackwell)" value="fp4" />
                    </el-select>
                    <el-select v-model="llmForm.contextLen">
                      <el-option label="8K 上下文" :value="8192" />
                      <el-option label="16K 上下文" :value="16384" />
                      <el-option label="32K 上下文" :value="32768" />
                      <el-option label="64K 上下文" :value="65536" />
                    </el-select>
                  </div>
                  <button type="button" class="tx-btn-primary w-full !py-2" @click="runLLMEstimate">开始实时测算</button>
                </div>

                <div v-if="llmResult" class="tx-card p-4 space-y-3">
                  <div class="flex items-center justify-between">
                    <span class="font-bold text-sm">{{ llmResult.modelName }}</span>
                    <span
                      class="tx-pill"
                      :class="llmResult.fitStatus === 'ok' ? 'tx-pill-success' : llmResult.fitStatus === 'tight' ? 'tx-pill-warning' : 'tx-pill-danger'"
                    >
                      {{ llmResult.fitStatus }}
                    </span>
                  </div>
                  <div class="grid grid-cols-3 gap-2.5 text-center tx-tabular">
                    <div class="p-3 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div class="text-[11px]" style="color: var(--tx-text-muted)">所需 / 总显存</div>
                      <div class="text-base tx-mono font-bold mt-1" style="color: var(--tx-cyan)">{{ llmResult.requiredVramGb }} / {{ llmResult.totalVramGb }}G</div>
                    </div>
                    <div class="p-3 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div class="text-[11px]" style="color: var(--tx-text-muted)">预估生成速度</div>
                      <div class="text-base tx-mono font-bold mt-1" style="color: var(--tx-success)">{{ llmResult.estTokPerSecLow }}~{{ llmResult.estTokPerSecHigh }} t/s</div>
                    </div>
                    <div class="p-3 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div class="text-[11px]" style="color: var(--tx-text-muted)">满载功耗 / 电费</div>
                      <div class="text-base tx-mono font-bold mt-1" style="color: var(--tx-warning)">{{ llmResult.totalTdpWatts }}W · ¥{{ llmResult.elecCostPerHourCny }}/h</div>
                    </div>
                  </div>
                  <ul class="m-0 pl-4 space-y-1 text-xs leading-relaxed" style="color: var(--tx-text-secondary)">
                    <li v-for="(a, i) in llmResult.advice" :key="i">{{ a }}</li>
                  </ul>
                </div>
              </div>
            </template>

            <!-- ==================== 5. 游戏帧率推演 ==================== -->
            <template v-else-if="activeView === 'gaming'">
              <div>
                <h1 class="m-0 text-lg font-bold">游戏帧率与 CPU/GPU 瓶颈推演</h1>
                <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
                  自动识别 PC 与手机游戏平台：PC 端支持显存爆仓检查、CPU 瓶颈与 DLSS/FSR 帧生成；移动端支持 3W / 5W / 8W 稳态能效墙推演。
                </p>
              </div>
              <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
                <div class="tx-card p-4 space-y-3">
                  <el-select v-model="gameForm.gameSlug" class="w-full" placeholder="选择游戏基准" @change="onGameChanged">
                    <el-option
                      v-for="g in gameList"
                      :key="g.slug"
                      :label="`${g.name} · ${g.platform === 'mobile' ? '手机端' : 'PC端'}`"
                      :value="g.slug"
                    />
                  </el-select>

                  <!-- 手机游戏：选择 Mobile SoC + 功耗档 -->
                  <template v-if="isSelectedGameMobile">
                    <el-select v-model="gameForm.mobileSocSlug" filterable class="w-full" placeholder="选择手机 / 掌机 SoC">
                      <el-option v-for="s in byCat('mobile_soc')" :key="s.slug" :label="s.displayName" :value="s.slug" />
                    </el-select>
                    <el-select v-model="gameForm.powerMode" class="w-full">
                      <el-option label="3W 省电低温档" value="3w" />
                      <el-option label="5W 常规稳态档 (推荐)" value="5w" />
                      <el-option label="8W 散热背夹满血档" value="8w" />
                    </el-select>
                  </template>

                  <!-- PC 游戏：选择 GPU + CPU + 分辨率 + 超分/帧生成 -->
                  <template v-else>
                    <el-select v-model="gameForm.gpuSlug" filterable class="w-full" placeholder="选择桌面显卡">
                      <el-option v-for="d in byCat('gpu')" :key="d.slug" :label="d.displayName" :value="d.slug" />
                    </el-select>
                    <el-select v-model="gameForm.cpuSlug" filterable clearable class="w-full" placeholder="选择搭配 CPU">
                      <el-option v-for="c in byCat('cpu')" :key="c.slug" :label="c.displayName" :value="c.slug" />
                    </el-select>
                    <div class="grid grid-cols-2 gap-2">
                      <el-select v-model="gameForm.resolution">
                        <el-option label="1080P (FHD)" value="1080p" />
                        <el-option label="2K (1440P)" value="1440p" />
                        <el-option label="4K (2160P)" value="2160p" />
                      </el-select>
                      <el-select v-model="gameForm.upscale">
                        <el-option label="原生分辨率" value="off" />
                        <el-option label="DLSS 质量档" value="dlss_q" />
                        <el-option label="DLSS 平衡档" value="dlss_b" />
                        <el-option label="FSR 质量档" value="fsr_q" />
                      </el-select>
                    </div>
                    <label class="flex items-center gap-2 text-xs cursor-pointer" style="color: var(--tx-text-secondary)">
                      <el-switch v-model="gameForm.frameGen" size="small" />
                      <span>开启帧生成 (DLSS FG / FSR FG)</span>
                    </label>
                  </template>

                  <button type="button" class="tx-btn-primary w-full !py-2" @click="runGamingEstimate">开始帧率推演</button>
                </div>

                <div v-if="gamingResult" class="tx-card p-4 space-y-3">
                  <div class="flex items-center justify-between">
                    <span class="font-bold text-sm">{{ gamingResult.gameName }} · {{ gamingResult.resolution }}</span>
                    <span
                      class="tx-pill"
                      :class="gamingResult.vramOverflow ? 'tx-pill-danger' : gamingResult.bottleneck === 'balanced' ? 'tx-pill-success' : 'tx-pill-accent'"
                    >
                      {{ gamingResult.bottleneck }}
                    </span>
                  </div>
                  <div class="grid grid-cols-3 gap-2.5 text-center tx-tabular">
                    <div class="p-3 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div class="text-[11px]" style="color: var(--tx-text-muted)">预估平均帧</div>
                      <div class="text-lg tx-mono font-extrabold mt-1" style="color: var(--tx-success)">{{ gamingResult.estAvgFps }} FPS</div>
                    </div>
                    <div class="p-3 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div class="text-[11px]" style="color: var(--tx-text-muted)">1% Low 帧</div>
                      <div class="text-lg tx-mono font-extrabold mt-1" style="color: var(--tx-cyan)">{{ gamingResult.est1PctLowFps }} FPS</div>
                    </div>
                    <div class="p-3 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div class="text-[11px]" style="color: var(--tx-text-muted)">显存 / 平台</div>
                      <div class="text-sm tx-mono font-bold mt-2" style="color: var(--tx-warning)">
                        {{ gamingResult.requiredVramGb ? `${gamingResult.requiredVramGb}/${gamingResult.availableVramGb}G` : gamingResult.platform }}
                      </div>
                    </div>
                  </div>
                  <div v-if="gamingResult.bottleneckDetail" class="text-xs px-3 py-2 rounded-lg border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider); color: var(--tx-text-secondary);">
                    {{ gamingResult.bottleneckDetail }}
                  </div>
                  <ul v-if="gamingResult.advice?.length" class="m-0 pl-4 space-y-1 text-xs" style="color: var(--tx-text-secondary)">
                    <li v-for="(n, i) in gamingResult.advice" :key="i">{{ n }}</li>
                  </ul>
                </div>
              </div>
            </template>

            <!-- ==================== 6. 视频编解码矩阵 ==================== -->
            <template v-else-if="activeView === 'video_lab'">
              <div>
                <h1 class="m-0 text-lg font-bold">剪辑 / 压制硬件编解码矩阵</h1>
                <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
                  联合检查独立显卡与带核显 CPU 对 H.265 10-bit 4:2:2、AV1 硬件编码、多路 NVENC/QuickSync 的协同支持。
                </p>
              </div>
              <div class="tx-card p-4 space-y-3">
                <div class="flex flex-wrap gap-2">
                  <el-select v-model="videoForm.gpuSlug" filterable clearable class="!w-[280px]" placeholder="选择显卡或整机设备" @change="runVideoCodecCheck">
                    <el-option v-for="d in computeDevices" :key="d.slug" :label="d.displayName" :value="d.slug" />
                  </el-select>
                  <el-select v-model="videoForm.cpuSlug" filterable clearable class="!w-[260px]" placeholder="搭配 CPU（可选，查 QuickSync）" @change="runVideoCodecCheck">
                    <el-option v-for="c in byCat('cpu')" :key="c.slug" :label="c.displayName" :value="c.slug" />
                  </el-select>
                  <button type="button" class="tx-btn-primary" @click="runVideoCodecCheck">查询编解码能力</button>
                </div>
                <ul v-if="videoResult?.workflowAdvice?.length" class="m-0 pl-4 space-y-1 text-xs" style="color: var(--tx-text-secondary)">
                  <li v-for="(n, idx) in videoResult.workflowAdvice" :key="idx">{{ n }}</li>
                </ul>
                <div v-if="videoResult?.matrix?.length" class="rounded-xl border overflow-hidden" style="border-color: var(--tx-border);">
                  <DataTable
                    compact
                    fixed-layout
                    :columns="videoCodecColumns"
                    :rows="videoResult.matrix"
                    row-key="codec"
                    fill-height
                    :min-height="260"
                    :estimate-size="44"
                  >
                    <template #cell-codec="{ row }">
                      <span class="font-bold text-xs tx-mono break-words">{{ row.codec }}</span>
                    </template>
                    <template #cell-decodeHw="{ row }">
                      <span class="tx-pill" :class="row.decodeHw ? 'tx-pill-success' : 'tx-pill-danger'">
                        {{ row.decodeHw ? '硬解支持' : '软解' }}
                      </span>
                    </template>
                    <template #cell-encodeHw="{ row }">
                      <span class="tx-pill" :class="row.encodeHw ? 'tx-pill-accent' : 'tx-pill-neutral'">
                        {{ row.encodeHw ? '硬编支持' : '无硬编' }}
                      </span>
                    </template>
                    <template #cell-provider="{ row }">
                      <span class="text-xs font-medium">{{ row.provider || '--' }}</span>
                    </template>
                    <template #cell-notes="{ row }">
                      <span class="text-xs" style="color: var(--tx-text-muted)">{{ row.notes || '--' }}</span>
                    </template>
                  </DataTable>
                </div>
              </div>
            </template>

            <!-- ==================== 7. 装机兼容 / 电源防烧 ==================== -->
            <template v-else-if="activeView === 'pc_builder'">
              <div>
                <h1 class="m-0 text-lg font-bold">装机物理尺寸 / PCIe 拆分 / ATX 3.1 电源防烧校验</h1>
                <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
                  自动校验主板与 CPU 平台接口、内存代际、显卡长度与机箱限长、多卡 PCIe 通道拆分及瞬时峰值防掉电。
                </p>
              </div>
              <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
                <div class="tx-card p-4 space-y-3">
                  <el-select v-model="buildSlugs.cpu" placeholder="选择 CPU" clearable class="w-full">
                    <el-option v-for="i in byCat('cpu')" :key="i.slug" :label="`${i.displayName} (${i.specs?.socket})`" :value="i.slug" />
                  </el-select>
                  <el-select v-model="buildSlugs.mobo" placeholder="选择主板" clearable class="w-full">
                    <el-option v-for="i in byCat('motherboard')" :key="i.slug" :label="`${i.displayName} (${i.specs?.socket}/${i.specs?.pcie_bifurcation})`" :value="i.slug" />
                  </el-select>
                  <div class="grid grid-cols-3 gap-2">
                    <el-select v-model="buildSlugs.gpu" placeholder="选择显卡" clearable class="col-span-2">
                      <el-option v-for="i in byCat('gpu')" :key="i.slug" :label="i.displayName" :value="i.slug" />
                    </el-select>
                    <el-input-number v-model="buildSlugs.gpuCount" :min="1" :max="4" />
                  </div>
                  <el-select v-model="buildSlugs.ram" placeholder="选择内存" clearable class="w-full">
                    <el-option v-for="i in byCat('ram')" :key="i.slug" :label="i.displayName" :value="i.slug" />
                  </el-select>
                  <el-select v-model="buildSlugs.psu" placeholder="选择电源 PSU" clearable class="w-full">
                    <el-option v-for="i in byCat('psu')" :key="i.slug" :label="`${i.displayName} (${i.specs?.rated_watts}W)`" :value="i.slug" />
                  </el-select>
                  <el-select v-model="buildSlugs.pcCase" placeholder="选择机箱" clearable class="w-full">
                    <el-option v-for="i in byCat('pc_case')" :key="i.slug" :label="i.displayName" :value="i.slug" />
                  </el-select>
                  <button type="button" class="tx-btn-primary w-full !py-2" @click="runBuildCheck">执行全链路兼容与防烧校验</button>
                </div>

                <div v-if="buildCheck" class="tx-card p-4 space-y-3">
                  <div class="flex items-center justify-between">
                    <span class="font-bold text-sm">校验结论</span>
                    <span
                      class="tx-pill"
                      :class="buildCheck.status === 'ok' ? 'tx-pill-success' : buildCheck.status === 'warn' ? 'tx-pill-warning' : 'tx-pill-danger'"
                    >
                      {{ buildCheck.status.toUpperCase() }}
                    </span>
                  </div>
                  <div class="grid grid-cols-3 gap-2.5 text-center tx-tabular text-xs">
                    <div class="p-2.5 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div style="color: var(--tx-text-muted)">持续功耗</div>
                      <div class="text-base tx-mono font-bold mt-0.5" style="color: var(--tx-cyan)">{{ buildCheck.continuousWatts }}W</div>
                    </div>
                    <div class="p-2.5 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div style="color: var(--tx-text-muted)">瞬时峰值</div>
                      <div class="text-base tx-mono font-bold mt-0.5" style="color: var(--tx-warning)">{{ buildCheck.transientPeakWatts }}W</div>
                    </div>
                    <div class="p-2.5 rounded-xl border" style="background: var(--tx-surface-sub); border-color: var(--tx-divider);">
                      <div style="color: var(--tx-text-muted)">参考总价</div>
                      <div class="text-base tx-mono font-bold mt-0.5" style="color: var(--tx-success)">¥{{ buildCheck.totalPriceCny?.toLocaleString() }}</div>
                    </div>
                  </div>
                  <div class="rounded-xl border overflow-hidden" style="border-color: var(--tx-border);">
                    <DataTable
                      compact
                      fixed-layout
                      :columns="buildIssueColumns"
                      :rows="buildCheck.issues || []"
                      :row-key="(iss, idx) => `${iss.rule || 'rule'}_${idx}`"
                      fill-height
                      :min-height="260"
                      :estimate-size="44"
                      empty-text="暂无兼容与供电诊断项"
                    >
                      <template #cell-severity="{ row }">
                        <span
                          class="tx-pill tx-mono"
                          :class="row.severity === 'error' ? 'tx-pill-danger' : row.severity === 'warn' ? 'tx-pill-warning' : 'tx-pill-success'"
                        >
                          {{ (row.severity || 'ok').toUpperCase() }}
                        </span>
                      </template>
                      <template #cell-rule="{ row }">
                        <span class="tx-mono text-xs font-semibold whitespace-nowrap">{{ formatBuildRuleLabel(row.rule) }}</span>
                      </template>
                      <template #cell-message="{ row }">
                        <span class="text-xs leading-relaxed">{{ row.message }}</span>
                      </template>
                    </DataTable>
                  </div>
                </div>
              </div>
            </template>

            <!-- ==================== 8. SN 验卡与矿潮识别 ==================== -->
            <template v-else-if="activeView === 'verify'">
              <div class="shrink-0">
                <h1 class="m-0 text-lg font-bold">闲鱼验卡 SN 出厂日期与矿潮期风险解码器</h1>
                <p class="m-0 mt-1 text-xs" style="color: var(--tx-text-muted)">
                  支持华硕、微星、七彩虹、技嘉等主流 AIC 显卡 SN 编码规则解析、出厂月份推算、个人送保判断与矿潮期预警。
                </p>
              </div>
              <div class="tx-card shrink-0 p-4 space-y-3">
                <div class="flex flex-wrap gap-2">
                  <el-select v-model="snBrand" placeholder="选择品牌 (可自动匹配)" clearable class="!w-[200px]">
                    <el-option v-for="r in snRules" :key="r.brand + r.ruleName" :label="`${r.brand} (${r.ruleName})`" :value="r.brand" />
                  </el-select>
                  <el-input v-model="snInput" placeholder="输入显卡 SN，如 M5YVCM012345678 / 602-V510-01SB2406001234" class="!w-[420px]" @keyup.enter="runSNDecode" />
                  <button type="button" class="tx-btn-primary" @click="runSNDecode">立即解码验卡</button>
                </div>
                <div
                  v-if="snResult"
                  class="p-3.5 rounded-xl border text-xs space-y-1.5"
                  style="background: var(--tx-surface-sub); border-color: var(--tx-border);"
                >
                  <div class="flex items-center gap-2">
                    <span class="font-bold text-sm">{{ snResult.matched ? `${snResult.brand} · 出厂 ${snResult.manufactureLabel}` : '未匹配到已知规则' }}</span>
                    <span v-if="snResult.matched" class="tx-pill" :class="snResult.miningEraRisk === 'high' ? 'tx-pill-danger' : 'tx-pill-success'">
                      矿潮风险: {{ snResult.miningEraRisk }}
                    </span>
                  </div>
                  <div style="color: var(--tx-text-secondary)">{{ snResult.miningEraSummary }}</div>
                  <div v-if="snResult.estWarrantyUntil" class="font-semibold" style="color: var(--tx-success)">
                    估算质保至：{{ snResult.estWarrantyUntil }}（{{ snResult.personalRma ? '支持个人送保' : '需核验购买凭证' }}）
                  </div>
                </div>
              </div>

              <!-- 已收录大厂 SN 规则参考表（占满剩余高度 + 表格内部滚动） -->
              <div v-if="snRules.length" class="tx-card flex-1 min-h-0 flex flex-col overflow-hidden">
                <div
                  class="shrink-0 px-4 py-2 border-b flex items-center justify-between gap-2 text-xs"
                  style="background: var(--tx-surface-sub); border-color: var(--tx-divider);"
                >
                  <span class="font-bold">已收录大厂显卡 SN 编码规则与质保参考表</span>
                  <span class="tx-mono" style="color: var(--tx-text-muted)">点击任意行自动填入示例 SN 试测 · 共 {{ snRules.length }} 条</span>
                </div>
                <DataTable
                  compact
                  fixed-layout
                  row-clickable
                  :columns="snRuleColumns"
                  :rows="snRules"
                  :row-key="(r, idx) => r.id ?? `${r.brand}_${r.ruleName}_${idx}`"
                  fill-height
                  :min-height="280"
                  :estimate-size="44"
                  @row-click="pickSnRule"
                >
                  <template #cell-brand="{ row }">
                    <span class="font-bold text-xs break-words">{{ row.brand }}</span>
                  </template>
                  <template #cell-ruleName="{ row }">
                    <span class="text-xs font-medium break-words">{{ row.ruleName }}</span>
                  </template>
                  <template #cell-exampleSn="{ row }">
                    <span class="tx-mono text-xs font-semibold break-all" style="color: var(--tx-accent)">{{ row.exampleSn || '--' }}</span>
                  </template>
                  <template #cell-personalRma="{ row }">
                    <span class="tx-pill" :class="row.personalRma ? 'tx-pill-success' : 'tx-pill-neutral'">
                      {{ row.personalRma ? '支持个人送保' : '需购买凭证' }}
                    </span>
                  </template>
                  <template #cell-notes="{ row }">
                    <span class="text-xs" style="color: var(--tx-text-secondary)">{{ row.notes || '--' }}</span>
                  </template>
                </DataTable>
              </div>
            </template>

            <!-- ==================== 9. 独立外观、17 套主题与显示偏好设置页 ==================== -->
            <template v-else-if="activeView === 'settings'">
              <AppearanceSettingsPanel />
            </template>
          </div>
        </main>
      </div>
    </div>

    <!-- 底部工作台状态栏 -->
    <footer
      class="min-h-[30px] py-1 shrink-0 px-3.5 border-t flex items-center justify-between text-[11px] tx-tabular"
      style="background: var(--tx-statusbar); border-color: var(--tx-divider); color: var(--tx-text-muted);"
      data-client-fixed-spacing
    >
      <div class="flex items-center gap-2 min-w-0 truncate">
        <span class="w-1.5 h-1.5 rounded-full shrink-0" style="background: var(--tx-accent);" />
        <span class="truncate">TeraX 硬件参数与算力工作台</span>
      </div>
      <div class="hidden md:flex items-center gap-3 shrink-0 tx-mono">
        <span>匹配 {{ catalogTotal.toLocaleString('en-US') }} / 全库 {{ (stats.totalItems || 0).toLocaleString('en-US') }}</span>
        <span>字号 {{ displayPrefs.fontSize }}px ([/])</span>
        <span>Ctrl+K 搜索</span>
        <span>G/L 视图</span>
        <span>T 明暗</span>
      </div>
    </footer>

    <!-- 右侧外观与 17 套主题偏好设置抽屉（不离开当前页面实时预览） -->
    <el-drawer
      v-model="settingsDrawerVisible"
      title="外观与主题偏好设置"
      size="500px"
      class="tx-settings-drawer"
    >
      <AppearanceSettingsPanel
        compact
        @open-full-page="settingsDrawerVisible = false; setView('settings')"
      />
    </el-drawer>

    <!-- 右侧硬件详情抽屉 -->
    <HardwareDetailDrawer
      v-model:visible="drawerVisible"
      :item="activeItem"
      :category-label="activeItem ? categoryLabelOf(activeItem.category) : ''"
      :in-compare="activeItem ? isCompared(activeItem.slug) : false"
      @toggle-compare="toggleCompare"
      @send-ai="sendToAILab"
      @send-builder="sendToPCBuilder"
    />

    <!-- 移动端 App 下载弹窗 -->
    <MobileAppDownloadModal v-model:visible="mobileDownloadVisible" />
  </div>
</template>

<script setup>
import { ref, shallowRef, reactive, computed, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppearanceSettingsPanel from '../components/AppearanceSettingsPanel.vue'
import BrandBadge from '../components/BrandBadge.vue'
import CatalogDataTable from '../components/catalog_data_table.vue'
import CatalogFilterBar from '../components/catalog_filter_bar.vue'
import DataTable from '../components/data_table.vue'
import DisplayPrefsControl from '../components/DisplayPrefsControl.vue'
import HardwareDetailDrawer from '../components/HardwareDetailDrawer.vue'
import MobileAppDownloadModal from '../components/mobile_app_download_modal.vue'
import TierLadderBoard from '../components/TierLadderBoard.vue'
import {
  CATEGORY_GROUP_SCOPES,
  CATEGORY_GROUP_SCOPE_MAP,
  buildCardSpecRows,
  buildCatalogTableColumns,
  buildSimpleCatalogColumns,
  isCpuCategory,
  isGpuCategory,
  isSocCategory,
} from '../catalog_columns.js'
import {
  catalogFacetScopeKey,
  catalogFacetsForScope,
  catalogScopeCount,
  createCatalogFacetState,
  formatFacetCount,
  settleCatalogFacetRequest,
  summarizeCatalogFacetCategories,
} from '../catalog_facets.js'
import { leaderboardMetricsForCategory, normalizeLeaderboardMetric } from '../leaderboard_metrics.js'
import { DEFAULT_FONT_SIZE, useDisplayPrefs } from '../displayPrefs.js'
import { SPEC_GROUPS, SPEC_META, specLabel, specValueTone, formatSpecValue, isMeaningfulSpecValue, isSpecEstimated, isStreetPriceEstimated, isMsrpFxConverted } from '../specLabels.js'
import {
  clearCatalogClientCache,
  getStats, getCategories, listItems, getFacets, getLeaderboard,
  listAIModels, estimateLLM, listGames, estimateGaming,
  checkVideoCodecs, checkPCBuild, listSNRules, decodeSN,
} from '../api.js'

const route = useRoute()
const router = useRouter()
const VIEW_TO_PATH = {
  catalog: '/',
  leaderboard: '/leaderboard',
  compare: '/compare',
  ai_lab: '/ai-lab',
  gaming: '/gaming',
  video_lab: '/video-lab',
  pc_builder: '/pc-builder',
  verify: '/verify',
  settings: '/settings',
}

let catalogReady = false
let catalogReqSeq = 0
let facetReqSeq = 0
let leaderboardReqSeq = 0
let catalogAbortCtrl = null
let facetAbortCtrl = null
const PAGE_SIZE_STORAGE_KEY = 'terax_client_catalog_page_size'
const TABLE_MODE_STORAGE_KEY = 'terax_client_table_mode'
const VALID_PAGE_SIZES = [24, 48, 96, 200, 500]
const activeView = ref(typeof route.meta?.view === 'string' ? route.meta.view : 'catalog')
const viewMode = ref((() => {
  try { return localStorage.getItem('terax_view_mode') === 'grid' ? 'grid' : 'list' } catch { return 'list' }
})())
const tableMode = ref((() => {
  try { return localStorage.getItem(TABLE_MODE_STORAGE_KEY) === 'full' ? 'full' : 'simple' } catch { return 'simple' }
})())
const isLockedViewportView = computed(() =>
  activeView.value === 'catalog' ||
  activeView.value === 'leaderboard' ||
  activeView.value === 'compare' ||
  activeView.value === 'verify',
)
const {
  prefs: displayPrefs,
  effectiveTheme,
  currentPresetMeta,
  toggleTheme,
  stepFontSize,
  setFontSize,
  setContentWidth,
} = useDisplayPrefs()
const settingsDrawerVisible = ref(false)
const mobileDownloadVisible = ref(false)
const railCollapsed = ref(false)
const mobileNavOpen = ref(false)
const searchInputRef = ref(null)
const catalogTableRef = ref(null)
const catalogGridScrollRef = ref(null)
const compareTableRef = ref(null)

const stats = ref({})
const categories = shallowRef([])
const allItems = shallowRef([])
const itemCacheBySlug = new Map()
const compareCacheRev = ref(0)
const catalogItems = shallowRef([])
const catalogTotal = ref(0)
const catalogLoading = ref(false)
const catalogFacetState = shallowRef(createCatalogFacetState())
const failedImages = reactive({})
const catFilter = ref(typeof route.params?.category === 'string' ? route.params.category : '')
const modFilter = ref(route.meta?.moddedOnly ? 'true' : '')
const createDefaultFilters = () => ({
  keyword: '',
  kind: '',
  brand: '',
  architecture: '',
  yearPreset: '',
  yearMin: 0,
  yearMax: 0,
  priceMin: 0,
  priceMax: 0,
  pricedOnly: false,
  tdpMin: 0,
  tdpMax: 0,
  hasBenchmarks: false,
  sortBy: 'tier_desc',
})
const catalogFilters = ref(createDefaultFilters())
const catalogFacetScope = computed(() => ({
  category: catFilter.value,
  moddedOnly: modFilter.value,
  keyword: catalogFilters.value.keyword,
}))
const catalogFacets = computed(() => catalogFacetsForScope(catalogFacetState.value, catalogFacetScope.value))
watch(
  () => catalogFacetScopeKey(catalogFacetScope.value),
  () => {
    facetAbortCtrl?.abort()
    facetAbortCtrl = null
    catalogFacetState.value = createCatalogFacetState(catalogFacetScope.value, ++facetReqSeq)
  },
  { flush: 'sync' },
)
const currentPage = ref(1)
const pageSize = ref((() => {
  try {
    const saved = Number(localStorage.getItem(PAGE_SIZE_STORAGE_KEY))
    if (VALID_PAGE_SIZES.includes(saved)) return saved
  } catch { /* ignore */ }
  return 48
})())

const drawerVisible = ref(false)
const activeItem = ref(null)
const compareSlugs = ref(['rtx_4090_48g_blower_mod', 'rtx_2080ti_22g_blower_mod'])
const compareAddSlug = ref('')
const compareDiffOnly = ref(false)
const catalogVisibleColumns = ref([])

const rankCat = ref('desktop_gpu')
const rankMetric = ref('tier_score')
const rankMetricOptions = computed(() => leaderboardMetricsForCategory(categories.value, rankCat.value))
const rankList = shallowRef([])

const llmModels = ref([])
const llmForm = reactive({ deviceSlug: 'rtx_2080ti_22g_blower_mod', count: 2, modelSlug: 'qwen3_32b', quant: 'q4_k_m', contextLen: 16384 })
const llmResult = ref(null)

const gameList = ref([])
const gameForm = reactive({
  gameSlug: '',
  gpuSlug: 'rtx_4090_24g',
  cpuSlug: 'r7_9800x3d',
  mobileSocSlug: 'snapdragon_8_elite',
  resolution: '2160p',
  upscale: 'dlss_q',
  frameGen: false,
  powerMode: '5w',
})
const gamingResult = ref(null)

const videoForm = reactive({ gpuSlug: 'rtx_5090_32g', cpuSlug: 'i5_13600k' })
const videoResult = ref(null)

const buildSlugs = reactive({
  cpu: 'r7_9800x3d', mobo: 'asus_proart_x870e_creator', gpu: 'rtx_4090_48g_blower_mod', gpuCount: 2,
  ram: 'hynix_adie_ddr5_6000_64g', psu: 'superflower_leadex_1600w_atx31', pcCase: 'lianli_lancool_216',
})
const buildCheck = ref(null)

const snRules = ref([])
const snBrand = ref('ASUS')
const snInput = ref('M5YVCM012345678')
const snResult = ref(null)

const activePillStyle = { background: 'var(--tx-accent-soft)', color: 'var(--tx-accent)', borderColor: 'var(--tx-accent-border)' }
const idlePillStyle = { background: 'var(--tx-card)', color: 'var(--tx-text-secondary)', borderColor: 'var(--tx-border)' }

const computeDevices = computed(() => allItems.value.filter((i) => isGpuCategory(i.category) || i.category === 'device'))
const selectedGame = computed(() => gameList.value.find((g) => g.slug === gameForm.gameSlug) || null)
const isSelectedGameMobile = computed(() => selectedGame.value?.platform === 'mobile')
const moddedCount = computed(() => allItems.value.filter((i) => i.isModded).length)
const byCat = (c) => {
  if (c === 'gpu') return allItems.value.filter((i) => isGpuCategory(i.category))
  if (c === 'cpu') return allItems.value.filter((i) => isCpuCategory(i.category))
  if (c === 'mobile_soc') return allItems.value.filter((i) => isSocCategory(i.category))
  return allItems.value.filter((i) => i.category === c)
}

const RAIL_GROUP_META = [
  { key: 'gpu', label: '显卡与算力', aggregateKey: 'gpu', aggregateLabel: '全部显卡' },
  { key: 'compute', label: '处理器与手机 SoC', aggregateKey: 'cpu', aggregateLabel: '全部CPU' },
  { key: 'platform', label: '核心平台配件' },
  { key: 'power_thermal', label: '机电散热' },
  { key: 'terminal', label: '显示与终端' },
]

const groupedRailCategories = computed(() => {
  const byGroup = new Map()
  for (const cat of categories.value) {
    const gk = cat.group || 'terminal'
    if (!byGroup.has(gk)) byGroup.set(gk, [])
    byGroup.get(gk).push(cat)
  }
  return RAIL_GROUP_META
    .map((m) => ({ ...m, items: byGroup.get(m.key) || [] }))
    .filter((g) => g.items.length > 0)
})

const catalogTableColumns = computed(() => buildCatalogTableColumns(catFilter.value))
const activeCatalogColumns = computed(() =>
  tableMode.value === 'simple' ? buildSimpleCatalogColumns(catFilter.value) : catalogTableColumns.value,
)

const videoCodecColumns = [
  { key: 'codec', label: '编码格式 / 色深采样', width: '188px', minWidth: '170px' },
  { key: 'decodeHw', label: '硬件解码', width: '100px', align: 'center' },
  { key: 'encodeHw', label: '硬件编码', width: '100px', align: 'center' },
  { key: 'provider', label: '执行引擎 / 硬件单元', minWidth: '160px', weight: 1 },
  { key: 'notes', label: '工作流工程备注', minWidth: '200px', weight: 1.5 },
]

const buildIssueColumns = [
  { key: 'severity', label: '级别', width: '80px', align: 'center' },
  { key: 'rule', label: '校验规则项', width: '126px', minWidth: '116px' },
  { key: 'message', label: '诊断结论与防烧建议', minWidth: '220px', weight: 1 },
]

const snRuleColumns = [
  { key: 'brand', label: '品牌', width: '100px', minWidth: '90px' },
  { key: 'ruleName', label: '编码规则名称', width: '172px', minWidth: '150px' },
  { key: 'exampleSn', label: '示例 SN', width: '210px', minWidth: '185px' },
  { key: 'personalRma', label: '个人送保', width: '112px', align: 'center' },
  { key: 'notes', label: '出厂年份 / 批次解析说明', minWidth: '240px', weight: 1 },
]

function cardPowerWatts(item) {
  if (!item || !(item.tdpWatts > 0)) return 0
  if (item.category === 'pc_case' && item.tdpWatts <= 10) return 0
  return item.tdpWatts
}

function formatBuildRuleLabel(rule) {
  const map = {
    cpu_mobo_socket: 'CPU/主板插槽',
    mobo_ram_type: '内存代际兼容',
    mobo_ram_slots: '内存槽位数量',
    case_gpu_length: '显卡与机箱限长',
    case_gpu_thickness: '单卡厚度与机箱限厚',
    case_multi_gpu_slots: '多卡总占槽厚度',
    multi_gpu_bifurcation: '多卡 PCIe 拆分',
    case_cooler_height: '风冷与机箱限高',
    case_aio_radiator: '水冷冷排与机箱兼容',
    case_aio_radiator_thickness: '水冷冷排+风扇总厚',
    cooler_ram_clearance: '风冷内存马甲避让',
    cooler_tdp: '散热器解热能力',
    case_psu_length: '电源与机箱限长',
    psu_underpowered: '电源额定功率不足',
    psu_tight_headroom: '电源余量偏紧',
    psu_12v2x6_connector: '原生 12V-2x6 供电口',
    modded_hardware_notice: '魔改硬件风险提示',
    all_clear: '全项物理/供电通过',
    empty_parts: '装机单为空',
    invalid_part: '无效配件记录',
    missing_part: '配件已下架或缺失',
    socket_match: 'CPU/主板插槽',
    memory_match: '内存代际兼容',
    gpu_length: '显卡与机箱限长',
    pcie_bifurcation: '多卡 PCIe 拆分',
    psu_transient: 'ATX 3.1 瞬时峰值',
    psu_wattage: '电源额定功率余量',
    power_connector: '供电接口/防烧线',
  }
  return map[rule] || rule || '综合兼容检查'
}

function pickSnRule(rule) {
  if (!rule) return
  if (rule.brand) snBrand.value = rule.brand
  if (rule.exampleSn) snInput.value = rule.exampleSn
  runSNDecode()
}

const categoryLabelMap = computed(() => {
  const m = {}
  for (const g of CATEGORY_GROUP_SCOPES) m[g.key] = g.label
  for (const c of categories.value) m[c.key] = c.label
  return m
})
const categoryLabelOf = (k) => categoryLabelMap.value[k] || k
const currentCategoryLabel = computed(() => (catFilter.value ? categoryLabelOf(catFilter.value) : '全品类硬件参数图谱'))

const searchCategoryScope = computed(() => (modFilter.value === 'true' ? '__mod__' : catFilter.value))

const activeSearchCategoryCountMap = computed(() => summarizeCatalogFacetCategories(catalogFacets.value))

function searchScopeCount(scopeKey) {
  return catalogScopeCount(activeSearchCategoryCountMap.value, scopeKey, CATEGORY_GROUP_SCOPE_MAP)
}

const searchPlaceholder = computed(() => {
  if (modFilter.value === 'true') return '在 魔改血统档案 中搜索 4090 48G / 2080Ti 22G / P106...'
  if (catFilter.value === 'gpu' || isGpuCategory(catFilter.value)) {
    return `在 ${currentCategoryLabel.value} 中搜索 V100 / T10 / 4090 / 2080Ti 22G...`
  }
  if (catFilter.value) return `在 ${currentCategoryLabel.value} 中搜索型号 / 芯片 / 品牌...`
  return '搜索 V100 / T10 / 4090 / 9800X3D / 骁龙8至尊...'
})

function onSearchCategoryChange(val) {
  const next = String(val || '')
  if (next === '__mod__') {
    const target = '/mods'
    if (!navigatePath(target)) {
      activeView.value = 'catalog'
      catFilter.value = ''
      modFilter.value = 'true'
      resetScopedFilters(true)
      void Promise.all([loadFacets(), loadCatalog(true)])
    }
    return
  }
  selectCategoryPill(next)
}

const totalPages = computed(() => Math.max(1, Math.ceil(catalogTotal.value / Math.max(1, pageSize.value))))

const pageRangeStart = computed(() => {
  if (!catalogTotal.value) return 0
  return (currentPage.value - 1) * pageSize.value + 1
})

const pageRangeEnd = computed(() => Math.min(currentPage.value * pageSize.value, catalogTotal.value))

const visiblePageNumbers = computed(() => {
  const total = totalPages.value
  const cur = currentPage.value
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1)
  }
  const pages = [1]
  const start = Math.max(2, cur - 1)
  const end = Math.min(total - 1, cur + 1)
  if (start > 2) pages.push('...')
  for (let p = start; p <= end; p++) pages.push(p)
  if (end < total - 1) pages.push('...')
  pages.push(total)
  return pages
})

watch(
  compareDiffOnly,
  () => {
    compareTableRef.value?.scrollToTop()
  },
  { flush: 'post' },
)

function goToPage(p) {
  const target = Math.max(1, Math.min(totalPages.value, Number(p) || 1))
  if (target === currentPage.value) return
  currentPage.value = target
  void loadCatalog(false)
}

function onPageSizeChange(val) {
  const next = Number(val) || 48
  pageSize.value = next
  try { localStorage.setItem(PAGE_SIZE_STORAGE_KEY, String(next)) } catch { /* ignore */ }
  void loadCatalog(true)
}

function brandAccentColor(item) {
  if (item?.isModded) return '#ec4899'
  const b = String(item?.brand || '').toUpperCase()
  if (b.includes('NVIDIA')) return '#10b981'
  if (b.includes('AMD')) return '#ef4444'
  if (b.includes('INTEL')) return '#3b82f6'
  if (b.includes('APPLE')) return '#38bdf8'
  if (b.includes('QUALCOMM')) return '#f43f5e'
  if (b.includes('MEDIATEK')) return '#f59e0b'
  if (b.includes('ASUS') || b.includes('ROG')) return '#ef4444'
  if (b.includes('MSI')) return '#f43f5e'
  if (b.includes('GIGABYTE') || b.includes('AORUS')) return '#f97316'
  if (b.includes('SAMSUNG') || b.includes('HYNIX') || b.includes('SOLIDIGM') || b.includes('WD') || b.includes('CRUCIAL')) return '#06b6d4'
  if (b.includes('CORSAIR') || b.includes('SEASONIC') || b.includes('SUPERFLOWER') || b.includes('LIAN LI')) return '#eab308'
  if (b.includes('NOCTUA')) return '#d97706'
  return '#6366f1'
}

function cacheItems(list) {
  let touchedCompare = false
  const cmpSet = new Set(compareSlugs.value)
  for (const it of list || []) {
    if (!it?.slug) continue
    itemCacheBySlug.set(it.slug, it)
    if (cmpSet.has(it.slug)) touchedCompare = true
  }
  if (touchedCompare) compareCacheRev.value++
}

const compareItemsList = computed(() => {
  void compareCacheRev.value
  return compareSlugs.value.map((s) => itemCacheBySlug.get(s)).filter(Boolean)
})

watch(
  () => compareItemsList.value.length,
  (len) => {
    if (len <= 1 && compareDiffOnly.value) {
      compareDiffOnly.value = false
    }
  },
)

const compareTableColumns = computed(() => [
  { key: 'group', label: '参数维度', width: '136px' },
  { key: 'label', label: '工程参数项', minWidth: '176px' },
  ...compareItemsList.value.map((it) => ({
    key: `item_${it.slug}`,
    label: it.displayName,
    minWidth: '210px',
  })),
])

const compareMatrixRows = computed(() => {
  const items = compareItemsList.value
  if (!items.length) return []

  const buildRow = (key, groupLabel, groupColor, label, extractor) => {
    const cells = {}
    const distinct = new Set()
    for (const it of items) {
      const cell = extractor(it)
      cells[it.slug] = cell
      distinct.add(cell.text)
    }
    return { key, groupLabel, groupColor, label, cells, hasDiff: items.length > 1 && distinct.size > 1 }
  }

  const rows = [
    buildRow('__tierScore', '核心概览', 'var(--tx-accent)', '综合天梯评分', (it) => ({
      text: it.tierScore ? String(it.tierScore) : '--',
      color: 'var(--tx-accent)',
    })),
    buildRow('__refStreetCny', '核心概览', 'var(--tx-accent)', '参考市价 (CNY)', (it) => ({
      text: it.refStreetCny > 0 ? `¥${it.refStreetCny.toLocaleString()}` : (it.msrpCny > 0 ? `${isMsrpFxConverted(it) ? '≈折算 ' : '首发 '}¥${it.msrpCny.toLocaleString()}` : '--'),
      color: 'var(--tx-success)',
      isEstimated: (it.refStreetCny > 0 && isStreetPriceEstimated(it)) || (!(it.refStreetCny > 0) && it.msrpCny > 0 && isMsrpFxConverted(it)),
    })),
    buildRow('__tdpWatts', '核心概览', 'var(--tx-accent)', '标称功耗 / 额定 / 解热', (it) => {
      const w = cardPowerWatts(it)
      return {
        text: w > 0 ? `${w}W` : '--',
        color: 'var(--tx-orange)',
        isEstimated: Boolean(w > 0 && it.category === 'cooler' && isSpecEstimated(it.specs, 'max_tdp_watts')),
      }
    }),
    buildRow('__category', '核心概览', 'var(--tx-accent)', '所属品类', (it) => ({
      text: categoryLabelOf(it.category),
      color: 'var(--tx-text)',
    })),
    buildRow('__kind', '核心概览', 'var(--tx-accent)', '产品形态 / 血统', (it) => ({
      text: it.isModded ? `魔改档案 (${it.modType || 'mod'})` : it.kind === 'variant' ? '非公变体' : '原厂基准',
      color: it.isModded ? 'var(--tx-danger)' : it.kind === 'variant' ? 'var(--tx-accent)' : 'var(--tx-text-secondary)',
    })),
    buildRow('__arch', '核心概览', 'var(--tx-accent)', '芯片架构 / Die', (it) => ({
      text: [it.dieCode, it.architecture || it.series].filter(Boolean).join(' · ') || '--',
      color: 'var(--tx-cyan)',
    })),
    buildRow('__releaseYear', '核心概览', 'var(--tx-accent)', '发布年份', (it) => ({
      text: it.releaseYear ? String(it.releaseYear) : '--',
      color: 'var(--tx-text-secondary)',
    })),
    buildRow('__warranty', '核心概览', 'var(--tx-accent)', '质保政策', (it) => ({
      text: it.warrantyPolicy || '标准官方质保',
      color: 'var(--tx-text-secondary)',
    })),
  ]

  const allSpecKeys = new Set()
  for (const it of items) {
    for (const k of Object.keys(it.specs || {})) {
      if (k === 'estimated_fields' || k === 'tdp_method' || k === 'price_source' || k === 'msrp_cny_source') continue
      const val = it.specs[k]
      if (isMeaningfulSpecValue(k, val)) allSpecKeys.add(k)
    }
  }

  for (const grp of SPEC_GROUPS) {
    for (const k of allSpecKeys) {
      const gKey = SPEC_META[k]?.group || 'engineering'
      if (gKey !== grp.key) continue
      rows.push(
        buildRow(`spec_${k}`, grp.label, grp.color, specLabel(k), (it) => {
          const raw = it.specs?.[k]
          if (!isMeaningfulSpecValue(k, raw)) {
            return { text: '--', color: 'var(--tx-text-muted)' }
          }
          const isDelta = Boolean(it.deltaSpecs && Object.hasOwn(it.deltaSpecs, k))
          const tone = specValueTone(k, raw)
          return {
            text: formatSpecValue(k, raw),
            color: isDelta ? 'var(--tx-warning)' : tone?.color || 'var(--tx-text)',
            isEstimated: isSpecEstimated(it.specs, k),
          }
        }),
      )
    }
  }

  return items.length > 1 && compareDiffOnly.value ? rows.filter((r) => r.hasDiff) : rows
})

function categoryIcon(key) {
  const map = {
    desktop_gpu: 'lucide:cpu',
    laptop_gpu: 'lucide:laptop',
    ai_gpu: 'lucide:sparkles',
    workstation_gpu: 'lucide:briefcase',
    desktop_cpu: 'lucide:microchip',
    laptop_cpu: 'lucide:laptop',
    server_cpu: 'lucide:server',
    phone_soc: 'lucide:smartphone',
    edge_soc: 'lucide:circuit-board',
    gpu: 'lucide:cpu',
    cpu: 'lucide:microchip',
    mobile_soc: 'lucide:smartphone',
    motherboard: 'lucide:circuit-board',
    ram: 'lucide:memory-stick',
    storage: 'lucide:hard-drive',
    psu: 'lucide:zap',
    cooler: 'lucide:fan',
    pc_case: 'lucide:box',
    monitor: 'lucide:monitor',
    device: 'lucide:laptop',
    expansion: 'lucide:cable',
  }
  return map[key] || 'lucide:layers'
}

function setViewMode(mode) {
  viewMode.value = mode
  try { localStorage.setItem('terax_view_mode', mode) } catch { /* ignore storage errors */ }
}

function setTableMode(mode) {
  tableMode.value = mode === 'full' ? 'full' : 'simple'
  try { localStorage.setItem(TABLE_MODE_STORAGE_KEY, tableMode.value) } catch { /* ignore storage errors */ }
}

function toggleContentFullWidth() {
  setContentWidth(displayPrefs.contentWidth === 'full' ? 'standard' : 'full')
}

function toggleSidebar() {
  if (window.innerWidth < 1024) {
    mobileNavOpen.value = !mobileNavOpen.value
  } else {
    railCollapsed.value = !railCollapsed.value
  }
}

function navigatePath(targetPath) {
  mobileNavOpen.value = false
  if (route.path !== targetPath) {
    router.push(targetPath)
    return true
  }
  return false
}

function updateDocumentTitle(r) {
  const catParam = typeof r.params?.category === 'string' ? r.params.category : ''
  const label = catParam ? categoryLabelOf(catParam) : (r.meta?.title || 'TeraX')
  document.title = `${label} · TeraX 硬件图谱`
}

function resetScopedFilters(keepKeyword = false) {
  const prevKw = keepKeyword ? catalogFilters.value.keyword : ''
  catalogFilters.value = { ...createDefaultFilters(), keyword: prevKw }
}

function applyRouteToState(r, allowFetch = true) {
  const nextView = typeof r.meta?.view === 'string' ? r.meta.view : 'catalog'
  activeView.value = nextView
  updateDocumentTitle(r)
  // 离开目录进入工具页（对比台/天梯/AI 等）时保留目录当前分类与页码状态，避免返回「全部硬件」时误判未变化而跳过刷新
  if (nextView !== 'catalog') {
    return
  }
  const nextMod = r.meta?.moddedOnly ? 'true' : ''
  const nextCat = typeof r.params?.category === 'string' ? r.params.category : ''
  const filterChanged = nextCat !== catFilter.value || nextMod !== modFilter.value
  if (filterChanged) {
    catFilter.value = nextCat
    modFilter.value = nextMod
    resetScopedFilters(true)
    currentPage.value = 1
  }
  if (allowFetch && catalogReady && filterChanged) {
    void Promise.all([loadFacets(), loadCatalog(true)])
  }
}

watch(
  () => route.fullPath,
  () => applyRouteToState(route, true),
)

watch(categories, () => updateDocumentTitle(route))

function setView(v) {
  const target = VIEW_TO_PATH[v] || '/'
  activeView.value = v
  navigatePath(target)
}

function switchCatalog(modOnly) {
  const target = modOnly ? '/mods' : '/'
  if (!navigatePath(target)) {
    activeView.value = 'catalog'
    catFilter.value = ''
    modFilter.value = modOnly ? 'true' : ''
    resetScopedFilters(false)
    void Promise.all([loadFacets(), loadCatalog(true)])
  }
}

function selectCategoryFromRail(catKey) {
  const nextCat = activeView.value === 'catalog' && catFilter.value === catKey && modFilter.value !== 'true' ? '' : catKey
  const target = nextCat ? `/category/${encodeURIComponent(nextCat)}` : '/'
  if (!navigatePath(target)) {
    activeView.value = 'catalog'
    catFilter.value = nextCat
    modFilter.value = ''
    resetScopedFilters(true)
    void Promise.all([loadFacets(), loadCatalog(true)])
  }
}

function selectCategoryPill(catKey) {
  const target = catKey ? `/category/${encodeURIComponent(catKey)}` : '/'
  if (!navigatePath(target)) {
    catFilter.value = catKey
    modFilter.value = ''
    resetScopedFilters(true)
    void Promise.all([loadFacets(), loadCatalog(true)])
  }
}

function toggleModOnlyPill() {
  const nextMod = modFilter.value === 'true' ? '' : 'true'
  const target = nextMod === 'true' ? '/mods' : '/'
  if (!navigatePath(target)) {
    modFilter.value = nextMod
    if (nextMod === 'true') catFilter.value = ''
    resetScopedFilters(true)
    void Promise.all([loadFacets(), loadCatalog(true)])
  }
}

function onFiltersUpdate(next) {
  catalogFilters.value = next
}

function onFilterSearch() {
  void Promise.all([loadFacets(), loadCatalog(true)])
}

function onTableSortChange(nextSort) {
  catalogFilters.value = { ...catalogFilters.value, sortBy: nextSort || 'tier_desc' }
  void loadCatalog(true)
}

function refreshCatalog() {
  clearCatalogClientCache()
  void Promise.all([loadFacets(true), loadCatalog(false, true)])
}

function resetCatalogFilters() {
  resetScopedFilters(false)
  void Promise.all([loadFacets(), loadCatalog(true)])
}

function currentCatalogPath() {
  if (modFilter.value === 'true') return '/mods'
  if (catFilter.value) return `/category/${encodeURIComponent(catFilter.value)}`
  return '/'
}

let searchTimer = null
function onSearchInput(val) {
  catalogFilters.value = { ...catalogFilters.value, keyword: val }
  if (activeView.value !== 'catalog') {
    navigatePath(currentCatalogPath())
  }
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    void Promise.all([loadFacets(), loadCatalog(true)])
  }, 200)
}
function onSearchEnter() {
  clearTimeout(searchTimer)
  if (activeView.value !== 'catalog') {
    navigatePath(currentCatalogPath())
  }
  void Promise.all([loadFacets(), loadCatalog(true)])
}
function clearSearch() {
  catalogFilters.value = { ...catalogFilters.value, keyword: '' }
  void Promise.all([loadFacets(), loadCatalog(true)])
}

function openDetail(item) {
  if (item?.slug) itemCacheBySlug.set(item.slug, item)
  activeItem.value = item
  drawerVisible.value = true
}

function isCompared(slug) {
  return compareSlugs.value.includes(slug)
}

function toggleCompare(item) {
  if (item?.slug) {
    itemCacheBySlug.set(item.slug, item)
    compareCacheRev.value++
  }
  const idx = compareSlugs.value.indexOf(item.slug)
  if (idx >= 0) {
    compareSlugs.value.splice(idx, 1)
  } else if (compareSlugs.value.length < 4) {
    compareSlugs.value.push(item.slug)
  }
}

function addCompareSlug(slug) {
  if (slug && !compareSlugs.value.includes(slug) && compareSlugs.value.length < 4) {
    compareSlugs.value.push(slug)
  }
  compareAddSlug.value = ''
}

function sendToAILab(item) {
  llmForm.deviceSlug = item.slug
  drawerVisible.value = false
  navigatePath('/ai-lab')
  runLLMEstimate()
}

function sendToPCBuilder(item) {
  if (isCpuCategory(item.category)) buildSlugs.cpu = item.slug
  else if (item.category === 'motherboard') buildSlugs.mobo = item.slug
  else if (isGpuCategory(item.category)) buildSlugs.gpu = item.slug
  else if (item.category === 'ram') buildSlugs.ram = item.slug
  else if (item.category === 'psu') buildSlugs.psu = item.slug
  else if (item.category === 'pc_case') buildSlugs.pcCase = item.slug
  drawerVisible.value = false
  navigatePath('/pc-builder')
  runBuildCheck()
}

async function loadFacets(bypassCache = false) {
  const seq = ++facetReqSeq
  facetAbortCtrl?.abort()
  const ctrl = new AbortController()
  facetAbortCtrl = ctrl
  const scope = { ...catalogFacetScope.value }
  const request = createCatalogFacetState(scope, seq, 'loading')
  catalogFacetState.value = request
  try {
    const data = await getFacets(scope, { signal: ctrl.signal, bypassCache })
    if (seq !== facetReqSeq) return
    catalogFacetState.value = settleCatalogFacetRequest(catalogFacetState.value, request, { data })
  } catch (err) {
    if (seq !== facetReqSeq) return
    catalogFacetState.value = settleCatalogFacetRequest(catalogFacetState.value, request, { error: err })
  } finally {
    if (seq === facetReqSeq) facetAbortCtrl = null
  }
}

async function loadCatalog(resetPage = true, bypassCache = false) {
  if (resetPage) currentPage.value = 1
  const seq = ++catalogReqSeq
  catalogAbortCtrl?.abort()
  const ctrl = new AbortController()
  catalogAbortCtrl = ctrl
  catalogLoading.value = true
  try {
    const f = catalogFilters.value
    const data = await listItems({
      category: catFilter.value,
      moddedOnly: modFilter.value,
      kind: modFilter.value === 'true' ? '' : f.kind,
      brand: f.brand,
      architecture: f.architecture,
      keyword: f.keyword,
      yearMin: f.yearMin > 0 ? f.yearMin : '',
      yearMax: f.yearMax > 0 ? f.yearMax : '',
      priceMin: f.priceMin > 0 ? f.priceMin : '',
      priceMax: f.priceMax > 0 ? f.priceMax : '',
      pricedOnly: f.pricedOnly ? 'true' : '',
      tdpMin: f.tdpMin > 0 ? f.tdpMin : '',
      tdpMax: f.tdpMax > 0 ? f.tdpMax : '',
      hasBenchmarks: f.hasBenchmarks ? 'true' : '',
      sortBy: f.sortBy || 'tier_desc',
      page: currentPage.value,
      pageSize: pageSize.value,
    }, { signal: ctrl.signal, bypassCache })
    if (seq !== catalogReqSeq) return
    const list = data?.list || []
    catalogItems.value = list
    catalogTotal.value = Number(data?.total) || list.length
    cacheItems(list)
    void nextTick(() => {
      catalogTableRef.value?.scrollToTop()
      if (catalogGridScrollRef.value) catalogGridScrollRef.value.scrollTop = 0
    })
  } catch (err) {
    if (err?.name === 'AbortError') return
    throw err
  } finally {
    if (seq === catalogReqSeq) catalogLoading.value = false
  }
}

function onRankCategoryChange(category) {
  rankCat.value = category
  void loadLeaderboard()
}

function onRankMetricChange(metric) {
  rankMetric.value = metric
  void loadLeaderboard()
}

async function loadLeaderboard() {
  rankMetric.value = normalizeLeaderboardMetric(rankMetricOptions.value, rankMetric.value)
  const seq = ++leaderboardReqSeq
  const data = await getLeaderboard(rankCat.value, rankMetric.value)
  if (seq !== leaderboardReqSeq) return
  rankList.value = data?.list || []
}

async function runLLMEstimate() {
  llmResult.value = await estimateLLM({
    devices: [{ slug: llmForm.deviceSlug, count: llmForm.count }],
    modelSlug: llmForm.modelSlug,
    quant: llmForm.quant,
    contextLen: llmForm.contextLen,
  })
}

function onGameChanged() {
  runGamingEstimate()
}

async function runGamingEstimate() {
  if (!gameForm.gameSlug) return
  if (isSelectedGameMobile.value) {
    if (!gameForm.mobileSocSlug) return
    gamingResult.value = await estimateGaming({
      gameSlug: gameForm.gameSlug,
      mobileSocSlug: gameForm.mobileSocSlug,
      powerMode: gameForm.powerMode,
    })
    return
  }
  if (!gameForm.gpuSlug) return
  gamingResult.value = await estimateGaming({
    gameSlug: gameForm.gameSlug,
    gpuSlug: gameForm.gpuSlug,
    cpuSlug: gameForm.cpuSlug,
    resolution: gameForm.resolution,
    upscale: gameForm.upscale,
    frameGen: gameForm.frameGen,
  })
}

async function runVideoCodecCheck() {
  if (!videoForm.gpuSlug && !videoForm.cpuSlug) return
  videoResult.value = await checkVideoCodecs({ gpuSlug: videoForm.gpuSlug, cpuSlug: videoForm.cpuSlug })
}

async function runBuildCheck() {
  const parts = []
  if (buildSlugs.cpu) parts.push({ slug: buildSlugs.cpu, count: 1 })
  if (buildSlugs.mobo) parts.push({ slug: buildSlugs.mobo, count: 1 })
  if (buildSlugs.gpu) parts.push({ slug: buildSlugs.gpu, count: buildSlugs.gpuCount })
  if (buildSlugs.ram) parts.push({ slug: buildSlugs.ram, count: 1 })
  if (buildSlugs.psu) parts.push({ slug: buildSlugs.psu, count: 1 })
  if (buildSlugs.pcCase) parts.push({ slug: buildSlugs.pcCase, count: 1 })
  buildCheck.value = await checkPCBuild(parts)
}

async function runSNDecode() {
  snResult.value = await decodeSN(snBrand.value, snInput.value)
}

function handleKeydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    searchInputRef.value?.focus()
    return
  }
  const tag = document.activeElement?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  if (e.key.toLowerCase() === 't') toggleTheme()
  else if (e.key === '[' || e.key === '-') stepFontSize(-1)
  else if (e.key === ']' || e.key === '=' || e.key === '+') stepFontSize(1)
  else if (e.key === '0') setFontSize(DEFAULT_FONT_SIZE)
  else if (e.key.toLowerCase() === 'g' && activeView.value === 'catalog') setViewMode('grid')
  else if (e.key.toLowerCase() === 'l' && activeView.value === 'catalog') setViewMode('list')
}

onMounted(async () => {
  window.addEventListener('keydown', handleKeydown)
  applyRouteToState(route, false)
  const toolCats = ['gpu', 'cpu', 'mobile_soc', 'motherboard', 'ram', 'psu', 'pc_case', 'device']
  const [st, cats, models, games, rules, ...toolPools] = await Promise.all([
    getStats(),
    getCategories(),
    listAIModels('llm'),
    listGames(),
    listSNRules(),
    ...toolCats.map((c) => listItems({ category: c, pageSize: 40, sortBy: 'tier_desc' })),
  ])
  stats.value = st || {}
  categories.value = cats || []
  const poolMap = new Map()
  for (const res of toolPools) {
    for (const it of res?.list || []) {
      if (it?.slug && !poolMap.has(it.slug)) poolMap.set(it.slug, it)
    }
  }
  allItems.value = Array.from(poolMap.values())
  cacheItems(allItems.value)
  catalogReady = true
  await Promise.all([loadFacets(), loadCatalog(true)])
  updateDocumentTitle(route)
  llmModels.value = models?.list || []
  gameList.value = games?.list || []
  const firstPCGame = gameList.value.find((g) => g.platform === 'pc') || gameList.value[0]
  if (firstPCGame) gameForm.gameSlug = firstPCGame.slug
  snRules.value = rules?.list || []
  await Promise.all([loadLeaderboard(), runLLMEstimate(), runGamingEstimate(), runVideoCodecCheck(), runBuildCheck(), runSNDecode()])
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
  clearTimeout(searchTimer)
  ++facetReqSeq
  facetAbortCtrl?.abort()
})
</script>
