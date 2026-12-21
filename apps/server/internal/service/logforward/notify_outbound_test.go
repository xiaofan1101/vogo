package logforward

import (
	"context"
	"testing"
	"time"

	"vogo/internal/library/notification"
	"vogo/internal/model"
	"vogo/internal/model/entity"
)

// waitNoticeOutbound 等发送协程把排队的站外通知发完。
func waitNoticeOutbound(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		noticeOutboundPending.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("queued log forward notices were not sent")
	}
}

// 站外通知交给发送协程，不等邮件发完：推送程序第一次发出某租户的日志、停用目标的请求提交后都要通知，
// 邮件服务器慢（单次最长 10 秒）时不能拖住外发或请求。队列满了也不等，只跳过这一条的邮件短信。
func TestQueuedNoticeOutboundDoesNotWaitForTheMailServer(t *testing.T) {
	release := make(chan struct{})
	sent := make(chan string, noticeOutboundQueueSize+2)
	previousLoad, previousEmail := loadNoticeChannels, sendNoticeEmail
	loadNoticeChannels = func(context.Context) (noticeOutboundChannels, error) {
		return noticeOutboundChannels{Email: &model.NotificationChannelInput{}}, nil
	}
	sendNoticeEmail = func(_ context.Context, _ notification.SMTPConfig, receiver, _, _ string) error {
		<-release
		sent <- receiver
		return nil
	}
	t.Cleanup(func() { loadNoticeChannels, sendNoticeEmail = previousLoad, previousEmail })

	job := noticeOutboundJob{target: entity.LogForwardTarget{Id: 1, Name: "SIEM", Kind: "http"}, tenantID: "t1", event: "started",
		contacts: []noticeContact{{Id: 7, Email: "admin@example.com"}}}
	queued := make(chan struct{})
	go func() {
		// 一条被慢邮件卡在发送协程里，其余塞满队列，再多一条：都要立即返回。
		for range noticeOutboundQueueSize + 2 {
			queueNoticeOutbound(context.Background(), job)
		}
		close(queued)
	}()
	select {
	case <-queued:
	case <-time.After(5 * time.Second):
		t.Fatal("queueing a notice waited for the mail server")
	}
	close(release)
	waitNoticeOutbound(t)
	if len(sent) == 0 || len(sent) > noticeOutboundQueueSize+1 {
		t.Fatalf("sent %d emails, want the queued ones sent and the overflow skipped", len(sent))
	}
}
