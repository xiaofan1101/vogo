package service

import (
	"context"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/frame/g"
)

type sLogConfig struct {
	mu      sync.RWMutex
	modules map[string]bool
	loaded  bool
}

var logConfigService = &sLogConfig{}

func LogConfig() *sLogConfig {
	return logConfigService
}

// Load 从数据库加载日志配置
func (s *sLogConfig) Load(ctx context.Context) error {
	modules := make(map[string]bool)
	if err := Tenant().WithTenantContext(ctx, "default", func(ctx context.Context) error {
		val, err := g.DB().Ctx(ctx).Raw(buildLogModuleConfigQuery()).Value()
		if err != nil {
			return err
		}

		if val.String() != "" {
			for _, m := range strings.Split(val.String(), ",") {
				m = strings.TrimSpace(m)
				if m != "" {
					modules[m] = true
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}

	s.mu.Lock()
	s.modules = modules
	s.loaded = true
	s.mu.Unlock()
	return nil
}

func buildLogModuleConfigQuery() string {
	return "SELECT value FROM sys_config WHERE key = 'sys.log.module' AND status = 1 AND deleted_at IS NULL"
}

// IsModuleEnabled 判断模块是否开启日志记录
func (s *sLogConfig) IsModuleEnabled(module string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.loaded {
		return false
	}
	return s.modules[module]
}

// Refresh 刷新配置缓存
func (s *sLogConfig) Refresh(ctx context.Context) error {
	return s.Load(ctx)
}
