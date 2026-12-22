package session

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

// DeviceKey 是不可用于登录的设备标识，限租户、账号和会话。
func DeviceKey(tenant string, id int64, sid string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", tenant, id, sid))))
}

// AdminDevices 仅查目标账号的索引。指定设备下线只移除目标会话，不改变全账号版本。
func AdminDevices(ctx context.Context, tenant string, id int64, remove string) ([]model.SecurityDevice, error) {
	store := onlineRedisStore()
	ids, err := store.Do(ctx, "ZREVRANGE", onlineUserIndexKey(tenant, id), 0, onlineMaxSessionsPerUser-1)
	if err != nil {
		return nil, err
	}
	out := []model.SecurityDevice{}
	for _, sid := range ids.Strings() {
		key := DeviceKey(tenant, id, sid)
		if remove != "" && key != remove {
			continue
		}
		raw, err := store.Do(ctx, "GET", onlineSessionKey(tenant, id, sid))
		if err != nil {
			return nil, err
		}
		var item onlineSession
		if raw.IsEmpty() || json.Unmarshal(raw.Bytes(), &item) != nil || item.UserId != id || item.SessionId != sid {
			continue
		}
		if remove != "" {
			return nil, onlineSvc.RemoveStaleSession(ctx, tenant, id, sid)
		}
		out = append(out, model.SecurityDevice{Key: key, IP: item.Ip, Agent: item.UserAgent, LoginTime: item.LoginTime})
	}
	if remove != "" {
		return nil, inputerror.Invalid("auth.session_expired")
	}
	return out, nil
}
