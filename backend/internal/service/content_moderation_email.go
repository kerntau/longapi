package service

import (
	"fmt"
	"html"
	"strings"
	"time"
)

func buildContentModerationViolationEmailBody(siteName string, log *ContentModerationLog, cfg *ContentModerationConfig) string {
	if log == nil {
		return ""
	}
	userName := strings.TrimSpace(log.UserEmail)
	if userName == "" && log.UserID != nil {
		userName = fmt.Sprintf("UID %d", *log.UserID)
	}
	threshold := cfg.BanThreshold
	if threshold <= 0 {
		threshold = defaultContentModerationBanThreshold
	}
	body := ""
	if log.AutoBanned {
		body += notificationEmailSlimAlert("当前账户处于禁用状态，所有 API 请求将被拒绝。")
	}
	body += notificationEmailKVTable([]notificationEmailKVRow{
		{Label: "触发时间", Value: html.EscapeString(time.Now().Format("2006-01-02 15:04:05")), Mono: true},
		{Label: "所属分组", Value: html.EscapeString(defaultContentModerationString(log.GroupName, "-"))},
		{Label: "类别 / 分数", Value: fmt.Sprintf("%s / %.3f", html.EscapeString(defaultContentModerationString(log.HighestCategory, "-")), log.HighestScore), Mono: true},
		{Label: "累计触发", Value: fmt.Sprintf("%d / %d 次", log.ViolationCount, threshold), Mono: true, Tone: "warn", Emphasis: true},
	})
	return strings.ReplaceAll(notificationEmailShell(notificationEmailShellOpts{
		Locale:     notificationEmailLocaleChinese,
		Tag:        "风控提醒",
		TagTone:    "warn",
		Title:      "请求触发内容审计规则",
		Lead:       fmt.Sprintf("%s，您的 API 请求命中平台风控策略，详情如下：", html.EscapeString(userName)),
		Body:       body,
		FooterNote: "请核查请求内容，累计达到阈值后系统将自动禁用账户。",
	}), "{{site_name}}", html.EscapeString(siteName))
}

func buildContentModerationAccountDisabledEmailBody(siteName string, log *ContentModerationLog, cfg *ContentModerationConfig) string {
	if log == nil {
		return ""
	}
	userName := strings.TrimSpace(log.UserEmail)
	if userName == "" && log.UserID != nil {
		userName = fmt.Sprintf("UID %d", *log.UserID)
	}
	threshold := cfg.BanThreshold
	if threshold <= 0 {
		threshold = defaultContentModerationBanThreshold
	}
	body := notificationEmailSlimAlert("账户当前处于封禁状态，所有 API 请求将被拒绝。") +
		notificationEmailKVTable([]notificationEmailKVRow{
			{Label: "禁用时间", Value: html.EscapeString(time.Now().Format("2006-01-02 15:04:05")), Mono: true},
			{Label: "所属分组", Value: html.EscapeString(defaultContentModerationString(log.GroupName, "-"))},
			{Label: "类别 / 分数", Value: fmt.Sprintf("%s / %.3f", html.EscapeString(defaultContentModerationString(log.HighestCategory, "-")), log.HighestScore), Mono: true},
			{Label: "累计触发", Value: fmt.Sprintf("%d 次（阈值 %d）", log.ViolationCount, threshold), Mono: true, Tone: "danger"},
		})
	return strings.ReplaceAll(notificationEmailShell(notificationEmailShellOpts{
		Locale:     notificationEmailLocaleChinese,
		Tag:        "封禁详情",
		TagTone:    "danger",
		Title:      "账户已被自动禁用",
		Lead:       fmt.Sprintf("%s，您的账户因多次触发风控规则已被自动暂停。", html.EscapeString(userName)),
		Body:       body,
		FooterNote: "如需申诉或恢复权限，请联系平台管理员处理。",
	}), "{{site_name}}", html.EscapeString(siteName))
}

func defaultContentModerationString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

// buildCyberPolicyNoticeEmailBody 是 cyber_policy 通知邮件的内置兜底正文，
// 当 notification email 模板渲染失败时使用（与 sendViolationEmail 的兜底同理）。
func buildCyberPolicyNoticeEmailBody(siteName string, log *ContentModerationLog) string {
	if log == nil {
		return ""
	}
	userName := strings.TrimSpace(log.UserEmail)
	if userName == "" && log.UserID != nil {
		userName = fmt.Sprintf("UID %d", *log.UserID)
	}
	body := notificationEmailKVTableFixed([]notificationEmailKVRow{
		{Label: "触发时间", Value: html.EscapeString(log.CreatedAt.Format("2006-01-02 15:04:05")), Mono: true},
		{Label: "调用模型", Value: html.EscapeString(defaultContentModerationString(log.Model, "-")), Mono: true},
		{Label: "所属分组", Value: html.EscapeString(defaultContentModerationString(log.GroupName, "-"))},
	}) + notificationEmailMonoBox("上游说明", html.EscapeString(defaultContentModerationString(log.Error, "-")), false)
	return strings.ReplaceAll(notificationEmailShell(notificationEmailShellOpts{
		Locale:     notificationEmailLocaleChinese,
		Tag:        "策略拦截",
		TagTone:    "danger",
		Title:      "请求被网络安全策略拦截",
		Lead:       fmt.Sprintf("%s，您的请求被上游服务商的网络安全策略（cyber policy）拦截。", html.EscapeString(userName)),
		Body:       body,
		FooterNote: "如系误判，请调整请求措辞后重试或申请授权安全访问权限。",
	}), "{{site_name}}", html.EscapeString(siteName))
}
