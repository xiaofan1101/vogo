package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"vogo/internal/security/jobpayload"
)

func TestNotificationRestoreCancelsAndRekeys(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("k", 32))
	key, err := jobpayload.Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	channel, err := jobpayload.EncryptJSONObject(key, "old", int64(1), notificationChannelPurpose, map[string]any{"password": "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := jobpayload.EncryptJSONObject(key, "old", int64(2), notificationPayloadPurpose, map[string]any{"receiver": "recipient@example.invalid", "smsTemplateId": int64(3)})
	if err != nil {
		t.Fatal(err)
	}
	encode := func(v any) json.RawMessage {
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	tables := map[string]json.RawMessage{
		"notification_channel":  encode([]map[string]any{{"id": 1, "tenant_id": "old", "status": 1, "settings": channel}}),
		"notification_delivery": encode([]map[string]any{{"id": 2, "tenant_id": "old", "notice_id": 999, "user_id": 998, "status": "sending", "payload": payload}}),
		"sms_template":          json.RawMessage(`[{"id":3,"tenant_id":"old"}]`),
		"admin_notice":          json.RawMessage(`[{"id":4,"tenant_id":"old","delivery_settings":{"channels":["sms"],"smsTemplateId":"3"}}]`),
	}
	if err := prepareNotificationRestore(tables); err != nil {
		t.Fatal(err)
	}
	seq := int64(100)
	r := newTenantRestoreRewriter("old", "new", func() int64 { seq++; return seq })
	r.jobPayloadKey = key
	result, err := r.rewriteTableSet(tables, []string{"notification_channel", "notification_delivery", "admin_notice", "sms_template"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decodeRestoreRows(result["notification_channel"])
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(rows[0]["status"]) != 2 {
		t.Fatal("restored channel enabled")
	}
	id := restoreInt64(rows[0]["id"])
	config, _, err := jobpayload.DecryptJSONObject(key, "new", id, notificationChannelPurpose, restoreJSONObject(rows[0]["settings"]))
	if err != nil || config["password"] != "fixture-secret" {
		t.Fatal("channel was not rekeyed")
	}
	if _, _, err := jobpayload.DecryptJSONObject(key, "old", int64(1), notificationChannelPurpose, restoreJSONObject(rows[0]["settings"])); err == nil {
		t.Fatal("old tenant can decrypt restored credential")
	}
	rows, err = decodeRestoreRows(result["notification_delivery"])
	if err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row["status"] != "cancelled" || restoreInt64(row["notice_id"]) != 0 || restoreInt64(row["user_id"]) != 0 {
		t.Fatal("restored outbound history is unsafe")
	}
	plain, _, err := jobpayload.DecryptJSONObject(key, "new", restoreInt64(row["id"]), notificationPayloadPurpose, restoreJSONObject(row["payload"]))
	if err != nil {
		t.Fatal(err)
	}
	template, _ := r.lookupReference("sms_template", int64(3))
	if restoreInt64(plain["smsTemplateId"]) != restoreInt64(template) {
		t.Fatal("delivery template reference was not remapped")
	}
	rows, err = decodeRestoreRows(result["admin_notice"])
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(restoreJSONObject(rows[0]["delivery_settings"])["smsTemplateId"]) != restoreInt64(template) {
		t.Fatal("announcement template reference was not remapped")
	}
}
