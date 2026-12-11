package diagnostics

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	"vogo/utility/snowflake"
)

const (
	// pollInterval 是 Server 实例查询发给自己的采集请求的间隔。
	pollInterval = 2 * time.Second
	// cleanupInterval 是清理过期诊断采集的间隔。
	cleanupInterval = time.Hour
)

var errNotPending = errors.New("diagnostics: record is not pending")

func init() {
	// 过期采集的清理只用租户事务，不依赖实例状态；各 Server 节点每小时也各跑一次（cleanupLoop），重复删除没有副作用。
	cleanupcatalog.Register("diagnostics:captures", func(ctx context.Context) error {
		_, err := DefaultStore.Cleanup(ctx, time.Now())
		return err
	})
}

// StartServer 启动本实例的采集循环和过期清理：每 2 秒领取发给本实例（按雪花节点编号）的请求，
// 一次只采一份，采集期间别的请求留在 Redis 里等；每小时清理一次过期文件。
func StartServer(ctx context.Context) {
	go serverLoop(ctx)
	go cleanupLoop(ctx)
}

func serverLoop(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pollServer(ctx)
		}
	}
}

func pollServer(ctx context.Context) {
	requests, err := Pending(ctx, TargetServer, time.Now())
	if err != nil {
		g.Log().Warningf(ctx, "读取诊断采集请求失败 error=%s", safelog.DiagnosticError(err))
		return
	}
	nodeID := strconv.FormatInt(snowflake.NodeID(), 10)
	for _, request := range requests {
		if request.TargetID != nodeID || time.Now().After(request.Deadline) {
			continue
		}
		claimed, err := Claim(ctx, request)
		if err != nil {
			g.Log().Warningf(ctx, "领取诊断采集请求失败 id=%s error=%s", request.ID, safelog.DiagnosticError(err))
			continue
		}
		if claimed {
			collectServer(ctx, DefaultStore, request)
		}
	}
}

// collectServer 在本进程采集一份剖析，存进数据库。
func collectServer(ctx context.Context, store *Store, request Request) {
	started := time.Now()
	_, err := store.Update(ctx, request.TenantID, request.ID, func(record *Record) error {
		if record.Status != StatusPending {
			return errNotPending
		}
		record.Status, record.StartedAt = StatusCollecting, &started
		return nil
	})
	if err != nil {
		g.Log().Warningf(ctx, "诊断采集开始失败 tenant=%s id=%s error=%s", request.TenantID, request.ID, safelog.DiagnosticError(err))
		return
	}
	err = store.WriteBundle(ctx, request.TenantID, request.ID, func(w io.Writer) error {
		return CollectBundle(ctx, request.ProfileTypes, request.Seconds, w)
	})
	if err == nil {
		g.Log().Infof(ctx, "诊断采集完成 tenant=%s id=%s types=%v", request.TenantID, request.ID, request.ProfileTypes)
		return
	}
	g.Log().Warningf(ctx, "诊断采集失败 tenant=%s id=%s types=%v error=%s", request.TenantID, request.ID, request.ProfileTypes, safelog.DiagnosticError(err))
	reason, text := FailureReason(err)
	if failErr := store.Fail(ctx, request.TenantID, request.ID, reason, text); failErr != nil {
		g.Log().Warningf(ctx, "诊断采集失败状态写入失败 tenant=%s id=%s error=%s", request.TenantID, request.ID, safelog.DiagnosticError(failErr))
	}
}

// FailureReason 把采集或写文件的报错转成失败原因：已知的报错按编码记，其余记通用原因和报错原文。
func FailureReason(err error) (i18n.Message, string) {
	switch {
	case errors.Is(err, ErrFileTooLarge):
		return i18n.M("diagnostics.error_too_large", i18n.Params{"limit": MaxFileBytes >> 20}), ""
	case errors.Is(err, ErrCanceled):
		return i18n.M("diagnostics.error_canceled"), ""
	case errors.Is(err, ErrChecksumMismatch):
		return i18n.M("diagnostics.error_checksum"), ""
	case errors.Is(err, ErrInvalidBundle):
		return i18n.M("diagnostics.error_invalid_bundle"), ""
	default:
		return i18n.M("diagnostics.error_collect_failed"), err.Error()
	}
}

func cleanupLoop(ctx context.Context) {
	cleanup(ctx)
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanup(ctx)
		}
	}
}

func cleanup(ctx context.Context) {
	removed, err := DefaultStore.Cleanup(ctx, time.Now())
	if err != nil {
		g.Log().Warningf(ctx, "清理过期诊断采集失败 error=%s", safelog.DiagnosticError(err))
	}
	if removed > 0 {
		g.Log().Infof(ctx, "已清理过期诊断采集 count=%d", removed)
	}
}
