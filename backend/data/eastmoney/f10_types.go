// f10_types.go — 东财 F10 接口响应结构，仅供本子包（backend/data/eastmoney）使用；
// HotMoney 游资席位类型因被 Wails 前端引用（wailsjs/go/models.ts 的 namespace data）仍留在 data 包。

package eastmoney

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
