<script setup lang="ts">
import {onBeforeMount, ref} from 'vue'
import {usePolling} from '../utils/usePolling'
import { OpenURL } from '../../wailsjs/go/main/SystemService'
import { HotTopic } from '../../wailsjs/go/main/MarketService';
import {Environment} from "../../wailsjs/runtime";
const list  = ref([])

// usePolling：窗口隐藏时自动暂停轮询，卸载自动清理
// （原实现 setInterval 未保存句柄，onUnmounted 清理的是 undefined，属于泄漏，已修复）
const {start: startPolling} = usePolling(async () => {
  list.value = await HotTopic(10)
}, 1000 * 10)

onBeforeMount(async () => {
  list.value = await HotTopic(10)
  startPolling()
})

function openCenteredWindow(url, width, height) {
  const left = (window.screen.width - width) / 2;
  const top = (window.screen.height - height) / 2;

  Environment().then(env => {
    switch (env.platform) {
      case 'windows':
        window.open(
            url,
            'centeredWindow',
            `width=${width},height=${height},left=${left},top=${top}`
        )
        break
      default:
        OpenURL(url)
        break
    }
  })
}
function showPage(htid) {
  openCenteredWindow(`https://gubatopic.eastmoney.com/topic_v3.html?htid=${htid}`, 1000, 600)
}
</script>

<template>
  <n-list bordered hoverable clickable>
<!--    <template #header>-->
<!--      股吧热门-->
<!--    </template>-->
    <n-list-item v-for="(item, index) in list" :key="index">
        <n-thing :title="item.nickname" :description="item.desc" :description-style="'font-size: 14px;'"  @click="showPage(item.htid)">
          <template v-if="item.squareImg" #avatar>
            <n-avatar :src="item.squareImg" :size="60">
            </n-avatar>
          </template>
          <template v-if="item.stock_list" #footer>
            <n-flex>
              <n-tag type="info" v-for="(v, i) in item.stock_list" :bordered="false" size="small">
                {{v.name}}
              </n-tag>
            </n-flex>
          </template>
          <template v-if="item.clickNumber" #header-extra>
            <n-flex>
            <n-button secondary  type="warning" size="tiny">讨论数：<n-number-animation
                show-separator
                :from="0"
                :to="item.postNumber"
            />
            </n-button >
            <n-tag :bordered="false" type="warning" size="small">浏览量：<n-number-animation
                  show-separator
                  :from="0"
                  :to="item.clickNumber"
              />
            </n-tag>
            </n-flex>
          </template>
        </n-thing>
    </n-list-item>
  </n-list>
</template>

<style scoped>

</style>