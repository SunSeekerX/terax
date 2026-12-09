<template>
  <div :class="{ show: show }" class="header-search" @click.stop>
    <el-button link title="功能搜索 (Ctrl / Command K)" aria-keyshortcuts="Control+k Meta+k" @click="click">
      <Icon icon="lucide:search" class="search-icon" />
      <span class="ml-1">功能搜索</span>
    </el-button>
    <el-select
      ref="headerSearchSelectRef"
      v-model="search"
      :remote-method="querySearch"
      filterable
      default-first-option
      remote
      placeholder="搜索功能/设置"
      class="header-search-select"
      @change="change"
    >
      <el-option
        v-for="option in options"
        :key="option.item.path"
        :value="option.item"
        :label="option.item.title.join(' > ')"
      />
    </el-select>
  </div>
</template>

<script setup>
import Fuse from 'fuse.js'

import { getNormalPath } from '@/admin/libs/utils.js'
import { isHttp } from '@/admin/libs/validate.js'
import { usePermissionStore } from '@/admin/store/index.js'

const search = ref('')
const options = ref([])
const searchPool = ref([])
const show = ref(false)
const fuse = ref(undefined)
const headerSearchSelectRef = ref(null)
const router = useRouter()
const routes = computed(() => usePermissionStore().routes)

const openSearch = async () => {
  show.value = true
  await nextTick()
  headerSearchSelectRef.value?.focus()
}
const click = () => {
  if (show.value) close()
  else openSearch().catch(error => console.error('[HeaderSearch] focus failed', error))
}
const shortcut = event => {
  if (event.defaultPrevented || event.repeat || event.altKey || event.shiftKey || !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return
  event.preventDefault()
  openSearch().catch(error => console.error('[HeaderSearch] shortcut failed', error))
}
function close() {
  headerSearchSelectRef.value && headerSearchSelectRef.value.blur()
  options.value = []
  show.value = false
}
function change(val) {
  const path = val.path
  if (isHttp(path)) {
    // http(s):// 路径新窗口打开（隔离 opener 防反向 Tabnabbing）
    window.open(path.trim(), '_blank', 'noopener,noreferrer')
  } else {
    router.push(path)
  }

  search.value = ''
  options.value = []
  nextTick(() => {
    show.value = false
  })
}
function initFuse(list) {
  fuse.value = new Fuse(list, {
    shouldSort: true,
    threshold: 0.4,
    location: 0,
    distance: 100,
    minMatchCharLength: 1,
    keys: [
      {
        name: 'title',
        weight: 0.7,
      },
      {
        name: 'path',
        weight: 0.3,
      },
    ],
  })
}
// Filter out the routes that can be displayed in the sidebar
// And generate the internationalized title
function generateRoutes(routes, basePath = '', prefixTitle = []) {
  let res = []

  for (const r of routes) {
    // skip hidden router
    if (r.hidden) {
      continue
    }
    const p = r.path.length > 0 && r.path[0] === '/' ? r.path : '/' + r.path
    // DEC_20261001_094443 路由可声明 meta.searchEntries(相对本路由父路径的具体地址)供功能搜索深链,如设置分区/子 Tab
    for (const entry of r.meta?.searchEntries ?? []) {
      res.push({ path: getNormalPath(basePath + '/' + entry.path), title: [...prefixTitle, ...entry.title] })
    }
    // 带参数的子路由(如 settings/:section)不是可直接打开的地址,只靠 searchEntries 收录
    if (r.path.includes(':')) continue
    const data = {
      path: !isHttp(r.path) ? getNormalPath(basePath + p) : r.path,
      title: [...prefixTitle],
    }

    if (r.meta && r.meta.title) {
      data.title = [...data.title, r.meta.title]

      if (r.redirect !== 'noRedirect') {
        // only push the routes with title
        // special case: need to exclude parent router without redirect
        res.push(data)
      }
    }

    // recursive child routes
    if (r.children) {
      const tempRoutes = generateRoutes(r.children, data.path, data.title)
      if (tempRoutes.length >= 1) {
        res = [...res, ...tempRoutes]
      }
    }
  }
  return res
}
function querySearch(query) {
  if (query !== '') {
    options.value = fuse.value.search(query)
  } else {
    options.value = []
  }
}

// 按路径去重,先出现的(菜单项)优先
const buildSearchPool = () => {
  const seen = new Set()
  return generateRoutes(routes.value).filter((item) => !seen.has(item.path) && seen.add(item.path))
}

onMounted(() => {
  searchPool.value = buildSearchPool()
  document.addEventListener('keydown', shortcut)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', shortcut)
  document.body.removeEventListener('click', close)
})

watchEffect(() => {
  searchPool.value = buildSearchPool()
})

watch(show, (value) => {
  if (value) {
    document.body.addEventListener('click', close)
  } else {
    document.body.removeEventListener('click', close)
  }
})

watch(searchPool, (list) => {
  initFuse(list)
})
</script>

<style lang="scss" scoped>
.header-search {
  font-size: 0 !important;

  .search-icon {
    font-size: var(--admin-navbar-icon-size);
    vertical-align: middle;
    cursor: pointer;
  }

  .header-search-select {
    display: inline-block;
    width: 0;
    overflow: hidden;
    transition: width 0.2s;
    border-radius: 0;
    background: transparent;
    font-size: var(--admin-navbar-icon-size);
    vertical-align: middle;

    :deep(.el-input__inner) {
      padding-right: 0;
      padding-left: 0;
      border: 0;
      border-bottom: 1px solid var(--admin-border);
      border-radius: 0;
      box-shadow: none !important;
      vertical-align: middle;
    }
  }

  &.show {
    .header-search-select {
      width: 210px;
      margin-left: var(--admin-navbar-item-padding);
    }
  }
}
</style>
