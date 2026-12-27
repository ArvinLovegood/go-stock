<script setup>
import { NButton, NInput, NModal, NSelect } from 'naive-ui'
import { AsyncMdPreview } from '../../utils/mdEditorAsync'
import StockLightweightKlineChart from '../StockLightweightKlineChart.vue'
import { KLINE_MODAL_CONTENT_STYLE, KLINE_MODAL_STYLE } from '../kline/useKlineModalFit'
import { sanitizeMd } from './format'

defineProps({
  klineShow: { type: Boolean, default: false },
  klineCode: { type: String, default: '' },
  klineName: { type: String, default: '' },
  klineChartHeight: { type: Number, default: 420 },
  darkTheme: { type: Boolean, default: false },
  theme: { type: String, default: 'light' },
  reportShow: { type: Boolean, default: false },
  reportTitle: { type: String, default: '' },
  reportContent: { type: String, default: '' },
  feedbackShow: { type: Boolean, default: false },
  feedbackReasonPreset: { type: [String, Number], default: null },
  feedbackReasonText: { type: String, default: '' },
  feedbackReasonOptions: { type: Array, default: () => [] },
})

const emit = defineEmits([
  'update:klineShow',
  'update:reportShow',
  'update:feedbackShow',
  'update:feedbackReasonPreset',
  'update:feedbackReasonText',
  'kline-wrap',
  'copy-report',
  'report-html-changed',
  'feedback-submit',
  'feedback-skip',
])

function setKlineWrap(el) {
  emit('kline-wrap', el)
}
</script>

<template>
  <NModal
    :show="klineShow"
    :title="(klineName || klineCode || '') + ' — 多周期K线'"
    preset="card"
    :z-index="10010"
    :style="KLINE_MODAL_STYLE"
    :content-style="KLINE_MODAL_CONTENT_STYLE"
    @update:show="v => emit('update:klineShow', v)"
  >
    <div :ref="setKlineWrap">
      <StockLightweightKlineChart
        v-if="klineShow"
        :key="'agent-kline-' + klineCode"
        :code="klineCode"
        :stock-name="klineName"
        :dark-theme="darkTheme"
        :chart-height="klineChartHeight"
      />
    </div>
  </NModal>

  <NModal
    :show="reportShow"
    :title="reportTitle + ' — 分析报告'"
    preset="card"
    :z-index="10010"
    style="width: 78vw; max-width: 1100px;"
    content-style="max-height: calc(90vh - 110px); overflow-y: auto; padding: 0 20px;"
    @update:show="v => emit('update:reportShow', v)"
  >
    <template #header-extra>
      <NButton size="small" quaternary @click="emit('copy-report')">复制全文</NButton>
    </template>
    <AsyncMdPreview
      :theme="theme"
      :model-value="reportContent"
      editor-id="agent-report-modal"
      :sanitize="sanitizeMd"
      class="msg-markdown report-modal-md"
      @onHtmlChanged="emit('report-html-changed')"
    />
  </NModal>

  <NModal
    :show="feedbackShow"
    preset="dialog"
    title="这个回答哪里不行？"
    positive-text="提交反馈"
    negative-text="跳过"
    :z-index="10010"
    @update:show="v => emit('update:feedbackShow', v)"
    @positive-click="emit('feedback-submit')"
    @negative-click="emit('feedback-skip')"
    @close="emit('feedback-skip')"
  >
    <div style="display:flex; flex-direction:column; gap:8px; text-align:left;">
      <NSelect
        :value="feedbackReasonPreset"
        :options="feedbackReasonOptions"
        placeholder="选择主要问题（可选）"
        clearable
        size="small"
        @update:value="v => emit('update:feedbackReasonPreset', v)"
      />
      <NInput
        :value="feedbackReasonText"
        type="textarea"
        placeholder="补充说明（可选，例如：没结合我的持仓成本）"
        :rows="2"
        maxlength="200"
        show-count
        @update:value="v => emit('update:feedbackReasonText', v)"
      />
    </div>
  </NModal>
</template>

<style scoped src="./floating-agent-assistant.css"></style>
<style src="./floating-agent-global.css"></style>
