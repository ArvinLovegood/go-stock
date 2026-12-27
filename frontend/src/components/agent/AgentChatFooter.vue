<script setup>
import { ref } from 'vue'
import { NButton, NIcon, NImage, NInput, NPopover, NSelect, NSpin, NSwitch, NTag, useMessage } from 'naive-ui'
import { CloseOutline, ImageOutline } from '@vicons/ionicons5'

defineProps({
  aiConfigId: { type: [Number, String], default: null },
  aiConfigOptions: { type: Array, default: () => [] },
  sysPromptId: { type: [Number, String], default: null },
  sysPromptOptions: { type: Array, default: () => [] },
  sysPromptDisabled: { type: Boolean, default: false },
  userPromptId: { type: [Number, String], default: null },
  userPromptOptions: { type: Array, default: () => [] },
  thinkingMode: { type: Boolean, default: true },
  memoryMode: { type: Boolean, default: false },
  memoryCount: { type: Number, default: 1 },
  memoryCountOptions: { type: Array, default: () => [] },
  agentMode: { type: String, default: 'deepagents' },
  agentModeOptions: { type: Array, default: () => [] },
  selectedSkills: { type: Array, default: () => [] },
  pendingImages: { type: Array, default: () => [] },
  turnLimitReached: { type: Boolean, default: false },
  maxSessionTurns: { type: Number, default: 20 },
  darkTheme: { type: Boolean, default: false },
  isStreamLoad: { type: Boolean, default: false },
  inputValue: { type: String, default: '' },
  followUpChips: { type: Array, default: () => [] },
  quickPrompts: { type: Array, default: () => [] },
  skillMenuVisible: { type: Boolean, default: false },
  slashMenuItems: { type: Array, default: () => [] },
  skillMenuIndex: { type: Number, default: 0 },
  stockMenuVisible: { type: Boolean, default: false },
  stockResults: { type: Array, default: () => [] },
  stockMenuIndex: { type: Number, default: 0 },
  currentConfigSupportsVision: { type: Boolean, default: false },
  imageUrlInput: { type: String, default: '' },
  maxImageCount: { type: Number, default: 10 },
  canSend: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:aiConfigId',
  'update:sysPromptId',
  'update:userPromptId',
  'update:thinkingMode',
  'update:memoryMode',
  'update:memoryCount',
  'update:agentMode',
  'update:inputValue',
  'update:imageUrlInput',
  'update:skillMenuIndex',
  'update:stockMenuIndex',
  'user-prompt-change',
  'remove-skill',
  'remove-image',
  'create-session',
  'send-follow-up',
  'send-quick',
  'select-slash',
  'select-stock',
  'files-selected',
  'add-image-url',
  'input-update',
  'input-keydown',
  'enter',
  'paste',
  'abort',
  'send',
])

const message = useMessage()
const imageFileInputRef = ref(null)

function triggerImageSelect() {
  imageFileInputRef.value?.click()
}

function onImageFilesSelected(e) {
  emit('files-selected', e)
}

function onVisionDisabledClick() {
  message.warning('当前模型未开启视觉理解，请在「AI模型服务配置」中为该配置打开视觉理解开关，并绑定支持视觉的模型')
}

function onInputKeydown(e) {
  emit('input-keydown', e)
  if (e.key === 'Enter' && !e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) {
    e.preventDefault()
    emit('enter')
  }
}
</script>

<template>
  <div class="chat-footer">
    <div class="chat-footer-row">
      <NSelect
        :value="aiConfigId"
        :options="aiConfigOptions"
        size="small"
        filterable
        to="body"
        placement="top-start"
        placeholder="选择模型"
        :consistent-menu-width="false"
        :menu-props="{ style: { zIndex: 10002 } }"
        class="chat-footer-select"
        @update:value="v => emit('update:aiConfigId', v)"
      />
      <NSelect
        :value="sysPromptId"
        :options="sysPromptOptions"
        size="small"
        clearable
        :disabled="sysPromptDisabled"
        to="body"
        placement="top-start"
        placeholder="系统提示词"
        :consistent-menu-width="false"
        :menu-props="{ style: { zIndex: 10002 } }"
        class="chat-footer-prompt"
        @update:value="v => emit('update:sysPromptId', v)"
      />
      <NSelect
        :value="userPromptId"
        :options="userPromptOptions"
        size="small"
        clearable
        to="body"
        placement="top-start"
        placeholder="用户提示词"
        :consistent-menu-width="false"
        :menu-props="{ style: { zIndex: 10002 } }"
        class="chat-footer-prompt"
        @update:value="v => { emit('update:userPromptId', v); emit('user-prompt-change', v) }"
      />
      <div class="chat-footer-thinking">
        <span class="chat-footer-thinking-label">思考模式</span>
        <NSwitch :value="thinkingMode" size="small" @update:value="v => emit('update:thinkingMode', v)" />
      </div>
      <div class="chat-footer-memory">
        <span class="chat-footer-thinking-label">记忆模式</span>
        <NSwitch :value="memoryMode" size="small" @update:value="v => emit('update:memoryMode', v)" />
        <NSelect
          v-if="memoryMode"
          :value="memoryCount"
          :options="memoryCountOptions"
          size="small"
          :consistent-menu-width="false"
          to="body"
          placement="top-start"
          :menu-props="{ style: { zIndex: 10002 } }"
          class="chat-footer-memory-count"
          @update:value="v => emit('update:memoryCount', v)"
        />
      </div>
      <div class="chat-footer-agent-mode">
        <NSelect
          :value="agentMode"
          :options="agentModeOptions"
          size="small"
          to="body"
          placement="top-start"
          placeholder="Agent模式"
          :consistent-menu-width="false"
          :menu-props="{ style: { zIndex: 10002 } }"
          class="chat-footer-agent-mode-select"
          @update:value="v => emit('update:agentMode', v)"
        />
      </div>
    </div>
    <div v-if="selectedSkills.length" class="chat-footer-skill-tag">
      <NTag
        v-for="s in selectedSkills"
        :key="s.dirName"
        type="info"
        size="small"
        closable
        @close="emit('remove-skill', s.dirName)"
      >
        🎯 {{ s.name }}
      </NTag>
    </div>
    <div v-if="pendingImages.length" class="pending-images">
      <div v-for="(img, i) in pendingImages" :key="i" class="pending-image-item">
        <NImage :src="img.preview" class="pending-image-thumb" object-fit="cover" />
        <div v-if="img.uploading" class="pending-image-uploading" title="正在上传图床">
          <NSpin size="small" />
        </div>
        <NButton
          quaternary
          circle
          size="tiny"
          class="pending-image-remove"
          title="移除图片"
          @click="emit('remove-image', i)"
        >
          <template #icon>
            <NIcon :component="CloseOutline" size="14" />
          </template>
        </NButton>
      </div>
    </div>
    <div v-if="turnLimitReached" class="turn-limit-banner" :class="{ dark: darkTheme }">
      <span class="turn-limit-banner-icon">⚠️</span>
      <span class="turn-limit-banner-text">当前会话已达 {{ maxSessionTurns }} 轮对话上限，请新建会话继续对话</span>
      <NButton size="small" type="primary" @click="emit('create-session')">新建会话</NButton>
    </div>
    <div v-if="!isStreamLoad && !inputValue && !turnLimitReached && followUpChips.length" class="chat-footer-quick">
      <button v-for="(c, i) in followUpChips" :key="'fu' + i" class="quick-chip follow-up-chip" :class="{ dark: darkTheme }" :title="c.text" @click="emit('send-follow-up', c)">
        {{ c.icon }} {{ c.label }}
      </button>
    </div>
    <div v-else-if="!isStreamLoad && !inputValue && !turnLimitReached" class="chat-footer-quick">
      <button v-for="p in quickPrompts" :key="p.label" class="quick-chip" :class="{ dark: darkTheme }" :title="p.text" @click="emit('send-quick', p)">
        {{ p.icon }} {{ p.label }}
      </button>
    </div>
    <div class="chat-footer-input" style="position: relative;">
      <div v-if="skillMenuVisible && slashMenuItems.length" class="skill-menu" :class="{ dark: darkTheme }">
        <div
          v-for="(item, i) in slashMenuItems"
          :key="item.type + '-' + item.key"
          class="skill-menu-item"
          :class="{ active: i === skillMenuIndex }"
          @click="emit('update:skillMenuIndex', i); emit('select-slash')"
          @mouseenter="emit('update:skillMenuIndex', i)"
        >
          <span class="skill-menu-name">{{ item.icon }} {{ item.name }}</span>
          <span class="skill-menu-desc">{{ item.desc }}</span>
        </div>
        <div class="skill-menu-footer">⌨️ 指令回车直接填入模板；🎯 技能可多选（回车选择/取消）；Esc 关闭菜单</div>
      </div>
      <div v-if="stockMenuVisible && stockResults.length" class="skill-menu stock-menu" :class="{ dark: darkTheme }">
        <div
          v-for="(s, i) in stockResults"
          :key="s.special ? 'sp-' + s.special : s.market + s.code"
          class="skill-menu-item"
          :class="{ active: i === stockMenuIndex }"
          @click="emit('update:stockMenuIndex', i); emit('select-stock')"
          @mouseenter="emit('update:stockMenuIndex', i)"
        >
          <span class="skill-menu-name">{{ s.icon || '📈' }} {{ s.name }}</span>
          <span class="skill-menu-desc">{{ s.desc || (s.market ? s.market + s.code : '') }}</span>
        </div>
        <div class="skill-menu-footer">↑↓ 切换，回车/点击 插入，Esc 关闭</div>
      </div>
      <NPopover
        v-if="currentConfigSupportsVision"
        trigger="click"
        placement="top-start"
        :show-arrow="true"
        to="body"
        :z-index="10002"
      >
        <template #trigger>
          <NButton
            quaternary
            size="small"
            class="chat-footer-img-btn"
            title="添加图片（支持上传 / 链接 / 粘贴）"
            :disabled="isStreamLoad"
          >
            <template #icon>
              <NIcon :component="ImageOutline" />
            </template>
          </NButton>
        </template>
        <div class="image-add-popover">
          <NButton size="small" dashed block @click="triggerImageSelect">
            上传本地图片
          </NButton>
          <div class="image-url-row">
            <NInput
              :value="imageUrlInput"
              size="small"
              placeholder="或输入图片链接 https://..."
              clearable
              @update:value="v => emit('update:imageUrlInput', v)"
            />
            <NButton size="small" type="primary" ghost @click="emit('add-image-url')">
              添加
            </NButton>
          </div>
          <div class="image-add-tip">支持 JPEG/PNG/GIF/WebP，单张 ≤ 8MB，最多 {{ maxImageCount }} 张；也可直接在输入框粘贴图片。本地图默认自动托管到免费图床转为外链发送（图床为公共免费服务，请勿上传敏感图片），失败时回退 base64 直传</div>
        </div>
      </NPopover>
      <NButton
        v-else
        quaternary
        size="small"
        class="chat-footer-img-btn"
        title="当前模型未开启视觉理解，可在「AI模型服务配置」中开启"
        :disabled="isStreamLoad"
        @click="onVisionDisabledClick"
      >
        <template #icon>
          <NIcon :component="ImageOutline" />
        </template>
      </NButton>
      <NInput
        :value="inputValue"
        type="textarea"
        placeholder="输入消息，回车发送... 输入 / 选择技能（可多选），输入 @ 关联股票"
        :autosize="{ minRows: 2, maxRows: 4 }"
        :disabled="isStreamLoad"
        @update:value="v => { emit('update:inputValue', v); emit('input-update', v) }"
        @keydown="onInputKeydown"
        @paste="e => emit('paste', e)"
      />
      <NButton
        v-if="isStreamLoad"
        type="warning"
        quaternary
        class="chat-footer-abort"
        @click="emit('abort')"
      >
        中断
      </NButton>
      <NButton
        type="primary"
        :loading="isStreamLoad"
        :disabled="isStreamLoad || (!canSend && !turnLimitReached)"
        @click="turnLimitReached ? emit('create-session') : emit('send')"
      >
        {{ turnLimitReached ? '新建会话' : '发送' }}
      </NButton>
    </div>
    <input
      ref="imageFileInputRef"
      type="file"
      accept="image/jpeg,image/png,image/gif,image/webp"
      multiple
      style="display: none"
      @change="onImageFilesSelected"
    />
  </div>
</template>

<style scoped src="./floating-agent-assistant.css"></style>
