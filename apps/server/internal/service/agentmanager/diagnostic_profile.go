package agentmanager

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/diagnostics"
	"vogo/internal/library/i18n"
	agentmodel "vogo/internal/model/agentmanager"
)

const (
	// profileCommandPrefix 是采集剖析命令的编号前缀，后面是采集编号；应答、分片和结果都带这个编号。
	profileCommandPrefix = "profile:"
	profileCommandType   = "profile"
	// maxProfileErrorBytes 是 Agent 报回的失败原因的长度上限。
	maxProfileErrorBytes = 512
)

func profileCommandID(id string) string {
	return profileCommandPrefix + id
}

// parseProfileCommandID 从命令编号取出采集编号；不是采集命令时返回 false。
func parseProfileCommandID(commandID string) (string, bool) {
	id, found := strings.CutPrefix(commandID, profileCommandPrefix)
	return id, found
}

// profileCommands 返回发给这台 Agent、还没被领取的采集命令。读取失败只记日志，不影响任务命令下发。
func profileCommands(ctx context.Context, identity agentmodel.Identity) []agentmodel.Outbound {
	requests, err := diagnostics.PendingForAgent(ctx, identity.TenantId, strconv.FormatInt(identity.AgentRecordId, 10), time.Now())
	if err != nil {
		g.Log().Warningf(ctx, "读取 Agent 诊断采集请求失败 tenant=%s agent=%s error=%s",
			safeLogValue(identity.TenantId), safeLogValue(identity.AgentId), agentManagerLogDetail(err))
		return nil
	}
	result := make([]agentmodel.Outbound, 0, len(requests))
	for _, request := range requests {
		id := profileCommandID(request.ID)
		types := make([]string, 0, len(request.ProfileTypes))
		for _, profileType := range request.ProfileTypes {
			types = append(types, string(profileType))
		}
		result = append(result, agentmodel.Outbound{
			Channel: agentmodel.ChannelControl, Type: agentmodel.MessageCommand, Key: id,
			Payload: agentmodel.TaskCommand{Id: id, Type: profileCommandType, ProfileTypes: types, Seconds: request.Seconds},
		})
	}
	return result
}

func profileRequest(identity agentmodel.Identity, id string) diagnostics.Request {
	return diagnostics.Request{
		TenantID: identity.TenantId, TargetType: diagnostics.TargetAgent,
		TargetID: strconv.FormatInt(identity.AgentRecordId, 10), ID: id,
	}
}

// profileRecord 读取发给这台 Agent 的采集说明：编号格式不对、不存在或发给别的 Agent 的一律按不存在处理。
func profileRecord(ctx context.Context, identity agentmodel.Identity, id string) (diagnostics.Record, error) {
	if !diagnostics.ValidID(id) {
		return diagnostics.Record{}, publicInputError("agent.profile_not_found")
	}
	record, err := diagnostics.DefaultStore.Load(ctx, identity.TenantId, id)
	if err != nil || record.TargetType != diagnostics.TargetAgent ||
		record.TargetID != strconv.FormatInt(identity.AgentRecordId, 10) {
		return diagnostics.Record{}, publicInputError("agent.profile_not_found")
	}
	return record, nil
}

// profileAck 处理 Agent 对采集命令的应答：accepted 表示开始采集（领取请求），failed 表示 Agent 拒绝（队列满等）。
func profileAck(ctx context.Context, identity agentmodel.Identity, id string, request agentmodel.TaskCommandAckRequest) error {
	if strings.TrimSpace(request.AgentId) != identity.AgentId {
		return publicAuthError("agent.credential_agent_id_mismatch")
	}
	record, err := profileRecord(ctx, identity, id)
	if err != nil {
		return err
	}
	claimed, err := diagnostics.Claim(ctx, profileRequest(identity, id))
	if err != nil {
		return err
	}
	now := time.Now()
	switch request.Status {
	case "accepted":
		if !claimed {
			// 同一次开始的重复应答照常返回；其余（已过期限、已删除、已结束）让 Agent 放弃。
			if record.DisplayStatus(now) == diagnostics.StatusCollecting {
				return nil
			}
			return publicInputError("agent.profile_not_pending")
		}
		_, err = diagnostics.DefaultStore.Update(ctx, identity.TenantId, id, func(current *diagnostics.Record) error {
			if current.DisplayStatus(now) != diagnostics.StatusPending {
				return publicInputError("agent.profile_not_pending")
			}
			current.Status, current.StartedAt = diagnostics.StatusCollecting, &now
			return nil
		})
		return err
	case "failed":
		return diagnostics.DefaultStore.Fail(ctx, identity.TenantId, id, i18n.M("diagnostics.error_agent_rejected"), truncateProfileError(request.Message))
	default:
		return publicInputError("agent.profile_ack_status_invalid")
	}
}

// profileChunk 接收回传的一片，存进数据库。
func profileChunk(ctx context.Context, identity agentmodel.Identity, chunk agentmodel.ProfileChunk) error {
	id, isProfile := parseProfileCommandID(chunk.Id)
	if !isProfile {
		return publicInputError("agent.profile_not_found")
	}
	if _, err := profileRecord(ctx, identity, id); err != nil {
		return err
	}
	data, err := base64.StdEncoding.Strict().DecodeString(chunk.Data)
	if err != nil || len(data) == 0 || len(data) > diagnostics.ChunkBytes || chunk.Seq < 0 {
		return publicInputError("agent.profile_chunk_invalid")
	}
	err = diagnostics.DefaultStore.AppendChunk(ctx, identity.TenantId, id, chunk.Seq, data)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, diagnostics.ErrChunkOutOfOrder):
		return publicInputError("agent.profile_chunk_unexpected")
	case errors.Is(err, diagnostics.ErrFileTooLarge):
		reason, _ := diagnostics.FailureReason(err)
		if failErr := diagnostics.DefaultStore.Fail(ctx, identity.TenantId, id, reason, ""); failErr != nil {
			return failErr
		}
		return publicInputError("agent.profile_too_large")
	default:
		return err
	}
}

// profileResult 处理 Agent 报告的采集结果：completed 时核对大小和摘要后改成已完成，failed 时记下原因。
func profileResult(ctx context.Context, identity agentmodel.Identity, result agentmodel.ProfileResult) error {
	id, isProfile := parseProfileCommandID(result.Id)
	if !isProfile {
		return publicInputError("agent.profile_not_found")
	}
	if _, err := profileRecord(ctx, identity, id); err != nil {
		return err
	}
	switch result.Status {
	case "completed":
		if result.Size <= 0 || result.Size > diagnostics.MaxFileBytes || !validSHA256(result.Sha256) {
			return publicInputError("agent.profile_result_invalid")
		}
		err := diagnostics.DefaultStore.FinishUpload(ctx, identity.TenantId, id, result.Size, result.Sha256)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, diagnostics.ErrChunkOutOfOrder):
			return publicInputError("agent.profile_chunk_unexpected")
		case errors.Is(err, diagnostics.ErrChecksumMismatch), errors.Is(err, diagnostics.ErrInvalidBundle):
			reason, _ := diagnostics.FailureReason(err)
			if failErr := diagnostics.DefaultStore.Fail(ctx, identity.TenantId, id, reason, ""); failErr != nil {
				return failErr
			}
			if errors.Is(err, diagnostics.ErrInvalidBundle) {
				return publicInputError("agent.profile_bundle_invalid")
			}
			return publicInputError("agent.profile_checksum_mismatch")
		default:
			return err
		}
	case "failed":
		return diagnostics.DefaultStore.Fail(ctx, identity.TenantId, id, i18n.M("diagnostics.error_agent_failed"), truncateProfileError(result.Error))
	default:
		return publicInputError("agent.profile_result_invalid")
	}
}

func validSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32
}

func truncateProfileError(message string) string {
	message = strings.TrimSpace(message)
	if len(message) > maxProfileErrorBytes {
		message = message[:maxProfileErrorBytes]
	}
	return strings.ToValidUTF8(message, "")
}
