import assert from 'node:assert/strict'
import { test } from 'node:test'

import { CATEGORY_GROUP_SCOPE_MAP } from '../src/client/catalog_columns.js'
import {
  catalogFacetScopeKey,
  catalogFacetsForScope,
  catalogScopeCount,
  createCatalogFacetState,
  formatFacetCount,
  settleCatalogFacetRequest,
  summarizeCatalogFacetCategories,
} from '../src/client/catalog_facets.js'

function response(categories = [], moddedTotal = 0) {
  const total = categories.reduce((sum, bucket) => sum + bucket.count, 0)
  return {
    total,
    moddedTotal,
    kinds: { base: total - moddedTotal, variant: 0, mod: moddedTotal },
    categories,
    brands: [{ value: 'example', count: total }],
    architectures: [],
    releaseYears: [],
  }
}

function visibleCount(state, scope, category = '') {
  const counts = summarizeCatalogFacetCategories(catalogFacetsForScope(state, scope))
  return formatFacetCount(catalogScopeCount(counts, category, CATEGORY_GROUP_SCOPE_MAP))
}

test('unknown, pending and failed statistics stay distinct from a successful zero result', () => {
  const scope = { category: 'gpu', keyword: 'absent' }
  const idle = createCatalogFacetState(scope)
  const request = createCatalogFacetState(scope, 1, 'loading')
  const failed = settleCatalogFacetRequest(request, request, { error: new Error('unavailable') })
  for (const state of [idle, request, failed]) {
    assert.equal(visibleCount(state, scope), '—')
    assert.equal(visibleCount(state, scope, 'gpu'), '—')
    assert.equal(visibleCount(state, scope, '__mod__'), '—')
    assert.equal(formatFacetCount(state.kinds.base), '—')
  }
  assert.equal(failed.status, 'error')
  const empty = settleCatalogFacetRequest(request, request, { data: response() })
  assert.equal(empty.status, 'ready')
  assert.equal(visibleCount(empty, scope), '0')
  assert.equal(visibleCount(empty, scope, 'gpu'), '0')
  assert.equal(visibleCount(empty, scope, '__mod__'), '0')
  assert.equal(formatFacetCount(empty.kinds.base), '0')
})

test('successful statistics are visible only for the matching keyword, category and mod scope', () => {
  const scope = { category: 'gpu', moddedOnly: '', keyword: '4090' }
  const request = createCatalogFacetState(scope, 1, 'loading')
  const ready = settleCatalogFacetRequest(request, request, {
    data: response([{ value: 'desktop_gpu', count: 4 }], 1),
  })
  assert.equal(visibleCount(ready, scope), '4')
  for (const changed of [
    { ...scope, keyword: 'V100' },
    { ...scope, category: 'cpu' },
    { ...scope, moddedOnly: 'true' },
  ]) {
    const visible = catalogFacetsForScope(ready, changed)
    assert.equal(visibleCount(ready, changed), '—')
    assert.equal(visible.categories, null)
    assert.deepEqual(visible.brands, [])
    assert.equal(visible.status, 'idle')
  }
  assert.equal(catalogFacetScopeKey(scope), catalogFacetScopeKey({ ...scope, keyword: ' 4090 ' }))
})

test('a failed new search cannot reuse an earlier zero or nonzero search snapshot', () => {
  const oldScope = { category: 'gpu', keyword: 'old' }
  const newScope = { category: 'gpu', keyword: 'new' }
  for (const categories of [[], [{ value: 'desktop_gpu', count: 12 }]]) {
    const previous = createCatalogFacetState(oldScope, 1, 'loading')
    const ready = settleCatalogFacetRequest(previous, previous, { data: response(categories) })
    assert.equal(visibleCount(ready, newScope), '—', 'keyword changes invalidate counts before the debounce ends')
    const current = createCatalogFacetState(newScope, 2, 'loading')
    const failed = settleCatalogFacetRequest(current, current, { error: new Error('503') })
    assert.equal(visibleCount(failed, newScope), '—')
    assert.equal(failed.status, 'error')
    assert.equal(failed.categories, null)
  }
})

test('late success, failure and abort from older requests cannot change the current snapshot', async () => {
  const oldScope = { keyword: '4090' }
  const scope = { keyword: 'V100' }
  const oldRequest = createCatalogFacetState(oldScope, 1, 'loading')
  let finishOld
  const pendingOld = new Promise((resolve) => { finishOld = resolve })
  let state = oldRequest
  const oldWork = pendingOld.then((data) => {
    state = settleCatalogFacetRequest(state, oldRequest, { data })
  })
  const request = createCatalogFacetState(scope, 2, 'loading')
  state = request
  state = settleCatalogFacetRequest(state, request, { data: response([{ value: 'ai_gpu', count: 3 }]) })
  const current = state
  finishOld(response([{ value: 'desktop_gpu', count: 99 }]))
  await oldWork
  assert.equal(state, current)
  for (const error of [new Error('failed'), Object.assign(new Error('cancelled'), { name: 'AbortError' })]) {
    state = settleCatalogFacetRequest(state, oldRequest, { error })
    assert.equal(state, current)
  }
  assert.equal(visibleCount(state, scope), '3')
})

test('same-scope retry rejects older completions and accepts fresh zero counts', () => {
  const scope = { keyword: '4090', moddedOnly: 'true' }
  const first = createCatalogFacetState(scope, 1, 'loading')
  const failed = settleCatalogFacetRequest(first, first, { error: new Error('failed') })
  assert.equal(failed.status, 'error')
  const retry = createCatalogFacetState(scope, 2, 'loading')
  assert.equal(settleCatalogFacetRequest(retry, first, { data: response([{ value: 'gpu', count: 30 }]) }), retry)
  const ready = settleCatalogFacetRequest(retry, retry, { data: response() })
  assert.equal(visibleCount(ready, scope), '0')
  assert.equal(ready.status, 'ready')
})

test('a current abort or missing response leaves counts unknown', () => {
  const scope = { keyword: 'V100' }
  const request = createCatalogFacetState(scope, 1, 'loading')
  const cancelled = settleCatalogFacetRequest(request, request, {
    error: Object.assign(new Error('cancelled'), { name: 'AbortError' }),
  })
  assert.equal(cancelled.status, 'idle')
  assert.equal(visibleCount(cancelled, scope), '—')
  for (const data of [null, {}, { categories: null }]) {
    const failed = settleCatalogFacetRequest(request, request, { data })
    assert.equal(failed.status, 'error')
    assert.equal(visibleCount(failed, scope), '—')
  }
})

test('ready category totals include legacy members and retain the independent modded count', () => {
  const scope = { category: '', moddedOnly: 'true', keyword: '4090' }
  const request = createCatalogFacetState(scope, 1, 'loading')
  const ready = settleCatalogFacetRequest(request, request, {
    data: response([
      { value: 'desktop_gpu', count: 10 },
      { value: 'gpu', count: 3 },
      { value: 'desktop_cpu', count: 2 },
    ], 4),
  })
  assert.equal(visibleCount(ready, scope), '15')
  assert.equal(visibleCount(ready, scope, 'gpu'), '13')
  assert.equal(visibleCount(ready, scope, '__mod__'), '4')
  assert.equal(visibleCount(ready, scope, 'monitor'), '0')
})
