package code

import "strings"

// 股票/基金/合约代码的识别与归一化。纯字符串判断，不依赖数据库与网络，
// 供 data 包内各业务域以及后续拆出的子包（kline、news、stock 等）直接引用。

// IsAStockCode 判断股票代码是否为A股（沪深京市场）
func IsAStockCode(code string) bool {
	return strings.HasSuffix(code, ".SZ") || strings.HasSuffix(code, ".SH") || strings.HasSuffix(code, ".BJ")
}

// IsHKStockCode 判断股票代码是否为港股
func IsHKStockCode(code string) bool {
	upper := strings.ToUpper(code)
	return strings.HasSuffix(upper, ".HK") || strings.HasPrefix(upper, "HK")
}

// IsHKCodeForRoute 财务工具路由用的港股代码识别，比 IsHKStockCode 更宽松。
// 除 .HK 后缀/HK 前缀外，还识别纯 5 位数字代码（A 股均为 6 位代码，5 位纯数字几乎必为港股）。
// 仅用于工具调用路由判断，不改变 K 线/竞价/资金流向等模块的 IsHKStockCode 行为。
func IsHKCodeForRoute(code string) bool {
	if IsHKStockCode(code) {
		return true
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return false
	}
	// 纯数字且长度 ≤ 5 视为港股（A 股均为 6 位代码）
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return len(code) <= 5
}

// IsUSStockCode 判断股票代码是否为美股
func IsUSStockCode(code string) bool {
	upper := strings.ToUpper(code)
	return strings.HasSuffix(upper, ".US") || strings.HasPrefix(upper, "US") || strings.HasPrefix(upper, "GB_")
}

// IsCSIIndexCode 判断代码是否为中证指数（.CSI 后缀，如 930599.CSI 中证高端装备制造）。
// 此类指数无沪/深市镜像代码，走通达信扩展行情 ExKLine2 + category=62（ExCategoryCSIIndex），
// 东方财富作为降级源（secid 前缀 90.）。新浪/腾讯/通达信标准协议均不支持。
func IsCSIIndexCode(code string) bool {
	return strings.HasSuffix(strings.ToUpper(code), ".CSI")
}

// IsGlobalIndexCode 判断代码是否为海外指数（100.XXX 前缀，如 100.DJIA 道琼斯/100.SPX 标普500/100.NDX 纳斯达克/100.HSI 恒生）。
// 东方财富 secid 前缀 100 = 海外指数，代码为字母（DJIA/SPX/NDX/HSI），convertStockCode 原样返回即为有效 secid。
// MAC 主客户端不识别此类代码（tdxMarketFromStockCode 会落入 default 返回 MarketSH，
// MACSymbolBars 把 "100.DJIA" 当沪市代码查询返回错误非空数据），故海外指数不走 MAC，直接走东方财富。
// 新浪/腾讯/通达信标准协议均不支持海外指数。
func IsGlobalIndexCode(code string) bool {
	upper := strings.ToUpper(strings.TrimSpace(code))
	if !strings.HasPrefix(upper, "100.") {
		return false
	}
	suffix := upper[len("100."):]
	// 海外指数代码为字母（如 DJIA/SPX/NDX/HSI），排除纯数字后缀
	if suffix == "" {
		return false
	}
	for _, c := range suffix {
		if c >= '0' && c <= '9' {
			return false
		}
	}
	return true
}

// NormalizeStockCode 把股票代码归一化为前缀格式（小写），用于写入 followed_stock / group_stock_info 表前统一格式。
// 支持的输入格式：
//   - 后缀格式："600938.SH" → "sh600938"
//   - 纯数字格式："600938" → "sh600938"
//   - 已是前缀格式："sh600938" → "sh600938"（原样返回，转小写）
//   - 美股 us 前缀："usAAPL" → "gb_aapl"
//   - 美股 gb_ 前缀："gb_AAPL" → "gb_aapl"
//   - 港股 hk 前缀："hk00700" → "hk00700"（原样返回，转小写）
//
// 设计目标：避免同一只股票以不同格式（前缀/后缀）写入数据库，导致 Where("stock_code = ?") 匹配失败。
func NormalizeStockCode(stockCode string) string {
	if stockCode == "" {
		return ""
	}
	stockCode = strings.TrimSpace(stockCode)
	// 美股：usXXX / USXXX → gb_XXX（与 Follow 函数原有逻辑保持一致）
	if strings.HasPrefix(stockCode, "us") && !strings.Contains(stockCode, "_") {
		stockCode = "gb_" + stockCode[2:]
	} else if strings.HasPrefix(stockCode, "US") {
		stockCode = "gb_" + stockCode[2:]
	}
	// 后缀格式（含 .）：分割为 [code, exchange]，重组为前缀格式
	if strings.Contains(stockCode, ".") {
		sp := strings.Split(stockCode, ".")
		if len(sp) == 2 {
			stockCode = sp[1] + sp[0]
		}
	} else if len(stockCode) > 0 {
		// 纯数字代码（无前缀）：按首位数字判断交易所，加前缀
		switch stockCode[0:1] {
		case "6":
			stockCode = "sh" + stockCode
		case "0", "3":
			stockCode = "sz" + stockCode
		case "8", "9":
			stockCode = "bj" + stockCode
		}
	}
	return strings.ToLower(stockCode)
}

// IsBinanceFuturesCode 判断代码是否为币安永续合约（bn: 前缀，大小写不敏感）。
// 与现有 sh/sz/bj、hk、gb_、.US、.CSI、100.XXX 前缀均不冲突。
func IsBinanceFuturesCode(code string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(code)), "BN:")
}

// IsBitgetFuturesCode 判断代码是否为 Bitget 美股永续合约（bt: 前缀，大小写不敏感）。
// 与 sh/sz/bj、hk、gb_、.US、.CSI、100.XXX 及币安 bn: 前缀均不冲突。
func IsBitgetFuturesCode(code string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(code)), "BT:")
}

func IsOnExchangeFund(code string) bool {
	if len(code) < 2 {
		return false
	}
	prefix := code[:2]
	switch prefix {
	case "15", "16", "50", "51", "52", "53", "56", "58":
		return true
	default:
		return false
	}
}
