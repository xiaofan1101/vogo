package attachment_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"

	memberapi "vogo/api/admin/member/member/v1"
	userapi "vogo/api/admin/system/user/v1"
	"vogo/internal/consts"
	memberctrl "vogo/internal/controller/admin/member/member"
	userctrl "vogo/internal/controller/admin/system/user"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/service/system/attachment"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/uploadtest"
)

// 这 1 字节超限仍在 multipart 表单余量内。两个控制器都必须在送检和写入账号之前拒绝。
func TestOversizedCSVControllersDoNotScanOrImportPostgres(t *testing.T) {
	scans := attachment.ObserveImportScans(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		content := bytes.Repeat([]byte{'\n'}, (5<<20)+1)
		copy(content, "username,password\noversize_import,SampleCSV!2026\n")
		file := &ghttp.UploadFile{}
		gtest.C(t, func(gt *gtest.T) { file.FileHeader = uploadtest.File(gt, "oversize.csv", content) })
		user, userErr := userctrl.NewV1().CSVImport(ctx, &userapi.CSVImportReq{File: file})
		member, memberErr := memberctrl.NewV1().CSVImport(ctx, &memberapi.CSVImportReq{File: file})
		if user != nil || member != nil || gerror.Code(userErr).Code() != consts.CodeBodyTooLarge || gerror.Code(memberErr).Code() != consts.CodeBodyTooLarge || scans() != 0 {
			return fmt.Errorf("oversized file reached scan/import: scans=%d user=%v member=%v", scans(), userErr, memberErr)
		}
		users, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: "oversize_import"}).Count()
		if err != nil {
			return err
		}
		members, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: "oversize_import"}).Count()
		if err != nil {
			return err
		}
		if users != 0 || members != 0 {
			return fmt.Errorf("unexpected imported accounts: users=%d members=%d", users, members)
		}
		return nil
	})
}
