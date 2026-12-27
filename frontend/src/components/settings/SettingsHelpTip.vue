<script setup>
import { NTooltip, NIcon } from 'naive-ui'
import { HelpCircleOutline } from '@vicons/ionicons5'

defineProps({
  lines: { type: [String, Array], required: true },
})
</script>

<template>
  <n-tooltip trigger="hover" placement="top-start">
    <template #trigger>
      <n-icon
        :size="14"
        color="#8a8a8a"
        style="cursor: help; vertical-align: -2px; margin-left: 3px"
      >
        <HelpCircleOutline />
      </n-icon>
    </template>
    <div style="max-width: 380px; text-align: left; line-height: 1.7; font-size: 12px">
      <div v-for="(line, idx) in (Array.isArray(lines) ? lines : [lines])" :key="idx">{{ line }}</div>
    </div>
  </n-tooltip>
</template>
