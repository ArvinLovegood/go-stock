// echarts 按需注册：仅打包项目实际用到的图表与组件，替代全量 'echarts' 引入
// （全量包 charts chunk ~1.1MB，按需后约减半）。各业务组件统一
// `import * as echarts from '.../echartsSetup'`，API 与全量包一致（init/dispose/graphic 均由 core 导出）。
import * as echarts from 'echarts/core'
import {LineChart, BarChart, CandlestickChart, PieChart, ScatterChart} from 'echarts/charts'
import {
  TitleComponent,
  TooltipComponent,
  GridComponent,
  LegendComponent,
  DataZoomComponent,
  MarkLineComponent,
  MarkPointComponent,
  MarkAreaComponent,
  VisualMapComponent,
} from 'echarts/components'
import {CanvasRenderer} from 'echarts/renderers'

echarts.use([
  LineChart,
  BarChart,
  CandlestickChart,
  PieChart,
  ScatterChart,
  TitleComponent,
  TooltipComponent,
  GridComponent,
  LegendComponent,
  DataZoomComponent,
  MarkLineComponent,
  MarkPointComponent,
  MarkAreaComponent,
  VisualMapComponent,
  CanvasRenderer,
])

export * from 'echarts/core'
