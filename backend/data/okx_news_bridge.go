package data

import "context"

// OKX 公告/星球快讯的钩子包装：实现位于 backend/data/futures（package futures），
// 经 OKXHooks 注入；未注册（OKX 组件未加载）时返回空列表，不影响其它交易所源。

func okxFetchAnnouncements(ctx context.Context, annType string, page int) []ExchangeAnnouncement {
	if OKXHooks.FetchAnnouncements == nil {
		return []ExchangeAnnouncement{}
	}
	return OKXHooks.FetchAnnouncements(ctx, annType, page)
}

func okxFetchOrbitNews(ctx context.Context) []ExchangeAnnouncement {
	if OKXHooks.FetchOrbitNews == nil {
		return []ExchangeAnnouncement{}
	}
	return OKXHooks.FetchOrbitNews(ctx)
}
