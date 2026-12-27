(function () {
  const noop = function () { return function () {} }
  window.runtime = new Proxy({}, {
    get: function (_, prop) {
      if (prop === 'EventsOnMultiple' || prop === 'EventsOn' || prop === 'EventsOff' || prop === 'EventsOnce') return noop
      if (prop === 'EventsEmit') return function () {}
      return function () { return Promise.resolve() }
    }
  })
  const config = {
    ID: 1, tushareToken: '', iwencaiApiKey: '', emApiKey: '', deepSeekSearchApiKey: '',
    dingPushEnable: false, dingRobot: '', feishuPushEnable: false, feishuRobot: '', feishuSecret: '',
    feishuAtMode: 'all', feishuAtUsers: '', feishuBotEnable: false, feishuAppId: '', feishuAppSecret: '',
    localPushEnable: true, updateBasicInfoOnStart: false, refreshInterval: 5,
    openAiEnable: true, prompt: '', questionTemplate: '{{stockName}}分析和总结', crawlTimeOut: 30, kDays: 30,
    enableDanmu: true, browserPath: '', enableNews: false, darkTheme: false, enableFund: false,
    enableContracts: true, enablePushNews: true, tdxUnusualNotify: false, enableOnlyPushRedNews: false,
    sponsorCode: '', finCalApiKey: '', httpProxy: '', httpProxyEnabled: false, httpProxyMode: 'overseas',
    qgqpBId: '', updateChannel: 'release', promptPlazaApiBase: 'https://example.com',
    promptPlazaApiOptions: ['https://example.com'],
    aiConfigs: [{ ID: 1, name: 'demo', modelName: 'grok' }],
    okxSimulated: true, binanceProxy: '',
    okxEnableTrade: false, binanceEnableTrade: true
  }
  const localApi = {
    running: false, enabled: false, writeEnabled: false, tools: [], domains: [
      { key: 'quote', name: '行情', desc: '报价', enabled: true, enabledToolCount: 1, toolCount: 1 }
    ], disabledDomains: [], token: '', baseUrl: '', mcpUrl: ''
  }
  const specs = [
    { symbol: 'BTCUSDT', baseAsset: 'BTC', displayName: 'BTCUSDT', status: 'TRADING', pricePrecision: 1, quantityPrecision: 3, stepSize: 0.001, minQty: 0.001, maxQty: 1000, tickSize: 0.1, minNotional: 5, maxLeverage: 125, isTradFi: false },
    { symbol: 'ETHUSDT', baseAsset: 'ETH', displayName: 'ETHUSDT', status: 'TRADING', pricePrecision: 2, quantityPrecision: 3, stepSize: 0.001, minQty: 0.001, maxQty: 10000, tickSize: 0.01, minNotional: 5, maxLeverage: 100, isTradFi: false }
  ]
  const tickers = [
    { symbol: 'BTCUSDT', lastPrice: '97250.5', openPrice: '96000', priceChangePercent: '1.30', highPrice: '98000', lowPrice: '95500', volume: '12000', quoteVolume: '1167000000' },
    { symbol: 'ETHUSDT', lastPrice: '3450.25', openPrice: '3400', priceChangePercent: '1.48', highPrice: '3500', lowPrice: '3380', volume: '80000', quoteVolume: '276000000' }
  ]
  function candles(symbol, bar, limit) {
    const n = Math.max(30, Math.min(Number(limit) || 200, 200))
    const step = bar === '1H' ? 3600000 : bar === '1D' ? 86400000 : 900000
    const base = symbol === 'ETHUSDT' ? 3400 : 96000
    const now = Date.now()
    const list = []
    let close = base
    for (let i = n - 1; i >= 0; i--) {
      const open = close
      close = +(open + Math.sin(i / 6) * (base * 0.004) + ((i % 5) - 2) * (base * 0.0008)).toFixed(2)
      const high = Math.max(open, close) + base * 0.0015
      const low = Math.min(open, close) - base * 0.0012
      list.push({
        ts: now - i * step,
        open: open,
        high: +high.toFixed(2),
        low: +low.toFixed(2),
        close: close,
        vol: 120 + i,
        volCcy: (120 + i) * close,
        confirm: true
      })
    }
    return list
  }
  const handlers = {
    GetConfig: function () { return Promise.resolve(config) },
    GetVersionInfo: function () { return Promise.resolve({ customBuild: false, version: 'dev', officialStatement: '' }) },
    GetEffectiveSponsorVip: function () { return Promise.resolve({ vipLevel: 0 }) },
    GetMachineId: function () { return Promise.resolve('dev') },
    UpdateConfig: function () { return Promise.resolve('保存成功！') },
    CheckSponsorCode: function () { return Promise.resolve({ code: 1, msg: 'ok' }) },
    ExportConfig: function () { return Promise.resolve('导出成功') },
    GetPromptTemplates: function () { return Promise.resolve([]) },
    PromptPlazaRequest: function () { return Promise.resolve({ code: 0, data: {} }) },
    GetLocalAPIStatus: function () { return Promise.resolve(localApi) },
    GetFeishuBotStatus: function () { return Promise.resolve('stopped') },
    GetGroupList: function () { return Promise.resolve([]) },
    IsTradingTime: function () { return Promise.resolve(false) },
    IsHKTradingTime: function () { return Promise.resolve(false) },
    IsUSTradingTime: function () { return Promise.resolve(false) },
    AnalyzeSentiment: function () { return Promise.resolve('') },
    GetExchangeAnnouncements: function () { return Promise.resolve([]) },
    GetBinanceTradingOverviewEnv: function () { return Promise.resolve({ symbols: specs, tickers: tickers }) },
    GetBinanceCandleListEnv: function (_sim, symbol, bar, limit) { return Promise.resolve(candles(symbol, bar, limit)) },
    GetBinanceWalletEnv: function () {
      return Promise.resolve({
        totalEq: 10000,
        details: [{ asset: 'USDT', balance: 10000, marginBalance: 10000, availableBalance: 9800, crossUnPnl: 0 }]
      })
    },
    GetBinanceAccountConfigVMEnv: function () { return Promise.resolve({ dualSidePosition: false }) },
    GetBinancePositionListEnv: function () { return Promise.resolve([]) },
    GetBinanceOpenOrdersEnv: function () { return Promise.resolve([]) },
    GetBinanceHistoryOrdersEnv: function () { return Promise.resolve([]) },
    GetBinanceFillsHistoryEnv: function () { return Promise.resolve([]) },
    GetBinanceLeverageMapEnv: function () { return Promise.resolve({ BTCUSDT: 20, ETHUSDT: 20 }) }
  }
  const service = new Proxy({}, {
    get: function (_, name) {
      if (handlers[name]) return handlers[name]
      return function () { return Promise.resolve({}) }
    }
  })
  window.go = { main: new Proxy({}, { get: function () { return service } }) }
})()
