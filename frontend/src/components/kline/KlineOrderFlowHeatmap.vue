<script setup>
import { NModal } from 'naive-ui'
import { formatVolumeCn } from './format'

defineProps({
  show: { type: Boolean, default: false },
  data: { type: Object, default: null },
})

defineEmits(['update:show'])

const AUCTION_OPEN_IDX = 0

function isAuctionSlot(idx, slots) {
  return idx === AUCTION_OPEN_IDX || idx === (slots?.length || 0) - 1
}
function auctionStyle(amount, max) {
  if (!amount || !max) return {}
  const alpha = Math.min(0.7, 0.1 + (amount / max) * 0.6)
  return { background: `rgba(148, 163, 184, ${alpha.toFixed(2)})` }
}
function cellStyle(v, maxAbs) {
  if (!v || !maxAbs) return {}
  const alpha = Math.min(0.85, 0.12 + (Math.abs(v) / maxAbs) * 0.73)
  return { background: v > 0 ? `rgba(239, 68, 68, ${alpha.toFixed(2)})` : `rgba(34, 197, 94, ${alpha.toFixed(2)})` }
}
</script>

<template>
  <NModal :show="show" @update:show="v => $emit('update:show', v)" title="订单流时段热力图（净 Delta）" style="width: 1080px" preset="card">
    <div v-if="data" class="of-heatmap">
      <div
        class="of-heatmap__grid"
        :style="{ gridTemplateColumns: `72px repeat(${data.slots.length + 1}, 1fr)` }"
      >
        <span class="of-heatmap__cell of-heatmap__cell--head">日期</span>
        <span v-for="s in data.slots" :key="s" class="of-heatmap__cell of-heatmap__cell--head">{{ s }}</span>
        <span class="of-heatmap__cell of-heatmap__cell--head">净量</span>
        <template v-for="row in data.rows" :key="row.date">
          <span class="of-heatmap__cell of-heatmap__cell--date">{{ row.date }}</span>
          <span
            v-for="(v, idx) in row.cells"
            :key="idx"
            class="of-heatmap__cell"
            :style="isAuctionSlot(idx, data.slots)
              ? auctionStyle(row.slotAmounts[idx], data.maxAuction)
              : cellStyle(v, data.maxAbs)"
            :title="isAuctionSlot(idx, data.slots)
              ? `${row.date} ${data.slots[idx]} 竞价成交额 ${formatVolumeCn(row.slotAmounts[idx])}元（撮合成交无主动方向）`
              : `${row.date} ${data.slots[idx]} 净Delta ${formatVolumeCn(v)}股 ≈ ${formatVolumeCn(row.avgPrices[idx] * Math.abs(v))}元`"
          >{{ isAuctionSlot(idx, data.slots)
            ? (row.slotAmounts[idx] > 0 ? formatVolumeCn(row.slotAmounts[idx]) : '')
            : (v !== 0 ? formatVolumeCn(v / 100) + '手' : '') }}</span>
          <span
            class="of-heatmap__cell of-heatmap__cell--total"
            :style="cellStyle(row.total, data.maxAbs)"
            :title="`${row.date} 当日净量 ${formatVolumeCn(row.total)}股 ≈ ${formatVolumeCn(row.dayAvgPrice * Math.abs(row.total))}元`"
          >{{ row.total !== 0 ? formatVolumeCn(row.total / 100) + '手' : '' }}</span>
        </template>
      </div>
      <div class="of-heatmap__legend">
        🔴红=该时段净主动买 · 🟢绿=净主动卖 · 灰=竞价成交额（撮合无主动方向）· 数值单位=手（净Delta，1手=100股）· 当日实时参与统计 · 悬停可看估算成交额
      </div>
    </div>
    <div v-else class="of-heatmap__legend">暂无数据</div>
  </NModal>
</template>

<style scoped>
/* 订单流时段热力图 */
.of-heatmap {
  /* 固定最大高度为窗口 70%，内部滚动；表头行吸附在顶部 */
  max-height: 70vh;
  overflow-y: auto;
}
.of-heatmap__grid {
  display: grid;
  gap: 1px;
  font-size: 12px;
}
.of-heatmap__cell {
  padding: 3px 5px;
  border-radius: 2px;
  text-align: right;
  white-space: nowrap;
  overflow: hidden;
  min-height: 22px;
}
.of-heatmap__cell--head {
  font-weight: 600;
  text-align: center;
  color: #64748b;
  background: #1e2430;
  /* 表头吸附：滚动时时段标签固定在顶部 */
  position: sticky;
  top: 0;
  z-index: 1;
}
.of-heatmap__cell--date {
  font-weight: 600;
  color: #64748b;
  background: rgba(148, 163, 184, 0.08);
}
.of-heatmap__cell--total {
  font-weight: 600;
}
.of-heatmap__legend {
  margin-top: 10px;
  font-size: 12px;
  color: #64748b;
}
</style>
