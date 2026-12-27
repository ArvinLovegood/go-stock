<script setup>
import { computed, ref, watch } from 'vue'
import { useMessage } from 'naive-ui'
import { runOkxTrendScan, TREND_SCAN_MIN_SCORES } from '../kline/okxTrendScanner'
import { createOkxTrendScanColumns } from './okxPanelColumns'

const props = defineProps({
  show: { type: Boolean, default: false },
  upColor: { type: String, required: true },
  downColor: { type: String, required: true },
  pool: { type: Array, default: () => [] },
})
const emit = defineEmits(['update:show', 'pick', 'add-pool'])
const message = useMessage()

const TREND_SCAN_BAR_OPTIONS = ['1D', '4H', '1H', '15m']
const trendScanBar = ref('1D')
const trendScanMinScore = ref(4)
const trendScanRunning = ref(false)
let trendScanAbort = null
const trendScanDone = ref(0)
const trendScanTotal = ref(0)
const trendScanAll = ref([])
const trendScanFinished = ref(false)
const trendScanRows = computed(() => trendScanAll.value.filter((r) => r.score >= trendScanMinScore.value))

const upColorRef = computed(() => props.upColor)
const downColorRef = computed(() => props.downColor)
const trendScanColumns = computed(() => createOkxTrendScanColumns({
  upColor: upColorRef,
  downColor: downColorRef,
  isInPool: (instId) => props.pool.some((e) => e.code === `ok:${instId}`),
  addInstToPool: (instId) => emit('add-pool', instId),
}))
const trendScanRowProps = (r) => ({
  style: 'cursor:pointer',
  onClick: () => emit('pick', { instId: r.instId, bar: trendScanBar.value }),
})

async function startTrendScan() {
  if (trendScanRunning.value) return
  trendScanRunning.value = true
  trendScanFinished.value = false
  trendScanAll.value = []
  trendScanDone.value = 0
  trendScanTotal.value = 0
  trendScanAbort = { aborted: false }
  try {
    const res = await runOkxTrendScan({
      bar: trendScanBar.value,
      abort: trendScanAbort,
      onProgress: (d, t) => {
        trendScanDone.value = d
        trendScanTotal.value = t
      },
    })
    trendScanAll.value = res.rows || []
    trendScanFinished.value = !trendScanAbort.aborted
  } catch (e) {
    message.error(`趋势扫描失败: ${e?.message || e}`)
  } finally {
    trendScanRunning.value = false
  }
}

function stopTrendScan() {
  if (trendScanAbort) trendScanAbort.aborted = true
}

watch(() => props.show, (v) => {
  if (!v && trendScanRunning.value) stopTrendScan()
})
</script>

<template>
  <n-modal :show="show" preset="card" title="OKX 趋势扫描" :style="{ width: '760px', maxWidth: '94vw' }" @update:show="v => emit('update:show', v)">
    <div class="okx-ts-bar">
      <div class="okx-ts-group">
        <span class="okx-ts-label">周期</span>
        <button
          v-for="b in TREND_SCAN_BAR_OPTIONS"
          :key="b"
          class="okx-ts-btn"
          :class="{ active: trendScanBar === b }"
          :disabled="trendScanRunning"
          @click="trendScanBar = b"
        >{{ b }}</button>
      </div>
      <div class="okx-ts-group">
        <span class="okx-ts-label">门槛</span>
        <button
          v-for="o in TREND_SCAN_MIN_SCORES"
          :key="o.value"
          class="okx-ts-btn"
          :class="{ active: trendScanMinScore === o.value }"
          @click="trendScanMinScore = o.value"
        >{{ o.label }}</button>
      </div>
      <div class="okx-ts-spacer"/>
      <n-button v-if="!trendScanRunning" size="small" type="primary" :loading="false" @click="startTrendScan">开始扫描</n-button>
      <n-button v-else size="small" @click="stopTrendScan">停止</n-button>
    </div>
    <div v-if="trendScanRunning || trendScanTotal" class="okx-ts-progress">
      <n-progress type="line" :percentage="trendScanTotal ? Math.round((trendScanDone / trendScanTotal) * 100) : 0" :height="8" :show-indicator="false"/>
      <span class="okx-ts-hint">{{ trendScanDone }}/{{ trendScanTotal || '…' }}{{ trendScanRunning ? ' 扫描中…' : ' 完成' }}</span>
    </div>
    <div v-if="trendScanRows.length" class="okx-ts-result">
      <n-data-table
        :columns="trendScanColumns"
        :data="trendScanRows"
        :row-key="(r) => r.instId"
        :row-props="trendScanRowProps"
        size="small"
        :single-line="false"
        :max-height="420"
      />
      <div class="okx-ts-hint okx-ts-foot">共 {{ trendScanRows.length }} 只命中 · 门槛 {{ trendScanMinScore }}/5 · 点击行切换到该合约（K 线同步切周期）</div>
    </div>
    <n-empty
      v-else-if="trendScanFinished && !trendScanRunning"
      size="small"
      :description="`当前门槛（${trendScanMinScore}/5）无命中品种，可放宽门槛或换周期后重扫`"
    />
  </n-modal>
</template>
