package config

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/safelog"
)

const (
	// RequestMaxBodyMbKey 是上传以外接口的请求体上限，平台专属。
	RequestMaxBodyMbKey = "system.requestMaxBodyMb"
	// UploadMaxSizeMbKey 是单文件上传上限；上传接口的请求体上限跟随平台的值，租户的值在保存文件时再校验。
	UploadMaxSizeMbKey = "upload.maxSizeMb"

	bodyLimitsRefreshInterval = 30 * time.Second
	// multipartOverheadBytes 是上传请求里文件以外的表单字段和分隔符的余量。
	multipartOverheadBytes = 1 << 20
)

// BodyLimits 是接口请求体上限：上传接口跟随平台的上传大小上限，其他接口用平台的接口请求大小上限。
type BodyLimits struct {
	RequestBytes int64
	UploadBytes  int64
}

var bodyLimitsCache struct {
	sync.Mutex
	limits   BodyLimits
	loadedAt time.Time
}

// RequestBodyLimits 返回当前的请求体上限。每台服务最多每 30 秒读一次平台配置，本机保存相关配置时立即刷新；
// 读取失败时沿用上一次的值，从未读到时用定义的默认值。
func (s *sConfig) RequestBodyLimits(ctx context.Context) BodyLimits {
	bodyLimitsCache.Lock()
	defer bodyLimitsCache.Unlock()
	if !bodyLimitsCache.loadedAt.IsZero() && time.Since(bodyLimitsCache.loadedAt) < bodyLimitsRefreshInterval {
		return bodyLimitsCache.limits
	}
	if bodyLimitsCache.limits == (BodyLimits{}) {
		bodyLimitsCache.limits = bodyLimitsFrom(map[string]string{})
	}
	platform, err := s.platformValues(ctx, []string{RequestMaxBodyMbKey, UploadMaxSizeMbKey})
	if err != nil {
		g.Log().Warningf(ctx, "读取请求体上限失败，沿用当前值 error=%s", safelog.DiagnosticError(err))
	} else {
		bodyLimitsCache.limits = bodyLimitsFrom(platform)
	}
	bodyLimitsCache.loadedAt = time.Now()
	return bodyLimitsCache.limits
}

// refreshBodyLimits 让下一次读取重新加载平台配置。
func refreshBodyLimits() {
	bodyLimitsCache.Lock()
	bodyLimitsCache.loadedAt = time.Time{}
	bodyLimitsCache.Unlock()
}

func bodyLimitsFrom(platform map[string]string) BodyLimits {
	megabytes := func(key string) int64 {
		def, _ := DefinitionFor(key)
		value := def.Default
		if v, ok := platform[key]; ok && def.Validate(v) == nil {
			value = v
		}
		number, _ := strconv.ParseInt(value, 10, 64)
		return number << 20
	}
	return BodyLimits{RequestBytes: megabytes(RequestMaxBodyMbKey), UploadBytes: megabytes(UploadMaxSizeMbKey) + multipartOverheadBytes}
}
