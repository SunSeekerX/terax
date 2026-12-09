export function catalogFacetScopeKey(scope = {}) {
  return JSON.stringify([
    String(scope.category || '').trim(),
    String(scope.moddedOnly ?? '').trim(),
    String(scope.keyword || '').trim(),
  ])
}

export function createCatalogFacetState(scope = {}, requestId = 0, status = 'idle') {
  return {
    scopeKey: catalogFacetScopeKey(scope),
    requestId,
    status,
    total: null,
    moddedTotal: null,
    kinds: { base: null, variant: null, mod: null },
    categories: null,
    brands: [],
    architectures: [],
    releaseYears: [],
  }
}

export function catalogFacetsForScope(state, scope) {
  return state.scopeKey === catalogFacetScopeKey(scope) ? state : createCatalogFacetState(scope)
}

function countOrUnknown(value) {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null
}

export function settleCatalogFacetRequest(current, request, { data, error } = {}) {
  if (current.requestId !== request.requestId || current.scopeKey !== request.scopeKey) return current
  if (error || !data || !Array.isArray(data.categories)) {
    return { ...request, status: error?.name === 'AbortError' ? 'idle' : 'error' }
  }
  return {
    ...request,
    status: 'ready',
    total: countOrUnknown(data.total),
    moddedTotal: countOrUnknown(data.moddedTotal),
    kinds: {
      base: countOrUnknown(data.kinds?.base),
      variant: countOrUnknown(data.kinds?.variant),
      mod: countOrUnknown(data.kinds?.mod),
    },
    categories: data.categories,
    brands: data.brands || [],
    architectures: data.architectures || [],
    releaseYears: data.releaseYears || [],
  }
}

export function summarizeCatalogFacetCategories(facets) {
  if (facets?.status !== 'ready' || !Array.isArray(facets.categories)) return null
  const byCat = Object.create(null)
  let total = 0
  for (const bucket of facets.categories) {
    const count = countOrUnknown(bucket.count)
    if (!bucket.value || count === null) return null
    byCat[bucket.value] = (byCat[bucket.value] || 0) + count
    total += count
  }
  return { byCat, total, moddedTotal: countOrUnknown(facets.moddedTotal) }
}

export function catalogScopeCount(counts, scopeKey, groups) {
  if (!counts) return null
  if (!scopeKey) return counts.total
  if (scopeKey === '__mod__') return counts.moddedTotal
  const group = groups[scopeKey]
  return group
    ? group.members.reduce((sum, key) => sum + (counts.byCat[key] || 0), 0)
    : counts.byCat[scopeKey] || 0
}

export function formatFacetCount(value) {
  return countOrUnknown(value) === null ? '—' : value.toLocaleString('en-US')
}
