// Interaction prototype only. No authentication, API calls, role writes or persisted policy.
import { createAuthorizationDesigner } from './authorization.js';

const [inventory, icons, catalog] = await Promise.all([
  fetch('./inventory.json').then((response) => response.json()),
  fetch('./icons.json').then((response) => response.json()),
  fetch('./permission-catalog.json').then((response) => response.json()),
]);
const $ = (selector) => document.querySelector(selector);
const $$ = (selector) => [...document.querySelectorAll(selector)];
const html = (value) =>
  String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
const icon = (name) =>
  `<i data-icon="${name}"><svg aria-hidden="true" viewBox="0 0 24 24">${icons[name]?.body ?? ''}</svg></i>`;
function hydrateIcons() {
  $$('i[data-icon]').forEach((node) => {
    if (!node.children.length)
      node.innerHTML = `<svg aria-hidden="true" viewBox="0 0 24 24">${icons[node.dataset.icon]?.body ?? ''}</svg>`;
  });
}

const labels = {
  id: '记录 ID',
  tenant_id: '租户标识',
  user_id: '业务用户 ID',
  username: '用户名',
  password: '密码凭证',
  nickname: '昵称',
  real_name: '真实姓名',
  phone: '手机号',
  email: '邮箱',
  gender: '性别',
  birthday: '出生日期',
  level_id: '会员等级',
  group_id: '会员分组',
  points: '积分',
  balance: '资金余额',
  status: '状态',
  register_at: '注册时间',
  register_ip: '注册 IP',
  last_login_at: '最后登录时间',
  remark: '备注',
  created_by: '创建人',
  updated_by: '修改人',
  deleted_by: '删除人',
  created_at: '创建时间',
  updated_at: '修改时间',
  deleted_at: '删除时间',
  avatar_attachment_id: '头像附件',
  avatar: '头像地址',
  dept_id: '所属部门',
  post_ids: '所属岗位',
  valid_from: '生效时间',
  valid_until: '失效时间',
  locked_until: '锁定截止时间',
  must_change_password: '下次登录修改密码',
  notification_preferences: '通知偏好',
  delete_batch_id: '删除批次',
  delete_parent_id: '删除来源',
  sort: '排序',
  name: '名称',
  code: '编码',
  pid: '上级记录',
  leader: '负责人',
  tree_path: '层级路径',
  level: '层级',
  title: '标题',
  path: '路径',
  component: '页面组件',
  icon: '图标',
  type: '类型',
  auth_code: '操作权限标识',
  redirect: '重定向地址',
  hide_in_menu: '隐藏菜单',
  affix_tab: '固定标签页',
  data_scope: '数据范围',
  field_permissions: '字段授权',
  is_builtin: '内置角色标识',
  menu_ids: '菜单授权',
  role_id: '角色',
  menu_id: '菜单',
  content: '内容',
  target_type: '接收范围',
  target_ids: '指定接收对象',
  published_at: '发布时间',
  is_read: '已读状态',
  read_at: '已读时间',
  dismissed_at: '移除时间',
  notice_id: '通知',
  slug: '访问标识',
  summary: '摘要',
  cover: '封面',
  category_id: '分类',
  seo_title: 'SEO 标题',
  seo_keywords: 'SEO 关键词',
  seo_description: 'SEO 描述',
  page_slug: '所属页面',
  subtitle: '副标题',
  image: '图片',
  link_url: '链接地址',
  extra: '扩展内容',
  dict_type: '字典类型',
  label: '标签',
  value: '值',
  css_class: 'CSS 类',
  list_class: '列表样式',
  is_default: '默认项',
  key: '键名',
  group_name: '分组',
  config_key: '配置键名',
  config_value: '配置值',
  value_type: '值类型',
  invoke_target: '调用目标',
  cron_expression: 'Cron 表达式',
  misfire_policy: '错过执行策略',
  concurrent: '允许并发',
  task_name: '任务名称',
  error: '错误信息',
  duration: '耗时',
  started_at: '开始时间',
  finished_at: '完成时间',
  retry_of: '重试来源',
  method: '请求方法',
  url: '访问地址',
  ip: 'IP 地址',
  user_agent: '客户端信息',
  request_body: '请求内容',
  response_body: '响应内容',
  location: '登录位置',
  browser: '浏览器',
  os: '操作系统',
  msg: '结果信息',
  login_time: '登录时间',
  member_id: '会员',
  points_min: '最低积分',
  discount: '折扣',
  change_type: '变动类型',
  reason: '原因',
  amount: '变动金额',
  before_balance: '变动前余额',
  after_balance: '变动后余额',
  biz_no: '业务单号',
  checkin_date: '签到日期',
  reward_points: '奖励积分',
  menu_type: '菜单类型',
  external: '外部链接',
  success: '是否成功',
  message: '说明信息',
  template_id: '短信模板',
  template_code: '模板编码',
  template_snapshot: '模板快照',
  provider_template_id: '服务商模板 ID',
  signature: '短信签名',
  example: '示例',
  request_id: '请求 ID',
  phone_masked: '脱敏手机号',
  phone_hash: '手机号摘要',
  variables: '模板变量',
  provider: '服务商',
  provider_message_id: '服务商消息 ID',
  sent_at: '发送时间',
  app_id: '配置应用',
  owner: '负责人',
  description: '描述',
  environment_id: '配置环境',
  require_approval: '需要审核',
  cluster_id: '配置集群',
  data_center: '数据中心',
  format: '内容格式',
  is_public: '共享命名空间',
  current_release_id: '当前发布版本',
  current_gray_release_id: '灰度发布版本',
  draft_version: '草稿版本',
  namespace_id: '命名空间',
  namespace_name: '命名空间名称',
  target_cluster_id: '目标集群',
  source_namespace_id: '来源命名空间',
  is_secret: '敏感配置',
  release_key: '发布标识',
  version: '版本',
  source_draft_version: '来源草稿版本',
  comment: '发布说明',
  release_type: '发布类型',
  snapshot: '发布快照',
  checksum: '内容校验值',
  gray_rule: '灰度规则',
  base_release_id: '基准版本',
  requested_by: '申请人',
  reviewed_by: '审核人',
  review_comment: '审核意见',
  requested_at: '申请时间',
  reviewed_at: '审核时间',
  key_id: '密钥标识',
  secret_hash: '密钥摘要',
  namespace_scopes: '授权命名空间',
  expires_at: '到期时间',
  last_used_at: '最后使用时间',
  cluster_name: '集群名称',
  client_ip: '客户端 IP',
  labels: '标签',
  last_seen_at: '最后在线时间',
  runtime_environment_id: '运行环境',
  agent_type: 'Agent 类型',
  route_strategy: '路由策略',
  block_strategy: '阻塞策略',
  max_concurrency: '最大并发',
  trusted_execution: '可信执行',
  settings: '运行配置',
  revision: '配置版本',
  configuration_id: '配置方案',
  token_hash: '令牌摘要',
  used_at: '使用时间',
  used_machine_id: '使用设备',
  used_agent_id: '使用 Agent',
  machine_id: '设备标识',
  agent_id: 'Agent 标识',
  token_id: '令牌标识',
  hostname: '主机名',
  arch: '架构',
  capabilities: '执行能力',
  total_slots: '总执行槽位',
  available_slots: '可用槽位',
  config_revision: '配置版本',
  registered_at: '注册时间',
  credential_expires_at: '凭证到期时间',
  certificate_fingerprint: '证书指纹',
  certificate_pem: '证书内容',
  private_key_ciphertext: '私钥密文',
  fingerprint: '指纹',
  serial_number: '序列号',
  not_before: '有效期开始',
  not_after: '有效期结束',
  node_id: '节点',
  certificate_authority_id: '证书颁发机构',
  revoked_at: '吊销时间',
  collected_at: '采集时间',
  cpu_percent: 'CPU 使用率',
  memory_bytes: '内存用量',
  heap_bytes: '堆内存',
  disk_free_bytes: '磁盘可用空间',
  goroutines: '协程数量',
  gc_pause_ns: '垃圾回收停顿',
  open_fds: '打开的文件数',
  running_tasks: '运行任务数',
  queue_depth: '队列深度',
  spool_bytes: '暂存空间',
  outbox_items: '待发消息数',
  dead_letter_items: '死信数量',
  reconnect_count: '重连次数',
  websocket_rtt_ms: '连接延迟',
  handler_metrics: '处理器指标',
  schedule_type: '触发方式',
  timezone: '时区',
  interval_seconds: '执行间隔',
  next_trigger_at: '下次触发时间',
  handler_type: '处理器类型',
  handler_params: '执行参数',
  agent_selector: '节点选择条件',
  timeout_seconds: '超时',
  retry_count: '重试次数',
  retry_interval_seconds: '重试间隔',
  shard_count: '分片数量',
  api_trigger_enabled: '允许 API 触发',
  api_token_id: 'API 令牌标识',
  api_token_hash: 'API 令牌摘要',
  last_triggered_at: '上次触发时间',
  job_id: '任务',
  parent_job_id: '父任务',
  child_job_id: '子任务',
  condition: '依赖条件',
  parent_execution_id: '父执行记录',
  job_code: '任务编码',
  job_name: '任务名称',
  trigger_type: '触发方式',
  trigger_key: '触发标识',
  definition_snapshot: '任务快照',
  trigger_params: '触发参数',
  result: '执行结果',
  error_message: '错误信息',
  progress: '进度',
  total_shards: '总分片数',
  success_shards: '成功分片数',
  failed_shards: '失败分片数',
  scheduled_at: '计划执行时间',
  triggered_at: '触发时间',
  timeout_at: '超时时间',
  trace_id: '追踪 ID',
  execution_id: '执行记录',
  shard_id: '执行分片',
  shard_index: '分片序号',
  shard_total: '分片总数',
  shard_param: '分片参数',
  preferred_agent_id: '首选节点',
  assigned_agent_id: '分配节点',
  current_attempt: '当前执行尝试',
  attempt_no: '尝试序号',
  lease_token: '执行租约凭证',
  lease_expires_at: '租约到期',
  available_at: '可执行时间',
  dispatched_at: '派发时间',
  acknowledged_at: '确认时间',
  last_heartbeat_at: '最近心跳',
  exit_code: '退出码',
  retryable: '允许重试',
  attempt_id: '执行尝试',
  seq: '顺序号',
  stream: '输出类型',
  logged_at: '日志时间',
  event_types: '事件类型',
  channel: '通知渠道',
  receivers: '接收人',
  cooldown_seconds: '冷却时间',
  rule_id: '告警规则',
  event_type: '事件类型',
  receiver: '接收对象',
  dedupe_key: '去重标识',
  payload: '消息内容',
  schema_mode: '租户隔离方式',
  schema_name: '数据库命名空间',
  db_host: '数据库连接信息',
  package_id: '套餐',
  contact_name: '联系人',
  contact_phone: '联系电话',
  contact_email: '联系邮箱',
  domain: '访问域名',
  logo: '标志',
  theme: '主题',
  expire_at: '到期时间',
  grace_days: '宽限天数',
  archive_status: '归档状态',
  archived_at: '归档时间',
  purge_after: '计划清理时间',
  system_name: '系统名称',
  size: '文件大小',
  driver: '存储驱动',
  object_key: '存储对象标识',
  order_id: '订单',
  attachment_id: '附件',
  attachment_url: '附件地址',
  reviewed_by: '审核人',
  tax_no: '税号',
  amount_cents: '金额',
  invoice_no: '发票号码',
  issued_at: '开票时间',
  file_url: '文件地址',
  order_no: '订单号',
  subject: '订单主题',
  currency: '币种',
  months: '月数',
  pay_method: '支付方式',
  paid_at: '支付时间',
  max_users: '账号上限',
  max_storage: '存储上限',
  monthly_price_cents: '月度价格',
  package_version: '套餐版本',
  tenant_count: '租户数量',
  add_only: '仅新增授权',
  operator_id: '操作人',
  provider_trade_no: '服务商交易号',
  callback_id: '回调标识',
  raw_payload: '交易原始内容',
  payment_id: '支付流水',
  diff_cents: '差异金额',
  checked_at: '核对时间',
  quota_key: '配额类型',
  quota_value: '配额上限',
  refunded_at: '退款时间',
  old_expire_at: '原到期时间',
  new_expire_at: '新到期时间',
  start_at: '开始时间',
  auto_renew: '自动续费',
  ext: '文件扩展名',
  mime_type: '文件类型',
  export_type: '导出类型',
  query: '查询条件',
  row_count: '记录数量',
  file_name: '文件名称',
  gen_type: '生成类型',
  gen_template: '生成模板',
  var_name: '变量名',
  options: '生成选项',
  db_name: '数据库',
  table_name: '数据表',
  table_comment: '表说明',
  module_name: '模块名称',
  business_name: '业务名称',
  master_columns: '字段定义',
  gen_status: '生成状态',
  module: '模块',
  action: '操作',
  target_id: '目标对象',
  actor_id: '操作人 ID',
  actor_name: '操作人名称',
  before_data: '修改前数据',
  after_data: '修改后数据',
  metric: '指标',
  comparator: '比较方式',
  threshold: '阈值',
  window_minutes: '统计窗口',
  consecutive_hits: '连续触发次数',
  channels: '通知渠道',
  silenced_until: '静默截止时间',
  incident_id: '告警事件',
  receiver_ciphertext: '接收人密文',
  receiver_masked: '脱敏接收人',
  current_value: '当前指标值',
  threshold_value: '触发阈值',
  resolved_by: '处理人',
  resolved_at: '解决时间',
  occurrence_count: '发生次数',
  detail: '详情',
  instance_id: '实例',
  sampled_at: '采样时间',
  available: '可用状态',
  memory_total: '总内存',
  memory_used: '已用内存',
  memory_percent: '内存使用率',
  disk_total: '总磁盘',
  disk_used: '已用磁盘',
  disk_percent: '磁盘使用率',
  network_received_bytes: '网络接收量',
  network_sent_bytes: '网络发送量',
  process_cpu_percent: '进程 CPU',
  process_memory_bytes: '进程内存',
  goroutine_num: '协程数量',
  database_available: '数据库可用',
  redis_available: '缓存可用',
  bucket_at: '统计时间',
  route: '接口路由',
  status_class: '响应状态分类',
  request_count: '请求数',
  error_count: '错误数',
  slow_count: '慢请求数',
  duration_sum_ms: '总响应时间',
  duration_max_ms: '最大响应时间',
  duration_buckets: '耗时分布',
  acknowledged_by: '确认人',
  finished_at: '完成时间',
  started_at: '开始时间',
};
const modeLabels = { hidden: '隐藏', readonly: '只读', editable: '可编辑' };
const primary = inventory.tables.filter((resource) =>
  ['业务资源', '只读业务记录'].includes(resource.classification),
);
const modules = [
  '系统管理',
  '会员管理',
  '内容管理',
  '租户与交易',
  '配置中心',
  '任务中心',
  'Agent 中心',
  '短信中心',
  '系统监控',
  '公共与开发工具',
];
const generatedFields = new Set(['last_login_at', 'last_login_ip', 'register_at', 'register_ip']);
const auditFields = new Set([
  'created_at',
  'created_by',
  'deleted_at',
  'deleted_by',
  'updated_at',
  'updated_by',
]);
const fixedFields = new Set([
  'checksum',
  'config_revision',
  'current_gray_release_id',
  'current_release_id',
  'db_host',
  'delete_batch_id',
  'delete_parent_id',
  'draft_version',
  'id',
  'is_builtin',
  'lease_expires_at',
  'level',
  'must_change_password',
  'revision',
  'schema_mode',
  'schema_name',
  'tenant_id',
  'tree_path',
  'version',
]);
const specialFields = new Set([
  'data_scope',
  'definition_snapshot',
  'field_permissions',
  'handler_params',
  'master_columns',
  'menu_ids',
  'namespace_scopes',
  'notification_preferences',
  'options',
  'post_ids',
  'raw_payload',
  'settings',
  'snapshot',
  'trigger_params',
]);
const personal =
  /phone|email|birthday|balance|amount|tax_no|private_key|secret|password|receiver|contact|token_hash|raw_payload/;
function descriptor(resource, field) {
  const key = field.column;
  const secret =
    /password|secret_hash|token_hash|private_key_ciphertext|phone_hash|lease_token|receiver_ciphertext/.test(
      key,
    );
  const system =
    fixedFields.has(key) || (resource.table === 'shared.tenant_member' && key === 'user_id');
  const special = specialFields.has(key);
  const fixed = secret || system || special;
  const readOnly =
    resource.classification === '只读业务记录' || auditFields.has(key) || generatedFields.has(key);
  const defaultMode =
    secret || (resource.table === 'shared.admin_user' && ['email', 'phone'].includes(key))
      ? 'hidden'
      : fixed || readOnly
        ? 'readonly'
        : 'editable';
  const allowed = fixed
    ? [defaultMode]
    : readOnly
      ? ['hidden', 'readonly']
      : ['hidden', 'readonly', 'editable'];
  return {
    key,
    full: `${resource.table}.${key}`,
    label: labels[key] ?? (field.comment?.split(/[，；。]/)[0] || key),
    sensitive: personal.test(key),
    fixed,
    allowed,
    defaultMode,
    group: fixed ? '系统固定与专用权限' : auditFields.has(key) ? '审计信息' : '业务信息',
    hint: secret
      ? '由凭证操作管理，不开放普通读取'
      : special
        ? '由对应业务的专用权限管理'
        : system
          ? '页面定位或系统维护所需'
          : resource.table === 'shared.tenant_member' && ['balance', 'points'].includes(key)
            ? '修改仍通过调账或积分操作'
            : readOnly
              ? '由业务流程或系统生成'
              : '',
  };
}
for (const resource of primary)
  resource.rows = resource.fields.map((field) => descriptor(resource, field));
let current = 'shared.tenant_member';
let opened = new Set(['会员管理']);
let selected = new Set();
let custom = {
  'shared.tenant_member.phone': 'readonly',
  'shared.tenant_member.email': 'hidden',
  'shared.tenant_member.balance': 'readonly',
  'shared.admin_user.phone': 'hidden',
};
let saved = { ...custom };
let undoStack = [];
let toastTimeout;
let authorization;
const categoryLabels = {
  features: '功能权限',
  scope: '数据权限',
  fields: '字段权限',
  api: 'API 权限',
};
const currentResource = () => primary.find((resource) => resource.table === current);
const mode = (field, map = custom) => map[field.full] ?? field.defaultMode;
const fieldChanges = () =>
  primary.flatMap((resource) =>
    resource.rows
      .filter((field) => custom[field.full] !== saved[field.full])
      .map((field) => ({
        resource,
        field,
        before: mode(field, saved),
        after: mode(field),
        customBefore: saved[field.full],
        customAfter: custom[field.full],
      })),
  );
function changes() {
  return [
    ...fieldChanges().map((entry) => ({
      category: 'fields',
      key: `fields|${entry.field.full}`,
      name: `${entry.resource.name} / ${entry.field.label}`,
      before: `${modeLabels[entry.before]} · ${entry.customBefore === undefined ? '默认' : '自定义'}`,
      after: `${modeLabels[entry.after]} · ${entry.customAfter === undefined ? '恢复默认' : '自定义'}`,
    })),
    ...(authorization?.changes() ?? []),
  ];
}
function notify(message) {
  clearTimeout(toastTimeout);
  $('#toast').textContent = message;
  $('#toast').hidden = false;
  toastTimeout = setTimeout(() => {
    $('#toast').hidden = true;
  }, 3200);
}
function snapshot() {
  undoStack.push({ fields: { ...custom }, authorization: authorization?.getState() });
  if (undoStack.length > 30) undoStack.shift();
}
function filteredRows() {
  const term = $('#field-search').value.trim().toLowerCase();
  return currentResource().rows.filter(
    (field) =>
      (!term || `${field.label} ${field.key}`.toLowerCase().includes(term)) &&
      (!$('#sensitive-only').checked || field.sensitive) &&
      (!$('#changed-only').checked || custom[field.full] !== undefined),
  );
}
function renderResources() {
  const term = $('#resource-search').value.trim().toLowerCase();
  const matching = primary.filter(
    (resource) =>
      !term ||
      `${resource.name} ${resource.module}`.toLowerCase().includes(term) ||
      resource.rows.some((field) => `${field.label} ${field.key}`.toLowerCase().includes(term)),
  );
  $('#resource-count').textContent = `${primary.length} 项`;
  $('#resources').innerHTML =
    modules
      .map((module) => {
        const children = matching.filter((resource) => resource.module === module);
        if (!children.length) return '';
        const expanded = !!term || opened.has(module);
        return `<section><button class="module-button" data-module="${html(module)}" aria-expanded="${expanded}"><span>${icon(expanded ? 'chevron-down' : 'chevron-right')}${html(module)}</span><span>${children.length}</span></button>${expanded ? children.map((resource) => `<button class="resource-button ${resource.table === current ? 'active' : ''}" data-resource="${resource.table}" ${resource.table === current ? 'aria-current="true"' : ''}><span>${html(resource.name)}</span><span class="resource-numbers">${resource.rows.length}${resource.rows.some((field) => custom[field.full] !== undefined) ? ' · 已配置' : ''}</span></button>`).join('') : ''}</section>`;
      })
      .join('') || '<div class="empty">没有匹配的资源</div>';
  hydrateIcons();
}
function renderFields() {
  const resource = currentResource();
  const rows = filteredRows();
  const visibleKeys = new Set(rows.map((field) => field.full));
  selected = new Set([...selected].filter((key) => visibleKeys.has(key)));
  $('#current-module').textContent = resource.module;
  $('#current-resource').textContent = resource.name;
  $('#mobile-resource-name').textContent = `${resource.module} / ${resource.name}`;
  const configurable = resource.rows.filter((field) => !field.fixed).length;
  $('#resource-caption').textContent =
    `${resource.rows.length} 个字段 · ${configurable} 个可配置 · ${resource.rows.length - configurable} 个系统固定或专用权限`;
  $('#mode-summary').innerHTML = ['hidden', 'readonly', 'editable']
    .map(
      (key) =>
        `<div><strong>${resource.rows.filter((field) => !field.fixed && mode(field) === key).length}</strong><span>${modeLabels[key]}</span></div>`,
    )
    .join('');
  $('#fields').innerHTML = ['业务信息', '审计信息', '系统固定与专用权限']
    .map((group) => {
      const groupRows = rows.filter((field) => field.group === group);
      if (!groupRows.length) return '';
      return (
        `<tr class="group-row"><td colspan="5">${html(group)}<span>${groupRows.length} 项</span></td></tr>` +
        groupRows
          .map(
            (field) =>
              `<tr data-row="${html(field.full)}"><td class="row-checkbox"><input type="checkbox" data-select="${html(field.full)}" aria-label="选择${html(field.label)}" ${selected.has(field.full) ? 'checked' : ''} ${field.fixed ? 'disabled' : ''} /></td><td><div class="field-label">${html(field.label)}</div><div class="field-code">${html(field.key)}</div>${field.hint ? `<div class="field-hint">${html(field.hint)}</div>` : ''}</td><td><span class="tag ${field.sensitive ? 'sensitive' : ''}">${field.sensitive ? '敏感' : '普通'}</span></td><td>${field.fixed ? `<span class="fixed-mode">${icon('lock-keyhole')}${field.defaultMode === 'hidden' ? '固定隐藏' : '专用权限 / 系统维护'}</span>` : `<div class="access-modes" role="radiogroup" aria-label="${html(field.label)}访问方式">${['hidden', 'readonly', 'editable'].map((key) => `<button role="radio" aria-label="${html(field.label)}：${modeLabels[key]}" aria-checked="${mode(field) === key}" data-mode="${key}" data-field="${html(field.full)}" ${!field.allowed.includes(key) ? 'disabled title="该字段由业务流程生成，不支持直接编辑"' : ''}>${modeLabels[key]}</button>`).join('')}</div>`}</td><td><span class="permission-source ${custom[field.full] !== undefined ? 'custom' : ''}"><span class="source-dot"></span>${field.fixed ? '系统固定' : custom[field.full] !== undefined ? '自定义' : '默认'}</span></td></tr>`,
          )
          .join('')
      );
    })
    .join('');
  $('#empty').hidden = rows.length > 0;
  $('#select-visible').disabled = !rows.some((field) => !field.fixed);
  const visibleSelectable = rows.filter((field) => !field.fixed);
  $('#select-visible').checked =
    visibleSelectable.length > 0 && visibleSelectable.every((field) => selected.has(field.full));
  $('#select-visible').indeterminate =
    visibleSelectable.some((field) => selected.has(field.full)) && !$('#select-visible').checked;
  renderSelection();
  renderSummary();
  hydrateIcons();
}
function renderSelection() {
  $('#selected-count').textContent = `已选择 ${selected.size} 项`;
  const fields = currentResource().rows.filter((field) => selected.has(field.full));
  $$('[data-batch]').forEach((button) => {
    button.disabled =
      fields.length === 0 ||
      fields.some(
        (field) =>
          button.dataset.batch !== 'default' && !field.allowed.includes(button.dataset.batch),
      );
    button.title = fields.length && button.disabled ? '选中字段包含不支持此访问方式的字段' : '';
  });
  $('#clear-selection').disabled = selected.size === 0;
}
function renderSummary() {
  const count = changes().length;
  $$('[data-change-count]').forEach((node) => (node.textContent = count));
  $('#unsaved-summary').textContent = count ? `${count} 项权限变更尚未保存` : '暂无未保存的变更';
  $('#save').disabled = count === 0;
  $('#discard').disabled = count === 0;
  $('#undo').disabled = undoStack.length === 0;
}
function applyFields(fields, value) {
  if (!fields.length) return;
  const applicable = fields.every(
    (field) => !field.fixed && (value === 'default' || field.allowed.includes(value)),
  );
  if (!applicable) {
    notify('包含不支持此访问方式的字段，未应用修改');
    return;
  }
  snapshot();
  fields.forEach((field) => {
    if (value === 'default') delete custom[field.full];
    else custom[field.full] = value;
  });
  renderFields();
  renderResources();
}
function clearFilters() {
  selected.clear();
  $('#field-search').value = '';
  $('#sensitive-only').checked = false;
  $('#changed-only').checked = false;
  renderFields();
}
function showDialog(title, body, footer = '<button data-close>关闭</button>') {
  const dialog = $('#dialog');
  $('#dialog-title').textContent = title;
  $('#dialog-content').innerHTML = body;
  $('#dialog-footer').innerHTML = footer;
  hydrateIcons();
  if (!dialog.open) dialog.showModal();
}
function preview() {
  const changed = changes();
  showDialog(
    '预览权限变更',
    changed.length
      ? `<p>共 <strong>${changed.length}</strong> 项变更，按权限类型核对后统一保存。这里只展示当前角色；账号最终权限还需合并其他有效角色。</p>${Object.entries(
          categoryLabels,
        )
          .map(([category, label]) => {
            const entries = changed.filter((entry) => entry.category === category);
            return entries.length
              ? `<h3 class="change-section">${label}<span>${entries.length} 项</span></h3><table class="dialog-table change-table"><thead><tr><th>配置项</th><th>原设置</th><th>新设置</th><th></th></tr></thead><tbody>${entries.map((entry) => `<tr><td><strong>${html(entry.name)}</strong></td><td>${html(entry.before)}</td><td class="new-mode">${html(entry.after)}</td><td><button class="text-button" data-revert="${html(entry.key)}" aria-label="撤销${html(entry.name)}">撤销</button></td></tr>`).join('')}</tbody></table>`
              : '';
          })
          .join('')}`
      : '<div class="empty">没有待保存的权限变更</div>',
    `<button data-close>继续编辑</button>${changed.length ? '<button id="confirm-save" class="primary">保存演示</button>' : ''}`,
  );
}
function saveDemo() {
  saved = { ...custom };
  authorization.saveBaseline();
  undoStack = [];
  $('#dialog').close();
  renderSummary();
  notify('演示已保存。真实角色授权未发生变化。');
}

$('#resources').addEventListener('click', (event) => {
  const resourceButton = event.target.closest('[data-resource]');
  const moduleButton = event.target.closest('[data-module]');
  if (resourceButton) {
    current = resourceButton.dataset.resource;
    selected.clear();
    $('#field-search').value = '';
    $('#sensitive-only').checked = false;
    $('#changed-only').checked = false;
    $('#field-workspace .resource-panel').classList.remove('mobile-open');
    renderResources();
    renderFields();
    $('#field-scroll').scrollTop = 0;
  } else if (moduleButton) {
    const module = moduleButton.dataset.module;
    if (opened.has(module)) opened.delete(module);
    else opened.add(module);
    renderResources();
  }
});
$('#resource-search').addEventListener('input', renderResources);
['#field-search', '#sensitive-only', '#changed-only'].forEach((selector) =>
  $(selector).addEventListener(selector === '#field-search' ? 'input' : 'change', () => {
    selected.clear();
    renderFields();
  }),
);
$('#fields').addEventListener('change', (event) => {
  if (!event.target.matches('[data-select]')) return;
  if (event.target.checked) selected.add(event.target.dataset.select);
  else selected.delete(event.target.dataset.select);
  renderFields();
});
$('#fields').addEventListener('click', (event) => {
  const button = event.target.closest('[data-mode]');
  if (!button) return;
  const field = currentResource().rows.find((entry) => entry.full === button.dataset.field);
  if (field) applyFields([field], button.dataset.mode);
});
$('#fields').addEventListener('keydown', (event) => {
  const button = event.target.closest('[data-mode]');
  if (!button || !['ArrowDown', 'ArrowLeft', 'ArrowRight', 'ArrowUp'].includes(event.key)) return;
  event.preventDefault();
  const field = currentResource().rows.find((entry) => entry.full === button.dataset.field);
  const offset = ['ArrowLeft', 'ArrowUp'].includes(event.key) ? -1 : 1;
  const next =
    field.allowed[
      (field.allowed.indexOf(button.dataset.mode) + offset + field.allowed.length) %
        field.allowed.length
    ];
  applyFields([field], next);
  $(`[data-field="${field.full}"][data-mode="${next}"]`).focus();
});
$('#select-visible').addEventListener('change', (event) => {
  filteredRows()
    .filter((field) => !field.fixed)
    .forEach((field) => {
      if (event.target.checked) selected.add(field.full);
      else selected.delete(field.full);
    });
  renderFields();
});
$$('[data-batch]').forEach((button) =>
  button.addEventListener('click', () => {
    const count = selected.size;
    applyFields(
      currentResource().rows.filter((field) => selected.has(field.full)),
      button.dataset.batch,
    );
    notify(`已应用到选中的 ${count} 个字段，可在保存前预览或撤销`);
  }),
);
$('#clear-selection').addEventListener('click', () => {
  selected.clear();
  renderFields();
});
$('#clear-filters').addEventListener('click', clearFilters);
$('#mobile-resources').addEventListener('click', () =>
  $('#field-workspace .resource-panel').classList.toggle('mobile-open'),
);
$('#undo').addEventListener('click', () => {
  if (undoStack.length) {
    const previous = undoStack.pop();
    custom = previous.fields;
    authorization.setState(previous.authorization);
    selected.clear();
    renderResources();
    renderFields();
    notify('已撤销上一步修改');
  }
});
$('#discard').addEventListener('click', () =>
  showDialog(
    '放弃未保存的变更',
    `<p>将恢复本轮修改的 <strong>${changes().length}</strong> 项权限设置。演示中已保存的设置不受影响。</p>`,
    '<button data-close>继续编辑</button><button id="confirm-discard" class="primary">放弃变更</button>',
  ),
);
$('#open-preview').addEventListener('click', preview);
$('#save').addEventListener('click', preview);
$('#close-dialog').addEventListener('click', () => $('#dialog').close());
$('#dialog').addEventListener('click', (event) => {
  if (event.target.matches('[data-close]')) $('#dialog').close();
  if (event.target.id === 'confirm-save') saveDemo();
  if (event.target.id === 'confirm-discard') {
    custom = { ...saved };
    authorization.discard();
    undoStack = [];
    selected.clear();
    $('#dialog').close();
    renderResources();
    renderFields();
  }
  const button = event.target.closest('[data-revert]');
  if (button) {
    snapshot();
    const key = button.dataset.revert;
    if (key.startsWith('fields|')) {
      const field = key.slice('fields|'.length);
      if (saved[field] === undefined) delete custom[field];
      else custom[field] = saved[field];
    } else authorization.revert(key);
    renderFields();
    renderResources();
    preview();
  }
});
$('#rules').addEventListener('click', () =>
  showDialog(
    '字段权限如何生效',
    `<div class="rule-row"><strong>隐藏</strong><span>看不到真实值，不能按该字段搜索、排序或修改。</span></div><div class="rule-row"><strong>只读</strong><span>允许查看及现有查询能力，禁止直接修改业务值。</span></div><div class="rule-row"><strong>可编辑</strong><span>还需满足功能权限、数据范围及业务操作规则；不会获得直接改库能力。</span></div><div class="note">多角色按最严格方式合并：隐藏优先，其次只读，最后可编辑。当前页面配置的是本角色，不能代替账号最终权限。系统固定、凭证和不可变记录仍保留专用限制。</div>`,
  ),
);
$('#scope-info').addEventListener('click', () =>
  showDialog(
    '覆盖范围与设计边界',
    `<p>功能目录包含 <strong>63 个页面、392 项操作</strong>；API 目录纳入 <strong>4 个已有外部集成接口</strong>，不包含后台管理页面使用的接口。</p><p>基于项目初始化结构，已逐表整理 <strong>92 张表、1,401 个列定义</strong>的业务归属。此原型演示新的配置方式，字段能力仍需逐项对齐实际 API；不能将原型目录直接当成已经生效的权限。</p><div class="coverage-grid"><div><strong>51</strong><span>业务资源表</span></div><div><strong>24</strong><span>只读业务记录表</span></div><div><strong>6</strong><span>关联关系表</span></div><div><strong>2</strong><span>从属记录表</span></div><div><strong>9</strong><span>系统内部表</span></div></div><p>左侧按模块展示 75 个主要资源示例。关联和从属记录归属主资源；系统内部表不提供普通字段编辑。文章 / 文档等共用表的业务资源将在真实目录中进一步拆分。</p><div class="note">当前正式后台仍使用原有授权实现；字段目录为 2 个资源、12 个字段。新的界面及开放 API 角色绑定均为设计，本页面所有修改仅影响浏览器内的演示草稿。</div>`,
  ),
);
function setTab(tab) {
  if (!['api', 'base', 'features', 'fields', 'scope'].includes(tab)) tab = 'features';
  $$('[data-tab]').forEach((button) => {
    button.classList.toggle('active', button.dataset.tab === tab);
    if (button.dataset.tab === tab) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  });
  selected.clear();
  renderSelection();
  $('#field-workspace').hidden = tab !== 'fields';
  $('#other-tab').hidden = tab === 'fields';
  if (tab === 'base') {
    $('#other-tab').innerHTML =
      '<div class="overview"><h2>角色基本信息</h2><p>角色资料和授权分开管理，避免所有配置堆在同一个弹窗。</p><dl><dt>角色名称</dt><dd>运营管理员</dd><dt>角色编码</dt><dd>operations</dd><dt>角色归属</dt><dd>当前租户 · 演示角色</dd></dl><button class="primary" id="return-fields">配置字段权限</button><p class="overview-note">此区域为角色资料示意。四类权限页签均可体验配置、预览和撤销。</p></div>';
  }
  authorization.activate(tab);
  history.replaceState(null, '', `#${tab}`);
}
$$('[data-tab]').forEach((button) =>
  button.addEventListener('click', () => setTab(button.dataset.tab)),
);
$('#other-tab').addEventListener('click', (event) => {
  if (event.target.id === 'return-fields') setTab('fields');
});
$('#back').addEventListener('click', () => setTab('base'));
window.addEventListener('hashchange', () => setTab(location.hash.slice(1)));
let dark = matchMedia('(prefers-color-scheme: dark)').matches;
function renderTheme() {
  document.body.classList.toggle('dark', dark);
  $('#theme').innerHTML = icon(dark ? 'sun' : 'moon');
}
$('#theme').addEventListener('click', () => {
  dark = !dark;
  renderTheme();
});
window.addEventListener('beforeunload', (event) => {
  if (changes().length) {
    event.preventDefault();
    event.returnValue = '';
  }
});
authorization = createAuthorizationDesigner(catalog, {
  $,
  html,
  icon,
  hydrateIcons,
  notify,
  snapshot,
  onChange: renderSummary,
  showDialog,
});
renderTheme();
renderResources();
renderFields();
setTab(location.hash.slice(1) || 'features');
hydrateIcons();
