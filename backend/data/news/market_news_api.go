package news

// @Author spark
// @Date 2025/4/23 14:54
// @Desc
// -----------------------------------------------------------------------------------
type MarketNewsApi struct {
}

func NewMarketNewsApi() *MarketNewsApi {
	return &MarketNewsApi{}
}

// clsTelegraphURL 解析财联社电报「查看原文」链接：
// 优先关联原文外链（assocArticleUrl，如公众号/外部文章），其次接口 shareurl，
// 兜底为电报详情页 https://www.cls.cn/detail/{id}（旧格式 /telegraph/{id} 已 404）。
