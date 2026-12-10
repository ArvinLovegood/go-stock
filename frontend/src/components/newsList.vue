<script setup>
import {GetAiConfigs, GetConfig, InterpretNewsStream} from "../../wailsjs/go/main/App";
import {EventsOff, EventsOn} from '../../wailsjs/runtime'
import {RefreshCircle, RefreshCircleSharp, RefreshOutline, SparklesOutline} from "@vicons/ionicons5";
import {computed, h, nextTick, onBeforeMount, onBeforeUnmount, onMounted,onUnmounted, ref, watch} from 'vue'
import {useMessage} from 'naive-ui'
import {MdPreview} from 'md-editor-v3'
import 'md-editor-v3/lib/preview.css';

const { headerTitle,newsList } = defineProps({
  headerTitle: {
    type: String,
    default: '市场资讯'
  },
  newsList: {
    type: Array,
    default: () => []
  },
})

const emits = defineEmits(['update:message'])

const message = useMessage()

const updateMessage = () => {
  emits('update:message', headerTitle)
}

// ==================== AI 解读 ====================
const AI_CONFIG_STORAGE_KEY = 'goStockNewsAiConfigId'
const aiConfigs = ref([])
const aiConfigId = ref(null)
const aiModal = ref({
  show: false,
  loading: false,
  title: '',
  content: '',
  rawItem: null,
})
let aiStreamActive = ref(false)
const darkTheme = ref(false)
const mdPreviewTheme = computed(() => darkTheme.value ? 'dark' : 'light')
const aiScrollbarRef = ref(null)

// 流式输出自动滚动到底部
watch(() => aiModal.value.content, () => {
  nextTick(() => {
    const sb = aiScrollbarRef.value
    if (sb) {
      sb.scrollTo({top: sb.contentEl?.scrollHeight || 999999, behavior: 'auto'})
    }
  })
})

// 模型选择持久化
watch(aiConfigId, (val) => {
  if (val) {
    localStorage.setItem(AI_CONFIG_STORAGE_KEY, String(val))
  }
})
onMounted(() => {
  GetAiConfigs().then(res => {
    if (res && res.length > 0) {
      // 优先使用上次选择的模型（本地持久化），无效时回退第一个配置
      const saved = parseInt(localStorage.getItem(AI_CONFIG_STORAGE_KEY) || '', 10)
      const matched = res.find(c => c.ID === saved)
      aiConfigId.value = matched ? saved : res[0].ID
      aiConfigs.value = res
    }
    configsLoaded = true
    // 配置加载完成前就点击了按钮：直接补发解读请求
    if (pendingItem) {
      const it = pendingItem
      pendingItem = null
      interpretNews(it)
    }
  }).catch(err => { console.error("GetAiConfigs error:", err) })

  GetConfig().then(result => {
    if (result.darkTheme) {
      darkTheme.value = true
    }
  }).catch(err => { console.error("GetConfig error:", err) })

  // 专属事件流（与个股 AI 分析的 newChatStream 相互独立）
  EventsOn("newsAIStream", (msg) => {
    if (!aiStreamActive.value) return
    if (msg === "DONE") {
      aiStreamActive.value = false
      aiModal.value.loading = false
      return
    }
    if (msg && (msg.content || msg.reasoning_content || msg.extraContent)) {
      aiModal.value.loading = false
      if (msg.content) {
        aiModal.value.content += msg.content
      }
      if (msg.reasoning_content) {
        aiModal.value.content += msg.reasoning_content
      }
      if (msg.extraContent) {
        aiModal.value.content += msg.extraContent
      }
    }
  })
})

onBeforeUnmount(() => {
  EventsOff("newsAIStream")
})

// 模型配置加载竞态：加载完成前点击按钮先挂起，加载后自动补发
let configsLoaded = false
let pendingItem = null

function interpretNews(item) {
  if (!aiConfigId.value) {
    if (!configsLoaded) {
      pendingItem = item
      aiModal.value = {
        show: true,
        loading: true,
        title: item.title || item.content?.substring(0, 40) || '',
        content: '',
        rawItem: item,
      }
      return
    }
    message.error("请先在设置中配置AI模型")
    return
  }
  aiStreamActive.value = true
  const title = item.title || item.content?.substring(0, 40) || ''
  aiModal.value = {
    show: true,
    loading: true,
    title: title,
    content: '',
    rawItem: item,
  }
  InterpretNewsStream(item.title || '', item.content || '', headerTitle, item.dataTime || '', aiConfigId.value).catch(err => {
    aiStreamActive.value = false
    aiModal.value.loading = false
    const errMsg = err?.message || err || "未知错误"
    message.error("AI解读请求失败: " + errMsg)
    aiModal.value.content = "❌ AI解读请求失败: " + errMsg
  })
}
</script>

<template>
  <n-list bordered>
    <template #header>
      <n-flex justify="space-between" align="center">
        <n-text strong>{{ headerTitle }}</n-text>
        <n-button  :bordered="false" @click="updateMessage"><n-icon color="#409EFF" size="25" :component="RefreshCircleSharp"/></n-button>
      </n-flex>
    </template>
    <n-list-item v-for="(item,idx) in newsList" :key="item.ID">
      <n-space justify="center" v-if="idx!==0 && item.dataTime.substring(0,10) !== newsList[idx-1].dataTime.substring(0,10)">
        <n-divider>
          {{ item.dataTime.substring(0,10) }}
        </n-divider>
      </n-space>
      <n-space justify="start" >
        <n-collapse v-if="item.title" arrow-placement="right" >
          <n-collapse-item :name="item.title">
            <template #header>
              <n-tag size="small" :type="item.isRed?'error':'warning'" :bordered="false"> {{ item.time }}</n-tag>
              <n-text size="small" :type="item.isRed?'error':'info'" :bordered="false">{{ item.title }}</n-text>
            </template>
            <n-text justify="start" :bordered="false" :type="item.isRed?'error':'info'">
              {{ item.content }}
            </n-text>
          </n-collapse-item>
        </n-collapse>
        <n-text  v-if="!item.title" justify="start" :bordered="false" :type="item.isRed?'error':'info'">
          <n-tag size="small" :type="item.isRed?'error':'warning'" :bordered="false"> {{ item.time }}</n-tag>
          {{ item.content }}
        </n-text>
      </n-space>
      <n-space v-if="item.subjects" style="margin-top: 2px">
        <n-tag :bordered="false" type="success" size="small" v-for="sub in item.subjects">
          {{ sub }}
        </n-tag>
        <n-space v-if="item.stocks">
          <n-tag :bordered="false" type="warning" size="small" v-for="sub in item.stocks">
            {{ sub }}
          </n-tag>
        </n-space>
        <n-tag v-if="item.url" :bordered="false" type="warning" size="small">
          <a :href="item.url" target="_blank">
            <n-text type="warning">查看原文</n-text>
          </a>
        </n-tag>
        <n-tag v-if="item.sentimentResult" :bordered="false" :type="item.sentimentResult==='看涨'?'error':item.sentimentResult==='看跌'?'success':'info'" size="small">
          {{ item.sentimentResult }}
        </n-tag>
      </n-space>
      <!-- AI 解读入口：每条资讯一个小按钮 -->
      <n-space :size="6" align="center" style="margin-top: 4px">
        <n-button text type="primary" size="tiny" @click.stop="interpretNews(item)">
          <template #icon>
            <n-icon :component="SparklesOutline" size="13"/>
          </template>
          AI解读
        </n-button>
      </n-space>
    </n-list-item>

    <!-- AI 解读弹窗 -->
    <n-modal v-model:show="aiModal.show" preset="card" style="width: 760px; max-width: 92vw"
             :title="'AI解读 · ' + (aiModal.title.length > 22 ? aiModal.title.substring(0, 22) + '…' : aiModal.title)">
      <template #header-extra>
        <n-text depth="3" style="font-size: 12px">{{ headerTitle }}</n-text>
      </template>
      <n-spin :show="aiModal.loading">
        <n-scrollbar ref="aiScrollbarRef" style="max-height: 60vh" v-if="aiModal.content">
          <MdPreview :model-value="aiModal.content" :theme="mdPreviewTheme" preview-theme="github"
                     :code-foldable="false" class="ai-news-md" style="background: transparent"/>
        </n-scrollbar>
        <n-empty v-else description="AI 正在解读，请稍候…（首次响应可能需要几秒）" style="padding: 60px 0"/>
      </n-spin>
      <template #footer>
        <n-space justify="space-between" align="center" :wrap="false">
          <n-space :size="8" align="center" :wrap="false">
            <n-text depth="3" style="font-size: 12px; white-space: nowrap">模型</n-text>
            <n-select v-model:value="aiConfigId" :options="aiConfigs" label-field="name" value-field="ID"
                      size="small" style="width: 260px" placeholder="选择AI模型"/>
          </n-space>
          <n-space :size="8" :wrap="false">
            <n-text depth="3" style="font-size: 12px">仅供参考，不构成投资建议</n-text>
            <n-button size="small" v-if="!aiStreamActive" @click="interpretNews(aiModal.rawItem)">
              重新解读
            </n-button>
            <n-button size="small" v-else :loading="true" type="primary" ghost>
              解读中
            </n-button>
            <n-button size="small" type="primary" @click="aiModal.show = false">关闭</n-button>
          </n-space>
        </n-space>
      </template>
    </n-modal>
  </n-list>
</template>
<style scoped>
/* AI 解读内容紧凑排版：小字号、收紧标题与段落间距 */
.ai-news-md :deep(.md-editor-preview-wrapper) {
  padding: 0 4px;
  text-align: left;
}
.ai-news-md :deep(.md-editor-preview) {
  font-size: 13px;
  line-height: 1.6;
  text-align: left;
}
.ai-news-md :deep(.md-editor-preview h1),
.ai-news-md :deep(.md-editor-preview h2),
.ai-news-md :deep(.md-editor-preview h3),
.ai-news-md :deep(.md-editor-preview h4) {
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.5;
  margin: 10px 0 6px;
  padding: 0 0 4px;
  border-bottom: none;
  text-align: left;
}
.ai-news-md :deep(.md-editor-preview p) {
  margin: 4px 0;
  white-space: pre-wrap;
  word-break: break-word;
}
.ai-news-md :deep(.md-editor-preview ul),
.ai-news-md :deep(.md-editor-preview ol) {
  margin: 4px 0;
  padding-left: 20px;
}
.ai-news-md :deep(.md-editor-preview li) {
  margin: 2px 0;
}
.ai-news-md :deep(.md-editor-preview hr) {
  margin: 8px 0;
}
.ai-news-md :deep(.md-editor-preview blockquote) {
  margin: 6px 0;
  padding: 2px 10px;
  font-size: 12.5px;
}
.ai-news-md :deep(.md-editor-preview table) {
  font-size: 12.5px;
}
.ai-news-md :deep(.md-editor-preview strong) {
  font-weight: 600;
}
</style>
