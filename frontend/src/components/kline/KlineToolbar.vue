<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { NButton, NDropdown, NFlex, NInput, NTag, NText, NTooltip } from 'naive-ui'
import { GetConfig } from '../../../wailsjs/go/main/SystemService'
import { INTERVALS, ADJUST_OPTIONS } from './constants'
import { okxInstIdFromCode } from './okxMarketWS'

const QUICK_INDEXES = [
  { key: 'sh000001', code: '000001.SH', label: '上证指数' },
  { key: 'sz399006', code: '399006.SZ', label: '创业板指' },
  { key: 'sh000680', code: '000680.SH', label: '科创综指' },
  { key: 'sh000688', code: '000688.SH', label: '科创50' },
  { key: 'bj899050', code: '899050.BJ', label: '北证50' },
]

const WAVE_MODE_OPTIONS = [
  { value: 'impulse5', label: '5浪' },
  { value: 'predict3', label: '3浪预测' },
]

const props = defineProps({
  darkTheme: { type: Boolean, default: false },
  displayCode: { type: String, default: '' },
  displayName: { type: String, default: '' },
  boardViewCode: { type: String, default: '' },
  boardViewName: { type: String, default: '' },
  displayIndustry: { type: String, default: '' },
  displayConcepts: { type: Array, default: () => [] },
  extraConceptCount: { type: Number, default: 0 },
  allConceptsText: { type: String, default: '' },
  pctFor: { type: Function, required: true },
  pctTextFor: { type: Function, required: true },
  tagTypeFor: { type: Function, required: true },
  isFollowed: { type: Boolean, default: false },
  followLoading: { type: Boolean, default: false },
  followGroupOptions: { type: Array, default: () => [] },
  quickIndexKey: { type: String, default: '' },
  activeKlt: { type: String, default: '101' },
  activeAdjust: { type: String, default: '' },
  showAdjust: { type: Boolean, default: false },
  showLongPosition: { type: Boolean, default: false },
  showMeasure: { type: Boolean, default: false },
  showWave: { type: Boolean, default: false },
  waveMode: { type: String, default: 'impulse5' },
  drawingToolOptions: { type: Array, default: () => [] },
  drawingActiveTool: { type: [String, Boolean], default: '' },
  drawingActiveToolLabel: { type: String, default: '绘图' },
  drawingTotalCount: { type: Number, default: 0 },
  longEntryStr: { type: String, default: '' },
  longStopStr: { type: String, default: '' },
  longTakeProfitStr: { type: String, default: '' },
  longClickPickEnabled: { type: Boolean, default: false },
  longFocusChartHint: { type: String, default: '' },
  longClickNextLabel: { type: String, default: '' },
  longPositionHint: { type: String, default: '' },
})

const emit = defineEmits([
  'exit-board-view',
  'board-tag-click',
  'follow-select',
  'unfollow',
  'open-ai',
  'quick-index-select',
  'select-klt',
  'update:activeAdjust',
  'toggle-long-position',
  'toggle-measure',
  'toggle-wave',
  'update:waveMode',
  'drawing-tool-select',
  'clear-drawings',
  'update:longEntryStr',
  'update:longStopStr',
  'update:longTakeProfitStr',
  'long-price-focus',
  'long-price-blur',
  'fill-long-entry',
  'toggle-long-click-pick',
  'reset-long-click',
])

// ===== 交易相关行显隐：仅当前标的为 OKX 永续 / 币安合约且已开启对应交易开关时显示 =====
const tradeConfig = ref({})
async function loadTradeConfig() {
  try {
    tradeConfig.value = (await GetConfig()) || {}
  } catch {
    tradeConfig.value = {}
  }
}
onMounted(loadTradeConfig)
watch(() => props.displayCode, loadTradeConfig)

const showTradeRow = computed(() => {
  const code = String(props.displayCode || '').trim()
  if (/^ok:/i.test(code)) {
    return okxInstIdFromCode(code).endsWith('-SWAP') && tradeConfig.value?.okxEnableTrade === true
  }
  if (/^bn:/i.test(code)) return tradeConfig.value?.binanceEnableTrade === true
  return false
})

// 合约（ok:/bn:/bt:）额外展示 4H / 8H 周期按钮，其它标的不展示 contractsOnly 周期
const intervalOptions = computed(() => {
  const code = String(props.displayCode || '').trim()
  const isContract = /^(ok:|bn:|bt:)/i.test(code)
  return isContract ? INTERVALS : INTERVALS.filter((it) => !it.contractsOnly)
})
</script>

<template>
  <NFlex :size="6" wrap style="row-gap: 4px; align-items: center" :class="{ 'lw-kline-toolbar--dark': darkTheme }">
    <div v-if="displayCode || displayName" class="lw-kline-title">
      <span class="lw-kline-toolbar-name">{{ displayName || displayCode }}</span>
      <span v-if="displayName && displayCode" class="lw-kline-toolbar-code">{{ displayCode }}</span>
    </div>
    <NTag
      v-if="boardViewCode"
      size="small"
      type="warning"
      :bordered="false"
      round
      closable
      style="font-size: 11px;"
      @close="emit('exit-board-view')"
    >
      板块K线：{{ boardViewName }}
    </NTag>
    <template v-if="displayIndustry || displayConcepts.length">
      <NTooltip v-if="displayIndustry" :delay="300">
        <template #trigger>
          <NTag size="small" :type="pctFor(displayIndustry) === undefined ? 'info' : tagTypeFor(displayIndustry)" :bordered="false" round style="font-size: 11px; cursor: pointer;" @click="emit('board-tag-click', displayIndustry)">
            {{ displayIndustry }}{{ pctTextFor(displayIndustry) }}
          </NTag>
        </template>
        点击查看板块K线：{{ displayIndustry }}
      </NTooltip>
      <NTooltip v-for="c in displayConcepts" :key="c" :delay="300">
        <template #trigger>
          <NTag size="small" :type="tagTypeFor(c)" :bordered="false" round style="font-size: 11px; cursor: pointer;" @click="emit('board-tag-click', c)">{{ c }}{{ pctTextFor(c) }}</NTag>
        </template>
        点击查看板块K线：{{ c }}
      </NTooltip>
      <NTooltip v-if="extraConceptCount > 0" :delay="300">
        <template #trigger>
          <NTag size="small" :bordered="false" round style="font-size: 11px;">+{{ extraConceptCount }}</NTag>
        </template>
        {{ allConceptsText }}
      </NTooltip>
    </template>
    <template v-if="displayCode && !boardViewCode">
      <NDropdown
        v-if="!isFollowed"
        trigger="click"
        :options="followGroupOptions"
        :menu-props="() => ({ style: 'max-height:300px; overflow-y:auto;' })"
        :disabled="followLoading"
        placement="bottom-start"
        @select="key => emit('follow-select', key)"
      >
        <NButton size="tiny" type="primary" :loading="followLoading" secondary>
          + 关注
        </NButton>
      </NDropdown>
      <NTooltip v-if="isFollowed" :delay="500">
        <template #trigger>
          <NButton
            size="tiny"
            type="success"
            :loading="followLoading"
            secondary
            @click="emit('unfollow')"
          >
            ✓ 已关注
          </NButton>
        </template>
        <span>点击取消关注</span>
      </NTooltip>
      <NTooltip :delay="300">
        <template #trigger>
          <NButton size="tiny" type="info" secondary @click="emit('open-ai')">
            AI分析
          </NButton>
        </template>
        <span>选择模型与分析模式后，把当前行情/K线/板块数据交给AI分析：位置研判、能否买入、操作建议</span>
      </NTooltip>
    </template>
    <span style="width: 12px" />
    <NText depth="3" style="font-size: 12px; margin-right: 2px">指数</NText>
    <NButton
      v-for="qi in QUICK_INDEXES"
      :key="qi.key"
      size="tiny"
      :type="quickIndexKey === qi.key ? 'primary' : 'default'"
      :secondary="quickIndexKey !== qi.key"
      :title="quickIndexKey === qi.key ? '点击返回当前标的' : ('切换查看 ' + qi.label)"
      @click="emit('quick-index-select', qi)"
    >
      {{ qi.label }}
    </NButton>
    <span style="width: 12px" />
    <NText depth="3" style="font-size: 12px; margin-right: 2px">周期</NText>
    <NButton
      v-for="it in intervalOptions"
      :key="it.klt"
      size="tiny"
      :type="activeKlt === it.klt ? 'primary' : 'default'"
      :secondary="activeKlt !== it.klt"
      @click="emit('select-klt', it.klt)"
    >
      {{ it.label }}
    </NButton>
    <span style="width: 12px" />
    <template v-if="showAdjust">
      <NText depth="3" style="font-size: 12px; margin-right: 2px">复权</NText>
      <NButton
        v-for="opt in ADJUST_OPTIONS"
        :key="opt.value"
        size="tiny"
        :type="activeAdjust === opt.value ? 'primary' : 'default'"
        :secondary="activeAdjust !== opt.value"
        @click="emit('update:activeAdjust', opt.value)"
      >
        {{ opt.label }}
      </NButton>
      <span style="width: 12px" />
    </template>
    <NButton
      size="tiny"
      :type="showMeasure ? 'primary' : 'default'"
      :secondary="!showMeasure"
      title="画框测量涨跌幅（ESC 清除）"
      @click="emit('toggle-measure')"
    >
      测量
    </NButton>
    <NButton
      size="tiny"
      :type="showWave ? 'primary' : 'default'"
      :secondary="!showWave"
      title="波浪理论绘图（5浪 / 3浪预测，ESC 清除，Ctrl+Z 撤销）"
      @click="emit('toggle-wave')"
    >
      波浪
    </NButton>
    <template v-if="showWave">
      <NButton
        v-for="opt in WAVE_MODE_OPTIONS"
        :key="opt.value"
        size="tiny"
        :type="waveMode === opt.value ? 'primary' : 'default'"
        :secondary="waveMode !== opt.value"
        @click="emit('update:waveMode', opt.value)"
      >
        {{ opt.label }}
      </NButton>
    </template>
    <NDropdown
      trigger="click"
      :options="drawingToolOptions"
      placement="bottom-start"
      @select="key => emit('drawing-tool-select', key)"
    >
      <NButton
        size="tiny"
        :type="drawingActiveTool ? 'primary' : 'default'"
        :secondary="!drawingActiveTool"
        title="绘图工具（趋势线/斐波那契/仓位预测，ESC 清除，Ctrl+Z 撤销）"
      >
        {{ drawingActiveToolLabel }} ▾
      </NButton>
    </NDropdown>
    <NButton
      v-if="drawingTotalCount > 0"
      size="tiny"
      secondary
      title="清空所有绘图"
      @click="emit('clear-drawings')"
    >
      清空({{ drawingTotalCount }})
    </NButton>
    <!-- 交易相关（多单位置线 + 合约快捷下单）统一排在同一行，仅开启对应交易开关时显示 -->
    <template v-if="showTradeRow">
    <div class="lw-kline-trade-row">
      <NText depth="3" style="font-size: 12px; margin-right: 2px">多单</NText>
      <NButton
        size="tiny"
        :type="showLongPosition ? 'primary' : 'default'"
        :secondary="!showLongPosition"
        @click="emit('toggle-long-position')"
      >
        价位线
      </NButton>
      <NInput
        :value="longEntryStr"
        size="tiny"
        placeholder="开仓"
        style="width: 76px"
        clearable
        @update:value="v => emit('update:longEntryStr', v)"
        @focus="emit('long-price-focus', 'entry')"
        @blur="emit('long-price-blur')"
      />
      <NInput
        :value="longStopStr"
        size="tiny"
        placeholder="止损"
        style="width: 76px"
        clearable
        @update:value="v => emit('update:longStopStr', v)"
        @focus="emit('long-price-focus', 'stop')"
        @blur="emit('long-price-blur')"
      />
      <NInput
        :value="longTakeProfitStr"
        size="tiny"
        placeholder="止盈"
        style="width: 76px"
        clearable
        @update:value="v => emit('update:longTakeProfitStr', v)"
        @focus="emit('long-price-focus', 'takeProfit')"
        @blur="emit('long-price-blur')"
      />
      <NButton size="tiny" secondary @click="emit('fill-long-entry')">
        最新收盘
      </NButton>
      <NButton
        size="tiny"
        :type="longClickPickEnabled ? 'primary' : 'default'"
        :secondary="!longClickPickEnabled"
        @click="emit('toggle-long-click-pick')"
      >
        设置价位线
      </NButton>
      <NButton
        v-if="longClickPickEnabled"
        size="tiny"
        quaternary
        @click="emit('reset-long-click')"
      >
        重置
      </NButton>
      <slot name="quick-trade" />
    </div>
    <NText
      v-if="longFocusChartHint"
      depth="3"
      class="lw-kline-longpos-focus-hint"
    >
      {{ longFocusChartHint }}
    </NText>
    <NText
      v-if="longClickPickEnabled && showLongPosition"
      depth="3"
      class="lw-kline-longpos-click-hint"
    >
      点击K线设置{{ longClickNextLabel }}
    </NText>
    <NText v-if="longPositionHint" depth="3" class="lw-kline-longpos-hint">
      {{ longPositionHint }}
    </NText>
    </template>
  </NFlex>
</template>

<style scoped>
.lw-kline-toolbar-name {
  font-size: 14px;
  font-weight: 700;
  white-space: nowrap;
}
.lw-kline-toolbar-code {
  font-size: 12px;
  font-weight: 400;
  color: #94a3b8;
  margin-left: 2px;
}
.lw-kline-toolbar--dark .lw-kline-toolbar-code {
  color: #64748b;
}
.lw-kline-title {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  margin-right: 4px;
}
.lw-kline-longpos-hint {
  font-size: 11px;
  line-height: 1.4;
  min-width: 0;
  flex: 1 1 200px;
  overflow-wrap: anywhere;
}
.lw-kline-longpos-click-hint {
  font-size: 11px;
  line-height: 1.4;
  min-width: 0;
  flex: 1 1 220px;
  color: #0ea5e9;
  overflow-wrap: anywhere;
}
.lw-kline-toolbar--dark .lw-kline-longpos-click-hint {
  color: #38bdf8;
}
.lw-kline-longpos-focus-hint {
  font-size: 11px;
  line-height: 1.4;
  min-width: 0;
  flex: 1 1 220px;
  color: #d97706;
  overflow-wrap: anywhere;
}
.lw-kline-toolbar--dark .lw-kline-longpos-focus-hint {
  color: #fbbf24;
}
/* 交易相关控件（多单位置线 + 合约快捷下单）保持同一行，不换行；极端窄屏下允许横向滚动 */
.lw-kline-trade-row {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 6px;
  min-width: 0;
  max-width: 100%;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: thin;
}
</style>
