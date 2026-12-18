package sms

import "testing"

func TestNoticeTemplateRequiresFixedContent(t *testing.T) {
	for _, input := range []string{"", "  ", "{{code}}", "new {{phone}}", "{{ user }}", "{{unfinished"} {
		if noticeTemplate(input) {
			t.Errorf("accepted invalid notice template: %q", input)
		}
	}
	if !noticeTemplate("Your sign-in details have changed.") {
		t.Fatal("valid notice template rejected")
	}
}
