package system

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

// 设置部门负责人与删除该用户同时提交时，两边都锁住用户行，后到的一方能看到先提交的结果。
func TestDeptLeaderAndUserDeleteLockTheUserRow(t *testing.T) {
	deptSource := sourcecheck.Read(t, "org/dept.go")
	if body := sourcecheck.FunctionBody(t, deptSource, "ensureDeptLeaderTx"); !strings.Contains(body, "Lock(gdb.LockForShare)") {
		t.Fatal("setting a department leader must hold a share lock on the user row until commit")
	}
	deleteBody := sourcecheck.MethodBody(t, sourcecheck.Read(t, "user/user.go"), "Delete")
	locked := strings.Index(deleteBody, "LoadUserProtectionState(ctx, tenantId, id, true)")
	checked := strings.Index(deleteBody, "EnsureNotDeptLeaderTx(")
	if locked < 0 || checked < 0 || checked < locked {
		t.Fatal("deleting a user must lock the user row before checking whether they lead a department")
	}
}
