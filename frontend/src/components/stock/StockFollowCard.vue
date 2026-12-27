<script setup>
defineProps({
  result: { type: Object, required: true },
  groupId: { type: [Number, String], required: true },
  holderInfoMap: { type: Object, required: true },
  openAiEnable: { type: Boolean, default: false },
  setGroupOptions: { type: Array, default: () => [] },
  setConceptOptions: { type: Array, default: () => [] },
  holderDateText: { type: Function, required: true },
  holderNumText: { type: Function, required: true },
  holderRatioType: { type: Function, required: true },
  isAShareCardCode: { type: Function, required: true },
  renderSetGroupLabel: { type: Function, required: true },
  renderSetConceptLabel: { type: Function, required: true },
  rowMoreOptions: { type: Array, default: () => [] },
})
const emit = defineEmits(['kline', 'fenshi', 'transaction', 'ai', 'set-group', 'set-concept', 'more', 'remove'])
</script>

<template>
          <n-card :data-sort="result.sort" :id="result['股票代码']" :data-code="result['股票代码']" :bordered="true"
                  :title="result['股票名称']" :closable="false"
                  @close="emit('remove', result['股票代码'], result['股票名称'], result.key)">
            <!-- 行情区：大字价格 + 涨跌幅 + 盈亏 | 分时走势 -->
            <n-grid :cols="12" :y-gap="6">
              <n-gi :span="6">
                <n-flex vertical :size="2">
                  <n-flex align="baseline" :size="6">
                    <n-text :type="result.type" style="font-size: 18px; font-weight: 600;">
                      <n-number-animation :duration="1000" :precision="2" :from="result['上次当前价格']"
                                          :to="Number(result['当前价格'])"/>
                    </n-text>
                    <n-text :type="result.type" style="font-size: 13px;">
                      <n-number-animation :duration="1000" :precision="3" :from="result.lastChangePercent" :to="result.changePercent"/>
                      %
                    </n-text>
                  </n-flex>
                  <n-flex align="center" :size="4">
                    <n-tag size="tiny" :type="result.type" :bordered="false" v-if="result['盘前盘后']>0">
                      盘后 {{ result['盘前盘后'] }} {{ result['盘前盘后涨跌幅'] }}%
                    </n-tag>
                    <n-text v-if="result.costVolume>0" size="small" :type="result.type">
                      盈亏 <n-number-animation :duration="1000" :precision="2" :from="result.lastProfitAmountToday" :to="result.profitAmountToday"/>
                    </n-text>
                  </n-flex>
                </n-flex>
              </n-gi>
              <n-gi :span="6">
                <stock-spark-line :last-price="Number(result['当前价格'])" :open-price="Number(result['昨日收盘价'])"
                                  :stock-code="result['股票代码']" :stock-name="result['股票名称']"></stock-spark-line>
              </n-gi>
            </n-grid>
            <!-- 关键行情：高/低/昨收/今开 -->
            <n-grid :cols="4" :y-gap="4" :x-gap="4" style="margin-top: 4px;">
              <n-gi>
                <n-text :type="result.highRate >= 0 ? 'error' : 'success'" style="font-size: 12px;">
                  {{ "高 " + result["今日最高价"] + " " + result.highRate + "%" }}
                </n-text>
              </n-gi>
              <n-gi>
                <n-text :type="result.lowRate >= 0 ? 'error' : 'success'" style="font-size: 12px;">
                  {{ "低 " + result["今日最低价"] + " " + result.lowRate + "%" }}
                </n-text>
              </n-gi>
              <n-gi>
                <n-text :type="'info'" :depth="3" style="font-size: 12px;">{{ "昨收 " + result["昨日收盘价"] }}</n-text>
              </n-gi>
              <n-gi>
                <n-text :type="'info'" :depth="3" style="font-size: 12px;">{{ "今开 " + result["今日开盘价"] }}</n-text>
              </n-gi>
            </n-grid>
            <!-- 股东数据：单行紧凑展示 -->
            <n-flex v-if="isAShareCardCode(result['股票代码']) && holderInfoMap[result['股票代码']]" align="center" :size="6" style="margin-top: 4px;">
              <n-text v-if="holderDateText(holderInfoMap[result['股票代码']])" :type="'info'" :depth="3" style="font-size: 12px;">{{ holderDateText(holderInfoMap[result['股票代码']]) }}期</n-text>
              <n-text style="font-size: 12px;">股东 {{ holderNumText(holderInfoMap[result['股票代码']]) }}</n-text>
              <n-text v-if="holderInfoMap[result['股票代码']].TOTAL_NUM_RATIO !== null && holderInfoMap[result['股票代码']].TOTAL_NUM_RATIO !== undefined"
                      :type="holderRatioType(holderInfoMap[result['股票代码']])" style="font-size: 12px;">
                环比 {{ Number(holderInfoMap[result['股票代码']].TOTAL_NUM_RATIO) >= 0 ? '+' : '' }}{{ Number(holderInfoMap[result['股票代码']].TOTAL_NUM_RATIO).toFixed(2) }}%
              </n-text>
              <n-text v-if="holderInfoMap[result['股票代码']].HOLD_FOCUS" :type="'info'" :depth="3" style="font-size: 12px;">
                筹码{{ holderInfoMap[result['股票代码']].HOLD_FOCUS }}
              </n-text>
            </n-flex>
            <n-collapse accordion v-if="result['买一报价']>0">
              <n-collapse-item title="盘口" name="1" v-if="result['买一报价']>0">
                <template #header-extra>
                  <n-flex justify="space-between">
                    <n-text :type="'info'">{{ "买一 " + result["买一报价"] + '(' + result["买一申报"] + ")" }}</n-text>
                    <n-text :type="'info'">{{ "卖一 " + result["卖一报价"] + '(' + result["卖一申报"] + ")" }}</n-text>
                  </n-flex>
                </template>
                <n-grid :cols="2" :y-gap="4" :x-gap="4">
                  <n-gi v-if="result['买一报价']>0">
                    <n-text :type="'info'">{{ "买一 " + result["买一报价"] + '(' + result["买一申报"] + ")" }}</n-text>
                  </n-gi>
                  <n-gi v-if="result['卖一报价']>0">
                    <n-text :type="'info'">{{ "卖一 " + result["卖一报价"] + '(' + result["卖一申报"] + ")" }}</n-text>
                  </n-gi>

                  <n-gi v-if="result['买二报价']>0">
                    <n-text :type="'info'">{{ "买二 " + result["买二报价"] + '(' + result["买二申报"] + ")" }}</n-text>
                  </n-gi>
                  <n-gi v-if="result['卖二报价']>0">
                    <n-text :type="'info'">{{ "卖二 " + result["卖二报价"] + '(' + result["卖二申报"] + ")" }}</n-text>
                  </n-gi>

                  <n-gi v-if="result['买三报价']>0">
                    <n-text :type="'info'">{{ "买三 " + result["买三报价"] + '(' + result["买三申报"] + ")" }}</n-text>
                  </n-gi>
                  <n-gi v-if="result['卖三报价']>0">
                    <n-text :type="'info'">{{ "买三 " + result["卖三报价"] + '(' + result["卖三申报"] + ")" }}</n-text>
                  </n-gi>

                  <n-gi v-if="result['买四报价']>0">
                    <n-text :type="'info'">{{ "买四 " + result["买四报价"] + '(' + result["买四申报"] + ")" }}</n-text>
                  </n-gi>
                  <n-gi v-if="result['卖四报价']>0">
                    <n-text :type="'info'">{{ "卖四 " + result["卖四报价"] + '(' + result["卖四申报"] + ")" }}</n-text>
                  </n-gi>

                  <n-gi v-if="result['买五报价']>0">
                    <n-text :type="'info'">{{ "买五 " + result["买五报价"] + '(' + result["买五申报"] + ")" }}</n-text>
                  </n-gi>
                  <n-gi v-if="result['卖五报价']>0">
                    <n-text :type="'info'">{{ "卖五 " + result["卖五报价"] + '(' + result["卖五申报"] + ")" }}</n-text>
                  </n-gi>
                </n-grid>
              </n-collapse-item>
            </n-collapse>
            <template #header-extra>
              <n-tag size="small" :bordered="false">{{ result['股票代码'] }}</n-tag>
            </template>
            <template #footer>
              <n-flex justify="center" align="center" :size="6">
                <n-text :type="'info'" :depth="3" style="font-size: 12px;">{{ result["日期"] + " " + result["时间"] }}</n-text>
                <n-tag size="small" v-if="result.volume>0" :type="result.profitType">{{ result.volume + "股" }}</n-tag>
                <n-tag size="small" v-if="result.costPrice>0" :type="result.profitType">
                  {{ "成本:" + result.costPrice + "*" + result.costVolume + " " + result.profit + "% (" + result.profitAmount + "¥)" }}
                </n-tag>
                <n-button size="tiny" type="primary" secondary
                          @click="emit('kline', result['股票代码'], result['股票名称'])">
                  多周期K线
                </n-button>
              </n-flex>
            </template>
            <template #action>
              <n-flex justify="space-between" align="center" :size="4">
                <n-flex :size="4">
                  <n-button size="tiny" type="error" secondary
                            @click="emit('fenshi', result['股票代码'], result['股票名称'], result.changePercent)">分时</n-button>
                  <n-button size="tiny" type="info" secondary @click="emit('transaction', result['股票代码'], result['股票名称'])">成交明细</n-button>
                  <n-button v-if="openAiEnable" size="tiny" type="warning" secondary
                            @click="emit('ai', result['股票名称'], result['股票代码'])">AI分析</n-button>
                </n-flex>
                <n-flex :size="4">
                  <n-dropdown trigger="click" :options="setGroupOptions"
                              :menu-props="() => ({ style: 'max-height:300px; overflow-y:auto;' })"
                              :render-label="(option) => renderSetGroupLabel(option, result['股票代码'])"
                              @select="(groupId) => emit('set-group', groupId, result['股票代码'], result['股票名称'])">
                    <n-button type="warning" size="tiny" quaternary>分组</n-button>
                  </n-dropdown>
                  <n-dropdown trigger="click" :options="setConceptOptions"
                              :menu-props="() => ({ style: 'max-height:300px; overflow-y:auto;' })"
                              :render-label="(option) => renderSetConceptLabel(option, result['股票代码'])"
                              @select="(conceptId) => emit('set-concept', conceptId, result['股票代码'], result['股票名称'])">
                    <n-button type="info" size="tiny" quaternary>概念</n-button>
                  </n-dropdown>
                  <n-dropdown trigger="click" :options="rowMoreOptions"
                              :menu-props="() => ({ style: 'max-height:300px; overflow-y:auto;' })"
                              @select="(key) => emit('more', key)">
                    <n-button size="tiny" quaternary>更多▾</n-button>
                  </n-dropdown>
                </n-flex>
              </n-flex>
            </template>
          </n-card>
</template>
