package tdx

// tdx_unusual_stats.go — 通达信主力异动事件统计分析。
//
// 数据来自 tdx_unusual_events 表（盘中「通达信异动通知」轮询落库）。
// 统计口径：
//   - 利好异动：名称含 托盘/买入/拉升/反弹/涨停/买盘/回升/高开/向上缺口/新高 等关键词；
//   - 利空异动：名称含 压盘/卖出/下跌/跳水/跌停/卖盘/回落/低开/向下缺口/新低 等关键词；
//   - 其余为中性异动。
//
// 该服务同时供两处复用：App 绑定（实时看板页面轮询）与 AI 工具（agent 多维度分析）。

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// tdxUnusualTypeTrend 异动类型的精确多空映射（1=利好 -1=利空 0=中性）。
//
// 为什么需要精确表：早期只有子串关键词匹配，实测全库 18.2 万条 / 32 个类型，
// 有 55% 的记录判错或漏判，三处典型问题——
//  1. 方向判反：「打开涨停」含「涨停」被优先命中判成利好，实为封板被砸开，应利空；
//     「封涨大减」无关键词命中判成中性，实为封单锐减，应利空。
//  2. 漏判：「盘中强势」23,927 次（value 均值 +6.23%）、「撑杆跳高」(+2.17%)、
//     「区间放量涨」(+1.51%)、「单笔冲涨」(+2.47%) 全部被算中性，多空占比因此严重失真。
//  3. 子串误伤：「区间放量涨」的「放量涨」不含关键词「上涨」，所以匹配不到。
//
// 因此改为「先精确匹配，未命中再退回关键词兜底」，既修正已知类型，
// 又保证库中出现新类型时不会直接掉进中性。
var tdxUnusualTypeTrend = map[string]int{
	// —— 利好 ——
	"主力买入":  1,
	"大单托盘":  1,
	"急速拉升":  1,
	"加速拉升":  1,
	"尾盘拉升":  1,
	"低位反弹":  1,
	"封涨停板":  1,
	"逼近涨停":  1,
	"打开跌停":  1, // 跌停被打开，抛压释放
	"盘中强势":  1,
	"撑杆跳高":  1,
	"区间放量涨": 1,
	"单笔冲涨":  1,
	"封跌大减":  1, // 跌停封单锐减，抛压减弱（与「封涨大减」方向相反）

	// —— 利空 ——
	"主力卖出":  -1,
	"大单压盘":  -1,
	"急速下跌":  -1,
	"加速下跌":  -1,
	"高位回落":  -1,
	"封跌停板":  -1,
	"逼近跌停":  -1,
	"平台跳水":  -1,
	"盘中弱势":  -1,
	"区间放量跌": -1,
	"单笔冲跌":  -1,
	"尾盘打压":  -1,
	"打开涨停":  -1, // 封板被打开，买盘衰竭（子串匹配会误判成利好）
	"封涨大减":  -1, // 封单锐减，封板将失守

	// —— 明确中性（无方向）——
	"区间放量平": 0, // 只有量能异动，无方向
	"尾盘对倒":  0, // 主力自买自卖，方向不明
	"大单锁盘":  0, // 锁仓，无短期方向
	"竞价试买":  0, // 仅集合竞价试单，最终方向取决于开盘后走势
}

// 关键词兜底表：仅在精确表未命中时使用，用于兼容库中出现的新类型。
// 顺序有意义——长词在前、先利好后利空，命中即返回。
var tdxUnusualBullKeywords = []string{
	"托盘", "买入", "买盘", "拉升", "火箭", "反弹", "封涨停", "涨停", "打开跌停",
	"回升", "高开", "向上缺口", "新高", "上涨", "抢筹", "净流入",
	"强势", "跳高", "放量涨", "冲涨",
}

var tdxUnusualBearKeywords = []string{
	"压盘", "卖出", "卖盘", "下跌", "跳水", "封跌停", "跌停", "打开涨停",
	"回落", "低开", "向下缺口", "新低", "砸盘", "净流出", "撤单",
	"弱势", "打压", "放量跌", "冲跌", "大减",
}

// 反转语义短语：这类词描述的是「原方向被打断」，字面里的方向词会误导子串匹配。
// 例如「涨停开板」「打开涨停」字面都含「涨停」，但语义是涨停被打开 → 利空。
// 必须在普通关键词之前判定，否则一定会判反。
//
// 注意：「开板」单独出现时有歧义（可能是涨停开板=利空，也可能是跌停开板=利好），
// 所以这里只放带方向限定的完整短语，不放裸「开板」。
var tdxUnusualReversalBear = []string{ // 含涨/多字面但实为利空
	"打开涨停", "涨停开板", "涨停板开板", "炸板", "封涨大减", "涨停回落",
}
var tdxUnusualReversalBull = []string{ // 含跌/空字面但实为利好
	"打开跌停", "跌停开板", "跌停板开板", "跌停打开", "封跌大减", "跌停反弹",
}

// tdxTdxShanghaiTimezone 上海时区（东八区），与主程序口径一致。
// TdxShanghaiTimezone 上海时区（东八区），与主程序口径一致；供 agent 工具包复用。
var TdxShanghaiTimezone = time.FixedZone("CST", 8*60*60)

// TdxUnusualTrend 判断异动倾向：1=利好，-1=利空，0=中性。
//
// 判定顺序（重要，别调换）：
//  1. 精确类型表优先——已知类型直接给出结论，避免「打开涨停」被「涨停」误判成利好这类问题。
//  2. 反转语义短语次之——「涨停开板」「打开跌停」这类字面与语义相反的新类型，
//     必须在普通关键词之前判定，否则一定会判反。
//  3. 普通关键词子串匹配兜底，兼容库中其它新增/未知类型。
//  4. 都不命中才判中性。
func TdxUnusualTrend(typeName string) int {
	name := strings.TrimSpace(typeName)
	if name == "" {
		return 0
	}
	// 1. 精确匹配
	if t, ok := tdxUnusualTypeTrend[name]; ok {
		return t
	}
	// 2. 反转语义优先（字面方向与实际方向相反）
	for _, kw := range tdxUnusualReversalBear {
		if strings.Contains(name, kw) {
			return -1
		}
	}
	for _, kw := range tdxUnusualReversalBull {
		if strings.Contains(name, kw) {
			return 1
		}
	}
	// 3. 普通关键词兜底（长词优先，避免「涨停」抢先命中「封涨停板」这类情况）
	if kw, ok := matchLongestKeyword(name, tdxUnusualBullKeywords); ok {
		_ = kw
		return 1
	}
	if kw, ok := matchLongestKeyword(name, tdxUnusualBearKeywords); ok {
		_ = kw
		return -1
	}
	return 0
}

// matchLongestKeyword 返回命中的最长关键词，尽量让专指词优先于泛词。
func matchLongestKeyword(name string, keywords []string) (string, bool) {
	best := ""
	for _, kw := range keywords {
		if len(kw) > len(best) && strings.Contains(name, kw) {
			best = kw
		}
	}
	return best, best != ""
}

// tdxStockSector 股票所属行业与概念（来自 all_stock_info 全市场快照）。
type tdxStockSector struct {
	Industry string
	Concepts []string
}

// tdxSectorCacheTTL 行业/概念缓存有效期。all_stock_info 为低频更新的全市场快照，
// 10 分钟足够新；异动看板 60 秒轮询 + 明细分页查询全部走内存，不再每次打库。
const tdxSectorCacheTTL = 10 * time.Minute

var (
	tdxSectorMu       sync.RWMutex
	tdxSectorMap      map[string]tdxStockSector // 6 位裸代码 → 行业/概念
	tdxSectorLoadedAt time.Time                 // 上次全表载入时间（零值表示未加载过）
)

// loadTdxSectorMap 整表载入 all_stock_info 的代码→行业/概念映射（约 5 千行，足够轻量）。
func loadTdxSectorMap() (map[string]tdxStockSector, error) {
	var rows []struct {
		SecurityCode string
		Industry     string
		Concept      string
	}
	// SECURITYCODE 字段经 gorm NamingStrategy 生成的列名为 sec_uri_tycode
	err := db.Dao.Model(&models.AllStockInfo{}).
		Select("sec_uri_tycode as security_code, industry, concept").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	m := make(map[string]tdxStockSector, len(rows))
	for _, r := range rows {
		s := tdxStockSector{Industry: strings.TrimSpace(r.Industry)}
		if raw := strings.TrimSpace(r.Concept); raw != "" {
			var names []string
			if err := json.Unmarshal([]byte(raw), &names); err != nil {
				// 兼容分号分隔的历史格式
				for _, c := range strings.Split(raw, ";") {
					if c = strings.TrimSpace(c); c != "" {
						names = append(names, c)
					}
				}
			}
			s.Concepts = names
		}
		m[r.SecurityCode] = s
	}
	return m, nil
}

// queryTdxStockSectors 批量获取股票行业/概念（带进程内全表缓存）。
// 缓存过期后由第一个调用方同步刷新；刷新失败时降级用旧缓存（避免快照表
// 偶发不可用时页面行业/概念全空），并在下次过期时重试。
func queryTdxStockSectors(codes []string) map[string]tdxStockSector {
	sectors := map[string]tdxStockSector{}
	if len(codes) == 0 {
		return sectors
	}
	tdxSectorMu.Lock()
	if tdxSectorMap == nil || time.Since(tdxSectorLoadedAt) > tdxSectorCacheTTL {
		if m, err := loadTdxSectorMap(); err == nil {
			tdxSectorMap = m
			tdxSectorLoadedAt = time.Now()
		} else {
			logger.SugaredLogger.Warnf("刷新股票行业概念缓存失败（降级用旧缓存）: %v", err)
			if tdxSectorMap != nil {
				// 顺延过期时间，避免缓存不可用期间每次调用都打库重试
				tdxSectorLoadedAt = time.Now()
			}
		}
	}
	for _, c := range codes {
		if s, ok := tdxSectorMap[c]; ok {
			sectors[c] = s
		}
	}
	tdxSectorMu.Unlock()
	return sectors
}

// sectorText 概念列表的展示文本（最多 n 个，顿号连接）。
func sectorText(concepts []string, n int) string {
	if len(concepts) > n {
		concepts = concepts[:n]
	}
	return strings.Join(concepts, "、")
}

// GetTdxUnusualDashboard 汇总近 N 日（含今日）异动统计。
func GetTdxUnusualDashboard(days, hotTopN int) *stockdata.TdxUnusualDashboard {
	if days <= 0 {
		days = 5
	}
	if hotTopN <= 0 {
		hotTopN = 30
	}
	today := time.Now().In(TdxShanghaiTimezone).Format("2006-01-02")
	startDay := time.Now().In(TdxShanghaiTimezone).AddDate(0, 0, -(days - 1)).Format("2006-01-02")

	d := &stockdata.TdxUnusualDashboard{UpdatedAt: time.Now().In(TdxShanghaiTimezone).Format("2006-01-02 15:04:05")}

	// —— 今日汇总 ——
	type todayAgg struct {
		Total   int64
		Bull    int64
		Bear    int64
		Neutral int64
		Stocks  int64
	}
	var t todayAgg
	// 异动类型关键词组合多变，SQL 侧难穷举利好/利空，按类型分桶取回后在 Go 侧归类
	var todayTypes []map[string]any
	rows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("type_name, count(*) as cnt, count(distinct stock_code) as stocks").
		Where("change_date = ?", today).
		Group("type_name").Rows()
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var typeName string
			var cnt, stocks int64
			_ = rows.Scan(&typeName, &cnt, &stocks)
			t.Total += cnt
			t.Stocks += stocks
			switch TdxUnusualTrend(typeName) {
			case 1:
				t.Bull += cnt
			case -1:
				t.Bear += cnt
			default:
				t.Neutral += cnt
			}
			todayTypes = append(todayTypes, map[string]any{
				"typeName": typeName,
				"count":    cnt,
				"stocks":   stocks,
				"trend":    TdxUnusualTrend(typeName),
			})
		}
	}
	sort.Slice(todayTypes, func(i, j int) bool {
		a, _ := todayTypes[i]["count"].(int64)
		b, _ := todayTypes[j]["count"].(int64)
		return a > b
	})
	// 饼图容器只有 280px 高，31 个类型全部画出来标签必然互相压住并盖到图例上。
	// 截到 Top10，其余合并成「其他」，保证总量仍可对上、图示可读。
	if len(todayTypes) > 10 {
		var rest int64
		var restStocks int64
		for _, it := range todayTypes[10:] {
			if v, ok := it["count"].(int64); ok {
				rest += v
			}
			if v, ok := it["stocks"].(int64); ok {
				restStocks += v
			}
		}
		merged := make([]map[string]any, 0, 11)
		merged = append(merged, todayTypes[:10]...)
		merged = append(merged, map[string]any{
			"typeName": "其他",
			"count":    rest,
			"stocks":   restStocks,
			"trend":    0,
		})
		todayTypes = merged
	}
	d.TopTypesToday = todayTypes
	d.Today = map[string]any{
		"date":         today,
		"total":        t.Total,
		"bull":         t.Bull,
		"bear":         t.Bear,
		"neutral":      t.Neutral,
		"activeStocks": t.Stocks,
	}

	// —— 近 N 日逐日趋势 ——
	dayRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("change_date, type_name, count(*) as cnt").
		Where("change_date >= ?", startDay).
		Group("change_date, type_name").Rows()
	if err == nil {
		defer dayRows.Close()
		type dayAgg struct {
			total, bull, bear int64
		}
		byDay := map[string]*dayAgg{}
		order := []string{}
		for dayRows.Next() {
			var day, typeName string
			var cnt int64
			_ = dayRows.Scan(&day, &typeName, &cnt)
			agg, ok := byDay[day]
			if !ok {
				agg = &dayAgg{}
				byDay[day] = agg
				order = append(order, day)
			}
			agg.total += cnt
			switch TdxUnusualTrend(typeName) {
			case 1:
				agg.bull += cnt
			case -1:
				agg.bear += cnt
			}
		}
		sort.Strings(order)
		for _, day := range order {
			agg := byDay[day]
			d.Trend = append(d.Trend, map[string]any{
				"date": day, "total": agg.total, "bull": agg.bull, "bear": agg.bear,
			})
		}
	}

	// —— 近 N 日活跃股 Top N（异动次数排行 + 连续异动天数 + 主要异动类型）——
	hotRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("stock_code, max(stock_name) as stock_name, count(*) as cnt, "+
			"min(change_date) as first_date, max(change_date || ' ' || change_time) as last_seen").
		Where("change_date >= ?", startDay).
		Group("stock_code").Order("cnt desc").Limit(hotTopN).Rows()
	if err == nil {
		defer hotRows.Close()
		type hotAgg struct {
			code, name string
			cnt        int64
			firstDate  string
			lastSeen   string
			days       map[string]bool
			types      map[string]int64
		}
		hots := []*hotAgg{}
		hotMap := map[string]*hotAgg{}
		for hotRows.Next() {
			var code, name, firstDate, lastSeen string
			var cnt int64
			_ = hotRows.Scan(&code, &name, &cnt, &firstDate, &lastSeen)
			h := &hotAgg{code: code, name: name, cnt: cnt, firstDate: firstDate, lastSeen: lastSeen,
				days: map[string]bool{}, types: map[string]int64{}}
			hots = append(hots, h)
			hotMap[code] = h
		}
		// 每只活跃股的异动日期集合与类型分布
		if len(hotMap) > 0 {
			codes := make([]string, 0, len(hotMap))
			for c := range hotMap {
				codes = append(codes, c)
			}
			detailRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
				Select("stock_code, change_date, type_name").
				Where("stock_code in ?", codes).
				Where("change_date >= ?", startDay).
				Rows()
			if err == nil {
				defer detailRows.Close()
				for detailRows.Next() {
					var code, day, typeName string
					_ = detailRows.Scan(&code, &day, &typeName)
					if h := hotMap[code]; h != nil {
						h.days[day] = true
						h.types[typeName]++
					}
				}
			}
		}
		// 行业/概念（all_stock_info 快照批量关联）
		hotCodes := make([]string, 0, len(hots))
		for _, h := range hots {
			hotCodes = append(hotCodes, h.code)
		}
		hotSectors := queryTdxStockSectors(hotCodes)
		for _, h := range hots {
			sec := hotSectors[h.code]
			mainTypes := topKeys(h.types, 3)
			d.HotStocks = append(d.HotStocks, map[string]any{
				"stockCode": h.code,
				"stockName": h.name,
				"count":     h.cnt,
				"days":      len(h.days),
				"streak":    streakDays(h.days, today),
				"firstDate": h.firstDate,
				"lastSeen":  h.lastSeen,
				"mainTypes": strings.Join(mainTypes, "、"),
				"trend":     tdxUnusualTypesTrend(h.types),
				"industry":  sec.Industry,
				"concept":   sectorText(sec.Concepts, 3),
			})
		}
	}

	// —— 近 N 日异动类型分布 Top N ——
	// 同样受 280px 容器限制，取 Top10 + 其他；LIMIT 11 是为了判断是否还有第 11 项。
	typeRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("type_name, count(*) as cnt, count(distinct stock_code) as stocks").
		Where("change_date >= ?", startDay).
		Group("type_name").Order("cnt desc").Limit(11).Rows()
	if err == nil {
		defer typeRows.Close()
		for typeRows.Next() {
			var typeName string
			var cnt, stocks int64
			_ = typeRows.Scan(&typeName, &cnt, &stocks)
			d.TopTypes = append(d.TopTypes, map[string]any{
				"typeName": typeName,
				"count":    cnt,
				"stocks":   stocks,
				"trend":    TdxUnusualTrend(typeName),
			})
		}
		if len(d.TopTypes) > 10 {
			var rest, restStocks int64
			for _, it := range d.TopTypes[10:] {
				if v, ok := it["count"].(int64); ok {
					rest += v
				}
				if v, ok := it["stocks"].(int64); ok {
					restStocks += v
				}
			}
			merged := make([]map[string]any, 0, 11)
			merged = append(merged, d.TopTypes[:10]...)
			merged = append(merged, map[string]any{
				"typeName": "其他",
				"count":    rest,
				"stocks":   restStocks,
				"trend":    0,
			})
			d.TopTypes = merged
		}
	}

	// —— 今日分时热度（30 分钟桶）——
	heatRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("change_time, count(*) as cnt").
		Where("change_date = ?", today).
		Group("change_time").Rows()
	if err == nil {
		defer heatRows.Close()
		bucket := map[string]int64{}
		var maxBucket int64
		for heatRows.Next() {
			var tm string
			var cnt int64
			_ = heatRows.Scan(&tm, &cnt)
			if len(tm) >= 2 {
				hour := tm[:2]
				minute := "00"
				if len(tm) >= 5 {
					m := tm[3:5]
					if m < "30" {
						minute = "00"
					} else {
						minute = "30"
					}
				}
				key := hour + ":" + minute
				bucket[key] += cnt
				if bucket[key] > maxBucket {
					maxBucket = bucket[key]
				}
			}
		}
		for _, slot := range tradingSlots() {
			if cnt, ok := bucket[slot]; ok {
				d.TimeHeat = append(d.TimeHeat, map[string]any{"slot": slot, "count": cnt})
			} else {
				d.TimeHeat = append(d.TimeHeat, map[string]any{"slot": slot, "count": 0})
			}
		}
	}

	// —— 今日首次异动的股票（此前任何交易日均无异动记录，潜在新题材/新资金关注）——
	// “历史未出现”必须下推到 SQL 过滤：首次异动股当日异动次数普遍偏低（均值约 2 次），
	// 若先按今日次数取 Top N 再过滤（旧实现），它们会整体落在 Top 200 之外，结果恒为空。
	type todayStockAgg struct {
		StockCode string
		StockName string
		Count     int64
		FirstSeen string
		Types     string
	}
	var todayStocks []todayStockAgg
	seenSub := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("stock_code").
		Where("change_date < ?", today)
	db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("stock_code, max(stock_name) as stock_name, count(*) as count, "+
			"min(change_date || ' ' || change_time) as first_seen, group_concat(distinct type_name) as types").
		Where("change_date = ?", today).
		Where("stock_code NOT IN (?)", seenSub).
		Group("stock_code").Order("count desc").Limit(30).Scan(&todayStocks)
	// 行业/概念（all_stock_info 快照批量关联）
	newCodes := make([]string, 0, len(todayStocks))
	for _, s := range todayStocks {
		newCodes = append(newCodes, s.StockCode)
	}
	newSectors := queryTdxStockSectors(newCodes)
	for _, s := range todayStocks {
		sec := newSectors[s.StockCode]
		d.NewActive = append(d.NewActive, map[string]any{
			"stockCode": s.StockCode,
			"stockName": s.StockName,
			"count":     s.Count,
			"firstSeen": s.FirstSeen,
			"types":     s.Types,
			"industry":  sec.Industry,
			"concept":   sectorText(sec.Concepts, 3),
		})
	}

	// —— 板块/概念异动统计（近 N 日，行业与概念分列，含今日对比）——
	// 以「股票×日期×类型」粒度聚合异动次数，再按 all_stock_info 快照的行业/概念归集，
	// 同一板块的今日次数与近 N 日总次数可在同表中直接对比。
	type secEventRow struct {
		StockCode  string
		ChangeDate string
		TypeName   string
		Cnt        int64
	}
	var secEvents []secEventRow
	err = db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("stock_code, change_date, type_name, count(*) as cnt").
		Where("change_date >= ?", startDay).
		Group("stock_code, change_date, type_name").
		Scan(&secEvents).Error
	if err == nil && len(secEvents) > 0 {
		type sectorAgg struct {
			kind   string
			name   string
			total  int64
			todayC int64
			stocks map[string]bool
			types  map[string]int64
		}
		aggs := map[string]*sectorAgg{}
		addAgg := func(kind, name, code, day, typeName string, cnt int64) {
			if name == "" {
				return
			}
			key := kind + ":" + name
			a := aggs[key]
			if a == nil {
				a = &sectorAgg{kind: kind, name: name, stocks: map[string]bool{}, types: map[string]int64{}}
				aggs[key] = a
			}
			a.total += cnt
			if day == today {
				a.todayC += cnt
			}
			a.stocks[code] = true
			a.types[typeName] += cnt
		}
		codes := make([]string, 0, len(secEvents))
		seenCode := map[string]bool{}
		for _, r := range secEvents {
			if !seenCode[r.StockCode] {
				seenCode[r.StockCode] = true
				codes = append(codes, r.StockCode)
			}
		}
		sectorMap := queryTdxStockSectors(codes)
		for _, r := range secEvents {
			sec := sectorMap[r.StockCode]
			if sec.Industry == "" && len(sec.Concepts) == 0 {
				continue
			}
			addAgg("行业", sec.Industry, r.StockCode, r.ChangeDate, r.TypeName, r.Cnt)
			for _, c := range sec.Concepts {
				addAgg("概念", c, r.StockCode, r.ChangeDate, r.TypeName, r.Cnt)
			}
		}
		list := make([]*sectorAgg, 0, len(aggs))
		for _, a := range aggs {
			list = append(list, a)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].total > list[j].total })
		if len(list) > 40 {
			list = list[:40]
		}
		for _, a := range list {
			d.TopSectors = append(d.TopSectors, map[string]any{
				"name":   a.name,
				"kind":   a.kind,
				"today":  a.todayC,
				"count":  a.total,
				"stocks": len(a.stocks),
				"trend":  tdxUnusualTypesTrend(a.types),
			})
		}
	}

	// —— 近 N 日市场分布（含今日对比）——
	mktRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Select("market, count(*) as cnt, "+
			"sum(case when change_date = ? then 1 else 0 end) as today_cnt, "+
			"count(distinct stock_code) as stocks", today).
		Where("change_date >= ?", startDay).
		Group("market").Rows()
	if err == nil {
		defer mktRows.Close()
		for mktRows.Next() {
			var market int64
			var cnt, todayCnt, stocks int64
			_ = mktRows.Scan(&market, &cnt, &todayCnt, &stocks)
			name := "深市"
			switch market {
			case 1:
				name = "沪市"
			case 2:
				name = "北证"
			}
			d.MarketDist = append(d.MarketDist, map[string]any{
				"market": name, "count": cnt, "today": todayCnt, "stocks": stocks,
			})
		}
	}

	return d
}

// QueryTdxUnusualHotStocks 活跃股排行（近 N 日异动次数 Top N，含连续异动天数）。
func QueryTdxUnusualHotStocks(days, topN int) []map[string]any {
	d := GetTdxUnusualDashboard(days, topN)
	return d.HotStocks
}

// QueryTdxUnusualEventPage 异动明细多条件服务端分页查询
// （代码/名称模糊匹配，typeNames 多选类型精确匹配，市场过滤，日期时间范围 YYYY-MM-DD[ HH:mm:ss]），时间倒序。
func QueryTdxUnusualEventPage(page, pageSize int, stockCode, stockName string, typeNames []string, market, startDate, endDate string) *stockdata.TdxUnusualEventPage {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	// 市场过滤参数先归一为 int（-1=全部），DuckDB 与 SQLite 分支共用
	marketInt := -1
	switch strings.ToLower(strings.TrimSpace(market)) {
	case "sh", "沪市":
		marketInt = 1
	case "sz", "深市":
		marketInt = 0
	case "bj", "北证", "北交所":
		marketInt = 2
	}

	result := &stockdata.TdxUnusualEventPage{Page: page, PageSize: pageSize}

	// DuckDB 就绪后走长期保留库：SQLite 侧保留期清理后仍可回查任意历史
	if db.TdxUnusualDuckReady() {
		list, total, err := db.QueryTdxUnusualEventsPageDuck(page, pageSize, stockCode, stockName, typeNames, marketInt, startDate, endDate)
		if err != nil {
			logger.SugaredLogger.Warnf("通达信异动明细查询失败: %v", err)
			return result
		}
		result.Total = total
		result.TotalPages = int(result.Total) / pageSize
		if int(result.Total)%pageSize > 0 {
			result.TotalPages++
		}
		for _, r := range list {
			result.List = append(result.List, models.TdxUnusualEvent{
				ChangeDate: r.ChangeDate,
				ChangeTime: r.ChangeTime,
				Market:     r.Market,
				StockCode:  r.StockCode,
				StockName:  r.StockName,
				TypeName:   r.TypeName,
				Value:      r.Value,
			})
		}
		codes := make([]string, 0, len(result.List))
		seen := map[string]bool{}
		for _, e := range result.List {
			if !seen[e.StockCode] {
				seen[e.StockCode] = true
				codes = append(codes, e.StockCode)
			}
		}
		sectorMap := queryTdxStockSectors(codes)
		for i := range result.List {
			sec := sectorMap[result.List[i].StockCode]
			result.List[i].Industry = sec.Industry
			result.List[i].Concept = sectorText(sec.Concepts, 3)
		}
		return result
	}

	q := db.Dao.Model(&models.TdxUnusualEvent{})
	if code := strings.TrimSpace(stockCode); code != "" {
		q = q.Where("stock_code LIKE ?", "%"+code+"%")
	}
	if name := strings.TrimSpace(stockName); name != "" {
		q = q.Where("stock_name LIKE ?", "%"+name+"%")
	}
	types := make([]string, 0, len(typeNames))
	for _, tn := range typeNames {
		if t := strings.TrimSpace(tn); t != "" {
			types = append(types, t)
		}
	}
	if len(types) == 1 {
		q = q.Where("type_name = ?", types[0])
	} else if len(types) > 1 {
		q = q.Where("type_name IN ?", types)
	}
	if marketInt >= 0 {
		q = q.Where("market = ?", marketInt)
	}
	// 日期+时间范围（change_date/change_time 分字段存储，做组合比较）
	if sd := strings.TrimSpace(startDate); sd != "" {
		date, tm := splitDateTime(sd, "00:00:00")
		q = q.Where("(change_date > ? OR (change_date = ? AND change_time >= ?))", date, date, tm)
	}
	if ed := strings.TrimSpace(endDate); ed != "" {
		date, tm := splitDateTime(ed, "23:59:59")
		q = q.Where("(change_date < ? OR (change_date = ? AND change_time <= ?))", date, date, tm)
	}

	result = &stockdata.TdxUnusualEventPage{Page: page, PageSize: pageSize}
	if err := q.Count(&result.Total).Error; err != nil {
		logger.SugaredLogger.Warnf("通达信异动明细查询失败: %v", err)
		return result
	}
	result.TotalPages = int(result.Total) / pageSize
	if int(result.Total)%pageSize > 0 {
		result.TotalPages++
	}
	if err := q.Order("change_date desc, change_time desc").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&result.List).Error; err != nil {
		logger.SugaredLogger.Warnf("通达信异动明细查询失败: %v", err)
		return result
	}
	// 行业/概念（all_stock_info 快照批量关联，不落库字段）
	codes := make([]string, 0, len(result.List))
	seen := map[string]bool{}
	for _, e := range result.List {
		if !seen[e.StockCode] {
			seen[e.StockCode] = true
			codes = append(codes, e.StockCode)
		}
	}
	sectorMap := queryTdxStockSectors(codes)
	for i := range result.List {
		sec := sectorMap[result.List[i].StockCode]
		result.List[i].Industry = sec.Industry
		result.List[i].Concept = sectorText(sec.Concepts, 3)
	}
	return result
}

// splitDateTime 拆分 "YYYY-MM-DD HH:mm:ss"（兼容仅有日期），时间缺省用 fallback。
func splitDateTime(s, fallback string) (string, string) {
	s = strings.TrimSpace(s)
	date, tm := s, fallback
	if i := strings.IndexAny(s, " T"); i > 0 {
		date = s[:i]
		if t := strings.TrimSpace(s[i+1:]); t != "" {
			tm = t
		}
	}
	return date, tm
}

// QueryTdxUnusualTypeOptions 异动类型下拉选项（全部去重类型名）。
func QueryTdxUnusualTypeOptions() []string {
	var names []string
	if err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Distinct().Order("type_name").
		Pluck("type_name", &names).Error; err != nil {
		logger.SugaredLogger.Warnf("通达信异动类型选项查询失败: %v", err)
		return []string{}
	}
	return names
}

// QueryTdxUnusualTypeLeaders 异动类型 → 领涨/领跌股票：每种类型下异动次数最多的股票。
func QueryTdxUnusualTypeLeaders(days, topN int) []map[string]any {
	if days <= 0 {
		days = 5
	}
	startDay := time.Now().In(TdxShanghaiTimezone).AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	// 先取近 N 日 Top 类型
	var types []string
	typeRows, err := db.Dao.Model(&models.TdxUnusualEvent{}).
		Distinct("type_name").
		Where("change_date >= ?", startDay).
		Order("type_name").Rows()
	if err != nil {
		return nil
	}
	defer typeRows.Close()
	for typeRows.Next() {
		var name string
		_ = typeRows.Scan(&name)
		types = append(types, name)
	}
	result := make([]map[string]any, 0, len(types))
	for _, tn := range types {
		var cnt int64
		db.Dao.Model(&models.TdxUnusualEvent{}).
			Where("type_name = ? and change_date >= ?", tn, startDay).Count(&cnt)
		var leaders []struct {
			StockCode string
			StockName string
			Cnt       int64
		}
		db.Dao.Model(&models.TdxUnusualEvent{}).
			Select("stock_code, max(stock_name) as stock_name, count(*) as cnt").
			Where("type_name = ? and change_date >= ?", tn, startDay).
			Group("stock_code").Order("cnt desc").Limit(5).Scan(&leaders)
		names := make([]string, 0, len(leaders))
		for _, l := range leaders {
			names = append(names, fmt.Sprintf("%s(%s) %d次", l.StockName, l.StockCode, l.Cnt))
		}
		result = append(result, map[string]any{
			"typeName": tn,
			"count":    cnt,
			"trend":    TdxUnusualTrend(tn),
			"leaders":  strings.Join(names, "、"),
		})
	}
	// 按次数降序
	for i := 0; i < len(result); i++ {
		for j := i + 1; j < len(result); j++ {
			if result[j]["count"].(int64) > result[i]["count"].(int64) {
				result[i], result[j] = result[j], result[i]
			}
		}
	}
	if topN > 0 && len(result) > topN {
		result = result[:topN]
	}
	return result
}

// streakDays 连续异动天数：从 today 往前数，日期集合连续覆盖则累加。
func streakDays(days map[string]bool, today string) int {
	streak := 0
	cur, _ := time.ParseInLocation("2006-01-02", today, TdxShanghaiTimezone)
	for i := 0; i < 60; i++ {
		key := cur.Format("2006-01-02")
		if days[key] {
			streak++
		} else if i > 0 {
			break
		}
		cur = cur.AddDate(0, 0, -1)
	}
	return streak
}

// topKeys 取出现次数最多的前 n 个 key。
func topKeys(m map[string]int64, n int) []string {
	type kv struct {
		k string
		v int64
	}
	list := make([]kv, 0, len(m))
	for k, v := range m {
		list = append(list, kv{k, v})
	}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].v > list[i].v {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
	if len(list) > n {
		list = list[:n]
	}
	keys := make([]string, 0, len(list))
	for _, item := range list {
		keys = append(keys, item.k)
	}
	return keys
}

// tdxUnusualTypesTrend 一组异动类型的整体倾向：1=偏利好，-1=偏利空，0=中性。
func tdxUnusualTypesTrend(types map[string]int64) int {
	score := int64(0)
	for name, cnt := range types {
		score += int64(TdxUnusualTrend(name)) * cnt
	}
	if score > 0 {
		return 1
	}
	if score < 0 {
		return -1
	}
	return 0
}

// tradingSlots A股交易时段按 30 分钟划分的槽位。
func tradingSlots() []string {
	slots := []string{}
	for _, hour := range []string{"09", "10", "11", "13", "14", "15"} {
		for _, minute := range []string{"00", "30"} {
			slot := hour + ":" + minute
			if hour == "09" && minute == "00" {
				continue // 09:30 前无盘中异动
			}
			if hour == "11" && minute == "30" {
				continue // 午休
			}
			if hour == "13" && minute == "00" {
				continue // 午休
			}
			if hour == "15" && minute == "30" {
				continue
			}
			slots = append(slots, slot)
		}
	}
	return slots
}

// GetTdxUnusualStockProfile 汇总单只股票近 N 日（含今日）的异动分布与多空趋势。
//
// 与看板 GetTdxUnusualDashboard 复用同一套 TdxUnusualTrend 判定，保证个股与全局口径一致。
// 直接按 change_date 过滤后在内存聚合：单只股票近 30 日通常几百到几千条，一次取回比
// 多次分组查询更简单，也避免了「分页上限 200 条」导致统计不完整的问题。
func GetTdxUnusualStockProfile(stockCode string, days int) *stockdata.TdxUnusualStockProfile {
	code := strings.TrimSpace(stockCode)
	// 统一成 6 位裸代码：库里 tdx_unusual_events.stock_code 存的就是裸码，
	// 而 ConvertTushareCodeToStockCode 对裸码原样返回、对带 sh/sz 前缀的反而不动，
	// 所以必须先剥掉市场前后缀，否则查不到任何数据。
	if v := stockcode.NormalizeStockCode(code); v != "" {
		// NormalizeStockCode 会补成 sh603986 形式，取末尾 6 位数字
		if n := len(v); n > 6 {
			code = v[n-6:]
		} else {
			code = v
		}
	}
	if code == "" {
		return nil
	}
	if days <= 0 {
		days = 5
	}
	if days > 120 {
		days = 120
	}

	now := time.Now().In(TdxShanghaiTimezone)
	endDate := now.Format("2006-01-02")
	// N 日窗口含今日：从「今日 -(N-1)」起算
	startDate := now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")

	// 只取聚合需要的列：ID/CreatedAt/Value/Industry/Concept 这里都用不到。
	// 实测 Find(&rows) 全字段扫描 275~367 行要 25~31ms，其中真正 SQL 只占 2ms，
	// 其余是 GORM 反射填充结构体的开销；裁剪列后明显下降。
	// DuckDB 就绪后走长期保留库：SQLite 侧保留期清理后画像窗口（最长 120 日）仍完整。
	type unusualRow struct {
		ChangeDate string
		ChangeTime string
		StockName  string
		TypeName   string
	}
	var rows []unusualRow
	if db.TdxUnusualDuckReady() {
		duckRows, err := db.GetTdxUnusualProfileRows(code, startDate, endDate)
		if err != nil {
			logger.SugaredLogger.Warnf("个股异动画像查询失败(%s): %v", code, err)
			return nil
		}
		for _, r := range duckRows {
			rows = append(rows, unusualRow{
				ChangeDate: r.ChangeDate,
				ChangeTime: r.ChangeTime,
				StockName:  r.StockName,
				TypeName:   r.TypeName,
			})
		}
	} else {
		if err := db.Dao.Model(&models.TdxUnusualEvent{}).
			Select("change_date, change_time, stock_name, type_name").
			Where("stock_code = ?", code).
			Where("change_date >= ? AND change_date <= ?", startDate, endDate).
			Find(&rows).Error; err != nil {
			logger.SugaredLogger.Warnf("个股异动画像查询失败(%s): %v", code, err)
			return nil
		}
	}

	profile := &stockdata.TdxUnusualStockProfile{
		StockCode: code,
		Days:      days,
		StartDate: startDate,
		EndDate:   endDate,
	}

	// 股票名取窗口内最近一条（采集时可能为空，逐步回填）
	typeAgg := map[string]int{}
	dayAgg := map[string]*stockdata.TdxUnusualStockDay{}
	dayBull := map[string]int{}
	dayBear := map[string]int{}
	activeDaySet := map[string]bool{}

	for i := range rows {
		e := &rows[i]
		if profile.StockName == "" && strings.TrimSpace(e.StockName) != "" {
			profile.StockName = e.StockName
		}
		trend := TdxUnusualTrend(e.TypeName)
		profile.Total++
		switch trend {
		case 1:
			profile.Bull++
			dayBull[e.ChangeDate]++
		case -1:
			profile.Bear++
			dayBear[e.ChangeDate]++
		default:
			profile.Neutral++
		}
		typeAgg[e.TypeName]++

		d, ok := dayAgg[e.ChangeDate]
		if !ok {
			d = &stockdata.TdxUnusualStockDay{Date: e.ChangeDate}
			dayAgg[e.ChangeDate] = d
		}
		d.Total++
		switch trend {
		case 1:
			d.Bull++
		case -1:
			d.Bear++
		default:
			d.Neutral++
		}
		activeDaySet[e.ChangeDate] = true
	}

	if profile.Total == 0 {
		// 窗口内无异动：返回带股票代码的空画像，前端据此提示「近 N 日无异动」
		profile.Direction = "无异动"
		profile.Types = []stockdata.TdxUnusualStockType{}
		profile.Trend = []stockdata.TdxUnusualStockDay{}
		return profile
	}

	// 股票名与行业/概念：取窗口内最新一条记录的名称
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ChangeDate != rows[j].ChangeDate {
			return rows[i].ChangeDate > rows[j].ChangeDate
		}
		return rows[i].ChangeTime > rows[j].ChangeTime
	})
	for i := range rows {
		if n := strings.TrimSpace(rows[i].StockName); n != "" {
			profile.StockName = n
			break
		}
	}
	// 行业/概念走 queryTdxStockSectors：它内部加锁并带 TTL 缓存。
	// 早期版本这里直接读 tdxSectorMap，缓存未命中时又调 loadTdxSectorMap 兜底，
	// 等于每次点击都可能做一次 5500 行全表扫描 + JSON 解析（实测 +15ms），
	// 且无锁读 map 与后台刷新并发时有 data race 风险。
	if sec, ok := queryTdxStockSectors([]string{code})[code]; ok {
		profile.Industry = sec.Industry
		profile.Concept = sectorText(sec.Concepts, 3)
	}

	// 类型分布：次数降序，次数相同按类型名
	types := make([]stockdata.TdxUnusualStockType, 0, len(typeAgg))
	for name, cnt := range typeAgg {
		types = append(types, stockdata.TdxUnusualStockType{
			TypeName: name, Count: cnt, Trend: TdxUnusualTrend(name),
		})
	}
	sort.Slice(types, func(i, j int) bool {
		if types[i].Count != types[j].Count {
			return types[i].Count > types[j].Count
		}
		return types[i].TypeName < types[j].TypeName
	})
	profile.Types = types
	if len(types) > 0 {
		profile.TopType = types[0].TypeName
	}

	// 逐日趋势：补全窗口内每一天（无异动记 0），按日期升序
	trend := make([]stockdata.TdxUnusualStockDay, 0, days)
	for i := 0; i < days; i++ {
		d := now.AddDate(0, 0, -(days - 1 - i)).Format("2006-01-02")
		if v, ok := dayAgg[d]; ok {
			trend = append(trend, *v)
		} else {
			trend = append(trend, stockdata.TdxUnusualStockDay{Date: d})
		}
	}
	profile.Trend = trend

	// 占比与多空评分
	profile.BullRatio = round2(float64(profile.Bull) / float64(profile.Total) * 100)
	profile.BearRatio = round2(float64(profile.Bear) / float64(profile.Total) * 100)
	profile.NetScore = round2(float64(profile.Bull-profile.Bear) / float64(profile.Total))

	switch {
	case profile.NetScore >= 0.35:
		profile.Direction = "偏多"
	case profile.NetScore <= -0.35:
		profile.Direction = "偏空"
	default:
		profile.Direction = "多空均衡"
	}
	abs := profile.NetScore
	if abs < 0 {
		abs = -abs
	}
	switch {
	case abs >= 0.6:
		profile.Strength = "强"
	case abs >= 0.3:
		profile.Strength = "中"
	default:
		profile.Strength = "弱"
	}

	// 活跃天数与末尾连续天数
	profile.ActiveDays = len(activeDaySet)
	for i := len(trend) - 1; i >= 0; i-- {
		if trend[i].Total > 0 {
			profile.ConsecutiveDays++
		} else {
			break
		}
	}

	return profile
}

// round2 保留两位小数，避免前端显示 33.333333%。
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
