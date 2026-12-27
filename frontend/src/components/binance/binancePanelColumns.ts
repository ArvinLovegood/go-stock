import { h } from 'vue'
import { NButton, NTag } from 'naive-ui'
import { fmtNum, fmtPx, fmtTime, pnlColor } from './binancePanelFormat'

export function createBinancePosColumns({ upColorMode, upColor, downColor, qtyDigits, closePosition }: any) {
  return [
  { title: '合约', key: 'symbol', width: 130, render: (r: any) => r.symbol },
  {
    title: '方向', key: 'positionSide', width: 70,
    render: (r: any) => {
      // 双向持仓 positionSide 直接 LONG/SHORT；单向持仓（BOTH）按持仓量正负判多空
      const long = r.positionSide === 'LONG' || (r.positionSide !== 'SHORT' && Number(r.positionAmt) >= 0)
      return h(NTag, { size: 'tiny', bordered: false, type: long ? (upColorMode.value ? 'error' : 'success') : (upColorMode.value ? 'success' : 'error') },
        { default: () => (long ? '多' : '空') })
    },
  },
  { title: '数量(币)', key: 'positionAmt', width: 100, render: (r: any) => fmtNum(Math.abs(Number(r.positionAmt)), qtyDigits(r.symbol)) },
  { title: '开仓均价', key: 'entryPrice', width: 100, render: (r: any) => fmtPx(r.entryPrice) },
  { title: '标记价格', key: 'markPrice', width: 100, render: (r: any) => fmtPx(r.markPrice) },
  {
    title: '未实现盈亏', key: 'unRealizedProfit', width: 120,
    render: (r: any) => {
      const v = Number(r.unRealizedProfit)
      // 保证金口径收益率 = 未实现盈亏 / (名义成本/杠杆)；成本 = |持仓量|×开仓均价
      const cost = Math.abs(Number(r.positionAmt)) * Number(r.entryPrice)
      const lever = Number(r.leverage) || 1
      const ratio = cost > 0 ? (v * Math.max(lever, 1) / cost) * 100 : 0
      const color = v > 0 ? upColor.value : v < 0 ? downColor.value : undefined
      return h('span', { style: { color, fontSize: '12px' } }, `${v >= 0 ? '+' : ''}${fmtNum(v, 2)} (${ratio.toFixed(2)}%)`)
    },
  },
  { title: '杠杆', key: 'leverage', width: 60, render: (r: any) => `${Number(r.leverage) || '--'}x` },
  { title: '保证金模式', key: 'marginType', width: 80, render: (r: any) => (r.marginType === 'cross' ? '全仓' : r.marginType === 'isolated' ? '逐仓' : r.marginType || '--') },
  { title: '名义价值', key: 'notional', width: 90, render: (r: any) => fmtNum(r.notional, 2) },
  { title: '强平价', key: 'liquidationPrice', width: 100, render: (r: any) => (Number(r.liquidationPrice) > 0 ? fmtPx(r.liquidationPrice) : '--') },
  {
    title: '操作', key: 'op', width: 80,
    render: (r: any) => h(NButton, {
      size: 'tiny', type: 'warning', quaternary: true,
      onClick: () => closePosition(r),
    }, { default: () => '市价平仓' }),
  },
  ]
}

const ORDER_STATUS_TEXT: Record<string, string> = {
  NEW: '待成交',
  PARTIALLY_FILLED: '部分成交',
  FILLED: '已成交',
  CANCELED: '已撤销',
  REJECTED: '已拒绝',
  EXPIRED: '已过期',
}
const ORDER_TYPE_TEXT: Record<string, string> = {
  LIMIT: '限价',
  MARKET: '市价',
  STOP_MARKET: '止损市价',
  TAKE_PROFIT_MARKET: '止盈市价',
}

function orderColumns(history: boolean, { upColor, downColor, qtyDigits, ordFillMap, orderLever }: any) {
  return [
  { title: '合约', key: 'symbol', width: 130, render: (r: any) => r.symbol },
  // 历史委托在合约后先展示每笔已实现盈亏（扣 USDT 手续费的净额）与收益率（fills 聚合，无明细时显示 --）
  ...(history
    ? [
        {
          title: '盈亏', key: 'pnl', width: 105,
          render: (r: any) => {
            const e = ordFillMap.value.get(String(r.orderId))
            if (!e || e.notional <= 0) return '--'
            const net = e.pnl - e.fee
            return h('span', { style: { color: pnlColor(net, upColor.value, downColor.value), fontWeight: 600 } },
              `${net >= 0 ? '+' : ''}${net.toFixed(4)}`)
          },
        },
        {
          title: '收益率', key: 'pnlRate', width: 90,
          render: (r: any) => {
            const e = ordFillMap.value.get(String(r.orderId))
            if (!e || e.notional <= 0) return '--'
            const net = e.pnl - e.fee
            // 保证金口径：净盈亏 / (名义价值/杠杆)，杠杆放大收益率
            const rate = (net * orderLever(r.symbol) / e.notional) * 100
            return h('span', { style: { color: pnlColor(rate, upColor.value, downColor.value) } },
              `${rate >= 0 ? '+' : ''}${rate.toFixed(2)}%`)
          },
        },
      ]
    : []),
  {
    title: '方向', key: 'side', width: 70,
    render: (r: any) => h(NTag, { size: 'tiny', bordered: false, type: String(r.side).toUpperCase() === 'BUY' ? 'error' : 'success' },
      { default: () => (String(r.side).toUpperCase() === 'BUY' ? '买入' : '卖出') }),
  },
  { title: '类型', key: 'type', width: 90, render: (r: any) => ORDER_TYPE_TEXT[String(r.type || '').toUpperCase()] || r.type },
  { title: '委托价', key: 'price', width: 90, render: (r: any) => (Number(r.price) > 0 ? fmtPx(r.price) : '市价') },
  { title: '触发价', key: 'stopPrice', width: 90, render: (r: any) => (Number(r.stopPrice) > 0 ? fmtPx(r.stopPrice) : '--') },
  { title: '数量(币)', key: 'origQty', width: 90, render: (r: any) => fmtNum(r.origQty, qtyDigits(r.symbol)) },
  { title: '已成交', key: 'executedQty', width: 90, render: (r: any) => fmtNum(r.executedQty, qtyDigits(r.symbol)) },
  { title: '成交均价', key: 'avgPrice', width: 90, render: (r: any) => (Number(r.avgPrice) > 0 ? fmtPx(r.avgPrice) : '--') },
  { title: '状态', key: 'status', width: 80, render: (r: any) => ORDER_STATUS_TEXT[String(r.status || '').toUpperCase()] || r.status },
  {
    title: '只减仓', key: 'reduceOnly', width: 70,
    render: (r: any) => (r.reduceOnly
      ? h(NTag, { size: 'tiny', bordered: false, type: 'warning' }, { default: () => '只减仓' })
      : '--'),
  },
  { title: '订单号', key: 'orderId', width: 110, ellipsis: true, render: (r: any) => String(r.orderId || '') },
  { title: '时间', key: 'updateTime', width: 110, render: (r: any) => fmtTime(r.updateTime) },
  ]
}

export function createBinanceOpenOrderColumns(ctx: any) {
  return [
    ...orderColumns(false, ctx),
    {
      title: '操作', key: 'op', width: 70,
      render: (r: any) => h(NButton, { size: 'tiny', quaternary: true, type: 'error', onClick: () => ctx.cancelOrder(r) },
        { default: () => '撤单' }),
    },
  ]
}

export function createBinanceHistoryOrderColumns(ctx: any) {
  return orderColumns(true, ctx)
}
