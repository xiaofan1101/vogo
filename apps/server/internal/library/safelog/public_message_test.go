package safelog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 写进表的失败原因要存编码和参数，读出时按查看人语言渲染；数据库错误、URL 口令等不能随参数进表。
func TestPublicMessageStoresCodesAndHidesDiagnostics(t *testing.T) {
	dbErr := gerror.WrapCode(gcode.CodeDbOperationError, errors.New(`pq: duplicate key "uk_x"`), `UPDATE "sys_cron" SET "status"=1 WHERE "id"=42`)
	cases := map[string]struct {
		err      error
		zh, en   string
		hidden   []string
		storeKey string
	}{
		"coded error": {
			err: inputerror.Invalid("common.request_failed"), storeKey: "common.request_failed",
			zh: i18n.Text(i18n.ZhCN, "common.request_failed", nil), en: i18n.Text(i18n.EnUS, "common.request_failed", nil),
		},
		"database error under a plain wrapper": {
			err: fmt.Errorf("评估规则 7 失败: %w", dbErr), storeKey: DatabaseErrorKey,
			zh: "数据库操作失败，详见服务端日志", en: "A database operation failed. See the server logs for details.",
			hidden: []string{"UPDATE", "sys_cron"},
		},
		"wrapped database error keeps the outer code": {
			err: inputerror.Wrap(dbErr, "common.errors_joined", i18n.Params{"errors": "x"}), storeKey: "common.errors_joined",
			hidden: []string{"UPDATE", "sys_cron"},
		},
		"third-party text is kept but sanitized": {
			err: errors.New("dial https://user:secret@smtp.example.com/x?token=abc failed"), storeKey: RawTextKey,
			hidden: []string{"secret", "token=abc"},
		},
		"joined errors": {
			err: errors.Join(inputerror.Invalid("common.request_failed"), dbErr), storeKey: JoinedErrorsKey,
			zh: i18n.Text(i18n.ZhCN, "common.request_failed", nil) + "；数据库操作失败，详见服务端日志",
			en: i18n.Text(i18n.EnUS, "common.request_failed", nil) + "; A database operation failed. See the server logs for details.",
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			message := PublicMessage(test.err, 255)
			if message.Key != test.storeKey {
				t.Fatalf("key = %q, want %q", message.Key, test.storeKey)
			}
			raw, err := json.Marshal(i18n.EncodeParams(message.Params))
			if err != nil {
				t.Fatal(err)
			}
			stored := i18n.DecodeParams(string(raw))
			zh, en := i18n.Text(i18n.ZhCN, message.Key, stored), i18n.Text(i18n.EnUS, message.Key, stored)
			if test.zh != "" && zh != test.zh {
				t.Fatalf("zh = %q, want %q", zh, test.zh)
			}
			if test.en != "" && en != test.en {
				t.Fatalf("en = %q, want %q", en, test.en)
			}
			for _, secret := range test.hidden {
				if strings.Contains(string(raw), secret) || strings.Contains(zh, secret) {
					t.Fatalf("%q leaked: params=%s text=%s", secret, raw, zh)
				}
			}
		})
	}
	if message := PublicMessage(nil, 10); message.Key != "" {
		t.Fatalf("nil error = %+v", message)
	}
}

// Wrap 的报错不返回给调用方，但 errors.Is 仍能找到底层报错。
func TestWrapIsInternalAndKeepsTheCause(t *testing.T) {
	cause := errors.New("boom")
	err := inputerror.Wrap(cause, "common.errors_joined", i18n.Params{"errors": "x"})
	if !errors.Is(err, cause) {
		t.Fatal("errors.Is lost the cause")
	}
	if _, _, ok := inputerror.ClientText(context.Background(), err); ok {
		t.Fatal("internal error must not be returned to the caller")
	}
	if inputerror.Wrap(nil, "common.errors_joined") != nil {
		t.Fatal("Wrap(nil) must be nil")
	}
}
