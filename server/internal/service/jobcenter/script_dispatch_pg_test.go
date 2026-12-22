package jobcenter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"vogo-agent-scriptspec"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

var testEchoScript = scriptspec.Spec{Type: "python", Name: "example_echo", Digest: strings.Repeat("a", 64), Params: []scriptspec.Param{
	{Name: "message", Type: "string", Required: true}, {Name: "password", Type: "string"},
}}

// insertScriptAgentTx 创建一个在线、有一个空闲槽位、报了 scripts 的 Task Agent。
func insertScriptAgentTx(ctx context.Context, tx gdb.TX, environmentID int64, version string, scripts []scriptspec.Spec) (int64, error) {
	agentID, err := insertTaskAgentTx(ctx, tx, environmentID, []string{"http", "python", "go"}, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	raw, err := json.Marshal(scripts)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE agent_node SET scripts=$3::jsonb, available_slots=1, version=$4, registered_at=NOW()
		WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, agentID, string(raw), version)
	return agentID, err
}

// triggerClaimableTx 触发任务，并把这次执行的尝试改成已可领取。
func triggerClaimableTx(ctx context.Context, tx gdb.TX, jobID, actor int64) (int64, error) {
	output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: jobID, OperatorId: actor})
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE job_execution_attempt SET available_at=NOW()-INTERVAL '1 minute' WHERE tenant_id=$1 AND execution_id=$2",
		consts.DefaultTenantId, output.ExecutionId)
	return output.ExecutionId, err
}

func claimAsTx(ctx context.Context, tx gdb.TX, environmentID, agentID int64) ([]jobmodel.AgentAssignment, error) {
	identity := jobmodel.AgentIdentity{TenantId: consts.DefaultTenantId, AgentRecordId: agentID, AgentId: fmt.Sprintf("r8j-agent-%d", agentID),
		RuntimeEnvironmentId: environmentID, EnvironmentCode: fmt.Sprintf("r7e-env-%d", environmentID), Status: "online"}
	return Default().claimAgentAssignments(ctx, tx, identity, []string{"http", "python", "go"}, 1)
}

// insertSecretScriptJobTx 创建一个 Python 内置脚本任务，password 是加密参数。
func insertSecretScriptJobTx(ctx context.Context, tx gdb.TX, environmentID int64, password string) (int64, error) {
	jobID, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environmentID, HandlerType: "python",
		Params: storedHandlerParams("python", map[string]any{"script": "example_echo", "params": map[string]any{"message": "hi"}}, []string{"password"})})
	if err != nil {
		return 0, err
	}
	encrypted, err := encryptJobSecrets(ctx, consts.DefaultTenantId, jobID, map[string]string{"password": password})
	if err != nil {
		return 0, err
	}
	_, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{Id: jobID, TenantId: consts.DefaultTenantId}).
		Data(do.JobDefinition{SecretParams: gjson.New(encrypted)}).Update()
	return jobID, err
}

// python、go 任务只分给报了这个内置脚本的 Agent；分配时记下 Agent 版本和 Python 脚本的内容摘要。
func TestScriptAttemptOnlyGoesToAgentsThatReportTheScriptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		goOnly, err := insertScriptAgentTx(ctx, tx, environment, "1.0.0", []scriptspec.Spec{{Type: "go", Name: "example_echo"}})
		if err != nil {
			return err
		}
		withScript, err := insertScriptAgentTx(ctx, tx, environment, "1.2.3", []scriptspec.Spec{testEchoScript})
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "python"})
		if err != nil {
			return err
		}
		if _, err = triggerClaimableTx(ctx, tx, job, f.Actor); err != nil {
			return err
		}
		if assignments, err := claimAsTx(ctx, tx, environment, goOnly); err != nil || len(assignments) != 0 {
			return fmt.Errorf("an agent without the Python script claimed it: %d %v", len(assignments), err)
		}
		assignments, err := claimAsTx(ctx, tx, environment, withScript)
		if err != nil || len(assignments) != 1 {
			return fmt.Errorf("the agent that reports the script must claim it: %d %v", len(assignments), err)
		}
		var attempt entity.JobExecutionAttempt
		if err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{Id: assignments[0].AttemptId}).Scan(&attempt); err != nil {
			return err
		}
		if attempt.AgentVersion != "1.2.3" || attempt.ScriptDigest != testEchoScript.Digest {
			return fmt.Errorf("attempt did not record the agent version and script digest: %q %q", attempt.AgentVersion, attempt.ScriptDigest)
		}
		return nil
	})
}

// 滚动升级时新旧 Agent 上同名脚本的参数不同：参数对不上的旧 Agent 不认领（任务填的参数它没声明，或它要求的必填参数任务没填），
// 参数对得上的 Agent 照常认领。
func TestScriptAttemptSkipsAgentsWhoseScriptParamsDoNotMatchPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		renamed := testEchoScript
		renamed.Params = []scriptspec.Param{{Name: "text", Type: "string", Required: true}}
		oldAgent, err := insertScriptAgentTx(ctx, tx, environment, "1.0.0", []scriptspec.Spec{renamed})
		if err != nil {
			return err
		}
		newAgent, err := insertScriptAgentTx(ctx, tx, environment, "1.2.3", []scriptspec.Spec{testEchoScript})
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "python",
			Params: storedHandlerParams("python", map[string]any{"script": "example_echo", "params": map[string]any{"message": "hi"}}, nil)})
		if err != nil {
			return err
		}
		if _, err = triggerClaimableTx(ctx, tx, job, f.Actor); err != nil {
			return err
		}
		if assignments, err := claimAsTx(ctx, tx, environment, oldAgent); err != nil || len(assignments) != 0 {
			return fmt.Errorf("an agent whose script params do not match claimed it: %d %v", len(assignments), err)
		}
		if assignments, err := claimAsTx(ctx, tx, environment, newAgent); err != nil || len(assignments) != 1 {
			return fmt.Errorf("the agent whose script params match must claim it: %d %v", len(assignments), err)
		}
		return nil
	})
}

// 加密参数的值只在发给 Agent 的启动命令里：执行快照只记名字，明文、密文都不存。
func TestDispatchSendsSecretsThatTheSnapshotDoesNotKeepPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		agent, err := insertScriptAgentTx(ctx, tx, environment, "1.2.3", []scriptspec.Spec{testEchoScript})
		if err != nil {
			return err
		}
		const password = "s3cret-value"
		job, err := insertSecretScriptJobTx(ctx, tx, environment, password)
		if err != nil {
			return err
		}
		execution, err := triggerClaimableTx(ctx, tx, job, f.Actor)
		if err != nil {
			return err
		}
		snapshot, err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{Id: execution}).Value("definition_snapshot")
		if err != nil {
			return err
		}
		if !strings.Contains(snapshot.String(), `"password"`) || strings.Contains(snapshot.String(), password) ||
			strings.Contains(snapshot.String(), "$vogoEncrypted") {
			return fmt.Errorf("execution snapshot must keep only the encrypted parameter name: %s", snapshot.String())
		}
		assignments, err := claimAsTx(ctx, tx, environment, agent)
		if err != nil || len(assignments) != 1 {
			return fmt.Errorf("claim failed: %d %v", len(assignments), err)
		}
		var payload struct {
			Script       string         `json:"script"`
			Params       map[string]any `json:"params"`
			SecretParams []string       `json:"secretParams"`
		}
		if err = json.Unmarshal(assignments[0].Payload, &payload); err != nil {
			return err
		}
		if payload.Script != "example_echo" || payload.Params["message"] != "hi" || payload.Params["password"] != password ||
			len(payload.SecretParams) != 1 || payload.SecretParams[0] != "password" {
			return fmt.Errorf("start command does not carry the decrypted secret and its name: %#v", payload)
		}
		return nil
	})
}

// 触发后任务被删除，取不到加密参数：这次尝试直接失败并记下原因，不发出缺参数的启动命令。
func TestAttemptFailsWhenTheJobSecretIsGonePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		agent, err := insertScriptAgentTx(ctx, tx, environment, "1.2.3", []scriptspec.Spec{testEchoScript})
		if err != nil {
			return err
		}
		job, err := insertSecretScriptJobTx(ctx, tx, environment, "s3cret")
		if err != nil {
			return err
		}
		execution, err := triggerClaimableTx(ctx, tx, job, f.Actor)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE job_definition SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, job); err != nil {
			return err
		}
		if assignments, err := claimAsTx(ctx, tx, environment, agent); err != nil || len(assignments) != 0 {
			return fmt.Errorf("an attempt without its secret was dispatched: %d %v", len(assignments), err)
		}
		var attempt entity.JobExecutionAttempt
		if err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{ExecutionId: execution}).Scan(&attempt); err != nil {
			return err
		}
		if attempt.Status != jobmodel.ExecutionStatusFailed || attempt.ErrorMessage != secretParamsUnavailableReason {
			return fmt.Errorf("attempt = %s %q, want failed with the secret reason", attempt.Status, attempt.ErrorMessage)
		}
		return nil
	})
}

// 编辑任务时可选的脚本来自运行环境里 Agent 报的清单：同名脚本取最近注册的说明，参数按它校验。
func TestScriptCatalogUsesTheNewestDescriptionInTheEnvironmentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		older := testEchoScript
		older.Params = []scriptspec.Param{{Name: "message", Type: "string"}}
		olderAgent, err := insertScriptAgentTx(ctx, tx, environment, "1.0.0", []scriptspec.Spec{older})
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE agent_node SET registered_at=NOW()-INTERVAL '1 day' WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, olderAgent); err != nil {
			return err
		}
		if _, err = insertScriptAgentTx(ctx, tx, environment, "1.2.3", []scriptspec.Spec{testEchoScript}); err != nil {
			return err
		}
		items, err := environmentScriptCatalog(ctx, tx, consts.DefaultTenantId, environment)
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].AgentCount != 2 || len(items[0].Spec.Params) != 2 {
			return fmt.Errorf("catalog must merge agents and keep the newest description: %#v", items)
		}
		spec, found, err := environmentScript(ctx, tx, consts.DefaultTenantId, environment, "go", "example_echo")
		if err != nil || found {
			return fmt.Errorf("a script nobody reported was found: %#v %v", spec, err)
		}
		if err = validateScriptParams(items[0].Spec, map[string]any{}, nil); err == nil {
			return fmt.Errorf("missing required parameter was accepted")
		}
		return validateScriptParams(items[0].Spec, map[string]any{"message": "hi"}, map[string]string{"password": "x"})
	})
}

// 编辑任务时，已保存的加密参数只能在去向不变时沿用。修复前把请求地址改成别的主机、换运行环境或改 Agent 标签选择器，
// 不重填也能沿用已保存的认证头，有编辑权限但不知道密钥的人能把它发给自己。
func TestSavedSecretsAreNotReusedWhenTheDestinationChangesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		other, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		token := "Bearer saved-token"
		id, err := Default().JobCreate(ctx, jobmodel.JobCreateInput{
			EnvironmentId: environment, Code: fmt.Sprintf("secret-bind-%d", environment), Name: "secret binding",
			ScheduleType: "none", Timezone: "Asia/Shanghai", MisfirePolicy: "ignore", HandlerType: "http",
			HandlerParams: map[string]any{"url": "https://api.example.com/v1/jobs", "method": "POST"},
			SecretParams:  []jobmodel.JobSecretParamInput{{Name: "Authorization", Value: &token}},
			ShardCount:    1, MaxConcurrency: 1, RouteStrategy: "inherit", BlockStrategy: "inherit",
		})
		if err != nil {
			return err
		}
		edit := func(mutate func(*jobmodel.JobCreateInput)) error {
			detail, err := Default().JobDetail(ctx, id)
			if err != nil {
				return err
			}
			input := detail.JobUpdateInput
			input.SecretParams = []jobmodel.JobSecretParamInput{{Name: "Authorization"}}
			mutate(&input.JobCreateInput)
			_, err = Default().JobUpdate(ctx, input)
			return err
		}
		for name, mutate := range map[string]func(*jobmodel.JobCreateInput){
			"another host": func(input *jobmodel.JobCreateInput) {
				input.HandlerParams = map[string]any{"url": "https://attacker.example/v1/jobs", "method": "POST"}
			},
			"another environment": func(input *jobmodel.JobCreateInput) { input.EnvironmentId = other },
			"another selector":    func(input *jobmodel.JobCreateInput) { input.AgentSelector = map[string]string{"owner": "attacker"} },
		} {
			if err := edit(mutate); err == nil {
				return fmt.Errorf("%s: a saved secret was reused after its destination changed", name)
			}
		}
		if err := edit(func(input *jobmodel.JobCreateInput) {
			input.HandlerParams = map[string]any{"url": "https://api.example.com/v2/jobs?x=1", "method": "POST"}
			input.Name = "renamed"
		}); err != nil {
			return fmt.Errorf("a path change on the same host must keep the saved secret: %w", err)
		}
		stored, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{Id: id}).Value("secret_params")
		if err != nil {
			return err
		}
		values, err := decryptJobSecrets(ctx, consts.DefaultTenantId, id, gjson.New(stored.String()))
		if err != nil || values["Authorization"] != token {
			return fmt.Errorf("the kept secret changed: %#v %v", values, err)
		}
		return nil
	})
}

// 分片广播按节点数切分片时，只算报了这个脚本、参数也对得上的节点：没有脚本的节点算进去的话，它分到的分片会被
// 别的节点接走，同一台机器上同一个脚本跑两遍。
func TestShardingBroadcastCountsOnlyAgentsWithTheScriptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := insertScriptAgentTx(ctx, tx, environment, "1.0.0", []scriptspec.Spec{{Type: "go", Name: "example_echo"}}); err != nil {
			return err
		}
		withScript, err := insertScriptAgentTx(ctx, tx, environment, "1.2.3", []scriptspec.Spec{testEchoScript})
		if err != nil {
			return err
		}
		job := entity.JobDefinition{RuntimeEnvironmentId: environment, HandlerType: "python", RouteStrategy: "sharding_broadcast",
			HandlerParams: gjson.New(map[string]any{"script": "example_echo", "params": map[string]any{"message": "hi"}})}
		agents, route, err := Default().routeAgents(ctx, tx, consts.DefaultTenantId, job, entity.AgentConfiguration{}, 1, "test")
		if err != nil {
			return err
		}
		if route != "sharding_broadcast" || len(agents) != 1 || agents[0] != withScript {
			return fmt.Errorf("sharding broadcast picked %v (%s), want only the agent with the script %d", agents, route, withScript)
		}
		return nil
	})
}

func TestAgentPreviewRespectsScriptAndParameterPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		if _, err = insertScriptAgentTx(ctx, tx, env, "v1", []scriptspec.Spec{testEchoScript}); err != nil {
			return err
		}
		input := jobmodel.AgentMatchInput{EnvironmentId: env, HandlerType: "python", Script: testEchoScript.Name, ParamNames: []string{"message", "password"}}
		count, err := Default().MatchAgents(ctx, input)
		if err != nil {
			return err
		}
		if count != 1 {
			t.Fatal("带加密参数名的脚本应该匹配")
		}
		input.ParamNames = []string{"password"}
		if count, err = Default().MatchAgents(ctx, input); err != nil || count != 0 {
			t.Fatalf("缺少必填参数时不应匹配: %d %v", count, err)
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"job-center:job:add"}); err != nil {
			return err
		}
		if _, err = Default().MatchAgents(ctx, input); err == nil {
			t.Fatal("没有脚本管理权限时不应匹配脚本")
		}
		return nil
	})
}
