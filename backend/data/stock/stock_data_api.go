package stock

// @Author spark
// @Date 2024/12/10 9:21
// @Desc
//-----------------------------------------------------------------------------------
import (
	stockdata "go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	"time"

	"github.com/go-resty/resty/v2"
)

const sinaStockUrl = "http://hq.sinajs.cn/rn=%d&list=%s"

const txStockUrl = "http://qt.gtimg.cn/?_=%d&q=%s"

// Tushare 接口地址（原定义在 data 包，经导出函数读取；现仅本包使用，故直接定义在此）
const tushareApiUrl = "http://api.tushare.pro"

// bitgetCST Bitget 时间戳以 UTC 为界，展示时统一转 UTC+8，与 A 股/港股用户习惯一致。
var bitgetCST = time.FixedZone("CST", 8*60*60)

type StockDataApi struct {
	client *resty.Client
	config *stockdata.SettingConfig
}

func NewStockDataApi() *StockDataApi {
	return &StockDataApi{
		client: httpclient.SharedHTTPClient,
		config: stockdata.GetSettingConfig(),
	}
}

// GetIndexBasic 获取指数信息
