package data

// 东方财富域经由 Wails 绑定暴露给前端、或被 data 留存代码签名引用的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；东财数据抓取逻辑已拆至 backend/data/eastmoney，通过 data.HotMoneySeatFile 等引用。
// 以下定义原样迁自 lhb_seat_api.go / f10_data_api.go。

// ---------- 游资席位名录（lhb_seat_api.go） ----------

// HotMoneySeatBranch 游资单个席位；primary=true 为该游资的核心席位
type HotMoneySeatBranch struct {
	Branch  string `json:"branch"`
	Primary bool   `json:"primary"`
}

// HotMoneySeat 游资条目：花名 + 画像（梯队/风格/风险） + 名下席位列表
type HotMoneySeat struct {
	Name     string               `json:"name"`
	RealName string               `json:"real_name"`
	Aliases  []string             `json:"aliases"`
	Tier     string               `json:"tier"`
	Style    string               `json:"style"`
	Risk     string               `json:"risk_level"`
	Seats    []HotMoneySeatBranch `json:"seats"`
}

// QuantSeat 量化/机构通道席位
type QuantSeat struct {
	Branch string `json:"branch"`
	Type   string `json:"type"`
}

// RetailClusterSeats 散户集中营席位（拉萨天团）
// 注意：Wails bindings 生成 TS 时对匿名嵌套 struct 会产出非法类型（[]data. 空名），
// 此处全部使用具名结构体
type RetailClusterSeats struct {
	Name  string   `json:"name"`
	Note  string   `json:"note"`
	Seats []string `json:"seats"`
}

// QuantChannelSeats 量化/机构通道席位
type QuantChannelSeats struct {
	Name  string      `json:"name"`
	Note  string      `json:"note"`
	Seats []QuantSeat `json:"seats"`
}

// HotMoneySpecialSeats 特殊席位：散户集中营（拉萨天团）与量化通道
type HotMoneySpecialSeats struct {
	RetailCluster RetailClusterSeats `json:"retail_cluster"`
	QuantSeats    QuantChannelSeats  `json:"quant_seats"`
}

// HotMoneySeatFileMeta 名录元信息
type HotMoneySeatFileMeta struct {
	Title   string `json:"title"`
	Version string `json:"version"`
}

// HotMoneySeatFile 游资名录外置文件（可编辑/可远程更新），结构见 data/hot_money_seats.json。
// remoteUrl 为本项目扩展字段：配置后启动时异步拉取远程名录刷新本地。
type HotMoneySeatFile struct {
	Meta         HotMoneySeatFileMeta `json:"meta"`
	RemoteURL    string               `json:"remoteUrl"`
	HotMoneyList []HotMoneySeat       `json:"hot_money_list"`
	SpecialSeats HotMoneySpecialSeats `json:"special_seats"`
}

// ---------- 东财 F10 响应结构（f10_data_api.go） ----------
// StockDataApi 上的 F10 方法必须留在 data（Go 不允许在子包为 data 类型定义方法），
// 其签名引用以下类型，故类型随方法留在 data；方法体见 backend/data/eastmoney.F10Api。

type F10GenericResp struct {
	Version string     `json:"version"`
	Result  *F10Result `json:"result"`
	Success bool       `json:"success"`
	Message string     `json:"message"`
	Code    int        `json:"code"`
}

type F10Result struct {
	Count int              `json:"count"`
	Data  []map[string]any `json:"data"`
}

// HKF10MainIndicatorResp 东方财富港股F10主要指标接口响应。
// 数据结构为二维数组（rows × cols），每行第一项为日期/分组名，其余为指标值。
// 接口示例：http://emweb.securities.eastmoney.com/PC_HKF10/NewFinancialAnalysis/GetZYZB?code=00700
// 返回 data 含两个键：zyzb_an（年度，仅年报）和 zyzb_abgq（报告期，全部季度）。
// 每个二维数组首行为列头（含 "每股指标"/"成长能力指标"/"盈利能力指标"/"盈利质量指标"/"财务风险指标" 等分组列），
// 数据行的对应列重复出现同一日期，渲染时需折叠为单一日期列。
type HKF10MainIndicatorResp struct {
	Status int               `json:"status"`
	Msg    string            `json:"msg"`
	Data   *HKF10MainIndData `json:"data"`
}

type HKF10MainIndData struct {
	Abgq [][]string `json:"zyzb_abgq"` // 报告期（全部季度，最新在前）
	An   [][]string `json:"zyzb_an"`   // 年度（仅年报，最新在前）
}
