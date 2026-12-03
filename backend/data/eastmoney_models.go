package data

// 东方财富域经由 Wails 绑定暴露给前端的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；东财数据抓取逻辑已拆至 backend/data/eastmoney，通过 data.HotMoneySeatFile 等引用。
// 本文件现仅剩 HotMoney 游资席位类型；东财 F10 接口响应结构（F10GenericResp、HKF10MainIndicatorResp 等）
// 已下沉至 backend/data/eastmoney/f10_types.go，仅供该子包使用。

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
