package user

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/bizctx"
)

// 导入逐行做密码哈希：全站同时最多两个导入，名额用完时立即提示稍后再试，释放后可以继续导入。
func TestUserImportLimitsConcurrentImports(t *testing.T) {
	releases := make([]func(), 0, maxConcurrentUserImports)
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	// 每个租户只能有一个导入，用不同租户占满全站名额。
	for index := range maxConcurrentUserImports {
		release, err := acquireUserImportSlot(fmt.Sprintf("user_import_global_%d", index))
		if err != nil {
			t.Fatalf("slot within the limit must be granted: %v", err)
		}
		releases = append(releases, release)
	}
	_, err := Default().ImportCSV(context.Background(), strings.NewReader("username,password\nslot_user,Passw0rd!x\n"))
	if err == nil || !strings.Contains(err.Error(), "全站导入任务较多，请稍后再试") {
		t.Fatalf("an import beyond the limit must be rejected immediately, got %v", err)
	}
	releases[0]()
	release, err := acquireUserImportSlot("user_import_other")
	if err != nil {
		t.Fatalf("a released slot must be available again: %v", err)
	}
	release()
}

// blockingUserImportReader 在第一次读取时发出通知，然后阻塞到 release 关闭，让导入停在读取文件这一步。
type blockingUserImportReader struct {
	reading chan<- struct{}
	release <-chan struct{}
}

func (r blockingUserImportReader) Read([]byte) (int, error) {
	r.reading <- struct{}{}
	<-r.release
	return 0, errors.New("import released by test")
}

// 每个租户同时只能有一个用户导入，提示本租户已有任务，而不是让一个租户占满全站名额。
func TestUserImportAllowsOneImportPerTenant(t *testing.T) {
	tenantCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "import_tenant_a"})
	reading := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := Default().ImportCSV(tenantCtx, blockingUserImportReader{reading: reading, release: release})
		done <- err
	}()
	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the first import must start reading its file")
	}
	_, err := Default().ImportCSV(tenantCtx, strings.NewReader("username,password\n,\n"))
	otherRelease, otherErr := acquireUserImportSlot("import_tenant_b")
	if otherRelease != nil {
		otherRelease()
	}
	close(release)
	<-done
	if err == nil || !strings.Contains(err.Error(), "本租户已有导入任务") {
		t.Fatalf("a second import in the same tenant must be rejected as a tenant limit, got %v", err)
	}
	if otherErr != nil {
		t.Fatalf("another tenant must still be able to import, got %v", otherErr)
	}
}
