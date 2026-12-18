import { nextTick, onBeforeUnmount, ref, type Ref } from 'vue'

/**
 * K 线弹窗的统一尺寸与高度自适应。
 *
 * 全站用模态框承载 StockLightweightKlineChart 的地方都对齐「信号监控」抽屉里的那一个：
 * 弹窗宽度吃满视口 92%、高度由 minHeight 钉在视口 95%（CSS 保证，不依赖 JS）；
 * 图表高度按「实测开销」一次反推（视口预算 - 卡片实测高 - 图表容器实测高），铺满弹窗且不出滚动条。
 */

/** 弹窗宽度：留出两侧可视边距，避免贴边 */
export const KLINE_MODAL_WIDTH = '92vw'

/** 弹窗高度：直接钉在视口 95%，不依赖 JS 收敛——即使图表高度自适应失准，弹窗本体也足够大 */
export const KLINE_MODAL_HEIGHT_RATIO = 0.95

export const KLINE_MODAL_STYLE = {
  width: KLINE_MODAL_WIDTH,
  maxWidth: KLINE_MODAL_WIDTH,
  minHeight: `${KLINE_MODAL_HEIGHT_RATIO * 100}vh`,
  boxSizing: 'border-box',
}

/**
 * 无强制高度的变体：供内容不止图表的弹窗使用（多 Tab 切换、图表+可滚动表格等）。
 * 这类弹窗卡片高度由内容决定，强钉 95vh 会在无图表的 Tab 或短内容下撑出大片空白；
 * 其图表高度自适应仍可用（实测开销一次反推，不依赖卡片被钉高）。
 */
export const KLINE_MODAL_STYLE_AUTO = {
  width: KLINE_MODAL_WIDTH,
  maxWidth: KLINE_MODAL_WIDTH,
  boxSizing: 'border-box',
}

export const KLINE_MODAL_CONTENT_STYLE = {
  overflow: 'hidden',
  minWidth: 0,
  boxSizing: 'border-box',
}

/** 弹窗卡片占视口高度的比例（与 KLINE_MODAL_STYLE 的 minHeight 保持一致） */
const KLINE_CARD_BUDGET_RATIO = KLINE_MODAL_HEIGHT_RATIO
/** 图表高度下限，防止小窗口下把图压没 */
const KLINE_MIN_CHART_PX = 320
/** 图表外还有可滚动内容时，图表按视口高度取比例值 */
const KLINE_SCROLLABLE_RATIO = 0.55
const KLINE_SCROLLABLE_MAX_PX = 700
const KLINE_SCROLLABLE_MIN_PX = 400

interface KlineModalFitOptions {
  /** 首次渲染的高度基准 */
  initialHeight?: number
  /**
   * 弹窗内除图表外还有其它可滚动内容（卡片/表格）时置 true。
   *
   * 这类弹窗的卡片高度会被内容上限（content-style 的 maxHeight）钉住，不再随图表高度变化，
   * 而下面的 fitKlineChart 是「按实测卡片高度反推」的反馈式收敛，前提正是卡片高度跟随图表——
   * 前提不成立时每轮都会算出同一个正增量，图表无限增高且永不收敛。
   * 故这些弹窗改用按视口比例的固定高度，不参与收敛。
   */
  scrollable?: boolean
}

export function useKlineModalFit(wrapRef: Ref<HTMLElement | null>, options: KlineModalFitOptions = {}) {
  const winHeight = ref(typeof window !== 'undefined' ? window.innerHeight : 800)
  const initialHeight = options.initialHeight ?? 420
  const scrollable = options.scrollable === true

  function ratioHeight() {
    // 每次都以当前实际软件窗口高度计算，不用挂载时缓存的旧值
    const vh = typeof window !== 'undefined' ? window.innerHeight : 800
    return Math.min(KLINE_SCROLLABLE_MAX_PX, Math.max(KLINE_SCROLLABLE_MIN_PX, Math.round(vh * KLINE_SCROLLABLE_RATIO)))
  }

  // 首次渲染基准同样以当前实际窗口高度计算（attach 后会立即用实时高度重新拟合校正）
  const chartHeight = ref(scrollable ? ratioHeight() : Math.max(initialHeight, (typeof window !== 'undefined' ? window.innerHeight : 800) - 230))
  let observer: ResizeObserver | null = null
  /** attach 调度的延迟补量定时器，detach 时统一清理 */
  let refitTimers: ReturnType<typeof setTimeout>[] = []

  /**
   * 卡片查找：preset="card" 的模态卡片同时带 n-modal 与 n-card class，
   * 而组件内部可能还有自己的 n-card 包裹层，故优先取 n-modal。
   */
  function cardOf(el: HTMLElement | null): HTMLElement | null {
    if (!el || !el.closest) return null
    return (el.closest('.n-modal') ?? el.closest('.n-card')) as HTMLElement | null
  }

  /**
   * 组件内除图表外还有工具条/图例/提示行等固定开销（且会随数据加载变化），
   * 用固定值估算必然对不上——算小了留白、算大了弹窗出现滚动条。
   * 这里按实测反推：图表外开销 = 卡片实测高 - 图表容器实测高（DOM 实测，不用响应式值，
   * 避免测量时 DOM 尚未跟上响应式更新导致的开销错位），图表高 = 视口预算 - 开销。
   * 卡片高度已被 minHeight 钉在预算值，因此一次计算即可铺满，无需依赖反馈式收敛。
   */
  function fitKlineChart() {
    const el = wrapRef.value
    const card = cardOf(el)
    if (!card || !el) return
    // 以当前实际软件窗口高度计算（不依赖挂载时缓存的 winHeight，窗口改变大小后也能立即适应）
    const budget = Math.round(window.innerHeight * KLINE_CARD_BUDGET_RATIO)
    // 注意：不能用 card.offsetHeight - el.offsetHeight 反推开销——
    // 卡片被 minHeight:95vh 钉在预算值时，该差值恒等于 budget - 当前图表高度，
    // 代回公式得 next = budget - (budget - cur) = cur，是自引用固定点，图表高度永远冻结在初始值。
    // 改为直接测量与图表高度无关的真实开销：卡片头 + 内容区上下 padding + 边框余量
    const header = (card.querySelector('.n-card-header') as HTMLElement | null)?.offsetHeight ?? 0
    const content = el.parentElement
    let pad = 0
    if (content) {
      const cs = getComputedStyle(content)
      pad = (parseFloat(cs.paddingTop) || 0) + (parseFloat(cs.paddingBottom) || 0)
    }
    const chrome = header + pad + 2
    const next = Math.max(KLINE_MIN_CHART_PX, budget - chrome)
    if (Math.abs(next - chartHeight.value) > 4) chartHeight.value = next
  }

  function onWinResize() {
    winHeight.value = window.innerHeight
    if (scrollable) {
      chartHeight.value = ratioHeight()
      return
    }
    fitKlineChart()
  }

  /** 弹窗打开后（内容已渲染）量一次，并对后续尺寸变化保持跟随 */
  async function attach(attempt = 0) {
    await nextTick()
    window.addEventListener('resize', onWinResize)
    if (scrollable) {
      chartHeight.value = ratioHeight()
      return
    }
    const el = wrapRef.value
    // 模态内容是懒渲染的，偶发一帧内还拿不到元素，重试几帧即可
    if (!el) {
      if (attempt < 5) requestAnimationFrame(() => attach(attempt + 1))
      return
    }
    fitKlineChart()
    // 组件内工具条/信号汇总会随数据加载分帧变高，定时补量几次；
    // ResizeObserver 负责后续持续跟随（含窗口缩放、左侧指标栏收起展开）
    for (const delay of [300, 900]) {
      const t = setTimeout(fitKlineChart, delay)
      refitTimers.push(t)
    }
    if (typeof ResizeObserver === 'undefined') return
    if (observer) observer.disconnect()
    observer = new ResizeObserver(() => fitKlineChart())
    observer.observe(el)
  }

  function detach() {
    window.removeEventListener('resize', onWinResize)
    if (observer) observer.disconnect()
    observer = null
    refitTimers.forEach(clearTimeout)
    refitTimers = []
  }

  onBeforeUnmount(detach)

  return { chartHeight, attach, detach, fitKlineChart }
}