package safelog

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
	"vogo/internal/library/i18n"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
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
