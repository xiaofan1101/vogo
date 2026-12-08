package config

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/net/ghttp"

	configv1 "vogo/api/api/config/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	configService "vogo/internal/service/configcenter"
	systemopenapi "vogo/internal/service/system/openapi"
)

// 公开客户端接口的输入上限：长轮询订阅数决定每轮查询的参数规模，labels 会持久化到实例登记。
const (
	maxClientNotifications    = 100
	maxClientLabels           = 20
	maxClientLabelKeyLength   = 64
	maxClientLabelValueLength = 256
)

var Config = cConfig{}

type cConfig struct{}

func (c *cConfig) Get(ctx context.Context, req *configv1.ConfigReq) (*configv1.ConfigRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	identity, err := configService.ConfigCenter().ManagedClient(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := parseClientLabels(req.Labels)
	if err != nil {
		return nil, err
	}
	data, err := configService.ConfigCenter().ClientConfig(ctx, identity, model.ConfigCenterClientConfigInput{
		AppCode: req.AppId, Cluster: req.Cluster, Namespace: req.Namespace,
		DataCenter: req.DataCenter, ClientIp: bizctx.ClientIP(ctx), Labels: labels,
		ReleaseKey: req.ReleaseKey, IfNoneMatch: parseIfNoneMatch(r.GetHeader("If-None-Match")),
	})
	if err != nil {
		return nil, err
	}
	writeClientConfig(r, data)
	return nil, nil
}

func (c *cConfig) Raw(ctx context.Context, req *configv1.RawConfigReq) (*configv1.RawConfigRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	// 原始配置内容由租户编写，所有响应都禁止浏览器按内容猜测类型。
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	identity, err := configService.ConfigCenter().ManagedClient(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := parseClientLabels(req.Labels)
	if err != nil {
		return nil, err
	}
	data, err := configService.ConfigCenter().ClientConfig(ctx, identity, model.ConfigCenterClientConfigInput{
		PermissionCode: systemopenapi.OpenAPIConfigRaw, AppCode: req.AppId, Cluster: req.Cluster, Namespace: req.Namespace,
		DataCenter: req.DataCenter, ClientIp: bizctx.ClientIP(ctx), Labels: labels,
		ReleaseKey: req.ReleaseKey, IfNoneMatch: parseIfNoneMatch(r.GetHeader("If-None-Match")),
	})
	if err != nil {
		return nil, err
	}
	return nil, writeClientRawConfig(r, data, req.Format)
}

func (c *cConfig) Notifications(ctx context.Context, req *configv1.NotificationsReq) (*configv1.NotificationsRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	identity, err := configService.ConfigCenter().ManagedClient(ctx)
	if err != nil {
		return nil, err
	}
	input, err := parseClientNotifications(req.Notifications)
	if err != nil {
		return nil, err
	}
	notifications := make([]model.ConfigCenterClientNotification, 0, len(input))
	for _, item := range input {
		notifications = append(notifications, model.ConfigCenterClientNotification{NamespaceName: item.NamespaceName, NotificationId: item.NotificationId})
	}
	changed, hasChange, err := configService.ConfigCenter().ClientNotifications(ctx, identity, req.AppId, req.Cluster, req.DataCenter, notifications)
	if err != nil {
		return nil, err
	}
	if !hasChange {
		r.Response.Status = http.StatusNotModified
		return nil, nil
	}
	response := make(configv1.NotificationsRes, 0, len(changed))
	for _, item := range changed {
		response = append(response, configv1.ClientNotification{NamespaceName: item.NamespaceName, NotificationId: item.NotificationId})
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.WriteJson(response)
	return nil, nil
}

func bearerToken(r *ghttp.Request) string {
	value := strings.TrimSpace(r.GetHeader("Authorization"))
	parts := strings.Fields(value)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func parseClientLabels(value string) (map[string]string, error) {
	labels := make(map[string]string)
	value = strings.TrimSpace(value)
	if value == "" {
		return labels, nil
	}
	if err := json.Unmarshal([]byte(value), &labels); err != nil {
		return nil, clientParamError("config_center.client_labels_invalid")
	}
	if len(labels) > maxClientLabels {
		return nil, clientParamError("config_center.client_labels_limit", i18n.Params{"max": maxClientLabels})
	}
	for key, label := range labels {
		if utf8.RuneCountInString(key) > maxClientLabelKeyLength {
			return nil, clientParamError("config_center.client_label_key_too_long", i18n.Params{"max": maxClientLabelKeyLength})
		}
		if utf8.RuneCountInString(label) > maxClientLabelValueLength {
			return nil, clientParamError("config_center.client_label_value_too_long", i18n.Params{"max": maxClientLabelValueLength})
		}
	}
	return labels, nil
}

// parseClientNotifications 按命名空间名去重，同名保留最小的通知 ID，让任一旧版本都能收到变更。
func parseClientNotifications(value string) ([]configv1.ClientNotification, error) {
	var notifications []configv1.ClientNotification
	if err := json.Unmarshal([]byte(value), &notifications); err != nil {
		return nil, clientParamError("config_center.client_notifications_invalid")
	}
	positions := make(map[string]int, len(notifications))
	unique := make([]configv1.ClientNotification, 0, min(len(notifications), maxClientNotifications+1))
	for _, item := range notifications {
		position, seen := positions[item.NamespaceName]
		if !seen {
			if len(unique) == maxClientNotifications {
				return nil, clientParamError("config_center.client_notifications_limit", i18n.Params{"max": maxClientNotifications})
			}
			positions[item.NamespaceName] = len(unique)
			unique = append(unique, item)
			continue
		}
		if item.NotificationId < unique[position].NotificationId {
			unique[position] = item
		}
	}
	return unique, nil
}

// clientParamError 创建客户端参数无效的报错；key 是翻译表里的编码（config_center.*），按请求语言返回。
func clientParamError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

func setClientCacheHeaders(r *ghttp.Request, releaseKey string) {
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("ETag", `"`+releaseKey+`"`)
}

// writeClientConfig 写 JSON 配置响应。是否返回 304 只看 service 的 NotModified，版本比较只在 service 里做。
func writeClientConfig(r *ghttp.Request, data *model.ConfigCenterClientConfigOutput) {
	setClientCacheHeaders(r, data.ReleaseKey)
	if data.NotModified {
		r.Response.Status = http.StatusNotModified
		return
	}
	r.Response.WriteJson(configv1.ConfigRes{
		AppId: data.AppId, Cluster: data.Cluster, NamespaceName: data.NamespaceName,
		ReleaseKey: data.ReleaseKey, Configurations: data.Configurations,
	})
}

// writeClientRawConfig 写原始文件响应，304 的判断与 writeClientConfig 相同。
func writeClientRawConfig(r *ghttp.Request, data *model.ConfigCenterClientConfigOutput, format string) error {
	setClientCacheHeaders(r, data.ReleaseKey)
	if data.NotModified {
		r.Response.Status = http.StatusNotModified
		return nil
	}
	content, contentType, err := configService.RenderClientRawConfig(data, format)
	if err != nil {
		return err
	}
	r.Response.Header().Set("Content-Type", contentType)
	r.Response.Write(content)
	return nil
}

// parseIfNoneMatch 取 If-None-Match 头里的版本：去掉首尾空白和引号；service 只在查询参数 releaseKey 为空时使用它。
func parseIfNoneMatch(value string) string {
	return strings.Trim(strings.TrimSpace(value), `"`)
}
