package safelog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 修复前定时任务、队列、短信和告警投递把 DiagnosticError（%+v）原样存库并返回前端：
// 内容带 Go 堆栈和构建机路径，数据库错误还带完整 SQL 和数值参数，长度不限。现在存的是 PublicMessage 的编码和参数。
func TestPublicMessageHidesStackSQLAndQueryStrings(t *testing.T) {
	dbErr := gerror.WrapCode(gcode.CodeDbOperationError, errors.New(`pq: duplicate key value violates unique constraint "uk_x"`),
		`UPDATE "sys_cron" SET "status"=1 WHERE "tenant_id"='default' AND "id"=42`)
	databaseText := i18n.Text(i18n.ZhCN, DatabaseErrorKey, nil)
	for name, test := range map[string]struct {
		err       error
		want      string
		forbidden []string
	}{
		"database error": {
			err: fmt.Errorf("评估规则 7 失败: %w", dbErr), want: databaseText,
			forbidden: []string{"UPDATE", "sys_cron", "42", "Stack"},
		},
		"joined errors": {
			err:       errors.Join(gerror.New("投递失败"), dbErr),
			want:      "投递失败；" + databaseText,
			forbidden: []string{"UPDATE", ".go:", "Stack"},
		},
		"stack trace": {err: gerror.New("任务执行失败"), want: "任务执行失败", forbidden: []string{"Stack", ".go:"}},
		"url query and credentials": {
			err:       errors.New("请求 https://user:secret@hook.example.com/path?token=abc#frag 失败\n第二行"),
			want:      "请求 https://hook.example.com/path 失败 第二行",
			forbidden: []string{"secret", "token", "abc", "\n"},
		},
		"secret fields": {err: errors.New(`password=hunter2 failed`), forbidden: []string{"hunter2"}},
	} {
		t.Run(name, func(t *testing.T) {
			message := PublicMessage(test.err, 500)
			got := i18n.Text(i18n.ZhCN, message.Key, message.Params)
			if test.want != "" && got != test.want {
				t.Fatalf("PublicMessage = %q, want %q", got, test.want)
			}
			for _, value := range test.forbidden {
				if strings.Contains(got, value) {
					t.Fatalf("PublicMessage leaked %q: %q", value, got)
				}
			}
		})
	}
}

func TestPublicTextIsSingleLineAndTruncatedByRune(t *testing.T) {
	got := PublicText(strings.Repeat("错", 600)+"\r\n尾", 500)
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) > 500 || strings.ContainsAny(got, "\r\n") {
		t.Fatalf("PublicText must return a valid single line of at most 500 characters, got %d characters", utf8.RuneCountInString(got))
	}
	if PublicText("  ", 500) != "" || PublicMessage(nil, 500).Key != "" {
		t.Fatal("empty input must stay empty")
	}
}

// Go 的 HTTP 客户端报错把地址放在引号里（Post "https://…": …），引号不能算进地址，否则会被编码成 %22。
func TestPublicTextKeepsTheQuotesAroundAnAddress(t *testing.T) {
	got := PublicText(`Post "http://127.0.0.1:18999/ingest?token=abc": dial tcp 127.0.0.1:18999: connect: connection refused`, 0)
	want := `Post "http://127.0.0.1:18999/ingest": dial tcp 127.0.0.1:18999: connect: connection refused`
	if got != want {
		t.Fatalf("PublicText = %q, want %q", got, want)
	}
}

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
