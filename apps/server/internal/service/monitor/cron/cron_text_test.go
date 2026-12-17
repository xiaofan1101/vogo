package cron

import (
	"context"
	"errors"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/service/monitor/cron/logquery"
)

// 执行日志的失败原因存编码和参数：同一条记录按查看人的语言分别读出中文、英文。
func renderedCronError(t *testing.T, err error) (zh, en string) {
	t.Helper()
	reason := safelog.PublicMessage(err, cronPublicErrorLimit)
	row := logquery.Row{CronLogItem: model.CronLogItem{Error: reason.Key}, TextParams: i18n.ParamsJSON(reason.Params).MustToJsonString()}
	zh = row.Item(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.ZhCN)})).Error
	en = row.Item(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})).Error
	return zh, en
}

func TestCronFailureReasonsAreRenderedForTheViewer(t *testing.T) {
	zh, en := renderedCronError(t, errCronLeaseLost)
	if zh != "任务执行权已失效，结果需要人工核对" || en != "The task lost its execution lease. Check the result manually." {
		t.Fatalf("lease lost zh=%q en=%q", zh, en)
	}
	// 续租失败时两条原因一起写入，按语言用分隔符连接。
	zh, en = renderedCronError(t, errors.Join(errCronLeaseLost, errors.New("pq: connection reset")))
	if zh != "任务执行权已失效，结果需要人工核对；pq: connection reset" ||
		en != "The task lost its execution lease. Check the result manually.; pq: connection reset" {
		t.Fatalf("joined zh=%q en=%q", zh, en)
	}
}

// 清理日志失败时外层说明哪一步失败，底层报错按原规则转换（第三方原文原样保留）。
func TestCronCleanupWrapKeepsTheStepAndTheCause(t *testing.T) {
	cause := errors.New("object storage returned 503")
	wrapped := inputerror.Wrap(cause, "cron.clean_oper_log_failed")
	if !errors.Is(wrapped, cause) {
		t.Fatal("wrapped cleanup error lost its cause")
	}
	zh, en := renderedCronError(t, wrapped)
	if zh != "清理操作日志失败：object storage returned 503" || en != "Failed to clean up operation logs: object storage returned 503" {
		t.Fatalf("cleanup zh=%q en=%q", zh, en)
	}
}
