package member

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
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

// 会员导入逐行做密码哈希：进程内同时最多两个导入，名额用完时立即提示稍后再试，结束后名额释放。
func TestMemberImportLimitsConcurrentImports(t *testing.T) {
	const allowedConcurrentImports = 2
	reading := make(chan struct{}, allowedConcurrentImports)
	release := make(chan struct{})
	done := make(chan error, allowedConcurrentImports)
	for range allowedConcurrentImports {
		go func() {
			_, err := Member().ImportCSV(context.Background(), blockingCSVReader{reading: reading, release: release})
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
	_, err := Member().ImportCSV(context.Background(), strings.NewReader("username,password\n,\n"))
	close(release)
	for range allowedConcurrentImports {
		<-done
	}
	if err == nil || !strings.Contains(err.Error(), "导入任务较多，请稍后再试") {
		t.Fatalf("an import beyond the limit must be rejected immediately, got %v", err)
	}
	if _, err := Member().ImportCSV(context.Background(), strings.NewReader("username,password\n,\n")); err != nil {
		t.Fatalf("finished imports must release their slots, got %v", err)
	}
}
