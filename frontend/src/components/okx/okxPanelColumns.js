import { h } from 'vue'
import { NButton, NTag } from 'naive-ui'
import { fmtNum, fmtPx, pnlColor } from './okxPanelFormat'

export function createOkxPosColumns({
  upColorMode,
  upColor,
  downColor,
  posTpslMap,
  closePosition,
}) {
  return [
    { title: '合约', key: 'instId', width: 150, render: (r) => r.instId },
    {
      title: '方向', key: 'posSide', width: 80,
      render: (r) => {
        const long = r.posSide === 'long' || (r.posSide === 'net' && Number(r.pos) >= 0)
        return h(NTag, { size: 'tiny', bordered: false, type: long ? (upColorMode.value ? 'error' : 'success') : (upColorMode.value ? 'success' : 'error') },
          { default: () => (r.posSide === 'net' ? (long ? '多' : '空') : long ? '开多' : '开空') })
      },
    },
    { title: '数量(张)', key: 'pos', width: 90, render: (r) => fmtNum(Math.abs(Number(r.pos)), 4) },
    { title: '开仓均价', key: 'avgPx', width: 100, render: (r) => fmtPx(r.avgPx) },
    { title: '标记价格', key: 'markPx', width: 100, render: (r) => fmtPx(r.markPx) },
    {
      title: '未实现盈亏', key: 'upl', width: 110,
      render: (r) => {
        const v = Number(r.upl)
        const color = v > 0 ? upColor.value : v < 0 ? downColor.value : undefined
        return h('span', { style: { color, fontSize: '12px' } }, `${v >= 0 ? '+' : ''}${fmtNum(v, 2)} (${(Number(r.uplRatio) * 100).toFixed(2)}%)`)
      },
    },
    { title: '杠杆', key: 'lever', width: 60, render: (r) => `${r.lever || '--'}x` },
    { title: '保证金', key: 'margin', width: 90, render: (r) => fmtNum(r.margin, 2) },
    { title: '强平价', key: 'liqPx', width: 100, render: (r) => (r.liqPx ? fmtPx(r.liqPx) : '--') },
    {
      title: '止盈止损', key: 'tpsl', width: 185,
      render: (r) => {
        const v = posTpslMap.value.get(`${r.instId}|${r.posSide}`)
        if (!v) {
          return h('span', { style: { fontSize: '11px', color: '#999' }, title: '未开启止盈止损、或波动率数据暂不可用' }, '未开启/暂不可用')
        }
        const f = (n, d = 1) => Number(n).toFixed(d)
        const px = (n) => (n > 0 ? ` 价${fmtPx(n)}` : '')
        const lines = [
          h('div', { style: { fontSize: '10px', color: '#999', marginBottom: '1px' } },
            `现 ${f(v.roi)}% · ${v.mode === 'vol' ? '波动率' : '固定'}口径`),
        ]
        if (v.hasTp) {
          lines.push(h('div', { style: { fontSize: '11px', color: upColor.value } }, `TP ${f(v.tpLine)}% 差${f(v.distTp)}%${px(v.tpPx)}`))
        } else {
          lines.push(h('div', { style: { fontSize: '11px', color: '#999' } }, 'TP 未启用'))
        }
        if (v.hasSl) {
          lines.push(h('div', { style: { fontSize: '11px', color: downColor.value } }, `SL ${f(v.slLine)}% 差${f(v.distSl)}%${px(v.slPx)}`))
        } else {
          lines.push(h('div', { style: { fontSize: '11px', color: '#999' } }, 'SL 未启用'))
        }
        if (v.trailArmed) {
          lines.push(h('div', { style: { fontSize: '11px', color: '#f0a020' } }, `移动止盈 ${f(v.trailLine)}%`))
        }
        return h('div', { title: '账户口径（保证金收益率）· 差 = 距触发还需的收益率百分点' }, lines)
      },
    },
    {
      title: '操作', key: 'op', width: 80,
      render: (r) => h(NButton, {
        size: 'tiny', type: 'warning', quaternary: true,
        onClick: () => closePosition(r),
      }, { default: () => '市价平仓' }),
    },
  ]
}

function createOrderColumns(history, { upColor, downColor, orderPnlOf, orderLever }) {
  return [
    { title: '合约', key: 'instId', width: 150, render: (r) => r.instId },
    ...(history
      ? [
          {
            title: '盈亏', key: 'pnl', width: 105,
            render: (r) => {
              const e = orderPnlOf(r)
              if (!e) return '--'
              return h('span', { style: { color: pnlColor(e.pnl, upColor.value, downColor.value), fontWeight: 600 } },
                `${e.pnl >= 0 ? '+' : ''}${e.pnl.toFixed(4)}`)
            },
          },
          {
            title: '收益率', key: 'pnlRate', width: 90,
            render: (r) => {
              const e = orderPnlOf(r)
              if (!e) return '--'
              const lever = orderLever(r)
              const rate = (e.pnl * lever / e.notional) * 100
              return h('span', { style: { color: pnlColor(rate, upColor.value, downColor.value) }, title: `杠杆 ${lever}x · 收益率 = 净盈亏 / (名义价值/杠杆)` },
                `${rate >= 0 ? '+' : ''}${rate.toFixed(2)}%`)
            },
          },
        ]
      : []),
    {
      title: '方向', key: 'side', width: 70,
      render: (r) => h(NTag, { size: 'tiny', bordered: false, type: r.side === 'buy' ? 'error' : 'success' },
        { default: () => (r.side === 'buy' ? '买入' : '卖出') }),
    },
    { title: '类型', key: 'ordType', width: 70, render: (r) => (r.ordType === 'market' ? '市价' : '限价') },
    { title: '价格', key: 'px', width: 100, render: (r) => (r.px ? fmtPx(r.px) : '市价') },
    { title: '数量', key: 'sz', width: 90, render: (r) => fmtNum(r.sz, 4) },
    {
      title: history ? '状态' : '成交',
      key: 'state', width: history ? 80 : 100,
      render: (r) => {
        if (!history) return `${fmtNum(r.accFillSz, 4)}/${fmtNum(r.sz, 4)}`
        const m = { live: '待成交', partially_filled: '部分成交', filled: '已成交', canceled: '已撤销' }
        return m[r.state] || r.state
      },
    },
    {
      title: '时间', key: 'cTime', width: 100,
      render: (r) => {
        const n = Number(r.cTime)
        if (!n) return '--'
        const d = new Date(n)
        const p = (x) => String(x).padStart(2, '0')
        return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
      },
    },
  ]
}

export function createOkxOpenOrderColumns(opts) {
  return [
    ...createOrderColumns(false, opts),
    {
      title: '操作', key: 'op', width: 70,
      render: (r) => h(NButton, { size: 'tiny', quaternary: true, type: 'error', onClick: () => opts.cancelOrder(r) },
        { default: () => '撤单' }),
    },
  ]
}

export function createOkxHistoryOrderColumns(opts) {
  return createOrderColumns(true, opts)
}

export function createOkxTrendScanColumns({ upColor, downColor, isInPool, addInstToPool }) {
  return [
    { title: '品种', key: 'instId', width: 150, render: (r) => h('b', null, { default: () => r.instId }) },
    {
      title: '趋势分', key: 'score', width: 80,
      render: (r) => h(NTag,
        { type: r.score >= 5 ? 'error' : r.score >= 4 ? 'warning' : 'default', size: 'small', bordered: false },
        { default: () => `${r.score}/5` }),
    },
    { title: '现价', key: 'close', width: 110, render: (r) => fmtPx(r.close) },
    {
      title: '单根涨跌', key: 'pct', width: 90,
      render: (r) => h('span', { style: `color:${r.pct >= 0 ? upColor.value : downColor.value}` },
        { default: () => `${r.pct >= 0 ? '+' : ''}${(r.pct * 100).toFixed(2)}%` }),
    },
    { title: 'ADX', key: 'adx', width: 70, render: (r) => (r.adx != null ? r.adx.toFixed(1) : '—') },
    { title: '距20期高', key: 'roomToHigh', width: 90, render: (r) => (r.roomToHigh != null ? `+${(r.roomToHigh * 100).toFixed(1)}%` : '—') },
    {
      title: '操作', key: 'op', width: 86,
      render: (r) => {
        if (isInPool(r.instId)) {
          return h(NButton, { size: 'tiny', quaternary: true, disabled: true }, { default: () => '已入池' })
        }
        return h(NButton, {
          size: 'tiny', quaternary: true, type: 'primary',
          onClick: (e) => {
            e.stopPropagation()
            addInstToPool(r.instId)
          },
        }, { default: () => '+ 监控' })
      },
    },
  ]
}
