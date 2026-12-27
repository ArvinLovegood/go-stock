import { INTERVALS } from './constants'

const AI_ANALYSIS_PROMPT = `请基于我提供的数据快照，以资深A股操盘手的视角分析该标的，重点回答：
1. **位置研判**：当前价格处于什么位置（阶段高位/中继/低位），前期涨幅是否已充分调整、是否调整到位？结合均线系统、支撑压力位、量价关系和筹码结构说明依据。
2. **买入判断**：当前位置是否适合买入？给出明确结论（可买/观望/不可买）与理由，如果可买，给出理想的介入价格区间和触发条件。
3. **操作建议**：具体的操作计划——建议仓位比例、止损价位与止损逻辑、止盈目标区间、加仓/减仓的触发条件。
4. **风险提示**：主要风险点与证伪信号。

要求：
- 结论必须明确、可执行，不要模棱两可；数据不足的部分如实说明，不要编造。
- 直接输出 Markdown；最后一行注明「以上分析由 AI 生成，仅供参考，不构成投资建议」。`

/** 组装数据快照：基本信息 + 近30根K线 + 板块概念涨幅 + 持仓参数 */
export function buildKlineAiPrompt({
  code,
  name,
  activeKlt,
  adjustFlag,
  rows,
  industry,
  concepts,
  pctTextFor,
  costPrice,
  longEntryPrice,
  longStopLossPrice,
  longTakeProfitPrice,
}) {
  const kltLabel = (INTERVALS.find(it => it.klt === activeKlt) || {}).label || activeKlt
  const lines = []
  lines.push(`# 标的：${name}（${code}）`)
  lines.push(`- 分析周期：${kltLabel}${adjustFlag ? `（复权：${{ qfq: '前复权', hfq: '后复权', none: '不复权' }[adjustFlag] || adjustFlag}）` : ''}`)
  if (rows.length) {
    const last = rows[rows.length - 1]
    lines.push(`- 最新K线：${last.day} 开盘 ${last.open} 最高 ${last.high} 最低 ${last.low} 收盘 ${last.close} 涨跌幅 ${last.changePercent}% 成交量 ${last.volume}`)
  }
  if (rows.length) {
    lines.push('')
    lines.push('## 近30根K线（时间 开 高 低 收 涨跌幅% 成交量）')
    rows.slice(-30).forEach(r => {
      lines.push(`${r.day} ${r.open} ${r.high} ${r.low} ${r.close} ${r.changePercent} ${r.volume}`)
    })
  }
  const boardParts = []
  if (industry) boardParts.push(`${industry}${pctTextFor(industry).trim() || '（涨幅未知）'}`)
  concepts.forEach(c => boardParts.push(`${c}${pctTextFor(c).trim() || '（涨幅未知）'}`))
  if (boardParts.length) {
    lines.push('')
    lines.push('## 所属板块/概念（含当日涨跌幅）')
    lines.push(boardParts.join('、'))
  }
  const num = v => (v === undefined || v === null || v === '' ? null : Number(v))
  const cost = num(costPrice)
  const entry = num(longEntryPrice)
  const stop = num(longStopLossPrice)
  const tp = num(longTakeProfitPrice)
  if (cost != null || entry != null || stop != null || tp != null) {
    lines.push('')
    lines.push('## 我的持仓参考')
    if (entry != null) lines.push(`- 开仓价：${entry}`)
    if (cost != null) lines.push(`- 成本价：${cost}`)
    if (stop != null) lines.push(`- 当前止损价：${stop}`)
    if (tp != null) lines.push(`- 当前止盈价：${tp}`)
  }
  lines.push('')
  lines.push('## 分析请求')
  lines.push(AI_ANALYSIS_PROMPT)
  return lines.join('\n')
}
