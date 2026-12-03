package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// SendSMSHTTPWithConfig 通过通用 HTTP 网关发送短信，协议见 docs/design/notification-center.md。
func SendSMSHTTPWithConfig(ctx context.Context, prepared SmsPreparedSend, phone, endpoint, token string, timeout time.Duration) (string, error) {
	if endpoint == "" || token == "" {
		return "", fmt.Errorf("SMS HTTP provider configuration is incomplete")
	}
	client, err := smsOutboundClient(ctx, endpoint, timeout)
	if err != nil {
		return "", err
	}
	return sendSMSHTTPRequest(ctx, client, prepared, phone, endpoint, token)
}

func sendSMSHTTPRequest(ctx context.Context, client *http.Client, prepared SmsPreparedSend, phone, endpoint, token string) (string, error) {
	payload, err := json.Marshal(map[string]any{"phone": phone, "templateCode": prepared.TemplateCode,
		"providerTemplateId": prepared.ProviderTemplateID, "signature": prepared.Signature,
		"content": prepared.Content, "variables": prepared.Variables})
	if err != nil {
		return "", fmt.Errorf("encode SMS request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("create SMS request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", "sms-"+prepared.RequestID)
	response, err := client.Do(request)
	if err != nil {
		return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP request failed"))
	}
	body, err := readSMSResponse(response)
	if err != nil {
		return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP response is invalid"))
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		if response.StatusCode >= http.StatusInternalServerError {
			return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP provider returned non-success status"))
		}
		return "", fmt.Errorf("SMS HTTP provider returned non-success status")
	}
	var result struct {
		MessageID string `json:"messageId"`
	}
	if len(body) > 0 && json.Unmarshal(body, &result) != nil {
		return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP response is invalid"))
	}
	return strings.TrimSpace(result.MessageID), nil
}
