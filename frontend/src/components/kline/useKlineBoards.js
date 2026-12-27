import { computed, ref, watch } from 'vue'
import { GetTdxSymbolBelongBoard } from '../../../wailsjs/go/main/StockService'

/** 仅 A 股请求所属板块（000721.SZ / sh000001 / 600519 等格式） */
export const isAshareCode = (code) => /^(SH|SZ|BJ)?\d{6}(\.(SH|SZ|BJ))?$/.test(String(code || '').toUpperCase())

/**
 * 个股所属行业/概念 tag：通达信 MAC 所属板块接口，名称与涨跌幅一体。
 * 板块 K 线视图的 code 覆盖仍由主图持有，这里只负责拉取与 tag 展示。
 */
export function useKlineBoards({ getDisplayCode, getBoardViewCode, enterBoardView, exitBoardView }) {
  const boardQuotesRef = ref([])
  // MAC 返回的 BoardType 为数字代码文本，实测口径：12=行业、4=概念、5=风格、3=地区
  const boardIndustries = computed(() => boardQuotesRef.value.filter((it) => it.boardType === '12' || /HY|行业/i.test(String(it.boardType || ''))))
  const boardConcepts = computed(() => boardQuotesRef.value.filter((it) => it.boardType === '4' || /GN|概念/i.test(String(it.boardType || ''))))
  const displayIndustry = computed(() => boardIndustries.value[0]?.boardName || '')
  const displayConcepts = computed(() => boardConcepts.value.slice(0, 4).map((it) => it.boardName))
  const extraConceptCount = computed(() => Math.max(0, boardConcepts.value.length - 4))
  const allConceptsText = computed(() => boardConcepts.value.map((it) => it.boardName).join('、'))

  function pctFor(name) {
    const it = boardQuotesRef.value.find((x) => x.boardName === name)
    if (!it || !it.preClose) return undefined
    return (it.price - it.preClose) / it.preClose * 100
  }
  const pctTextFor = (name) => {
    const p = pctFor(name)
    return p === undefined ? '' : ` ${p > 0 ? '+' : ''}${p.toFixed(2)}%`
  }
  const tagTypeFor = (name) => {
    const p = pctFor(name)
    if (p === undefined) return 'default'
    return p > 0 ? 'error' : p < 0 ? 'success' : 'default'
  }

  async function loadBoardQuotes() {
    // 板块K线视图下保留个股的板块 tag（可继续切换其它板块或点关闭返回）
    if (getBoardViewCode()) return
    const code = getDisplayCode()
    if (!code || !isAshareCode(code)) {
      boardQuotesRef.value = []
      return
    }
    try {
      const list = await GetTdxSymbolBelongBoard(code)
      boardQuotesRef.value = Array.isArray(list) ? list : []
    } catch { /* 涨幅获取失败静默，tag 只显示名称 */ boardQuotesRef.value = [] }
  }

  watch(() => getDisplayCode(), (code) => { if (code) loadBoardQuotes() })

  /** 点击板块/概念 tag：切入该板块 K 线；再次点击当前板块 tag 返回个股 */
  function onBoardTagClick(boardName) {
    const item = boardQuotesRef.value.find((x) => x.boardName === boardName)
    if (!item?.boardCode) return
    const code = `${item.boardCode}.SH` // 通达信 880/881 板块指数挂在沪市
    if (getBoardViewCode() === code) {
      exitBoardView()
      return
    }
    enterBoardView(code, boardName)
  }

  return {
    displayIndustry,
    displayConcepts,
    extraConceptCount,
    allConceptsText,
    pctFor,
    pctTextFor,
    tagTypeFor,
    loadBoardQuotes,
    onBoardTagClick,
  }
}
