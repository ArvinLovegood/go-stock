<script setup lang="ts">
// 合约行情独立页：集中展示全部合约
// - 美股永续（TRADIFI_PERPETUAL）：bn: 前缀，复用 BinanceFuturesList（market=tradfi）
// - USDT-M 永续（加密）：bn: 前缀，复用 BinanceFuturesList（market=crypto）
// - 模拟盘 / 实盘：同一 OKXTradingPanel 渲染两份实例，分别固定走 OKX 模拟环境 / 实盘环境
//   （各用各的密钥）；active 只在对应页签激活时为 true，避免双实例同时轮询。
// - 币安模拟盘 / 实盘：同一 BinanceTradingPanel 渲染两份实例，分别固定走币安测试网 / 实盘环境（与 OKX 同模式）。
// 显隐由设置页「启用合约行情」开关控制（enableContracts）。
import {onBeforeMount, ref} from 'vue'
import { GetConfig } from '../../wailsjs/go/main/SystemService'
import BinanceFuturesList from './BinanceFuturesList.vue'
import BinanceTradingPanel from './BinanceTradingPanel.vue'
import OKXTradingPanel from './OKXTradingPanel.vue'
import OKXRankingsPanel from './OKXRankingsPanel.vue'
import ExchangeNewsPanel from './ExchangeNewsPanel.vue'

const darkTheme = ref(false)
const activeTab = ref('news')
// 交易页签显隐开关：设置页开启「OKX交易」/「币安交易」后才展示对应模拟盘/实盘页签
const okxTradeEnabled = ref(false)
const bnTradeEnabled = ref(false)

onBeforeMount(() => {
  GetConfig().then((res) => {
    darkTheme.value = !!res.darkTheme
    okxTradeEnabled.value = res.okxEnableTrade === true
    bnTradeEnabled.value = res.binanceEnableTrade === true
  }).catch((err) => {
    console.error('GetConfig error:', err)
  })
})
</script>

<template>
  <div class="all-contracts-page">
    <!-- display-directive="show:lazy"：页签内容首次激活才渲染，避免一进页面 8 个面板同时
         并发拉数据挤占后端 4 并发通道（表现为多个页签一起转圈） -->
    <n-tabs v-model:value="activeTab" type="line" animated>
      <n-tab-pane display-directive="show:lazy" name="news" tab="公告资讯">
        <ExchangeNewsPanel :dark-theme="darkTheme"/>
      </n-tab-pane>
      <n-tab-pane display-directive="show:lazy" name="us" tab="美股永续">
        <BinanceFuturesList :dark-theme="darkTheme" market="tradfi" :active="activeTab === 'us'"/>
      </n-tab-pane>
      <n-tab-pane display-directive="show:lazy" name="crypto" tab="加密永续">
        <BinanceFuturesList :dark-theme="darkTheme" market="crypto" :active="activeTab === 'crypto'"/>
      </n-tab-pane>
      <n-tab-pane display-directive="show:lazy" name="rankings" tab="行情榜单">
        <OKXRankingsPanel :dark-theme="darkTheme" :active="activeTab === 'rankings'"/>
      </n-tab-pane>
      <n-tab-pane v-if="okxTradeEnabled" display-directive="show:lazy" name="okxSim" tab="模拟盘">
        <OKXTradingPanel :dark-theme="darkTheme" :simulated="true" :active="activeTab === 'okxSim'"/>
      </n-tab-pane>
      <n-tab-pane v-if="bnTradeEnabled" display-directive="show:lazy" name="bnSim" tab="币安模拟盘">
        <BinanceTradingPanel :dark-theme="darkTheme" :simulated="true" :active="activeTab === 'bnSim'"/>
      </n-tab-pane>
      <n-tab-pane v-if="okxTradeEnabled" display-directive="show:lazy" name="okxLive">
        <template #tab>
          <span class="live-tab-label">实盘</span>
          <n-tag type="error" size="tiny" :bordered="false">真实资金</n-tag>
        </template>
        <OKXTradingPanel :dark-theme="darkTheme" :simulated="false" :active="activeTab === 'okxLive'"/>
      </n-tab-pane>
      <n-tab-pane v-if="bnTradeEnabled" display-directive="show:lazy" name="bnLive">
        <template #tab>
          <span class="live-tab-label">币安实盘</span>
          <n-tag type="error" size="tiny" :bordered="false">真实资金</n-tag>
        </template>
        <BinanceTradingPanel :dark-theme="darkTheme" :simulated="false" :active="activeTab === 'bnLive'"/>
      </n-tab-pane>
    </n-tabs>
  </div>
</template>

<style scoped>
.all-contracts-page {
  padding: 12px 16px;
  box-sizing: border-box;
  height: 100%;
  overflow: hidden;
}
.all-contracts-page > :deep(.n-tabs) {
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.all-contracts-page > :deep(.n-tabs > .n-tabs-nav) {
  flex: 0 0 auto;
}
.all-contracts-page > :deep(.n-tabs > .n-tabs-pane-wrapper) {
  flex: 1 1 0;
  min-height: 0;
}
.all-contracts-page > :deep(.n-tabs > .n-tabs-pane-wrapper > .n-tab-pane) {
  height: 100%;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  padding-top: 10px;
}

/* 实盘页签：名称 + 红色「真实资金」小标 */
.live-tab-label {
  margin-right: 4px;
}
</style>