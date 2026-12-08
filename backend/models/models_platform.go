package models

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

// 平台与配置：版本更新、MCP 服务、技能、定时任务、旧版设置。
//
// 拆分自 models.go：声明逐字保留，仅按业务切片归位。同包拆文件、不改包路径，
// 因此 87 个 import 方与 Wails 绑定里的类型全名都不受影响。

type GitHubReleaseVersion struct {
	Url       string `json:"url"`
	AssetsUrl string `json:"assets_url"`
	UploadUrl string `json:"upload_url"`
	HtmlUrl   string `json:"html_url"`
	Id        int    `json:"id"`
	Author    struct {
		Login             string `json:"login"`
		Id                int    `json:"id"`
		NodeId            string `json:"node_id"`
		AvatarUrl         string `json:"avatar_url"`
		GravatarId        string `json:"gravatar_id"`
		Url               string `json:"url"`
		HtmlUrl           string `json:"html_url"`
		FollowersUrl      string `json:"followers_url"`
		FollowingUrl      string `json:"following_url"`
		GistsUrl          string `json:"gists_url"`
		StarredUrl        string `json:"starred_url"`
		SubscriptionsUrl  string `json:"subscriptions_url"`
		OrganizationsUrl  string `json:"organizations_url"`
		ReposUrl          string `json:"repos_url"`
		EventsUrl         string `json:"events_url"`
		ReceivedEventsUrl string `json:"received_events_url"`
		Type              string `json:"type"`
		UserViewType      string `json:"user_view_type"`
		SiteAdmin         bool   `json:"site_admin"`
	} `json:"author"`
	NodeId          string    `json:"node_id"`
	TagName         string    `json:"tag_name"`
	TargetCommitish string    `json:"target_commitish"`
	Name            string    `json:"name"`
	Draft           bool      `json:"draft"`
	Prerelease      bool      `json:"prerelease"`
	CreatedAt       time.Time `json:"created_at"`
	PublishedAt     time.Time `json:"published_at"`
	Assets          []struct {
		Url      string `json:"url"`
		Id       int    `json:"id"`
		NodeId   string `json:"node_id"`
		Name     string `json:"name"`
		Label    string `json:"label"`
		Uploader struct {
			Login             string `json:"login"`
			Id                int    `json:"id"`
			NodeId            string `json:"node_id"`
			AvatarUrl         string `json:"avatar_url"`
			GravatarId        string `json:"gravatar_id"`
			Url               string `json:"url"`
			HtmlUrl           string `json:"html_url"`
			FollowersUrl      string `json:"followers_url"`
			FollowingUrl      string `json:"following_url"`
			GistsUrl          string `json:"gists_url"`
			StarredUrl        string `json:"starred_url"`
			SubscriptionsUrl  string `json:"subscriptions_url"`
			OrganizationsUrl  string `json:"organizations_url"`
			ReposUrl          string `json:"repos_url"`
			EventsUrl         string `json:"events_url"`
			ReceivedEventsUrl string `json:"received_events_url"`
			Type              string `json:"type"`
			UserViewType      string `json:"user_view_type"`
			SiteAdmin         bool   `json:"site_admin"`
		} `json:"uploader"`
		ContentType        string    `json:"content_type"`
		State              string    `json:"state"`
		Size               int       `json:"size"`
		DownloadCount      int       `json:"download_count"`
		CreatedAt          time.Time `json:"created_at"`
		UpdatedAt          time.Time `json:"updated_at"`
		BrowserDownloadUrl string    `json:"browser_download_url"`
	} `json:"assets"`
	TarballUrl string `json:"tarball_url"`
	ZipballUrl string `json:"zipball_url"`
	Body       string `json:"body"`
	Tag        Tag    `json:"tag"`
	Commit     Commit `json:"commit"`
}

type Tag struct {
	Ref    string `json:"ref"`
	NodeId string `json:"node_id"`
	Url    string `json:"url"`
	Object struct {
		Sha  string `json:"sha"`
		Type string `json:"type"`
		Url  string `json:"url"`
	} `json:"object"`
}

type Commit struct {
	Sha     string `json:"sha"`
	NodeId  string `json:"node_id"`
	Url     string `json:"url"`
	HtmlUrl string `json:"html_url"`
	Author  struct {
		Name  string    `json:"name"`
		Email string    `json:"email"`
		Date  time.Time `json:"date"`
	} `json:"author"`
	Committer struct {
		Name  string    `json:"name"`
		Email string    `json:"email"`
		Date  time.Time `json:"date"`
	} `json:"committer"`
	Tree struct {
		Sha string `json:"sha"`
		Url string `json:"url"`
	} `json:"tree"`
	Message string `json:"message"`
	Parents []struct {
		Sha     string `json:"sha"`
		Url     string `json:"url"`
		HtmlUrl string `json:"html_url"`
	} `json:"parents"`
	Verification struct {
		Verified   bool        `json:"verified"`
		Reason     string      `json:"reason"`
		Signature  interface{} `json:"signature"`
		Payload    interface{} `json:"payload"`
		VerifiedAt interface{} `json:"verified_at"`
	} `json:"verification"`
}

type VersionInfo struct {
	gorm.Model
	Version           string                `json:"version"`
	Content           string                `json:"content"`
	Icon              string                `json:"icon"`
	Alipay            string                `json:"alipay"`
	Wxpay             string                `json:"wxpay"`
	Wxgzh             string                `json:"wxgzh"`
	BuildTimeStamp    int64                 `json:"buildTimeStamp"`
	OfficialStatement string                `json:"officialStatement"`
	CustomBuild       bool                  `json:"customBuild"` // 定制版本编译开关（wails build -tags custom）
	IsDel             soft_delete.DeletedAt `gorm:"softDelete:flag"`
}

func (receiver VersionInfo) TableName() string {
	return "version_info"
}

type OldSettings struct {
	gorm.Model
	TushareToken           string `json:"tushareToken"`
	LocalPushEnable        bool   `json:"localPushEnable"`
	DingPushEnable         bool   `json:"dingPushEnable"`
	DingRobot              string `json:"dingRobot"`
	UpdateBasicInfoOnStart bool   `json:"updateBasicInfoOnStart"`
	RefreshInterval        int64  `json:"refreshInterval"`

	OpenAiEnable      bool    `json:"openAiEnable"`
	OpenAiBaseUrl     string  `json:"openAiBaseUrl"`
	OpenAiApiKey      string  `json:"openAiApiKey"`
	OpenAiModelName   string  `json:"openAiModelName"`
	OpenAiMaxTokens   int     `json:"openAiMaxTokens"`
	OpenAiTemperature float64 `json:"openAiTemperature"`
	OpenAiApiTimeOut  int     `json:"openAiApiTimeOut"`
	Prompt            string  `json:"prompt"`
	CheckUpdate       bool    `json:"checkUpdate"`
	QuestionTemplate  string  `json:"questionTemplate"`
	CrawlTimeOut      int64   `json:"crawlTimeOut"`
	KDays             int64   `json:"kDays"`
	EnableDanmu       bool    `json:"enableDanmu"`
	BrowserPath       string  `json:"browserPath"`
	EnableNews        bool    `json:"enableNews"`
	DarkTheme         bool    `json:"darkTheme"`
	BrowserPoolSize   int     `json:"browserPoolSize"`
	EnableFund        bool    `json:"enableFund"`
	EnablePushNews    bool    `json:"enablePushNews"`
	SponsorCode       string  `json:"sponsorCode"`
}

func (receiver OldSettings) TableName() string {
	return "settings"
}

type CronTask struct {
	ID            uint       `json:"id" gorm:"primarykey"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	Name          string     `json:"name" gorm:"size:255;not null"`
	CronExpr      string     `json:"cronExpr" gorm:"size:100;not null"`
	TaskType      string     `json:"taskType" gorm:"size:50;not null"` // stock_analysis, fund_analysis, news_fetch, custom
	Target        string     `json:"target" gorm:"size:255"`           // 股票代码或其他目标
	Params        string     `json:"params" gorm:"type:text"`          // JSON 格式的任务参数
	Enable        bool       `json:"enable" gorm:"default:true"`
	LastRunAt     *time.Time `json:"lastRunAt"`
	NextRunAt     *time.Time `json:"nextRunAt"`
	RunCount      int64      `json:"runCount" gorm:"default:0"`
	Status        string     `json:"status" gorm:"size:20;default:active"` // active, paused, error
	Description   string     `json:"description" gorm:"size:500"`
	LastRunResult string     `json:"lastRunResult" gorm:"size:500"`
}

func (CronTask) TableName() string {
	return "cron_tasks"
}

type CronTaskQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Name     string `json:"name"`
	TaskType string `json:"taskType"`
	Status   string `json:"status"`
	Enable   *bool  `json:"enable"`
}

type CronTaskPageResp struct {
	Total int        `json:"total"`
	Data  []CronTask `json:"data"`
}

type CronTaskPageData struct {
	List       []CronTask `json:"list"`
	TotalCount int        `json:"totalCount"`
	Page       int        `json:"page"`
	PageSize   int        `json:"pageSize"`
}

type MCPServer struct {
	ID          uint      `json:"id" gorm:"primarykey"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Name        string    `json:"name" gorm:"size:255;not null"`
	Description string    `json:"description" gorm:"size:500"`
	URL         string    `json:"url" gorm:"size:500"`
	Type        string    `json:"type" gorm:"size:20;default:streamable-http"`
	Headers     string    `json:"headers" gorm:"type:text"`
	Command     string    `json:"command" gorm:"size:500"`
	Args        string    `json:"args" gorm:"type:text"`
	Enable      bool      `json:"enable" gorm:"default:true"`
	Status      string    `json:"status" gorm:"size:20;default:stopped"`
	TestResult  string    `json:"testResult" gorm:"size:500"`
	// AuthType 鉴权方式：none（静态 Headers，默认）| oauth（标准 MCP OAuth 2.1，
	// 动态客户端注册 + PKCE S256 + loopback 回调，凭证加密存 AuthConfig）
	AuthType string `json:"authType" gorm:"size:20;default:none"`
	// AuthConfig AES-GCM 加密后的凭证 JSON（MCPAuthConfig），仅 OAuth 流程内部写入，
	// 前端 Update 不透传该字段
	AuthConfig string `json:"authConfig" gorm:"type:text"`
	// TokenExpireAt access token 过期时间，过期前自动用 refresh_token 刷新
	TokenExpireAt time.Time `json:"tokenExpireAt"`
}

func (MCPServer) TableName() string {
	return "mcp_servers"
}

type MCPServerQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Enable   *bool  `json:"enable"`
}

type MCPServerPageResp struct {
	Total int         `json:"total"`
	Data  []MCPServer `json:"data"`
}

type MCPServerTool struct {
	ID           uint      `json:"id" gorm:"primarykey"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	MCPServerID  uint      `json:"mcpServerId" gorm:"index;not null"`
	ToolName     string    `json:"toolName" gorm:"size:255;not null"`
	Description  string    `json:"description" gorm:"type:text"`
	ParamsSchema string    `json:"paramsSchema" gorm:"type:text"`
}

func (MCPServerTool) TableName() string {
	return "mcp_server_tools"
}

type Skill struct {
	ID              uint      `json:"id" gorm:"primarykey"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Name            string    `json:"name" gorm:"size:255;not null"`
	Description     string    `json:"description" gorm:"size:500"`
	Category        string    `json:"category" gorm:"size:50"`
	SystemPrompt    string    `json:"systemPrompt" gorm:"type:text"`
	Examples        string    `json:"examples" gorm:"type:text"`
	TriggerKeywords string    `json:"triggerKeywords" gorm:"size:500"`
	MCPServerIDs    string    `json:"mcpServerIds" gorm:"size:500"`
	Enable          bool      `json:"enable" gorm:"default:true"`
	SortOrder       int       `json:"sortOrder" gorm:"default:0"`
}

func (Skill) TableName() string {
	return "skills"
}

type SkillQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Enable   *bool  `json:"enable"`
}

type SkillPageResp struct {
	Total int     `json:"total"`
	Data  []Skill `json:"data"`
}
