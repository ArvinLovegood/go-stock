<script setup>
import {computed, h, defineAsyncComponent, onBeforeMount, onBeforeUnmount, onMounted,onUnmounted, ref,reactive} from 'vue'
import { GetAIResponseResultList } from '../../wailsjs/go/main/AgentService';
import {NButton, NEllipsis, NText} from "naive-ui";
import ResearchReport from "./researchReport.vue";
import AiRecommendStocksList from "./aiRecommendStocksList.vue";
import PromptTemplateList from "./promptTemplateList.vue";
import AllStockList from "./allStockList.vue";
import AllStockInfoList from "./allStockInfoList.vue";
import CronTaskManager from "./cron-task-manager.vue";
import TradingRecordManager from "./TradingRecordManager.vue";
import StockChangesMonitor from "./stockChangesMonitor.vue";
import TdxUnusualStatsPanel from "./TdxUnusualStatsPanel.vue";
import MCPServiceManager from "./mcp-server-manager.vue";
// skill-manager 内部静态导入 vue-codemirror/@codemirror（约 1.7MB），
// 转为异步组件：首次渲染该页签时才加载，避免拖慢 research 页首屏
const SkillManager = defineAsyncComponent(() => import("./skill-manager.vue"));
import UplimitLadder from "./uplimitLadder.vue";
import PromptPlaza from "./promptPlaza.vue";
import PromptQa from "./promptQa.vue";
import SelectStock from "./SelectStock.vue";
import DailyOperationPlan from "./DailyOperationPlan.vue";
import KnowledgeBaseManager from "./knowledge-base-manager.vue";
import {EventsOff, EventsOn} from "../../wailsjs/runtime";
import {useRoute} from 'vue-router'


const nowTab = ref("AI分析报告")
const route = useRoute()
onBeforeMount(() => {
  nowTab.value = route.query.name
})

onBeforeUnmount(() => {
  EventsOff("changeResearchTab")
})

onUnmounted(() => {

});

EventsOn("changeResearchTab", async (msg) => {
  console.log("changeResearchTab", msg)
  updateTab(msg.name)
})
function updateTab(name) {
  nowTab.value = name
}
</script>

<template>
  <n-card>
    <n-tabs class="research-tabs" type="line" animated @update-value="updateTab" :value="nowTab" style="--wails-draggable:no-drag">
      <n-tab-pane name="AI分析报告">
        <ResearchReport/>
      </n-tab-pane>
      <n-tab-pane name="股票推荐记录">
        <AiRecommendStocksList/>
      </n-tab-pane>
      <n-tab-pane name="异动监控">
        <StockChangesMonitor/>
      </n-tab-pane>
      <n-tab-pane name="通达信异动">
        <TdxUnusualStatsPanel/>
      </n-tab-pane>
      <n-tab-pane name="涨停梯队">
        <UplimitLadder/>
      </n-tab-pane>
      <n-tab-pane name="提示词模板">
        <PromptTemplateList/>
      </n-tab-pane>
      <n-tab-pane name="提示词广场">
        <PromptPlaza/>
      </n-tab-pane>
      <n-tab-pane name="问答广场">
        <PromptQa/>
      </n-tab-pane>
      <n-tab-pane name="形态选股">
        <AllStockList/>
      </n-tab-pane>
      <n-tab-pane name="指标选股">
        <SelectStock/>
      </n-tab-pane>
      <n-tab-pane name="定时任务">
        <CronTaskManager />
      </n-tab-pane>
      <n-tab-pane name="交易日志">
        <TradingRecordManager />
      </n-tab-pane>
      <n-tab-pane name="每日操作计划">
        <DailyOperationPlan/>
      </n-tab-pane>
<!--      <n-tab-pane name="全部股票信息">-->
<!--        <AllStockInfoList/>-->
<!--      </n-tab-pane>-->
      <n-tab-pane name="MCP服务">
        <MCPServiceManager/>
      </n-tab-pane>
      <n-tab-pane name="技能管理">
        <SkillManager/>
      </n-tab-pane>
      <n-tab-pane name="知识库管理">
        <KnowledgeBaseManager/>
      </n-tab-pane>
    </n-tabs>
  </n-card>
</template>

<style scoped>
.research-tabs {
  height: 100%;
  min-height: 0;
}
.research-tabs :deep(.n-tabs-pane-wrapper),
.research-tabs :deep(.n-tab-pane) {
  height: 100%;
  min-height: 0;
}
.research-tabs :deep(.n-tab-pane) {
  overflow-x: hidden;
  overflow-y: auto;
}
</style>
