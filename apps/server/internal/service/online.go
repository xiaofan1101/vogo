package service

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
)

type sOnline struct{}

var onlineService = &sOnline{}

func Online() *sOnline {
	return onlineService
}

// List 获取在线用户列表（占位实现，返回当前用户）
func (s *sOnline) List(ctx context.Context) (*v1.OnlineListRes, error) {
	r := g.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	username := r.GetCtxVar(consts.CtxKeyUsername).String()
	ip := r.GetClientIp()

	items := []v1.OnlineItem{
		{
			UserId:    userId,
			Username:  username,
			RealName:  username,
			Ip:        ip,
			LoginTime: time.Now().Format("2006-01-02 15:04:05"),
		},
	}

	return &v1.OnlineListRes{Items: items, Total: len(items)}, nil
}

// Kick 踢出在线用户（占位实现）
func (s *sOnline) Kick(ctx context.Context, userId int64) error {
	// 占位实现，后续可对接 Token 黑名单或 WebSocket 断开
	return nil
}
