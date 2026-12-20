package member

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMemberPointsReplayPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		userID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: "default", UserId: userID, Username: fmt.Sprint(id), Password: "unused", Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		var in model.MemberPointsAdjustInput
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"MemberId":%d,"Points":10,"Reason":"replay test","RequestID":"points-replay-test-0001"}`, id)), &in); err != nil {
			return err
		}
		for range 2 {
			if _, err := NewMemberService().AdjustPoints(ctx, &in); err != nil {
				return err
			}
		}
		value, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: "default", Id: id}).Fields("points").Value()
		if err != nil {
			return err
		}
		if value.Int64() != 10 {
			return fmt.Errorf("same request applied twice: balance=%d, want 10", value.Int64())
		}
		return nil
	})
}

func TestMemberPointsConcurrentAndConflictingRequestsPostgres(t *testing.T) {
	otherTenant := pgtest.NewTenant(t) // also gates this test on the dedicated DB switch.
	actor, otherActor, member, otherMember := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: "default", UserID: actor})
	setup := tenancy.Service().WithTenantContext(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
		role, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").Value()
		if err != nil {
			return err
		}
		for _, id := range []int64{actor, otherActor} {
			if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: "default", Username: fmt.Sprintf("points_actor_%d", id), Password: "unused", Status: 1}).Insert(); err != nil {
				return err
			}
			if err = systemorg.CreateLocalEmployeeTx(ctx, tx, "default", id); err != nil {
				return err
			}
			if _, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: id, RoleId: role.Int64()}).Insert(); err != nil {
				return err
			}
		}
		for _, id := range []int64{member, otherMember} {
			uid, err := generateMemberUserID()
			if err != nil {
				return err
			}
			if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: id, TenantId: "default", UserId: uid, Username: fmt.Sprint(id), Password: "unused", Status: 1, CreatedBy: actor}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	if setup != nil {
		t.Fatal(setup)
	}
	t.Cleanup(func() {
		if err := tenancy.Service().WithTenantContext(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
			for _, q := range []string{"DELETE FROM shared.tenant_member_points_log WHERE member_id IN ($1,$2)", "DELETE FROM shared.tenant_member WHERE id IN ($1,$2)"} {
				if _, err := tx.ExecContext(ctx, q, member, otherMember); err != nil {
					return err
				}
			}
			for _, q := range []string{"DELETE FROM shared.admin_user_role WHERE user_id IN ($1,$2)", "DELETE FROM shared.admin_employee WHERE user_id IN ($1,$2)", "DELETE FROM shared.admin_user WHERE id IN ($1,$2)"} {
				if _, err := tx.ExecContext(ctx, q, actor, otherActor); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
	})
	input := model.MemberPointsAdjustInput{RequestID: fmt.Sprintf("points-concurrent-%d", member), MemberId: member, Points: 10, Reason: "concurrent replay"}
	type response struct {
		out *model.MemberPointsAdjustOutput
		err error
	}
	results := make(chan response, 12)
	start := make(chan struct{})
	for range 12 {
		go func() {
			<-start
			out, err := NewMemberService().AdjustPoints(ctx, &input)
			results <- response{out, err}
		}()
	}
	close(start)
	var first *model.MemberPointsAdjustOutput
	for range 12 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		if first == nil {
			first = result.out
		}
		if *result.out != *first || result.out.Balance != 10 {
			t.Fatalf("different replay result: %+v", result.out)
		}
	}
	for _, change := range []func(*model.MemberPointsAdjustInput){func(in *model.MemberPointsAdjustInput) { in.Points = 11 }, func(in *model.MemberPointsAdjustInput) { in.Reason = "changed" }, func(in *model.MemberPointsAdjustInput) { in.MemberId = otherMember }} {
		changed := input
		change(&changed)
		if _, err := NewMemberService().AdjustPoints(ctx, &changed); err == nil {
			t.Fatal("same key accepted different parameters")
		}
	}
	if _, err := NewMemberService().AdjustPoints(bizctx.WithValues(ctx, bizctx.Values{UserID: otherActor}), &input); err == nil {
		t.Fatal("same key accepted another actor")
	}
	debit := input
	debit.RequestID += "-debit"
	debit.Points = -11
	if _, err := NewMemberService().AdjustPoints(ctx, &debit); err == nil {
		t.Fatal("overdraft accepted")
	}
	// Concurrent distinct requests still serialize the shared balance row.
	for i := int64(1); i <= 2; i++ {
		next := input
		next.RequestID += fmt.Sprint(i)
		next.Points = i
		go func() { out, err := NewMemberService().AdjustPoints(ctx, &next); results <- response{out, err} }()
	}
	for range 2 {
		if result := <-results; result.err != nil {
			t.Fatal(result.err)
		}
	}
	if err := tenancy.Service().WithTenantContext(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
		balance, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: "default", Id: member}).Fields("points").Value()
		if err != nil {
			return err
		}
		if balance.Int64() != 13 {
			return fmt.Errorf("concurrent balance=%d", balance.Int64())
		}
		count, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: "default", MemberId: member}).Count()
		if err != nil {
			return err
		}
		if count != 3 {
			return fmt.Errorf("duplicate or failed adjustment logged: %d", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Persisted result stays the original value even after later adjustments.
	replay, err := NewMemberService().AdjustPoints(ctx, &input)
	if err != nil || *replay != *first {
		t.Fatalf("historical result changed: %+v %v", replay, err)
	}
	err = tenancy.Service().WithTenantContext(ctx, otherTenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		count, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{RequestId: input.RequestID}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("RLS exposed another tenant's replay")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A rolled-back request neither changes the balance nor consumes its key.
	rolledBack := input
	rolledBack.RequestID += "-rollback"
	rolledBack.Points = 2
	rollback := errors.New("rollback points fixture")
	err = tenancy.Service().WithTenantContext(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
		if _, err := NewMemberService().AdjustPoints(ctx, &rolledBack); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	replayed, err := NewMemberService().AdjustPoints(ctx, &rolledBack)
	if err != nil || replayed.Balance != 15 {
		t.Fatalf("rolled-back key was consumed: %+v %v", replayed, err)
	}
	// Another writer cannot bypass the tenant-scoped unique constraint.
	err = tenancy.Service().WithTenantContext(ctx, "default", func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: snowflake.GenID(), TenantId: "default", MemberId: member, ChangeType: "adjust", Points: 10, Balance: 25, RequestId: input.RequestID}).Insert()
		return err
	})
	var pg *pq.Error
	if !errors.As(err, &pg) || pg.Code != "23505" || pg.Constraint != "uk_member_points_request" {
		t.Fatalf("missing uniqueness invariant: %v", err)
	}
}
