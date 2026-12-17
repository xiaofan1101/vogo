package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	forward "vogo/internal/library/logforward"
	"vogo/internal/model"
	logforwardservice "vogo/internal/service/logforward"
)

var LogForward = cLogForward{}

type cLogForward struct{}

// List 获取日志外发目标列表
func (c *cLogForward) List(ctx context.Context, _ *v1.LogForwardListReq) (*v1.LogForwardListRes, error) {
	targets, err := logforwardservice.Service().List(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.LogForwardTargetItem, 0, len(targets))
	for _, target := range targets {
		items = append(items, v1.LogForwardTargetItem{
			Id: target.Id, Name: target.Name, Kind: target.Kind, Enabled: target.Enabled, LogTypes: target.LogTypes,
			TenantScope: target.TenantScope, ScopeTenantIds: target.ScopeTenantIds, IncludeBodies: target.IncludeBodies,
			Settings: toSettingsDTO(target.Settings), SecretSet: target.SecretSet, Revision: target.Revision,
			EffectiveFrom: target.EffectiveFrom, LastSuccessAt: target.LastSuccessAt, LastError: target.LastError,
			LastErrorAt: target.LastErrorAt, RuntimeDropped: target.RuntimeDropped, CreatedAt: target.CreatedAt, UpdatedAt: target.UpdatedAt,
		})
	}
	return &v1.LogForwardListRes{Items: items}, nil
}

// Save 保存日志外发目标
func (c *cLogForward) Save(ctx context.Context, req *v1.LogForwardSaveReq) (*v1.LogForwardSaveRes, error) {
	id, err := logforwardservice.Service().Save(ctx, model.LogForwardTargetSaveInput{
		Id: req.Id, Name: req.Name, Kind: req.Kind, Enabled: req.Enabled, LogTypes: req.LogTypes, TenantScope: req.TenantScope,
		ScopeTenantIds: req.ScopeTenantIds, IncludeBodies: req.IncludeBodies, Settings: fromSettingsDTO(req.Settings),
		Secret: req.Secret, KeepSecret: req.KeepSecret,
	})
	if err != nil {
		return nil, err
	}
	return &v1.LogForwardSaveRes{Id: id}, nil
}

// Status 启用或停用日志外发目标
func (c *cLogForward) Status(ctx context.Context, req *v1.LogForwardStatusReq) (*v1.LogForwardStatusRes, error) {
	return &v1.LogForwardStatusRes{}, logforwardservice.Service().BatchSetEnabled(ctx, req.Ids, req.Enabled)
}

// Delete 删除日志外发目标
func (c *cLogForward) Delete(ctx context.Context, req *v1.LogForwardDeleteReq) (*v1.LogForwardDeleteRes, error) {
	return &v1.LogForwardDeleteRes{}, logforwardservice.Service().Delete(ctx, req.Id)
}

// Test 测试日志外发目标
func (c *cLogForward) Test(ctx context.Context, req *v1.LogForwardTestReq) (*v1.LogForwardTestRes, error) {
	return &v1.LogForwardTestRes{}, logforwardservice.Service().Test(ctx, req.Id)
}

// Resend 从指定时间重新发送
func (c *cLogForward) Resend(ctx context.Context, req *v1.LogForwardResendReq) (*v1.LogForwardResendRes, error) {
	return &v1.LogForwardResendRes{}, logforwardservice.Service().Resend(ctx, model.LogForwardResendInput{Id: req.Id, From: req.From, LogTypes: req.LogTypes})
}

// Backlog 获取日志外发积压
func (c *cLogForward) Backlog(ctx context.Context, req *v1.LogForwardBacklogReq) (*v1.LogForwardBacklogRes, error) {
	backlog, err := logforwardservice.Service().Backlog(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	items := make([]v1.LogForwardBacklogItem, 0, len(backlog))
	for _, item := range backlog {
		items = append(items, v1.LogForwardBacklogItem{TenantId: item.TenantID, LogType: item.LogType, Count: item.Count, Capped: item.Capped})
	}
	return &v1.LogForwardBacklogRes{Items: items}, nil
}

// Notices 获取已通知的租户
func (c *cLogForward) Notices(ctx context.Context, req *v1.LogForwardNoticesReq) (*v1.LogForwardNoticesRes, error) {
	notices, err := logforwardservice.Service().Notices(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	items := make([]v1.LogForwardNoticeItem, 0, len(notices))
	for _, notice := range notices {
		items = append(items, v1.LogForwardNoticeItem{TenantId: notice.TenantId, Username: notice.Username, Kind: notice.Kind, SentAt: notice.SentAt})
	}
	return &v1.LogForwardNoticesRes{Items: items}, nil
}

func toSettingsDTO(s forward.Settings) v1.LogForwardSettings {
	brokers := s.Brokers
	if brokers == nil {
		brokers = []string{}
	}
	return v1.LogForwardSettings{Brokers: brokers, Topic: s.Topic, SASLMechanism: s.SASLMechanism, TLS: s.TLS, Username: s.Username,
		URL: s.URL, Index: s.Index, AuthMode: s.AuthMode, SourceType: s.SourceType, HeaderName: s.HeaderName}
}

func fromSettingsDTO(s v1.LogForwardSettings) forward.Settings {
	return forward.Settings{Brokers: s.Brokers, Topic: s.Topic, SASLMechanism: s.SASLMechanism, TLS: s.TLS, Username: s.Username,
		URL: s.URL, Index: s.Index, AuthMode: s.AuthMode, SourceType: s.SourceType, HeaderName: s.HeaderName}
}
