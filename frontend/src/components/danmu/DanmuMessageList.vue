<script setup>
import { NButton, NEmpty, NIcon } from 'naive-ui'
import { ArrowUndoOutline } from '@vicons/ionicons5'
import { avatarChar, avatarColor, formatTime } from './danmuFormat'

defineProps({
  messages: { type: Array, default: () => [] },
  flashIdx: { type: Number, default: null },
  themeVars: { type: Object, required: true },
  bindListRef: { type: Function, required: true },
})

const emit = defineEmits(['list-click', 'quote'])
</script>

<template>
  <div :ref="bindListRef" class="danmu-list thin-scroll"
       :style="{ color: themeVars.textColorBase }"
       @click="emit('list-click', $event)">
    <NEmpty v-if="messages.length === 0" description="暂无公告内容" style="margin-top: 48px;"/>
    <div v-for="(m, i) in messages" :key="i"
         :data-idx="i"
         :class="['danmu-msg', { 'danmu-msg-own': m.isOwn, 'danmu-msg-flash': flashIdx === i, 'danmu-msg-announce': m.username === 'system' }]">
      <div class="danmu-avatar" :style="{ background: avatarColor(m.username) }">
        <span>{{ avatarChar(m.nickname || m.username) }}</span>
        <img v-if="m.avatar" :src="m.avatar" class="danmu-avatar-img" alt=""
             @error="e => { e.target.style.display = 'none' }"/>
      </div>
      <div class="danmu-msg-main">
        <div class="danmu-msg-meta">
          <span v-if="m.username === 'system'" class="danmu-announce-badge">公告</span>
          <span class="danmu-msg-user" :style="{ color: themeVars.textColor3 }">{{ m.nickname || m.username || '匿名' }}</span>
          <span class="danmu-msg-time" :style="{ color: themeVars.textColor3 }">{{ formatTime(m.ts) }}</span>
        </div>
        <div :class="['danmu-bubble', 'danmu-msg-md', m.isOwn ? 'danmu-bubble-own' : 'danmu-bubble-other']"
             v-html="m.html"></div>
        <!-- 引用按钮：悬停消息时在气泡下方浮出（系统公告不支持引用） -->
        <NButton v-if="m.username !== 'system'" quaternary size="tiny" class="danmu-quote-btn" title="引用回复" @click="emit('quote', m)">
          <template #icon>
            <NIcon :component="ArrowUndoOutline" size="12"/>
          </template>
        </NButton>
      </div>
    </div>
  </div>
</template>

<style scoped src="./danmu-chat-drawer.css"></style>
