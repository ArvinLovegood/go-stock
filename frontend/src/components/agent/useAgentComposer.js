import { computed, ref } from 'vue'
import { ListFilesystemSkills } from '../../../wailsjs/go/main/AgentService'
import { SearchStock } from '../../../wailsjs/go/main/StockService'

const STORAGE_KEY_SKILL_ID = 'go-stock-agent-skill-id'

export function useAgentComposer({ inputValue, showHint, followListRaw, sendMessage }) {
  const skills = ref([])
  const selectedSkillDirs = ref([])
  const selectedSkills = computed(() =>
    selectedSkillDirs.value
      .map(d => skills.value.find(s => s.dirName === d))
      .filter(Boolean)
  )
function isSkillSelected(dirName) {
  return selectedSkillDirs.value.includes(dirName)
}
// 技能名在输入框/提交文本中的标记格式
function skillMarker(name) {
  return '@' + name
}
// 技能菜单浮层状态
const skillMenuVisible = ref(false)
const skillMenuIndex = ref(0)
const skillFilterText = ref('')
// 过滤后的技能列表
const filteredSkills = computed(() => {
  const kw = skillFilterText.value.trim().toLowerCase()
  if (!kw) return skills.value
  return skills.value.filter(s =>
    s.name.toLowerCase().includes(kw) || (s.description || '').toLowerCase().includes(kw)
  )
})
const sysPromptDisabled = computed(() => selectedSkillDirs.value.length > 0)

// 加载技能列表并恢复缓存选择（与技能管理页面同源：文件系统技能，支持多选）。
// 停用技能（技能管理页开关关闭）不进入可选列表，已选中的停用技能会被自动移除。
function loadSkills() {
  ListFilesystemSkills().then(res => {
    skills.value = (Array.isArray(res) ? res : []).filter(s => !s.disabled)
    // 已选技能中若有被停用的，自动移除并同步持久化
    if (selectedSkillDirs.value.length) {
      const valid = selectedSkillDirs.value.filter(d => skills.value.some(s => s.dirName === d))
      if (valid.length !== selectedSkillDirs.value.length) {
        selectedSkillDirs.value = valid
        persistSkills()
      }
    }
    if (!selectedSkillDirs.value.length) {
      const cached = localStorage.getItem(STORAGE_KEY_SKILL_ID)
      if (cached) {
        const dirs = cached.split(',').filter(d => skills.value.some(s => s.dirName === d))
        if (dirs.length) selectedSkillDirs.value = dirs
      }
    }
  }).catch(() => {})
}

// 持久化已选技能（逗号分隔，支持多选）
function persistSkills() {
  if (selectedSkillDirs.value.length) {
    localStorage.setItem(STORAGE_KEY_SKILL_ID, selectedSkillDirs.value.join(','))
  } else {
    localStorage.removeItem(STORAGE_KEY_SKILL_ID)
  }
}

// 检测输入框内容是否为 / 斜杠指令（匹配最后一个 / 开头的词，便于在已选技能标记后继续追加）
function checkSlashCommand(val) {
  const m = val.match(/(?:^|\s)\/([^\s]*)$/)
  if (m) {
    skillFilterText.value = m[1]
    skillMenuVisible.value = true
    skillMenuIndex.value = 0
    stockMenuVisible.value = false
  } else {
    skillMenuVisible.value = false
  }
}

// ---- / 斜杠快捷指令（参考 Cursor/豆包）：预设提示词模板，与技能菜单合并展示、统一键盘导航 ----
const slashCommands = [
  { cmd: '/复盘', desc: '今日A股全面复盘', text: '帮我做今日A股复盘：大盘走势、领涨领跌板块、市场情绪和明日关注要点' },
  { cmd: '/对比', desc: '多只个股横向对比', text: '帮我对比分析以下几只股票的基本面、技术面和资金面，并给出综合排序：' },
  { cmd: '/盯盘', desc: '盘中快速盯盘要点', text: '现在是盘中时段，请快速分析当前大盘走势与板块异动，给出盯盘要点和需要警惕的信号' },
  { cmd: '/估值', desc: '个股估值水平分析', text: '请结合历史估值分位与同行业对比，分析这只股票当前估值是高估还是低估（股票：' }
]

const filteredSlashCommands = computed(() => {
  const kw = skillFilterText.value.trim().toLowerCase()
  if (!kw) return slashCommands
  return slashCommands.filter(c =>
    c.cmd.slice(1).toLowerCase().includes(kw) || c.desc.toLowerCase().includes(kw)
  )
})

// 合并导航列表：指令在前、技能在后，skillMenuIndex 作为统一索引
const slashMenuItems = computed(() => [
  ...filteredSlashCommands.value.map(c => ({
    type: 'cmd', key: c.cmd, icon: '⌨️', name: c.cmd, desc: c.desc, cmd: c
  })),
  ...filteredSkills.value.map(s => ({
    type: 'skill', key: s.dirName, icon: isSkillSelected(s.dirName) ? '✅' : '🎯', name: s.name, desc: s.description, skill: s
  }))
])

// 统一分发：指令条目填入提示词模板，技能条目走原有多选逻辑
function selectSlashItem() {
  const item = slashMenuItems.value[skillMenuIndex.value]
  if (!item) return
  if (item.type === 'cmd') {
    inputValue.value = inputValue.value.replace(/(?:^|\s)\/[^\s]*$/, item.cmd.text)
    skillMenuVisible.value = false
    showHint(`已插入指令「${item.cmd.cmd}」模板，请补充股票代码或细节`)
    return
  }
  selectSkillFromMenu()
}

// ---- @ 股票联想：输入 @关键词 防抖搜索东财智能选股接口，选中后替换为 股票名称(代码) ----
// 另含引用特殊条目（参考 Cursor @files 上下文注入）：@我的持仓 / @我的自选股，
// 发送时由 expandAtReferences 将标记展开为上下文数据块（数据来自 GetFollowList）。
const stockMenuVisible = ref(false)
const stockMenuIndex = ref(0)
const stockResults = ref([])
let stockSearchTimer = null

// @引用 标记与消息正文中的展开块前缀
const AT_REF_POSITION_MARKER = '@我的持仓'
const AT_REF_WATCHLIST_MARKER = '@我的自选股'
const AT_SPECIAL_ITEMS = [
  { special: 'positions', icon: '💰', name: AT_REF_POSITION_MARKER.slice(1), match: ['持仓', '仓位', '成本'], desc: '发送时注入持仓成本/现价/盈亏' },
  { special: 'watchlist', icon: '📌', name: AT_REF_WATCHLIST_MARKER.slice(1), match: ['自选', '关注'], desc: '发送时注入全部自选股列表' }
]

// 输入统一入口：/ 触发技能+指令菜单，@ 触发股票联想与引用条目（互斥，技能菜单优先）
function onInputUpdate(val) {
  checkSlashCommand(val)
  checkAtMention(val)
}

function checkAtMention(val) {
  const m = val.match(/(?:^|\s)@([^\s]*)$/)
  // 技能菜单打开时不出股票菜单
  if (!m || skillMenuVisible.value) {
    stockMenuVisible.value = false
    stockResults.value = []
    return
  }
  const kw = m[1]
  const matchedSpecials = AT_SPECIAL_ITEMS
    .filter(s => !kw || s.name.includes(kw) || s.match.some(k => k.startsWith(kw) || k.includes(kw)))
    .map(s => ({ ...s }))
  // @ 后为空：直接显示引用条目，不触发网络搜索
  if (!kw) {
    stockResults.value = matchedSpecials
    stockMenuIndex.value = 0
    stockMenuVisible.value = matchedSpecials.length > 0
    return
  }
  if (stockSearchTimer) clearTimeout(stockSearchTimer)
  stockSearchTimer = setTimeout(async () => {
    let searched = []
    try {
      const res = await SearchStock(kw)
      const dataList = res && res.code === 100 && res.data?.result?.dataList ? res.data.result.dataList : []
      // 按代码去重（接口偶尔对同一标的返回多条），再截断条数
      const seen = new Set()
      searched = dataList
        .map(r => ({
          name: r.SECURITY_NAME_ABBR || r.SECURITY_NAME || '',
          code: r.SECURITY_CODE || '',
          market: (r.MARKET_SHORT_NAME || '').toLowerCase()
        }))
        .filter(s => {
          if (!s.code || !s.name || seen.has(s.code)) return false
          seen.add(s.code)
          return true
        })
        .slice(0, 8)
    } catch (_) {
      searched = []
    }
    stockResults.value = [...matchedSpecials, ...searched]
    stockMenuIndex.value = 0
    stockMenuVisible.value = stockResults.value.length > 0
  }, 300)
}

// 选中条目：引用条目插入 @标记（发送时展开为数据块）；股票条目替换为 股票名称(代码)
function selectStockFromMenu() {
  const s = stockResults.value[stockMenuIndex.value]
  if (!s) return
  if (s.special) {
    const marker = s.special === 'positions' ? AT_REF_POSITION_MARKER : AT_REF_WATCHLIST_MARKER
    inputValue.value = inputValue.value.replace(/(?:^|\s)@[^\s]*$/, ' ' + marker + ' ')
    stockMenuVisible.value = false
    stockResults.value = []
    showHint(`已插入引用「${s.name}」，发送时将自动附上${s.special === 'positions' ? '持仓明细' : '自选股列表'}`)
    return
  }
  inputValue.value = inputValue.value.replace(/(?:^|\s)@[^\s]*$/, ' ' + s.name + '(' + s.market + s.code + ') ')
  stockMenuVisible.value = false
  stockResults.value = []
  showHint(`已插入股票「${s.name}(${s.market}${s.code})」`)
}

// 将消息文本中的 @引用 标记展开为上下文数据块（引用块在前、正文在后），无标记时原样返回
function expandAtReferences(text) {
  let body = text
  const blocks = []
  const stocks = followListRaw.value || []
  const itemName = it => it.Name || it.StockName || it.stockName || it.name || ''
  const itemCode = it => it.StockCode || it.stockCode || it.code || ''
  if (text.includes(AT_REF_POSITION_MARKER)) {
    body = body.split(AT_REF_POSITION_MARKER).join('')
    const held = stocks.filter(s => (s.Volume ?? 0) > 0)
    if (held.length) {
      const lines = held.map(s => {
        const cost = Number(s.CostPrice ?? 0)
        const price = Number(s.Price ?? 0)
        const pnl = cost > 0 && price > 0 ? `，浮盈 ${(((price - cost) / cost) * 100).toFixed(2)}%` : ''
        return `- ${itemName(s)}(${itemCode(s)})：成本 ${cost.toFixed(2)}，现价 ${price.toFixed(2)}，持仓 ${s.Volume ?? 0} 股${pnl}`
      })
      blocks.push('【引用 · 我的持仓】\n' + lines.join('\n') + '\n请优先结合以上持仓成本分析盈亏与操作建议。')
    } else {
      blocks.push('【引用 · 我的持仓】（当前未设置持仓成本，请提示我先在股票列表为个股设置成本与持仓量）')
    }
  }
  if (text.includes(AT_REF_WATCHLIST_MARKER)) {
    body = body.split(AT_REF_WATCHLIST_MARKER).join('')
    if (stocks.length) {
      const MAX_ITEMS = 30
      const items = stocks.slice(0, MAX_ITEMS).map(s => `${itemName(s)}(${itemCode(s)})`)
      const more = stocks.length > MAX_ITEMS ? ` 等共 ${stocks.length} 只` : ''
      blocks.push('【引用 · 我的自选股】\n' + items.join('、') + more)
    } else {
      blocks.push('【引用 · 我的自选股】（自选股列表为空）')
    }
  }
  if (!blocks.length) return text
  const cleaned = body.replace(/\s{2,}/g, ' ').trim()
  return blocks.join('\n\n') + '\n\n' + cleaned
}

// 处理输入框按键：股票菜单 / 技能菜单可见时拦截导航键（股票菜单优先）
function handleInputKeydown(e) {
  if (stockMenuVisible.value && stockResults.value.length > 0) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      stockMenuIndex.value = (stockMenuIndex.value + 1) % stockResults.value.length
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      stockMenuIndex.value = (stockMenuIndex.value - 1 + stockResults.value.length) % stockResults.value.length
    } else if (e.key === 'Enter') {
      e.preventDefault()
      e.stopPropagation()
      selectStockFromMenu()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      stockMenuVisible.value = false
    }
    return
  }
  if (skillMenuVisible.value && slashMenuItems.value.length > 0) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      skillMenuIndex.value = (skillMenuIndex.value + 1) % slashMenuItems.value.length
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      skillMenuIndex.value = (skillMenuIndex.value - 1 + slashMenuItems.value.length) % slashMenuItems.value.length
    } else if (e.key === 'Enter') {
      e.preventDefault()
      e.stopPropagation()
      selectSlashItem()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      skillMenuVisible.value = false
    }
  }
}

// 回车发送守卫：股票/技能菜单打开时回车用于选择，不发送消息
function onEnterKey() {
  if (stockMenuVisible.value && stockResults.value.length > 0) {
    return
  }
  if (skillMenuVisible.value && slashMenuItems.value.length > 0) {
    return
  }
  sendMessage()
}

// 从浮层选中/取消技能（可多选）：技能名以 @技能名 追加到输入框，随消息一起提交
function selectSkillFromMenu() {
  // 合并导航列表中技能条目在指令之后，须从 slashMenuItems 按统一索引取，避免 filteredSkills 索引偏移
  const item = slashMenuItems.value[skillMenuIndex.value]
  const skill = item && item.type === 'skill' ? item.skill : null
  if (!skill) return
  if (isSkillSelected(skill.dirName)) {
    removeSkill(skill.dirName)
    return
  }
  // 先移除输入框末尾的 /xxx 过滤词，再追加技能名标记
  inputValue.value = inputValue.value.replace(/(?:^|\s)\/[^\s]*$/, '')
  selectedSkillDirs.value.push(skill.dirName)
  persistSkills()
  // 技能名追加到输入框，作为提示随消息一起提交
  const marker = skillMarker(skill.name)
  if (!inputValue.value.includes(marker)) {
    inputValue.value = (inputValue.value ? inputValue.value.trimEnd() + ' ' : '') + marker + ' '
  }
  // 菜单保持打开便于继续多选
  skillFilterText.value = ''
  skillMenuIndex.value = 0
  skillMenuVisible.value = true
  showHint(`已选择技能「${skill.name}」，技能名已加入输入框，将随消息一起提交`)
}

// 移除已选技能：同步删除输入框中对应的 @技能名 标记
function removeSkill(dirName) {
  const idx = selectedSkillDirs.value.indexOf(dirName)
  if (idx < 0) return
  selectedSkillDirs.value.splice(idx, 1)
  persistSkills()
  const s = skills.value.find(x => x.dirName === dirName)
  if (s) {
    const marker = skillMarker(s.name)
    // 删除标记及其后跟随的多余空格（技能名做正则转义，避免特殊字符干扰）
    const escaped = marker.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    inputValue.value = inputValue.value
      .replace(new RegExp(escaped + '\\s*', 'g'), '')
      .replace(/\s{2,}/g, ' ')
      .trimStart()
  }
}

  return {
    skills,
    selectedSkillDirs,
    selectedSkills,
    skillMarker,
    skillMenuVisible,
    skillMenuIndex,
    sysPromptDisabled,
    loadSkills,
    slashMenuItems,
    selectSlashItem,
    stockMenuVisible,
    stockMenuIndex,
    stockResults,
    onInputUpdate,
    selectStockFromMenu,
    expandAtReferences,
    handleInputKeydown,
    onEnterKey,
    removeSkill,
  }
}
