package tdx

import (
	"fmt"
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

// GetMACSymbolBelongBoard 通过 MAC 行情接口获取股票所属板块信息
func (t *TdxKLineApi) GetMACSymbolBelongBoard(stockCode string) *[]stockdata.MACBelongBoardItem {
	result := &[]stockdata.MACBelongBoardItem{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}

	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	items, err := t.macClient.MACSymbolBelongBoard(code, market)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACSymbolBelongBoard error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		items, err = t.macClient.MACSymbolBelongBoard(code, market)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACSymbolBelongBoard retry error: %v", err)
			return result
		}
	}

	converted := make([]stockdata.MACBelongBoardItem, 0, len(items))
	for _, item := range items {
		converted = append(converted, stockdata.MACBelongBoardItem{
			BoardType:      item.BoardType,
			BoardCode:      item.BoardCode,
			BoardName:      item.BoardName,
			Price:          item.Price,
			PreClose:       item.PreClose,
			LimitUpCount:   item.LimitUpCount,
			LimitDownCount: item.LimitDownCount,
		})
	}
	return &converted
}

// GetMACCapitalFlow 通过通达信MAC接口获取个股资金流向数据，
// 包括今日主力/散户流入流出及净流入、5日主力买卖净额与超大/大/中/小单净流入。
// 主要支持 A 股；港美股 MAC 主客户端不一定支持，失败时返回 nil。
func (t *TdxKLineApi) GetMACCapitalFlow(stockCode string) *stockdata.MACCapitalFlowData {
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return nil
	}

	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	reply, err := t.macClient.MACCapitalFlow(market, code)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACCapitalFlow error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return nil
		}
		t.macMu.Lock()
		reply, err = t.macClient.MACCapitalFlow(market, code)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACCapitalFlow retry error: %v", err)
			return nil
		}
	}

	if reply == nil {
		return nil
	}
	return &stockdata.MACCapitalFlowData{
		StockCode:        stockCode,
		TodayMainIn:      reply.TodayMainIn,
		TodayMainOut:     reply.TodayMainOut,
		TodayMainNetIn:   reply.TodayMainNetIn,
		TodayRetailIn:    reply.TodayRetailIn,
		TodayRetailOut:   reply.TodayRetailOut,
		TodayRetailNetIn: reply.TodayRetailNetIn,
		FiveDayMainBuy:   reply.FiveDayMainBuy,
		FiveDayMainSell:  reply.FiveDayMainSell,
		FiveDayMainNetIn: reply.FiveDayMainNetIn,
		FiveDaySuperNet:  reply.FiveDaySuperNet,
		FiveDayLargeNet:  reply.FiveDayLargeNet,
		FiveDayMediumNet: reply.FiveDayMediumNet,
		FiveDaySmallNet:  reply.FiveDaySmallNet,
	}
}

// GetAllStockList 通过通达信标准行情接口拉取沪深京全市场股票代码+名称列表。
// 即时性高（新股上市当天即可见），不会被封 IP。仅覆盖 A 股，不含港美股。
// 返回结果按市场顺序：深圳 -> 上海 -> 北京，已用 types.IsStock 过滤掉指数/债券等非股票标的，场内 ETF 由 IsOnExchangeFund 放行。
func (t *TdxKLineApi) GetAllStockList() *[]stockdata.TdxStockBasic {
	result := &[]stockdata.TdxStockBasic{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}

	// 沪深京三个市场，顺序与 gotdx examples/stock_all 一致
	markets := []types.Market{types.MarketSZ, types.MarketSH, types.MarketBJ}
	for _, market := range markets {
		if err := t.fetchStockListByMarket(market, result); err != nil {
			logger.SugaredLogger.Warnf("TdxKLine GetAllStockList market %s error: %v, retry once...", market.String(), err)
			// 单市场失败不影响其它市场，重连后重试一次
			if reconnectErr := t.reconnect(); reconnectErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
				continue
			}
			if retryErr := t.fetchStockListByMarket(market, result); retryErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine GetAllStockList market %s retry error: %v", market.String(), retryErr)
			}
		}
	}
	return result
}

// fetchStockListByMarket 拉取单个市场的全部证券列表，过滤出股票与场内 ETF 后追加到 result
func (t *TdxKLineApi) fetchStockListByMarket(market types.Market, result *[]stockdata.TdxStockBasic) error {
	t.mu.Lock()
	items, err := t.client.StockAll(market.Uint8())
	t.mu.Unlock()
	if err != nil {
		return err
	}

	marketStr := market.String()
	for _, item := range items {
		// 用 types.IsStock 过滤指数/债券等非股票标的；场内 ETF 另由 IsOnExchangeFund 放行（要求 代码.SH/SZ/BJ 格式）
		symbol := fmt.Sprintf("%s.%s", item.Code, marketStr)
		if !types.IsStock(symbol) && !stockcode.IsOnExchangeFund(item.Code) {
			continue
		}
		*result = append(*result, stockdata.TdxStockBasic{
			StockCode:    strings.ToLower(marketStr) + item.Code,
			Code:         item.Code,
			Name:         item.Name,
			Market:       marketStr,
			PreClose:     item.PreClose,
			DecimalPoint: item.DecimalPoint,
			VolUnit:      item.VolUnit,
		})
	}
	return nil
}

// SyncStockBasicToDB 将通达信拉取的沪深京全市场股票列表同步（upsert）到 StockBasic 表。
// 以 Symbol（纯代码）为去重键：已存在则更新名称/市场，不存在则新增。
// 即时性高，适合作为 A 股基础信息的主数据源，定期调用以同步新上市/改名/退市。
func (t *TdxKLineApi) SyncStockBasicToDB() (added, updated int, err error) {
	list := t.GetAllStockList()
	if list == nil || len(*list) == 0 {
		return 0, 0, fmt.Errorf("通达信未返回股票列表数据")
	}

	for _, item := range *list {
		tsCode := fmt.Sprintf("%s.%s", item.Code, item.Market) // 如 600519.SH
		stockInfo := &stockdata.StockBasic{
			Symbol: item.Code,
			TsCode: tsCode,
			Name:   item.Name,
			Market: item.Market,
		}
		// 以 Symbol 查询是否已存在
		exist := &stockdata.StockBasic{}
		db.Dao.Model(&stockdata.StockBasic{}).Where("symbol = ?", stockInfo.Symbol).First(exist)
		if exist.ID == 0 {
			if e := db.Dao.Model(&stockdata.StockBasic{}).Create(stockInfo); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncStockBasicToDB create %s error: %v", tsCode, e.Error)
				continue
			}
			added++
		} else {
			// 已存在则更新名称与市场（不覆盖 Tushare/东财已补充的行业/地区等字段）
			if e := db.Dao.Model(&stockdata.StockBasic{}).Where("symbol = ?", stockInfo.Symbol).Updates(map[string]any{
				"ts_code": tsCode,
				"name":    item.Name,
				"market":  item.Market,
			}); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncStockBasicToDB update %s error: %v", tsCode, e.Error)
				continue
			}
			updated++
		}
	}

	logger.SugaredLogger.Infof("SyncStockBasicToDB 完成：新增 %d 条，更新 %d 条", added, updated)
	return added, updated, nil
}

// 扩展行情分类常量（由探测测试实测得到）
const (
	exCategoryHKMain = 31 // 香港主板
	exCategoryHKGem  = 48 // 香港创业板
	exCategoryUS     = 74 // 美国股票
)

// TdxExStockBasic 扩展行情返回的股票基础信息（港股/美股）
type TdxExStockBasic struct {
	Code     string // 代码：港股为 5 位数字（00001），美股为字母代码（AAPL）
	Name     string // 名称
	Category uint8  // 扩展行情分类
	Market   string // 市场标识：HK / US
}

// GetHKUSStockList 通过通达信扩展行情接口拉取港股+美股代码+名称列表。
// 即时性高（新股上市当天即可见），不会被封 IP。覆盖港股主板/创业板、美股。
func (t *TdxKLineApi) GetHKUSStockList() (*[]TdxExStockBasic, *[]TdxExStockBasic, error) {
	hkList := &[]TdxExStockBasic{}
	usList := &[]TdxExStockBasic{}
	if err := t.ensureMACExClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACExClient error: %v", err)
		return hkList, usList, err
	}

	total, err := t.fetchExCountWithRetry()
	if err != nil {
		return hkList, usList, err
	}

	pageSize := uint16(1000)
	for start := uint32(0); start < total; start += uint32(pageSize) {
		remain := total - start
		size := pageSize
		if remain < uint32(pageSize) {
			size = uint16(remain)
		}
		items, err := t.fetchExListWithRetry(start, size)
		if err != nil {
			logger.SugaredLogger.Warnf("GetHKUSStockList ExList start=%d error: %v", start, err)
			continue
		}
		for _, item := range items {
			switch item.Category {
			case exCategoryHKMain, exCategoryHKGem:
				*hkList = append(*hkList, TdxExStockBasic{
					Code:     item.Code,
					Name:     item.Name,
					Category: item.Category,
					Market:   "HK",
				})
			case exCategoryUS:
				*usList = append(*usList, TdxExStockBasic{
					Code:     item.Code,
					Name:     item.Name,
					Category: item.Category,
					Market:   "US",
				})
			}
		}
		if len(items) == 0 {
			break
		}
	}
	return hkList, usList, nil
}

func (t *TdxKLineApi) fetchExCountWithRetry() (uint32, error) {
	t.macExMu.Lock()
	total, err := t.macExClient.ExCount()
	t.macExMu.Unlock()
	if err != nil {
		logger.SugaredLogger.Warnf("ExCount error: %v, retry...", err)
		if e := t.reconnectMACEx(); e != nil {
			return 0, e
		}
		t.macExMu.Lock()
		total, err = t.macExClient.ExCount()
		t.macExMu.Unlock()
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

func (t *TdxKLineApi) fetchExListWithRetry(start uint32, count uint16) ([]proto.ExListItem, error) {
	t.macExMu.Lock()
	items, err := t.macExClient.ExList(start, count)
	t.macExMu.Unlock()
	if err != nil {
		logger.SugaredLogger.Warnf("ExList start=%d error: %v, retry...", start, err)
		if e := t.reconnectMACEx(); e != nil {
			return nil, e
		}
		t.macExMu.Lock()
		items, err = t.macExClient.ExList(start, count)
		t.macExMu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

// SyncHKUSStockBasicToDB 将通达信扩展行情拉取的港股/美股列表同步（upsert）到对应表。
// 港股写入 stock_base_info_hk（Code 格式 00001.HK），美股写入 stock_base_info_us。
// 以 Code 为去重键：已存在则更新名称，不存在则新增。
func (t *TdxKLineApi) SyncHKUSStockBasicToDB() (hkAdded, hkUpdated, usAdded, usUpdated int, err error) {
	hkList, usList, err := t.GetHKUSStockList()
	if err != nil {
		return 0, 0, 0, 0, err
	}

	// 港股：Code 补 .HK 与 DCToTsCode 风格一致
	for _, item := range *hkList {
		code := fmt.Sprintf("%05s.HK", item.Code) // 如 00001.HK
		stockInfo := &models.StockInfoHK{
			Code: code,
			Name: item.Name,
		}
		exist := &models.StockInfoHK{}
		db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", code).First(exist)
		if exist.ID == 0 {
			if e := db.Dao.Model(&models.StockInfoHK{}).Create(stockInfo); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB create HK %s error: %v", code, e.Error)
				continue
			}
			hkAdded++
		} else {
			if e := db.Dao.Model(&models.StockInfoHK{}).Where("code = ?", code).Updates(map[string]any{
				"name": item.Name,
			}); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB update HK %s error: %v", code, e.Error)
				continue
			}
			hkUpdated++
		}
	}

	// 美股：Code 直接使用字母代码
	for _, item := range *usList {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		stockInfo := &models.StockInfoUS{
			Code: code,
			Name: item.Name,
		}
		exist := &models.StockInfoUS{}
		db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", code).First(exist)
		if exist.ID == 0 {
			if e := db.Dao.Model(&models.StockInfoUS{}).Create(stockInfo); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB create US %s error: %v", code, e.Error)
				continue
			}
			usAdded++
		} else {
			if e := db.Dao.Model(&models.StockInfoUS{}).Where("code = ?", code).Updates(map[string]any{
				"name": item.Name,
			}); e.Error != nil {
				logger.SugaredLogger.Warnf("SyncHKUSStockBasicToDB update US %s error: %v", code, e.Error)
				continue
			}
			usUpdated++
		}
	}

	logger.SugaredLogger.Infof("SyncHKUSStockBasicToDB 完成：港股新增 %d 更新 %d，美股新增 %d 更新 %d",
		hkAdded, hkUpdated, usAdded, usUpdated)
	return hkAdded, hkUpdated, usAdded, usUpdated, nil
}

// === 分时成交数据（gotdx 集成） ===
// A股走标准协议 StockTransaction / GetMinuteTimeData（gotdx.New 主客户端）
// 港美股走 MAC 协议 MACTransactions / MACTickCharts（gotdx.NewMAC 主客户端）
