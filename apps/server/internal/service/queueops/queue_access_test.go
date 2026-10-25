package queueops

import (
	"context"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
)

// stubAccessCodes 替换权限查询，记录被检查的权限码，并只放行 granted 中的码。
func stubAccessCodes(t *testing.T, granted ...string) *[]string {
	t.Helper()
	requested := []string{}
	previous := hasAccessCode
	hasAccessCode = func(_ context.Context, _ int64, codes []string) (bool, error) {
		requested = append(requested, codes...)
		for _, code := range codes {
			for _, allowed := range granted {
				if code == allowed {
					return true, nil
				}
			}
		}
		return false, nil
	}
	t.Cleanup(func() { hasAccessCode = previous })
	return &requested
}

func isNoPermission(err error) bool {
	return err != nil && gerror.Code(err).Code() == consts.CodeNoPermission
}

func TestJobCenterQueuesRequireJobCenterPermissions(t *testing.T) {
	requested := stubAccessCodes(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "tenant_a", UserID: 7})

	if _, err := QueueOps().List(ctx, &model.QueueListInput{Queue: QueueJobExecution, Page: 1, PageSize: 10}); !isNoPermission(err) {
		t.Fatalf("listing task executions needs the task center permission, got %v", err)
	}
	if _, err := QueueOps().Retry(ctx, QueueJobExecution, 1); !isNoPermission(err) {
		t.Fatalf("retrying a task execution needs the task center permission, got %v", err)
	}
	if err := QueueOps().Cancel(ctx, QueueJobExecution, 1); !isNoPermission(err) {
		t.Fatalf("cancelling a task execution needs the task center permission, got %v", err)
	}
	if _, err := QueueOps().Retry(ctx, QueueJobAlert, 1); !isNoPermission(err) {
		t.Fatalf("retrying a task alert needs the task center permission, got %v", err)
	}
	want := []string{"job-center:execution:list", "job-center:execution:retry", "job-center:execution:cancel", "job-center:alert:manage"}
	if !reflect.DeepEqual(*requested, want) {
		t.Fatalf("checked codes = %v, want %v", *requested, want)
	}
}

func TestOverviewHidesJobCenterQueuesWithoutListPermission(t *testing.T) {
	stubAccessCodes(t, "job-center:alert:list")
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "tenant_a", UserID: 7})
	queues, err := QueueOps().visibleQueues(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{QueueJobAlert, QueueAttachment, QueueExport, QueueMonitorDelivery}
	if !reflect.DeepEqual(queues, want) {
		t.Fatalf("visible queues = %v, want %v", queues, want)
	}
}
