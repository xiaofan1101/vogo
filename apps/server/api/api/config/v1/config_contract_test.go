package v1

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// 配置客户端接口持凭证即可调用，路径段、标签和长轮询订阅都在入口限长，控制器再逐项校验 JSON 内容。
func TestClientConfigRequestsBoundInput(t *testing.T) {
	ctx := context.Background()
	valid := map[string]any{
		"config": ConfigReq{
			AppId: strings.Repeat("a", 64), Cluster: strings.Repeat("c", 64), Namespace: strings.Repeat("n", 128),
			DataCenter: strings.Repeat("d", 64), Labels: strings.Repeat("l", 8192), ReleaseKey: strings.Repeat("r", 64),
		},
		"notifications": NotificationsReq{AppId: "app", Cluster: "default", Notifications: strings.Repeat("n", 32768)},
	}
	for name, req := range valid {
		if err := g.Validator().Data(req).Run(ctx); err != nil {
			t.Errorf("%s at the limit rejected: %v", name, err)
		}
	}
	for name, req := range map[string]any{
		"app id":        ConfigReq{AppId: strings.Repeat("a", 65)},
		"namespace":     RawConfigReq{Namespace: strings.Repeat("n", 129)},
		"format":        RawConfigReq{Format: strings.Repeat("f", 17)},
		"labels":        ConfigReq{Labels: strings.Repeat("l", 8193)},
		"notifications": NotificationsReq{AppId: "app", Notifications: strings.Repeat("n", 32769)},
	} {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit accepted", name)
		}
	}
}
