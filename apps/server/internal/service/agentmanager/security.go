package agentmanager

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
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
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "消息 ID 无效")
	}
	if envelope.Error != nil {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "请求消息不能携带 error")
	}
	if !messageAllowed(channel, envelope.Type) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "消息类型与通道不匹配")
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
		return messageType == agentmodel.MessageDiagnosticReport
	}
	return false
}

func safeWireError(err error) *agentmodel.WireError {
	code := gerror.Code(err).Code()
	if safeClientCode(code) {
		message := ""
		if current := gerror.Current(err); current != nil {
			message = strings.TrimSpace(current.Error())
		}
		if message == "" || len(message) > 512 || strings.ContainsAny(message, "\r\n\x00") {
			message = "请求处理失败"
		}
		return &agentmodel.WireError{Code: code, Message: message, Retryable: false}
	}
	return &agentmodel.WireError{Code: consts.CodeError, Message: internalWireErrorMessage, Retryable: true}
}

func safeClientCode(code int) bool {
	return (code >= 10001 && code <= 10004) || (code >= 20001 && code <= 30099) ||
		code == gcode.CodeValidationFailed.Code() || code == gcode.CodeInvalidParameter.Code() ||
		code == gcode.CodeMissingParameter.Code() || code == gcode.CodeInvalidOperation.Code() ||
		code == gcode.CodeNotAuthorized.Code() || code == gcode.CodeSecurityReason.Code() ||
		code == gcode.CodeNotFound.Code() || code == gcode.CodeInvalidRequest.Code() ||
		code == gcode.CodeBusinessValidationFailed.Code() || code == gcode.CodeServerBusy.Code()
}

func publicInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func publicInputWrap(message string, cause error) error {
	if cause == nil {
		return publicInputError(message)
	}
	return gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), cause, message)
}

func publicAuthError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), message)
}

func publicAdmissionError(message string) error {
	return gerror.NewCode(gcode.CodeServerBusy, message)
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
			diagnosticErr := fmt.Errorf("encode response: %w", err)
			response.Error = safeWireError(diagnosticErr)
			return response, diagnosticErr
		}
		response.Payload = encoded
	}
	return response, nil
}
