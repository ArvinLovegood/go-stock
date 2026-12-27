<script setup>
import { AsyncMdPreview, AsyncMdEditor, AsyncExportPDF as ExportPDF } from '../../utils/mdEditorAsync'
import MoneyTrend from '../moneyTrend.vue'
import StockLightweightKlineChart from '../StockLightweightKlineChart.vue'
import StockUnusualProfileModal from '../StockUnusualProfileModal.vue'
import { KLINE_MODAL_CONTENT_STYLE, KLINE_MODAL_STYLE } from '../kline/useKlineModalFit'

const modalShow = defineModel('modalShow', { type: Boolean, default: false })
const addTabPane = defineModel('addTabPane', { type: Boolean, default: false })
const addConceptPane = defineModel('addConceptPane', { type: Boolean, default: false })
const renameTabPane = defineModel('renameTabPane', { type: Boolean, default: false })
const modalShow2 = defineModel('modalShow2', { type: Boolean, default: false })
const modalShow3 = defineModel('modalShow3', { type: Boolean, default: false })
const modalShow4 = defineModel('modalShow4', { type: Boolean, default: false })
const modalShow5 = defineModel('modalShow5', { type: Boolean, default: false })
const modalShow6 = defineModel('modalShow6', { type: Boolean, default: false })
const modalShow7 = defineModel('modalShow7', { type: Boolean, default: false })
const enableTools = defineModel('enableTools', { type: Boolean, default: true })
const thinkingMode = defineModel('thinkingMode', { type: Boolean, default: true })
const aiThinkingExpanded = defineModel('aiThinkingExpanded', { type: Boolean, default: false })
const tdxSelectedDateRange = defineModel('tdxSelectedDateRange', { type: Array, default: () => [] })
const tdxAmountFilter = defineModel('tdxAmountFilter', { type: Number, default: 0 })

defineProps({
  formModel: { type: Object, required: true },
  addTabModel: { type: Object, required: true },
  addConceptModel: { type: Object, required: true },
  renameModel: { type: Object, required: true },
  data: { type: Object, required: true },
  theme: { type: String, default: 'light' },
  enableEditor: { type: Boolean, default: false },
  toolbars: { type: Array, default: () => [] },
  aiThinkingPreview: { type: String, default: '' },
  aiConfigs: { type: Array, default: () => [] },
  sysPromptOptions: { type: Array, default: () => [] },
  userPromptOptions: { type: Array, default: () => [] },
  updateCostPriceAndVolumeNew: { type: Function, required: true },
  saveTabPane: { type: Function, required: true },
  saveConceptPane: { type: Function, required: true },
  saveRenameGroup: { type: Function, required: true },
  handleFeishi: { type: Function, required: true },
  clearFeishi: { type: Function, required: true },
  handleKLine: { type: Function, required: true },
  aiReCheckStock: { type: Function, required: true },
  saveAsImage: { type: Function, required: true },
  copyToClipboard: { type: Function, required: true },
  saveAsMarkdown: { type: Function, required: true },
  saveAsWord: { type: Function, required: true },
  share: { type: Function, required: true },
  lwKlineName: { type: String, default: '' },
  lwKlineCode: { type: String, default: '' },
  lwKlineChartHeight: { type: Number, default: 0 },
  currentStockTradingPrice: { type: Object, required: true },
  handleLongEntryPriceUpdate: { type: Function, required: true },
  handleLongStopLossPriceUpdate: { type: Function, required: true },
  handleLongTakeProfitPriceUpdate: { type: Function, required: true },
  handleCostPriceUpdate: { type: Function, required: true },
  tdxRealTimeInfo: { type: Object, required: true },
  tdxDateDisabled: { type: Function, required: true },
  tdxActiveQuickDays: { type: Number, default: 0 },
  tdxAmountFilterOptions: { type: Array, default: () => [] },
  tdxAutoRefresh: { type: Boolean, default: false },
  tdxAmountStats: { type: Array, default: () => [] },
  filteredTdxTransactionList: { type: Array, default: () => [] },
  tdxTransactionPagination: { type: [Object, Boolean], default: false },
  tdxTransactionLoading: { type: Boolean, default: false },
  tdxTransactionColumns: { type: Array, default: () => [] },
  onTdxDateRangeChange: { type: Function, required: true },
  selectRecentDays: { type: Function, required: true },
  toggleAutoRefresh: { type: Function, required: true },
  refreshTdxTransaction: { type: Function, required: true },
  handleTdxTransactionModalClose: { type: Function, required: true },
  amountTagType: { type: Function, required: true },
  formatWan: { type: Function, required: true },
  bindKLineChartRef2: { type: Function, required: true },
  bindKLineChartRef: { type: Function, required: true },
  bindMdEditorRef: { type: Function, required: true },
  bindAiResultScrollRef: { type: Function, required: true },
  bindMdPreviewRef: { type: Function, required: true },
  bindTipsRef: { type: Function, required: true },
  bindAiThinkingScrollRef: { type: Function, required: true },
  bindKlineWrapRef: { type: Function, required: true },
  bindTdxTransactionChartRef: { type: Function, required: true },
  bindTdxNetInflowChartRef: { type: Function, required: true },
  bindUnusualProfileRef: { type: Function, required: true },
})
</script>

<template>
  <n-modal transform-origin="center" size="small" v-model:show="modalShow" :title="formModel.name" style="width: 800px;max-width: calc(100vw - 32px);"
           :preset="'card'">
    <n-form :model="formModel" :rules="{
              costPrice: { required: true, message: '请输入成本'},
              volume: { required: true, message: '请输入数量'},
              alarm:{required: true, message: '涨跌报警值'} ,
              alarmPrice: { required: true, message: '请输入报警价格'},
              sort: { required: true, message: '请输入排序值'},
            }" label-placement="left" label-width="100px">
      <n-grid :cols="2" :x-gap="12">
        <n-gi>
          <n-form-item label="股票成本" path="costPrice">
            <n-input-number v-model:value="formModel.costPrice" clearable placeholder="请输入股票成本（支持负数，如送股除权后的负成本）" style="width: 100%">
              <template #suffix>
                {{ formModel.code.indexOf("hk") >= 0 ? "HK$" : "¥" }}
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="股票数量" path="volume">
            <n-input-number v-model:value="formModel.volume" min="0" step="100" clearable placeholder="请输入股票数量" style="width: 100%">
              <template #suffix>
                股
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="涨跌提醒" path="alarm">
            <n-input-number v-model:value="formModel.alarm" min="0" clearable placeholder="涨跌报警值(%)" style="width: 100%">
              <template #suffix>
                %
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="股价提醒" path="alarmPrice">
            <n-input-number v-model:value="formModel.alarmPrice" min="0" clearable placeholder="股价报警值" style="width: 100%">
              <template #suffix>
                {{ formModel.code.indexOf("hk") >= 0 ? "HK$" : "¥" }}
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="开仓价" path="entryPrice">
            <n-input-number v-model:value="formModel.entryPrice" min="0" step="0.01" clearable placeholder="请输入开仓价" style="width: 100%">
              <template #suffix>
                {{ formModel.code.indexOf("hk") >= 0 ? "HK$" : "¥" }}
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="股票排序" path="sort">
            <n-input-number v-model:value="formModel.sort" min="0" placeholder="排序值" style="width: 100%">
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="止盈价" path="takeProfitPrice">
            <n-input-number v-model:value="formModel.takeProfitPrice" min="0" step="0.01" clearable placeholder="请输入止盈价" style="width: 100%">
              <template #suffix>
                {{ formModel.code.indexOf("hk") >= 0 ? "HK$" : "¥" }}
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
        <n-gi>
          <n-form-item label="止损价" path="stopLossPrice">
            <n-input-number v-model:value="formModel.stopLossPrice" min="0" step="0.01" clearable placeholder="请输入止损价" style="width: 100%">
              <template #suffix>
                {{ formModel.code.indexOf("hk") >= 0 ? "HK$" : "¥" }}
              </template>
            </n-input-number>
          </n-form-item>
        </n-gi>
      </n-grid>
    </n-form>
    <template #footer>
      <n-button type="primary"
                @click="updateCostPriceAndVolumeNew(formModel.code,formModel.costPrice,formModel.volume,formModel.alarm,formModel)">
        保存
      </n-button>
    </template>
  </n-modal>

  <n-modal v-model:show="addTabPane" title="添加分组" style="width: 400px;text-align: left" :preset="'card'">
    <n-form
        :model="addTabModel"
        size="medium"
        label-placement="left"
    >
      <n-grid :cols="2">
        <n-form-item-gi label="分组名称:" path="name" :span="5">
          <n-input v-model:value="addTabModel.name" style="width: 100%" placeholder="请输入分组名称"/>
        </n-form-item-gi>
        <n-form-item-gi label="分组排序:" path="sort" :span="5">
          <n-input-number v-model:value="addTabModel.sort" style="width: 100%" min="0"
                          placeholder="请输入分组排序值"></n-input-number>
        </n-form-item-gi>
      </n-grid>
    </n-form>
    <template #footer>
      <n-flex justify="end">
        <n-button type="primary" @click="saveTabPane">
          保存
        </n-button>
        <n-button type="warning" @click="addTabPane=false">
          取消
        </n-button>
      </n-flex>
    </template>
  </n-modal>
  <n-modal v-model:show="addConceptPane" title="添加概念" style="width: 400px;text-align: left" :preset="'card'">
    <n-form
        :model="addConceptModel"
        size="medium"
        label-placement="left"
    >
      <n-grid :cols="2">
        <n-form-item-gi label="概念名称:" path="name" :span="5">
          <n-input v-model:value="addConceptModel.name" style="width: 100%" placeholder="请输入概念名称"
                   @keyup.enter="saveConceptPane"/>
        </n-form-item-gi>
        <n-form-item-gi label="概念排序:" path="sort" :span="5">
          <n-input-number v-model:value="addConceptModel.sort" style="width: 100%" min="0"
                          placeholder="请输入概念排序值"></n-input-number>
        </n-form-item-gi>
      </n-grid>
    </n-form>
    <template #footer>
      <n-flex justify="end">
        <n-button type="primary" @click="saveConceptPane">
          保存
        </n-button>
        <n-button type="warning" @click="addConceptPane=false">
          取消
        </n-button>
      </n-flex>
    </template>
  </n-modal>
  <n-modal v-model:show="renameTabPane" title="修改分组名称" style="width: 400px;text-align: left" :preset="'card'">
    <n-form :model="renameModel" size="medium" label-placement="left">
      <n-form-item-gi label="分组名称:" path="name" :span="5">
        <n-input v-model:value="renameModel.name" style="width: 100%" placeholder="请输入新的分组名称"
                 @keyup.enter="saveRenameGroup"/>
      </n-form-item-gi>
    </n-form>
    <template #footer>
      <n-flex justify="end">
        <n-button type="primary" @click="saveRenameGroup">
          保存
        </n-button>
        <n-button type="warning" @click="renameTabPane=false">
          取消
        </n-button>
      </n-flex>
    </template>
  </n-modal>
  <n-modal v-model:show="modalShow2" :title="data.name+' '+ data.changePercent+'%'" style="width: 1000px;max-width: calc(100vw - 32px);"
           :preset="'card'" @after-enter="handleFeishi" @after-leave="clearFeishi">
    <!--    <n-image :src="data.fenshiURL" />-->
    <div :ref="bindKLineChartRef2" style="width: 100%; height: 500px;"></div>
  </n-modal>
  <n-modal v-model:show="modalShow3" :title="data.name" style="width: 1000px;max-width: calc(100vw - 32px);" :preset="'card'"
           @after-enter="handleKLine">
    <!--    <n-image :src="data.kURL" />-->
    <div :ref="bindKLineChartRef" style="width: 100%; height: 500px;"></div>
  </n-modal>

  <n-modal transform-origin="center" v-model:show="modalShow4" preset="card" style="width: 800px;max-width: calc(100vw - 32px);"
           :title="'['+data.name+']AI分析'">
    <!-- 思考过程：与正式输出分离；默认折叠显示最新一行，展开后小区域自动滚动；不参与导出/分享/入库 -->
    <div v-if="data.aithinking" class="ai-think" :class="{ 'ai-think--dark': data.darkTheme }">
      <div class="ai-think__head" @click="aiThinkingExpanded = !aiThinkingExpanded">
        <n-flex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
          <n-spin v-if="data.loading" :size="11" />
          <span style="white-space: nowrap">💭 思考过程{{ data.loading ? '（输出中）' : '' }}</span>
          <span v-if="aiThinkingPreview" class="ai-think__preview">{{ aiThinkingPreview }}</span>
        </n-flex>
        <span class="ai-think__toggle">{{ aiThinkingExpanded ? '收起 ▲' : '展开 ▼' }}</span>
      </div>
      <div v-show="aiThinkingExpanded" :ref="bindAiThinkingScrollRef" class="ai-think__body">{{ data.aithinking }}</div>
    </div>
    <n-spin size="small" :show="data.loading && !data.airesult">
      <AsyncMdEditor v-if="enableEditor" :toolbars="toolbars" :ref="bindMdEditorRef" style="height: 440px;max-height: 60vh;text-align: left"
                :modelValue="data.airesult" :theme="theme">
        <template #defToolbars>
          <ExportPDF style="text-align: left" :modelValue="data.airesult"/>
        </template>
      </AsyncMdEditor>
      <div v-if="!enableEditor" :ref="bindAiResultScrollRef" style="height: 440px;max-height: 60vh;text-align: left;overflow-y: auto;">
        <AsyncMdPreview :ref="bindMdPreviewRef" :modelValue="data.airesult" :theme="theme"/>
      </div>
    </n-spin>
    <template #footer>
      <n-flex justify="space-between" :ref="bindTipsRef">
        <n-text type="info" v-if="data.time">
          <n-tag v-if="data.modelName" type="warning" round :title="data.chatId" :bordered="false">
            {{ data.modelName }}
          </n-tag>
          {{ data.time }}
        </n-text>
        <n-text type="success" v-if="data.analysisStatus">{{ data.analysisStatus }}</n-text>
        <n-text type="error">*AI分析结果仅供参考，请以实际行情为准。投资需谨慎，风险自担。</n-text>
      </n-flex>
    </template>
    <template #action>
      <n-flex justify="left" style="margin-bottom: 10px">
        <n-switch v-model:value="enableTools" :round="false">
          <template #checked>
            工具调用
          </template>
          <template #unchecked>
            非工具调用
          </template>
        </n-switch>
        <n-switch v-model:value="thinkingMode" :round="false">
          <template #checked>
            思考模式
          </template>
          <template #unchecked>
            非思考模式
          </template>
        </n-switch>
        <n-gradient-text type="error" style="margin-left: 10px">
          *AI函数工具调用可以增强AI获取数据的能力,但会消耗更多tokens。
        </n-gradient-text>
      </n-flex>
      <n-flex justify="space-between" style="margin-bottom: 10px">
        <n-select style="width: 31%" v-model:value="data.aiConfigId" label-field="name" value-field="ID"
                  :options="aiConfigs" placeholder="请选择AI模型服务配置"/>
        <n-select style="width: 31%" v-model:value="data.sysPromptId" label-field="name" value-field="ID"
                  :options="sysPromptOptions" placeholder="请选择系统提示词"/>
        <n-select style="width: 31%" v-model:value="data.question" label-field="name" value-field="content"
                  :options="userPromptOptions" placeholder="请选择用户提示词"/>
      </n-flex>
      <n-flex justify="right">
        <n-input v-model:value="data.question" style="text-align: left" clearable
                 type="textarea"
                 :show-count="true"
                 placeholder="请输入您的问题:例如{{stockName}}[{{stockCode}}]分析和总结"
                 :autosize="{
              minRows: 2,
              maxRows: 5
            }"
        />
        <!--        <n-button size="tiny" type="error" @click="enableEditor=!enableEditor">编辑/预览</n-button>-->
        <n-button size="tiny" type="warning" @click="aiReCheckStock(data.name,data.code)">开始AI分析</n-button>
        <n-button size="tiny" type="info" @click="saveAsImage(data.name,data.code)">保存为图片</n-button>
        <n-button size="tiny" type="success" @click="copyToClipboard">复制到剪切板</n-button>
        <n-button size="tiny" type="primary" @click="saveAsMarkdown">保存为Markdown文件</n-button>
        <n-button size="tiny" type="primary" @click="saveAsWord">保存为Word文件</n-button>
        <n-button size="tiny" type="error" @click="share(data.code,data.name)">分享到项目社区</n-button>
      </n-flex>
    </template>
  </n-modal>
  <n-modal v-model:show="modalShow5" :title="data.name+'资金趋势'" style="width: 1000px;max-width: calc(100vw - 32px);" :preset="'card'">
    <money-trend :code="data.code" :name="data.name" :days="360" :dark-theme="data.darkTheme"
                 :chart-height="500"></money-trend>
  </n-modal>
  <n-modal
    v-model:show="modalShow6"
    :title="(lwKlineName || '') + ' — 多周期K线'"
    preset="card"
    :style="KLINE_MODAL_STYLE"
    :content-style="KLINE_MODAL_CONTENT_STYLE"
  >
    <div :ref="bindKlineWrapRef">
      <stock-lightweight-kline-chart
        v-if="modalShow6"
        :key="'lightweight-' + lwKlineCode"
        :code="lwKlineCode"
        :stock-name="lwKlineName"
        :dark-theme="data.darkTheme"
        :chart-height="lwKlineChartHeight"
        :long-entry-price="currentStockTradingPrice.entryPrice"
        :long-stop-loss-price="currentStockTradingPrice.stopLossPrice"
        :long-take-profit-price="currentStockTradingPrice.takeProfitPrice"
        :cost-price="currentStockTradingPrice.costPrice"
        @update:longEntryPrice="handleLongEntryPriceUpdate"
        @update:longStopLossPrice="handleLongStopLossPriceUpdate"
        @update:longTakeProfitPrice="handleLongTakeProfitPriceUpdate"
        @update:costPrice="handleCostPriceUpdate"
      />
    </div>
  </n-modal>

  <!-- gotdx 分时图 + 分笔成交明细 -->
  <n-modal
    v-model:show="modalShow7"
    preset="card"
    style="width: 1200px; max-width: calc(100vw - 32px);"
    :content-style="{ padding: '8px' }"
    @after-leave="handleTdxTransactionModalClose"
  >
    <template #header>
      <div style="display:flex; align-items:baseline; gap:12px; flex-wrap:wrap;">
        <span>{{ (data.name || '') + '（' + (data.code || '') + '）' }}</span>
        <template v-if="tdxRealTimeInfo.price > 0">
          <span style="font-size:14px; font-weight:bold;" :style="{ color: tdxRealTimeInfo.changePercent >= 0 ? '#d03050' : '#18a058' }">
            {{ tdxRealTimeInfo.price.toFixed(2) }}
          </span>
          <span style="font-size:13px;" :style="{ color: tdxRealTimeInfo.changePercent >= 0 ? '#d03050' : '#18a058' }">
            {{ tdxRealTimeInfo.changePercent >= 0 ? '+' : '' }}{{ tdxRealTimeInfo.changePercent.toFixed(2) }}%
          </span>
        </template>
      </div>
    </template>
    <template #header-extra>
      <n-flex align="center" :size="8" :wrap="true">
        <n-date-picker
          v-model:value="tdxSelectedDateRange"
          type="daterange"
          size="small"
          style="width:240px;"
          :is-date-disabled="tdxDateDisabled"
          :actions="['confirm']"
          @update:value="onTdxDateRangeChange"
        />
        <n-button-group size="small">
          <n-button
            v-for="n in [2,3, 5, 10, 20, 30]"
            :key="n"
            :type="tdxActiveQuickDays === n ? 'primary' : 'default'"
            :tertiary="tdxActiveQuickDays !== n"
            size="small"
            style="min-width:38px;"
            @click="selectRecentDays(n)"
          >近{{ n }}日</n-button>
        </n-button-group>
        <n-select
          v-model:value="tdxAmountFilter"
          :options="tdxAmountFilterOptions"
          size="small"
          style="width:180px;"
          :consistent-menu-width="false"
        />
        <n-button size="small" :type="tdxAutoRefresh ? 'primary' : 'default'" tertiary @click="toggleAutoRefresh">
          {{ tdxAutoRefresh ? '自动刷新' : '已暂停' }}
        </n-button>
        <n-button size="small" type="primary" tertiary @click="refreshTdxTransaction">刷新</n-button>
      </n-flex>
    </template>
    <div style="display:flex; flex-direction:column; gap:8px;">
      <div :ref="bindTdxTransactionChartRef" style="width: 100%; height: 200px;"></div>

      <!-- 各档位买卖方向占比 + 净流入金额统计 -->
      <div style="display:grid; grid-template-columns: repeat(4, 1fr); gap:8px;">
        <div v-for="stat in tdxAmountStats" :key="stat.level"
             :style="`border:1px solid ${amountTagType(stat.level) === 'default' ? '#dcdfe6' : (
                       amountTagType(stat.level) === 'error' ? '#d03050' :
                       amountTagType(stat.level) === 'warning' ? '#f0a020' :
                       amountTagType(stat.level) === 'info' ? '#2080f0' : '#dcdfe6'
                     )}33; border-radius:6px; padding:8px; font-size:12px;`">
          <div style="display:flex; align-items:center; gap:6px; margin-bottom:6px;">
            <n-tag :type="amountTagType(stat.level)" size="tiny" :bordered="false">{{ stat.name }}</n-tag>
            <n-text depth="3" style="font-size:11px;">共 {{ stat.buyCount + stat.sellCount + stat.neutralCount }} 笔</n-text>
          </div>
          <div style="display:flex; flex-direction:column; gap:2px; line-height:1.5;">
            <div style="display:flex; justify-content:space-between;">
              <span style="color:#d03050;">买 {{ stat.buyPercent.toFixed(1) }}%</span>
              <span style="color:#d03050;">{{ formatWan(stat.buyAmount) }}万</span>
            </div>
            <div style="display:flex; justify-content:space-between;">
              <span style="color:#18a058;">卖 {{ stat.sellPercent.toFixed(1) }}%</span>
              <span style="color:#18a058;">{{ formatWan(stat.sellAmount) }}万</span>
            </div>
            <div style="display:flex; justify-content:space-between;">
              <span style="color:#909399;">中性 {{ stat.neutralPercent.toFixed(1) }}%</span>
              <span style="color:#909399;">{{ formatWan(stat.neutralAmount) }}万</span>
            </div>
            <div style="border-top:1px dashed #dcdfe6; margin-top:4px; padding-top:4px; display:flex; justify-content:space-between; font-weight:bold;">
              <span>净流入</span>
              <span :style="`color:${stat.netInflow >= 0 ? '#d03050' : '#18a058'};`">
                {{ stat.netInflow >= 0 ? '+' : '' }}{{ formatWan(stat.netInflow) }}万
              </span>
            </div>
          </div>
        </div>
      </div>

      <!-- 各档位累计净流入金额变化折线图 -->
      <div :ref="bindTdxNetInflowChartRef" style="width: 100%; height: 200px;"></div>

      <n-data-table
        :columns="tdxTransactionColumns"
        :data="filteredTdxTransactionList"
        :pagination="tdxTransactionPagination"
        :loading="tdxTransactionLoading"
        size="small"
        striped
        :row-key="(row) => row.key"
        :max-height="320"
      />
    </div>
  </n-modal>

  <!-- 个股异动画像弹窗（公共组件）：点自选列表股票名打开 -->
  <StockUnusualProfileModal :ref="bindUnusualProfileRef" :dark-theme="data.darkTheme"/>
</template>

<style scoped>
.md-editor-preview h3 {
  text-align: center !important;
}

.md-editor-preview p {
  text-align: left !important;
}

/* AI 思考过程折叠区（与K线AI分析同款）：默认一条实时预览，展开后小区域滚动；不参与导出/分享 */
.ai-think {
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  overflow: hidden;
  margin-bottom: 10px;
}
.ai-think--dark {
  border-color: #27272a;
  background: #141414;
}
.ai-think__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 5px 10px;
  font-size: 12px;
  cursor: pointer;
  user-select: none;
  background: rgba(148, 163, 184, 0.08);
  color: #64748b;
}
.ai-think--dark .ai-think__head {
  color: #94a3b8;
}
.ai-think__toggle {
  font-size: 11px;
  opacity: 0.8;
  white-space: nowrap;
  margin-left: 8px;
}
.ai-think__preview {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  opacity: 0.85;
}
.ai-think__body {
  max-height: 150px;
  overflow-y: auto;
  padding: 6px 10px;
  font-size: 12px;
  line-height: 1.5;
  color: #64748b;
  white-space: pre-wrap;
  word-break: break-word;
  text-align: left;
}
.ai-think--dark .ai-think__body {
  color: #94a3b8;
}
</style>
