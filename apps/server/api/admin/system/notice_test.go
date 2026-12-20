package system_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"

	inboxv1 "vogo/api/admin/system/inbox/v1"
	noticev1 "vogo/api/admin/system/notice/v1"
)

func TestNoticeDeliveryChannelsAcceptSupportedSelections(t *testing.T) {
	for _, channels := range [][]string{{"inbox"}, {"inbox", "email"}, {"inbox", "email", "sms"}} {
		if err := gvalid.New().Data(noticev1.DeliverySettingsInput{Channels: channels}).Run(context.Background()); err != nil {
			t.Fatalf("supported channels %v rejected: %v", channels, err)
		}
	}
}

func TestNoticeReadBatchAcceptsFullPageOfStringIDs(t *testing.T) {
	ids := make([]int64, 100)
	for i := range ids {
		ids[i] = 90071992547409931 + int64(i)
	}
	if err := gvalid.New().Data(inboxv1.ReadBatchReq{Ids: ids}).Run(context.Background()); err != nil {
		t.Fatalf("a page of notification IDs was rejected by string length: %v", err)
	}
}

// 公告会随收件箱轮询反复返回给所有收件人，内容与消息模板一样限长。
func TestNoticeContentIsLengthLimited(t *testing.T) {
	ok := noticev1.CreateReq{Fields: noticev1.Fields{Title: "维护通知", Content: strings.Repeat("字", 20000), Type: 1, TargetType: "all", Status: 1}}
	if err := gvalid.New().Data(ok).Run(context.Background()); err != nil {
		t.Fatalf("content within the limit must pass: %v", err)
	}
	tooLong := ok
	tooLong.Content = strings.Repeat("字", 20001)
	if err := gvalid.New().Data(tooLong).Run(context.Background()); err == nil {
		t.Fatal("content beyond 20000 characters must be rejected")
	}
}

// 备注随公告列表每页返回，与其他模块的备注一样限长。
func TestNoticeRemarkIsLengthLimited(t *testing.T) {
	ok := noticev1.CreateReq{Fields: noticev1.Fields{Title: "维护通知", Content: "内容", Type: 1, TargetType: "all", Status: 1, Remark: strings.Repeat("字", 500)}}
	if err := gvalid.New().Data(ok).Run(context.Background()); err != nil {
		t.Fatalf("a remark within the limit must pass: %v", err)
	}
	tooLong := ok
	tooLong.Remark = strings.Repeat("字", 501)
	if err := gvalid.New().Data(tooLong).Run(context.Background()); err == nil {
		t.Fatal("a remark beyond 500 characters must be rejected")
	}
}
