<script setup>
import { NButton, NTag } from 'naive-ui'
import { formatVolumeCn, formatAmountCn } from './format'
import { CLR_RISE, CLR_FALL } from './constants'

defineProps({
  darkTheme: { type: Boolean, default: false },
  derived: { type: Object, required: true },
  hoverBucket: { type: Object, default: null },
  summary: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  alertSound: { type: Boolean, default: false },
})

defineEmits(['set-derived', 'toggle-alert-sound', 'open-heatmap', 'collapse'])
</script>

<template>
  <div
    class="lw-orderflow"
    :class="{ 'lw-orderflow--dark': darkTheme }"
  >
    <div class="lw-orderflow__head">
      <span class="lw-orderflow__title">订单流</span>
      <span class="lw-orderflow__toggles">
        <NTag size="small" checkable :checked="derived.bp" @update:checked="v => $emit('set-derived', 'bp', v)">买压</NTag>
        <NTag size="small" checkable :checked="derived.burst" @update:checked="v => $emit('set-derived', 'burst', v)">脉冲</NTag>
        <NTag size="small" checkable :checked="derived.absorption" @update:checked="v => $emit('set-derived', 'absorption', v)">吸收</NTag>
        <NTag size="small" checkable :checked="derived.imbalance" @update:checked="v => $emit('set-derived', 'imbalance', v)">失衡</NTag>
        <NTag size="small" checkable :checked="derived.divergence" @update:checked="v => $emit('set-derived', 'divergence', v)">背离</NTag>
      </span>
      <template v-if="hoverBucket">
        <span class="lw-orderflow__meta">
          <b>{{ hoverBucket.datePart }}{{ hoverBucket.timePart ? ' ' + hoverBucket.timePart : '' }}</b>
          买 <b :style="{ color: CLR_RISE }">{{ formatVolumeCn(hoverBucket.buyVol) }}</b>
          / 卖 <b :style="{ color: CLR_FALL }">{{ formatVolumeCn(hoverBucket.sellVol) }}</b>
          · Delta
          <b :style="{ color: hoverBucket.buyVol - hoverBucket.sellVol >= 0 ? CLR_RISE : CLR_FALL }">
            {{ formatVolumeCn(hoverBucket.buyVol - hoverBucket.sellVol) }}
          </b>
          <template v-if="hoverBucket.score != null">
            · 评分
            <b :style="{ color: hoverBucket.score >= 60 ? CLR_RISE : hoverBucket.score <= 40 ? CLR_FALL : '#94a3b8' }">
              {{ hoverBucket.score }}
            </b>
          </template>
        </span>
        <span class="lw-orderflow__meta">
          累计 {{ formatVolumeCn(hoverBucket.cumDelta) }} · 大单 {{ hoverBucket.bigBuyCount }}买/{{ hoverBucket.bigSellCount }}卖
          <template v-if="hoverBucket.avgBigTrade != null"> · 均笔 {{ formatAmountCn(hoverBucket.avgBigTrade) }}</template>
          · 净额
          <b :style="{ color: hoverBucket.bigBuyAmount - hoverBucket.bigSellAmount >= 0 ? CLR_RISE : CLR_FALL }">
            {{ formatAmountCn(hoverBucket.bigBuyAmount - hoverBucket.bigSellAmount) }}
          </b>
        </span>
      </template>
      <template v-else-if="summary">
        <span v-if="summary.avgScore != null" class="lw-orderflow__meta">
          评分
          <b :style="{ color: summary.avgScore >= 60 ? CLR_RISE : summary.avgScore <= 40 ? CLR_FALL : '#94a3b8' }">
            {{ Math.round(summary.avgScore) }}
          </b>
        </span>
        <span class="lw-orderflow__meta">
          主动买 <b :style="{ color: CLR_RISE }">{{ summary.buyPct.toFixed(1) }}%</b>
          / 主动卖 <b :style="{ color: CLR_FALL }">{{ summary.sellPct.toFixed(1) }}%</b>
        </span>
        <span class="lw-orderflow__meta">
          大单(≥50万) {{ summary.bigBuy }}买/{{ summary.bigSell }}卖<template v-if="summary.avgBigTrade != null"> · 均笔 {{ formatAmountCn(summary.avgBigTrade) }}</template> · 净额
          <b :style="{ color: summary.netBig >= 0 ? CLR_RISE : CLR_FALL }">{{ formatAmountCn(summary.netBig) }}</b>
        </span>
      </template>
      <span v-if="loading" class="lw-orderflow__meta">加载中…</span>
      <span class="lw-orderflow__spacer" />
      <NTag size="small" checkable :checked="alertSound" @update:checked="v => $emit('toggle-alert-sound', v)">
        {{ alertSound ? '音开' : '音关' }}
      </NTag>
      <NButton size="tiny" quaternary @click="$emit('open-heatmap')">热力</NButton>
      <NButton size="tiny" quaternary @click="$emit('collapse')">收起</NButton>
    </div>
    <div v-if="error" class="lw-orderflow__empty">{{ error }}</div>
  </div>
</template>

<style scoped>
/* 订单流头部统计条：订单流图形已迁入主图子窗格（共用 X 轴），此处仅显示统计信息 */
.lw-orderflow {
  flex: 0 0 auto;
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
  border: 1px solid #e2e8f0;
  border-radius: 4px;
  background: #ffffff;
  overflow: hidden;
}
.lw-orderflow--dark {
  border-color: #27272a;
  background: #141414;
}
.lw-orderflow__head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  flex-wrap: wrap;
}
.lw-orderflow__title {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-orderflow__toggles {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.lw-orderflow--dark .lw-orderflow__title {
  color: #f1f5f9;
}
.lw-orderflow__meta {
  font-size: 11px;
  color: #64748b;
  white-space: nowrap;
}
.lw-orderflow--dark .lw-orderflow__meta {
  color: #94a3b8;
}
.lw-orderflow__meta b {
  font-weight: 600;
}
.lw-orderflow__spacer {
  flex: 1 1 auto;
}
.lw-orderflow__empty {
  display: block;
  font-size: 12px;
  color: #64748b;
  padding: 2px 12px 6px;
  text-align: center;
}
.lw-orderflow--dark .lw-orderflow__empty {
  color: #94a3b8;
}
</style>
