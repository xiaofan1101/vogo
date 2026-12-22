package member

import (
	"context"
	"fmt"
	"mime/multipart"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	systemattachment "vogo/internal/service/system/attachment"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/internal/test/uploadtest"
	"vogo/utility/snowflake"
)

// 头像地址会用租户签名直接下发，不经过附件授权：后台只能引用当前操作人上传的图片，门户没有上传入口，
// 只能保留会员现有头像；引用租户内其他人的私有图片会把它泄露给会员。
func TestMemberAvatarOnlyReferencesOwnUploadsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		image := func(uploader int64) (int64, error) {
			id := snowflake.GenID()
			_, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{Id: id, TenantId: consts.DefaultTenantId, Name: "private.png", Url: "u",
				Size: 128, Ext: "png", MimeType: "image/png", Status: consts.StatusEnabled, CreatedBy: uploader}).Insert()
			return id, err
		}
		othersImage, err := image(f.User)
		if err != nil {
			return err
		}
		ownImage, err := image(f.Actor)
		if err != nil {
			return err
		}
		const rejected = "头像附件不存在或格式无效"
		createMember := func(username string, avatar int64) (int64, error) {
			if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Pass-9274!", Status: 1, AvatarAttachmentId: avatar}); err != nil {
				return 0, err
			}
			value, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Fields("id").Value()
			return value.Int64(), err
		}

		if _, err := createMember(fmt.Sprintf("avatar_other_%d", f.User), othersImage); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("an operator must not use another user's image as a member avatar, got %v", err)
		}
		first, err := createMember(fmt.Sprintf("avatar_first_%d", f.User), ownImage)
		if err != nil {
			return fmt.Errorf("an operator may use the avatar they uploaded: %w", err)
		}
		second, err := createMember(fmt.Sprintf("avatar_second_%d", f.User), ownImage)
		if err != nil {
			return err
		}
		// 另一位管理员早先给 first 上传的头像：编辑其他资料时保持不变仍然允许。
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: first}).
			Data(do.TenantMember{AvatarAttachmentId: othersImage}).Update(); err != nil {
			return err
		}
		if err := NewMemberService().Update(ctx, &model.MemberUpdateInput{Id: first, MemberCreateInput: model.MemberCreateInput{Username: fmt.Sprintf("avatar_first_%d", f.User), Nickname: "保持头像", Status: 1, AvatarAttachmentId: othersImage}}); err != nil {
			return fmt.Errorf("keeping a member's current avatar must stay allowed: %w", err)
		}
		if err := NewMemberService().Update(ctx, &model.MemberUpdateInput{Id: second, MemberCreateInput: model.MemberCreateInput{Username: fmt.Sprintf("avatar_second_%d", f.User), Status: 1, AvatarAttachmentId: othersImage}}); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("another member's avatar uploaded by someone else must not be reused, got %v", err)
		}
		// 现有头像的文件被停用后，保留它不是新的引用，编辑其他资料仍然允许。
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: othersImage}).
			Data(do.SysAttachment{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err := NewMemberService().Update(ctx, &model.MemberUpdateInput{Id: first, MemberCreateInput: model.MemberCreateInput{Username: fmt.Sprintf("avatar_first_%d", f.User), Nickname: "头像文件已停用", Status: 1, AvatarAttachmentId: othersImage}}); err != nil {
			return fmt.Errorf("keeping a current avatar whose file was disabled must stay allowed: %w", err)
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: othersImage}).
			Data(do.SysAttachment{Status: consts.StatusEnabled}).Update(); err != nil {
			return err
		}

		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, consts.DefaultTenantId, first); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalMember, first)
		if err != nil {
			return err
		}
		sessionID := fmt.Sprintf("avatar-session-%d", first)
		key := membersessions.Key(consts.DefaultTenantId, first, sessionID)
		if err := g.Redis().SetEX(ctx, key, `{"v":1,"sid":"`+sessionID+`","method":"password"}`, 60); err != nil {
			return err
		}
		defer func() { _, _ = g.Redis().Del(context.Background(), key) }()
		auth := model.MemberPortalAuthenticatedInput{TenantId: consts.DefaultTenantId, MemberId: first, Username: fmt.Sprintf("avatar_first_%d", f.User), SessionId: sessionID, SessionVersion: version}
		update := func(avatar int64) error {
			return NewMemberService().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth, Nickname: "门户会员", AvatarAttachmentId: avatar})
		}
		if err := update(ownImage); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("a member must not point the avatar at an image they did not get through the avatar flow, got %v", err)
		}
		if err := update(othersImage); err != nil {
			return fmt.Errorf("a member keeping the current avatar must succeed: %w", err)
		}
		if err := update(0); err != nil {
			return fmt.Errorf("a member may clear the avatar: %w", err)
		}
		return nil
	})
}

// avatarPNGContent 以 PNG 文件头开头，按内容识别为 image/png。
const avatarPNGContent = "\x89PNG\r\n\x1a\nfake avatar body"

// useTempAvatarStorage 把默认存储（本地）的目录临时换成 t.TempDir()，测试结束恢复原目录和「已使用」标记，
// 上传的头像不会写进数据目录。返回解析过符号链接的目录，与附件记录里的路径写法一致。
func useTempAvatarStorage(t *testing.T) string {
	t.Helper()
	pgtest.RequireDB(t)
	ctx := context.Background()
	original, err := systemattachment.DefaultStorageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if original.Driver != "local" {
		t.Fatalf("the default storage must be local, got %q", original.Driver)
	}
	root, err := systemattachment.CanonicalAttachmentPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.sys_storage_config SET local_path=$1 WHERE id=$2", root, original.Id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1, in_use=$2 WHERE id=$3",
			original.LocalPath, original.InUse, original.Id); err != nil {
			t.Errorf("restore the default storage: %v", err)
		}
	})
	return root
}

// newAvatarUploadTenant 建一个能上传头像的已提交租户：默认存储换到临时目录，租户的存储配额覆盖为不限（不依赖套餐）。
// 返回租户和存储目录。
func newAvatarUploadTenant(t *testing.T) (committedMemberTenant, string) {
	t.Helper()
	root := useTempAvatarStorage(t)
	f := newCommittedMemberTenant(t)
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET quota_max_storage=0 WHERE id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	return f, root
}

func avatarFile(t *testing.T) *multipart.FileHeader {
	t.Helper()
	var file *multipart.FileHeader
	gtest.C(t, func(gt *gtest.T) { file = uploadtest.File(gt, "avatar.png", []byte(avatarPNGContent)) })
	return file
}

// resolveAvatarURL 用下载接口解析头像地址，返回它指向的本地文件。
func resolveAvatarURL(t *testing.T, ctx context.Context, avatarURL string) string {
	t.Helper()
	parsed, err := url.Parse(avatarURL)
	if err != nil {
		t.Fatalf("parse avatar URL %q: %v", avatarURL, err)
	}
	download, err := systemattachment.Default().ResolveLocalDownload(ctx, parsed.Query().Get("token"))
	if err != nil {
		t.Fatalf("the avatar URL %q must resolve to a file: %v", avatarURL, err)
	}
	return download.Path
}

// committedAttachmentPath 读出已提交的附件记录里文件的位置。
func committedAttachmentPath(t *testing.T, tenant string, attachmentID int64) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT path FROM shared.sys_attachment WHERE tenant_id=$1 AND id=$2", tenant, attachmentID)
	if err != nil || value.IsEmpty() {
		t.Fatalf("attachment %d must be committed in tenant %s, got %v (%v)", attachmentID, tenant, value, err)
	}
	return value.String()
}

// blankConfigKey 包在原来的配置来源外面，把 key 读成空值，其余配置照原样读。
type blankConfigKey struct {
	gcfg.Adapter
	key string
}

func (a blankConfigKey) Get(ctx context.Context, pattern string) (any, error) {
	if pattern == a.key {
		return "", nil
	}
	return a.Adapter.Get(ctx, pattern)
}

// withoutAttachmentSigningKey 让附件下载地址的签名密钥（由 jwt.accessSecret 派生）在本测试里不可用，测试结束恢复。
func withoutAttachmentSigningKey(t *testing.T) {
	t.Helper()
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(blankConfigKey{Adapter: previous, key: "jwt.accessSecret"})
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// captureLogs 收集本测试期间默认日志写下的内容（照常输出），测试结束换回原来的处理链。
func captureLogs(t *testing.T) func() []string {
	t.Helper()
	logger := g.Log()
	previous := logger.GetConfig().Handlers
	next := previous
	if len(next) == 0 && glog.GetDefaultHandler() != nil {
		next = []glog.Handler{glog.GetDefaultHandler()}
	}
	var mu sync.Mutex
	var lines []string
	capture := func(ctx context.Context, in *glog.HandlerInput) {
		mu.Lock()
		lines = append(lines, in.ValuesContent())
		mu.Unlock()
		in.Next(ctx)
	}
	logger.SetHandlers(append([]glog.Handler{capture}, next...)...)
	t.Cleanup(func() { logger.SetHandlers(previous...) })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), lines...)
	}
}

// 后台上传会员头像后立即返回预览地址，按请求所在的租户签名：非默认租户上传的头像，地址能被下载接口解析到
// 刚存进这个租户目录的文件。按默认租户签名的话签名时找不到这个附件，非默认租户永远拿不到预览。
func TestMemberAvatarUploadSignsThePreviewForTheRequestTenantPostgres(t *testing.T) {
	f, root := newAvatarUploadTenant(t)

	out, err := NewMemberService().UploadAvatar(f.ctx, &model.MemberAvatarUploadInput{File: avatarFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if out.AttachmentId <= 0 || out.URL == "" {
		t.Fatalf("the upload must return the attachment with a preview URL, got %+v", out)
	}
	stored := committedAttachmentPath(t, f.tenant, out.AttachmentId)
	if resolved := resolveAvatarURL(t, f.ctx, out.URL); resolved != stored || !strings.HasPrefix(stored, filepath.Join(root, f.tenant)+string(filepath.Separator)) {
		t.Fatalf("the preview must open the avatar stored for tenant %s under %s, resolved %s, stored %s", f.tenant, root, resolved, stored)
	}
}

// 头像文件已存好、附件记录已提交之后生成预览地址失败（这里让签名密钥不可用），不算上传失败：返回已提交的附件编号、
// 不带预览地址，并记一条警告。当成失败返回的话，页面以为没传上，文件和附件记录却已经留在系统里。
func TestMemberAvatarUploadKeepsTheAttachmentWhenPreviewSigningFailsPostgres(t *testing.T) {
	f, _ := newAvatarUploadTenant(t)
	withoutAttachmentSigningKey(t)
	logs := captureLogs(t)

	out, err := NewMemberService().UploadAvatar(f.ctx, &model.MemberAvatarUploadInput{File: avatarFile(t)})
	if err != nil || out == nil || out.AttachmentId <= 0 {
		t.Fatalf("a stored avatar must be returned even when its preview cannot be signed, got %+v (%v)", out, err)
	}
	if out.URL != "" {
		t.Errorf("no preview URL can be returned without a signing key, got %q", out.URL)
	}
	committedAttachmentPath(t, f.tenant, out.AttachmentId)
	marker := fmt.Sprintf("attachment_id=%d", out.AttachmentId)
	warned := false
	for _, line := range logs() {
		warned = warned || strings.Contains(line, marker)
	}
	if !warned {
		t.Errorf("the failed preview signing must be logged with %s", marker)
	}
}

// attachmentTableQuery 匹配查询附件表本身的 SQL（不含 sys_attachment_delete_queue 等同前缀的表）。
var attachmentTableQuery = regexp.MustCompile(`\bsys_attachment\b`)

// 会员列表读完一页后一次性给整页的头像签名：一页里不论有几个会员带头像，都只查一次附件表；每个会员拿到的地址
// 都能被下载接口解析到自己的头像文件。逐个签名时每个头像都要单独开事务查一次附件表，一页上百个会员就是上百次往返。
func TestMemberListSignsAvatarsInOneBatchPostgres(t *testing.T) {
	f, _ := newAvatarUploadTenant(t)
	const membersWithAvatars = 3
	avatarByUsername := make(map[string]int64, membersWithAvatars)
	for range membersWithAvatars {
		uploaded, err := NewMemberService().UploadAvatar(f.ctx, &model.MemberAvatarUploadInput{File: avatarFile(t)})
		if err != nil {
			t.Fatal(err)
		}
		username := fmt.Sprintf("batch_avatar_%d", uploaded.AttachmentId)
		if err := NewMemberService().Create(f.ctx, &model.MemberCreateInput{Username: username, Password: "Member-Pass-9274!", Status: consts.StatusEnabled,
			AvatarAttachmentId: uploaded.AttachmentId}); err != nil {
			t.Fatal(err)
		}
		avatarByUsername[username] = uploaded.AttachmentId
	}

	var list *model.MemberListOutput
	statements, err := gdb.CatchSQL(f.ctx, func(ctx context.Context) error {
		var err error
		list, err = NewMemberService().List(ctx, &model.MemberListInput{Page: 1, PageSize: 20, Status: -1})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	attachmentQueries := 0
	for _, statement := range statements {
		if attachmentTableQuery.MatchString(statement) {
			attachmentQueries++
		}
	}
	if attachmentQueries != 1 {
		t.Errorf("signing a page of %d avatars must read the attachment table once, read it %d times", membersWithAvatars, attachmentQueries)
	}
	if len(list.Items) != membersWithAvatars {
		t.Fatalf("the list must show the %d members, got %d", membersWithAvatars, len(list.Items))
	}
	for _, item := range list.Items {
		stored := committedAttachmentPath(t, f.tenant, avatarByUsername[item.Username])
		if item.AvatarUrl == "" || resolveAvatarURL(t, f.ctx, item.AvatarUrl) != stored {
			t.Errorf("member %s must get a URL for its own avatar %s, got %q", item.Username, stored, item.AvatarUrl)
		}
	}
}
