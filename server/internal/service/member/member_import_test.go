package member

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/bizctx"
)

// blockingCSVReader 在第一次读取时发出通知，然后一直阻塞到 release 关闭，用来让导入停在读取文件这一步。
type blockingCSVReader struct {
	reading chan<- struct{}
	release <-chan struct{}
}

func (r blockingCSVReader) Read([]byte) (int, error) {
	r.reading <- struct{}{}
	<-r.release
	return 0, errors.New("import released by test")
}

// 会员导入逐行做密码哈希：全站同时最多两个导入，名额用完时立即提示稍后再试，结束后名额释放。
func TestMemberImportLimitsConcurrentImports(t *testing.T) {
	const allowedConcurrentImports = 2
	reading := make(chan struct{}, allowedConcurrentImports)
	release := make(chan struct{})
	done := make(chan error, allowedConcurrentImports)
	// 每个租户只能有一个导入，用不同租户占满全站名额。
	for index := range allowedConcurrentImports {
		tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: fmt.Sprintf("member_import_global_%d", index)})
		go func() {
			_, err := NewMemberService().ImportCSV(tenantCtx, blockingCSVReader{reading: reading, release: release})
			done <- err
		}()
	}
	for range allowedConcurrentImports {
		select {
		case <-reading:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("the imports within the limit must start reading their files")
		}
	}

	// 用户名为空的行在写库前就记失败，导入未被限流时会正常返回结果。
	_, err := NewMemberService().ImportCSV(context.Background(), strings.NewReader("username,password\n,\n"))
	close(release)
	for range allowedConcurrentImports {
		<-done
	}
	if err == nil || !strings.Contains(err.Error(), "全站导入任务较多，请稍后再试") {
		t.Fatalf("an import beyond the limit must be rejected immediately, got %v", err)
	}
	if _, err := NewMemberService().ImportCSV(context.Background(), strings.NewReader("username,password\n,\n")); err != nil {
		t.Fatalf("finished imports must release their slots, got %v", err)
	}
}

// 每个租户同时只能有一个会员导入，提示本租户已有任务，而不是让一个租户占满全站名额。
func TestMemberImportAllowsOneImportPerTenant(t *testing.T) {
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "member_import_tenant_a"})
	reading := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := NewMemberService().ImportCSV(tenantCtx, blockingCSVReader{reading: reading, release: release})
		done <- err
	}()
	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the first import must start reading its file")
	}
	_, err := NewMemberService().ImportCSV(tenantCtx, strings.NewReader("username,password\n,\n"))
	otherCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "member_import_tenant_b"})
	_, otherErr := NewMemberService().ImportCSV(otherCtx, strings.NewReader("username,password\n,\n"))
	close(release)
	<-done
	if err == nil || !strings.Contains(err.Error(), "本租户已有会员导入") {
		t.Fatalf("a second import in the same tenant must be rejected as a tenant limit, got %v", err)
	}
	if otherErr != nil {
		t.Fatalf("another tenant must still be able to import, got %v", otherErr)
	}
}
