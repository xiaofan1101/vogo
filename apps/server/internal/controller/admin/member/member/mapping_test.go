package member

import (
	"context"
	"mime/multipart"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	memberv1 "vogo/api/admin/member/member/v1"
	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestMemberMappingPreservesPublicContract(t *testing.T) {
	input := mapMemberUpdateInput(&memberv1.UpdateReq{Id: 7, Fields: memberv1.Fields{Username: "alice", Phone: "123", Email: "a@example.com", Password: "secret", Nickname: "Ali", RealName: "Alice", AvatarAttachmentId: 11, Gender: 2, Birthday: "2000-01-02", LevelId: 3, Status: 1, Remark: "remark"}})
	if input.Id != 7 || input.Username != "alice" || input.Email != "a@example.com" || input.AvatarAttachmentId != 11 || input.Birthday != "2000-01-02" || input.LevelId != 3 || input.Remark != "remark" {
		t.Fatalf("member edit input mapping lost fields: %+v", input)
	}

	// 数据库按会话时区返回时间，接口统一转成 UTC 的 RFC 3339。
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	response := mapMemberListOutput(&model.MemberListOutput{Items: []model.MemberItem{{
		AuditInfo: model.AuditInfo{CreatedAt: at},
		Id:        7, UserId: "u1", Username: "alice", Phone: "123", Email: "a@example.com", EmailVerified: true,
		Nickname: "Ali", RealName: "Alice", AvatarAttachmentId: 11, AvatarUrl: "https://example/avatar",
		Gender: 2, Birthday: "2000-01-02", LevelId: 3, LevelName: "Gold", Points: 99,
		Status: 1, RegisterAt: at, RegisterIp: "127.0.0.1", LastLoginAt: at,
		Remark: "remark",
	}}, Total: 1})
	if response.Total != 1 || len(response.Items) != 1 {
		t.Fatalf("unexpected member response: %+v", response)
	}
	item := response.Items[0]
	if item.Id != 7 || item.UserId != "u1" || item.AvatarAttachmentId != 11 || item.AvatarUrl != "https://example/avatar" || item.LevelName != "Gold" || !item.EmailVerified {
		t.Fatalf("member output mapping lost fields: %+v", item)
	}
	const want = "2026-12-09T03:30:47Z"
	if item.CreatedAt != want || item.RegisterAt != want || item.LastLoginAt != want || item.LegalAcceptedAt != "" {
		t.Fatalf("member times = %q / %q / %q / %q, want UTC RFC 3339 and empty for missing", item.CreatedAt, item.RegisterAt, item.LastLoginAt, item.LegalAcceptedAt)
	}
}

func TestMemberAvatarMappingUnwrapsOnlyFileHeader(t *testing.T) {
	header := &multipart.FileHeader{Filename: "avatar.png", Size: 10}
	input := mapMemberAvatarUploadInput(&memberv1.AvatarUploadReq{File: &ghttp.UploadFile{FileHeader: header}})
	if input.File != header {
		t.Fatalf("avatar mapping did not preserve file header: %+v", input)
	}
	if nilInput := mapMemberAvatarUploadInput(&memberv1.AvatarUploadReq{}); nilInput.File != nil {
		t.Fatalf("nil upload should remain nil: %+v", nilInput)
	}
}

func TestMemberImportCSVRejectsMissingFileWithClientErrorCode(t *testing.T) {
	_, err := NewV1().CSVImport(context.Background(), &memberv1.CSVImportReq{})
	if gerror.Code(err).Code() != consts.CodeParamMissing {
		t.Fatalf("expected missing CSV file to use client-safe parameter code, got %v", err)
	}
}
