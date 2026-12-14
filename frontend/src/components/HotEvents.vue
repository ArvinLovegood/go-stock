<script setup lang="ts">
import {onBeforeMount, ref} from 'vue'
import {usePolling} from '../utils/usePolling'
import { HotEvent } from '../../wailsjs/go/main/MarketService';
const list  = ref([])

// usePolling：窗口隐藏时自动暂停轮询，卸载自动清理（原先手动 setInterval 已替换）
const {start: startPolling} = usePolling(async () => {
  list.value = await HotEvent(50)
}, 1000 * 10)

onBeforeMount(async () => {
  list.value = await HotEvent(50)
  startPolling()
})
</script>

<template>
  <n-list bordered>
    <template #header>
      雪球热门
    </template>
    <n-list-item v-for="(item, index) in list" :key="index">
        <n-thing :title="item.tag" :description="item.content"  >
          <template v-if="item.pic" #avatar>
            <n-avatar :src="item.pic" :size="60">
            </n-avatar>
          </template>
        </n-thing>
    </n-list-item>
  </n-list>
</template>

<style scoped>

</style>