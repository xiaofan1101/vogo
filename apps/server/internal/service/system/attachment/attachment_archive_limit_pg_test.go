package attachment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/testutil/bizfixture"
)

func discardArchive(int64, time.Time) (io.Writer, error) { return io.Discard, nil }

// 同一账号同一时刻只能有一个打包下载占着名额，第一个写完后才能再发起。
func TestAttachmentArchiveAllowsOneDownloadPerAccountPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "notes.txt", "hello")
		if err != nil {
			return err
		}
		entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			done <- Attachment().DownloadArchive(ctx, []int64{id}, func(int64, time.Time) (io.Writer, error) {
				close(entered)
				<-release
				return io.Discard, nil
			})
		}()
		select {
		case <-entered:
		case err := <-done:
			return fmt.Errorf("the first archive must reach the write step, got %v", err)
		case <-time.After(5 * time.Second):
			close(release)
			return fmt.Errorf("the first archive did not reach the write step")
		}
		second := Attachment().DownloadArchive(ctx, []int64{id}, discardArchive)
		close(release)
		if err := <-done; err != nil {
			return fmt.Errorf("the first archive must finish, got %v", err)
		}
		if second == nil || !strings.Contains(second.Error(), "已有打包下载") {
			return fmt.Errorf("a second archive by the same account must be rejected while the first is running, got %v", second)
		}
		if err := Attachment().DownloadArchive(ctx, []int64{id}, discardArchive); err != nil {
			return fmt.Errorf("the account can archive again after the first one finished, got %v", err)
		}
		return nil
	})
}

type deadlineExceededWriter struct{}

func (deadlineExceededWriter) Write([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

// 写出有总时限：调用方拿到占用名额起 10 分钟的截止时间；客户端读得太慢、写出超时后下载结束并释放名额。
func TestAttachmentArchiveWriteHasADeadlineAndReleasesTheSlotPostgres(t *testing.T) {
	root := t.TempDir()
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := insertStoredTestAttachment(ctx, tx, f.Actor, root, "notes.txt", "hello")
		if err != nil {
			return err
		}
		started := time.Now()
		var got time.Time
		err = Attachment().DownloadArchive(ctx, []int64{id}, func(_ int64, deadline time.Time) (io.Writer, error) {
			got = deadline
			return deadlineExceededWriter{}, nil
		})
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			return fmt.Errorf("a write past the deadline must end the download, got %v", err)
		}
		if got.Before(started.Add(attachmentArchiveTimeLimit)) || got.After(time.Now().Add(attachmentArchiveTimeLimit)) {
			return fmt.Errorf("the write deadline must be %v after taking the slot, got %v (started %v)", attachmentArchiveTimeLimit, got, started)
		}
		refused := errors.New("deadline not supported")
		if err := Attachment().DownloadArchive(ctx, []int64{id}, func(int64, time.Time) (io.Writer, error) { return nil, refused }); !errors.Is(err, refused) {
			return fmt.Errorf("a writer that cannot take the deadline must stop the download, got %v", err)
		}
		if err := Attachment().DownloadArchive(ctx, []int64{id}, discardArchive); err != nil {
			return fmt.Errorf("the slot must be released after a timed-out or refused write, got %v", err)
		}
		return nil
	})
}
