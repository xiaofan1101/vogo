package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vogo/internal/model"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
)

func boundedJobSaveInput() jobmodel.JobSaveInput {
	return jobmodel.JobSaveInput{
		EnvironmentId: 1, Code: "daily-report", Name: "daily report",
		ScheduleType: "none", Timezone: "Asia/Shanghai", MisfirePolicy: "ignore",
		HandlerType: "http", HandlerParams: map[string]any{"url": "https://example.com/job"},
		ShardCount: 1, MaxConcurrency: 1,
	}
}

func selectorWithPairs(count int) map[string]string {
	selector := make(map[string]string, count)
	for index := 0; index < count; index++ {
		selector[fmt.Sprintf("label-%d", index)] = "value"
	}
	return selector
}

func dependenciesWithCount(count int) []jobmodel.JobDependencyInput {
	dependencies := make([]jobmodel.JobDependencyInput, 0, count)
	for index := 0; index < count; index++ {
		dependencies = append(dependencies, jobmodel.JobDependencyInput{JobId: int64(index + 1), Condition: "success"})
	}
	return dependencies
}

// 修复前描述、Agent 标签选择器、依赖、HTTP URL、命令和固定间隔任务的时区都不限长度，
// 这些字段会原样复制进每次执行的快照或撑大保存事务。
func TestValidateJobSaveBoundsEveryTextAndCollectionField(t *testing.T) {
	if err := validateJobSave(boundedJobSaveInput()); err != nil {
		t.Fatalf("baseline job rejected: %v", err)
	}
	atLimit := boundedJobSaveInput()
	atLimit.Code = strings.Repeat("c", maxJobCodeRunes)
	atLimit.Name = strings.Repeat("名", maxJobNameRunes)
	atLimit.Description = strings.Repeat("述", maxJobDescriptionRunes)
	atLimit.AgentSelector = selectorWithPairs(maxJobAgentSelectorPairs)
	atLimit.AgentSelector[strings.Repeat("k", maxAgentLabelKeyBytes)] = strings.Repeat("v", maxAgentLabelValueBytes)
	delete(atLimit.AgentSelector, "label-0")
	atLimit.Dependencies = dependenciesWithCount(maxJobDependencies)
	if err := validateJobSave(atLimit); err != nil {
		t.Fatalf("job exactly at every limit rejected: %v", err)
	}
	// 合法的 Cron 表达式可以用多个空格分隔字段，长度只受列宽约束。
	paddedCron := "0" + strings.Repeat(" ", maxJobCronExpressionRunes) + "0 0 * * *"
	tests := map[string]func(*jobmodel.JobSaveInput){
		"code": func(input *jobmodel.JobSaveInput) { input.Code = strings.Repeat("c", maxJobCodeRunes+1) },
		"name": func(input *jobmodel.JobSaveInput) { input.Name = strings.Repeat("名", maxJobNameRunes+1) },
		"description": func(input *jobmodel.JobSaveInput) {
			input.Description = strings.Repeat("述", maxJobDescriptionRunes+1)
		},
		"selector pairs": func(input *jobmodel.JobSaveInput) {
			input.AgentSelector = selectorWithPairs(maxJobAgentSelectorPairs + 1)
		},
		"selector key": func(input *jobmodel.JobSaveInput) {
			input.AgentSelector = map[string]string{strings.Repeat("k", maxAgentLabelKeyBytes+1): "v"}
		},
		"selector value": func(input *jobmodel.JobSaveInput) {
			input.AgentSelector = map[string]string{"region": strings.Repeat("v", maxAgentLabelValueBytes+1)}
		},
		"selector blank": func(input *jobmodel.JobSaveInput) { input.AgentSelector = map[string]string{" ": "v"} },
		"dependencies":   func(input *jobmodel.JobSaveInput) { input.Dependencies = dependenciesWithCount(maxJobDependencies + 1) },
		"http url": func(input *jobmodel.JobSaveInput) {
			input.HandlerParams = map[string]any{"url": "https://example.com/" + strings.Repeat("p", maxHTTPURLBytes)}
		},
		"command": func(input *jobmodel.JobSaveInput) {
			input.HandlerType, input.HandlerParams = "command", map[string]any{"command": strings.Repeat("c", maxCommandBytes+1)}
		},
		"cron expression": func(input *jobmodel.JobSaveInput) { input.ScheduleType, input.CronExpression = "cron", paddedCron },
		"interval timezone": func(input *jobmodel.JobSaveInput) {
			input.ScheduleType, input.IntervalSeconds, input.Timezone = "fixed_interval", 60, strings.Repeat("z", maxJobTimezoneRunes+1)
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			input := boundedJobSaveInput()
			mutate(&input)
			if err := validateJobSave(input); err == nil {
				t.Fatalf("oversized %s was accepted", name)
			}
		})
	}
}

// 修复前描述会复制进每次执行的快照；执行侧没有任何地方读取它。
func TestDefinitionSnapshotOmitsDescription(t *testing.T) {
	useJobPayloadTestKey(t)
	key, err := jobpayload.Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := definitionSnapshot(key, "default", entity.JobDefinition{Id: 1, Code: "job", Name: "job", Description: strings.Repeat("d", 4096)}, "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := snapshot["description"]; exists {
		t.Fatal("execution snapshot must not copy the job description")
	}
}

func TestValidateExecutionActionReasonBoundsRunes(t *testing.T) {
	if err := validateExecutionActionReason(strings.Repeat("因", maxExecutionActionReasonRunes)); err != nil {
		t.Fatalf("reason at the limit rejected: %v", err)
	}
	for name, reason := range map[string]string{
		"too long": strings.Repeat("因", maxExecutionActionReasonRunes+1),
		"nul":      "stop\x00now",
	} {
		if err := validateExecutionActionReason(reason); err == nil {
			t.Fatalf("%s reason accepted", name)
		}
	}
}

// jobExecutionTriggerKeyColumnRunes 是 shared.job_execution.trigger_key 的列宽 varchar(128)。
const jobExecutionTriggerKeyColumnRunes = 128

// 修复前开放接口的幂等键允许 128 个字符，拼上 "api:" 和任务 ID 后超过 trigger_key 列宽，写库时返回数据库错误。
func TestTriggerRequestIdFitsTriggerKeyColumn(t *testing.T) {
	for _, triggerType := range []string{"manual", "api"} {
		longest := triggerType + ":" + strconv.FormatInt(math.MaxInt64, 10) + ":" + strings.Repeat("键", maxTriggerRequestIdRunes)
		if got := utf8.RuneCountInString(longest); got > jobExecutionTriggerKeyColumnRunes {
			t.Fatalf("%s trigger key with the longest request id has %d runes, column allows %d", triggerType, got, jobExecutionTriggerKeyColumnRunes)
		}
	}
	identity := jobmodel.TriggerIdentity{
		ManagedAccess: &model.OpenAPIAccess{}, TenantId: "default", JobId: 1, Status: jobmodel.StatusEnabled,
	}
	_, err := JobCenter().TriggerAPI(context.Background(), identity, strings.Repeat("r", maxTriggerRequestIdRunes+1), nil)
	if err == nil || !strings.Contains(err.Error(), "请求幂等键不能超过") {
		t.Fatalf("API trigger must reject an oversized request id before opening a transaction, got %v", err)
	}
}

func repeatedSizes(size, count int) []int {
	sizes := make([]int, count)
	for index := range sizes {
		sizes[index] = size
	}
	return sizes
}

func TestFitExecutionLogPageBoundsItemsAndBytes(t *testing.T) {
	const chunk = 64 * 1024
	tests := []struct {
		name        string
		sizes       []int
		limit       int
		wantCount   int
		wantHasMore bool
	}{
		{name: "empty", sizes: nil, limit: 10, wantCount: 0},
		{name: "fits", sizes: []int{10, 20, 30}, limit: 10, wantCount: 3},
		{name: "item limit", sizes: []int{1, 1, 1}, limit: 2, wantCount: 2, wantHasMore: true},
		{name: "byte limit", sizes: repeatedSizes(chunk, maxExecutionLogPageBytes/chunk+1), limit: 1000, wantCount: maxExecutionLogPageBytes / chunk, wantHasMore: true},
		{name: "first row always fits", sizes: []int{maxExecutionLogPageBytes + 1, 1}, limit: 10, wantCount: 1, wantHasMore: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			count, hasMore := fitExecutionLogPage(test.sizes, test.limit, maxExecutionLogPageBytes)
			if count != test.wantCount || hasMore != test.wantHasMore {
				t.Fatalf("fitExecutionLogPage = (%d,%v), want (%d,%v)", count, hasMore, test.wantCount, test.wantHasMore)
			}
		})
	}
}

func TestDeleteInBatchesDrainsBacklogWithinBudget(t *testing.T) {
	ctx := context.Background()
	backlog := 2500
	batches := 0
	deleted, drained, err := deleteInBatches(ctx, 1000, time.Minute, func() (int64, error) {
		batches++
		removed := min(backlog, 1000)
		backlog -= removed
		return int64(removed), nil
	})
	if err != nil || !drained || deleted != 2500 || batches != 3 || backlog != 0 {
		t.Fatalf("drain = deleted %d drained %v batches %d backlog %d err %v", deleted, drained, batches, backlog, err)
	}

	batches = 0
	deleted, drained, err = deleteInBatches(ctx, 1000, 0, func() (int64, error) {
		batches++
		return 1000, nil
	})
	if err != nil || drained || batches != 1 || deleted != 1000 {
		t.Fatalf("an exhausted budget must run exactly one batch and report the backlog, got batches %d deleted %d drained %v err %v", batches, deleted, drained, err)
	}

	failure := errors.New("boom")
	if _, _, err = deleteInBatches(ctx, 1000, time.Minute, func() (int64, error) { return 0, failure }); !errors.Is(err, failure) {
		t.Fatalf("batch error must be returned, got %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	batches = 0
	if _, _, err = deleteInBatches(cancelled, 1000, time.Minute, func() (int64, error) {
		batches++
		return 1000, nil
	}); err == nil || batches != 0 {
		t.Fatalf("a cancelled context must stop before the next batch, got batches %d err %v", batches, err)
	}
}
