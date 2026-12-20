package config

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/config/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Notifications(ctx context.Context, req *v1.NotificationsReq) (*v1.NotificationsRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	identity, err := c.configCenterSvc.ManagedClient(ctx)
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
	changed, hasChange, err := c.configCenterSvc.ClientNotifications(ctx, identity, req.AppId, req.Cluster, req.DataCenter, notifications)
	if err != nil {
		return nil, err
	}
	if !hasChange {
		r.Response.Status = http.StatusNotModified
		return nil, nil
	}
	response := make(v1.NotificationsRes, 0, len(changed))
	for _, item := range changed {
		response = append(response, v1.ClientNotification{NamespaceName: item.NamespaceName, NotificationId: item.NotificationId})
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.WriteJson(response)
	return nil, nil
}
