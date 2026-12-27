<script setup>
import { NText } from 'naive-ui'

defineProps({
  panel: { type: Object, default: null },
  titleQuote: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  darkTheme: { type: Boolean, default: false },
})
</script>

<template>
  <div
    class="lw-kline-crosshair-strip"
    :class="{ 'lw-kline-crosshair-strip--dark': darkTheme }"
  >
    <template v-if="panel">
      <div class="lw-kline-crosshair-strip__head">
        <span class="lw-kline-crosshair-strip__date">{{ panel.title }}</span>
        <template v-if="titleQuote">
          <span class="lw-kline-crosshair-strip__quote" :style="{ color: titleQuote.color }">{{ titleQuote.price }}</span>
          <span class="lw-kline-crosshair-strip__quote-pct" :style="{ color: titleQuote.color }">{{ titleQuote.pct }}</span>
        </template>
      </div>
      <div class="lw-kline-crosshair-strip__grid">
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">开盘</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cOpenClose }">{{ panel.open }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">收盘</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cOpenClose }">{{ panel.close }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">最高</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cHigh }">{{ panel.high }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">最低</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cLow }">{{ panel.low }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">涨跌幅</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cChg }">{{ panel.changePercent }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">涨跌额</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cChg }">{{ panel.changeValue }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">成交量</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.volume }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">成交额</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.amount }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">振幅</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.amplitude }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">均幅5</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.avgAmp5 }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">均幅10</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.avgAmp10 }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">均幅20</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.avgAmp20 }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">换手率</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cNeu }">{{ panel.turnoverRate }}</span>
        </span>
        <span class="lw-kline-kv">
          <span class="lw-kline-crosshair-strip__k">量比</span>
          <span class="lw-kline-crosshair-strip__v" :style="{ color: panel.cChg }">{{ panel.volumeRatio }}</span>
        </span>
      </div>
    </template>
    <NText v-else depth="3" style="font-size: 11px; line-height: 1.5">
      {{ loading ? '加载中…' : '暂无 K 线数据' }}
    </NText>
  </div>
</template>

<style scoped>
.lw-kline-crosshair-strip {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: 6px 8px;
  border-radius: 6px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  overflow-x: auto;
  overflow-y: hidden;
}
.lw-kline-crosshair-strip--dark {
  border-color: #3f3f46;
  background: #18181b;
}
.lw-kline-crosshair-strip__head {
  display: flex;
  align-items: baseline;
  justify-content: center;
  gap: 8px;
  margin-bottom: 4px;
}
.lw-kline-crosshair-strip__quote {
  font-weight: 700;
  font-size: 13px;
  white-space: nowrap;
}
.lw-kline-crosshair-strip__quote-pct {
  font-weight: 600;
  font-size: 12px;
  white-space: nowrap;
}
.lw-kline-crosshair-strip__date {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-kline-crosshair-strip--dark .lw-kline-crosshair-strip__date {
  color: #f1f5f9;
}
.lw-kline-kv {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  white-space: nowrap;
  flex-shrink: 0;
}
.lw-kline-crosshair-strip__grid {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  column-gap: 14px;
  row-gap: 4px;
  font-size: 11px;
  min-width: 0;
}
.lw-kline-crosshair-strip__k {
  color: #64748b;
  white-space: nowrap;
}
.lw-kline-crosshair-strip--dark .lw-kline-crosshair-strip__k {
  color: #94a3b8;
}
.lw-kline-crosshair-strip__v {
  font-variant-numeric: tabular-nums;
  min-width: 0;
}
</style>
