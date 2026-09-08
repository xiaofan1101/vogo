package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

// ConsolidateNotificationMenusTx is an explicit maintenance migration, never a
// startup or request hook. The caller selects and locks one reviewed tenant/schema.
// IDs, permission codes and tombstones are preserved; only ancestor grants are added.
func ConsolidateNotificationMenusTx(ctx context.Context, tx gdb.TX, tenant string) error {
	if !tenantIdPattern.MatchString(tenant) {
		return fmt.Errorf("无效租户")
	}
	current, err := tx.GetValue("SELECT current_setting('app.tenant_id', true)")
	if err != nil {
		return err
	}
	if current.String() != tenant {
		return fmt.Errorf("迁移租户上下文不一致")
	}
	if _, err = tx.ExecContext(ctx, "LOCK TABLE admin_menu, admin_role_menu IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	var rows []entity.AdminMenu
	if err = dao.AdminMenu.Ctx(ctx).TX(tx).Unscoped().Where("tenant_id", tenant).Order("id").Scan(&rows); err != nil {
		return err
	}
	byID := map[int64]*entity.AdminMenu{}
	byName := map[string]*entity.AdminMenu{}
	for i := range rows {
		row := &rows[i]
		byID[row.Id] = row
		if row.DeletedAt == nil {
			if byName[row.Name] != nil && (strings.HasPrefix(row.Name, "Notification") || strings.HasPrefix(row.Name, "Sms") || row.Name == "NoticeManagement") {
				return fmt.Errorf("存在重名菜单，请先处理后迁移")
			}
			byName[row.Name] = row
		}
	}
	hasMenu := func(name string) bool {
		for _, row := range byID {
			if row.Name == name {
				return true
			}
		}
		return false
	}
	relevant := false
	for _, name := range []string{"NoticeManagement", "SmsCenter", "SmsTemplate", "SmsVariable", "SmsLog", "NotificationCenter"} {
		relevant = relevant || hasMenu(name)
	}
	if !relevant {
		return nil
	}
	touched := map[int64]bool{}
	replacements := map[int64]int64{}
	ensure := func(name, title, path, icon string, seedID int64, parent *entity.AdminMenu, order int) (*entity.AdminMenu, error) {
		if row := byName[name]; row != nil {
			return row, nil
		}
		id := utility.GenID()
		if tenant == consts.DefaultTenantId {
			id = seedID
		}
		if byID[id] != nil {
			return nil, fmt.Errorf("通知目录保留 ID 已被占用")
		}
		row := &entity.AdminMenu{Id: id, TenantId: tenant, Name: name, Title: title, Path: path, Icon: icon, Level: 1, TreePath: "0/", Type: 1, Status: 1, Sort: order}
		if parent != nil {
			row.Pid = parent.Id
			row.Level = parent.Level + 1
			row.TreePath = fmt.Sprintf("%s%d/", parent.TreePath, parent.Id)
		}
		_, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: tenant, Name: name, Title: title, Path: path, Icon: icon, Pid: row.Pid, Level: row.Level, TreePath: row.TreePath, Type: 1, Status: 1, Sort: order}).Insert()
		if err != nil {
			return nil, err
		}
		byID[id] = row
		byName[name] = row
		return row, nil
	}
	root, err := ensure("NotificationCenter", "通知中心", "/notification-center", "lucide:bell", 1900, nil, 11)
	if err != nil {
		return err
	}
	// Use the accessible-child resolver in the frontend instead of a fixed inbox redirect.
	root.Redirect = ""
	touched[root.Id] = true
	var templates, deliveries *entity.AdminMenu
	if hasMenu("SmsTemplate") || hasMenu("SmsVariable") || hasMenu("NotificationTemplates") {
		templates, err = ensure("NotificationTemplateCenter", "消息模板", "/notification-center/templates", "lucide:files", 1906, root, 2)
		if err != nil {
			return err
		}
	}
	if hasMenu("SmsLog") || hasMenu("NotificationDeliveries") {
		deliveries, err = ensure("NotificationDeliveryCenter", "投递记录", "/notification-center/deliveries", "lucide:history", 1907, root, 4)
		if err != nil {
			return err
		}
	}
	move := func(name, title, path, component string, parent *entity.AdminMenu, order int) {
		for _, row := range byID {
			if row.Name != name || parent == nil {
				continue
			}
			row.Pid = parent.Id
			row.Title = title
			row.Path = path
			row.Component = component
			row.Sort = order
			row.Redirect = ""
			touched[row.Id] = true
		}
	}
	move("NoticeManagement", "发布通知", "/notification-center/publish", "#/views/notification-center/publish.vue", root, 1)
	move("NotificationTemplates", "通用模板", "/notification-center/templates/message", "#/views/notification-center/templates.vue", templates, 0)
	move("SmsTemplate", "短信模板", "/notification-center/templates/sms", "#/views/notification-center/sms-template.vue", templates, 1)
	move("SmsVariable", "短信变量", "/notification-center/templates/variables", "#/views/notification-center/sms-variable.vue", templates, 2)
	move("NotificationDeliveries", "通知投递", "/notification-center/deliveries/notifications", "#/views/notification-center/index.vue", deliveries, 0)
	move("SmsLog", "短信明细", "/notification-center/deliveries/sms", "#/views/notification-center/sms-log.vue", deliveries, 1)
	move("NotificationChannels", "渠道配置", "/notification-center/channels", "#/views/notification-center/channels.vue", root, 3)
	for _, pair := range [][2]string{{"SmsCenter", "NotificationCenter"}, {"NotificationPublish", "NoticeManagement"}} {
		target := byName[pair[1]]
		if target == nil { // Preserve the ID when only the newer publish page was provisioned.
			target = byName[pair[0]]
			if target == nil {
				continue
			}
			target.Name = "NoticeManagement"
			byName[target.Name] = target
			move(target.Name, "发布通知", "/notification-center/publish", "#/views/notification-center/publish.vue", root, 1)
		}
		for _, old := range byID {
			if old.Name != pair[0] {
				continue
			}
			replacements[old.Id] = target.Id
			for _, child := range byID {
				if child.Pid == old.Id {
					child.Pid = target.Id
					touched[child.Id] = true
				}
			}
			old.DeletedAt = gtime.Now()
			old.Status = 2
			old.HideInMenu = true
			touched[old.Id] = true
		}
	}
	// Update descendants by parent IDs, including soft-deleted children. Their
	// deletion batches stay intact and later restores cannot revive the old paths.
	for changed := true; changed; {
		changed = false
		for _, row := range byID {
			if touched[row.Pid] && !touched[row.Id] {
				touched[row.Id] = true
				changed = true
			}
		}
	}
	var ancestry func(*entity.AdminMenu, map[int64]bool) error
	ancestry = func(row *entity.AdminMenu, seen map[int64]bool) error {
		if seen[row.Id] {
			return fmt.Errorf("菜单层级存在循环")
		}
		seen[row.Id] = true
		row.Level = 1
		row.TreePath = "0/"
		if row.Pid != 0 {
			p := byID[row.Pid]
			if p == nil {
				return fmt.Errorf("迁移菜单缺少父级")
			}
			if err := ancestry(p, seen); err != nil {
				return err
			}
			row.Level = p.Level + 1
			row.TreePath = fmt.Sprintf("%s%d/", p.TreePath, p.Id)
		}
		return nil
	}
	ids := make([]int64, 0, len(touched))
	for id := range touched {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		row := byID[id]
		if err := ancestry(row, map[int64]bool{}); err != nil {
			return err
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminMenu{TenantId: tenant, Id: id}).Data(do.AdminMenu{Pid: row.Pid, Level: row.Level, TreePath: row.TreePath, Name: row.Name, Title: row.Title, Path: row.Path, Component: row.Component, Redirect: row.Redirect, Sort: row.Sort, Status: row.Status, HideInMenu: row.HideInMenu}).Update(); err != nil {
			return err
		}
	}
	var grants []entity.AdminRoleMenu
	if err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Unscoped().Where("tenant_id", tenant).Order("id").Scan(&grants); err != nil {
		return err
	}
	active := map[[2]int64]bool{}
	history := map[[3]int64]bool{}
	for _, grant := range grants {
		key := [2]int64{grant.RoleId, grant.MenuId}
		history[[3]int64{grant.RoleId, grant.MenuId, grant.DeleteBatchId}] = true
		if grant.DeletedAt == nil {
			active[key] = true
		}
	}
	for _, grant := range grants {
		id := grant.MenuId
		if replacement := replacements[id]; replacement != 0 {
			id = replacement
		}
		if !touched[grant.MenuId] && !touched[id] {
			continue
		}
		for id != 0 {
			key := [2]int64{grant.RoleId, id}
			row := byID[id]
			if row == nil {
				break
			}
			historyKey := [3]int64{grant.RoleId, id, grant.DeleteBatchId}
			if !active[key] && (grant.DeletedAt == nil || !history[historyKey]) {
				if err := insertNotificationMigratedGrantTx(ctx, tx, tenant, id, grant); err != nil {
					return err
				}
				history[historyKey] = true
				if grant.DeletedAt == nil {
					active[key] = true
				}
			}
			id = row.Pid
		}
	}
	for oldID := range replacements {
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Id: oldID}).Delete(); err != nil {
			return err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenant, MenuId: oldID}).Delete(); err != nil {
			return err
		}
	}
	if tenant == consts.DefaultTenantId {
		var packages []entity.TenantPackage
		if err := dao.TenantPackage.Ctx(ctx).TX(tx).Unscoped().Order("id").LockUpdate().Scan(&packages); err != nil {
			return err
		}
		for _, pkg := range packages {
			if pkg.MenuIds == nil {
				continue
			}
			before := gconv.Int64s(pkg.MenuIds.Array())
			after := consolidatedNotificationPackageMenus(before, byID, touched, replacements)
			if len(after) == len(before) && fmt.Sprint(after) == fmt.Sprint(before) {
				continue
			}
			if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Unscoped().Where("id", pkg.Id).Data(do.TenantPackage{MenuIds: gjson.New(after), Version: pkg.Version + 1}).Update(); err != nil {
				return err
			}
		}
	}
	return consolidateLegacySMSChannelTx(ctx, tx, tenant)
}

func consolidatedNotificationPackageMenus(before []int64, rows map[int64]*entity.AdminMenu, touched map[int64]bool, replacements map[int64]int64) []int64 {
	seen := map[int64]bool{}
	after := make([]int64, 0, len(before))
	add := func(id int64) {
		if !seen[id] {
			seen[id] = true
			after = append(after, id)
		}
	}
	for _, id := range before {
		if replacement := replacements[id]; replacement != 0 {
			id = replacement
		}
		add(id)
		if !touched[id] {
			continue
		}
		for row := rows[id]; row != nil && row.Pid != 0; row = rows[row.Pid] {
			add(row.Pid)
		}
	}
	return after
}

func consolidateLegacySMSChannelTx(ctx context.Context, tx gdb.TX, tenant string) error {
	var legacy entity.SysConfig
	if err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenant, Key: "sms.provider"}).Scan(&legacy); err != nil && !isNoRowsError(err) {
		return err
	}
	if legacy.Id == 0 {
		return nil
	}
	existing, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Channel: "sms"}).Count()
	if err != nil {
		return err
	}
	// Existing per-tenant configuration always wins. Import an in-use legacy HTTP
	// gateway once, encrypted, without making any outbound request.
	if existing == 0 && legacy.Status == 1 && strings.EqualFold(legacy.Value, "http") {
		config := model.NotificationChannelInput{Channel: "sms", Status: 1, Endpoint: g.Cfg().MustGet(ctx, "sms.http.endpoint").String(), Token: g.Cfg().MustGet(ctx, "sms.http.token").String()}
		if err := validateNotificationChannel(config); err != nil {
			return fmt.Errorf("旧短信网关配置不完整，请先完成通知中心渠道配置")
		}
		if config.Token == "" || strings.ContainsAny(config.Token, "\r\n") {
			return fmt.Errorf("旧短信认证信息不完整")
		}
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		id := utility.GenID()
		encrypted, err := jobpayload.EncryptJSONObject(key, tenant, id, notificationChannelPurpose, gconv.Map(config))
		if err != nil {
			return err
		}
		if _, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Data(do.NotificationChannel{Id: id, TenantId: tenant, Channel: "sms", Status: 1, Settings: gjson.New(encrypted)}).Insert(); err != nil {
			return err
		}
	}
	_, err = dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenant, Id: legacy.Id}).Delete()
	return err
}

// Migration-only insertion preserves the original creation/deletion timestamps
// and deletion batch, unlike a new business grant with automatic timestamps.
func insertNotificationMigratedGrantTx(ctx context.Context, tx gdb.TX, tenant string, menuID int64, grant entity.AdminRoleMenu) error {
	var createdAt, deletedAt, deleteBatchID any
	if grant.CreatedAt != nil {
		createdAt = grant.CreatedAt.Time
	}
	if grant.DeletedAt != nil {
		deletedAt = grant.DeletedAt.Time
	}
	// The entity represents SQL NULL as zero; zero is not an actual deletion batch.
	if grant.DeleteBatchId != 0 {
		deleteBatchID = grant.DeleteBatchId
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_role_menu(id,tenant_id,role_id,menu_id,created_at,deleted_at,deleted_by,delete_batch_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, utility.GenID(), tenant, grant.RoleId, menuID, createdAt, deletedAt, grant.DeletedBy, deleteBatchID)
	return err
}
