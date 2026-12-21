package tenancy

import (
	"context"
	"testing"
)

// 没有请求事务时提交后动作立即执行；有请求事务时等提交成功后按登记顺序执行。
func TestAfterCommitRunsOnlyAfterTheRequestTransaction(t *testing.T) {
	var ran []string
	AfterCommit(context.Background(), func(context.Context) { ran = append(ran, "immediate") })
	if len(ran) != 1 {
		t.Fatalf("without a request transaction the action must run at once, got %v", ran)
	}

	ctx, runAfterCommit := WithAfterCommitHooks(context.Background())
	AfterCommit(ctx, func(context.Context) { ran = append(ran, "first") })
	AfterCommit(ctx, func(context.Context) { ran = append(ran, "second") })
	if len(ran) != 1 {
		t.Fatalf("actions must wait for the commit, got %v", ran)
	}
	runAfterCommit(context.Background())
	if len(ran) != 3 || ran[1] != "first" || ran[2] != "second" {
		t.Fatalf("actions must run after the commit in order, got %v", ran)
	}
	runAfterCommit(context.Background())
	if len(ran) != 3 {
		t.Fatalf("actions must run only once, got %v", ran)
	}
}

// 提交后动作里再登记的动作（例如停用外发目标后逐个租户发通知，通知里再登记发邮件短信）：事务已经提交，立即执行，不能丢。
func TestAfterCommitRunsActionsRegisteredWhileRunningPostCommitActions(t *testing.T) {
	var ran []string
	ctx, runAfterCommit := WithAfterCommitHooks(context.Background())
	AfterCommit(ctx, func(ctx context.Context) {
		ran = append(ran, "outer")
		AfterCommit(ctx, func(context.Context) { ran = append(ran, "nested") })
	})
	runAfterCommit(ctx)
	if len(ran) != 2 || ran[0] != "outer" || ran[1] != "nested" {
		t.Fatalf("an action registered after the commit must run, got %v", ran)
	}
	AfterCommit(ctx, func(context.Context) { ran = append(ran, "late") })
	if len(ran) != 3 || ran[2] != "late" {
		t.Fatalf("an action registered once the commit has run must run at once, got %v", ran)
	}
}
