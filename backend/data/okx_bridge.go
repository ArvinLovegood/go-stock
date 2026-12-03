package data

import "context"

// OKX 域反向钩子（依赖倒置桥）。
//
// OKX 合约域实现已拆至子包 backend/data/futures（package futures），
// 依赖方向为 futures → data（单向，复用 Settings/HTTP 客户端/K 线类型/工具注册 API）。
// data 包不得反向 import futures（会成环），因此 data 内部仅存的 OKX 路由点
// 通过本钩子表注入，由 futures 包在 init() 注册（纯内存赋值，无初始化顺序问题）。
//
// 未注册时（理论上不会发生：futures 无 build tag，任何构建都会注册）行为退化为
// 「OKX 代码不识别、不路由」，与旧版 custom 定制版排除 OKX 时的表现一致。

// OKXHookSet OKX 域注入的回调集合。
type OKXHookSet struct {
	// IsOKXCode 判断股票代码是否为 OKX 合约代码（ok: 前缀体系）。
	IsOKXCode func(code string) bool
	// FetchKLine OKX 合约 K 线获取（与币安/Bitget 的 fetchFrom*Futures 同构）。
	FetchKLine func(stockCode, klt string, limit int, end string) *KLineSourceResult
	// FetchAnnouncements OKX v5 交易所公告拉取。
	FetchAnnouncements func(ctx context.Context, annType string, page int) []ExchangeAnnouncement
	// FetchOrbitNews OKX「欧易星球」快讯拉取。
	FetchOrbitNews func(ctx context.Context) []ExchangeAnnouncement
}

// OKXHooks 全局钩子表；futures 包 init() 写入，data 侧只读。
var OKXHooks = &OKXHookSet{}

// okxFetchAnnouncements OKX 公告钩子包装：未注册（OKX 组件未加载）时返回空列表，不影响其它交易所源。
func okxFetchAnnouncements(ctx context.Context, annType string, page int) []ExchangeAnnouncement {
	if OKXHooks.FetchAnnouncements == nil {
		return []ExchangeAnnouncement{}
	}
	return OKXHooks.FetchAnnouncements(ctx, annType, page)
}

// okxFetchOrbitNews OKX「欧易星球」快讯钩子包装：未注册时返回空列表。
func okxFetchOrbitNews(ctx context.Context) []ExchangeAnnouncement {
	if OKXHooks.FetchOrbitNews == nil {
		return []ExchangeAnnouncement{}
	}
	return OKXHooks.FetchOrbitNews(ctx)
}
