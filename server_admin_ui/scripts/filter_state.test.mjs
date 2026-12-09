import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ref } from 'vue'

import {
  cloneFilterValue,
  estimatePrefixBumpEm,
  isDefaultAllLabel,
  isFilterFieldActive,
  isFilterValueEmpty,
  isFilterValueEqual,
  isSelectValueEmpty,
  isSelectValueEqual,
  isSelectValueUnfiltered,
  normalizeFilterPrefix,
  toCssQuoted,
  useActiveFilters,
} from '../src/shared/libs/filter_state.js'

test('isFilterValueEmpty keeps 0 / "0" active and treats blank/null/false/empty arrays as empty', () => {
  assert.equal(isFilterValueEmpty(null), true)
  assert.equal(isFilterValueEmpty(undefined), true)
  assert.equal(isFilterValueEmpty(false), true)
  assert.equal(isFilterValueEmpty(''), true)
  assert.equal(isFilterValueEmpty('   '), true)
  assert.equal(isFilterValueEmpty(Number.NaN), true)
  assert.equal(isFilterValueEmpty([]), true)
  assert.equal(isFilterValueEmpty(['', null, '  ']), true)

  assert.equal(isFilterValueEmpty(0), false)
  assert.equal(isFilterValueEmpty('0'), false)
  assert.equal(isFilterValueEmpty(true), false)
  assert.equal(isFilterValueEmpty('active'), false)
  assert.equal(isFilterValueEmpty([0]), false)
  assert.equal(isFilterValueEmpty(['claude']), false)
})

test('isFilterValueEqual compares strings/numbers cleanly and handles arrays', () => {
  assert.equal(isFilterValueEqual('', null), true)
  assert.equal(isFilterValueEqual(1, '1'), true)
  assert.equal(isFilterValueEqual(' 24 ', 24), true)
  assert.equal(isFilterValueEqual(0, ''), false)
  assert.equal(isFilterValueEqual(['a', 1], ['a', '1']), true)
  assert.equal(isFilterValueEqual(['a'], ['a', 'b']), false)
})

test('isFilterFieldActive highlights only deviations from page defaults and respects emptyEqualsDefault', () => {
  // 空默认值下 0 / '0' 合法生效(例如"未分组=0"、"禁用=0")
  assert.equal(isFilterFieldActive(0, ''), true)
  assert.equal(isFilterFieldActive('0', ''), true)
  assert.equal(isFilterFieldActive('', ''), false)
  assert.equal(isFilterFieldActive(null, ''), false)

  // 非空默认值(例如渠道默认仅看启用 '1', 默认 24 小时)
  assert.equal(isFilterFieldActive('1', '1'), false)
  assert.equal(isFilterFieldActive(1, '1'), false)
  assert.equal(isFilterFieldActive('0', '1'), true)
  assert.equal(isFilterFieldActive('', '1'), true)
  assert.equal(isFilterFieldActive('', '1', { emptyEqualsDefault: true }), false)
  assert.equal(isFilterFieldActive(24, 24), false)
  assert.equal(isFilterFieldActive(48, 24), true)
})

test('normalizeFilterPrefix & estimatePrefixBumpEm & isDefaultAllLabel handle Chinese and i18n labels', () => {
  assert.equal(normalizeFilterPrefix('全部状态'), '状态')
  assert.equal(normalizeFilterPrefix('状态：全部'), '状态')
  assert.equal(normalizeFilterPrefix('选择分组（可选）'), '分组')
  assert.equal(normalizeFilterPrefix('All Health'), 'Health')
  assert.equal(normalizeFilterPrefix('Filter by Provider'), 'Provider')
  assert.equal(normalizeFilterPrefix('Все статусы'), 'статусы')
  assert.equal(normalizeFilterPrefix('名称/邮箱/ID'), '')
  assert.equal(normalizeFilterPrefix('请输入完整的请求或会话追踪编号进行搜索'), '')

  assert.equal(estimatePrefixBumpEm(''), 0)
  assert.ok(estimatePrefixBumpEm('状态') > 2)
  assert.equal(toCssQuoted('状态:'), '"状态:"')

  assert.equal(isDefaultAllLabel('全部'), true)
  assert.equal(isDefaultAllLabel('状态：全部'), true)
  assert.equal(isDefaultAllLabel('仓库：全部仓库'), true)
  assert.equal(isDefaultAllLabel('收支: 不限'), true)
  assert.equal(isDefaultAllLabel('收支：收入'), false)
  assert.equal(isDefaultAllLabel('所有状态'), true)
  assert.equal(isDefaultAllLabel('不限'), true)
  assert.equal(isDefaultAllLabel('All Status'), true)
  assert.equal(isDefaultAllLabel('Все'), true)
  assert.equal(isDefaultAllLabel('自动禁用'), false)
  assert.equal(isDefaultAllLabel('Active'), false)
})

test('isSelectValueUnfiltered checks real option values before label heuristics', () => {
  // 合法业务名称以"全部"开头但带具体 ID -> 必须视为有效筛选, 不得漏高亮
  assert.equal(isSelectValueUnfiltered('named', '全部测试账号'), false)
  assert.equal(isSelectValueUnfiltered(42, '全部 VIP 分组'), false)
  assert.equal(isSelectValueUnfiltered('banned', '全部封禁/锁定'), false)
  assert.equal(isSelectValueUnfiltered(false, '禁用'), false)
  assert.equal(isSelectValueUnfiltered(0, '未分组'), false)
  assert.equal(isSelectValueEmpty(false), false)
  assert.equal(isSelectValueEqual(false, ''), false)

  // 空值、哨兵值与显式默认值 -> 视为未筛选
  assert.equal(isSelectValueUnfiltered('', '全部分组'), true)
  assert.equal(isSelectValueUnfiltered(null, '全部分组'), true)
  assert.equal(isSelectValueUnfiltered([], '全部分组'), true)
  assert.equal(isSelectValueUnfiltered('all', '全部进程'), true)
  assert.equal(isSelectValueUnfiltered('*', '全部方法'), true)
  assert.equal(isSelectValueUnfiltered(0, '全部分组'), true)
  assert.equal(isSelectValueUnfiltered(0, '仓库：全部仓库'), true)
  assert.equal(isSelectValueUnfiltered(-1, '全部 Token 分组'), true)
  assert.equal(isSelectValueUnfiltered(168, '7 天', '7 天'), true)
  assert.equal(isSelectValueUnfiltered(24, '24 小时', '7 天'), false)
})

test('date picker snapshots compare by time and do not alias mutable dates', () => {
  const dates = [new Date('2026-11-01T00:00:00Z'), new Date('2026-11-02T00:00:00Z')]
  const snapshot = cloneFilterValue(dates)
  assert.ok(snapshot[0] instanceof Date)
  assert.notEqual(snapshot[0], dates[0])
  assert.equal(isSelectValueEqual(dates, snapshot), true)
  assert.equal(isFilterValueEqual(dates, snapshot), true)
  dates[0].setUTCDate(3)
  assert.equal(snapshot[0].getUTCDate(), 1)
  assert.equal(isSelectValueEqual(dates, snapshot), false)
})

test('authoritative query snapshots remain pending until the actual query is applied', () => {
  const keyword = ref('')
  const submitted = ref('')
  const af = useActiveFilters(() => [
    { key: 'keyword', get: () => keyword.value, getApplied: () => submitted.value, manual: true },
  ])
  keyword.value = 'draft'
  assert.equal(af.fieldState('keyword'), 'pending')
  af.commitApplied()
  assert.equal(af.fieldState('keyword'), 'pending')
  submitted.value = 'draft'
  assert.equal(af.fieldState('keyword'), 'active')
  keyword.value = 'next draft'
  assert.equal(af.fieldState('keyword'), 'pending')
  assert.equal(af.activeItems.value[0].valueText, 'draft')
})

test('useActiveFilters tracks active/pending lifecycle, group counts, prefix style, and clearing', () => {
  const keyword = ref('')
  const status = ref('1')
  const groupId = ref('')
  const advError = ref('')
  const clearedKeys = []

  const af = useActiveFilters(
    () => [
      {
        key: 'keyword',
        label: '关键词',
        get: () => keyword.value,
        set: (v) => (keyword.value = v),
        defaultValue: '',
        manual: true,
      },
      {
        key: 'status',
        label: '状态',
        prefix: '状态',
        get: () => status.value,
        set: (v) => (status.value = v),
        defaultValue: '1',
        format: (v) => (v === '0' ? '禁用' : '启用'),
      },
      {
        key: 'groupId',
        label: '分组',
        prefix: '分组',
        get: () => groupId.value,
        set: (v) => (groupId.value = v),
        defaultValue: '',
        format: (v) => (v === 0 ? '未分组' : `#${v}`),
      },
      {
        key: 'advError',
        label: '错误码',
        group: 'advanced',
        get: () => advError.value,
        set: (v) => (advError.value = v),
        defaultValue: '',
      },
    ],
    {
      onRemove: (key) => clearedKeys.push(key),
    },
  )

  // 初始默认态不产生高亮
  assert.equal(af.activeCount.value, 0)
  assert.equal(af.pendingCount.value, 0)
  assert.equal(af.groupCount('advanced'), 0)
  assert.deepEqual(af.activeItems.value, [])
  assert.equal(af.fieldState('status'), 'idle')

  // 切换到非默认状态 + 选中 0 值(未分组) + 填写高级筛选
  status.value = '0'
  groupId.value = 0
  advError.value = '429'
  assert.equal(af.activeCount.value, 3)
  assert.equal(af.pendingCount.value, 0)
  assert.equal(af.groupCount('advanced'), 1)
  assert.equal(af.fieldState('groupId'), 'active')
  assert.equal(af.activeItems.value.find((i) => i.key === 'status')?.valueText, '禁用')
  assert.equal(af.activeItems.value.find((i) => i.key === 'groupId')?.valueText, '未分组')

  const statusBind = af.fieldBind('status')
  assert.equal(statusBind['data-filter-state'], 'active')
  assert.equal(statusBind.class, 'is-filter-active')
  assert.equal(statusBind.style['--filter-prefix-label'], '"状态:"')
  assert.ok(statusBind.style['--filter-prefix-bump'])

  // 手动搜索框首次输入 -> 待应用(pending), 不提前弹出 chip 避免表格跳动
  keyword.value = 'claude'
  assert.equal(af.fieldState('keyword'), 'pending')
  assert.equal(af.pendingCount.value, 1)
  assert.equal(af.activeCount.value, 4)
  assert.equal(af.fieldClass('keyword'), 'is-filter-pending')
  assert.equal(af.activeItems.value.some((i) => i.key === 'keyword'), false)

  // 点击搜索提交快照 -> 转为 active 并出现在 Chips 中
  af.commitApplied()
  assert.equal(af.fieldState('keyword'), 'active')
  assert.equal(af.pendingCount.value, 0)
  assert.equal(af.activeCount.value, 4)
  assert.equal(af.fieldClass('keyword'), 'is-filter-active')
  assert.equal(af.activeItems.value.find((i) => i.key === 'keyword')?.pending, false)

  // 已生效后修改输入框但尚未点搜索 -> 控件与对应 Chip 同时标 pending
  keyword.value = ''
  assert.equal(af.fieldState('keyword'), 'pending')
  assert.equal(af.pendingCount.value, 1)
  assert.equal(af.activeItems.value.find((i) => i.key === 'keyword')?.pending, true)

  // 点击单个 chip 删除 -> 恢复默认值、提交快照并触发 onRemove 回调
  af.clearField('keyword')
  assert.equal(af.fieldState('keyword'), 'idle')
  assert.equal(af.pendingCount.value, 0)
  assert.deepEqual(clearedKeys, ['keyword'])

  // 全部清除 -> 所有字段回到默认值(含 status -> '1')
  af.clearAll()
  assert.equal(status.value, '1')
  assert.equal(groupId.value, '')
  assert.equal(advError.value, '')
  assert.equal(af.activeCount.value, 0)
  assert.deepEqual(af.activeItems.value, [])
})
