package models

import (
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

// 个股核心：行情、K 线异动、财务、股东、两融、估值、机构观点。
//
// 拆分自 models.go：声明逐字保留，仅按业务切片归位。同包拆文件、不改包路径，
// 因此 87 个 import 方与 Wails 绑定里的类型全名都不受影响。

type StockChangeHistory struct {
	ID         uint      `json:"id" gorm:"primarykey" md:"-"`
	ChangeTime string    `json:"changeTime" gorm:"uniqueIndex:idx_unique_change;size:10" md:"异动时间"`       // 异动时间 HH:MM:SS
	ChangeDate string    `json:"changeDate" gorm:"uniqueIndex:idx_unique_change;index;size:10" md:"异动日期"` // 异动日期 YYYY-MM-DD
	StockCode  string    `json:"stockCode" gorm:"uniqueIndex:idx_unique_change;index;size:20" md:"股票代码"`  // 股票代码
	StockName  string    `json:"stockName" gorm:"size:50" md:"股票名称"`                                      // 股票名称
	Market     int       `json:"market" md:"-"`                                                           // 市场
	ChangeType int       `json:"changeType" gorm:"uniqueIndex:idx_unique_change;index" md:"-"`            // 异动类型代码
	TypeName   string    `json:"typeName" gorm:"size:20" md:"异动类型名称"`                                     // 异动类型名称
	Volume     int64     `json:"volume" gorm:"uniqueIndex:idx_unique_change" md:"成交量(股)"`                 // 成交量(股)
	Price      float64   `json:"price" gorm:"uniqueIndex:idx_unique_change" md:"价格"`                      // 价格
	ChangeRate float64   `json:"changeRate" gorm:"uniqueIndex:idx_unique_change" md:" 涨跌幅(%)"`            // 涨跌幅(%)
	Amount     float64   `json:"amount" gorm:"uniqueIndex:idx_unique_change" md:"金额"`                     // 金额
	Industry   string    `json:"industry" gorm:"size:100" md:"所属行业"`                                      // 所属行业
	Concept    string    `json:"concept" gorm:"size:500" md:"所属概念"`                                       // 所属概念
	CreatedAt  time.Time `json:"createdAt" gorm:"autoCreateTime" md:"-"`
}

func (StockChangeHistory) TableName() string {
	return "stock_change_history"
}

// TdxUnusualEvent 通达信主力监控异动事件（盘中轮询采集后单独落库，
// 供 AI 工具按股票/时间/异动类型等多维度回查）。
type TdxUnusualEvent struct {
	ID         uint      `json:"id" gorm:"primarykey"`
	ChangeDate string    `json:"changeDate" gorm:"uniqueIndex:idx_unique_tdx_unusual;index;size:10"` // 异动日期 YYYY-MM-DD
	ChangeTime string    `json:"changeTime" gorm:"uniqueIndex:idx_unique_tdx_unusual;size:10"`       // 异动时间 HH:MM:SS
	Market     int       `json:"market" gorm:"uniqueIndex:idx_unique_tdx_unusual;index"`             // 市场（0=深 1=沪 2=北证）
	StockCode  string    `json:"stockCode" gorm:"uniqueIndex:idx_unique_tdx_unusual;index;size:20"`  // 股票代码（6 位）
	StockName  string    `json:"stockName" gorm:"index;size:50"`                                     // 股票名称（采集时解析，可能为空）
	TypeName   string    `json:"typeName" gorm:"uniqueIndex:idx_unique_tdx_unusual;index;size:32"`   // 异动类型名称（大单托盘/加速拉升等）
	Value      string    `json:"value" gorm:"size:64"`                                               // 异动展示数值（价格/手数/涨跌幅等）
	CreatedAt  time.Time `json:"createdAt" gorm:"autoCreateTime"`
	// Industry/Concept 所属行业与概念，查询时从 all_stock_info 全市场快照批量关联补充，不落库
	Industry string `json:"industry" gorm:"-"`
	Concept  string `json:"concept" gorm:"-"`
}

func (TdxUnusualEvent) TableName() string {
	return "tdx_unusual_events"
}

type StockChangeHistoryQuery struct {
	StockCode     string  `json:"stockCode"`
	StockName     string  `json:"stockName"`
	ChangeType    int     `json:"changeType"`
	ChangeTypes   []int   `json:"changeTypes"`
	TypeName      string  `json:"typeName"`
	StartDate     string  `json:"startDate"`
	EndDate       string  `json:"endDate"`
	StartTime     string  `json:"startTime"`
	EndTime       string  `json:"endTime"`
	MinVolume     int64   `json:"minVolume"`
	MinAmount     float64 `json:"minAmount"`
	MinChangeRate float64 `json:"minChangeRate"`
	MaxChangeRate float64 `json:"maxChangeRate"`
	Industry      string  `json:"industry"`
	Concept       string  `json:"concept"`
	Page          int     `json:"page"`
	PageSize      int     `json:"pageSize"`
}

type StockChangeHistoryPageData struct {
	List       []StockChangeHistory `json:"list"`
	Total      int64                `json:"total"`
	Page       int                  `json:"page"`
	PageSize   int                  `json:"pageSize"`
	TotalPages int                  `json:"totalPages"`
}

type StockInfoHK struct {
	gorm.Model
	Code     string                `json:"code"`
	Name     string                `json:"name"`
	FullName string                `json:"fullName"`
	EName    string                `json:"eName"`
	IsDel    soft_delete.DeletedAt `gorm:"softDelete:flag"`
	BKName   string                `json:"bk_name"`
	BKCode   string                `json:"bk_code"`
}

func (receiver StockInfoHK) TableName() string {
	return "stock_base_info_hk"
}

type StockInfoUS struct {
	gorm.Model
	Code     string                `json:"code"`
	Name     string                `json:"name"`
	FullName string                `json:"fullName"`
	EName    string                `json:"eName"`
	Exchange string                `json:"exchange"`
	Type     string                `json:"type"`
	IsDel    soft_delete.DeletedAt `gorm:"softDelete:flag"`
	BKName   string                `json:"bk_name"`
	BKCode   string                `json:"bk_code"`
}

func (receiver StockInfoUS) TableName() string {
	return "stock_base_info_us"
}

type SinaStockInfo struct {
	Symbol        string `json:"symbol"`
	Name          string `json:"name"`
	Engname       string `json:"engname"`
	Tradetype     string `json:"tradetype"`
	Lasttrade     string `json:"lasttrade"`
	Prevclose     string `json:"prevclose"`
	Open          string `json:"open"`
	High          string `json:"high"`
	Low           string `json:"low"`
	Volume        string `json:"volume"`
	Currentvolume string `json:"currentvolume"`
	Amount        string `json:"amount"`
	Ticktime      string `json:"ticktime"`
	Buy           string `json:"buy"`
	Sell          string `json:"sell"`
	High52Week    string `json:"high_52week"`
	Low52Week     string `json:"low_52week"`
	Eps           string `json:"eps"`
	Dividend      string `json:"dividend"`
	StocksSum     string `json:"stocks_sum"`
	Pricechange   string `json:"pricechange"`
	Changepercent string `json:"changepercent"`
	MarketValue   string `json:"market_value"`
	PeRatio       string `json:"pe_ratio"`
}

type StockConceptInfoResp struct {
	Version string                 `json:"version"`
	Result  StockConceptInfoResult `json:"result"`
	Success bool                   `json:"success"`
	Message string                 `json:"message"`
	Code    int                    `json:"code"`
}

type StockConceptInfoResult struct {
	Pages int                `json:"pages"`
	Data  []StockConceptInfo `json:"data"`
	Count int                `json:"count"`
}

type StockConceptInfo struct {
	//SECUCODE string `json:"SECUCODE" md:"完整股票代码"`
	//SECURITYCODE        string  `json:"SECURITY_CODE" md:"股票代码"`
	//SECURITYNAMEABBR string `json:"SECURITY_NAME_ABBR" md:"股票名称"`
	//NEWBOARDCODE        string  `json:"NEW_BOARD_CODE" md:"板块/概念代码"`
	BOARDNAME           string `json:"BOARD_NAME" md:"板块/概念名称"`
	SELECTEDBOARDREASON string `json:"SELECTED_BOARD_REASON" md:"板块/概念描述"`
	//ISPRECISE           string  `json:"IS_PRECISE" md:"-"`
	//BOARDRANK           int     `json:"BOARD_RANK" md:"-"`
	BOARDYIELD float64 `json:"BOARD_YIELD" md:"板块/概念涨跌幅(%)"`
	//DERIVEBOARDCODE     string  `json:"DERIVE_BOARD_CODE" md:"-"`
}

// StockFinancialInfoResp
type StockFinancialInfoResp struct {
	Version string `json:"version"`
	Result  struct {
		Pages int                            `json:"pages"`
		Data  []StockFinancialInfoRespResult `json:"data"`
		Count int                            `json:"count"`
	} `json:"result"`
	Success bool   `json:"success"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

// StockFinancialInfoRespResult
type StockFinancialInfoRespResult struct {
	//SECUCODE         string `json:"SECUCODE" md:"股票代码"`
	//SECURITYCODE     string `json:"SECURITY_CODE" md:"-"`
	//SECURITYNAMEABBR string `json:"SECURITY_NAME_ABBR" md:"股票名称"`
	//ORGCODE                string  `json:"ORG_CODE" md:"-"`
	//ORGTYPE                string  `json:"ORG_TYPE" md:"-"`
	REPORTDATE string `json:"REPORT_DATE" md:"报告日期"`
	//REPORTTYPE             string  `json:"REPORT_TYPE" md:"报告类型"`
	//REPORTDATENAME         string  `json:"REPORT_DATE_NAME" md:"报告类型"`
	//SECURITYTYPECODE       string  `json:"SECURITY_TYPE_CODE" md:"-"`
	//NOTICEDATE             string  `json:"NOTICE_DATE" md:"提醒日期"`
	//UPDATEDATE             string  `json:"UPDATE_DATE" md:"更新日期"`
	//CURRENCY               string  `json:"CURRENCY" md:"货币单位"`
	NETPROFIT             float64 `json:"NETPROFIT" md:"净利润(元)"`
	TOTALOPERATEINCOME    float64 `json:"TOTAL_OPERATE_INCOME" md:"营业总收入(元)"`
	TOTALASSETS           float64 `json:"TOTAL_ASSETS" md:"总资产(元)"`
	TOTALLIABILITIES      float64 `json:"TOTAL_LIABILITIES" md:"总负债(元)"`
	TOTALCURRENTASSETS    float64 `json:"TOTAL_CURRENT_ASSETS" md:"总流动资产(元)"`
	TOTALNONCURRENTASSETS float64 `json:"TOTAL_NONCURRENT_ASSETS" md:"总非流动资产(元)"`
	PARENTNETPROFIT       float64 `json:"PARENT_NETPROFIT" md:"归属于母公司股东的净利润(元)"`
	SALENPR               float64 `json:"SALE_NPR" md:"销售净利率(%)"`
	TOTALASSETSTR         float64 `json:"TOTAL_ASSETS_TR" md:"总资产周转率(%)"`
	JROA                  float64 `json:"JROA" md:"总资产收益率(加权)(%)"`
	PARENTNETPROFITRATIO  float64 `json:"PARENT_NETPROFIT_RATIO" md:"母公司净利润占比(%)"`
	//EQUITYMULTIPLIER      float64 `json:"EQUITY_MULTIPLIER" md:"权益乘数(%)"`
	ROE            float64 `json:"ROE" md:"ROE(%)"`
	DEBTASSETRATIO float64 `json:"DEBT_ASSET_RATIO" md:"负债资产比率(%)"`
	TOTALINCOME    float64 `json:"TOTAL_INCOME" md:"总收入(元)"`
	TOTALCOST      float64 `json:"TOTAL_COST" md:"总成本(元)"`
	TOTALEXPENSE   float64 `json:"TOTAL_EXPENSE" md:"总费用(元)"`
	MONETARYFUNDS  float64 `json:"MONETARYFUNDS" md:"货币资金(元)"`
	TRADEFINASSET  float64 `json:"TRADE_FINASSET" md:"交易性金融资产(元)"`
	NOTERECE       float64 `json:"NOTE_RECE" md:"应收票据(元)"`
	ACCOUNTSRECE   float64 `json:"ACCOUNTS_RECE" md:"应收账款(元)"`
	FINANCERECE    float64 `json:"FINANCE_RECE" md:"应收款项融资(元)"`
	OTHERRECE      float64 `json:"OTHER_RECE" md:"其他应收款项(元)"`
	INVENTORY      float64 `json:"INVENTORY" md:"存货(元)"`
	//CREDITORINVEST        float64 `json:"CREDITOR_INVEST" md:"CREDITORINVEST"`
	LONGEQUITYINVEST   float64 `json:"LONG_EQUITY_INVEST" md:"长期股权投资(元)"`
	INVESTREALESTATE   float64 `json:"INVEST_REALESTATE" md:"投资性房地产(元)"`
	FIXEDASSET         float64 `json:"FIXED_ASSET" md:"固定资产(元)"`
	CIP                float64 `json:"CIP" md:"在建工程(元)"`
	USERIGHTASSET      float64 `json:"USERIGHT_ASSET" md:"使用权资产(元)"`
	INTANGIBLEASSET    float64 `json:"INTANGIBLE_ASSET" md:"无形资产(元)"`
	DEVELOPEXPENSE     float64 `json:"DEVELOP_EXPENSE" md:"开发支出(元)"`
	GOODWILL           float64 `json:"GOODWILL" md:"商誉(元)"`
	LONGPREPAIDEXPENSE float64 `json:"LONG_PREPAID_EXPENSE" md:"长期待摊费用(元)"`
	DEFERTAXASSET      float64 `json:"DEFER_TAX_ASSET" md:"递延所得税资产(元)"`
	INVESTINCOME       float64 `json:"INVEST_INCOME" md:"投资收益(元)"`
	//EXCHANGEINCOME         float64 `json:"EXCHANGE_INCOME" md:"EXCHANGEINCOME"`
	FAIRVALUECHANGEINCOME float64 `json:"FAIRVALUE_CHANGE_INCOME" md:"公允价值变动收益(元)"`
	ASSETDISPOSALINCOME   float64 `json:"ASSET_DISPOSAL_INCOME" md:"资产处置收益(元)"`
	OPERATECOST           float64 `json:"OPERATE_COST" md:"经营成本(元)"`
	//SURRENDERVALUE         float64 `json:"SURRENDER_VALUE" md:"SURRENDERVALUE"`
	//NETCOMPENSATEEXPENSE   float64 `json:"NET_COMPENSATE_EXPENSE" md:"NETCOMPENSATEEXPENSE"`
	//NETCONTRACTRESERVE     float64 `json:"NET_CONTRACT_RESERVE" md:"NETCONTRACTRESERVE"`
	//POLICYBONUSEXPENSE     float64 `json:"POLICY_BONUS_EXPENSE" md:"POLICYBONUSEXPENSE"`
	OPERATETAXADD          float64 `json:"OPERATE_TAX_ADD" md:"营业税金及附加(元)"`
	INCOMETAX              float64 `json:"INCOME_TAX" md:"所得税(元)"`
	ASSETIMPAIRMENTINCOME  float64 `json:"ASSET_IMPAIRMENT_INCOME" md:"资产减值损失(新)"`
	CREDITIMPAIRMENTINCOME float64 `json:"CREDIT_IMPAIRMENT_INCOME" md:"信用减值损失(新)"`
	NONBUSINESSEXPENSE     float64 `json:"NONBUSINESS_EXPENSE" md:"营业外支出(元)"`
	FINANCEEXPENSE         float64 `json:"FINANCE_EXPENSE" md:"财务费用(元)"`
	SALEEXPENSE            float64 `json:"SALE_EXPENSE" md:"销售费用(元)"`
	MANAGEEXPENSE          float64 `json:"MANAGE_EXPENSE" md:"管理费用(元)"`
	RESEARCHEXPENSE        float64 `json:"RESEARCH_EXPENSE" md:"研发费用(元)"`
	//INTERESTNI             float64 `json:"INTEREST_NI" md:"INTERESTNI"`
	//FEECOMMISSIONNI        float64 `json:"FEE_COMMISSION_NI" md:"FEECOMMISSIONNI"`
	//EARNEDPREMIUM          float64 `json:"EARNED_PREMIUM" md:"EARNEDPREMIUM"`
	//BUSINESSMANAGEEXPENSE  float64 `json:"BUSINESS_MANAGE_EXPENSE" md:"BUSINESSMANAGEEXPENSE"`
	//OTHERCREDITORINVEST    float64 `json:"OTHER_CREDITOR_INVEST" md:"OTHERCREDITORINVEST"`
	//OTHEREQUITYINVEST     float64 `json:"OTHER_EQUITY_INVEST" md:"其他权益工具投资(元)"`
	//LONGRECE              float64 `json:"LONG_RECE" md:"长期应收款(元)"`
	//AVAILABLESALEFINASSET float64 `json:"AVAILABLE_SALE_FINASSET" md:"可售金融资产(元)"`
	//HOLDMATURITYINVEST     float64 `json:"HOLD_MATURITY_INVEST" md:"HOLDMATURITYINVEST"`
	//FEECOMMISSIONEXPENSE   float64 `json:"FEE_COMMISSION_EXPENSE" md:"FEECOMMISSIONEXPENSE"`
}

type StockHolderNumResp struct {
	Version string `json:"version"`
	Result  struct {
		Pages int                        `json:"pages"`
		Data  []StockHolderNumRespResult `json:"data"`
		Count int                        `json:"count"`
	} `json:"result"`
	Success bool   `json:"success"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type StockHolderNumRespResult struct {
	//SECUCODE           string  `json:"SECUCODE" md:"股票代码"`
	SECURITYCODE       string  `json:"SECURITY_CODE" md:"-"`
	ENDDATE            string  `json:"END_DATE" md:"报告结束日期"`
	HOLDERTOTALNUM     int     `json:"HOLDER_TOTAL_NUM" md:"股东人数(户)"`
	TOTALNUMRATIO      float64 `json:"TOTAL_NUM_RATIO" md:"较上期变化(%)"`
	AVGFREESHARES      int     `json:"AVG_FREE_SHARES" md:"人均流通股(股)"`
	AVGFREESHARESRATIO float64 `json:"AVG_FREESHARES_RATIO" md:"较上期变化(%)"`
	HOLDFOCUS          string  `json:"HOLD_FOCUS" md:"筹码集中度"`
	PRICE              float64 `json:"PRICE" md:"股价(元)"`
	AVGHOLDAMT         float64 `json:"AVG_HOLD_AMT" md:"人均持股金额(元)"`
	HOLDRATIOTOTAL     float64 `json:"HOLD_RATIO_TOTAL" md:"十大股东持股合计(%)"`
	FREEHOLDRATIOTOTAL float64 `json:"FREEHOLD_RATIO_TOTAL" md:"十大流通股东持股合计(%) "`
}

type IndustryValuationResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Result  struct {
		Count int                     `json:"count"`
		Data  []IndustryValuationData `json:"data"`
		Pages int                     `json:"pages"`
	} `json:"result"`
	Success bool   `json:"success"`
	Version string `json:"version"`
}

type IndustryValuationData struct {
	BOARDCODE            string  `json:"BOARD_CODE" md:"行业/板块代码"`
	BOARDNAME            string  `json:"BOARD_NAME" md:"行业/板块名称"`
	INDUSTRYTYPE         string  `json:"INDUSTRY_TYPE" md:"估值类型"`
	MARKETCAPVAG         float64 `json:"MARKET_CAP_VAG" md:"总市值(元)"`
	NOMARKETCAPAVAG      float64 `json:"NOMARKETCAP_A_VAG" md:"流通市值(元)"`
	NOTLIMITEDMARKETCAPA float64 `json:"NOTLIMITED_MARKETCAP_A" md:"-"`
	PBMRQ                float64 `json:"PB_MRQ" md:"市净率"`
	PCFOCFTTM            float64 `json:"PCF_OCF_TTM" md:"市现率"`
	PEGCAR               float64 `json:"PEG_CAR" md:"PEG值"`
	PELAR                float64 `json:"PE_LAR" md:"PE(静)"`
	PETTM                float64 `json:"PE_TTM" md:"PE(TTM)"`
	TOTALMARKETCAP       float64 `json:"TOTAL_MARKET_CAP" md:"-"`
	TOTALSHARES          float64 `json:"TOTAL_SHARES" md:"-"`
	TOTALSHARESVAG       float64 `json:"TOTAL_SHARES_VAG" md:"总股本(股)"`
	TRADEDATE            string  `json:"TRADE_DATE" md:"日期"`
}

type AllStocksResp struct {
	Version interface{} `json:"version"`
	Result  struct {
		Nextpage    bool          `json:"nextpage"`
		Currentpage int           `json:"currentpage"`
		Data        []StockInfo   `json:"data"`
		Config      []interface{} `json:"config"`
		Count       int           `json:"count"`
	} `json:"result"`
	Success bool   `json:"success"`
	Message string `json:"message"`
	Code    int    `json:"code"`
	Url     string `json:"url"`
}

type StockInfo struct {
	SECUCODE         string `json:"SECUCODE" md:"股票代码" gorm:"index;secucode"`
	SECURITYCODE     string `json:"SECURITY_CODE" md:"股票代码(精简)" gorm:"index;securitycode"`
	SECURITYNAMEABBR string `json:"SECURITY_NAME_ABBR" md:"股票名称" gorm:"index;securitynameabbr"`
	NEWPRICE         any    `json:"NEW_PRICE" md:"最新价" gorm:"newprice"`
	CHANGERATE       any    `json:"CHANGE_RATE" md:"涨跌幅(%)" gorm:"changerate"`
	VOLUMERATIO      any    `json:"VOLUME_RATIO" md:"量比" gorm:"volumeratio"`
	HIGHPRICE        any    `json:"HIGH_PRICE" md:"最高价" gorm:"highprice"`
	LOWPRICE         any    `json:"LOW_PRICE" md:"最低价" gorm:"lowprice"`
	PRECLOSEPRICE    any    `json:"PRE_CLOSE_PRICE" md:"前一交易日收盘价" gorm:"precloseprice"`
	VOLUME           any    `json:"VOLUME" md:"成交量" gorm:"volume"`
	DEALAMOUNT       any    `json:"DEAL_AMOUNT" md:"成交额（元）" gorm:"dealamount"`
	TURNOVERRATE     any    `json:"TURNOVERRATE" md:"换手率(%)" gorm:"turnoverrate"`
	MARKET           string `json:"MARKET" md:"交易所" gorm:"index;market"`
	CONCEPT          any    `json:"CONCEPT" md:"所属概念" gorm:"index;concept"`
	INDUSTRY         string `json:"INDUSTRY" md:"所属行业" gorm:"index;industry"`
	MAXTRADEDATE     string `json:"MAX_TRADE_DATE" md:"数据日期" gorm:"index;maxtradedate"`
}

func (receiver StockInfo) ToAllStockInfo() AllStockInfo {
	return AllStockInfo{
		SECUCODE:         receiver.SECUCODE,
		SECURITYCODE:     receiver.SECURITYCODE,
		SECURITYNAMEABBR: receiver.SECURITYNAMEABBR,
		NEWPRICE:         convertor.ToString(receiver.NEWPRICE),
		CHANGERATE:       convertor.ToString(receiver.CHANGERATE),
		VOLUMERATIO:      convertor.ToString(receiver.VOLUMERATIO),
		HIGHPRICE:        convertor.ToString(receiver.HIGHPRICE),
		LOWPRICE:         convertor.ToString(receiver.LOWPRICE),
		PRECLOSEPRICE:    convertor.ToString(receiver.PRECLOSEPRICE),
		VOLUME:           convertor.ToString(receiver.VOLUME),
		DEALAMOUNT:       convertor.ToString(receiver.DEALAMOUNT),
		TURNOVERRATE:     convertor.ToString(receiver.TURNOVERRATE),
		MARKET:           receiver.MARKET,
		CONCEPT:          convertor.ToString(receiver.CONCEPT),
		INDUSTRY:         receiver.INDUSTRY,
		MAXTRADEDATE:     receiver.MAXTRADEDATE,
	}

}

type AllStockInfo struct {
	gorm.Model
	SECUCODE         string `json:"SECUCODE" md:"股票代码" gorm:"index;secucode"`
	SECURITYCODE     string `json:"SECURITY_CODE" md:"股票代码(精简)" gorm:"index;securitycode"`
	SECURITYNAMEABBR string `json:"SECURITY_NAME_ABBR" md:"股票名称" gorm:"index;securitynameabbr"`
	NEWPRICE         string `json:"NEW_PRICE" md:"最新价" gorm:"newprice"`
	CHANGERATE       string `json:"CHANGE_RATE" md:"涨跌幅(%)" gorm:"changerate"`
	VOLUMERATIO      string `json:"VOLUME_RATIO" md:"量比" gorm:"volumeratio"`
	HIGHPRICE        string `json:"HIGH_PRICE" md:"最高价" gorm:"highprice"`
	LOWPRICE         string `json:"LOW_PRICE" md:"最低价" gorm:"lowprice"`
	PRECLOSEPRICE    string `json:"PRE_CLOSE_PRICE" md:"前一交易日收盘价" gorm:"precloseprice"`
	VOLUME           string `json:"VOLUME" md:"成交量" gorm:"volume"`
	DEALAMOUNT       string `json:"DEAL_AMOUNT" md:"成交额（元）" gorm:"dealamount"`
	TURNOVERRATE     string `json:"TURNOVERRATE" md:"换手率(%)" gorm:"turnoverrate"`
	MARKET           string `json:"MARKET" md:"交易所" gorm:"index;market"`
	CONCEPT          string `json:"CONCEPT" md:"所属概念" gorm:"index;concept"`
	INDUSTRY         string `json:"INDUSTRY" md:"所属行业" gorm:"index;industry"`
	MAXTRADEDATE     string `json:"MAX_TRADE_DATE" md:"数据日期" gorm:"index;maxtradedate"`
}

func (s AllStockInfo) TableName() string {
	return "all_stock_info"
}

type TechnicalIndicators struct {
	MACDGOLDENFORK     bool `json:"MACD_GOLDEN_FORK" operator:"="`
	KDJGOLDENFORK      bool `json:"KDJ_GOLDEN_FORK" operator:"="`
	BREAKTHROUGH       bool `json:"BREAK_THROUGH" operator:"="`
	LOWFUNDSINFLOW     bool `json:"LOW_FUNDS_INFLOW" operator:"="`
	HIGHFUNDSOUTFLOW   bool `json:"HIGH_FUNDS_OUTFLOW" operator:"="`
	BREAKUPMA5DAYS     bool `json:"BREAKUP_MA_5DAYS" operator:"="`
	LONGAVGARRAY       bool `json:"LONG_AVG_ARRAY" operator:"="`
	SHORTAVGARRAY      bool `json:"SHORT_AVG_ARRAY" operator:"="`
	UPPERLARGEVOLUME   bool `json:"UPPER_LARGE_VOLUME" operator:"="`
	DOWNNARROWVOLUME   bool `json:"DOWN_NARROW_VOLUME" operator:"="`
	ONEDAYANGLINE      bool `json:"ONE_DAYANG_LINE" operator:"="`
	TWODAYANGLINES     bool `json:"TWO_DAYANG_LINES" operator:"="`
	RISESUN            bool `json:"RISE_SUN" operator:"="`
	POWERFULGUN        bool `json:"POWER_FULGUN" operator:"="`
	RESTOREJUSTICE     bool `json:"RESTORE_JUSTICE" operator:"="`
	DOWN7DAYS          bool `json:"DOWN_7DAYS" operator:"="`
	UPPER8DAYS         bool `json:"UPPER_8DAYS" operator:"="`
	UPPER9DAYS         bool `json:"UPPER_9DAYS" operator:"="`
	UPPER4DAYS         bool `json:"UPPER_4DAYS" operator:"="`
	HEAVENRULE         bool `json:"HEAVEN_RULE" operator:"="`
	UPSIDEVOLUME       bool `json:"UPSIDE_VOLUME" operator:"="`
	BEARISHENGULFING   bool `json:"BEARISH_ENGULFING" operator:"="`
	REVERSINGHAMMER    bool `json:"REVERSING_HAMMER" operator:"="`
	SHOOTINGSTAR       bool `json:"SHOOTING_STAR" operator:"="`
	EVENINGSTAR        bool `json:"EVENING_STAR" operator:"="`
	FIRSTDAWN          bool `json:"FIRST_DAWN" operator:"="`
	PREGNANT           bool `json:"PREGNANT" operator:"="`
	BLACKCLOUDTOPS     bool `json:"BLACK_CLOUD_TOPS" operator:"="`
	MORNINGSTAR        bool `json:"MORNING_STAR" operator:"="`
	NARROWFINISH       bool `json:"NARROW_FINISH" operator:"="`
	UPP_DAYS           int  `json:"UPP_DAYS" operator:">="`
	CONCERN_RANK_7DAYS int  `json:"CONCERN_RANK_7DAYS" operator:"<="`
	UPNDAY             int  `json:"UPNDAY" operator:">="`
	DOWNNDAY           int  `json:"DOWNNDAY" operator:">="`
}

type SecuritiesCompanyOpinionResp struct {
	Hits        int                             `json:"hits"`
	Size        int                             `json:"size"`
	Data        []*SecuritiesCompanyOpinionData `json:"data"`
	TotalPage   int                             `json:"TotalPage"`
	AuthorName  string                          `json:"authorName"`
	PageNo      int                             `json:"pageNo"`
	OrgSName    string                          `json:"orgSName"`
	CurrentYear int                             `json:"currentYear"`
}

type SecuritiesCompanyOpinionData struct {
	Id           int64       `json:"id"`
	Title        string      `json:"title"`
	Author       interface{} `json:"author"`
	OrgName      string      `json:"orgName"`
	OrgCode      string      `json:"orgCode"`
	OrgSName     string      `json:"orgSName"`
	PublishDate  string      `json:"publishDate"`
	EncodeUrl    string      `json:"encodeUrl"`
	Researcher   string      `json:"researcher"`
	Market       string      `json:"market"`
	IndustryCode string      `json:"industryCode"`
	IndustryName string      `json:"industryName"`
	AuthorID     interface{} `json:"authorID"`
	Count        int         `json:"count"`
	OrgType      string      `json:"orgType"`
	OpinionData  string      `json:"opinionData"`
}

type StockRZRQInfoResp struct {
	Version string `json:"version"`
	Result  struct {
		Pages int             `json:"pages"`
		Data  []StockRZRQInfo `json:"data"`
		Count int             `json:"count"`
	} `json:"result"`
	Success bool   `json:"success"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type StockRZRQInfo struct {
	//MARKETNAME string `json:"MARKET_NAME" md:"交易所"`
	//MARKETCODE string `json:"MARKET_CODE" md:"交易所代码"`
	TRADEDATE string `json:"TRADE_DATE" md:"交易日期"`
	//SECURITYCODE     string  `json:"SECURITY_CODE" md:"股票代码"`
	//SECUCODE         string  `json:"SECUCODE" md:"股票代码"`
	//SECURITYNAMEABBR string  `json:"SECURITY_NAME_ABBR" md:"股票名称"`
	FINBALANCE     int64   `json:"FIN_BALANCE" md:"融资余额(元)"`
	FINBUYAMT      int     `json:"FIN_BUY_AMT" md:"融资买入额(元)"`
	FINREPAYAMT    int     `json:"FIN_REPAY_AMT" md:"融资还款额(元)"`
	LOANBALANCE    float64 `json:"LOAN_BALANCE" md:"融券余额(元)"`
	LOANSELLVOL    int     `json:"LOAN_SELL_VOL" md:"融券卖出量(股)"`
	LOANREPAYVOL   int     `json:"LOAN_REPAY_VOL" md:"融券还款量(股)"`
	MARGINBALANCE  float64 `json:"MARGIN_BALANCE" md:"两融余额(股)"`
	LOANBALANCEVOL int     `json:"LOAN_BALANCE_VOL" md:"融券余量(股)"`
	FINNETBUYAMT   int     `json:"FIN_NETBUY_AMT" md:"融资净买入额(元)"`
}
