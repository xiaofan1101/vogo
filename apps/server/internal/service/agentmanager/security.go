package agentmanager

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	agentmodel "vogo/internal/model/agentmanager"
)

const internalWireErrorMessage = "系统内部错误，请稍后重试"

var safeEnvelopeIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

func certificateMatchesAgent(certificate *x509.Certificate, tenantID, environment, machineID, agentType, agentID string) bool {
	if certificate == nil || strings.TrimSpace(tenantID) == "" || strings.TrimSpace(environment) == "" ||
		strings.TrimSpace(machineID) == "" || strings.TrimSpace(agentType) == "" || strings.TrimSpace(agentID) == "" {
		return false
	}
	expectedTenantURI := (&url.URL{
		Scheme: "spiffe",
		Host:   "vogo",
		Path:   "/tenant/" + tenantID + "/environment/" + environment + "/machine/" + machineID + "/agent/" + agentType + "/" + agentID,
	}).String()
	for _, uri := range certificate.URIs {
		if uri == nil {
			continue
		}
		if uri.String() == expectedTenantURI {
			return true
		}
	}
	return false
}

func certificateFingerprint(certificate *x509.Certificate) string {
	if certificate == nil {
		return ""
	}
	digest := sha256.Sum256(certificate.Raw)
	return strings.ToUpper(hex.EncodeToString(digest[:]))
}

func validateInboundEnvelope(envelope agentmodel.Envelope, channel agentmodel.Channel) error {
	if !safeEnvelopeIDPattern.MatchString(envelope.ID) {
		return inputerror.New(consts.CodeParamInvalid, "agent.message_id_invalid")
	}
	if envelope.Error != nil {
		return inputerror.New(consts.CodeParamInvalid, "agent.message_error_not_allowed")
	}
	if !messageAllowed(channel, envelope.Type) {
		return inputerror.New(consts.CodeParamInvalid, "agent.message_channel_mismatch")
	}
	return nil
}

func messageAllowed(channel agentmodel.Channel, messageType string) bool {
	switch channel {
	case agentmodel.ChannelControl:
		return messageType == agentmodel.MessageCommandAck
	case agentmodel.ChannelTask:
		return messageType == agentmodel.MessagePoll
	case agentmodel.ChannelReport:
		switch messageType {
		case agentmodel.MessageRegister, agentmodel.MessageHeartbeat, agentmodel.MessageStart, agentmodel.MessageRenew, agentmodel.MessageComplete:
			return true
		}
	case agentmodel.ChannelLog:
		return messageType == agentmodel.MessageLogs
	case agentmodel.ChannelConfig:
		return messageType == agentmodel.MessageConfigGet
	case agentmodel.ChannelDiagnostic:
		switch messageType {
		case agentmodel.MessageDiagnosticReport, agentmodel.MessageProfileChunk, agentmodel.MessageProfileFinish:
			return true
		}
	}
	return false
}

func safeWireError(err error) *agentmodel.WireError {
	if tenancy.IsMaintenanceError(err) {
		return &agentmodel.WireError{Code: agentmodel.WireCodeTenantMaintenance, Message: wireErrorMessage(err), Retryable: true}
	}
	code := gerror.Code(err).Code()
	if safeClientCode(code) {
		return &agentmodel.WireError{Code: code, Message: wireErrorMessage(err), Retryable: false}
	}
	return &agentmodel.WireError{Code: consts.CodeError, Message: internalWireErrorMessage, Retryable: true}
}

// wireErrorMessage 是给 Agent 看的报错文字（默认语言）：太长、带换行或空的换成通用提示。
func wireErrorMessage(err error) string {
	message := ""
	if current := gerror.Current(err); current != nil {
		message = strings.TrimSpace(current.Error())
	}
	if message == "" || len(message) > 512 || strings.ContainsAny(message, "\r\n\x00") {
		message = "请求处理失败"
	}
	return message
}

func safeClientCode(code int) bool {
	return (code >= 10001 && code <= 10004) || (code >= 20001 && code <= 30099) ||
		code == gcode.CodeValidationFailed.Code() || code == gcode.CodeInvalidParameter.Code() ||
		code == gcode.CodeMissingParameter.Code() || code == gcode.CodeInvalidOperation.Code() ||
		code == gcode.CodeNotAuthorized.Code() || code == gcode.CodeSecurityReason.Code() ||
		code == gcode.CodeNotFound.Code() || code == gcode.CodeInvalidRequest.Code() ||
		code == gcode.CodeBusinessValidationFailed.Code() || code == gcode.CodeServerBusy.Code()
}

// 以下 Agent 接入和通道报错辅助函数的 key 是翻译表 agent.json 里的编码；Agent 通道上返回默认语言（中文）的提示。

func publicInputError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeParamInvalid, key, params...)
}

func publicInputWrap(key string, cause error, params ...i18n.Params) error {
	return keyedWrap(consts.CodeParamInvalid, key, cause, params)
}

func publicAuthError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeInvalidToken, key, params...)
}

func publicAdmissionError(key string, params ...i18n.Params) error {
	return inputerror.New(gcode.CodeServerBusy.Code(), key, params...)
}

func responseEnvelope(request agentmodel.Envelope, payload any, responseError error) (agentmodel.Envelope, error) {
	response := agentmodel.Envelope{ID: request.ID, Type: request.Type + ".result"}
	if responseError != nil {
		response.Error = safeWireError(responseError)
		return response, nil
	}
	if payload != nil {
		encoded, err := marshalPayload(payload)
		if err != nil {
			diagnosticErr := gerror.Wrap(err, "encode response")
			response.Error = safeWireError(diagnosticErr)
			return response, diagnosticErr
		}
		response.Payload = encoded
	}
	return response, nil
}
