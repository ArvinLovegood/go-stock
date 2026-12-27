<script setup>
import { NButton, NIcon } from 'naive-ui'
import { Add, CloseOutline, CopyOutline, DownloadOutline, RefreshOutline, Remove } from '@vicons/ionicons5'

defineProps({
  previewUrl: { type: String, default: '' },
  previewScale: { type: Number, default: 1 },
  previewOffset: { type: Object, default: () => ({ x: 0, y: 0 }) },
  previewDragging: { type: Boolean, default: false },
  savingPreview: { type: Boolean, default: false },
  copyingPreview: { type: Boolean, default: false },
})

const emit = defineEmits([
  'close',
  'preview-click',
  'wheel',
  'pointerdown',
  'pointermove',
  'pointerup',
  'zoom',
  'reset',
  'save',
  'copy',
])
</script>

<template>
  <Transition name="fade">
    <div v-if="previewUrl" :class="['danmu-preview', { 'danmu-preview-dragging': previewDragging }]"
         @click="emit('preview-click')" @wheel="emit('wheel', $event)"
         @pointerdown="emit('pointerdown', $event)" @pointermove="emit('pointermove', $event)" @pointerup="emit('pointerup')">
      <img :src="previewUrl" class="danmu-preview-img" draggable="false"
           :style="{ transform: `translate(${previewOffset.x}px, ${previewOffset.y}px) scale(${previewScale})` }" @click.stop/>
      <div class="danmu-preview-toolbar" @click.stop>
        <NButton quaternary circle size="small" title="缩小" @click="emit('zoom', -0.2)">
          <template #icon>
            <NIcon :component="Remove"/>
          </template>
        </NButton>
        <span class="danmu-preview-scale">{{ Math.round(previewScale * 100) }}%</span>
        <NButton quaternary circle size="small" title="放大" @click="emit('zoom', 0.2)">
          <template #icon>
            <NIcon :component="Add"/>
          </template>
        </NButton>
        <NButton quaternary circle size="small" title="重置缩放" @click="emit('reset')">
          <template #icon>
            <NIcon :component="RefreshOutline"/>
          </template>
        </NButton>
        <NButton quaternary circle size="small" title="下载保存" :loading="savingPreview" @click="emit('save')">
          <template #icon>
            <NIcon :component="DownloadOutline"/>
          </template>
        </NButton>
        <NButton quaternary circle size="small" title="复制到剪贴板" :loading="copyingPreview" @click="emit('copy')">
          <template #icon>
            <NIcon :component="CopyOutline"/>
          </template>
        </NButton>
      </div>
      <NButton quaternary circle size="small" class="danmu-preview-close" title="关闭"
               @click.stop="emit('close')">
        <template #icon>
          <NIcon :component="CloseOutline"/>
        </template>
      </NButton>
    </div>
  </Transition>
</template>

<style scoped src="./danmu-chat-drawer.css"></style>
