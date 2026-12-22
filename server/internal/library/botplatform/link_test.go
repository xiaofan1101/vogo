package botplatform

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const testLinkURL = "https://admin.example.com/admin/inbox?flow=1"

// 系统拼的链接要能点开：飞书、Lark 用链接标签，企业微信用 <a>，钉钉写出地址；正文里用户填写的链接仍是普通文字。
func TestPrivateMessageLink(t *testing.T) {
	message := testMessage
	message.Content, message.Link = `<a href="https://evil.example">点我</a>`, Link{Text: "查看流程", URL: testLinkURL}

	content, err := json.Marshal(feishuPost(Feishu, TargetUser, message))
	if err != nil {
		t.Fatal(err)
	}
	var post struct {
		Body struct {
			Content [][]map[string]string `json:"content"`
		} `json:"zh_cn"`
	}
	if err = json.Unmarshal(content, &post); err != nil {
		t.Fatal(err)
	}
	if rows := post.Body.Content; len(rows) != 2 || strings.Contains(rows[0][0]["text"], testLinkURL) || rows[1][0]["tag"] != "a" || rows[1][0]["href"] != testLinkURL || rows[1][0]["text"] != "查看流程" {
		t.Fatalf("feishu post = %s", content)
	}

	wecom := renderText(WeCom, TargetUser, message)
	if !strings.HasSuffix(wecom, `<a href="`+testLinkURL+`">查看流程</a>`) || strings.Count(wecom, "<") != 2 {
		t.Fatalf("wecom text = %q", wecom)
	}
	if dingtalk := renderText(DingTalk, TargetUser, message); !strings.HasSuffix(dingtalk, "\n\n查看流程\n"+testLinkURL) {
		t.Fatalf("dingtalk text = %q", dingtalk)
	}
}

// 没有链接时和以前一样，不多出空行；正文超长被截断时链接仍然完整。
func TestLinkSurvivesTruncation(t *testing.T) {
	if plain := renderText(WeCom, TargetUser, testMessage); strings.Contains(plain, "href") || strings.HasSuffix(plain, "\n") {
		t.Fatalf("text without a link = %q", plain)
	}
	long := Message{Title: "标题", Content: strings.Repeat("字", 700), OccurredAt: testMessage.OccurredAt, Link: Link{Text: "查看流程", URL: testLinkURL}}
	text := renderText(WeCom, TargetUser, long)
	if len(text) > weComTextLimit || !strings.Contains(text, "内容过长，已截断") || !strings.HasSuffix(text, `">查看流程</a>`) {
		t.Fatalf("truncated text is %d bytes: %q", len(text), text[len(text)-200:])
	}
}

// 走一遍真实的发送：飞书私信的请求里带着链接标签。
func TestFeishuPrivateMessageCarriesTheLink(t *testing.T) {
	tc := appCases()[Feishu]
	fake := &fakePlatform{t: t, replies: map[string][]reply{tc.tokenPath: {{code: 200, body: tc.token}}, tc.sendPath: {{code: 200, body: tc.sent}}}}
	message := testMessage
	message.Link = Link{Text: "查看流程", URL: testLinkURL}
	if result := fake.client().Send(context.Background(), tc.config, Target{Kind: TargetUser, ID: "user-1"}, message, "flow-1"); result.Status != StatusSent {
		t.Fatalf("%+v", result)
	}
	if content, _ := fake.calls[len(fake.calls)-1].body["content"].(string); !strings.Contains(content, `"tag":"a"`) || !strings.Contains(content, testLinkURL) {
		t.Fatalf("content = %s", content)
	}
}
