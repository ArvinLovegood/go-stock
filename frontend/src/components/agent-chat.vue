<template>
  <div class="chat-box">
    <!-- 消息区：复用 FloatingAgentAssistant 的 MessageGroup 展示组件（问答组 + 折叠面板），
         流式/解析/反馈等业务逻辑保留在本组件内 -->
    <div class="chat-body">
      <NScrollbar ref="scrollbarRef" class="chat-scroll" @scroll="onMsgScroll">
        <div class="message-list">
          <MessageGroup
              v-for="(group, groupIndex) in messageGroups"
              :key="group.id"
              :group="group"
              :group-index="groupIndex"
              :is-last="groupIndex === messageGroups.length - 1"
              :is-stream-load="isStreamLoad"
              :theme="theme"
              :expanded="isGroupExpanded(groupIndex)"
              :reasoning-map="reasoningExpandedMap"
              simple-mode
              @toggle-expand="toggleGroup"
              @toggle-reasoning="toggleReasoning"
              @edit="resetLastTurn(true)"
              @copy="copyGroupContent(group)"
              @feedback="(r) => submitFeedback(group.assistantMsg, r)"
              @open-feedback="openFeedbackDialog(group.assistantMsg)"
              @regenerate="resetLastTurn(false)"
          />
        </div>
      </NScrollbar>
      <!-- 回到底部悬浮按钮：上翻阅读历史时出现在消息区右下角（对齐 FloatingAgentAssistant） -->
      <button v-if="userScrolledUp" class="scroll-bottom-btn" :class="{ dark: darkThemeMode }" title="回到底部（恢复跟随最新输出）" @click="backBottom">↓</button>
    </div>

    <!-- 输入区：布局对齐 FloatingAgentAssistant（footer 行内 selects + 输入行 内联 中断/发送 按钮） -->
    <div class="chat-footer">
      <div class="chat-footer-row">
        <NSelect
            v-model:value="selectValue"
            :options="selectOptions"
            label-field="name" value-field="ID"
            size="small"
            class="chat-footer-select"
        />
        <NSelect
            v-model:value="agentMode"
            :options="agentModeOptions"
            size="small"
            class="chat-footer-agent-mode-select"
        />
        <NPopconfirm @positive-click="clearConfirm">
          <template #trigger>
            <NButton size="small" quaternary title="清空对话记录">🗑</NButton>
          </template>
          确认清空当前对话记录？
        </NPopconfirm>
      </div>
      <div class="chat-footer-input">
        <NInput
            v-model:value="inputValue"
            type="textarea"
            placeholder="输入消息，回车发送... (Shift+Enter 换行)"
            :autosize="{ minRows: 2, maxRows: 4 }"
            @keydown="handleInputKeydown"
        />
        <NButton
            v-if="isStreamLoad"
            type="warning"
            quaternary
            class="chat-footer-abort"
            @click="onStop"
        >
          中断
        </NButton>
        <NButton type="primary" :loading="isStreamLoad" @click="inputEnter">发送</NButton>
      </div>
    </div>

    <!-- 👎 反馈理由弹窗：采集纠正原因，供画像学习"需规避项/偏好格式" -->
    <n-modal
      v-model:show="feedbackDialogShow"
      preset="dialog"
      title="这个回答哪里不行？"
      positive-text="提交反馈"
      negative-text="跳过"
      @positive-click="confirmFeedbackSubmit"
      @negative-click="submitFeedbackSkip"
      @close="submitFeedbackSkip"
    >
      <div style="display:flex; flex-direction:column; gap:8px; text-align:left;">
        <n-select
          v-model:value="feedbackReasonPreset"
          :options="feedbackReasonOptions"
          placeholder="选择主要问题（可选）"
          clearable
          size="small"
        />
        <n-input
          v-model:value="feedbackReasonText"
          type="textarea"
          placeholder="补充说明（可选，例如：没结合我的持仓成本）"
          :rows="2"
          maxlength="200"
          show-count
        />
      </div>
    </n-modal>
  </div>
</template>
<script setup lang="ts">
import {ref, computed, watch, nextTick, onMounted, onBeforeUnmount, onBeforeMount} from 'vue';
const loading = ref(false);

const inputValue = ref('');
// 流式数据加载中
const isStreamLoad = ref(false);
let formatTimer = null

const scrollbarRef = ref(null);
const userScrolledUp = ref(false);

import {NButton, NInput, NPopconfirm, NScrollbar, NSelect} from "naive-ui";
import { GetConfig } from '../../wailsjs/go/main/SystemService'
import { GetAiConfigs, SubmitAgentFeedback } from '../../wailsjs/go/main/AgentService'
import { AbortChatWithAgentBySession, ChatWithAgent } from '../../wailsjs/go/main/AgentService';
import {models} from '../../wailsjs/go/models';
import {EventsOff, EventsOn} from '../../wailsjs/runtime'
import {stripToolMetaMarkers} from './agent/format.js';
import MessageGroup from './agent/MessageGroup.vue';

const AGENT_CHAT_SESSION_ID = `agent-chat-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;

// MdPreview 主题（light/dark），由系统设置驱动
const darkThemeMode = ref(false);
const theme = computed(() => (darkThemeMode.value ? 'dark' : 'light'));

const selectOptions = ref([]);
// ===== 偏好开关：与 FloatingAgentAssistant 复用同一批 localStorage 存储键，
// 两个页面共享思考模式/记忆模式/Agent 模式/模型选择配置 =====
const STORAGE_KEY_MODEL_ID = 'go-stock-agent-last-model-id'
const STORAGE_KEY_THINKING_MODE = 'go-stock-agent-thinking-mode'
const STORAGE_KEY_MEMORY_MODE = 'go-stock-agent-memory-mode'
const STORAGE_KEY_MEMORY_COUNT = 'go-stock-agent-memory-count'
const STORAGE_KEY_AGENT_MODE = 'go-stock-agent-mode'

function loadBool(key, fallback) {
  const v = localStorage.getItem(key)
  if (v === null) return fallback
  return v === 'true'
}
function loadNum(key, fallback) {
  const v = localStorage.getItem(key)
  if (v === null || v === '') return fallback
  const n = Number(v)
  return Number.isNaN(n) ? fallback : n
}

const selectValue = ref(localStorage.getItem(STORAGE_KEY_MODEL_ID) || "default");
const thinkingMode = ref(loadBool(STORAGE_KEY_THINKING_MODE, true))
const memoryMode = ref(loadBool(STORAGE_KEY_MEMORY_MODE, false))
const memoryCount = ref(loadNum(STORAGE_KEY_MEMORY_COUNT, 1))
const agentMode = ref(localStorage.getItem(STORAGE_KEY_AGENT_MODE) || 'deepagents')
const agentModeOptions = [
  { label: '🤖 自动', value: 'auto' },
  { label: '⚡ 快速', value: 'react' },
  { label: '🧠 规划', value: 'plan_execute' },
  { label: '🔬 DeepAgents', value: 'deepagents' },
]

// 偏好持久化：与 FloatingAgentAssistant 同键写入，双向同步
watch(agentMode, (v) => localStorage.setItem(STORAGE_KEY_AGENT_MODE, v))
watch(selectValue, (v) => localStorage.setItem(STORAGE_KEY_MODEL_ID, String(v)))
watch(thinkingMode, (v) => localStorage.setItem(STORAGE_KEY_THINKING_MODE, String(v)))
watch(memoryMode, (v) => localStorage.setItem(STORAGE_KEY_MEMORY_MODE, String(v)))
watch(memoryCount, (v) => localStorage.setItem(STORAGE_KEY_MEMORY_COUNT, String(v)))

// 折叠面板展开状态表（键与 MessageGroup 约定一致：assistantIndex / p-idx / t-idx / r-idx / j-idx）
const reasoningExpandedMap = ref({})
// 问答组展开状态（MessageGroup 组标题栏折叠）
const expandedGroups = ref(new Set());

const messageGroups = computed(() => {
  // chatList 为倒序存储（index 0 = 最新消息），展示前反转为时间正序并按问答配对
  const chronological = [...chatList.value].reverse()
  const groups = []
  let currentGroup = null
  for (let i = 0; i < chronological.length; i++) {
    const msg = chronological[i]
    if (msg.role === 'user') {
      if (currentGroup) groups.push(currentGroup)
      currentGroup = { id: 'g' + i, userMsg: msg, userIndex: i, assistantMsg: null, assistantIndex: -1 }
    } else if (msg.role === 'assistant' && currentGroup) {
      currentGroup.assistantMsg = msg
      currentGroup.assistantIndex = i
    }
  }
  if (currentGroup) groups.push(currentGroup)
  return groups
})

watch(() => messageGroups.value.length, (len) => {
  // 新问答组默认展开
  for (let i = 0; i < len; i++) expandedGroups.value.add(i)
}, { immediate: true })

function isGroupExpanded(groupIndex) {
  return expandedGroups.value.has(groupIndex)
}

function toggleGroup(groupIndex) {
  if (expandedGroups.value.has(groupIndex)) expandedGroups.value.delete(groupIndex)
  else expandedGroups.value.add(groupIndex)
}

function toggleReasoning(key) {
  reasoningExpandedMap.value = { ...reasoningExpandedMap.value, [key]: !reasoningExpandedMap.value[key] }
}

// formatTokens 大数值缩写为 k（如 1,234 → 1.2k，12,345 → 12.3k），提升可读性；
// 悬停 title 仍展示精确值。
function formatTokens(n) {
  if (n == null) return '0'
  if (n >= 1000) return (n / 1000).toFixed(1).replace(/\.0$/, '') + 'k'
  return String(n)
}

// 定义事件处理函数，方便在挂载和卸载时管理
function getStepDotClass(step) {
  if (step.includes('✅')) return 'step-done'
  if (step.includes('🔧')) return 'step-tool'
  if (step.includes('⚡') || step.includes('🧠') || step.includes('📋') || step.includes('🔄')) return 'step-active'
  return ''
}

// ---- 工具调用过程卡片 ----
// 后端把工具活动编码进 [STEP] 文本流：🔧 调用工具：name(args) / ✅ name 返回结果（N字）/ ⚠️ ...失败。
// 这里将其解析为结构化卡片并维护状态机：running → success / error / stopped。
// 另兼容部分路径透传的结构化 tool_calls（含 id，参数可能分片到达）。

// ---- 任务清单进度面板（规划模式） ----
// 两种数据源，均为完整快照，新快照整体替换旧清单：
// 1) DeepAgents write_todos：[STEP]📝 任务清单更新（N项：X完成/Y进行中/Z待执行）\n  ✅/🔄/⏳ 各项
// 2) PlanExecute content 清单：模型按提示词约定输出 "- [1] 步骤描述 [pending|in_progress|completed]"

// 解析 [STEP]📝 文本为 todos 数组；非清单文本或解析不出条目时返回 null（走原步骤列表兜底）
function parseTodosSnapshot(text) {
  if (!text) return null
  const trimmed = text.replace(/^📝\s*/, '').trim()
  if (!/^任务清单更新|^任务规划|^计划[:：]/.test(trimmed)) return null
  const lines = trimmed.split('\n').map(l => l.trim()).filter(Boolean)
  const items = []
  for (const line of lines.slice(1)) {
    let m
    if ((m = line.match(/^✅\s*(.+)$/))) {
      items.push({ text: m[1].trim(), status: 'completed' })
    } else if ((m = line.match(/^🔄\s*(.+?)(?:（进行中）)?$/))) {
      items.push({ text: m[1].trim(), status: 'in_progress' })
    } else if ((m = line.match(/^⏳\s*(.+)$/))) {
      items.push({ text: m[1].trim(), status: 'pending' })
    } else if ((m = line.match(/^\d+[.、)）]\s*(.+)$/))) {
      items.push({ text: m[1].trim(), status: 'pending' })
    }
  }
  return items.length > 0 ? items : null
}

// 从 content 累积文本中提取 PlanExecute 提示词约定的任务清单（至少 2 条才认定为清单）
// 提示词要求模型每完成一步重新输出整份清单，累积文本会包含多轮快照；
// 只取最后一个连续清单块（最新快照），否则新旧状态混杂、条目重复，清单看起来"不更新"
function extractPlanChecklist(raw) {
  if (!raw) return null
  const re = /^-\s*\[\d+\]\s*(.+?)\s*\[(pending|in_progress|completed)\]\s*$/
  let latest = null
  let cur = []
  for (const line of raw.split('\n')) {
    const m = line.match(re)
    if (m) {
      cur.push({ text: m[1], status: m[2] })
    } else if (cur.length > 0) {
      if (cur.length >= 2) latest = cur
      cur = []
    }
  }
  if (cur.length >= 2) latest = cur
  return latest
}

function todosProgress(item) {
  const todos = item.todos || []
  const done = todos.filter(t => t.status === 'completed').length
  return `${done}/${todos.length} 完成`
}

function todosRunning(item) {
  return (item.todos || []).some(t => t.status === 'in_progress')
}

// 执行步骤列表只保留阶段/规划类信息；工具开始与完成事件、清单快照已升级为独立面板，不再重复展示
function visibleSteps(item) {
  return (item.steps || []).filter(s => {
    const t = s.trim()
    if (/调用工具[:：]/.test(t) || /✅\s*\S+\s*返回结果/.test(t)) return false
    if (/^📝/.test(t) || /^任务清单更新/.test(t) || /^任务规划|^计划[:：]/.test(t)) return false
    return true
  })
}

function toolCardsRunning(item) {
  return (item.toolCards || []).some(c => c.status === 'running')
}

function runningToolName(item) {
  const c = (item.toolCards || []).find(c => c.status === 'running')
  return c ? `正在调用 ${c.name}` : ''
}

function formatCardDuration(ms) {
  if (ms == null || ms < 0) return ''
  if (ms < 60000) return (ms / 1000).toFixed(1).replace(/\.0$/, '') + 's'
  return Math.floor(ms / 60000) + 'm' + Math.round((ms % 60000) / 1000) + 's'
}

// 参数预览：JSON 对象取 key=value 拼接，数组报项数，其余截断原文
function buildArgsPreview(args) {
  const raw = (args || '').trim()
  if (!raw) return ''
  try {
    const obj = JSON.parse(raw)
    if (Array.isArray(obj)) return `${obj.length} 项`
    if (typeof obj === 'object' && obj !== null) {
      const pairs = Object.entries(obj).map(([k, v]) => {
        let s = typeof v === 'string' ? v : JSON.stringify(v)
        if (s && s.length > 24) s = s.slice(0, 24) + '…'
        return `${k}=${s}`
      })
      const out = pairs.join(' ')
      return out.length > 60 ? out.slice(0, 60) + '…' : out
    }
  } catch {}
  return raw.length > 60 ? raw.slice(0, 60) + '…' : raw
}

// 最新一条 assistant 消息在时间正序中的下标（chatList 反转后末位）
function newestAssistantIndex() {
  return chatList.value.length - 1
}

function autoExpandToolCards(item) {
  if (item === chatList.value[0]) {
    const ai = newestAssistantIndex()
    reasoningExpandedMap.value = { ...reasoningExpandedMap.value, ['t-' + ai]: true }
  }
}

function pushToolCard(item, name, args) {
  if (!item.toolCards) item.toolCards = []
  const last = item.toolCards[item.toolCards.length - 1]
  if (last && last.status === 'running' && last.name === name) {
    // 同名且仍在执行的重复预告：去重，参数以更长分片为准
    if ((args || '').length > (last.args || '').length) {
      last.args = args
      last.argsPreview = buildArgsPreview(args)
    }
    return
  }
  item.toolCards.push({ name, args, argsPreview: buildArgsPreview(args), status: 'running', startTs: Date.now(), duration: '' })
  autoExpandToolCards(item)
}

function completeToolCard(item, name, status) {
  const cards = item.toolCards || []
  for (let i = cards.length - 1; i >= 0; i--) {
    if (cards[i].status === 'running' && (!name || cards[i].name === name)) {
      cards[i].status = status
      cards[i].endTs = Date.now()
      cards[i].duration = formatCardDuration(cards[i].endTs - cards[i].startTs)
      if (name) break
    }
  }
}

// 停止/结束时收尾：仍在运行的卡片标记为已停止，避免空转 spinner
function stopRunningToolCards(item) {
  completeToolCard(item, null, 'stopped')
}

// 从一段 [STEP] 文本中按出现顺序解析工具事件（一个分片可能同时含完成与新调用）
function updateToolCardsFromStep(item, text) {
  if (!text) return
  if (text.includes('⚠️') && (text.includes('失败') || text.includes('异常'))) {
    completeToolCard(item, null, 'error')
  }
  const events = []
  let m
  const doneRe = /✅\s*([^\s（(]+?)\s*返回结果/g
  while ((m = doneRe.exec(text)) !== null) events.push({ pos: m.index, type: 'done', name: m[1] })
  const callRe = /调用工具[:：]\s*([^\s（(]+?)\s*[（(]/g
  while ((m = callRe.exec(text)) !== null) events.push({ pos: m.index, type: 'call', name: m[1], argsStart: m.index + m[0].length })
  if (!events.length) return
  events.sort((a, b) => a.pos - b.pos)
  for (let i = 0; i < events.length; i++) {
    const ev = events[i]
    if (ev.type === 'call') {
      let end = text.length
      for (let j = i + 1; j < events.length; j++) {
        if (events[j].pos > ev.pos) { end = events[j].pos; break }
      }
      const args = text.slice(ev.argsStart, end).replace(/\s*\n\s*$/, '').replace(/[）)]\s*$/, '')
      pushToolCard(item, ev.name, args)
    } else {
      completeToolCard(item, ev.name, 'success')
    }
  }
}

function startFormatTimer() {
  stopFormatTimer()
  formatTimer = setInterval(() => {
    const lastItem = chatList.value[0]
    if (lastItem && lastItem.role === 'assistant') {
      if (lastItem.rawContent) {
        const fmt = formatMarkdown(lastItem.rawContent)
        lastItem.content = fmt.content
        if (fmt.jsonMarkdown) lastItem.jsonMarkdown = fmt.jsonMarkdown
      }
      if (lastItem.rawReasoning) {
        const fmt = formatMarkdown(lastItem.rawReasoning)
        lastItem.reasoning = fmt.content
      }
    }
  }, 1500)
}

function stopFormatTimer() {
  if (formatTimer) {
    clearInterval(formatTimer)
    formatTimer = null
  }
}

function formatMarkdown(content) {
  if (!content) return { content: '', jsonMarkdown: '' }

  const { content: cleaned, jsonMarkdown } = wrapInlineJson(stripToolMetaMarkers(content))

  let inCodeBlock = false
  const lines = cleaned.split('\n')
  const result = []

  for (let i = 0; i < lines.length; i++) {
    let line = lines[i]
    const trimmed = line.replace(/^[\t ]+/, '')

    if (trimmed.startsWith('```')) {
      inCodeBlock = !inCodeBlock
      if (!inCodeBlock) {
        result.push(trimmed)
        continue
      }
    }

    if (inCodeBlock) {
      result.push(line)
      continue
    }

    if (trimmed !== line && trimmed !== '') {
      line = trimmed
    }

    if (i > 0 && isBlockElement(trimmed)) {
      const prev = result.length > 0 ? result[result.length - 1] : ''
      if (prev !== '' && !isBlockElement(prev.replace(/^[\t ]+/, ''))) {
        result.push('')
      }
    }

    line = splitInlineHeading(line)

    result.push(line)
  }

  return {
    content: result.join('\n'),
    jsonMarkdown
  }
}

function hasMarkdownContent(str) {
  if (!str || typeof str !== 'string') return false
  return /(^|\n)\s*#{1,6}\s/.test(str) ||
    /(^|\n)\s*\|/.test(str) ||
    /(^|\n)\s*---/.test(str) ||
    /(^|\n)\s*[-*+]\s/.test(str) ||
    /(^|\n)\s*>\s/.test(str) ||
    /(^|\n)\s*```/.test(str)
}

function extractMarkdownFromJson(obj) {
  if (typeof obj === 'string') return obj
  if (Array.isArray(obj)) {
    const items = obj.map(item => typeof item === 'string' ? item : JSON.stringify(item, null, 2))
    return items.join('\n\n')
  }
  if (typeof obj === 'object' && obj !== null) {
    for (const key of ['response', 'content', 'text', 'result', 'answer', 'message', 'output']) {
      if (obj[key] != null) {
        const val = obj[key]
        if (typeof val === 'string' && hasMarkdownContent(val)) return val
        if (typeof val === 'object') {
          const extracted = extractMarkdownFromJson(val)
          if (extracted) return extracted
        }
      }
    }
    const values = Object.values(obj).filter(v => typeof v === 'string' && hasMarkdownContent(v))
    if (values.length > 0) return values.join('\n\n')
    const strValues = Object.values(obj).filter(v => typeof v === 'string')
    if (strValues.length > 0) return strValues.join('\n\n')
  }
  return null
}

function wrapInlineJson(content) {
  if (!content) return { content: '', jsonMarkdown: '' }
  const cleaned = []
  const jsonParts = []
  let i = 0
  const len = content.length
  let inCodeBlock = false

  while (i < len) {
    if (content.substring(i, i + 3) === '```') {
      inCodeBlock = !inCodeBlock
      cleaned.push('```')
      i += 3
      continue
    }

    if (inCodeBlock) {
      cleaned.push(content[i])
      i++
      continue
    }

    if (content[i] === '{') {
      const end = findJsonEnd(content, i)
      if (end > i) {
        const jsonStr = content.substring(i, end + 1)
        try {
          const obj = JSON.parse(jsonStr)
          const md = extractMarkdownFromJson(obj)
          if (md) {
            jsonParts.push(md)
          } else {
            cleaned.push('\n\n```json\n' + jsonStr + '\n```\n\n')
          }
          i = end + 1
          continue
        } catch {}
      }
    }
    cleaned.push(content[i])
    i++
  }

  return {
    content: cleaned.join(''),
    jsonMarkdown: jsonParts.join('\n\n---\n\n')
  }
}

function findJsonEnd(content, start) {
  let depth = 0
  let bracketDepth = 0
  let inStr = false
  let escape = false
  for (let i = start; i < content.length; i++) {
    const ch = content[i]
    if (escape) { escape = false; continue }
    if (ch === '\\' && inStr) { escape = true; continue }
    if (ch === '"') { inStr = !inStr; continue }
    if (inStr) continue
    if (ch === '[') bracketDepth++
    else if (ch === ']') bracketDepth--
    else if (ch === '{') depth++
    else if (ch === '}') {
      depth--
      if (depth === 0 && bracketDepth === 0) return i
    }
  }
  return -1
}

function splitInlineHeading(line) {
  const match = line.match(/(#{1,6}\s+\S)/)
  if (!match) return line
  const idx = match.index
  if (idx === 0) return line
  const prefix = line.substring(0, idx)
  if (prefix.trim() === '') return line
  return prefix + '\n\n' + line.substring(idx)
}

function isBlockElement(line) {
  if (!line || line.length === 0) return false
  if (line[0] === '#') return true
  if (line.startsWith('- ') || line.startsWith('* ') || line.startsWith('+ ')) return true
  if (line.startsWith('```')) return true
  if (line.startsWith('> ')) return true
  if (line.length >= 2 && line[0] >= '1' && line[0] <= '9' && line[1] === '.') return true
  if (line.startsWith('---') || line.startsWith('***') || line.startsWith('___')) return true
  if (line.startsWith('|')) return true
  return false
}

function parseStepText(text) {
  if (!text) return [text]
  const trimmed = text.trim()
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return [text]
  try {
    const obj = JSON.parse(trimmed)
    if (Array.isArray(obj)) {
      return obj.map((item, i) => `${i + 1}. ${typeof item === 'string' ? item : JSON.stringify(item)}`)
    }
    if (typeof obj === 'object' && obj !== null) {
      const steps = obj.steps || obj.step || obj.plan || obj.items || obj.list
      if (Array.isArray(steps)) {
        return steps.map((item, i) => `${i + 1}. ${typeof item === 'string' ? item : JSON.stringify(item)}`)
      }
      const entries = Object.entries(obj)
      if (entries.length > 0) {
        return entries.map(([k, v]) => `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`)
      }
    }
    return [text]
  } catch {
    return [text]
  }
}

const handleAgentMessage = (data) => {
  if (data?.sessionId !== AGENT_CHAT_SESSION_ID) return;
  if (data.content === 'agent-DONE') {
    isStreamLoad.value = false;
    loading.value = false;
    stopFormatTimer();
    const lastItem = chatList.value[0];
    if (lastItem) {
      stopRunningToolCards(lastItem);
      // 结束时仍无答案内容：思考用时在此定格（兜底纯思考被打断等场景）
      if (lastItem.thinkingStartTs && !lastItem.thinkingDuration) {
        lastItem.thinkingDuration = Date.now() - lastItem.thinkingStartTs
      }
      if (lastItem.rawContent) {
        const fmt = formatMarkdown(lastItem.rawContent);
        lastItem.content = fmt.content;
        if (fmt.jsonMarkdown) lastItem.jsonMarkdown = fmt.jsonMarkdown;
      }
      if (lastItem.rawReasoning) {
        lastItem.reasoning = formatMarkdown(lastItem.rawReasoning).content;
      }
    }
    return;
  }
  if(data['role']==="assistant"){
    loading.value = false;
    const lastItem = chatList.value[0];
    if (data['reasoning_content']){
      const rc = data['reasoning_content']
      if (rc.startsWith('[STATS]')) {
        // 本轮统计（后端 sendTurnStats 发送）：提取为结构化字段单独展示，
        // 不混入 reasoning 折叠区
        const m = rc.match(/工具调用\s*(\d+)\s*次｜输入\s*(\d+)\s*token｜输出\s*(\d+)\s*token｜耗时\s*([^\n]+)/)
        if (m) {
          lastItem.stats = {
            tools: parseInt(m[1], 10),
            inputTokens: parseInt(m[2], 10),
            outputTokens: parseInt(m[3], 10),
    duration: m[4].trim().replace(/(\d+)(?:\.\d+)?s$/, '$1s'),
          }
        }
      } else if (rc.startsWith('[STEP]')) {
        const stepText = rc.replace(/^\[STEP\]/, '').trim()
        if (stepText) {
          // 📝 任务清单是完整快照：解析为结构化 todos 面板并整体替换，不进步骤列表
          const todos = parseTodosSnapshot(stepText)
          if (todos) {
            lastItem.todos = todos
            const ai = newestAssistantIndex()
            reasoningExpandedMap.value = { ...reasoningExpandedMap.value, ['p-' + ai]: true }
          } else {
            if (!lastItem.steps) lastItem.steps = []
            const parsed = parseStepText(stepText)
            lastItem.steps.push(...parsed)
            // 同步解析工具调用事件，驱动「工具调用」过程卡片（开始/完成/失败）
            updateToolCardsFromStep(lastItem, stepText)
          }
        }
      } else {
        // 首个思考片段到达：记录起始时间并自动展开思考区（对齐 FloatingAgentAssistant）
        if (!lastItem.thinkingStartTs) {
          lastItem.thinkingStartTs = Date.now()
          const ai = newestAssistantIndex()
          reasoningExpandedMap.value = { ...reasoningExpandedMap.value, ['r-' + ai]: true }
        }
        lastItem.rawReasoning = (lastItem.rawReasoning || '') + rc
        lastItem.reasoning = lastItem.rawReasoning
      }
    }
    if (data['content']){
      // 答案开始输出：定格思考用时并自动收起思考区（对齐主流交互与 FloatingAgentAssistant）
      if (lastItem.thinkingStartTs && !lastItem.thinkingDuration) {
        lastItem.thinkingDuration = Date.now() - lastItem.thinkingStartTs
        const ai = newestAssistantIndex()
        reasoningExpandedMap.value = { ...reasoningExpandedMap.value, ['r-' + ai]: false }
      }
      lastItem.rawContent = (lastItem.rawContent || '') + data['content']
      // 流式期间原样显示累积文本（与 FloatingAgentAssistant 一致），格式化交给 formatTimer 与 DONE 收尾
      lastItem.content = lastItem.rawContent
      // PlanExecute 模式：模型在 content 中输出并更新任务清单（- [N] 步骤 [状态]），
      // 从累积文本提取最新快照驱动进度面板
      const plan = extractPlanChecklist(lastItem.rawContent)
      if (plan) lastItem.todos = plan
    }
    if (data['tool_calls'] && data['tool_calls'].length > 0) {
      // 部分后端路径透传结构化 tool_calls（含 id，参数可能分片到达）：按 id 聚合进卡片
      if (!lastItem.toolCards) lastItem.toolCards = []
      for (const tool of data['tool_calls']) {
        const name = tool.function && tool.function.name ? tool.function.name : ''
        if (!name) continue
        let card = tool.id ? lastItem.toolCards.find(c => c.id === tool.id) : null
        if (!card) {
          card = { id: tool.id || '', name, args: '', argsPreview: '', status: 'running', startTs: Date.now(), duration: '' }
          lastItem.toolCards.push(card)
          autoExpandToolCards(lastItem)
        }
        const frag = tool.function && tool.function.arguments ? tool.function.arguments : ''
        if (frag) {
          card.args += frag
          card.argsPreview = buildArgsPreview(card.args)
        }
      }
    }
  }
  if(data['response_meta']&&data['response_meta'].finish_reason==="stop"){
    isStreamLoad.value = false;
    loading.value = false;
    stopFormatTimer()
    const lastItem = chatList.value[0];
    if (lastItem) {
      stopRunningToolCards(lastItem)
      if (lastItem.thinkingStartTs && !lastItem.thinkingDuration) {
        lastItem.thinkingDuration = Date.now() - lastItem.thinkingStartTs
      }
      if (lastItem.rawContent) {
        const fmt = formatMarkdown(lastItem.rawContent)
        lastItem.content = fmt.content
        if (fmt.jsonMarkdown) lastItem.jsonMarkdown = fmt.jsonMarkdown
      }
      if (lastItem.rawReasoning) {
        const fmt = formatMarkdown(lastItem.rawReasoning)
        lastItem.reasoning = fmt.content
      }
    }
  }
}

onBeforeUnmount(() => {
  // 流式进行中离开页面时，formatTimer 不会走 DONE/stop 分支，需在此兜底清理，
  // 否则定时器会持续持有组件闭包（内存泄漏）。
  stopFormatTimer();
  EventsOff("agent-message", handleAgentMessage)
})

onBeforeMount(() => {
  // 每次挂载前都重新注册事件监听
  EventsOn("agent-message", handleAgentMessage)
  GetAiConfigs().then(res=>{
    console.log(res)
    selectOptions.value = res
    // 缓存的模型选择仅在配置仍存在时复用（与 FloatingAgentAssistant 的 validateOption 策略一致）
    const cached = selectValue.value
    const valid = res.some(c => String(c.ID) === String(cached))
    selectValue.value = valid ? cached : res[0].ID
  })
})

onMounted(() => {
  GetConfig().then((res) => {
    if (res.darkTheme) {
      document.documentElement.setAttribute("theme-mode", "dark");
      darkThemeMode.value = true;
    } else {
      document.documentElement.removeAttribute("theme-mode");
      darkThemeMode.value = false;
    }
  });
});

// 滚动控制：对齐 FloatingAgentAssistant（跟随最新输出，用户上翻超过阈值视为离开跟随）
function onMsgScroll(e) {
  const el = e.target
  userScrolledUp.value = el.scrollHeight - el.scrollTop - el.clientHeight > 80
}

function scrollToBottom(force = false) {
  // 用户翻阅历史时不打扰；发送消息等场景 force=true 强制跟随
  // 流式跟随用瞬时滚动（auto）：平滑动画（smooth）在输出密集时会滞后于内容增长，
  // 瞬时距底距离被动画放大到超过 80px 阈值，被 onMsgScroll 误判为用户上翻而中断跟随
  if (!force && userScrolledUp.value) return
  nextTick(() => {
    scrollbarRef.value?.scrollTo({ top: 99999, behavior: force ? 'smooth' : 'auto' })
  })
}

const backBottom = () => {
  scrollToBottom(true)
};

watch(chatList, () => {
  scrollToBottom(false)
}, { deep: true })

// 清空消息
const clearConfirm = function () {
  chatList.value = [];
  isStreamLoad.value = false;
  loading.value = false;
  stopFormatTimer();
};

// 复制本轮回答正文（MessageGroup copy 事件）
function copyGroupContent(group) {
  const text = (group?.assistantMsg?.content ?? '').trim()
  if (!text) {
    window.$message?.warning('暂无可复制的 AI 正文内容')
    return
  }
  navigator.clipboard.writeText(text).then(() => {
    window.$message?.success('已复制到剪贴板')
  }).catch(() => {
    window.$message?.error('复制失败')
  })
}

// 提交对某条回答的反馈（👍 直接提交；👎 先弹理由框，可跳过）
const submitFeedback = function (item, rating, reason = '') {
  if (!item) return;
  const fb = models.AgentFeedback.createFrom({
    sessionId: '',
    question: item.question || '',
    response: item.rawContent || item.content || '',
    rating: rating,
    reason: reason,
    mode: agentMode.value === 'auto' ? '' : agentMode.value,
  });
  SubmitAgentFeedback(fb).then(() => {
    item.feedback = rating;
    window.$message && window.$message.success(rating === 1 ? '感谢反馈，我会继续优化' : '已收到，我会改进');
  }).catch((e) => {
    console.error('submit feedback error', e);
  });
};

// ---- 👎 理由弹窗 ----
const feedbackDialogShow = ref(false);
const feedbackReasonPreset = ref(null);
const feedbackReasonText = ref('');
const feedbackTargetItem = ref(null);
// 预设理由选项：与 user-profile.vue 的 classifyFeedbackReason 分类对应，便于画像学习归类
const feedbackReasonOptions = [
  {label: '数据不准 / 过时', value: '数据不准'},
  {label: '逻辑推理有误', value: '逻辑有误'},
  {label: '太啰嗦 / 格式不佳', value: '太啰嗦'},
  {label: '风险提示不合我的风格', value: '风险偏好不符'},
  {label: '没结合我的持仓 / 关注', value: '没结合我的持仓'},
];

function openFeedbackDialog(item) {
  if (!item) return;
  feedbackTargetItem.value = item;
  feedbackReasonPreset.value = null;
  feedbackReasonText.value = '';
  feedbackDialogShow.value = true;
}

// 拼接预设 + 自由文本
function buildFeedbackReason() {
  return [feedbackReasonPreset.value, feedbackReasonText.value.trim()]
    .filter(Boolean).join('；')
}

function confirmFeedbackSubmit() {
  const item = feedbackTargetItem.value;
  feedbackDialogShow.value = false;
  if (item) submitFeedback(item, -1, buildFeedbackReason());
}

// 跳过：不填理由直接提交 👎
function submitFeedbackSkip() {
  const item = feedbackTargetItem.value;
  feedbackDialogShow.value = false;
  if (item) submitFeedback(item, -1, '');
}

// 倒序渲染（index 0 = 最新消息，展示在前端底部）
const chatList = ref([
  {
    reasoning: '',
    content: '我是您的AI赋能股票分析助手,您可以问我任何关于股票投资方面的问题。',
    role: 'assistant',
  },
  {
    content: '介绍下自己？',
    role: 'user',
    reasoning: '',
    time: '',
  },
]);

const onStop = function () {
  if (isStreamLoad.value) {
    AbortChatWithAgentBySession(AGENT_CHAT_SESSION_ID).catch((error) => {
      console.error('abort agent chat error', error);
    });
    loading.value = false;
    isStreamLoad.value = false;
  }
  stopFormatTimer()
  const lastItem = chatList.value[0]
  if (lastItem && lastItem.role === 'assistant') {
    stopRunningToolCards(lastItem)
    if (lastItem.thinkingStartTs && !lastItem.thinkingDuration) {
      lastItem.thinkingDuration = Date.now() - lastItem.thinkingStartTs
    }
    if (lastItem.rawContent) {
      const fmt = formatMarkdown(lastItem.rawContent)
      lastItem.content = fmt.content
      if (fmt.jsonMarkdown) lastItem.jsonMarkdown = fmt.jsonMarkdown
    }
    if (lastItem.rawReasoning) {
      const fmt = formatMarkdown(lastItem.rawReasoning)
      lastItem.reasoning = fmt.content
    }
  }
};

// Enter 发送（Shift+Enter 换行），输入法组词期间不触发
function handleInputKeydown(e) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    inputEnter()
  }
}

const inputEnter = function () {
  if (isStreamLoad.value) {
    return;
  }
  if (!inputValue.value) return;
  const aiConfigId = Number(selectValue.value);
  if (!Number.isInteger(aiConfigId) || aiConfigId <= 0) {
    window.$message?.warning('请先配置并选择 AI 模型');
    return;
  }
  const params = {
    content: inputValue.value,
    role: 'user',
    time: new Date().toLocaleTimeString(),
  };
  chatList.value.unshift(params);
  // 空消息占位
  const params2 = {
    content: '',
    rawContent: '',
    reasoning: '',
    rawReasoning: '',
    jsonMarkdown: '',
    toolCards: [],
    todos: [],
    question: inputValue.value,
    feedback: 0,
    stats: null,
    role: 'assistant',
  };
  chatList.value.unshift(params2);
  // 新一轮回答：仅默认展开步骤区与报告区（对齐 FloatingAgentAssistant 的发送时展开策略；
  // 思考区在首个思考分片到达时展开、任务清单/工具调用面板由流式处理器各自展开）
  const ai = newestAssistantIndex();
  reasoningExpandedMap.value = {
    ...reasoningExpandedMap.value,
    [ai]: true, ['j-' + ai]: true,
  }
  loading.value = true;
  isStreamLoad.value = true;
  startFormatTimer()
  scrollToBottom(true)
  ChatWithAgent(
    inputValue.value,
    aiConfigId,
    // 提示词/思考/记忆参数与 FloatingAgentAssistant 同源：null 时后端用内置默认提示词
    null,
    memoryMode.value,
    memoryCount.value,
    thinkingMode.value,
    agentMode.value === 'auto' ? '' : agentMode.value,
    AGENT_CHAT_SESSION_ID,
    '',
    ''
  ).catch((error) => {
    isStreamLoad.value = false;
    loading.value = false;
    stopFormatTimer();
    console.error('start agent chat error', error);
  });
};

// 重新生成 / 编辑重发：撤回最后一轮问答（index 0 为回答、1 为提问）。
// fillInput=true 时把原问题回填输入框由用户修改；false 时直接按原问题重发（对齐主流交互）
function resetLastTurn(fillInput) {
  if (isStreamLoad.value) return;
  const assistantItem = chatList.value[0];
  if (!assistantItem || assistantItem.role !== 'assistant') return;
  const userItem = chatList.value[1] && chatList.value[1].role === 'user' ? chatList.value[1] : null;
  if (!userItem) return;
  const question = userItem.content;
  chatList.value = chatList.value.slice(2);
  inputValue.value = question;
  if (!fillInput) {
    inputEnter();
  }
}
</script>
<style lang="less">
/* MessageGroup 依赖宿主提供 naive-ui 主题变量（在 FloatingAgentAssistant 中由 NModal 注入，
   agent-chat 为普通路由页面需自行定义），明暗两套随全局 theme-mode 切换 */
.chat-box {
  --n-border-color: #efeff5;
  --n-color-modal: #ffffff;
  --n-color-hover: rgba(0, 0, 0, 0.06);
  --n-color-primary: #18a058;
  --n-primary-color: #18a058;
  --n-primary-color-suppl: #36ad6a;
  --n-text-color-1: #1f2224;
  --n-text-color-2: #33363b;
  --n-text-color-3: #8a8a8a;
  --n-text-color-disabled: #c2c2c2;

  position: relative;
  width: auto;
  height: 100%;
  margin: 0 10px;
  box-sizing: border-box;
  text-align: left;
  display: flex;
  flex-direction: column;
  /* 整页固定高度（App.vue 对 agent 路由启用 app-content--fixed），禁止路由页滚动，
     仅消息区（NScrollbar）与思考区（MessageGroup 内部 300px 滚动）允许滚动 */
  min-height: 0;
  overflow: hidden;

  /* 布局对齐 FloatingAgentAssistant 的 .chat-body / .chat-footer */
  .chat-body {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    position: relative;
  }

  .scroll-bottom-btn {
    position: absolute;
    right: 16px;
    bottom: 12px;
    z-index: 5;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    border: 1px solid #e0e0e6;
    background: #fff;
    color: #555;
    font-size: 16px;
    line-height: 1;
    cursor: pointer;
    box-shadow: 0 2px 8px rgba(0, 0, 0, .12);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .scroll-bottom-btn:hover {
    background: #f5f5fa;
  }
  .scroll-bottom-btn.dark {
    background: #2a2a2e;
    border-color: #444;
    color: #ccc;
  }
  .scroll-bottom-btn.dark:hover {
    background: #333;
  }

  .chat-scroll {
    flex: 1;
    min-height: 0;
    overflow: hidden;
    display: flex;
    flex-direction: column;

    :deep(.n-scrollbar-content) {
      min-height: 0;
    }
  }

  .message-list {
    padding: 12px 16px 16px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .chat-footer {
    flex-shrink: 0;
    padding: 12px 16px 16px;
    border-top: 1px solid var(--n-border-color);
    display: flex;
    flex-direction: column;
    gap: 8px;
    background: var(--n-color-modal);
  }

  .chat-footer-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .chat-footer-select {
    flex: 1;
    min-width: 0;

    .n-select {
      width: 100%;
    }
  }

  .chat-footer-agent-mode-select {
    width: 120px;

    .n-select {
      width: 100%;
    }
  }

  .chat-footer-input {
    display: flex;
    gap: 8px;
    align-items: flex-end;

    .n-input {
      flex: 1;
      min-width: 0;

      :deep(textarea) {
        text-align: left;
      }
    }

    .n-button {
      flex-shrink: 0;
    }
  }

  .chat-footer-abort {
    color: #f97316;
  }
}

html[theme-mode="dark"] .chat-box {
  --n-border-color: rgba(255, 255, 255, 0.09);
  --n-color-modal: #18181c;
  --n-color-hover: rgba(255, 255, 255, 0.09);
  --n-color-primary: #63e2b7;
  --n-primary-color: #63e2b7;
  --n-primary-color-suppl: #7fe7c4;
  --n-text-color-1: rgba(255, 255, 255, 0.9);
  --n-text-color-2: rgba(255, 255, 255, 0.82);
  --n-text-color-3: rgba(255, 255, 255, 0.52);
  --n-text-color-disabled: rgba(255, 255, 255, 0.24);
}
</style>
