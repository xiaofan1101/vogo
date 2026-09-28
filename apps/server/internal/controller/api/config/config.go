package config

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	configv1 "vogo/api/api/config/v1"
	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	configService "vogo/internal/service/configcenter"
	systemservice "vogo/internal/service/system"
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
		DataCenter: req.DataCenter, ClientIp: bizctx.ClientIP(ctx), Labels: labels, ReleaseKey: req.ReleaseKey,
	})
	if err != nil {
		return nil, err
	}
	setClientCacheHeaders(r, data.ReleaseKey)
	if clientHasRelease(r, req.ReleaseKey, data.ReleaseKey) {
		r.Response.Status = http.StatusNotModified
		return nil, nil
	}
	r.Response.WriteJson(configv1.ConfigRes{
		AppId: data.AppId, Cluster: data.Cluster, NamespaceName: data.NamespaceName,
		ReleaseKey: data.ReleaseKey, Configurations: data.Configurations,
	})
	return nil, nil
}

func (c *cConfig) Raw(ctx context.Context, req *configv1.RawConfigReq) (*configv1.RawConfigRes, error) {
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
		PermissionCode: systemservice.OpenAPIConfigRaw, AppCode: req.AppId, Cluster: req.Cluster, Namespace: req.Namespace,
		DataCenter: req.DataCenter, ClientIp: bizctx.ClientIP(ctx), Labels: labels, ReleaseKey: req.ReleaseKey,
	})
	if err != nil {
		return nil, err
	}
	setClientCacheHeaders(r, data.ReleaseKey)
	if clientHasRelease(r, req.ReleaseKey, data.ReleaseKey) {
		r.Response.Status = http.StatusNotModified
		return nil, nil
	}
	content, contentType, err := configService.RenderClientRawConfig(data, req.Format)
	if err != nil {
		return nil, err
	}
	r.Response.Header().Set("Content-Type", contentType)
	r.Response.Write(content)
	return nil, nil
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
		return nil, gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), err, "labels 必须是 JSON 对象")
	}
	return labels, nil
}

func parseClientNotifications(value string) ([]configv1.ClientNotification, error) {
	var notifications []configv1.ClientNotification
	if err := json.Unmarshal([]byte(value), &notifications); err != nil {
		return nil, gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), err, "notifications 格式无效")
	}
	return notifications, nil
}

func setClientCacheHeaders(r *ghttp.Request, releaseKey string) {
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("ETag", `"`+releaseKey+`"`)
}

func clientHasRelease(r *ghttp.Request, queryReleaseKey, currentReleaseKey string) bool {
	if queryReleaseKey != "" && queryReleaseKey == currentReleaseKey {
		return true
	}
	return strings.Trim(strings.TrimSpace(r.GetHeader("If-None-Match")), `"`) == currentReleaseKey
}
