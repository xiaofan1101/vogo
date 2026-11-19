package system

import (
	"context"
	"strings"
	"testing"
)

// 导入逐行做密码哈希：进程内同时最多两个导入，名额用完时立即提示稍后再试，释放后可以继续导入。
func TestUserImportLimitsConcurrentImports(t *testing.T) {
	releases := make([]func(), 0, maxConcurrentUserImports)
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for range maxConcurrentUserImports {
		release, err := acquireUserImportSlot()
		if err != nil {
			t.Fatalf("slot within the limit must be granted: %v", err)
		}
		releases = append(releases, release)
	}
	_, err := User().ImportCSV(context.Background(), strings.NewReader("username,password\nslot_user,Passw0rd!x\n"))
	if err == nil || !strings.Contains(err.Error(), "导入任务较多，请稍后再试") {
		t.Fatalf("an import beyond the limit must be rejected immediately, got %v", err)
	}
	releases[0]()
	release, err := acquireUserImportSlot()
	if err != nil {
		t.Fatalf("a released slot must be available again: %v", err)
	}
	release()
}
