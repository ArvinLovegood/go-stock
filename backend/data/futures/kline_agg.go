package futures

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-stock/backend/data"
)

// 合约 8H K 线聚合：OKX / Bitget 原生不支持 8H（仅有 4H / 6H / 12H），
// 统一按 UTC 8 小时桶（00/08/16 UTC，北京时间 08:00 / 16:00 / 24:00）把 4H 两两合并为 8H；
// 币安原生支持 8h（binanceIntervalFromKlt 直接映射），不走聚合。

const (
	// bar8HMs 8H 周期毫秒数
	bar8HMs = 8 * 3600 * 1000
)

// isKlt8H 判断 klt 是否为 8 小时周期（项目内标识 480，或显式 8h）。
func isKlt8H(klt string) bool {
	k := strings.ToLower(strings.TrimSpace(klt))
	return k == "480" || k == "8h"
}

// cst8 东八区时区（与 okxCST / bitgetCST 相同偏移，聚合输出 Day 统一用北京时间）。
var cst8 = time.FixedZone("CST", 8*3600)

// aggregateOKX4HTo8H 把按时间升序的 4H OKX K 线按 UTC 8 小时桶合并为 8H（供 GetOKXCandles("8H") 使用）。
// 末尾不足两根的桶（正在形成的 8H 第一根 4H）也会输出，后续刷新补齐。
func aggregateOKX4HTo8H(list []OKXCandle) []OKXCandle {
	if len(list) == 0 {
		return []OKXCandle{}
	}
	sorted := append([]OKXCandle(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Ts < sorted[j].Ts })
	out := make([]OKXCandle, 0, len(sorted)/2+1)
	var cur *OKXCandle
	var curBucket int64
	var lastTs int64
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for _, c := range sorted {
		if c.Ts <= 0 || c.Ts <= lastTs {
			continue
		}
		lastTs = c.Ts
		bucket := c.Ts - c.Ts%bar8HMs
		if cur == nil || curBucket != bucket {
			flush()
			cp := c
			cp.Ts = bucket
			cur = &cp
			curBucket = bucket
			continue
		}
		if c.High > cur.High {
			cur.High = c.High
		}
		if c.Low < cur.Low {
			cur.Low = c.Low
		}
		cur.Close = c.Close
		cur.Vol += c.Vol
		cur.VolCcy += c.VolCcy
		cur.Confirm = c.Confirm
	}
	flush()
	return out
}

type agg8HBar struct {
	bucket int64 // 8H 桶起点（毫秒时间戳，UTC 8h 对齐）
	count  int
	lastTs int64
	open   float64
	high   float64
	low    float64
	close  float64
	vol    float64
	amt    float64
}

// aggregate4HTo8H 把按时间正序的 4H K 线（Day 为北京时间 "2006-01-02 15:04"）合并为 8H。
// 末尾不足两根的桶（正在形成的 8H 第一根 4H）也会输出，后续轮询补齐后替换；
// 合并后重算涨跌幅/涨跌额/振幅（相对上一根 8H 收盘，与各数据源原生周期口径一致）。
func aggregate4HTo8H(list []data.KLineData) []data.KLineData {
	if len(list) == 0 {
		return list
	}
	sorted := append([]data.KLineData(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Day < sorted[j].Day })

	out := make([]data.KLineData, 0, len(sorted)/2+1)
	var cur *agg8HBar
	flush := func() {
		if cur == nil {
			return
		}
		day := time.UnixMilli(cur.bucket).In(cst8).Format("2006-01-02 15:04")
		out = append(out, data.KLineData{
			Day:    day,
			Open:   strconv.FormatFloat(cur.open, 'f', -1, 64),
			High:   strconv.FormatFloat(cur.high, 'f', -1, 64),
			Low:    strconv.FormatFloat(cur.low, 'f', -1, 64),
			Close:  strconv.FormatFloat(cur.close, 'f', -1, 64),
			Volume: strconv.FormatFloat(cur.vol, 'f', -1, 64),
			Amount: strconv.FormatFloat(cur.amt, 'f', -1, 64),
		})
		cur = nil
	}
	for _, item := range sorted {
		t, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(item.Day), cst8)
		if err != nil {
			continue
		}
		ts := t.UnixMilli()
		o, _ := strconv.ParseFloat(strings.TrimSpace(item.Open), 64)
		h, _ := strconv.ParseFloat(strings.TrimSpace(item.High), 64)
		l, _ := strconv.ParseFloat(strings.TrimSpace(item.Low), 64)
		c, _ := strconv.ParseFloat(strings.TrimSpace(item.Close), 64)
		v, _ := strconv.ParseFloat(strings.TrimSpace(item.Volume), 64)
		a, _ := strconv.ParseFloat(strings.TrimSpace(item.Amount), 64)
		bucket := ts - ts%bar8HMs
		if cur != nil && (cur.bucket != bucket || ts <= cur.lastTs) {
			if cur.bucket != bucket {
				flush()
			} else {
				continue // 同桶重复/乱序：跳过，防重复累计
			}
		}
		if cur == nil {
			cur = &agg8HBar{bucket: bucket, count: 0, open: o, high: h, low: l, close: c, vol: 0, amt: 0}
		}
		if cur.count == 0 {
			cur.open = o
			cur.high = h
			cur.low = l
		} else {
			if h > cur.high {
				cur.high = h
			}
			if l < cur.low {
				cur.low = l
			}
		}
		cur.close = c
		cur.vol += v
		cur.amt += a
		cur.count++
		cur.lastTs = ts
	}
	flush()

	for i := 1; i < len(out); i++ {
		prevClose, _ := strconv.ParseFloat(out[i-1].Close, 64)
		curClose, _ := strconv.ParseFloat(out[i].Close, 64)
		hi, _ := strconv.ParseFloat(out[i].High, 64)
		lo, _ := strconv.ParseFloat(out[i].Low, 64)
		if prevClose > 0 {
			out[i].ChangePercent = fmt.Sprintf("%.2f", (curClose-prevClose)/prevClose*100)
			out[i].ChangeValue = strconv.FormatFloat(curClose-prevClose, 'f', -1, 64)
			out[i].Amplitude = fmt.Sprintf("%.2f", (hi-lo)/prevClose*100)
		}
	}
	return out
}
