<script setup>
import { NButton, NEmpty, NIcon, NInput, NPopconfirm, NPopover } from 'naive-ui'
import {
  AddOutline,
  BookmarkOutline,
  ChatbubblesOutline,
  CreateOutline,
  SearchOutline,
  TrashOutline,
} from '@vicons/ionicons5'

defineProps({
  show: { type: Boolean, default: false },
  keyword: { type: String, default: '' },
  sessions: { type: Array, default: () => [] },
  activeSessionId: { type: String, default: '' },
  sessionStates: { type: Object, default: () => ({}) },
  renamingSessionId: { type: String, default: '' },
  renamingTitle: { type: String, default: '' },
})

const emit = defineEmits([
  'update:show',
  'update:keyword',
  'update:renamingTitle',
  'search',
  'select',
  'rename-start',
  'rename-confirm',
  'rename-cancel',
  'pin',
  'delete',
  'create',
])
</script>

<template>
  <NPopover :show="show" trigger="click" placement="bottom-end" :width="300" :z-index="10002" to="body" raw @update:show="v => emit('update:show', v)">
    <template #trigger>
      <NButton size="small" quaternary title="会话列表">
        <template #icon>
          <NIcon :component="ChatbubblesOutline" />
        </template>
        会话
      </NButton>
    </template>
    <div class="session-menu">
      <div class="session-menu-search">
        <NInput
          :value="keyword"
          size="small"
          placeholder="搜索会话内容..."
          clearable
          @update:value="v => emit('update:keyword', v)"
          @input="emit('search')"
        >
          <template #prefix>
            <NIcon :component="SearchOutline" />
          </template>
        </NInput>
      </div>
      <div class="session-menu-list">
        <div
          v-for="s in sessions"
          :key="s.sessionId"
          :class="['session-menu-item', { 'session-menu-item-active': s.sessionId === activeSessionId }]"
          @click="emit('select', s.sessionId)"
        >
          <div class="session-menu-item-main">
            <NInput
              v-if="renamingSessionId === s.sessionId"
              :value="renamingTitle"
              size="tiny"
              placeholder="会话标题（留空恢复自动标题）"
              @click.stop
              @update:value="v => emit('update:renamingTitle', v)"
              @keyup.enter="emit('rename-confirm')"
              @keyup.esc="emit('rename-cancel')"
              @blur="emit('rename-confirm')"
            />
            <template v-else>
              <div class="session-menu-item-title">
                <span v-if="s.pinned" class="session-pin-mark" title="已置顶">📌</span>
                {{ s.title || '新会话' }}
              </div>
              <div class="session-menu-item-time">{{ s.updatedAt }}</div>
            </template>
          </div>
          <span
            v-if="sessionStates[s.sessionId] && sessionStates[s.sessionId].isStreamLoad"
            class="session-running-dot"
            title="正在生成"
          />
          <NButton size="tiny" quaternary class="session-menu-item-act" :title="s.pinned ? '取消置顶' : '置顶会话'" @click.stop="emit('pin', s)">
            <template #icon>
              <NIcon :component="BookmarkOutline" :class="{ 'session-pin-active': s.pinned }" />
            </template>
          </NButton>
          <NButton size="tiny" quaternary class="session-menu-item-act" title="重命名会话" @click.stop="emit('rename-start', s)">
            <template #icon>
              <NIcon :component="CreateOutline" />
            </template>
          </NButton>
          <NPopconfirm :z-index="10003" @positive-click="emit('delete', s.sessionId)">
            <template #trigger>
              <NButton size="tiny" quaternary class="session-menu-item-del" title="删除会话" @click.stop>
                <template #icon>
                  <NIcon :component="TrashOutline" />
                </template>
              </NButton>
            </template>
            删除该会话？
          </NPopconfirm>
        </div>
        <NEmpty
          v-if="sessions.length === 0"
          size="small"
          :description="keyword.trim() ? '未找到匹配的会话' : '暂无会话'"
        />
      </div>
      <div class="session-menu-footer">
        <NButton size="small" secondary block @click="emit('create')">
          <template #icon>
            <NIcon :component="AddOutline" />
          </template>
          新建会话
        </NButton>
      </div>
    </div>
  </NPopover>
</template>

<style scoped src="./floating-agent-assistant.css"></style>
