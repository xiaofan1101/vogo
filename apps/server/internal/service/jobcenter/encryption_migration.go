package jobcenter

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
)

const payloadBackfillBatchSize = 200

func allTenantIds(ctx context.Context) ([]string, error) {
	var rows []struct {
		Id string `json:"id"`
	}
	if err := g.DB().Ctx(ctx).Raw(`SELECT id FROM public.tenant WHERE deleted_at IS NULL ORDER BY id ASC`).Scan(&rows); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if id := strings.TrimSpace(row.Id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *Service) backfillEncryptedPayloads(ctx context.Context, key []byte) error {
	tenantIds, err := allTenantIds(ctx)
	if err != nil {
		return fmt.Errorf("list tenants for job payload encryption: %w", err)
	}
	if err = s.preflightEncryptedPayloads(ctx, key, tenantIds); err != nil {
		return err
	}
	for _, tenantId := range tenantIds {
		if err = s.backfillTenantEncryptedPayloads(ctx, key, tenantId); err != nil {
			return fmt.Errorf("encrypt legacy job payloads for tenant %s: %w", tenantId, err)
		}
	}
	return s.ensureAlertEventDedupeIndexes(ctx, tenantIds)
}

func (s *Service) preflightEncryptedPayloads(ctx context.Context, key []byte, tenantIds []string) error {
	for _, tenantId := range tenantIds {
		if err := s.preflightTenantEncryptedPayloads(ctx, key, tenantId); err != nil {
			return fmt.Errorf("validate encrypted job payloads for tenant %s: %w", tenantId, err)
		}
	}
	return nil
}

func (s *Service) preflightTenantEncryptedPayloads(ctx context.Context, key []byte, tenantId string) error {
	var definitionCursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var definitions []entity.JobDefinition
			if err := tx.Model(dao.JobDefinition.Table()).Ctx(tenantCtx).Fields("id,handler_params").
				Where("tenant_id=? AND id>?", tenantId, definitionCursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&definitions); err != nil {
				return err
			}
			processed = len(definitions)
			for _, row := range definitions {
				definitionCursor = row.Id
				if row.HandlerParams == nil {
					continue
				}
				if _, _, err := jobpayload.DecryptJSONObject(key, tenantId, row.Id, jobpayload.PurposeJobHandlerParams, row.HandlerParams.Map()); err != nil {
					return fmt.Errorf("job_definition %d: %w", row.Id, err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			break
		}
	}

	var executionCursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var executions []entity.JobExecution
			if err := tx.Model(dao.JobExecution.Table()).Ctx(tenantCtx).Fields("id,job_id,definition_snapshot,trigger_params").
				Where("tenant_id=? AND id>?", tenantId, executionCursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&executions); err != nil {
				return err
			}
			processed = len(executions)
			for _, row := range executions {
				executionCursor = row.Id
				if row.DefinitionSnapshot != nil {
					snapshot := row.DefinitionSnapshot.Map()
					if _, _, err := jobpayload.DecryptJSONObject(key, tenantId, row.JobId, jobpayload.PurposeExecutionHandlerParams,
						gjson.New(snapshot["handlerParams"]).Map()); err != nil {
						return fmt.Errorf("job_execution %d definition snapshot: %w", row.Id, err)
					}
				}
				if row.TriggerParams != nil {
					if _, _, err := jobpayload.DecryptJSONObject(key, tenantId, row.JobId, jobpayload.PurposeTriggerParams, row.TriggerParams.Map()); err != nil {
						return fmt.Errorf("job_execution %d trigger params: %w", row.Id, err)
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			break
		}
	}

	var ruleCursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var rules []entity.JobAlertRule
			if err := tx.Model(dao.JobAlertRule.Table()).Ctx(tenantCtx).Fields("id,receivers").
				Where("tenant_id=? AND id>?", tenantId, ruleCursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&rules); err != nil {
				return err
			}
			processed = len(rules)
			for _, row := range rules {
				ruleCursor = row.Id
				for _, receiver := range jsonStringArray(row.Receivers) {
					if _, _, err := jobpayload.DecryptText(key, tenantId, row.Id, jobpayload.PurposeAlertRuleReceiver, receiver); err != nil {
						return fmt.Errorf("job_alert_rule %d receiver: %w", row.Id, err)
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			break
		}
	}

	var eventCursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var events []entity.JobAlertEvent
			if err := tx.Model(dao.JobAlertEvent.Table()).Ctx(tenantCtx).Fields("id,receiver").
				Where("tenant_id=? AND id>?", tenantId, eventCursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&events); err != nil {
				return err
			}
			processed = len(events)
			for _, row := range events {
				eventCursor = row.Id
				if _, _, err := jobpayload.DecryptText(key, tenantId, row.Id, jobpayload.PurposeAlertEventReceiver, row.Receiver); err != nil {
					return fmt.Errorf("job_alert_event %d receiver: %w", row.Id, err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			return nil
		}
	}

}

func (s *Service) ensureAlertEventDedupeIndexes(ctx context.Context, tenantIds []string) error {
	for _, tenantId := range tenantIds {
		if err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			if _, err := tx.ExecContext(tenantCtx, `DROP INDEX IF EXISTS uk_job_alert_event_dedupe`); err != nil {
				return err
			}
			_, err := tx.ExecContext(tenantCtx, `CREATE UNIQUE INDEX IF NOT EXISTS uk_job_alert_event_dedupe_v2
				ON job_alert_event (tenant_id,dedupe_key,channel) WHERE deleted_at IS NULL`)
			return err
		}); err != nil {
			return fmt.Errorf("upgrade alert event dedupe index for tenant %s: %w", tenantId, err)
		}
	}
	return nil
}

func (s *Service) backfillTenantEncryptedPayloads(ctx context.Context, key []byte, tenantId string) error {
	if err := s.backfillJobDefinitions(ctx, key, tenantId); err != nil {
		return err
	}
	if err := s.backfillJobExecutions(ctx, key, tenantId); err != nil {
		return err
	}
	if err := s.backfillAlertRules(ctx, key, tenantId); err != nil {
		return err
	}
	return s.backfillAlertEvents(ctx, key, tenantId)
}

func (s *Service) backfillJobDefinitions(ctx context.Context, key []byte, tenantId string) error {
	var cursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var rows []entity.JobDefinition
			if err := tx.Model(dao.JobDefinition.Table()).Ctx(tenantCtx).Fields("id,tenant_id,handler_params").
				Where("tenant_id=? AND id>?", tenantId, cursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				params := map[string]any{}
				if row.HandlerParams != nil {
					params = row.HandlerParams.Map()
				}
				encrypted, changed, err := jobpayload.EnsureJSONObjectEncrypted(key, tenantId, row.Id, jobpayload.PurposeJobHandlerParams, params)
				if err != nil {
					return fmt.Errorf("job_definition %d: %w", row.Id, err)
				}
				if changed {
					if _, err = tx.Model(dao.JobDefinition.Table()).Ctx(tenantCtx).Where(do.JobDefinition{Id: row.Id, TenantId: tenantId}).
						Data(do.JobDefinition{HandlerParams: gjson.New(encrypted)}).Update(); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			return nil
		}
	}
}

func (s *Service) backfillJobExecutions(ctx context.Context, key []byte, tenantId string) error {
	var cursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var rows []entity.JobExecution
			if err := tx.Model(dao.JobExecution.Table()).Ctx(tenantCtx).Fields("id,tenant_id,job_id,definition_snapshot,trigger_params").
				Where("tenant_id=? AND id>?", tenantId, cursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				snapshot := map[string]any{}
				if row.DefinitionSnapshot != nil {
					snapshot = row.DefinitionSnapshot.Map()
				}
				handlerParams := gjson.New(snapshot["handlerParams"]).Map()
				encryptedHandlerParams, snapshotChanged, err := jobpayload.EnsureJSONObjectEncrypted(key, tenantId, row.JobId, jobpayload.PurposeExecutionHandlerParams, handlerParams)
				if err != nil {
					return fmt.Errorf("job_execution %d definition snapshot: %w", row.Id, err)
				}
				if snapshotChanged {
					snapshot["handlerParams"] = encryptedHandlerParams
				}
				triggerParams := map[string]any{}
				if row.TriggerParams != nil {
					triggerParams = row.TriggerParams.Map()
				}
				encryptedTriggerParams, triggerChanged, err := jobpayload.EnsureJSONObjectEncrypted(key, tenantId, row.JobId, jobpayload.PurposeTriggerParams, triggerParams)
				if err != nil {
					return fmt.Errorf("job_execution %d trigger params: %w", row.Id, err)
				}
				if snapshotChanged || triggerChanged {
					if _, err = tx.Model(dao.JobExecution.Table()).Ctx(tenantCtx).Where(do.JobExecution{Id: row.Id, TenantId: tenantId}).Data(do.JobExecution{
						DefinitionSnapshot: gjson.New(snapshot), TriggerParams: gjson.New(encryptedTriggerParams),
					}).Update(); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			return nil
		}
	}
}

func (s *Service) backfillAlertRules(ctx context.Context, key []byte, tenantId string) error {
	var cursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var rows []entity.JobAlertRule
			if err := tx.Model(dao.JobAlertRule.Table()).Ctx(tenantCtx).Fields("id,tenant_id,receivers").
				Where("tenant_id=? AND id>?", tenantId, cursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				receivers := jsonStringArray(row.Receivers)
				changed := false
				for index, receiver := range receivers {
					encrypted, receiverChanged, err := jobpayload.EnsureTextEncrypted(key, tenantId, row.Id, jobpayload.PurposeAlertRuleReceiver, receiver)
					if err != nil {
						return fmt.Errorf("job_alert_rule %d receiver: %w", row.Id, err)
					}
					receivers[index], changed = encrypted, changed || receiverChanged
				}
				if changed {
					if _, err := tx.Model(dao.JobAlertRule.Table()).Ctx(tenantCtx).Where(do.JobAlertRule{Id: row.Id, TenantId: tenantId}).
						Data(do.JobAlertRule{Receivers: gjson.New(receivers)}).Update(); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			return nil
		}
	}
}

func (s *Service) backfillAlertEvents(ctx context.Context, key []byte, tenantId string) error {
	var cursor int64
	for {
		processed := 0
		err := s.withTenant(ctx, tenantId, func(tenantCtx context.Context, tx gdb.TX) error {
			var rows []entity.JobAlertEvent
			if err := tx.Model(dao.JobAlertEvent.Table()).Ctx(tenantCtx).Fields("id,tenant_id,rule_id,execution_id,event_type,channel,receiver,dedupe_key,payload").
				Where("tenant_id=? AND id>?", tenantId, cursor).Order("id ASC").Limit(payloadBackfillBatchSize).Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				plainReceiver, _, err := jobpayload.DecryptText(key, tenantId, row.Id, jobpayload.PurposeAlertEventReceiver, row.Receiver)
				if err != nil {
					return fmt.Errorf("job_alert_event %d receiver: %w", row.Id, err)
				}
				encrypted, receiverChanged, err := jobpayload.EnsureTextEncrypted(key, tenantId, row.Id, jobpayload.PurposeAlertEventReceiver, row.Receiver)
				if err != nil {
					return fmt.Errorf("job_alert_event %d receiver: %w", row.Id, err)
				}
				fingerprint := alertReceiverFingerprint(key, tenantId, row.RuleId, row.Channel, plainReceiver)
				payload := map[string]any{}
				if row.Payload != nil {
					payload = row.Payload.Map()
				}
				payloadChanged := fmt.Sprint(payload["receiverFingerprint"]) != fingerprint
				payload["receiverFingerprint"] = fingerprint
				dedupeKey := fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s", row.ExecutionId, row.EventType, row.RuleId, fingerprint)
				if receiverChanged || payloadChanged || row.DedupeKey != dedupeKey {
					if _, err = tx.Model(dao.JobAlertEvent.Table()).Ctx(tenantCtx).Where(do.JobAlertEvent{Id: row.Id, TenantId: tenantId}).
						Data(do.JobAlertEvent{Receiver: encrypted, DedupeKey: dedupeKey, Payload: gjson.New(payload)}).Update(); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if processed < payloadBackfillBatchSize {
			return nil
		}
	}
}
