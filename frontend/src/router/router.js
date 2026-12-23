import {createRouter, createWebHashHistory} from 'vue-router'

// 注意：stock / market / fund / research 四个页面必须静态导入。
// App.vue 的菜单点击通过 EventsEmit(changeTab / changeMarketTab / changeFundTab /
// changeResearchTab) 通知目标页切换内部页签；若这些页面改为异步组件，点击菜单时
// 组件尚未挂载、EventsOn 监听未注册，事件会丢失，表现为“菜单点击无响应”。
// 其余页面没有承接菜单事件，保持按需加载以减小首屏包体。
import homeView from "../components/Home.vue";
import stockView from "../components/stock.vue";
import marketView from "../components/market.vue";
import fundView from '../components/fund.vue';
import research from "../components/researchIndex.vue";
import settingsView from "../components/settings.vue";

const aboutView = () => import("../components/about.vue");
const agentChat = () => import("../components/agent-chat.vue");
const cronTaskManager = () => import("../components/cron-task-manager.vue");
const mcpServerManager = () => import("../components/mcp-server-manager.vue");
const klineAnalysis = () => import("../components/kline-analysis.vue");
const allContracts = () => import("../components/AllContracts.vue");
const aiConfigManager = () => import("../components/ai-config-manager.vue");
const userProfile = () => import("../components/user-profile.vue");
const dailyReview = () => import("../components/DailyReview.vue");
const morningStrategy = () => import("../components/MorningStrategy.vue");
const promptBacktest = () => import("../components/PromptBacktest.vue");
const recommendBacktestStats = () => import("../components/RecommendBacktestStats.vue");
const orderFlowDaily = () => import("../components/OrderFlowDailyPanel.vue");

const routes = [
    { path: '/', redirect: '/home'},
    { path: '/home', component: homeView,name: 'home'},
    { path: '/stock', component: stockView,name: 'stock'},
    { path: '/fund', component: fundView,name: 'fund' },
    { path: '/settings', component: settingsView,name: 'settings' },
    { path: '/about', component: aboutView,name: 'about' },
    { path: '/market', component: marketView,name: 'market' },
    { path: '/agent', component: agentChat,name: 'agent' },
    { path: '/research', component: research,name: 'research' },
    { path: '/cron-tasks', component: cronTaskManager,name: 'cronTasks' },
    { path: '/mcp-servers', component: mcpServerManager,name: 'mcpServers' },
    { path: '/kline-analysis', component: klineAnalysis,name: 'klineAnalysis' },
    { path: '/contracts', component: allContracts,name: 'contracts' },
    { path: '/ai-configs', component: aiConfigManager,name: 'aiConfigs' },
    { path: '/user-profile', component: userProfile,name: 'userProfile' },
    { path: '/daily-review', component: dailyReview,name: 'dailyReview' },
    { path: '/morning-strategy', component: morningStrategy,name: 'morningStrategy' },
    { path: '/prompt-backtest', component: promptBacktest,name: 'promptBacktest' },
    { path: '/recommend-backtest-stats', component: recommendBacktestStats,name: 'recommendBacktestStats' },
    { path: '/orderflow-daily', component: orderFlowDaily,name: 'orderFlowDaily' },

]

const router = createRouter({
    //history: createWebHistory(),
    history: createWebHashHistory(),
    routes,
})

export default router
