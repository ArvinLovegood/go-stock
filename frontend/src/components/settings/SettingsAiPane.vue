<script setup>
import { useRouter } from 'vue-router'
import HelpTip from './SettingsHelpTip.vue'
import './settings-panes.css'

defineProps({
  form: { type: Object, required: true },
})

const router = useRouter()

function goAiConfigs() {
  router.push({name: 'aiConfigs'})
}
</script>

<template>

          <n-grid :cols="24" :x-gap="20" :y-gap="4" style="text-align: left">
            <n-gi :span="24">
              <n-divider title-placement="left">诊股与采集</n-divider>
            </n-gi>
            <n-gi :span="24">
              <div class="basic-switches">
                <div class="basic-switch-row">
                  <span>AI 诊股</span>
                  <n-switch v-model:value="form.openAI.enable"/>
                </div>
                <div class="basic-switch-row">
                  <span>爬虫 HTTP 代理</span>
                  <n-switch v-model:value="form.httpProxyEnabled"/>
                </div>
              </div>
            </n-gi>
            <n-form-item-gi :span="8" v-if="form.openAI.enable" path="openAI.crawlTimeOut">
              <template #label>
                资讯采集超时
                <HelpTip :lines="['资讯采集超时时间，单位秒']"/>
              </template>
              <n-input-number :min="30" :step="1" v-model:value="form.openAI.crawlTimeOut" style="width: 100%">
                <template #suffix>秒</template>
              </n-input-number>
            </n-form-item-gi>
            <n-form-item-gi :span="8" v-if="form.openAI.enable" path="openAI.kDays">
              <template #label>
                日 K 线数据
                <HelpTip :lines="['天数越多消耗 tokens 越多']"/>
              </template>
              <n-input-number :min="30" :step="1" :max="60" v-model:value="form.openAI.kDays" style="width: 100%">
                <template #suffix>天</template>
              </n-input-number>
            </n-form-item-gi>
            <n-form-item-gi :span="12" v-if="form.httpProxyEnabled" label="代理地址" path="httpProxy">
              <n-input type="text" placeholder="爬虫 HTTP 代理地址" v-model:value="form.httpProxy" clearable/>
            </n-form-item-gi>
            <n-form-item-gi :span="12" v-if="form.httpProxyEnabled" path="httpProxyMode">
              <template #label>
                代理作用范围
                <HelpTip :lines="['仅国外站点与数据：国内数据源保持直连（推荐）', '全局所有请求：全部请求走代理']"/>
              </template>
              <n-radio-group v-model:value="form.httpProxyMode" name="httpProxyMode">
                <n-radio value="overseas">仅国外站点与数据</n-radio>
                <n-radio value="global">全局所有请求</n-radio>
              </n-radio-group>
            </n-form-item-gi>

            <template v-if="form.openAI.enable">
              <n-gi :span="24">
                <n-divider title-placement="left">默认提示词</n-divider>
              </n-gi>
              <n-form-item-gi :span="12" label="默认系统提示词" path="openAI.prompt">
                <n-input v-model:value="form.openAI.prompt" type="textarea" :show-count="true"
                         placeholder="请输入系统提示词" :autosize="{ minRows: 4, maxRows: 8 }"/>
              </n-form-item-gi>
              <n-form-item-gi :span="12" label="默认个股分析提示词" path="openAI.questionTemplate">
                <n-input v-model:value="form.openAI.questionTemplate" type="textarea" :show-count="true"
                         placeholder="例如 {{stockName}}[{{stockCode}}]分析和总结"
                         :autosize="{ minRows: 4, maxRows: 8 }"/>
              </n-form-item-gi>
              <n-gi :span="24">
                <n-divider title-placement="left">模型服务</n-divider>
              </n-gi>
              <n-gi :span="24">
                <n-alert type="info" :bordered="false">
                  <n-space align="center">
                    <n-text>模型服务在独立页面管理（共 {{ form.openAI.aiConfigs?.length || 0 }} 个配置，可在管理页为单个配置生成二维码）</n-text>
                    <n-button type="primary" size="small" tag="a" @click="goAiConfigs">前往管理</n-button>
                  </n-space>
                </n-alert>
              </n-gi>
            </template>
          </n-grid>
</template>
