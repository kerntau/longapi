package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	NotificationEmailEventAuthVerifyCode              = "auth.verify_code"
	NotificationEmailEventAuthPasswordReset           = "auth.password_reset"
	NotificationEmailEventNotificationEmailVerifyCode = "notification_email.verify_code"
	NotificationEmailEventSubscriptionPurchaseSuccess = "subscription.purchase_success"
	NotificationEmailEventSubscriptionExpiryReminder  = "subscription.expiry_reminder"
	NotificationEmailEventBalanceLow                  = "balance.low"
	NotificationEmailEventBalanceRechargeSuccess      = "balance.recharge_success"
	NotificationEmailEventAccountQuotaAlert           = "account.quota_alert"
	NotificationEmailEventContentModerationViolation  = "content_moderation.violation_notice"
	NotificationEmailEventContentModerationDisabled   = "content_moderation.account_disabled"
	NotificationEmailEventCyberPolicyNotice           = "content_moderation.cyber_policy_notice"
	NotificationEmailEventOpsAlert                    = "ops.alert"
	NotificationEmailEventOpsScheduledReport          = "ops.scheduled_report"

	notificationEmailTemplateKeyPrefix    = "notification_email_template:"
	notificationEmailPreferenceKeyPrefix  = "notification_email_preference:"
	notificationEmailDeliveryKeyPrefix    = "notification_email_delivery:"
	notificationEmailLocaleUserKeyPrefix  = "notification_email_locale:user:"
	notificationEmailLocaleEmailKeyPrefix = "notification_email_locale:email:"
	notificationEmailUnsubscribeSecretKey = "notification_email_unsubscribe_secret"
	notificationEmailDefaultLocale        = "en"
	notificationEmailLocaleChinese        = "zh"
	notificationEmailMaxSubjectLength     = 200
	notificationEmailMaxHTMLLength        = 30000
	notificationEmailUnsubscribeTTL       = 365 * 24 * time.Hour
)

var (
	notificationEmailPlaceholderPattern = regexp.MustCompile(`{{\s*([a-zA-Z][a-zA-Z0-9_]*)\s*}}`)
	notificationEmailLocales            = []string{notificationEmailDefaultLocale, notificationEmailLocaleChinese}
	notificationEmailCommonPlaceholders = []string{"site_name", "recipient_name", "recipient_email"}
	// Keep summary values separate so admins can rearrange or omit individual metrics in the template.
	notificationEmailOpsSummaryPlaceholders = []string{
		"report_summary_display",
		"report_total_requests",
		"report_success_count",
		"report_sla_error_count",
		"report_business_limited_count",
		"report_sla",
		"report_error_rate",
		"report_upstream_error_rate",
		"report_upstream_error_count_excl_429_529",
		"report_upstream_429_count",
		"report_upstream_529_count",
		"report_latency_p50",
		"report_latency_p99",
		"report_ttft_p50",
		"report_ttft_p99",
		"report_tokens",
		"report_qps_current",
		"report_qps_peak",
		"report_qps_avg",
		"report_tps_current",
		"report_tps_peak",
		"report_tps_avg",
	}
)

type NotificationEmailService struct {
	settingRepo  SettingRepository
	emailService *EmailService
}

type NotificationEmailEventInfo struct {
	Event        string   `json:"event"`
	Label        string   `json:"label"`
	Description  string   `json:"description"`
	Category     string   `json:"category"`
	Optional     bool     `json:"optional"`
	Placeholders []string `json:"placeholders"`
}

type NotificationEmailTemplate struct {
	Event        string     `json:"event"`
	Locale       string     `json:"locale"`
	Subject      string     `json:"subject"`
	HTML         string     `json:"html"`
	IsCustom     bool       `json:"is_custom"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	Placeholders []string   `json:"placeholders"`
}

type NotificationEmailPreview struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

type NotificationEmailPreviewInput struct {
	Event     string            `json:"event"`
	Locale    string            `json:"locale"`
	Subject   string            `json:"subject"`
	HTML      string            `json:"html"`
	Variables map[string]string `json:"variables,omitempty"`
}

type NotificationEmailSendInput struct {
	Event            string
	Locale           string
	RecipientEmail   string
	RecipientName    string
	UserID           int64
	SourceType       string
	SourceID         string
	ReminderKey      string
	Variables        map[string]string
	RawHTMLVariables map[string]string
}

type NotificationEmailUnsubscribeResult struct {
	Event string `json:"event"`
	Email string `json:"email"`
	Done  bool   `json:"done"`
}

type notificationEmailStoredTemplate struct {
	Subject   string    `json:"subject"`
	HTML      string    `json:"html"`
	UpdatedAt time.Time `json:"updated_at"`
}

type notificationEmailOfficialTemplate struct {
	Subject string
	HTML    string
}

type notificationEmailTemplateError struct {
	Err error
}

func (e notificationEmailTemplateError) Error() string {
	return e.Err.Error()
}

func (e notificationEmailTemplateError) Unwrap() error {
	return e.Err
}

type notificationEmailConfigError struct {
	Err error
}

func (e notificationEmailConfigError) Error() string {
	return e.Err.Error()
}

func (e notificationEmailConfigError) Unwrap() error {
	return e.Err
}

type notificationEmailDeliveryError struct {
	Err error
}

func (e notificationEmailDeliveryError) Error() string {
	return e.Err.Error()
}

func (e notificationEmailDeliveryError) Unwrap() error {
	return e.Err
}

type notificationEmailUnsubscribeClaims struct {
	Email string `json:"email"`
	Event string `json:"event"`
	Exp   int64  `json:"exp"`
}

func NewNotificationEmailService(settingRepo SettingRepository, emailService *EmailService) *NotificationEmailService {
	svc := &NotificationEmailService{settingRepo: settingRepo, emailService: emailService}
	if emailService != nil {
		emailService.SetNotificationEmailService(svc)
	}
	return svc
}

func notificationEmailTemplateErr(err error) error {
	if err == nil {
		return nil
	}
	return notificationEmailTemplateError{Err: err}
}

func notificationEmailConfigErr(err error) error {
	if err == nil {
		return nil
	}
	return notificationEmailConfigError{Err: err}
}

func notificationEmailDeliveryErr(err error) error {
	if err == nil {
		return nil
	}
	return notificationEmailDeliveryError{Err: err}
}

func shouldFallbackNotificationEmail(err error) bool {
	if err == nil {
		return false
	}
	var templateErr notificationEmailTemplateError
	if errors.As(err, &templateErr) {
		return true
	}
	var configErr notificationEmailConfigError
	return errors.As(err, &configErr)
}

func isNotificationEmailDeliveryError(err error) bool {
	var deliveryErr notificationEmailDeliveryError
	return errors.As(err, &deliveryErr)
}

func (s *NotificationEmailService) ListEventInfos() []NotificationEmailEventInfo {
	infos := make([]NotificationEmailEventInfo, 0, len(notificationEmailEventDefinitions))
	for _, event := range notificationEmailEventOrder {
		info := notificationEmailEventDefinitions[event]
		info.Placeholders = append([]string(nil), info.Placeholders...)
		infos = append(infos, info)
	}
	return infos
}

func (s *NotificationEmailService) SupportedLocales() []string {
	return append([]string(nil), notificationEmailLocales...)
}

func (s *NotificationEmailService) ListTemplates(ctx context.Context) ([]NotificationEmailTemplate, error) {
	items := make([]NotificationEmailTemplate, 0, len(notificationEmailEventOrder)*len(notificationEmailLocales))
	for _, event := range notificationEmailEventOrder {
		for _, locale := range notificationEmailLocales {
			tmpl, err := s.GetTemplate(ctx, event, locale)
			if err != nil {
				return nil, err
			}
			items = append(items, tmpl)
		}
	}
	return items, nil
}

func (s *NotificationEmailService) GetTemplate(ctx context.Context, event, locale string) (NotificationEmailTemplate, error) {
	info, normalizedEvent, err := s.eventInfo(event)
	if err != nil {
		return NotificationEmailTemplate{}, err
	}
	normalizedLocale := normalizeNotificationLocale(locale)
	official, ok := notificationEmailOfficialTemplates[normalizedEvent][normalizedLocale]
	if !ok {
		return NotificationEmailTemplate{}, fmt.Errorf("official template not found for %s/%s", normalizedEvent, normalizedLocale)
	}

	tmpl := NotificationEmailTemplate{
		Event:        normalizedEvent,
		Locale:       normalizedLocale,
		Subject:      official.Subject,
		HTML:         official.HTML,
		Placeholders: append([]string(nil), info.Placeholders...),
	}

	raw, err := s.settingRepo.GetValue(ctx, notificationEmailTemplateKey(normalizedEvent, normalizedLocale))
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return tmpl, nil
		}
		return NotificationEmailTemplate{}, err
	}
	if strings.TrimSpace(raw) == "" {
		return tmpl, nil
	}

	var stored notificationEmailStoredTemplate
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return NotificationEmailTemplate{}, fmt.Errorf("decode email template override: %w", err)
	}
	if err := validateNotificationEmailTemplate(normalizedEvent, stored.Subject, stored.HTML); err != nil {
		return NotificationEmailTemplate{}, err
	}
	tmpl.Subject = stored.Subject
	tmpl.HTML = stored.HTML
	tmpl.IsCustom = true
	updatedAt := stored.UpdatedAt
	tmpl.UpdatedAt = &updatedAt
	return tmpl, nil
}

func (s *NotificationEmailService) UpdateTemplate(ctx context.Context, event, locale, subject, htmlBody string) (NotificationEmailTemplate, error) {
	_, normalizedEvent, err := s.eventInfo(event)
	if err != nil {
		return NotificationEmailTemplate{}, err
	}
	normalizedLocale := normalizeNotificationLocale(locale)
	if err := validateNotificationEmailTemplate(normalizedEvent, subject, htmlBody); err != nil {
		return NotificationEmailTemplate{}, err
	}
	stored := notificationEmailStoredTemplate{
		Subject:   strings.TrimSpace(subject),
		HTML:      htmlBody,
		UpdatedAt: time.Now().UTC(),
	}
	payload, err := json.Marshal(stored)
	if err != nil {
		return NotificationEmailTemplate{}, err
	}
	if err := s.settingRepo.Set(ctx, notificationEmailTemplateKey(normalizedEvent, normalizedLocale), string(payload)); err != nil {
		return NotificationEmailTemplate{}, err
	}
	return s.GetTemplate(ctx, normalizedEvent, normalizedLocale)
}

func (s *NotificationEmailService) RestoreOfficialTemplate(ctx context.Context, event, locale string) (NotificationEmailTemplate, error) {
	_, normalizedEvent, err := s.eventInfo(event)
	if err != nil {
		return NotificationEmailTemplate{}, err
	}
	normalizedLocale := normalizeNotificationLocale(locale)
	if err := s.settingRepo.Delete(ctx, notificationEmailTemplateKey(normalizedEvent, normalizedLocale)); err != nil && !errors.Is(err, ErrSettingNotFound) {
		return NotificationEmailTemplate{}, err
	}
	return s.GetTemplate(ctx, normalizedEvent, normalizedLocale)
}

func (s *NotificationEmailService) PreviewTemplate(ctx context.Context, input NotificationEmailPreviewInput) (NotificationEmailPreview, error) {
	_, normalizedEvent, err := s.eventInfo(input.Event)
	if err != nil {
		return NotificationEmailPreview{}, err
	}
	normalizedLocale := normalizeNotificationLocale(input.Locale)
	subject := input.Subject
	htmlBody := input.HTML
	if strings.TrimSpace(subject) == "" || strings.TrimSpace(htmlBody) == "" {
		tmpl, err := s.GetTemplate(ctx, normalizedEvent, normalizedLocale)
		if err != nil {
			return NotificationEmailPreview{}, err
		}
		if strings.TrimSpace(subject) == "" {
			subject = tmpl.Subject
		}
		if strings.TrimSpace(htmlBody) == "" {
			htmlBody = tmpl.HTML
		}
	}
	if err := validateNotificationEmailTemplate(normalizedEvent, subject, htmlBody); err != nil {
		return NotificationEmailPreview{}, err
	}
	variables := s.sampleVariables(ctx, normalizedEvent, normalizedLocale)
	for key, value := range input.Variables {
		variables[key] = value
	}
	return renderNotificationEmail(normalizedEvent, subject, htmlBody, variables, nil)
}

func (s *NotificationEmailService) Send(ctx context.Context, input NotificationEmailSendInput) error {
	info, normalizedEvent, err := s.eventInfo(input.Event)
	if err != nil {
		return notificationEmailTemplateErr(err)
	}
	recipient := strings.TrimSpace(input.RecipientEmail)
	if recipient == "" {
		return nil
	}
	if info.Optional {
		unsubscribed, err := s.IsUnsubscribed(ctx, recipient, normalizedEvent)
		if err != nil {
			return err
		}
		if unsubscribed {
			slog.Info("notification email suppressed by unsubscribe preference", "event", normalizedEvent, "recipient_hash", notificationEmailHash(recipient))
			return nil
		}
	}

	locale := normalizeNotificationLocale(input.Locale)
	if strings.TrimSpace(input.Locale) == "" {
		locale = s.ResolveRecipientLocale(ctx, input.UserID, recipient)
	}
	tmpl, err := s.GetTemplate(ctx, normalizedEvent, locale)
	if err != nil {
		return notificationEmailTemplateErr(err)
	}
	variables := s.runtimeVariables(ctx, normalizedEvent, locale, input)
	rendered, err := renderNotificationEmail(normalizedEvent, tmpl.Subject, tmpl.HTML, variables, input.RawHTMLVariables)
	if err != nil {
		return notificationEmailTemplateErr(err)
	}

	deliveryKey := notificationEmailDeliveryKey(normalizedEvent, input.SourceType, input.SourceID, recipient, input.ReminderKey)
	if deliveryKey != "" {
		sent, err := s.deliveryExists(ctx, deliveryKey, legacyNotificationEmailDeliveryKey(normalizedEvent, input.SourceType, input.SourceID, recipient, input.ReminderKey))
		if err != nil {
			return err
		}
		if sent {
			return nil
		}
	}

	if s.emailService == nil {
		return notificationEmailConfigErr(errors.New("email service is not configured"))
	}
	if err := s.emailService.SendEmail(ctx, recipient, rendered.Subject, rendered.HTML); err != nil {
		return notificationEmailDeliveryErr(err)
	}
	if deliveryKey != "" {
		if err := s.settingRepo.Set(ctx, deliveryKey, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func (s *NotificationEmailService) RememberRecipientLocale(ctx context.Context, userID int64, email, acceptLanguage string) {
	locale := normalizeNotificationLocale(acceptLanguage)
	if strings.TrimSpace(acceptLanguage) == "" || s == nil || s.settingRepo == nil {
		return
	}
	if userID > 0 {
		_ = s.settingRepo.Set(ctx, notificationEmailLocaleUserKeyPrefix+strconv.FormatInt(userID, 10), locale)
	}
	if emailHash := notificationEmailHash(email); emailHash != "" {
		_ = s.settingRepo.Set(ctx, notificationEmailLocaleEmailKeyPrefix+emailHash, locale)
	}
}

func (s *NotificationEmailService) ResolveRecipientLocale(ctx context.Context, userID int64, email string) string {
	if s == nil || s.settingRepo == nil {
		return notificationEmailDefaultLocale
	}
	if userID > 0 {
		if locale, err := s.settingRepo.GetValue(ctx, notificationEmailLocaleUserKeyPrefix+strconv.FormatInt(userID, 10)); err == nil && strings.TrimSpace(locale) != "" {
			return normalizeNotificationLocale(locale)
		}
	}
	if emailHash := notificationEmailHash(email); emailHash != "" {
		if locale, err := s.settingRepo.GetValue(ctx, notificationEmailLocaleEmailKeyPrefix+emailHash); err == nil && strings.TrimSpace(locale) != "" {
			return normalizeNotificationLocale(locale)
		}
	}
	return notificationEmailDefaultLocale
}

func (s *NotificationEmailService) IsUnsubscribed(ctx context.Context, email, event string) (bool, error) {
	info, normalizedEvent, err := s.eventInfo(event)
	if err != nil {
		return false, err
	}
	if !info.Optional {
		return false, nil
	}
	for _, key := range []string{notificationEmailPreferenceKey(normalizedEvent, email), legacyNotificationEmailPreferenceKey(normalizedEvent, email)} {
		if strings.TrimSpace(key) == "" {
			continue
		}
		value, err := s.settingRepo.GetValue(ctx, key)
		if err == nil {
			return strings.EqualFold(strings.TrimSpace(value), "unsubscribed"), nil
		}
		if !errors.Is(err, ErrSettingNotFound) {
			return false, err
		}
	}
	return false, nil
}

func (s *NotificationEmailService) Unsubscribe(ctx context.Context, token string) (NotificationEmailUnsubscribeResult, error) {
	claims, err := s.parseUnsubscribeToken(ctx, token)
	if err != nil {
		return NotificationEmailUnsubscribeResult{}, err
	}
	info, normalizedEvent, err := s.eventInfo(claims.Event)
	if err != nil {
		return NotificationEmailUnsubscribeResult{}, err
	}
	if !info.Optional {
		return NotificationEmailUnsubscribeResult{}, fmt.Errorf("%s is transactional and cannot be unsubscribed", normalizedEvent)
	}
	if err := s.settingRepo.Set(ctx, notificationEmailPreferenceKey(normalizedEvent, claims.Email), "unsubscribed"); err != nil {
		return NotificationEmailUnsubscribeResult{}, err
	}
	return NotificationEmailUnsubscribeResult{Event: normalizedEvent, Email: claims.Email, Done: true}, nil
}

func (s *NotificationEmailService) eventInfo(event string) (NotificationEmailEventInfo, string, error) {
	normalized := strings.ToLower(strings.TrimSpace(event))
	info, ok := notificationEmailEventDefinitions[normalized]
	if !ok {
		return NotificationEmailEventInfo{}, "", fmt.Errorf("unsupported email template event: %s", event)
	}
	return info, normalized, nil
}

func (s *NotificationEmailService) sampleVariables(ctx context.Context, event, locale string) map[string]string {
	info := notificationEmailEventDefinitions[event]
	variables := make(map[string]string, len(info.Placeholders))
	for key, value := range notificationEmailSampleVariables(locale) {
		variables[key] = value
	}
	variables["site_name"] = s.siteName(ctx)
	if variables["unsubscribe_url"] == "" && info.Optional {
		variables["unsubscribe_url"] = "https://example.com/unsubscribe"
	}
	return variables
}

func (s *NotificationEmailService) runtimeVariables(ctx context.Context, event, locale string, input NotificationEmailSendInput) map[string]string {
	variables := s.sampleVariables(ctx, event, locale)
	for key, value := range input.Variables {
		variables[key] = value
	}
	if event == NotificationEmailEventOpsScheduledReport {
		// Scheduled reports may be sent by integrations that only provide report_html.
		// Do not let preview sample values appear in a live email in that case.
		if _, ok := input.Variables["report_html"]; !ok {
			variables["report_html"] = ""
		}
		if _, ok := input.Variables["report_detail_display"]; !ok {
			// Keep legacy/custom templates useful when they only render report_html.
			variables["report_detail_display"] = "block"
		}
		hasSummaryValues := false
		for _, placeholder := range notificationEmailOpsSummaryPlaceholders {
			if _, ok := input.Variables[placeholder]; ok {
				if placeholder != "report_summary_display" {
					hasSummaryValues = true
				}
				continue
			}
			variables[placeholder] = "-"
		}
		if _, ok := input.Variables["report_summary_display"]; !ok {
			if hasSummaryValues {
				variables["report_summary_display"] = "block"
			} else {
				variables["report_summary_display"] = "none"
			}
		}
	}
	variables["site_name"] = s.siteName(ctx)
	variables["recipient_email"] = input.RecipientEmail
	if strings.TrimSpace(input.RecipientName) != "" {
		variables["recipient_name"] = input.RecipientName
	}
	if notificationEmailEventDefinitions[event].Optional {
		if unsubscribeURL, err := s.buildUnsubscribeURL(ctx, input.RecipientEmail, event); err == nil {
			variables["unsubscribe_url"] = unsubscribeURL
		}
	}
	return variables
}

func (s *NotificationEmailService) siteName(ctx context.Context) string {
	if s == nil || s.settingRepo == nil {
		return defaultSiteName
	}
	name, err := s.settingRepo.GetValue(ctx, SettingKeySiteName)
	if err != nil || strings.TrimSpace(name) == "" {
		return defaultSiteName
	}
	return strings.TrimSpace(name)
}

func (s *NotificationEmailService) baseURL(ctx context.Context) string {
	if s == nil || s.settingRepo == nil {
		return ""
	}
	for _, key := range []string{SettingKeyAPIBaseURL, SettingKeyFrontendURL} {
		value, err := s.settingRepo.GetValue(ctx, key)
		if err == nil && strings.TrimSpace(value) != "" {
			return strings.TrimRight(strings.TrimSpace(value), "/")
		}
	}
	return ""
}

func (s *NotificationEmailService) buildUnsubscribeURL(ctx context.Context, email, event string) (string, error) {
	token, err := s.createUnsubscribeToken(ctx, email, event)
	if err != nil {
		return "", err
	}
	path := "/api/v1/settings/email-unsubscribe?token=" + url.QueryEscape(token)
	baseURL := s.baseURL(ctx)
	if baseURL == "" {
		return path, nil
	}
	return baseURL + path, nil
}

func (s *NotificationEmailService) createUnsubscribeToken(ctx context.Context, email, event string) (string, error) {
	secret, err := s.unsubscribeSecret(ctx)
	if err != nil {
		return "", err
	}
	claims := notificationEmailUnsubscribeClaims{Email: strings.TrimSpace(email), Event: event, Exp: time.Now().Add(notificationEmailUnsubscribeTTL).Unix()}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signature := signNotificationEmailToken(secret, encodedPayload)
	return encodedPayload + "." + signature, nil
}

func (s *NotificationEmailService) parseUnsubscribeToken(ctx context.Context, token string) (notificationEmailUnsubscribeClaims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return notificationEmailUnsubscribeClaims{}, errors.New("invalid unsubscribe token")
	}
	secret, err := s.unsubscribeSecret(ctx)
	if err != nil {
		return notificationEmailUnsubscribeClaims{}, err
	}
	expected := signNotificationEmailToken(secret, parts[0])
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return notificationEmailUnsubscribeClaims{}, errors.New("invalid unsubscribe token signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return notificationEmailUnsubscribeClaims{}, errors.New("invalid unsubscribe token payload")
	}
	var claims notificationEmailUnsubscribeClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return notificationEmailUnsubscribeClaims{}, errors.New("invalid unsubscribe token payload")
	}
	if strings.TrimSpace(claims.Email) == "" || strings.TrimSpace(claims.Event) == "" {
		return notificationEmailUnsubscribeClaims{}, errors.New("invalid unsubscribe token claims")
	}
	if claims.Exp <= time.Now().Unix() {
		return notificationEmailUnsubscribeClaims{}, errors.New("unsubscribe token expired")
	}
	return claims, nil
}

func (s *NotificationEmailService) unsubscribeSecret(ctx context.Context) (string, error) {
	secret, err := s.settingRepo.GetValue(ctx, notificationEmailUnsubscribeSecretKey)
	if err == nil && strings.TrimSpace(secret) != "" {
		return strings.TrimSpace(secret), nil
	}
	if err != nil && !errors.Is(err, ErrSettingNotFound) {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	secret = base64.RawURLEncoding.EncodeToString(buf)
	if err := s.settingRepo.Set(ctx, notificationEmailUnsubscribeSecretKey, secret); err != nil {
		return "", err
	}
	return secret, nil
}

func (s *NotificationEmailService) deliveryExists(ctx context.Context, keys ...string) (bool, error) {
	for _, key := range keys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		_, err := s.settingRepo.GetValue(ctx, key)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, ErrSettingNotFound) {
			return false, err
		}
	}
	return false, nil
}

func validateNotificationEmailTemplate(event, subject, htmlBody string) error {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return errors.New("email subject cannot be empty")
	}
	if len([]rune(subject)) > notificationEmailMaxSubjectLength {
		return fmt.Errorf("email subject cannot exceed %d characters", notificationEmailMaxSubjectLength)
	}
	if strings.TrimSpace(htmlBody) == "" {
		return errors.New("email html cannot be empty")
	}
	if len([]byte(htmlBody)) > notificationEmailMaxHTMLLength {
		return fmt.Errorf("email html cannot exceed %d bytes", notificationEmailMaxHTMLLength)
	}
	allowed := notificationEmailAllowedPlaceholderSet(event)
	for _, placeholder := range notificationEmailPlaceholdersIn(subject + "\n" + htmlBody) {
		if _, ok := allowed[placeholder]; !ok {
			return fmt.Errorf("unsupported placeholder {{%s}} for event %s", placeholder, event)
		}
	}
	return nil
}

func renderNotificationEmail(event, subject, htmlBody string, variables map[string]string, rawHTMLVariables map[string]string) (NotificationEmailPreview, error) {
	if err := validateNotificationEmailTemplate(event, subject, htmlBody); err != nil {
		return NotificationEmailPreview{}, err
	}
	renderedSubject, err := renderNotificationEmailString(event, subject, variables, nil, false)
	if err != nil {
		return NotificationEmailPreview{}, err
	}
	renderedHTML, err := renderNotificationEmailString(event, htmlBody, variables, rawHTMLVariables, true)
	if err != nil {
		return NotificationEmailPreview{}, err
	}
	return NotificationEmailPreview{Subject: sanitizeEmailHeader(renderedSubject), HTML: renderedHTML}, nil
}

func renderNotificationEmailString(event, raw string, variables map[string]string, rawHTMLVariables map[string]string, escapeHTML bool) (string, error) {
	allowed := notificationEmailAllowedPlaceholderSet(event)
	var renderErr error
	rendered := notificationEmailPlaceholderPattern.ReplaceAllStringFunc(raw, func(match string) string {
		if renderErr != nil {
			return ""
		}
		parts := notificationEmailPlaceholderPattern.FindStringSubmatch(match)
		if len(parts) != 2 {
			return ""
		}
		name := parts[1]
		if _, ok := allowed[name]; !ok {
			renderErr = fmt.Errorf("unsupported placeholder {{%s}} for event %s", name, event)
			return ""
		}
		value := variables[name]
		if escapeHTML && notificationEmailRawHTMLAllowed(event, name) {
			if rawHTMLVariables != nil {
				if rawValue, ok := rawHTMLVariables[name]; ok {
					return rawValue
				}
			}
		}
		if strings.HasSuffix(name, "_url") && !isSafeNotificationEmailURL(value) {
			value = ""
		}
		if escapeHTML {
			return html.EscapeString(value)
		}
		return sanitizeEmailHeader(value)
	})
	if renderErr != nil {
		return "", renderErr
	}
	return rendered, nil
}

func notificationEmailRawHTMLAllowed(event, placeholder string) bool {
	return event == NotificationEmailEventOpsScheduledReport && placeholder == "report_html"
}

func notificationEmailAllowedPlaceholderSet(event string) map[string]struct{} {
	info := notificationEmailEventDefinitions[event]
	allowed := make(map[string]struct{}, len(info.Placeholders))
	for _, placeholder := range info.Placeholders {
		allowed[placeholder] = struct{}{}
	}
	return allowed
}

func notificationEmailPlaceholdersIn(raw string) []string {
	matches := notificationEmailPlaceholderPattern.FindAllStringSubmatch(raw, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) != 2 {
			continue
		}
		if _, exists := seen[match[1]]; exists {
			continue
		}
		seen[match[1]] = struct{}{}
		out = append(out, match[1])
	}
	return out
}

func normalizeNotificationLocale(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return notificationEmailDefaultLocale
	}
	for _, part := range strings.Split(trimmed, ",") {
		tag := strings.TrimSpace(strings.Split(part, ";")[0])
		if strings.HasPrefix(tag, "zh") || tag == "cn" {
			return notificationEmailLocaleChinese
		}
		if strings.HasPrefix(tag, "en") {
			return notificationEmailDefaultLocale
		}
	}
	return notificationEmailDefaultLocale
}

func notificationEmailTemplateKey(event, locale string) string {
	return notificationEmailTemplateKeyPrefix + event + ":" + locale
}

func notificationEmailPreferenceKey(event, email string) string {
	if strings.TrimSpace(event) == "" || strings.TrimSpace(email) == "" {
		return ""
	}
	identity := strings.TrimSpace(event) + "\x00" + strings.ToLower(strings.TrimSpace(email))
	return notificationEmailPreferenceKeyPrefix + "v2:" + notificationEmailHash(identity)
}

func legacyNotificationEmailPreferenceKey(event, email string) string {
	return notificationEmailPreferenceKeyPrefix + event + ":" + notificationEmailHash(email)
}

func notificationEmailDeliveryKey(event, sourceType, sourceID, recipient, reminderKey string) string {
	if strings.TrimSpace(sourceType) == "" || strings.TrimSpace(sourceID) == "" || strings.TrimSpace(recipient) == "" {
		return ""
	}
	identity := strings.Join([]string{
		strings.ToLower(strings.TrimSpace(event)),
		safeNotificationEmailKeyPart(sourceType),
		safeNotificationEmailKeyPart(sourceID),
		strings.ToLower(strings.TrimSpace(recipient)),
		safeNotificationEmailKeyPart(reminderKey),
	}, "\x00")
	return notificationEmailDeliveryKeyPrefix + "v2:" + notificationEmailHash(identity)
}

func legacyNotificationEmailDeliveryKey(event, sourceType, sourceID, recipient, reminderKey string) string {
	if strings.TrimSpace(sourceType) == "" || strings.TrimSpace(sourceID) == "" || strings.TrimSpace(recipient) == "" {
		return ""
	}
	parts := []string{notificationEmailDeliveryKeyPrefix, event, ":", safeNotificationEmailKeyPart(sourceType), ":", safeNotificationEmailKeyPart(sourceID), ":", notificationEmailHash(recipient)}
	if strings.TrimSpace(reminderKey) != "" {
		parts = append(parts, ":", safeNotificationEmailKeyPart(reminderKey))
	}
	return strings.Join(parts, "")
}

func notificationEmailHash(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

func safeNotificationEmailKeyPart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			_, _ = builder.WriteRune(r)
		} else {
			_, _ = builder.WriteRune('_')
		}
	}
	return builder.String()
}

func signNotificationEmailToken(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func isSafeNotificationEmailURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if parsed.IsAbs() {
		scheme := strings.ToLower(parsed.Scheme)
		return scheme == "http" || scheme == "https" || scheme == "mailto"
	}
	return strings.HasPrefix(trimmed, "/")
}

func notificationEmailSampleVariables(locale string) map[string]string {
	if normalizeNotificationLocale(locale) == notificationEmailLocaleChinese {
		variables := map[string]string{
			"site_name":           defaultSiteName,
			"recipient_name":      "张三",
			"recipient_email":     "user@example.com",
			"verification_code":   "123456",
			"expires_in_minutes":  "15",
			"reset_url":           "https://example.com/reset-password?token=preview",
			"subscription_group":  "Claude Pro",
			"subscription_days":   "30",
			"expiry_time":         "2026-06-18 12:00",
			"days_remaining":      "3",
			"current_balance":     "12.34",
			"threshold":           "20.00",
			"recharge_url":        "https://example.com/recharge",
			"recharge_amount":     "50.00",
			"order_id":            "1024",
			"unsubscribe_url":     "https://example.com/unsubscribe",
			"account_id":          "1001",
			"account_name":        "openai-main",
			"platform":            "openai",
			"quota_dimension":     "每日额度",
			"quota_used":          "80.00",
			"quota_limit":         "100.00",
			"quota_remaining":     "20.00",
			"quota_threshold":     "20%",
			"triggered_at":        "2026-05-20 12:00:00",
			"model":               "claude-sonnet-4-5",
			"group_name":          "默认分组",
			"upstream_message":    "请求命中上游网络安全策略，已被拦截。",
			"moderation_category": "violence",
			"moderation_score":    "0.982",
			"violation_count":     "2",
			"ban_threshold":       "3",
			"rule_name":           "错误率过高",
			"severity":            "critical",
			"alert_status":        "firing",
			"metric_type":         "error_rate",
			"operator":            ">=",
			"metric_value":        "12.50",
			"threshold_value":     "10.00",
			"alert_description":   "最近 10 分钟错误率超过阈值",
			"report_name":         "日报",
			"report_type":         "daily_summary",
			"report_start_time":   "2026-07-18T01:00:26Z",
			"report_end_time":     "2026-07-19T01:00:26Z",
			"report_html":         "<h2>日报</h2><p>请求量：2,374</p>",
		}
		addNotificationEmailOpsSummarySampleVariables(variables)
		return variables
	}
	variables := map[string]string{
		"site_name":           defaultSiteName,
		"recipient_name":      "Alex",
		"recipient_email":     "user@example.com",
		"verification_code":   "123456",
		"expires_in_minutes":  "15",
		"reset_url":           "https://example.com/reset-password?token=preview",
		"subscription_group":  "Claude Pro",
		"subscription_days":   "30",
		"expiry_time":         "2026-06-18 12:00",
		"days_remaining":      "3",
		"current_balance":     "12.34",
		"threshold":           "20.00",
		"recharge_url":        "https://example.com/recharge",
		"recharge_amount":     "50.00",
		"order_id":            "1024",
		"unsubscribe_url":     "https://example.com/unsubscribe",
		"account_id":          "1001",
		"account_name":        "openai-main",
		"platform":            "openai",
		"quota_dimension":     "Daily quota",
		"quota_used":          "80.00",
		"quota_limit":         "100.00",
		"quota_remaining":     "20.00",
		"quota_threshold":     "20%",
		"triggered_at":        "2026-05-20 12:00:00",
		"model":               "claude-sonnet-4-5",
		"group_name":          "Default group",
		"upstream_message":    "Request blocked by upstream cyber-security usage policy.",
		"moderation_category": "violence",
		"moderation_score":    "0.982",
		"violation_count":     "2",
		"ban_threshold":       "3",
		"rule_name":           "High error rate",
		"severity":            "critical",
		"alert_status":        "firing",
		"metric_type":         "error_rate",
		"operator":            ">=",
		"metric_value":        "12.50",
		"threshold_value":     "10.00",
		"alert_description":   "Error rate exceeded threshold in the last 10 minutes.",
		"report_name":         "Daily summary",
		"report_type":         "daily_summary",
		"report_start_time":   "2026-07-18T01:00:26Z",
		"report_end_time":     "2026-07-19T01:00:26Z",
		"report_html":         "<h2>Daily summary</h2><p>Requests: 2,374</p>",
	}
	addNotificationEmailOpsSummarySampleVariables(variables)
	return variables
}

func addNotificationEmailOpsSummarySampleVariables(variables map[string]string) {
	variables["report_summary_display"] = "block"
	variables["report_detail_display"] = "none"
	variables["report_total_requests"] = "2,374"
	variables["report_success_count"] = "1,451"
	variables["report_sla_error_count"] = "2"
	variables["report_business_limited_count"] = "921"
	variables["report_sla"] = "99.86%"
	variables["report_error_rate"] = "0.14%"
	variables["report_upstream_error_rate"] = "0.28%"
	variables["report_upstream_error_count_excl_429_529"] = "4"
	variables["report_upstream_429_count"] = "0"
	variables["report_upstream_529_count"] = "0"
	variables["report_latency_p50"] = "8,231 ms"
	variables["report_latency_p99"] = "151,260 ms"
	variables["report_ttft_p50"] = "1,674 ms"
	variables["report_ttft_p99"] = "11,222 ms"
	variables["report_tokens"] = "121,550,190"
	variables["report_qps_current"] = "0.0"
	variables["report_qps_peak"] = "1.2"
	variables["report_qps_avg"] = "0.0"
	variables["report_tps_current"] = "0.0"
	variables["report_tps_peak"] = "133421.2"
	variables["report_tps_avg"] = "1406.8"
}

var notificationEmailEventOrder = []string{
	NotificationEmailEventAuthVerifyCode,
	NotificationEmailEventAuthPasswordReset,
	NotificationEmailEventNotificationEmailVerifyCode,
	NotificationEmailEventSubscriptionPurchaseSuccess,
	NotificationEmailEventSubscriptionExpiryReminder,
	NotificationEmailEventBalanceLow,
	NotificationEmailEventBalanceRechargeSuccess,
	NotificationEmailEventAccountQuotaAlert,
	NotificationEmailEventContentModerationViolation,
	NotificationEmailEventContentModerationDisabled,
	NotificationEmailEventCyberPolicyNotice,
	NotificationEmailEventOpsAlert,
	NotificationEmailEventOpsScheduledReport,
}

var notificationEmailEventDefinitions = map[string]NotificationEmailEventInfo{
	NotificationEmailEventAuthVerifyCode: {
		Event:        NotificationEmailEventAuthVerifyCode,
		Label:        "Email verification code",
		Description:  "Sent for registration, email binding, OAuth pending email, and TOTP verification flows.",
		Category:     "auth",
		Optional:     false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "verification_code", "expires_in_minutes"),
	},
	NotificationEmailEventAuthPasswordReset: {
		Event:        NotificationEmailEventAuthPasswordReset,
		Label:        "Password reset",
		Description:  "Sent when a user requests a password reset link.",
		Category:     "auth",
		Optional:     false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "reset_url", "expires_in_minutes"),
	},
	NotificationEmailEventNotificationEmailVerifyCode: {
		Event:        NotificationEmailEventNotificationEmailVerifyCode,
		Label:        "Notification email verification code",
		Description:  "Sent when a user verifies an extra notification email address.",
		Category:     "auth",
		Optional:     false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "verification_code", "expires_in_minutes"),
	},
	NotificationEmailEventSubscriptionPurchaseSuccess: {
		Event:        NotificationEmailEventSubscriptionPurchaseSuccess,
		Label:        "Subscription purchase success",
		Description:  "Sent after a subscription purchase is fulfilled.",
		Category:     "subscription",
		Optional:     false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "subscription_group", "subscription_days", "expiry_time", "order_id"),
	},
	NotificationEmailEventSubscriptionExpiryReminder: {
		Event:        NotificationEmailEventSubscriptionExpiryReminder,
		Label:        "Subscription expiry reminder",
		Description:  "Optional reminder sent before an active subscription expires.",
		Category:     "subscription",
		Optional:     true,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "subscription_group", "expiry_time", "days_remaining", "unsubscribe_url"),
	},
	NotificationEmailEventBalanceLow: {
		Event:        NotificationEmailEventBalanceLow,
		Label:        "Low balance alert",
		Description:  "Optional alert sent when balance crosses the configured low-balance threshold.",
		Category:     "billing",
		Optional:     true,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "current_balance", "threshold", "recharge_url", "unsubscribe_url"),
	},
	NotificationEmailEventBalanceRechargeSuccess: {
		Event:        NotificationEmailEventBalanceRechargeSuccess,
		Label:        "Balance recharge success",
		Description:  "Sent after a balance recharge order is fulfilled.",
		Category:     "billing",
		Optional:     false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...), "recharge_amount", "current_balance", "order_id"),
	},
	NotificationEmailEventAccountQuotaAlert: {
		Event:       NotificationEmailEventAccountQuotaAlert,
		Label:       "Account quota alert",
		Description: "Sent to configured admin notification emails when an upstream account quota threshold is crossed.",
		Category:    "admin",
		Optional:    false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...),
			"account_id", "account_name", "platform", "quota_dimension", "quota_used", "quota_limit", "quota_remaining", "quota_threshold"),
	},
	NotificationEmailEventContentModerationViolation: {
		Event:       NotificationEmailEventContentModerationViolation,
		Label:       "Risk control violation notice",
		Description: "Sent to users when a request triggers content moderation/risk control rules.",
		Category:    "risk_control",
		Optional:    false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...),
			"triggered_at", "group_name", "moderation_category", "moderation_score", "violation_count", "ban_threshold"),
	},
	NotificationEmailEventContentModerationDisabled: {
		Event:       NotificationEmailEventContentModerationDisabled,
		Label:       "Risk control account disabled",
		Description: "Sent to users when content moderation automatically disables their account.",
		Category:    "risk_control",
		Optional:    false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...),
			"triggered_at", "group_name", "moderation_category", "moderation_score", "violation_count", "ban_threshold"),
	},
	NotificationEmailEventCyberPolicyNotice: {
		Event:       NotificationEmailEventCyberPolicyNotice,
		Label:       "Cyber policy notice",
		Description: "Sent to users when an upstream request is blocked by cyber-security policy (cyber_policy).",
		Category:    "risk_control",
		Optional:    false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...),
			"triggered_at", "model", "group_name", "upstream_message"),
	},
	NotificationEmailEventOpsAlert: {
		Event:       NotificationEmailEventOpsAlert,
		Label:       "Ops alert",
		Description: "Sent to configured operations recipients when an ops alert rule fires.",
		Category:    "ops",
		Optional:    false,
		Placeholders: append(append([]string{}, notificationEmailCommonPlaceholders...),
			"rule_name", "severity", "alert_status", "metric_type", "operator", "metric_value", "threshold_value", "triggered_at", "alert_description"),
	},
	NotificationEmailEventOpsScheduledReport: {
		Event:       NotificationEmailEventOpsScheduledReport,
		Label:       "Ops scheduled report",
		Description: "Sent to configured operations recipients for scheduled daily/weekly/error/account-health reports.",
		Category:    "ops",
		Optional:    false,
		Placeholders: append(
			append(
				append([]string{}, notificationEmailCommonPlaceholders...),
				"report_name", "report_type", "report_start_time", "report_end_time",
			),
			append(append([]string{}, notificationEmailOpsSummaryPlaceholders...), "report_detail_display", "report_html")...,
		),
	},
}

var notificationEmailOfficialTemplates = map[string]map[string]notificationEmailOfficialTemplate{
	NotificationEmailEventAuthVerifyCode: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Verification code",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:     notificationEmailDefaultLocale,
				Tag:        "SECURITY",
				Align:      "center",
				Title:      "Verification code",
				Lead:       "Hi {{recipient_name}}, enter the code below to continue",
				Body:       notificationEmailOTPBox("{{verification_code}}", "Expires in {{expires_in_minutes}} minutes · Single use only"),
				FooterNote: "If you didn't request this code, you can safely ignore this email.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 邮箱验证码",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:     notificationEmailLocaleChinese,
				Tag:        "安全验证",
				Align:      "center",
				Title:      "邮箱验证码",
				Lead:       "{{recipient_name}}，请在页面中输入以下验证码完成验证",
				Body:       notificationEmailOTPBox("{{verification_code}}", "有效期 {{expires_in_minutes}} 分钟 · 仅限单次使用"),
				FooterNote: "如非本人操作，请忽略此邮件。",
			}),
		},
	},
	NotificationEmailEventAuthPasswordReset: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Password reset request",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale: notificationEmailDefaultLocale,
				Tag:    "SECURITY",
				Align:  "center",
				Title:  "Reset your password",
				Lead:   "Hi {{recipient_name}}, click below to set a new password. Valid for {{expires_in_minutes}} minutes.",
				Body: notificationEmailButton("Reset password", "{{reset_url}}", 4) +
					notificationEmailMonoBox("Or copy and paste this URL into your browser", "{{reset_url}}", true),
				FooterNote: "If you didn't request this, your password will remain unchanged.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 重置登录密码",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale: notificationEmailLocaleChinese,
				Tag:    "账号安全",
				Align:  "center",
				Title:  "重置登录密码",
				Lead:   "{{recipient_name}}，请点击下方按钮设置新密码，链接 {{expires_in_minutes}} 分钟内有效",
				Body: notificationEmailButton("重置密码", "{{reset_url}}", 4) +
					notificationEmailMonoBox("如按钮无法点击，请复制以下链接至浏览器打开", "{{reset_url}}", true),
				FooterNote: "如非本人发起，请忽略此邮件，您的密码不会变更。",
			}),
		},
	},
	NotificationEmailEventNotificationEmailVerifyCode: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Verify notification email",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:     notificationEmailDefaultLocale,
				Tag:        "NOTIFICATIONS",
				Align:      "center",
				Title:      "Verify notification email",
				Lead:       "Hi {{recipient_name}}, enter this code to confirm your extra notification email",
				Body:       notificationEmailOTPBox("{{verification_code}}", "Expires in {{expires_in_minutes}} minutes · Single use only"),
				FooterNote: "If you didn't request this, you can safely ignore this email.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 通知邮箱验证码",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:     notificationEmailLocaleChinese,
				Tag:        "通知设置",
				Align:      "center",
				Title:      "验证备用通知邮箱",
				Lead:       "{{recipient_name}}，请输入以下验证码以完成备用邮箱绑定",
				Body:       notificationEmailOTPBox("{{verification_code}}", "有效期 {{expires_in_minutes}} 分钟 · 仅限单次使用"),
				FooterNote: "如非本人操作，请忽略此邮件。",
			}),
		},
	},
	NotificationEmailEventSubscriptionPurchaseSuccess: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Subscription activated · {{subscription_group}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "ACTIVE",
				TagTone: "good",
				Title:   "Subscription activated",
				Lead:    "Hi {{recipient_name}}, your subscription is now active:",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Plan", Value: "{{subscription_group}}", Emphasis: true},
					{Label: "Duration", Value: "{{subscription_days}} days", Mono: true},
					{Label: "Expires at", Value: "{{expiry_time}}", Mono: true},
					{Label: "Order ID", Value: "{{order_id}}", Mono: true},
				}),
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 订阅已开通 · {{subscription_group}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "已生效",
				TagTone: "good",
				Title:   "订阅开通成功",
				Lead:    "{{recipient_name}}，您的订阅权益已即时生效，详情如下：",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "订阅套餐", Value: "{{subscription_group}}", Emphasis: true},
					{Label: "有效时长", Value: "{{subscription_days}} 天", Mono: true},
					{Label: "到期时间", Value: "{{expiry_time}}", Mono: true},
					{Label: "订单编号", Value: "{{order_id}}", Mono: true},
				}),
			}),
		},
	},
	NotificationEmailEventSubscriptionExpiryReminder: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Subscription expires in {{days_remaining}} day(s)",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:      notificationEmailDefaultLocale,
				Tag:         "REMINDER",
				TagTone:     "warn",
				Title:       "Subscription expiring soon",
				Lead:        "Hi {{recipient_name}}, please renew before expiration to avoid interruption.",
				Unsubscribe: true,
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Plan", Value: "{{subscription_group}}"},
					{Label: "Remaining", Value: "{{days_remaining}} day(s)", Mono: true, Tone: "warn", Emphasis: true},
					{Label: "Expires at", Value: "{{expiry_time}}", Mono: true},
				}),
				FooterNote: "If you have already renewed, you can safely ignore this notice.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 订阅将在 {{days_remaining}} 天后到期",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:      notificationEmailLocaleChinese,
				Tag:         "到期提醒",
				TagTone:     "warn",
				Title:       "订阅即将到期",
				Lead:        "{{recipient_name}}，为避免影响正常调用，建议在到期前完成续费。",
				Unsubscribe: true,
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "订阅套餐", Value: "{{subscription_group}}"},
					{Label: "剩余时长", Value: "{{days_remaining}} 天", Mono: true, Tone: "warn", Emphasis: true},
					{Label: "到期时间", Value: "{{expiry_time}}", Mono: true},
				}),
				FooterNote: "如近期已完成续费，请忽略此提醒。",
			}),
		},
	},
	NotificationEmailEventBalanceLow: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Low balance alert",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:      notificationEmailDefaultLocale,
				Tag:         "BILLING",
				TagTone:     "warn",
				Title:       "Low balance alert",
				Lead:        "Hi {{recipient_name}}, your balance dropped below your configured alert threshold.",
				Unsubscribe: true,
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Current balance", Value: "${{current_balance}}", Mono: true, Tone: "danger", Emphasis: true},
					{Label: "Alert threshold", Value: "${{threshold}}", Mono: true},
				}) + notificationEmailButton("Recharge now", "{{recharge_url}}", 18),
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 账户余额不足提醒",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:      notificationEmailLocaleChinese,
				Tag:         "余额提醒",
				TagTone:     "warn",
				Title:       "账户余额偏低",
				Lead:        "{{recipient_name}}，您的可用余额已低于预警阈值，请及时充值以免服务中断。",
				Unsubscribe: true,
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "当前余额", Value: "${{current_balance}}", Mono: true, Tone: "danger", Emphasis: true},
					{Label: "预警阈值", Value: "${{threshold}}", Mono: true},
				}) + notificationEmailButton("前往充值", "{{recharge_url}}", 18),
			}),
		},
	},
	NotificationEmailEventBalanceRechargeSuccess: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Balance recharge confirmed · ${{recharge_amount}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "CONFIRMED",
				TagTone: "good",
				Title:   "Balance recharge completed",
				Lead:    "Hi {{recipient_name}}, your payment has been credited to your account:",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Amount added", Value: "+${{recharge_amount}}", Mono: true, Tone: "good", Emphasis: true},
					{Label: "Current balance", Value: "${{current_balance}}", Mono: true},
					{Label: "Order ID", Value: "{{order_id}}", Mono: true},
				}),
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 余额充值到账 · ${{recharge_amount}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "已入账",
				TagTone: "good",
				Title:   "余额充值成功",
				Lead:    "{{recipient_name}}，您的充值已实时计入账户余额：",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "入账金额", Value: "+${{recharge_amount}}", Mono: true, Tone: "good", Emphasis: true},
					{Label: "当前余额", Value: "${{current_balance}}", Mono: true},
					{Label: "订单编号", Value: "{{order_id}}", Mono: true},
				}),
			}),
		},
	},
	NotificationEmailEventAccountQuotaAlert: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Account quota alert · {{account_name}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "QUOTA ALERT",
				TagTone: "danger",
				Title:   "Upstream quota threshold crossed",
				Lead:    "Account {{account_name}} crossed its configured quota alert threshold.",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Account / ID", Value: "{{account_name}} (#{{account_id}})", Mono: true},
					{Label: "Platform", Value: "{{platform}} · {{quota_dimension}}"},
					{Label: "Used / Limit", Value: "{{quota_used}} / {{quota_limit}}", Mono: true},
					{Label: "Remaining", Value: "{{quota_remaining}}", Mono: true, Tone: "danger", Emphasis: true},
					{Label: "Threshold", Value: "{{quota_threshold}}", Mono: true},
				}),
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 账号限额告警 · {{account_name}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "配额告警",
				TagTone: "danger",
				Title:   "上游账号触发额度阈值",
				Lead:    "上游账号 {{account_name}} 已达到预警线，请关注调度池余量。",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "账号 / ID", Value: "{{account_name}} (#{{account_id}})", Mono: true},
					{Label: "平台 / 维度", Value: "{{platform}} · {{quota_dimension}}"},
					{Label: "已用 / 限额", Value: "{{quota_used}} / {{quota_limit}}", Mono: true},
					{Label: "剩余额度", Value: "{{quota_remaining}}", Mono: true, Tone: "danger", Emphasis: true},
					{Label: "告警阈值", Value: "{{quota_threshold}}", Mono: true},
				}),
			}),
		},
	},
	NotificationEmailEventContentModerationViolation: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Risk control notice",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "RISK CONTROL",
				TagTone: "warn",
				Title:   "Content moderation notice",
				Lead:    "Hi {{recipient_name}}, your API request triggered platform moderation policy:",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Triggered at", Value: "{{triggered_at}}", Mono: true},
					{Label: "Group", Value: "{{group_name}}"},
					{Label: "Category / Score", Value: "{{moderation_category}} / {{moderation_score}}", Mono: true},
					{Label: "Violations", Value: "{{violation_count}} / {{ban_threshold}}", Mono: true, Tone: "warn", Emphasis: true},
				}),
				FooterNote: "Please review your request content to avoid automatic account suspension.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 账户风控提醒",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "风控提醒",
				TagTone: "warn",
				Title:   "请求触发内容审计规则",
				Lead:    "{{recipient_name}}，您的 API 请求命中平台风控策略，详情如下：",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "触发时间", Value: "{{triggered_at}}", Mono: true},
					{Label: "所属分组", Value: "{{group_name}}"},
					{Label: "类别 / 分数", Value: "{{moderation_category}} / {{moderation_score}}", Mono: true},
					{Label: "累计触发", Value: "{{violation_count}} / {{ban_threshold}} 次", Mono: true, Tone: "warn", Emphasis: true},
				}),
				FooterNote: "请核查请求内容，累计达到阈值后系统将自动禁用账户。",
			}),
		},
	},
	NotificationEmailEventContentModerationDisabled: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Account disabled by risk control",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "DISABLED",
				TagTone: "danger",
				Title:   "Account disabled",
				Lead:    "Hi {{recipient_name}}, your account has been disabled after repeated policy triggers.",
				Body: notificationEmailSlimAlert("Account is currently disabled. All API requests will be rejected.") +
					notificationEmailKVTable([]notificationEmailKVRow{
						{Label: "Disabled at", Value: "{{triggered_at}}", Mono: true},
						{Label: "Group", Value: "{{group_name}}"},
						{Label: "Category / Score", Value: "{{moderation_category}} / {{moderation_score}}", Mono: true},
						{Label: "Violations", Value: "{{violation_count}} / {{ban_threshold}}", Mono: true, Tone: "danger"},
					}),
				FooterNote: "Please contact the administrator if you wish to appeal or restore access.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 账户已被自动禁用",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "已禁用",
				TagTone: "danger",
				Title:   "账户已被自动禁用",
				Lead:    "{{recipient_name}}，您的账户因多次触发风控规则已被自动暂停。",
				Body: notificationEmailSlimAlert("当前账户处于禁用状态，所有 API 请求将被拒绝。") +
					notificationEmailKVTable([]notificationEmailKVRow{
						{Label: "禁用时间", Value: "{{triggered_at}}", Mono: true},
						{Label: "所属分组", Value: "{{group_name}}"},
						{Label: "类别 / 分数", Value: "{{moderation_category}} / {{moderation_score}}", Mono: true},
						{Label: "累计触发", Value: "{{violation_count}} / {{ban_threshold}} 次", Mono: true, Tone: "danger"},
					}),
				FooterNote: "如需申诉或恢复权限，请联系平台管理员处理。",
			}),
		},
	},
	NotificationEmailEventCyberPolicyNotice: {
		notificationEmailDefaultLocale: {
			Subject: "[{{site_name}}] Cyber-security policy notice",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "POLICY BLOCK",
				TagTone: "danger",
				Title:   "Blocked by cyber-security policy",
				Lead:    "Hi {{recipient_name}}, your request was blocked by the upstream provider's safety policy.",
				Body: notificationEmailKVTableFixed([]notificationEmailKVRow{
					{Label: "Triggered at", Value: "{{triggered_at}}", Mono: true},
					{Label: "Model", Value: "{{model}}", Mono: true},
					{Label: "Group", Value: "{{group_name}}"},
				}) + notificationEmailMonoBox("Upstream message", "{{upstream_message}}", false),
				FooterNote: "If you believe this is a mistake, rephrase your request or apply for authorized access.",
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[{{site_name}}] 网络安全策略拦截提醒",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "策略拦截",
				TagTone: "danger",
				Title:   "请求被网络安全策略拦截",
				Lead:    "{{recipient_name}}，您的请求被上游服务商的网络安全策略（cyber policy）拦截。",
				Body: notificationEmailKVTableFixed([]notificationEmailKVRow{
					{Label: "触发时间", Value: "{{triggered_at}}", Mono: true},
					{Label: "调用模型", Value: "{{model}}", Mono: true},
					{Label: "所属分组", Value: "{{group_name}}"},
				}) + notificationEmailMonoBox("上游说明", "{{upstream_message}}", false),
				FooterNote: "如系误判，请调整请求措辞后重试或申请授权安全访问权限。",
			}),
		},
	},
	NotificationEmailEventOpsAlert: {
		notificationEmailDefaultLocale: {
			Subject: "[Ops Alert][{{severity}}] {{rule_name}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailDefaultLocale,
				Tag:     "OPS · {{severity}}",
				TagTone: "danger",
				Title:   "{{rule_name}}",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "Status", Value: "{{alert_status}} ({{severity}})", Mono: true, Tone: "danger"},
					{Label: "Metric", Value: "{{metric_type}} {{operator}} {{metric_value}}", Mono: true, Emphasis: true},
					{Label: "Threshold", Value: "{{threshold_value}}", Mono: true},
					{Label: "Fired at", Value: "{{triggered_at}}", Mono: true},
				}) + notificationEmailMonoBox("Description", "{{alert_description}}", false),
			}),
		},
		notificationEmailLocaleChinese: {
			Subject: "[运维告警][{{severity}}] {{rule_name}}",
			HTML: notificationEmailShell(notificationEmailShellOpts{
				Locale:  notificationEmailLocaleChinese,
				Tag:     "OPS · {{severity}}",
				TagTone: "danger",
				Title:   "{{rule_name}}",
				Body: notificationEmailKVTable([]notificationEmailKVRow{
					{Label: "告警状态", Value: "{{alert_status}} ({{severity}})", Mono: true, Tone: "danger"},
					{Label: "触发指标", Value: "{{metric_type}} {{operator}} {{metric_value}}", Mono: true, Emphasis: true},
					{Label: "告警阈值", Value: "{{threshold_value}}", Mono: true},
					{Label: "触发时间", Value: "{{triggered_at}}", Mono: true},
				}) + notificationEmailMonoBox("说明", "{{alert_description}}", false),
			}),
		},
	},
	NotificationEmailEventOpsScheduledReport: {
		notificationEmailDefaultLocale: {
			Subject: "[Ops Report] {{report_name}}",
			HTML:    notificationEmailOpsScheduledReportTemplate(notificationEmailDefaultLocale),
		},
		notificationEmailLocaleChinese: {
			Subject: "[运维报表] {{report_name}}",
			HTML:    notificationEmailOpsScheduledReportTemplate(notificationEmailLocaleChinese),
		},
	},
}

type notificationEmailShellOpts struct {
	Locale      string
	Tag         string
	TagTone     string
	Align       string
	IconHTML    string
	Title       string
	Lead        string
	Body        string
	FooterNote  string
	Unsubscribe bool
	MaxWidth    int
}

type notificationEmailKVRow struct {
	Label    string
	Value    string
	Mono     bool
	Tone     string
	Emphasis bool
}

const notificationEmailFontStack = "-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif"

func notificationEmailToneStyle(tone string) (textColor, dotColor string) {
	switch tone {
	case "good":
		return "#00A870", "#00A870"
	case "warn":
		return "#D97706", "#F59E0B"
	case "danger":
		return "#D93025", "#EF4444"
	default:
		return "#64748B", ""
	}
}

func notificationEmailShell(opts notificationEmailShellOpts) string {
	isZh := normalizeNotificationLocale(opts.Locale) == notificationEmailLocaleChinese
	lang := "en"
	autoText := "Sent automatically by {{site_name}} · Do not reply"
	unsubPart := ""
	if isZh {
		lang = "zh-CN"
		autoText = "此邮件由 {{site_name}} 自动发送，请勿回复"
	}
	if opts.Unsubscribe {
		if isZh {
			unsubPart = ` &nbsp;·&nbsp; <a href="{{unsubscribe_url}}" style="color:#64748B;text-decoration:underline;text-underline-offset:2px;">退订提醒</a>`
		} else {
			unsubPart = ` &nbsp;·&nbsp; <a href="{{unsubscribe_url}}" style="color:#64748B;text-decoration:underline;text-underline-offset:2px;">Unsubscribe</a>`
		}
	}

	align := opts.Align
	if align == "" {
		align = "left"
	}
	bodyPad := "22px 24px 24px"
	if align == "center" {
		bodyPad = "24px 24px 24px"
	}
	maxWidth := opts.MaxWidth
	if maxWidth <= 0 {
		maxWidth = 500
	}

	tagColor, dotColor := notificationEmailToneStyle(opts.TagTone)
	dotHTML := ""
	if dotColor != "" {
		dotHTML = fmt.Sprintf(`<span style="display:inline-block;width:5px;height:5px;border-radius:50%%;background-color:%s;vertical-align:1px;margin-right:6px;"></span>`, dotColor)
	}
	leadHTML := ""
	if opts.Lead != "" {
		leadHTML = fmt.Sprintf(`<p style="margin:7px 0 0;font-size:13px;line-height:1.65;color:#555E6D;">%s</p>`, opts.Lead)
	}
	footerNoteHTML := ""
	if opts.FooterNote != "" {
		footerNoteHTML = fmt.Sprintf(`<p style="margin:16px 0 0;font-size:12px;line-height:1.6;color:#7B8594;">%s</p>`, opts.FooterNote)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <style>
    body { margin: 0; padding: 0; background-color: #F5F7FA; color: #1F2937; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif; -webkit-font-smoothing: antialiased; }
    a { color: #006EFF; }
    .report-detail { margin-top: 14px; }
    .report-detail:empty { display: none; }
    @media only screen and (max-width: 540px) {
      .wrap { padding: 14px 8px !important; }
      .hdr-px { padding-left: 18px !important; padding-right: 18px !important; }
      .body-px { padding: 20px 18px !important; }
      .otp-num { font-size: 26px !important; letter-spacing: 0.2em !important; padding-left: 0.2em !important; }
      .stat-td { display: inline-block !important; width: 50%% !important; box-sizing: border-box !important; border-right: 0 !important; border-bottom: 1px solid #E8EDF3 !important; }
    }
  </style>
</head>
<body style="margin:0;padding:0;background-color:#F5F7FA;color:#1F2937;font-family:%s;">
  <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F5F7FA;">
    <tr>
      <td align="center" class="wrap" style="padding:28px 12px;">
        <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="max-width:%dpx;background-color:#FFFFFF;border:1px solid #E5EAF0;border-radius:8px;overflow:hidden;box-shadow:0 4px 16px -6px rgba(15,23,42,0.06);">
          <tr>
            <td class="hdr-px" style="padding:14px 24px;border-bottom:1px solid #EEF2F6;">
              <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">
                <tr>
                  <td align="left" style="vertical-align:middle;font-size:14px;font-weight:700;line-height:20px;letter-spacing:-0.01em;color:#111827;">{{site_name}}</td>
                  <td align="right" style="vertical-align:middle;font-size:12px;font-weight:500;line-height:20px;color:%s;white-space:nowrap;">%s%s</td>
                </tr>
              </table>
            </td>
          </tr>
          <tr>
            <td align="%s" class="body-px" style="padding:%s;text-align:%s;font-size:13px;line-height:1.65;color:#374151;">
              %s
              <h1 style="margin:0;font-size:18px;font-weight:600;line-height:1.38;letter-spacing:-0.015em;color:#111827;">%s</h1>
              %s
              <div style="margin-top:18px;">%s</div>
              %s
            </td>
          </tr>
          <tr>
            <td align="center" class="hdr-px" style="padding:12px 24px;background-color:#F9FBFD;border-top:1px solid #EEF2F6;text-align:center;font-size:12px;line-height:1.5;color:#94A0B0;">
              %s%s
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, lang, notificationEmailFontStack, maxWidth, tagColor, dotHTML, opts.Tag, align, bodyPad, align, opts.IconHTML, opts.Title, leadHTML, opts.Body, footerNoteHTML, autoText, unsubPart)
}

func notificationEmailOTPBox(codePlaceholder, expiryHint string) string {
	return fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="background-color:#F5F9FF;border:1px solid #DCE8FA;border-radius:6px;">
  <tr>
    <td align="center" style="padding:18px 16px 16px;text-align:center;">
      <div class="otp-num" style="font-size:30px;font-weight:700;letter-spacing:0.24em;padding-left:0.24em;font-variant-numeric:tabular-nums;color:#006EFF;line-height:1.25;">%s</div>
      <div style="margin-top:7px;font-size:12px;color:#64748B;line-height:1.45;">%s</div>
    </td>
  </tr>
</table>`, codePlaceholder, expiryHint)
}

func notificationEmailButton(label, href string, marginTop int) string {
	return fmt.Sprintf(`<table role="presentation" cellpadding="0" cellspacing="0" border="0" align="center" style="margin:%dpx auto 0;">
  <tr>
    <td align="center" style="background-color:#006EFF;border-radius:6px;">
      <a href="%s" target="_blank" style="display:inline-block;padding:10px 26px;font-size:13px;font-weight:500;color:#FFFFFF;text-decoration:none;">%s</a>
    </td>
  </tr>
</table>`, marginTop, href, label)
}

func notificationEmailKVTable(rows []notificationEmailKVRow) string {
	return buildNotificationEmailKVTable(rows, false)
}

func notificationEmailKVTableFixed(rows []notificationEmailKVRow) string {
	return buildNotificationEmailKVTable(rows, true)
}

func buildNotificationEmailKVTable(rows []notificationEmailKVRow, fixedLayout bool) string {
	var b strings.Builder
	tableStyle := "border-collapse:collapse;"
	if fixedLayout {
		tableStyle = "border-collapse:collapse;table-layout:fixed;"
	}
	_, _ = b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="` + tableStyle + `">`)
	for i, r := range rows {
		top := ""
		if i == 0 {
			top = "border-top:1px solid #E5EAF0;"
		}
		bot := "border-bottom:1px solid #EEF2F6;"
		if i == len(rows)-1 {
			bot = "border-bottom:1px solid #E5EAF0;"
		}
		fg := "#111827"
		switch r.Tone {
		case "danger":
			fg = "#D93025"
		case "good":
			fg = "#00A870"
		case "warn":
			fg = "#D97706"
		}
		weightStyle := "font-size:13px;font-weight:500;"
		if r.Emphasis {
			weightStyle = "font-size:13px;font-weight:600;"
		}
		numStyle := ""
		if r.Mono {
			numStyle = "font-variant-numeric:tabular-nums;"
		}
		_, _ = fmt.Fprintf(&b,
			`<tr><td align="left" style="padding:9px 0;%s%stext-align:left;color:#64748B;font-size:13px;font-weight:400;line-height:1.5;vertical-align:top;width:124px;white-space:nowrap;">%s</td><td align="right" style="padding:9px 0 9px 12px;%s%stext-align:right;color:%s;%sline-height:1.5;vertical-align:top;%soverflow-wrap:anywhere;word-break:break-word;">%s</td></tr>`,
			top, bot, r.Label, top, bot, fg, weightStyle, numStyle, r.Value,
		)
	}
	_, _ = b.WriteString(`</table>`)
	return b.String()
}

func notificationEmailSlimAlert(text string) string {
	return fmt.Sprintf(`<div style="margin-bottom:14px;padding:9px 12px;background-color:#FFF5F5;border:1px solid #FAD2CF;border-radius:6px;text-align:left;font-size:12px;font-weight:500;color:#C5221F;line-height:1.55;">%s</div>`, text)
}

func notificationEmailMonoBox(label, text string, centered bool) string {
	align := "left"
	if centered {
		align = "center"
	}
	return fmt.Sprintf(`<div style="margin-top:16px;padding:10px 14px;background-color:#F7F9FC;border:1px solid #E5EAF0;border-radius:6px;text-align:%s;">
  <div style="font-size:12px;color:#8A94A6;margin-bottom:4px;">%s</div>
  <div style="font-size:12px;color:#475569;line-height:1.6;overflow-wrap:anywhere;word-break:break-all;white-space:pre-wrap;text-align:%s;">%s</div>
</div>`, align, label, align, text)
}

func notificationEmailOpsStatCell(label, value, color string, last bool) string {
	borderRight := "border-right:1px solid #E5EAF0;"
	if last {
		borderRight = ""
	}
	return fmt.Sprintf(
		`<td align="center" class="stat-td" width="25%%" style="padding:11px 8px;text-align:center;%s"><div style="font-size:12px;color:#64748B;line-height:1.3;">%s</div><div style="margin-top:4px;font-size:16px;font-weight:600;font-variant-numeric:tabular-nums;color:%s;line-height:1.25;">%s</div></td>`,
		borderRight, label, color, value,
	)
}

func notificationEmailOpsScheduledReportTemplate(locale string) string {
	isZh := normalizeNotificationLocale(locale) == notificationEmailLocaleChinese
	if isZh {
		summary := `<div style="display: {{report_summary_display}};">` +
			`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin-bottom:16px;background-color:#F7F9FC;border:1px solid #E5EAF0;border-radius:6px;border-collapse:separate;overflow:hidden;"><tr>` +
			notificationEmailOpsStatCell("总请求", "{{report_total_requests}}", "#111827", false) +
			notificationEmailOpsStatCell("成功", "{{report_success_count}}", "#00A870", false) +
			notificationEmailOpsStatCell("SLA 错误", "{{report_sla_error_count}}", "#D93025", false) +
			notificationEmailOpsStatCell("业务限流", "{{report_business_limited_count}}", "#111827", true) +
			`</tr></table>` +
			notificationEmailKVTable([]notificationEmailKVRow{
				{Label: "报表类型", Value: "{{report_type}}", Mono: true},
				{Label: "统计周期 (UTC)", Value: "{{report_start_time}} — {{report_end_time}}", Mono: true},
				{Label: "SLA / 错误率", Value: "{{report_sla}} / {{report_error_rate}}", Mono: true, Tone: "good"},
				{Label: "上游错误 (非 429/529)", Value: "{{report_upstream_error_rate}} ({{report_upstream_error_count_excl_429_529}})", Mono: true},
				{Label: "上游 429 / 529", Value: "{{report_upstream_429_count}} / {{report_upstream_529_count}}", Mono: true},
				{Label: "延迟 P50 / P99", Value: "{{report_latency_p50}} / {{report_latency_p99}}", Mono: true},
				{Label: "首字 P50 / P99", Value: "{{report_ttft_p50}} / {{report_ttft_p99}}", Mono: true},
				{Label: "Token 消耗", Value: "{{report_tokens}}", Mono: true},
				{Label: "QPS (现 / 峰 / 均)", Value: "{{report_qps_current}} / {{report_qps_peak}} / {{report_qps_avg}}", Mono: true},
				{Label: "TPS (现 / 峰 / 均)", Value: "{{report_tps_current}} / {{report_tps_peak}} / {{report_tps_avg}}", Mono: true},
			}) +
			`</div>` +
			`<div class="report-detail" style="display: {{report_detail_display}};">{{report_html}}</div>`

		return notificationEmailShell(notificationEmailShellOpts{
			Locale:   notificationEmailLocaleChinese,
			Tag:      "运维报表",
			Title:    "{{report_name}}",
			Body:     summary,
			MaxWidth: 540,
		})
	}

	summary := `<div style="display: {{report_summary_display}};">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin-bottom:16px;background-color:#F7F9FC;border:1px solid #E5EAF0;border-radius:6px;border-collapse:separate;overflow:hidden;"><tr>` +
		notificationEmailOpsStatCell("Requests", "{{report_total_requests}}", "#111827", false) +
		notificationEmailOpsStatCell("Success", "{{report_success_count}}", "#00A870", false) +
		notificationEmailOpsStatCell("SLA Errors", "{{report_sla_error_count}}", "#D93025", false) +
		notificationEmailOpsStatCell("Limited", "{{report_business_limited_count}}", "#111827", true) +
		`</tr></table>` +
		notificationEmailKVTable([]notificationEmailKVRow{
			{Label: "Report Type", Value: "{{report_type}}", Mono: true},
			{Label: "Period (UTC)", Value: "{{report_start_time}} — {{report_end_time}}", Mono: true},
			{Label: "SLA / Error Rate", Value: "{{report_sla}} / {{report_error_rate}}", Mono: true, Tone: "good"},
			{Label: "Upstream (excl. 429/529)", Value: "{{report_upstream_error_rate}} ({{report_upstream_error_count_excl_429_529}})", Mono: true},
			{Label: "Upstream 429 / 529", Value: "{{report_upstream_429_count}} / {{report_upstream_529_count}}", Mono: true},
			{Label: "Latency P50 / P99", Value: "{{report_latency_p50}} / {{report_latency_p99}}", Mono: true},
			{Label: "TTFT P50 / P99", Value: "{{report_ttft_p50}} / {{report_ttft_p99}}", Mono: true},
			{Label: "Tokens", Value: "{{report_tokens}}", Mono: true},
			{Label: "QPS (cur / peak / avg)", Value: "{{report_qps_current}} / {{report_qps_peak}} / {{report_qps_avg}}", Mono: true},
			{Label: "TPS (cur / peak / avg)", Value: "{{report_tps_current}} / {{report_tps_peak}} / {{report_tps_avg}}", Mono: true},
		}) +
		`</div>` +
		`<div class="report-detail" style="display: {{report_detail_display}};">{{report_html}}</div>`

	return notificationEmailShell(notificationEmailShellOpts{
		Locale:   notificationEmailDefaultLocale,
		Tag:      "OPS REPORT",
		Title:    "{{report_name}}",
		Body:     summary,
		MaxWidth: 540,
	})
}
