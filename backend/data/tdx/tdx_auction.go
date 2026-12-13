package tdx

import (
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"
	"strings"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func (t *TdxKLineApi) GetCallAuction(stockCode string, start uint32, count uint32) *[]stockdata.TdxCallAuctionData {
	result := &[]stockdata.TdxCallAuctionData{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	if count <= 0 {
		count = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.mu.Lock()
	list, err := t.client.StockAuction(market, code, start, count)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockAuction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		list, err = t.client.StockAuction(market, code, start, count)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockAuction retry error: %v", err)
			return result
		}
	}

	converted := convertAuctionData(list)
	return &converted
}

func convertAuctionData(list []proto.AuctionData) []stockdata.TdxCallAuctionData {
	result := make([]stockdata.TdxCallAuctionData, 0, len(list))
	for _, item := range list {
		flagStr := "买盘"
		if item.Flag < 0 {
			flagStr = "卖盘"
		}
		result = append(result, stockdata.TdxCallAuctionData{
			Time:      item.Time,
			Price:     fmt.Sprintf("%.2f", item.Price),
			Matched:   fmt.Sprintf("%d", item.Matched),
			Unmatched: fmt.Sprintf("%d", item.Unmatched),
			Flag:      flagStr,
		})
	}
	return result
}

func (t *TdxKLineApi) GetCallAuctionLatest(stockCode string) *stockdata.TdxCallAuctionData {
	data := t.GetCallAuction(stockCode, 0, 500)
	if data == nil || len(*data) == 0 {
		return nil
	}
	last := &(*data)[len(*data)-1]
	return last
}

// convertMACAuctionData 将 gotdx 的 MAC 竞价数据（港美股，proto.MACAuctionItem）转换为统一的 TdxCallAuctionData。
// 与 A股的 proto.AuctionData 差异：Unmatched 为 int32（带符号），用 %d 即可正确格式化。
func convertMACAuctionData(list []proto.MACAuctionItem) []stockdata.TdxCallAuctionData {
	result := make([]stockdata.TdxCallAuctionData, 0, len(list))
	for _, item := range list {
		flagStr := "买盘"
		if item.Flag < 0 {
			flagStr = "卖盘"
		}
		result = append(result, stockdata.TdxCallAuctionData{
			Time:      item.Time,
			Price:     fmt.Sprintf("%.2f", item.Price),
			Matched:   fmt.Sprintf("%d", item.Matched),
			Unmatched: fmt.Sprintf("%d", item.Unmatched),
			Flag:      flagStr,
		})
	}
	return result
}

// GetMACCallAuction 通过 MAC 主客户端（gotdx.NewMAC，端口7709）获取港美股集合竞价明细。
// MACAuction 走 MAC 主行情协议（0x123D），用 market+code 寻址，必须用 macClient，不能用 macExClient。
func (t *TdxKLineApi) GetMACCallAuction(stockCode string, start uint32, count uint32) *[]stockdata.TdxCallAuctionData {
	result := &[]stockdata.TdxCallAuctionData{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}
	if count <= 0 {
		count = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	t.macMu.Lock()
	list, err := t.macClient.MACAuction(market, code, start, count)
	t.macMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACAuction error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		list, err = t.macClient.MACAuction(market, code, start, count)
		t.macMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACAuction retry error: %v", err)
			return result
		}
	}

	converted := convertMACAuctionData(list)
	return &converted
}

// GetCallAuctionAuto 统一集合竞价调度入口：港股/美股走 MAC 主客户端的 MACAuction，A股走主行情客户端的 StockAuction。
func (t *TdxKLineApi) GetCallAuctionAuto(stockCode string, start uint32, count uint32) *[]stockdata.TdxCallAuctionData {
	market, _ := tdxMarketFromStockCode(stockCode)
	// 港股(MarketHK)/美股(MarketUSA) 走 MAC 主客户端的 MACAuction
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		return t.GetMACCallAuction(stockCode, start, count)
	}
	// A股(SH/SZ/BJ) 走主行情客户端的 StockAuction
	return t.GetCallAuction(stockCode, start, count)
}

// tdxAdjustFromFlag 将前端传入的复权标识字符串映射为 gotdx 的复权常量。
// adjustFlag 取值："qfq"→前复权(AdjustQFQ)、"hfq"→后复权(AdjustHFQ)、"none"/"0"→不复权(AdjustNone)。
// 当 adjustFlag 为空或无法识别时，返回 legacyDefault，保持各调用方原有硬编码默认行为。
func tdxAdjustFromFlag(adjustFlag string, legacyDefault uint16) uint16 {
	switch strings.ToLower(strings.TrimSpace(adjustFlag)) {
	case "qfq":
		return types.AdjustQFQ
	case "hfq":
		return types.AdjustHFQ
	case "none", "0":
		return types.AdjustNone
	default:
		return legacyDefault
	}
}
