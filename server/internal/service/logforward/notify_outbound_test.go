package logforward

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"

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

// 管理员关了「系统消息」就不发邮件，开着或从没设置过时照发；站内信在这之前已经写好，不受开关影响。
func TestNoticeOutboundFollowsTheSystemMessageSwitch(t *testing.T) {
	previousLoad, previousEmail := loadNoticeChannels, sendNoticeEmail
	t.Cleanup(func() { loadNoticeChannels, sendNoticeEmail = previousLoad, previousEmail })
	loadNoticeChannels = func(context.Context) (noticeOutboundChannels, error) {
		return noticeOutboundChannels{Email: &model.NotificationChannelInput{}}, nil
	}
	var sent []string
	sendNoticeEmail = func(_ context.Context, _ notification.SMTPConfig, receiver, _, _ string) error {
		sent = append(sent, receiver)
		return nil
	}

	dispatchNoticeOutbound(context.Background(), entity.LogForwardTarget{Id: 1, Name: "SIEM", Kind: "http"}, "t1", "租户", "started", []noticeContact{
		{Id: 1, Email: "on@example.com", Preferences: gjson.New(map[string]bool{"systemMessage": true})},
		{Id: 2, Email: "off@example.com", Preferences: gjson.New(map[string]bool{"systemMessage": false})},
		{Id: 3, Email: "unset@example.com"},
	})

	if !slices.Equal(sent, []string{"on@example.com", "unset@example.com"}) {
		t.Fatalf("emails went to %v, want only the administrators who keep system messages on", sent)
	}
}
