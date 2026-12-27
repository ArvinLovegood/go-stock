<script setup>
defineProps({
  summary: { type: Object, required: true },
  darkTheme: { type: Boolean, default: false },
})
</script>

<template>
  <div
    class="lw-kline-signal-summary"
    :class="{ 'lw-kline-signal-summary--dark': darkTheme }"
  >
    <div class="lw-kline-signal-summary__head">
      <span class="lw-kline-signal-summary__title">指标信号汇总</span>
      <span class="lw-kline-signal-summary__total">共 {{ summary.total }} 项</span>
    </div>
    <div class="lw-kline-signal-summary__bar">
      <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--bullish" :style="{ width: summary.bullishPct + '%' }"></div>
      <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--bearish" :style="{ width: summary.bearishPct + '%' }"></div>
      <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--oscillating" :style="{ width: summary.oscillatingPct + '%' }"></div>
      <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--neutral" :style="{ width: summary.neutralPct + '%' }"></div>
    </div>
    <div class="lw-kline-signal-summary__legend">
      <span class="lw-kline-signal-summary__legend-item">
        <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--bullish"></span>
        看多 {{ summary.bullish }} ({{ summary.bullishPct }}%)
      </span>
      <span class="lw-kline-signal-summary__legend-item">
        <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--bearish"></span>
        看空 {{ summary.bearish }} ({{ summary.bearishPct }}%)
      </span>
      <span class="lw-kline-signal-summary__legend-item">
        <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--oscillating"></span>
        震荡 {{ summary.oscillating }} ({{ summary.oscillatingPct }}%)
      </span>
      <span class="lw-kline-signal-summary__legend-item">
        <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--neutral"></span>
        中性 {{ summary.neutral }} ({{ summary.neutralPct }}%)
      </span>
    </div>
    <div class="lw-kline-signal-summary__tags">
      <span
        v-for="s in summary.signals"
        :key="s.name"
        class="lw-kline-signal-summary__tag"
        :class="'lw-kline-signal-summary__tag--' + s.signal"
      >{{ s.name }}</span>
    </div>
  </div>
</template>

<style scoped>
.lw-kline-signal-summary {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: 6px 8px;
  border-radius: 6px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
}
.lw-kline-signal-summary--dark {
  border-color: #3f3f46;
  background: #18181b;
}
.lw-kline-signal-summary__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
.lw-kline-signal-summary__title {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__title {
  color: #f1f5f9;
}
.lw-kline-signal-summary__total {
  font-size: 11px;
  color: #64748b;
  white-space: nowrap;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__total {
  color: #94a3b8;
}
.lw-kline-signal-summary__bar {
  display: flex;
  height: 8px;
  border-radius: 4px;
  overflow: hidden;
  background: #e2e8f0;
  margin-bottom: 6px;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__bar {
  background: #3f3f46;
}
.lw-kline-signal-summary__bar-seg {
  height: 100%;
  min-width: 0;
  transition: width 0.3s ease;
}
.lw-kline-signal-summary__bar-seg--bullish { background: #ef4444; }
.lw-kline-signal-summary__bar-seg--bearish { background: #22c55e; }
.lw-kline-signal-summary__bar-seg--oscillating { background: #f59e0b; }
.lw-kline-signal-summary__bar-seg--neutral { background: #94a3b8; }
.lw-kline-signal-summary__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
  margin-bottom: 6px;
  font-size: 11px;
  color: #334155;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__legend {
  color: #cbd5e1;
}
.lw-kline-signal-summary__legend-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}
.lw-kline-signal-summary__dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
.lw-kline-signal-summary__dot--bullish { background: #ef4444; }
.lw-kline-signal-summary__dot--bearish { background: #22c55e; }
.lw-kline-signal-summary__dot--oscillating { background: #f59e0b; }
.lw-kline-signal-summary__dot--neutral { background: #94a3b8; }
.lw-kline-signal-summary__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.lw-kline-signal-summary__tag {
  display: inline-block;
  font-size: 10px;
  line-height: 1;
  padding: 3px 6px;
  border-radius: 3px;
  white-space: nowrap;
}
.lw-kline-signal-summary__tag--bullish {
  background: #fef2f2;
  color: #dc2626;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--bullish {
  background: #450a0a;
  color: #fca5a5;
}
.lw-kline-signal-summary__tag--bearish {
  background: #f0fdf4;
  color: #16a34a;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--bearish {
  background: #052e16;
  color: #86efac;
}
.lw-kline-signal-summary__tag--oscillating {
  background: #fffbeb;
  color: #d97706;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--oscillating {
  background: #451a03;
  color: #fcd34d;
}
.lw-kline-signal-summary__tag--neutral {
  background: #f1f5f9;
  color: #475569;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--neutral {
  background: #1e293b;
  color: #94a3b8;
}
</style>
