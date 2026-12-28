<script setup>
import { NButton, NFlex, NText, NTooltip } from 'naive-ui'
import { computed } from 'vue'

const props = defineProps({
  collapsed: { type: Boolean, default: false },
  darkTheme: { type: Boolean, default: false },
  isCrypto: { type: Boolean, default: false },
  showChipButton: { type: Boolean, default: false },
  showChipDistButton: { type: Boolean, default: false },
  /** 订单流窗格开关入口（仅 A 股显示，由父组件按代码判定） */
  showOrderFlowButton: { type: Boolean, default: false },
  indicatorTips: { type: Object, required: true },
  /** 所有 show* 开关的只读快照对象，如 { ma: showMA.value, ... } */
  states: { type: Object, required: true },
  divergenceSource: { type: String, default: 'rsi' },
  temaTurnAlertSound: { type: Boolean, default: false },
  hullTurnAlertSound: { type: Boolean, default: false },
  buySellScoreLabel: { type: String, default: '' },
  buySellAlertSound: { type: Boolean, default: false },
  smcAlertSound: { type: Boolean, default: false },
})

const emit = defineEmits([
  'toggle-sidebar',
  'toggle-indicator',
  'cycle-divergence-source',
  'toggle-tema-sound',
  'toggle-hull-sound',
  'cycle-buysell-score',
  'toggle-buysell-sound',
  'open-smc-settings',
  'toggle-smc-sound',
])

const sections = computed(() => [
  {
    key: 'trend',
    title: '📈趋势',
    titleStyle: 'background: rgba(239,68,68,0.08); border-left: 3px solid #ef4444; color: #ef4444',
    items: [
      { key: 'ma', label: 'MA', tipKey: 'ma' },
      { key: 'ema', label: 'EMA', tipKey: 'ema' },
      { key: 'bbi', label: 'BBI', tipKey: 'bbi' },
      { key: 'limitLines', label: '涨跌停', tipKey: 'limitLines', visible: !props.isCrypto },
      { key: 'kama', label: 'KAMA', tipKey: 'kama' },
      { key: 'supertrend', label: 'STrend', tipKey: 'supertrend' },
      { key: 'chandelier', label: 'Chand', tipKey: 'chandelier' },
      { key: 'ssl', label: 'SSL', tipKey: 'ssl' },
      { key: 'ichimoku', label: 'Ichi', tipKey: 'ichimoku' },
      { key: 'aroon', label: 'Aroon', tipKey: 'aroon' },
      { key: 'dema', label: 'DEMA', tipKey: 'dema' },
      { key: 'sats', label: 'SATS', tipKey: 'sats' },
      { key: 'alligator', label: 'Gator', tipKey: 'alligator' },
      { key: 'hullMA', label: 'Hull', tipKey: 'hullMA' },
      { key: 'tema', label: 'TEMA', tipKey: 'tema' },
      { key: 'temaSlope', label: 'TEMA斜率', tipKey: 'temaSlope' },
      { key: 'autoFib', label: '自动Fib', tipKey: 'autoFib' },
    ],
  },
  {
    key: 'volatility',
    title: '🎢波动',
    titleStyle: 'background: rgba(245,158,11,0.08); border-left: 3px solid #f59e0b; color: #d97706',
    items: [
      { key: 'boll', label: 'BOLL', tipKey: 'boll' },
      { key: 'keltner', label: 'Kelt', tipKey: 'keltner' },
      { key: 'donchian', label: 'Donch', tipKey: 'donchian' },
      { key: 'atr', label: 'ATR', tipKey: 'atr' },
      { key: 'avgAmp', label: '均幅', tipKey: 'avgAmp' },
      { key: 'ttmSqueeze', label: 'TTM', tipKey: 'ttmSqueeze' },
      { key: 'bollStats', label: '%B', tipKey: 'bollStats' },
      { key: 'natr', label: 'NATR', tipKey: 'natr' },
    ],
  },
  {
    key: 'reversal',
    title: '🔄反转',
    titleStyle: 'background: rgba(234,88,12,0.08); border-left: 3px solid #ea580c; color: #c2410c',
    items: [
      { key: 'falseBreak', label: '假突破', tipKey: 'falseBreak' },
      { key: 'rsiSwing', label: 'RSI摆动', tipKey: 'rsiSwing' },
      { key: 'exhaustion', label: '衰竭量', tipKey: 'exhaustion' },
      { key: 'doubleReversal', label: '双底顶', tipKey: 'doubleReversal' },
      { key: 'tdSequential', label: '九转', tipKey: 'tdSequential' },
      { key: 'divergence', label: '背离', tipKey: 'divergence', compound: 'divergence' },
      { key: 'massIndex', label: 'Mass', tipKey: 'massIndex' },
      { key: 'coppock', label: 'Coppck', tipKey: 'coppock' },
      { key: 'temaTurn', label: 'TEMA转折', tipKey: 'temaTurn', compound: 'temaTurn' },
      { key: 'hullTurn', label: 'Hull转折', tipKey: 'hullTurn', compound: 'hullTurn' },
      { key: 'smc', label: 'SMC', tipKey: 'smc', compound: 'smc' },
      { key: 'fvg', label: 'FVG', tipKey: 'fvg' },
      { key: 'srChannel', label: 'SR通道', tipKey: 'srChannel' },
      { key: 'liquidity', label: '流动性', tipKey: 'liquidity' },
      { key: 'vixFix', label: 'VixFix', tipKey: 'vixFix' },
      { key: 'fractal', label: 'Fractal', tipKey: 'fractal' },
      { key: 'zigzag', label: 'ZigZag', tipKey: 'zigzag' },
      { key: 'sar', label: 'SAR', tipKey: 'sar' },
      { key: 'bias', label: 'BIAS', tipKey: 'bias' },
      { key: 'candlePatterns', label: '形态', tipKey: 'candlePatterns' },
      { key: 'gaps', label: '缺口', tipKey: 'gaps' },
    ],
  },
  {
    key: 'momentum',
    title: '💫动量',
    titleStyle: 'background: rgba(59,130,246,0.08); border-left: 3px solid #3b82f6; color: #2563eb',
    items: [
      { key: 'macd', label: 'MACD', tipKey: 'macd' },
      { key: 'kdj', label: 'KDJ', tipKey: 'kdj' },
      { key: 'rsi', label: 'RSI', tipKey: 'rsi' },
      { key: 'cci', label: 'CCI', tipKey: 'cci' },
      { key: 'williamsR', label: 'W%R', tipKey: 'williamsR' },
      { key: 'stochRsi', label: 'SRSI', tipKey: 'stochRsi' },
      { key: 'cmo', label: 'CMO', tipKey: 'cmo' },
      { key: 'ao', label: 'AO', tipKey: 'ao' },
      { key: 'trix', label: 'TRIX', tipKey: 'trix' },
      { key: 'trixSlope', label: 'TRIX斜率', tipKey: 'trixSlope' },
      { key: 'roc', label: 'ROC', tipKey: 'roc' },
      { key: 'smi', label: 'SMI', tipKey: 'smi' },
      { key: 'fisher', label: 'Fisher', tipKey: 'fisher' },
      { key: 'waveTrend', label: 'WT', tipKey: 'waveTrend' },
      { key: 'qqe', label: 'QQE', tipKey: 'qqe' },
    ],
  },
  {
    key: 'volume',
    title: '📊量价',
    titleStyle: 'background: rgba(16,185,129,0.08); border-left: 3px solid #10b981; color: #059669',
    items: [
      { key: 'obv', label: 'OBV', tipKey: 'obv' },
      { key: 'vwap', label: 'VWAP', tipKey: 'vwap' },
      { key: 'sessionVwap', label: '分时VWAP', tipKey: 'sessionVwap' },
      { key: 'anchoredVwap', label: '锚定VWAP', tipKey: 'anchoredVwap' },
      { key: 'volMa', label: '量均线', tipKey: 'volMa' },
      { key: 'turnover', label: '换手', tipKey: 'turnover', visible: !props.isCrypto },
      { key: 'openRange', label: '开盘区间', tipKey: 'openRange' },
      { key: 'mfi', label: 'MFI', tipKey: 'mfi' },
      { key: 'cmf', label: 'CMF', tipKey: 'cmf' },
      { key: 'forceIndex', label: 'FI', tipKey: 'forceIndex' },
      { key: 'ad', label: 'A/D', tipKey: 'ad' },
      { key: 'chaikinOsc', label: 'ChkOsc', tipKey: 'chaikinOsc' },
      { key: 'vwapBands', label: 'VWBnd', tipKey: 'vwapBands' },
      { key: 'volumeProfile', label: 'VPVR', tipKey: 'volumeProfile' },
      { key: 'buySell', label: '买卖点', tipKey: 'buySell', compound: 'buySell' },
      { key: 'weisWave', label: 'WWave', tipKey: 'weisWave' },
      { key: 'chipProfit', label: '获利盘', tipKey: 'chipProfit' },
      { key: 'orderFlow', label: '订单流', tipKey: 'orderFlow', visible: props.showOrderFlowButton },
      { key: 'chipDist', label: '筹码', tipKey: 'chipDist', visible: props.showChipDistButton },
      { key: 'funding', label: '资金费率', tipKey: 'funding', visible: props.isCrypto },
      { key: 'openInterest', label: '持仓量', tipKey: 'openInterest', visible: props.isCrypto },
    ],
  },
  {
    key: 'strength',
    title: '📏强度',
    titleStyle: 'background: rgba(139,92,246,0.08); border-left: 3px solid #8b5cf6; color: #7c3aed',
    items: [
      { key: 'adx', label: 'ADX', tipKey: 'adx' },
      { key: 'pivot', label: 'Pivot', tipKey: 'pivot' },
      { key: 'chop', label: 'CHOP', tipKey: 'chop' },
      { key: 'elderRay', label: 'Elder', tipKey: 'elderRay' },
      { key: 'ulcerIndex', label: 'Ulcer', tipKey: 'ulcerIndex' },
      { key: 'signalRatio', label: '信号比', tipKey: 'signalRatio' },
      { key: 'rs', label: 'RS', tipKey: 'rs' },
      { key: 'mtfScore', label: '共振', tipKey: 'mtfScore' },
      { key: 'chip', label: '筹码', visible: props.showChipButton },
    ],
  },
])

function visibleItems(sec) {
  return sec.items.filter(item => item.visible !== false)
}

function divergenceLabel(src) {
  if (src === 'macd') return 'MACD'
  if (src === 'kdj') return 'KDJ'
  return 'RSI'
}
</script>

<template>
  <div class="lw-kline-sidebar" :class="{ 'lw-kline-sidebar--collapsed': collapsed, 'lw-kline-sidebar--dark': darkTheme }">
    <div v-show="!collapsed" class="lw-kline-sidebar__inner">
      <NFlex vertical :size="6">
        <div v-for="sec in sections" :key="sec.key" class="lw-kline-sidebar__section">
          <NText depth="3" class="lw-kline-sidebar__title" :style="sec.titleStyle">
            {{ sec.title }}
          </NText>
          <div class="lw-kline-sidebar__group">
            <template v-for="item in visibleItems(sec)" :key="item.key">
              <NButton
                v-if="!item.tipKey"
                size="tiny"
                :type="states[item.key] ? 'primary' : 'default'"
                :secondary="!states[item.key]"
                @click="emit('toggle-indicator', item.key)"
              >
                {{ item.label }}
              </NButton>

              <NTooltip v-else :delay="500" placement="right-start">
                <template #trigger>
                  <NFlex v-if="item.compound" :size="2" :wrap="false">
                    <NButton
                      size="tiny"
                      :type="states[item.key] ? 'primary' : 'default'"
                      :secondary="!states[item.key]"
                      @click="emit('toggle-indicator', item.key)"
                    >
                      {{ item.label }}
                    </NButton>

                    <NButton
                      v-if="item.compound === 'divergence' && states.divergence"
                      size="tiny"
                      quaternary
                      class="lw-kline-sidebar__subbtn"
                      @click="emit('cycle-divergence-source')"
                    >
                      {{ divergenceLabel(divergenceSource) }}
                    </NButton>

                    <NButton
                      v-if="item.compound === 'temaTurn' && states.temaTurn"
                      size="tiny"
                      quaternary
                      class="lw-kline-sidebar__subbtn"
                      @click="emit('toggle-tema-sound')"
                    >
                      {{ temaTurnAlertSound ? '音开' : '音关' }}
                    </NButton>

                    <NButton
                      v-if="item.compound === 'hullTurn' && states.hullTurn"
                      size="tiny"
                      quaternary
                      class="lw-kline-sidebar__subbtn"
                      @click="emit('toggle-hull-sound')"
                    >
                      {{ hullTurnAlertSound ? '音开' : '音关' }}
                    </NButton>

                    <template v-if="item.compound === 'buySell' && states.buySell">
                      <NButton
                        size="tiny"
                        quaternary
                        class="lw-kline-sidebar__subbtn"
                        @click="emit('cycle-buysell-score')"
                      >
                        {{ buySellScoreLabel }}
                      </NButton>
                      <NButton
                        size="tiny"
                        quaternary
                        class="lw-kline-sidebar__subbtn"
                        @click="emit('toggle-buysell-sound')"
                      >
                        {{ buySellAlertSound ? '音开' : '音关' }}
                      </NButton>
                    </template>

                    <template v-if="item.compound === 'smc' && states.smc">
                      <NButton
                        size="tiny"
                        quaternary
                        class="lw-kline-sidebar__subbtn"
                        @click="emit('open-smc-settings')"
                      >
                        参数
                      </NButton>
                      <NButton
                        size="tiny"
                        quaternary
                        class="lw-kline-sidebar__subbtn"
                        @click="emit('toggle-smc-sound')"
                      >
                        {{ smcAlertSound ? '音开' : '音关' }}
                      </NButton>
                    </template>
                  </NFlex>

                  <NButton
                    v-else
                    size="tiny"
                    :type="states[item.key] ? 'primary' : 'default'"
                    :secondary="!states[item.key]"
                    @click="emit('toggle-indicator', item.key)"
                  >
                    {{ item.label }}
                  </NButton>
                </template>
                <span class="lw-kline-sidebar__tip">{{ indicatorTips[item.tipKey] }}</span>
              </NTooltip>
            </template>
          </div>
        </div>
      </NFlex>
    </div>

    <button
      type="button"
      class="lw-kline-sidebar__toggle"
      :title="collapsed ? '展开指标栏' : '收起指标栏'"
      @click="emit('toggle-sidebar')"
    >
      {{ collapsed ? '›' : '‹' }}
    </button>
  </div>
</template>

<style scoped>
.lw-kline-sidebar {
  flex: 0 0 auto;
  position: relative;
  display: flex;
  flex-direction: column;
  width: clamp(260px, 20vw, 340px);
  min-width: 240px;
  overflow: hidden;
  transition: width 0.15s ease;
}
.lw-kline-sidebar--collapsed {
  width: 18px;
  min-width: 18px;
}
.lw-kline-sidebar--dark {
  border-color: #3f3f46;
}
.lw-kline-sidebar__inner {
  position: absolute;
  inset: 0;
  min-width: 0;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: none;
  padding-right: 2px;
}
.lw-kline-sidebar__inner::-webkit-scrollbar {
  display: none;
}
.lw-kline-sidebar__toggle {
  position: absolute;
  top: 2px;
  right: 2px;
  z-index: 5;
  width: 16px;
  height: 16px;
  padding: 0;
  line-height: 1;
  font-size: 12px;
  cursor: pointer;
  border: 1px solid #e2e8f0;
  border-radius: 3px;
  background: #ffffff;
  color: #64748b;
}
.lw-kline-sidebar__toggle:hover {
  color: #0ea5e9;
  border-color: #0ea5e9;
}
.lw-kline-sidebar--dark .lw-kline-sidebar__toggle {
  background: #18181b;
  border-color: #3f3f46;
  color: #94a3b8;
}
.lw-kline-sidebar--dark .lw-kline-sidebar__toggle:hover {
  color: #38bdf8;
  border-color: #38bdf8;
}
.lw-kline-sidebar__section {
  margin-bottom: 6px;
}
.lw-kline-sidebar__title {
  font-size: 13px;
  font-weight: 700;
  display: block;
  margin-bottom: 4px;
  padding: 2px 6px;
  border-radius: 4px;
}
.lw-kline-sidebar__group {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 4px;
}
.lw-kline-sidebar__group > .n-button {
  width: 100%;
  min-width: 0;
}
.lw-kline-sidebar__group > .n-flex {
  grid-column: span 2;
}
.lw-kline-sidebar__subbtn {
  padding: 0 4px;
  font-size: 11px;
}
.lw-kline-sidebar__tip {
  display: block;
  white-space: pre-line;
  text-align: left;
}
</style>
