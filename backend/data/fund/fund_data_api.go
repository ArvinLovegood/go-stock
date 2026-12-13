package fund

import (
	stockdata "go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"

	"github.com/go-resty/resty/v2"
)

type FundApi struct {
	client *resty.Client
	config *stockdata.SettingConfig
}

func NewFundApi() *FundApi {
	return &FundApi{
		client: httpclient.SharedHTTPClient,
		config: stockdata.GetSettingConfig(),
	}
}
