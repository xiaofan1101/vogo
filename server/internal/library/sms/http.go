package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// sendHTTP 通过通用 HTTP 网关发送短信，协议见 docs/vogo/features/system/notification-center.md。
func sendHTTP(ctx context.Context, config Config, prepared Message, phone string, timeout time.Duration) (string, error) {
	endpoint, token := config.Endpoint, config.Token
	if endpoint == "" || token == "" {
		return "", smsProviderError("sms.provider_config_incomplete", smsProviderNameHTTP)
	}
	return sendSMSHTTPRequest(ctx, smsOutboundClient(timeout), prepared, phone, endpoint, token)
}

func sendSMSHTTPRequest(ctx context.Context, client *http.Client, prepared Message, phone, endpoint, token string) (string, error) {
	payload, err := json.Marshal(map[string]any{"phone": phone, "templateCode": prepared.TemplateCode,
		"providerTemplateId": prepared.ProviderTemplateID, "signature": prepared.Signature,
		"content": prepared.Content, "variables": prepared.Variables})
	if err != nil {
		return "", inputerror.Wrap(err, "sms.request_build_failed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", inputerror.Wrap(err, "sms.request_build_failed")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", "sms-"+prepared.RequestID)
	response, err := outboundhttp.Do(client, request)
	if err != nil {
		return "", smsRequestFailed(smsProviderNameHTTP, err)
	}
	if outboundhttp.IsRedirect(response.StatusCode) {
		_ = response.Body.Close()
		return "", smsRedirected(smsProviderNameHTTP, response.StatusCode)
	}
	body, err := readSMSResponse(response)
	if err != nil {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_invalid", smsProviderNameHTTP))
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		if response.StatusCode >= http.StatusInternalServerError {
			return "", smsUnknownDelivery(smsProviderHTTPStatus(smsProviderNameHTTP, response.StatusCode))
		}
		return "", smsSendFailedHTTP(smsProviderNameHTTP, response.StatusCode)
	}
	var result struct {
		MessageID string `json:"messageId"`
	}
	if len(body) > 0 && json.Unmarshal(body, &result) != nil {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_invalid", smsProviderNameHTTP))
	}
	return strings.TrimSpace(result.MessageID), nil
}
