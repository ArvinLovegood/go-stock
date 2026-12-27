import { ref } from 'vue'
import { calcChipDistribution } from './chip'
import { extractYmdDatePart, sortKey } from './time'

/** 侧栏筹码分布：按十字线截断历史 K 线后估算成本分布 */
export function useKlineChipPanel({
  showChip,
  getMergedRawRows,
  getHoverRawRow,
  getDefaultLatestRawRow,
}) {
  const chipBins = ref(80)
  const chipItems = ref([])
  const chipMeta = ref({ avgCost: 0, profitRatio: 0, current: 0, hoverDate: '', minPrice: 0, maxPrice: 0 })
  let chipUpdateTimer = null

  function toggleChip() {
    showChip.value = !showChip.value
    if (showChip.value) updateChipFromHover()
  }

  function updateChipFromHover() {
    const mergedRawRows = getMergedRawRows()
    if (!showChip.value || !mergedRawRows.length) {
      chipItems.value = []
      return
    }
    if (chipUpdateTimer) return
    chipUpdateTimer = setTimeout(() => {
      chipUpdateTimer = null
      doUpdateChip()
    }, 30)
  }

  function doUpdateChip() {
    const mergedRawRows = getMergedRawRows()
    if (!showChip.value || !mergedRawRows.length) {
      chipItems.value = []
      return
    }
    const r = getHoverRawRow() ?? getDefaultLatestRawRow()
    let rows = mergedRawRows
    if (r) {
      const sk = sortKey(r.day)
      let hi = mergedRawRows.length
      for (let i = 0; i < mergedRawRows.length; i++) {
        if (sortKey(mergedRawRows[i].day) > sk) { hi = i; break }
      }
      rows = hi > 0 ? mergedRawRows.slice(0, hi) : mergedRawRows
    }
    if (!rows.length) {
      chipItems.value = []
      return
    }
    const result = calcChipDistribution(rows, chipBins.value)
    chipItems.value = result.items
    chipMeta.value = {
      avgCost: result.avgCost,
      profitRatio: result.profitRatio,
      current: result.current,
      hoverDate: r ? extractYmdDatePart(String(r.day || '').replace(/\//g, '-')) : '',
      minPrice: result.minPrice || 0,
      maxPrice: result.maxPrice || 0,
    }
  }

  return {
    chipItems,
    chipMeta,
    toggleChip,
    updateChipFromHover,
  }
}
