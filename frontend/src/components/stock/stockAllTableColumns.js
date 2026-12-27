import { h } from 'vue'
import { NButton, NDropdown, NTag, NText } from 'naive-ui'

// 「全部」标签页表格列。render 闭包在渲染时读取 ref，行情刷新不需要重建列定义。
export function createAllTableColumns({
  openUnusualProfile,
  codeToGroupNames,
  codeToConceptNames,
  updateTab,
  holderInfoMap,
  holderNumText,
  holderRatioType,
  holderDateText,
  data,
  showLightweightKline,
  showFenshi,
  showTransactionDetail,
  aiCheckStock,
  setGroupOptions,
  renderSetGroupLabel,
  handleSetGroupSelect,
  setConceptOptions,
  renderSetConceptLabel,
  handleSetConceptSelect,
  getRowMoreOptions,
  handleMoreSelect,
}) {
  return [
  {
    title: '名称/代码', key: '股票名称', width: 150,
    sorter: (a, b) => String(a['股票名称']).localeCompare(String(b['股票名称'])),
    render(row) {
      return h('div', { style: 'display:flex; flex-direction:column; line-height:1.3;' }, [
        // 名称可点击：打开该股近 N 日的异动分布与多空趋势
        h('span', {
          style: {
            color: row.type ? undefined : 'var(--n-color-target, #549EC8)',
            cursor: 'pointer',
            textDecoration: 'underline dotted',
          },
          title: '点击查看该股异动分布与多空趋势',
          onClick: (e) => { e.stopPropagation(); openUnusualProfile(row) },
        }, [h(NText, { type: row.type, strong: true }, { default: () => row['股票名称'] })]),
        h(NTag, { size: 'small', bordered: false, type: 'info' }, { default: () => row['股票代码'] })
      ])
    }
  },
  {
    title: '分组', key: 'groups', width: 140,
    // 排序按分组名拼接（无分组排最后）
    sorter: (a, b) => {
      const ga = (codeToGroupNames.value.get(a['股票代码']) || []).map(g => g.name).join(',')
      const gb = (codeToGroupNames.value.get(b['股票代码']) || []).map(g => g.name).join(',')
      if (!ga && !gb) return 0
      if (!ga) return 1
      if (!gb) return -1
      return ga.localeCompare(gb)
    },
    render(row) {
      const groups = codeToGroupNames.value.get(row['股票代码']) || []
      if (groups.length === 0) {
        return h(NText, { depth: 3, style: 'font-size:12px;' }, { default: () => '—' })
      }
      // 点击具体分组名跳转到对应分组页签
      return h('div', { style: 'display:flex; flex-wrap:wrap; gap:2px;' },
        groups.map(g => h(NTag, {
          size: 'small', bordered: false, type: 'success',
          style: 'cursor:pointer;',
          onClick: () => updateTab(String(g.id))
        }, { default: () => g.name }))
      )
    }
  },
  {
    title: '概念', key: 'concepts', width: 140,
    // 排序按概念名拼接（无概念排最后）
    sorter: (a, b) => {
      const ca = (codeToConceptNames.value.get(a['股票代码']) || []).map(c => c.name).join(',')
      const cb = (codeToConceptNames.value.get(b['股票代码']) || []).map(c => c.name).join(',')
      if (!ca && !cb) return 0
      if (!ca) return 1
      if (!cb) return -1
      return ca.localeCompare(cb)
    },
    render(row) {
      const concepts = codeToConceptNames.value.get(row['股票代码']) || []
      if (concepts.length === 0) {
        return h(NText, { depth: 3, style: 'font-size:12px;' }, { default: () => '—' })
      }
      // 仅展示，不可点击跳转（概念无页签）
      return h('div', { style: 'display:flex; flex-wrap:wrap; gap:2px;' },
        concepts.map(c => h(NTag, { size: 'small', bordered: false, type: 'info' }, { default: () => c.name }))
      )
    }
  },
  {
    title: '当前价', key: '当前价格', width: 110,
    sorter: (a, b) => Number(a['当前价格']) - Number(b['当前价格']),
    render(row) {
      const children = [h(NText, { type: row.type }, { default: () => Number(row['当前价格']).toFixed(2) })]
      if (row['盘前盘后'] > 0) {
        children.push(h('div', { style: 'font-size:12px;' },
          `${row['盘前盘后']} ${row['盘前盘后涨跌幅']}%`))
      }
      return h('div', { style: 'display:flex; flex-direction:column;' }, children)
    }
  },
  {
    title: '涨跌幅', key: 'changePercent', width: 90,
    sorter: (a, b) => Number(a.changePercent) - Number(b.changePercent),
    defaultSortOrder: 'descend',
    render(row) {
      const sign = row.changePercent >= 0 ? '+' : ''
      return h(NText, { type: row.type }, { default: () => `${sign}${Number(row.changePercent).toFixed(3)}%` })
    }
  },
  {
    title: '量比', key: '量比', width: 80,
    sorter: (a, b) => Number(a['量比'] || 0) - Number(b['量比'] || 0),
    render(row) {
      const v = Number(row['量比'])
      // 港股/美股/北交所无该字段；停牌或集合竞价前为 0，均不展示
      if (!v || Number.isNaN(v)) {
        return h(NText, { depth: 3, style: 'font-size:12px;' }, { default: () => '—' })
      }
      // >1 放量（红），<1 缩量（绿），便于快速识别是否放量
      return h(NText, { type: v >= 1 ? 'error' : 'success' }, { default: () => v.toFixed(2) })
    }
  },
  {
    title: '股东户数', key: 'holderNum', width: 150,
    sorter: (a, b) => Number(holderInfoMap.value[a['股票代码']]?.HOLDER_TOTAL_NUM || 0) - Number(holderInfoMap.value[b['股票代码']]?.HOLDER_TOTAL_NUM || 0),
    render(row) {
      const item = holderInfoMap.value[row['股票代码']]
      if (!item) {
        return h(NText, { depth: 3, style: 'font-size:12px;' }, { default: () => '—' })
      }
      const ratio = Number(item.TOTAL_NUM_RATIO)
      const line1 = [
        h(NText, { style: 'font-size:12px;' }, { default: () => holderNumText(item) })
      ]
      if (isFinite(ratio) && ratio !== 0) {
        line1.push(h(NText, { type: holderRatioType(item), style: 'font-size:12px; margin-left:4px;' },
          { default: () => `${ratio >= 0 ? '+' : ''}${ratio.toFixed(2)}%` }))
      }
      const children = [h('div', { style: 'display:flex; align-items:center;' }, line1)]
      if (item.HOLD_FOCUS) {
        children.push(h('div', { style: 'font-size:12px; color:var(--n-text-color-disabled, #888);' },
          `${item.HOLD_FOCUS} (${holderDateText(item)}报告期)`))
      }
      return h('div', { style: 'line-height:1.4;' }, children)
    }
  },
  {
    title: '最高/最低', key: '今日最高价', width: 160,
    sorter: (a, b) => Number(a['今日最高价']) - Number(b['今日最高价']),
    render(row) {
      return h('div', { style: 'font-size:12px; line-height:1.4;' }, [
        h('div', null, `高 ${row['今日最高价']} (${row.highRate}%)`),
        h('div', null, `低 ${row['今日最低价']} (${row.lowRate}%)`)
      ])
    }
  },
  {
    title: '昨收/今开', key: '昨日收盘价', width: 120,
    sorter: (a, b) => Number(a['昨日收盘价']) - Number(b['昨日收盘价']),
    render(row) {
      return h('div', { style: 'font-size:12px; line-height:1.4;' }, [
        h('div', null, `昨收 ${row['昨日收盘价']}`),
        h('div', null, `今开 ${row['今日开盘价']}`)
      ])
    }
  },
  {
    title: '时间', key: '日期', width: 140,
    sorter: (a, b) => String(a['日期'] + ' ' + a['时间']).localeCompare(String(b['日期'] + ' ' + b['时间'])),
    render(row) {
      return h('div', { style: 'font-size:12px;' }, `${row['日期']} ${row['时间']}`)
    }
  },
  {
    title: '操作', key: 'actions', width: 350, fixed: 'right',
    render(row) {
      // 常用操作外置（盘面查看 + 分组管理），低频操作收纳进「更多」下拉，与卡片视图同思路
      const btns = [
        h(NButton, { size: 'tiny', type: 'primary', secondary: true, onClick: () => showLightweightKline(row['股票代码'], row['股票名称']) }, { default: () => '多周期' }),
        h(NButton, { size: 'tiny', type: 'error', secondary: true, style: 'margin-left:4px;', onClick: () => showFenshi(row['股票代码'], row['股票名称'], row.changePercent) }, { default: () => '分时' }),
        h(NButton, { size: 'tiny', type: 'info', secondary: true, style: 'margin-left:4px;', onClick: () => showTransactionDetail(row['股票代码'], row['股票名称']) }, { default: () => '成交明细' }),
      ]
      if (data.openAiEnable) {
        btns.push(h(NButton, { size: 'tiny', type: 'warning', secondary: true, style: 'margin-left:4px;', onClick: () => aiCheckStock(row['股票名称'], row['股票代码']) }, { default: () => 'AI分析' }))
      }
      btns.push(
        // 设置分组下拉：复用统一的 options/renderLabel/onSelect，支持新建分组 + 切换（加入/移出）
        h(NDropdown, {
          trigger: 'click', options: setGroupOptions.value,
          menuProps: () => ({ style: 'max-height:300px; overflow-y:auto;' }),
          renderLabel: (option) => renderSetGroupLabel(option, row['股票代码']),
          onSelect: (groupId) => handleSetGroupSelect(groupId, row['股票代码'], row['股票名称'])
        }, {
          default: () => h(NButton, { size: 'tiny', type: 'warning', tertiary: true, style: 'margin-left:4px;' }, { default: () => '分组' })
        }),
        // 设置概念下拉：与设置分组一致，支持新建概念 + 切换（加入/移出），概念不产生页签
        h(NDropdown, {
          trigger: 'click', options: setConceptOptions.value,
          menuProps: () => ({ style: 'max-height:300px; overflow-y:auto;' }),
          renderLabel: (option) => renderSetConceptLabel(option, row['股票代码']),
          onSelect: (conceptId) => handleSetConceptSelect(conceptId, row['股票代码'], row['股票名称'])
        }, {
          default: () => h(NButton, { size: 'tiny', type: 'info', tertiary: true, style: 'margin-left:4px;' }, { default: () => '概念' })
        }),
        h(NDropdown, {
          trigger: 'click', options: getRowMoreOptions(row),
          menuProps: () => ({ style: 'max-height:300px; overflow-y:auto;' }),
          onSelect: (key) => handleMoreSelect(key, row)
        }, {
          default: () => h(NButton, { size: 'tiny', quaternary: true, style: 'margin-left:4px;' }, { default: () => '更多▾' })
        })
      )
      return h('div', { style: 'display:flex; flex-wrap:wrap; gap:4px; align-items:center;' }, btns)
    }
  }
  ]
}
