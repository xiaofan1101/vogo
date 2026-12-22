// Package remoteconfig 按版本号从 Server 同步远程配置。
package remoteconfig

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"vogo-agent-client/logging"
	"vogo-agent-client/protocol"
)

const (
	pollInterval   = 5 * time.Second
	requestTimeout = 5 * time.Second
)

type API interface {
	GetConfiguration(context.Context, protocol.ConfigGetRequest) (protocol.ConfigGetResponse, error)
}

// Apply 检查一版远程配置并整体生效。返回错误时不能改动正在用的配置，这一版会在下次同步时重试。
type Apply func(revision int64, settings map[string]any) error

type Syncer struct {
	api      API
	apply    Apply
	logger   logging.Logger
	revision atomic.Int64
}

func NewSyncer(api API, apply Apply, logger logging.Logger) *Syncer {
	return &Syncer{api: api, apply: apply, logger: logger}
}

// Revision 是正在用的版本号，还没有成功应用过时为 0。
func (s *Syncer) Revision() int64 {
	return s.revision.Load()
}

// Run 定时同步，直到 ctx 结束。
func (s *Syncer) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			requestCtx, cancel := context.WithTimeout(ctx, requestTimeout)
			err := s.Sync(requestCtx)
			cancel()
			if err != nil {
				s.logger.Warn("Agent configuration synchronization failed", "error", err)
			}
		}
	}
}

// Sync 取一次配置，有新版本时应用它。
func (s *Syncer) Sync(ctx context.Context) error {
	known := s.revision.Load()
	response, err := s.api.GetConfiguration(ctx, protocol.ConfigGetRequest{KnownRevision: known})
	if err != nil {
		return err
	}
	if response.Revision <= 0 || response.Revision < known {
		return errors.New("server returned an invalid Agent configuration revision")
	}
	if !response.Changed {
		if response.Revision != known {
			return errors.New("unchanged Agent configuration revision does not match the local revision")
		}
		return nil
	}
	if err = s.apply(response.Revision, response.Settings); err != nil {
		return err
	}
	s.revision.Store(response.Revision)
	return nil
}
