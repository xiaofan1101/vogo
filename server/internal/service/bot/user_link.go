package bot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

const (
	// lookupRetryAfter 是没查到的账号多久以后可以再查。
	lookupRetryAfter = 24 * time.Hour
	// weComMissLimit 是企业微信同一企业 24 小时内允许的查找失败次数。官方规定出错次数超过企业人数的 20%，查找接口停用一天；
	// 取不到企业人数，按 100 人的企业算：100 × 20% = 20。
	weComMissLimit = 20
)

// linkRefresh 是查到的编号用多久后重新查一次：人员离职重新入职等情况编号会变；过期的行同时被清理。
const linkRefresh = retentionDays * 24 * time.Hour

// errLookupExhausted 表示今天的查找次数已用完；errRecipientInactive 表示收信账号不存在或已停用。
var (
	errLookupExhausted   = inputerror.Internal("bot.reason_lookup_exhausted")
	errRecipientInactive = inputerror.Internal("bot.reason_recipient_inactive")
)

type contact struct {
	Phone string `json:"phone"`
	Email string `json:"email"`
}

func (c contact) hash() string {
	sum := sha256.Sum256([]byte(c.Phone + "\x00" + c.Email))
	return hex.EncodeToString(sum[:])
}

// platformUser 返回后台账号在平台里的用户编号：先看关联的身份源，再看以前查到的，最后按手机号、邮箱问平台。
// 问平台在事务外进行；结果记进 bot_user_link，没查到的 24 小时内不再问。
func (s *Service) platformUser(ctx context.Context, tenant string, config botplatform.Config, userID int64) (string, error) {
	var person contact
	var known string
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		row, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID, Status: consts.StatusEnabled}).Fields("phone,email").One()
		if err != nil {
			return err
		}
		if row.IsEmpty() {
			return errRecipientInactive
		}
		if err = row.Struct(&person); err != nil {
			return err
		}
		if known, err = identityUserTx(ctx, tx, tenant, config, userID); err != nil || known != "" {
			return err
		}
		known, err = s.linkedUserTx(ctx, tx, tenant, config, userID, person)
		return err
	})
	if err != nil || known != "" {
		return known, err
	}
	id, misses, lookupErr := s.client.FindUser(ctx, config, person.Phone, person.Email)
	if lookupErr != nil && !botplatform.IsUserNotFound(lookupErr) {
		return "", lookupErr
	}
	if err = saveLink(ctx, tenant, config, userID, person, id, misses); err != nil {
		return "", err
	}
	return id, lookupErr
}

// identityUserTx 返回账号在关联身份源里的平台用户编号。
func identityUserTx(ctx context.Context, tx gdb.TX, tenant string, config botplatform.Config, userID int64) (string, error) {
	if config.App.IdentitySourceID == 0 {
		return "", nil
	}
	value, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).
		Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: config.App.IdentitySourceID, UserId: userID, Status: "active"}).
		Order("id").Value("external_id")
	return value.String(), err
}

// linkedUserTx 返回以前查到的编号；查过没找到、还没到再查的时间时返回查无此人。返回空串表示要去问平台。
func (s *Service) linkedUserTx(ctx context.Context, tx gdb.TX, tenant string, config botplatform.Config, userID int64, person contact) (string, error) {
	links := dao.BotUserLink.Ctx(ctx).TX(tx).Where(do.BotUserLink{TenantId: tenant, Platform: config.Platform, Scope: botplatform.UserScope(config)})
	var link entity.BotUserLink
	if err := links.Clone().Where(do.BotUserLink{UserId: userID}).Fields("id,platform_user_id,contact_hash,checked_at").Scan(&link); err != nil && !pgmodel.IsNoRows(err) {
		return "", err
	}
	recent := s.now().Add(-lookupRetryAfter)
	if link.Id != 0 && link.ContactHash == person.hash() {
		if link.PlatformUserId != "" && link.CheckedAt != nil && link.CheckedAt.Time.After(s.now().Add(-linkRefresh)) {
			return link.PlatformUserId, nil
		}
		if link.PlatformUserId == "" && link.CheckedAt != nil && link.CheckedAt.Time.After(recent) {
			return "", botplatform.ErrUserNotFound
		}
	}
	if config.Platform != botplatform.WeCom {
		return "", nil
	}
	misses, err := links.Clone().WhereGT("checked_at", gtime.New(recent)).Sum("miss_count")
	if err != nil {
		return "", err
	}
	if misses >= weComMissLimit {
		return "", errLookupExhausted
	}
	return "", nil
}

func saveLink(ctx context.Context, tenant string, config botplatform.Config, userID int64, person contact, id string, misses int) error {
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		scope := do.BotUserLink{TenantId: tenant, Platform: config.Platform, Scope: botplatform.UserScope(config), UserId: userID}
		values := do.BotUserLink{PlatformUserId: id, ContactHash: person.hash(), MissCount: misses, CheckedAt: gtime.Now()}
		created := values
		created.Id, created.TenantId, created.Platform, created.Scope, created.UserId = snowflake.GenID(), tenant, scope.Platform, scope.Scope, userID
		result, err := dao.BotUserLink.Ctx(ctx).TX(tx).Data(created).InsertIgnore()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected > 0 {
			return nil
		}
		// 一天内重查同一个人时次数累加，不能因为覆盖而少算。
		values.MissCount = gdb.Raw("CASE WHEN checked_at>NOW()-INTERVAL '24 hours' THEN miss_count ELSE 0 END+" + strconv.Itoa(misses))
		_, err = dao.BotUserLink.Ctx(ctx).TX(tx).Where(scope).Data(values).Update()
		return err
	})
}

// forgetLink 作废一个保存的用户编号：平台说这个人不存在或不可用，下次重新查。身份源里的绑定不动，由身份源同步维护。
func forgetLink(ctx context.Context, tenant string, config botplatform.Config, userID int64, platformUserID string) error {
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.BotUserLink.Ctx(ctx).TX(tx).Where(do.BotUserLink{TenantId: tenant, Platform: config.Platform, Scope: botplatform.UserScope(config),
			UserId: userID, PlatformUserId: platformUserID}).Delete()
		return err
	})
}

// resetMissingLinksTx 删掉「查过没找到」的记录，管理员点「重新查找」时用。企业微信的失败次数要继续计入当天的上限，所以保留次数、
// 只把手机号邮箱的哈希清空：下次会重新查，次数用完后仍然不查。
func resetMissingLinksTx(ctx context.Context, tx gdb.TX, tenant string, config botplatform.Config) error {
	missing := dao.BotUserLink.Ctx(ctx).TX(tx).Where(do.BotUserLink{TenantId: tenant, Platform: config.Platform, Scope: botplatform.UserScope(config), PlatformUserId: ""})
	_, err := missing.Data(do.BotUserLink{ContactHash: ""}).Update()
	return err
}
