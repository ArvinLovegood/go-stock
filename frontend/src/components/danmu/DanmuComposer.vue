<script setup>
import { NButton, NEmpty, NIcon, NInput, NPopover, NTabPane, NTabs } from 'naive-ui'
import { CloseOutline, HappyOutline, ImageOutline } from '@vicons/ionicons5'
import { avatarChar, avatarColor } from './danmuFormat'
import { EMOJI_GROUPS, KAOMOJI } from './danmuEmojiData'

const text = defineModel('text', { type: String, default: '' })
const emojiPopShow = defineModel('emojiPopShow', { type: Boolean, default: false })
const emojiTab = defineModel('emojiTab', { type: String, default: 'emoji' })
const stickerSearch = defineModel('stickerSearch', { type: String, default: '' })

defineProps({
  quote: { type: Object, default: null },
  mentionCandidates: { type: Array, default: () => [] },
  recentEmojis: { type: Array, default: () => [] },
  stickers: { type: Array, default: () => [] },
  stickerLoading: { type: Boolean, default: false },
  stickerDone: { type: Boolean, default: false },
  uploadingImg: { type: Number, default: 0 },
  themeVars: { type: Object, required: true },
  readOnly: { type: Boolean, default: false },
})

const emit = defineEmits([
  'jump-quote',
  'clear-quote',
  'insert-mention',
  'insert-emoji',
  'sticker-search-input',
  'sticker-search',
  'sticker-scroll',
  'send-sticker',
  'pick-image',
  'keydown',
  'paste',
  'blur-mention',
  'send',
])
</script>

<template>
  <div :class="['danmu-input-wrap', { 'danmu-readonly': readOnly }]" :style="{ borderTopColor: themeVars.dividerColor }">
    <!-- 只读模式横幅：彻底禁用发言时显示，隐藏全部输入交互 -->
    <div v-if="readOnly" class="danmu-readonly-banner">
      📢 本频道仅用于发布项目公告和通知，暂不开放互动
    </div>
    <template v-else>
      <!-- 引用条：发送时以 blockquote 前缀携带；点击按消息 ID 跳转到被引用的原消息 -->
      <div v-if="quote" class="danmu-quote-bar" title="点击定位到被引用的消息"
           @click="emit('jump-quote', quote)">
        <span v-if="quote.avatar" class="danmu-quote-avatar"><img :src="quote.avatar" alt=""/></span>
        <span v-else class="danmu-quote-avatar danmu-quote-avatar-char" :style="{ background: '#1677ff' }">{{ quote.name[0] }}</span>
        <span class="danmu-quote-text">
          <b>引用 @{{ quote.name }}</b>
          <span class="danmu-quote-excerpt">{{ quote.excerpt }}</span>
        </span>
        <NButton quaternary size="tiny" title="取消引用" @click="emit('clear-quote')">
          <template #icon>
            <NIcon :component="CloseOutline"/>
          </template>
        </NButton>
      </div>
      <!-- @ 候选下拉：输入以 @xxx 结尾时出现 -->
      <div v-if="mentionCandidates.length" class="danmu-mention-pop">
        <button v-for="c in mentionCandidates" :key="c.username" type="button" class="danmu-mention-item"
                :title="`引用后将以 @${c.username} 精确提及该用户`"
                @mousedown.prevent="emit('insert-mention', c)">
          <span v-if="c.avatar" class="danmu-mention-avatar"><img :src="c.avatar" alt=""/></span>
          <span v-else class="danmu-mention-avatar danmu-mention-avatar-char" :style="{ background: avatarColor(c.username) }">{{ avatarChar(c.name) }}</span>
          <span class="danmu-mention-name">{{ c.name }}</span>
          <span v-if="c.username !== c.name" class="danmu-mention-username">@{{ c.username }}</span>
        </button>
      </div>
      <!-- QQ 群聊风格输入工具栏：表情 / 图片 -->
      <div class="danmu-toolbar">
        <NPopover v-model:show="emojiPopShow" trigger="click" placement="top-start" :show-arrow="false"
                  :width="340" :z-index="10010">
          <template #trigger>
            <NButton quaternary size="tiny" title="表情">
              <template #icon>
                <NIcon :component="HappyOutline"/>
              </template>
            </NButton>
          </template>
          <NTabs v-model:value="emojiTab" type="segment" size="small">
            <n-tab-pane name="recent" tab="常用">
              <div v-if="recentEmojis.length" class="danmu-emoji-panel">
                <div class="danmu-emoji-grid">
                  <button v-for="e in recentEmojis" :key="e" type="button" class="danmu-emoji-item"
                          @mousedown.prevent="emit('insert-emoji', e)">{{ e }}</button>
                </div>
              </div>
              <NEmpty v-else description="使用过的表情会出现在这里" size="small" style="margin: 48px 0;"/>
            </n-tab-pane>
            <n-tab-pane name="emoji" tab="表情">
              <div class="danmu-emoji-panel">
                <template v-for="g in EMOJI_GROUPS" :key="g.name">
                  <div class="danmu-emoji-group">{{ g.name }}</div>
                  <div class="danmu-emoji-grid">
                    <button v-for="e in g.emojis" :key="e" type="button" class="danmu-emoji-item"
                            @mousedown.prevent="emit('insert-emoji', e)">{{ e }}</button>
                  </div>
                </template>
              </div>
            </n-tab-pane>
            <n-tab-pane name="kaomoji" tab="颜文字">
              <div class="danmu-kaomoji-panel">
                <button v-for="k in KAOMOJI" :key="k" type="button" class="danmu-kaomoji-item"
                        @mousedown.prevent="emit('insert-emoji', k)">{{ k }}</button>
              </div>
            </n-tab-pane>
            <n-tab-pane name="sticker" tab="贴纸">
              <div class="danmu-sticker-panel" @scroll.passive="emit('sticker-scroll', $event)">
                <div class="danmu-sticker-search">
                  <NInput v-model:value="stickerSearch" size="small" clearable
                          placeholder="搜索表情包（输入自动搜索）" :maxlength="50"
                          @update:value="emit('sticker-search-input')" @keyup.enter="emit('sticker-search')"/>
                  <NButton size="small" type="info" :loading="stickerLoading" @click="emit('sticker-search')">搜索</NButton>
                </div>
                <div v-if="!stickers.length && !stickerLoading" class="danmu-sticker-more">
                  没有找到相关表情包
                </div>
                <div class="danmu-sticker-grid">
                  <button v-for="s in stickers" :key="s.url" type="button" class="danmu-sticker-item"
                          :title="s.title" @click="emit('send-sticker', s)">
                    <img :src="s.url" :alt="s.title" loading="lazy"/>
                  </button>
                </div>
                <div v-if="stickerLoading" class="danmu-sticker-more">加载中…</div>
                <div v-else-if="stickerDone" class="danmu-sticker-more">没有更多了</div>
              </div>
            </n-tab-pane>
          </NTabs>
        </NPopover>
        <NButton quaternary size="tiny" title="发送图片（Wails 文件对话框选择）" :loading="uploadingImg > 0"
                 @click="emit('pick-image')">
          <template #icon>
            <NIcon :component="ImageOutline"/>
          </template>
        </NButton>
      </div>
      <div class="danmu-input-row">
        <NInput v-model:value="text" type="textarea" :autosize="{ minRows: 3, maxRows: 6 }"
                placeholder="发条弹幕参与互动吧~~~（@ 提及，回车发送，Shift+回车换行，可直接粘贴图片）" clearable :maxlength="1000"
                @keydown="emit('keydown', $event)" @paste="emit('paste', $event)" @blur="emit('blur-mention')"/>
        <NButton type="info" @click="emit('send')">发送</NButton>
      </div>
    </template>
  </div>
</template>

<style scoped src="./danmu-chat-drawer.css"></style>
