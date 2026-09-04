package jobcenter

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
)

func TestEncryptedPayloadRotationIsIdempotentAndRejectsWrongKey(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	s := &Service{started: make(chan struct{}), config: defaultRuntimeConfig()}
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", "12345678901234567890123456789012")
	t.Setenv("VOGO_JOB_CENTER_AES_KEY_ID", "v1")
	key, err := jobpayload.Key(ctx)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().UnixNano()
	tenantID := fmt.Sprintf("encit_%d", base)
	environmentID, configurationID, jobID, executionID, ruleID, eventID := int64(10), int64(11), int64(1000), int64(1001), int64(1002), int64(1003)
	code := fmt.Sprintf("enc_it_%d", base)
	if err = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		_, insertErr := tx.ExecContext(txCtx, `INSERT INTO public.tenant(id,name,schema_mode,schema_name,status)
			VALUES($1,$1,'shared','shared',1)`, tenantID)
		return insertErr
	}); err != nil {
		t.Fatal(err)
	}

	cleanup := func() {
		_ = s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
			for _, statement := range []string{
				"DELETE FROM job_alert_event WHERE tenant_id=$1",
				"DELETE FROM job_alert_rule WHERE tenant_id=$1",
				"DELETE FROM job_execution WHERE tenant_id=$1",
				"DELETE FROM job_definition WHERE tenant_id=$1",
				"DELETE FROM agent_configuration WHERE tenant_id=$1",
				"DELETE FROM agent_runtime_environment WHERE tenant_id=$1",
			} {
				_, _ = tx.ExecContext(tenantCtx, statement, tenantID)
			}
			return nil
		})
		_ = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
			_, deleteErr := tx.ExecContext(txCtx, "DELETE FROM public.tenant WHERE id=$1", tenantID)
			return deleteErr
		})
	}
	t.Cleanup(cleanup)

	jobParams, err := jobpayload.EncryptJSONObject(key, tenantID, jobID, jobpayload.PurposeJobHandlerParams, map[string]any{
		"url": "https://example.com", "headers": map[string]any{"Authorization": "Bearer secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshotParams, err := jobpayload.EncryptJSONObject(key, tenantID, jobID, jobpayload.PurposeExecutionHandlerParams, map[string]any{"url": "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	triggerParams, err := jobpayload.EncryptJSONObject(key, tenantID, jobID, jobpayload.PurposeTriggerParams, map[string]any{"Authorization": "Bearer trigger-secret"})
	if err != nil {
		t.Fatal(err)
	}
	ruleReceiver, err := jobpayload.EncryptText(key, tenantID, ruleID, jobpayload.PurposeAlertRuleReceiver, "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	eventReceiver, err := jobpayload.EncryptText(key, tenantID, eventID, jobpayload.PurposeAlertEventReceiver, "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}

	err = s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(tenantCtx, `INSERT INTO agent_runtime_environment
			(id,tenant_id,code,name,is_default,status)
			VALUES($1,$2,$3,$3,true,'enabled')`, environmentID, tenantID, code); err != nil {
			return err
		}
		if _, err := tx.ExecContext(tenantCtx, `INSERT INTO agent_configuration
			(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,status)
			VALUES($1,$2,$3,'task','round_robin','serial',1,'enabled')`, configurationID, tenantID, environmentID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(tenantCtx, `INSERT INTO job_definition
			(id,tenant_id,runtime_environment_id,code,name,schedule_type,handler_type,handler_params,status)
			VALUES($1,$2,$3,$4,$4,'none','http',$5::jsonb,'enabled')`,
			jobID, tenantID, environmentID, code, gjson.New(jobParams).MustToJsonString()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(tenantCtx, `INSERT INTO job_execution
			(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,definition_snapshot,trigger_params)
			VALUES($1,$2,$3,$4,$5,$5,'manual',$6,'queued',$7::jsonb,$8::jsonb)`, executionID, tenantID, jobID, environmentID, code, code,
			gjson.New(map[string]any{"handlerType": "http", "handlerParams": snapshotParams, "deptId": 0, "createdBy": 1}).MustToJsonString(),
			gjson.New(triggerParams).MustToJsonString()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(tenantCtx, `INSERT INTO job_alert_rule
			(id,tenant_id,job_id,name,event_types,channel,receivers,status)
			VALUES($1,$2,$3,$4,'["failed"]'::jsonb,'email',$5::jsonb,'enabled')`, ruleID, tenantID, jobID, code, gjson.New([]string{ruleReceiver}).MustToJsonString()); err != nil {
			return err
		}
		_, err := tx.ExecContext(tenantCtx, `INSERT INTO job_alert_event
			(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload)
			VALUES($1,$2,$3,$4,$5,'failed','email',$6,$7,'queued','{}'::jsonb)`, eventID, tenantID, ruleID, jobID, executionID, eventReceiver, code)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = s.rotateTenantEncryptedPayloads(ctx, key, tenantID); err != nil {
		t.Fatal(err)
	}
	first := readEncryptedRotationState(t, ctx, s, tenantID, jobID, executionID, ruleID, eventID)
	if err = s.rotateTenantEncryptedPayloads(ctx, key, tenantID); err != nil {
		t.Fatal(err)
	}
	second := readEncryptedRotationState(t, ctx, s, tenantID, jobID, executionID, ruleID, eventID)
	if first != second {
		t.Fatalf("idempotent rotation rewrote ciphertext:\nfirst=%s\nsecond=%s", first, second)
	}
	if err = s.preflightEncryptedPayloads(ctx, []byte("abcdefghijklmnopqrstuvwxyz123456"), []string{tenantID}); err == nil {
		t.Fatal("wrong key must fail closed on existing encrypted rows")
	}
	if afterWrongKey := readEncryptedRotationState(t, ctx, s, tenantID, jobID, executionID, ruleID, eventID); afterWrongKey != second {
		t.Fatalf("wrong-key preflight mutated encrypted rows:\nbefore=%s\nafter=%s", second, afterWrongKey)
	}
}

func readEncryptedRotationState(t *testing.T, ctx context.Context, s *Service, tenantID string, jobID, executionID, ruleID, eventID int64) string {
	t.Helper()
	var state struct {
		JobHandler string `json:"job_handler"`
		Snapshot   string `json:"snapshot"`
		Trigger    string `json:"trigger"`
		Receivers  string `json:"receivers"`
		Receiver   string `json:"receiver"`
		Payload    string `json:"payload"`
		DedupeKey  string `json:"dedupe_key"`
	}
	err := s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		return tx.Ctx(tenantCtx).Raw(`SELECT
			(SELECT handler_params::text FROM job_definition WHERE tenant_id=$5 AND id=$1) AS job_handler,
			(SELECT definition_snapshot::text FROM job_execution WHERE tenant_id=$5 AND id=$2) AS snapshot,
			(SELECT trigger_params::text FROM job_execution WHERE tenant_id=$5 AND id=$2) AS trigger,
			(SELECT receivers::text FROM job_alert_rule WHERE tenant_id=$5 AND id=$3) AS receivers,
			(SELECT receiver FROM job_alert_event WHERE tenant_id=$5 AND id=$4) AS receiver,
			(SELECT payload::text FROM job_alert_event WHERE tenant_id=$5 AND id=$4) AS payload,
			(SELECT dedupe_key FROM job_alert_event WHERE tenant_id=$5 AND id=$4) AS dedupe_key`, jobID, executionID, ruleID, eventID, tenantID).Scan(&state)
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"job handler": state.JobHandler, "snapshot": state.Snapshot, "trigger": state.Trigger,
		"rule receivers": state.Receivers, "event receiver": state.Receiver,
	} {
		if value == "" || value == "{}" || value == "ops@example.com" {
			t.Fatalf("%s was not encrypted: %q", name, value)
		}
	}
	var job entity.JobDefinition
	var execution entity.JobExecution
	if err = s.withTenant(ctx, tenantID, func(tenantCtx context.Context, tx gdb.TX) error {
		if scanErr := tx.Model(dao.JobDefinition.Table()).Ctx(tenantCtx).Where(do.JobDefinition{Id: jobID, TenantId: tenantID}).Scan(&job); scanErr != nil {
			return scanErr
		}
		return tx.Model(dao.JobExecution.Table()).Ctx(tenantCtx).Where(do.JobExecution{Id: executionID, TenantId: tenantID}).Scan(&execution)
	}); err != nil {
		t.Fatal(err)
	}
	key, keyErr := jobpayload.Key(ctx)
	if keyErr != nil {
		t.Fatal(keyErr)
	}
	if _, encrypted, decryptErr := jobpayload.DecryptJSONObject(key, tenantID, jobID, jobpayload.PurposeJobHandlerParams, job.HandlerParams.Map()); decryptErr != nil || !encrypted {
		t.Fatalf("job payload decrypt failed: encrypted=%v err=%v", encrypted, decryptErr)
	}
	if _, encrypted, decryptErr := jobpayload.DecryptJSONObject(key, tenantID, jobID, jobpayload.PurposeTriggerParams, execution.TriggerParams.Map()); decryptErr != nil || !encrypted {
		t.Fatalf("trigger payload decrypt failed: encrypted=%v err=%v", encrypted, decryptErr)
	}
	return gjson.New(state).MustToJsonString()
}
