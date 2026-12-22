package flowcenter

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
)

// Health 是流程体检：definitions 视图检查全部流程定义，其余视图检查数据范围内没有结束的实例。只报告问题，不改数据。
// 只返回有问题的，total 是问题数：一个流程定义可能有几条，一个实例的问题合并成一条。
func (s *Service) Health(ctx context.Context, q fm.Query) (issues []fm.Issue, total int, err error) {
	issues = []fm.Issue{}
	if err = require(ctx, "flow:health"); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var e error
		if q.View == "definitions" {
			issues, total, e = definitionIssuesTx(ctx, tx, q)
		} else {
			issues, total, e = runtimeIssuesTx(ctx, tx, q)
		}
		return e
	})
	return
}

// healthBatch 是体检一次读多少个流程定义：草稿和发布版各自最大 128 KB，分批读，不一次全装进内存。
const healthBatch = 100

// definitionIssuesTx 检查全部流程定义再取一页。配置存成 JSON，有没有问题要在程序里判断，没法只查有问题的。
func definitionIssuesTx(ctx context.Context, tx gdb.TX, q fm.Query) ([]fm.Issue, int, error) {
	m := dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: bizctx.TenantID(ctx)})
	if q.Keyword != "" {
		m = m.Where("name ILIKE ?", pgmodel.LikeContains(q.Keyword))
	}
	issues := []fm.Issue{}
	for after := int64(0); ; {
		var defs []entity.FlowDefinition
		if e := m.Clone().WhereGT("id", after).Fields("id,name,draft,published_version_id,enabled").Order("id").Limit(healthBatch).Scan(&defs); e != nil {
			return nil, 0, e
		}
		found, e := checkDefinitionsTx(ctx, tx, defs)
		if e != nil {
			return nil, 0, e
		}
		issues = append(issues, found...)
		if len(defs) < healthBatch {
			break
		}
		after = defs[len(defs)-1].Id
	}
	p, n := bounds(q)
	total := len(issues)
	from := min((p-1)*n, total)
	return issues[from:min(from+n, total)], total, nil
}

func checkDefinitionsTx(ctx context.Context, tx gdb.TX, defs []entity.FlowDefinition) ([]fm.Issue, error) {
	published, e := publishedConfigsTx(ctx, tx, defs)
	if e != nil {
		return nil, e
	}
	drafts := map[int64]fm.Config{}
	invalid := map[int64]error{}
	configs := []fm.Config{}
	for _, d := range defs {
		c, e := parseConfig(d.Draft)
		if e == nil {
			e = validateConfig(c)
		}
		if e != nil {
			invalid[d.Id] = e
			continue
		}
		drafts[d.Id] = c
		configs = append(configs, c)
	}
	for _, c := range published {
		configs = append(configs, c)
	}
	targets, e := loadTargetsTx(ctx, tx, configs)
	if e != nil {
		return nil, e
	}
	launchable, e := launchableTx(ctx, tx, defs)
	if e != nil {
		return nil, e
	}
	issues := []fm.Issue{}
	for _, d := range defs {
		report := func(kind, message string) {
			issues = append(issues, fm.Issue{ID: strconv.FormatInt(d.Id, 10), Name: d.Name, Kind: kind, Message: message})
		}
		if e := invalid[d.Id]; e != nil {
			report("definition", issueMessage(ctx, e))
		}
		if d.Enabled && d.PublishedVersionId == 0 {
			report("unpublished", i18n.T(ctx, "flow.issue_unpublished", nil))
		}
		if isLaunchOpen(d) && !launchable[strconv.FormatInt(d.Id, 10)] {
			report("launchRoles", i18n.T(ctx, "flow.issue_no_launch_role", nil))
		}
		// 正在使用的是发布版；草稿和发布版问题相同时只报发布版的。
		live, draft := targets.problems(ctx, published[d.Id]), targets.problems(ctx, drafts[d.Id])
		if live != "" {
			report("assignee", i18n.T(ctx, "flow.issue_in_published", i18n.Params{"issue": live}))
		}
		if draft != "" && draft != live {
			report("assignee", i18n.T(ctx, "flow.issue_in_draft", i18n.Params{"issue": draft}))
		}
	}
	return issues, nil
}

// isLaunchOpen 判断流程是不是启用并已发布：这样的流程才会出现在发起目录里，正在使用的是发布版。
func isLaunchOpen(d entity.FlowDefinition) bool {
	return d.Enabled && d.PublishedVersionId > 0
}

// launchableTx 返回这批流程定义里至少选了一个有效发起角色的，键是十进制编号。
func launchableTx(ctx context.Context, tx gdb.TX, defs []entity.FlowDefinition) (map[string]bool, error) {
	ids := []int64{}
	for _, d := range defs {
		if isLaunchOpen(d) {
			ids = append(ids, d.Id)
		}
	}
	if len(ids) == 0 {
		return map[string]bool{}, nil
	}
	return idSet(dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Where(do.FlowDefinitionRole{TenantId: bizctx.TenantID(ctx)}).WhereIn("definition_id", ids).
		Where("role_id IN (?)", roleQuery(ctx, tx).Fields("id")).Fields("DISTINCT definition_id"))
}

// publishedConfigsTx 读启用的流程正在使用的发布版配置，键是流程定义编号。
func publishedConfigsTx(ctx context.Context, tx gdb.TX, defs []entity.FlowDefinition) (map[int64]fm.Config, error) {
	ids := []int64{}
	for _, d := range defs {
		if isLaunchOpen(d) {
			ids = append(ids, d.PublishedVersionId)
		}
	}
	configs := map[int64]fm.Config{}
	if len(ids) == 0 {
		return configs, nil
	}
	var versions []entity.FlowVersion
	if e := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", ids).Fields("definition_id,config").Scan(&versions); e != nil {
		return nil, e
	}
	for _, v := range versions {
		c, e := parseConfig(v.Config)
		if e != nil {
			return nil, e
		}
		configs[v.DefinitionId] = c
	}
	return configs, nil
}

// flowTargets 是一批流程配置引用的用户和角色此刻的状态，键是十进制编号。
type flowTargets struct {
	users, roles map[string]bool // 仍有效的用户、角色
	handlers     map[string]bool // 能办理流程任务的用户
	viewers      map[string]bool // 能查看流程的用户
	approvers    map[string]int  // 角色里能办理流程任务的成员数
	readers      map[string]int  // 角色里能查看流程的成员数
	crowded      map[string]bool // 人数超过上限的节点，键见 stepRolesKey
}

// stepRolesKey 标识按角色指定的节点由哪些人处理：节点类型和角色都相同的节点，人数也相同。
func stepRolesKey(step fm.Step) string {
	return step.Kind + ":" + strings.Join(step.RoleIDs, ",")
}

// loadTargetsTx 一次查出这批配置引用的全部用户和角色的状态，不逐个流程、逐个节点查库。
func loadTargetsTx(ctx context.Context, tx gdb.TX, configs []fm.Config) (t flowTargets, err error) {
	var users, roles []string
	for _, c := range configs {
		for _, step := range c.Steps {
			u, r := stepTargets(step)
			users, roles = append(users, u...), append(roles, r...)
		}
	}
	if len(users) > 0 {
		if t.users, err = idSet(userQuery(ctx, tx).WhereIn("id", users).Fields("id")); err != nil {
			return
		}
		if t.handlers, err = handlersTx(ctx, tx, users); err != nil {
			return
		}
		if t.viewers, err = viewersTx(ctx, tx, users); err != nil {
			return
		}
	}
	if len(roles) > 0 {
		if t.roles, err = idSet(roleQuery(ctx, tx).WhereIn("id", roles).Fields("id")); err != nil {
			return
		}
		if t.approvers, err = roleSizesTx(ctx, tx, roles, stepAudience(ctx, tx, "approval")); err != nil {
			return
		}
		if t.readers, err = roleSizesTx(ctx, tx, roles, stepAudience(ctx, tx, "cc")); err != nil {
			return
		}
		t.crowded, err = t.crowdedStepsTx(ctx, tx, configs)
	}
	return
}

// roleSizesTx 数每个角色有多少成员在 users 里，键是角色的十进制编号，没有成员的角色不在里面。
func roleSizesTx(ctx context.Context, tx gdb.TX, roles []string, users *gdb.Model) (map[string]int, error) {
	rows, e := roleMemberQuery(ctx, tx, roles).Where("ur.user_id IN (?)", users.Fields("id")).
		Fields("ur.role_id, COUNT(DISTINCT ur.user_id) AS size").Group("ur.role_id").All()
	if e != nil {
		return nil, e
	}
	sizes := make(map[string]int, len(rows))
	for _, row := range rows {
		sizes[row["role_id"].String()] = row["size"].Int()
	}
	return sizes, nil
}

// crowdedStepsTx 找出人数超过上限的节点。先按角色人数相加筛掉绝大多数，相加超过的再逐个去重数准：同一个人可能在几个角色里。
func (t flowTargets) crowdedStepsTx(ctx context.Context, tx gdb.TX, configs []fm.Config) (map[string]bool, error) {
	crowded := map[string]bool{}
	for _, c := range configs {
		for _, step := range c.Steps {
			_, stepRoles := stepTargets(step)
			total := 0
			for _, role := range stepRoles {
				total += t.roleSizes(step.Kind)[role]
			}
			key := stepRolesKey(step)
			if _, checked := crowded[key]; checked || total <= maxStepRecipients {
				continue
			}
			over, e := crowdedTx(ctx, tx, step)
			if e != nil {
				return nil, e
			}
			crowded[key] = over
		}
	}
	return crowded, nil
}

// roleSizes 返回这类节点能派给的人在每个角色里有多少。
func (t flowTargets) roleSizes(kind string) map[string]int {
	if kind == "approval" {
		return t.approvers
	}
	return t.readers
}

// problems 说明配置里处理人的问题，没有问题时返回空串。
func (t flowTargets) problems(ctx context.Context, c fm.Config) string {
	inactive := false
	messages := []string{}
	for _, step := range c.Steps {
		users, roles := stepTargets(step)
		if !containsAll(t.users, users) || !containsAll(t.roles, roles) {
			inactive = true
			continue
		}
		// 指定的用户要全部能办理（抄送是能查看）；角色只要有一个成员能办理，和派待办时一致。
		able, problem := t.handlers, "flow.issue_step_no_handler"
		if step.Kind == "cc" {
			able, problem = t.viewers, "flow.issue_cc_no_viewer"
		}
		staffed := containsAll(able, users)
		if step.AssigneeType == "roles" {
			staffed = slices.ContainsFunc(roles, func(id string) bool { return t.roleSizes(step.Kind)[id] > 0 })
			if t.crowded[stepRolesKey(step)] {
				messages = append(messages, i18n.T(ctx, "flow.step_too_many_people", i18n.Params{"step": step.Name}))
			}
		}
		if !staffed {
			messages = append(messages, i18n.T(ctx, problem, i18n.Params{"step": step.Name}))
		}
	}
	if inactive {
		messages = append([]string{i18n.T(ctx, "flow.issue_assignee_reference_invalid", nil)}, messages...)
	}
	return joinIssues(ctx, messages)
}

func joinIssues(ctx context.Context, messages []string) string {
	return strings.Join(messages, i18n.T(ctx, "flow.issue_separator", nil))
}

// problemInstances 查有问题的实例（别名 i）：已阻塞；进行中但没有未办的审批待办、有待办超时、有处理人办不了；已退回但发起人
// 账号已失效，不会再重新提交。先把未办的审批待办按实例汇总再和实例连接，两边各只读一条部分索引
// （flow_task_due_idx、flow_instance_active_idx），不逐个实例去查待办和发起人。按状态分的条件写成 CASE：写成 OR 时规划器会从中
// 再推出一条重复的状态条件，把行数估少，改走别的索引逐行回表。
func problemInstances(ctx context.Context, tx gdb.TX) *gdb.Model {
	tenant := bizctx.TenantID(ctx)
	handlers := withHandlePermission(ctx, tx, userQuery(ctx, tx)).Fields("id")
	tasks := tx.Model("flow_task t LEFT JOIN (?) u ON u.id=t.assignee_id", handlers).Ctx(ctx).Unscoped().
		Where("t.tenant_id", tenant).Where("t.status", "pending").Where("t.kind", "approval").
		Fields("t.instance_id, BOOL_OR(t.due_at<NOW()) AS overdue, BOOL_OR(u.id IS NULL) AS unable").Group("t.instance_id")
	return tx.Model("flow_instance i LEFT JOIN (?) s ON s.instance_id=i.id LEFT JOIN (?) v ON v.id=i.initiator_id", tasks, userQuery(ctx, tx).Fields("id")).Ctx(ctx).Unscoped().
		Where("i.tenant_id", tenant).WhereIn("i.status", []string{"running", "returned", "blocked"}).
		Where("CASE i.status WHEN 'running' THEN s.instance_id IS NULL OR s.overdue OR s.unable WHEN 'returned' THEN v.id IS NULL ELSE true END")
}

// problemPageTx 取一页有问题的实例编号和总数。总数用窗口函数在同一次查询里数：找问题要核对全部未结束的实例和谁有办理权限，
// 分成两次查要算两遍（100 万个实例、10 万个账号的租户，一次约 0.65 秒，两次约 1 秒）。只取编号，实例这一边才能只读索引。
func problemPageTx(problems *gdb.Model, q fm.Query) (ids []int64, total int, err error) {
	p, n := bounds(q)
	var rows []struct {
		Id    int64 `json:"id"`
		Total int   `json:"total"`
	}
	if err = problems.Clone().Fields("i.id, COUNT(1) OVER() AS total").Order("i.id").Page(p, n).Scan(&rows); err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		// 翻到了最后一页之后（例如问题刚处理掉几条），另外数一次，页面才知道该退回哪一页。
		if p > 1 {
			total, err = problems.Count()
		}
		return nil, total, err
	}
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	return ids, rows[0].Total, nil
}

func runtimeIssuesTx(ctx context.Context, tx gdb.TX, q fm.Query) ([]fm.Issue, int, error) {
	// Runtime checks obey the same department scope as instance management.
	m, e := managementScope(ctx, problemInstances(ctx, tx))
	if e != nil {
		return nil, 0, e
	}
	if q.Keyword != "" {
		m = m.Where("i.title ILIKE ?", pgmodel.LikeContains(q.Keyword))
	}
	ids, total, e := problemPageTx(m, q)
	if e != nil || len(ids) == 0 {
		return []fm.Issue{}, total, e
	}
	var rows []entity.FlowInstance
	if e = dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", ids).
		Fields("id,title,status,round,step_index").Order("id").Scan(&rows); e != nil {
		return nil, 0, e
	}
	blocked, e := blockedReasonsTx(ctx, tx, rows)
	if e != nil {
		return nil, 0, e
	}
	pending, e := pendingTasksTx(ctx, tx, rows)
	if e != nil {
		return nil, 0, e
	}
	issues := []fm.Issue{}
	for _, i := range rows {
		tasks := pending[i.Id]
		messages := []string{}
		switch {
		case i.Status == "blocked":
			messages = append(messages, i18n.T(ctx, "flow.issue_blocked", i18n.Params{"reason": blocked[i.Id]}))
		case i.Status == "returned":
			messages = append(messages, i18n.T(ctx, "flow.issue_returned_no_initiator", nil))
		case tasks.total == 0:
			messages = append(messages, i18n.T(ctx, "flow.issue_no_pending", nil))
		}
		if tasks.overdue > 0 {
			messages = append(messages, i18n.T(ctx, "flow.issue_overdue", i18n.Params{"count": tasks.overdue}))
		}
		if tasks.inactive {
			messages = append(messages, i18n.T(ctx, "flow.issue_assignee_inactive", nil))
		}
		if tasks.cannotHandle {
			messages = append(messages, i18n.T(ctx, "flow.issue_assignee_cannot_handle", nil))
		}
		if len(messages) > 0 {
			issues = append(issues, fm.Issue{ID: strconv.FormatInt(i.Id, 10), Name: i.Title, Kind: "runtime", Message: joinIssues(ctx, messages)})
		}
	}
	return issues, total, nil
}

// instanceTasks 汇总一个实例未办的审批待办。
type instanceTasks struct {
	total, overdue         int
	inactive, cannotHandle bool // 有处理人的账号已失效、有处理人没有办理权限
}

// pendingTasksTx 一次汇总这一页实例未办的审批待办。抄送不影响流程，不算在内。
func pendingTasksTx(ctx context.Context, tx gdb.TX, instances []entity.FlowInstance) (map[int64]instanceTasks, error) {
	summary := map[int64]instanceTasks{}
	if len(instances) == 0 {
		return summary, nil
	}
	ids := make([]int64, 0, len(instances))
	for _, i := range instances {
		ids = append(ids, i.Id)
	}
	var tasks []struct {
		InstanceId int64  `json:"instance_id"`
		AssigneeId string `json:"assignee_id"`
		Overdue    bool   `json:"overdue"`
	}
	if e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: bizctx.TenantID(ctx), Status: "pending", Kind: "approval"}).WhereIn("instance_id", ids).
		Fields("instance_id,assignee_id,due_at<NOW() AS overdue").Scan(&tasks); e != nil {
		return nil, e
	}
	if len(tasks) == 0 {
		return summary, nil
	}
	assignees := []string{}
	for _, t := range tasks {
		assignees = append(assignees, t.AssigneeId)
	}
	slices.Sort(assignees)
	assignees = slices.Compact(assignees)
	active, e := idSet(userQuery(ctx, tx).WhereIn("id", assignees).Fields("id"))
	if e != nil {
		return nil, e
	}
	handlers, e := handlersTx(ctx, tx, assignees)
	if e != nil {
		return nil, e
	}
	for _, t := range tasks {
		s := summary[t.InstanceId]
		s.total++
		if t.Overdue {
			s.overdue++
		}
		if !active[t.AssigneeId] {
			s.inactive = true
		} else if !handlers[t.AssigneeId] {
			s.cannotHandle = true
		}
		summary[t.InstanceId] = s
	}
	return summary, nil
}

// blockedReasonsTx 读这些实例里已阻塞的那些当前这次阻塞的原因，按查看人的语言渲染，键是实例编号。
func blockedReasonsTx(ctx context.Context, tx gdb.TX, instances []entity.FlowInstance) (map[int64]string, error) {
	reasons := map[int64]string{}
	current := map[int64]string{}
	ids, keys := []int64{}, []string{}
	for _, i := range instances {
		if i.Status == "blocked" {
			current[i.Id] = blockedEventKey(i)
			ids, keys = append(ids, i.Id), append(keys, current[i.Id])
		}
	}
	if len(ids) == 0 {
		return reasons, nil
	}
	var events []entity.FlowEvent
	if e := dao.FlowEvent.Ctx(ctx).TX(tx).Where(do.FlowEvent{TenantId: bizctx.TenantID(ctx)}).WhereIn("instance_id", ids).WhereIn("request_key", keys).
		Fields("instance_id,request_key,comment,text_params").Scan(&events); e != nil {
		return nil, e
	}
	for _, v := range events {
		if v.RequestKey == current[v.InstanceId] {
			reasons[v.InstanceId] = i18n.Stored(ctx, v.Comment, storedParams(v.TextParams))
		}
	}
	return reasons, nil
}

// issueMessage 是流程体检里定义问题的说明：按编码创建的校验报错按请求语言渲染，其余（配置解析失败）原样显示。
func issueMessage(ctx context.Context, err error) string {
	if message, ok := inputerror.Message(err); ok {
		return i18n.Render(ctx, message)
	}
	return err.Error()
}
