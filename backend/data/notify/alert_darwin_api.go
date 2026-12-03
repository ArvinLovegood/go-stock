// 本包为消息通知域——飞书 / 钉钉机器人与系统弹窗通知；依赖 stockdata 读取设置；被 app 层、agent、tools 子包引用。

//go:build darwin
// +build darwin

package notify

import (
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"

	"os/exec"
)

// AlertWindowsApi @Author 2lovecode
// @Date 2025/02/06 17:50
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
		logger.SugaredLogger.Error("本地推送未开启")
		return false
	}

	script := fmt.Sprintf(`display notification "%s" with title "%s"`, a.Content, a.Title)

	cmd := exec.Command("osascript", "-e", script)
	err := cmd.Run()
	if err != nil {
		logger.SugaredLogger.Error(err)
		return false
	}

	return true
}
