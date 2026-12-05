package llm

import (
	"context"

	stockdata "go-stock/backend/data"

	"github.com/samber/lo"
)

func NewDeepSeekOpenAi(ctx context.Context, aiConfigId int) *stockdata.OpenAi {
	settingConfig := stockdata.GetSettingConfig()
	aiConfig, find := lo.Find(settingConfig.AiConfigs, func(item *stockdata.AIConfig) bool {
		return uint(aiConfigId) == item.ID
	})
	if !find {
		aiConfig = &stockdata.AIConfig{}
	}

	if settingConfig.OpenAiEnable {
		if aiConfig.TimeOut <= 0 {
			aiConfig.TimeOut = 60 * 5
		}
		if settingConfig.CrawlTimeOut <= 0 {
			settingConfig.CrawlTimeOut = 60
		}
		if settingConfig.KDays < 30 {
			settingConfig.KDays = 60
		}
	}
	o := stockdata.NewOpenAiWithContext(ctx)
	o.BaseUrl = aiConfig.BaseUrl
	o.ApiKey = aiConfig.ApiKey
	o.Model = aiConfig.ModelName
	o.ConfigName = aiConfig.Name
	o.MaxTokens = aiConfig.MaxTokens
	o.Temperature = aiConfig.Temperature
	o.TimeOut = aiConfig.TimeOut
	o.HttpProxy = aiConfig.HttpProxy
	o.HttpProxyEnabled = aiConfig.HttpProxyEnabled
	o.ExtraHeaders = aiConfig.ExtraHeaders
	o.SupportVision = aiConfig.SupportVision
	o.ContextWindow = aiConfig.ContextWindow
	o.Prompt = settingConfig.Prompt
	o.QuestionTemplate = settingConfig.QuestionTemplate
	o.CrawlTimeOut = settingConfig.CrawlTimeOut
	o.KDays = settingConfig.KDays
	o.BrowserPath = settingConfig.BrowserPath
	return o
}
