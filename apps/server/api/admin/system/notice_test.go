package system

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"
)

func TestNoticeDeliveryChannelsAcceptSupportedSelections(t *testing.T) {
	for _, channels := range [][]string{{"inbox"}, {"inbox", "email"}, {"inbox", "email", "sms"}} {
		if err := gvalid.New().Data(NoticeDeliverySettingsInput{Channels: channels}).Run(context.Background()); err != nil {
			t.Fatalf("supported channels %v rejected: %v", channels, err)
		}
	}
}

func TestNoticeReadBatchAcceptsFullPageOfStringIDs(t *testing.T) {
	ids := make([]int64, 100)
	for i := range ids {
		ids[i] = 90071992547409931 + int64(i)
	}
	if err := gvalid.New().Data(NoticeInboxReadBatchReq{Ids: ids}).Run(context.Background()); err != nil {
		t.Fatalf("a page of notification IDs was rejected by string length: %v", err)
	}
}
