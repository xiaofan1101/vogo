package sms

import (
	"slices"
	"testing"

	"vogo/internal/model"
)

// 手动发送的弹窗打开时用空变量预览，拿到要逐个填写的变量：按在正文里首次出现的顺序、不重复，没填的显示成 [变量名]；
// 没有变量的模板返回空列表。
func TestSmsPreviewListsTheVariablesToFillInOrderPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	create := func(code, content string) int64 {
		id, err := New().TemplateCreate(fx.ctx, &model.SmsTemplateCreateInput{Code: code, Name: code, Content: content, Signature: "测试", Status: 1})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	for _, tc := range []struct {
		code, content, want string
		variables           []string
	}{
		{"ordered", "{{name}} 您好，订单 {{amount}} 元，{{name}} 请查收", "[name] 您好，订单 [amount] 元，[name] 请查收", []string{"name", "amount"}},
		{"fixed", "系统今晚维护", "系统今晚维护", []string{}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			output, err := New().Preview(fx.ctx, &model.SmsPreviewInput{TemplateId: create(tc.code, tc.content)})
			if err != nil {
				t.Fatal(err)
			}
			if output.Content != tc.want || output.Variables == nil || !slices.Equal(output.Variables, tc.variables) {
				t.Fatalf("Preview() = %q %v, want %q %v", output.Content, output.Variables, tc.want, tc.variables)
			}
		})
	}
}
