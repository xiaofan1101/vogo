package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestMemberCheckinTimeRangePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		memberId := snowflake.GenID()
		memberUserID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberId, TenantId: consts.DefaultTenantId,
			UserId: memberUserID, Username: fmt.Sprintf("time_fixture_%d", memberId), Password: "unusable-test-hash"}).Insert(); err != nil {
			return err
		}
		for i, timestamp := range []string{"2026-09-07T02:15:31.999999Z", "2026-09-07T02:15:32Z", "2026-09-07T02:15:32.999999Z", "2026-09-07T02:15:33Z"} {
			if _, err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Data(do.TenantMemberCheckin{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId,
				MemberId: memberId, CheckinDate: gtime.New(fmt.Sprintf("2026-09-%02d", i+1)), CreatedAt: gtime.New(timestamp)}).Insert(); err != nil {
				return err
			}
		}
		input := model.MemberCheckinListInput{Page: 1, PageSize: 1, MemberId: memberId,
			CreatedFrom: "2026-09-07T10:15:32+08:00", CreatedTo: "2026-09-07T10:15:33+08:00"}
		for _, page := range []int{1, 2, 3} {
			input.Page = page
			result, err := NewMemberService().CheckinList(ctx, &input)
			if err != nil {
				return err
			}
			wantRows := 1
			if page == 3 {
				wantRows = 0
			}
			if result.Total != 2 || len(result.Items) != wantRows {
				return fmt.Errorf("checkin time pagination: page=%d total=%d items=%d", page, result.Total, len(result.Items))
			}
		}
		// Existing business-date filters remain available and combine with the timestamp filter.
		input.Page, input.PageSize, input.BeginDate, input.EndDate = 1, 10, "2026-09-02", "2026-09-02"
		result, err := NewMemberService().CheckinList(ctx, &input)
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].CheckinDate != "2026-09-02" {
			return fmt.Errorf("checkin lost legacy business-date filtering")
		}
		return nil
	})
}
