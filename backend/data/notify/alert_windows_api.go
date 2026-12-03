// 本包为消息通知域——飞书 / 钉钉机器人与系统弹窗通知；依赖 stockdata 读取设置；被 app 层、agent、tools 子包引用。

//go:build windows
// +build windows

package notify

import (
	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"

	"github.com/go-toast/toast"
)

// AlertWindowsApi @Author spark
// @Date 2025/1/8 9:40
// @Desc
// -----------------------------------------------------------------------------------
type AlertWindowsApi struct {
	AppID string
	// 窗口标题
	Title string
	// 窗口内容
	Content string
	// 窗口图标
	Icon string
}

func NewAlertWindowsApi(AppID string, Title string, Content string, Icon string) *AlertWindowsApi {
	return &AlertWindowsApi{
		AppID:   AppID,
		Title:   Title,
		Content: Content,
		Icon:    Icon,
	}
}

func (a AlertWindowsApi) SendNotification() bool {
	if stockdata.GetSettingConfig().LocalPushEnable == false {
		//logger.SugaredLogger.Error("本地推送未开启")
		return false
	}

	notification := toast.Notification{
		AppID:    a.AppID,
		Title:    a.Title,
		Message:  a.Content,
		Icon:     a.Icon,
		Duration: "short",
		Audio:    toast.Default,
	}
	err := notification.Push()
	if err != nil {
		logger.SugaredLogger.Error(err)
		return false
	}
	return true
}
