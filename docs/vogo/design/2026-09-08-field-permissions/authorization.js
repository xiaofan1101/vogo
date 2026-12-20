// Design prototype only. These rules and sample identities are not a runtime policy.
const clone = (value) => structuredClone(value);
const departments = [
  { id: 'hq', name: '总部', parent: null },
  { id: 'sales', name: '销售中心', parent: 'hq' },
  { id: 'east', name: '华东销售部', parent: 'sales' },
  { id: 'shanghai', name: '上海销售组', parent: 'east' },
  { id: 'hangzhou', name: '杭州销售组', parent: 'east' },
  { id: 'south', name: '华南销售部', parent: 'sales' },
  { id: 'operations', name: '运营中心', parent: 'hq' },
  { id: 'support', name: '客户服务部', parent: 'operations' },
  { id: 'finance', name: '财务部', parent: 'hq' },
  { id: 'engineering', name: '研发中心', parent: 'hq' },
];
const people = [
  { id: 'lin', name: '林晓玲', dept: 'east' },
  { id: 'zhao', name: '赵晨', dept: 'operations' },
  { id: 'chen', name: '陈安', dept: 'finance' },
];
const samples = [
  { id: 'lin', name: '林晓玲', dept: 'east' },
  { id: 'wang', name: '王佳', dept: 'east' },
  { id: 'zhou', name: '周宁', dept: 'shanghai' },
  { id: 'sun', name: '孙悦', dept: 'hangzhou' },
  { id: 'he', name: '何洋', dept: 'south' },
  { id: 'zhao', name: '赵晨', dept: 'operations' },
  { id: 'xu', name: '徐青', dept: 'support' },
  { id: 'chen', name: '陈安', dept: 'finance' },
  { id: 'outside', name: '其他租户示例', dept: null, outside: true },
];
const scopeModes = [
  { value: 4, name: '仅本人', icon: 'users', description: '仅查看与本人关联的记录' },
  { value: 2, name: '本部门', icon: 'building-2', description: '查看本人所在部门的记录' },
  {
    value: 3,
    name: '本部门及子部门',
    icon: 'folder-tree',
    description: '包含本部门及其全部下级部门',
  },
  { value: 1, name: '全部数据', icon: 'database', description: '当前租户内的全部授权记录' },
];
const scopeName = (value) => scopeModes.find((mode) => mode.value === value)?.name;
const departmentName = (id) => departments.find((dept) => dept.id === id)?.name ?? '其他租户';
function descendants(id) {
  return [
    id,
    ...departments.filter((dept) => dept.parent === id).flatMap((dept) => descendants(dept.id)),
  ];
}

export function createAuthorizationDesigner(catalog, ui) {
  const { $, html, icon, hydrateIcons, notify, snapshot, onChange, showDialog } = ui;
  const initial = { features: {}, scope: { mode: 3, extra: ['support'] }, api: {} };
  catalog.pages
    .filter((page) => !page.platformOnly && ['201', '202', '401'].includes(page.id))
    .forEach((page) => {
      initial.features[`page:${page.id}`] = true;
      page.actions
        .filter((action) => action.read)
        .forEach((action) => {
          initial.features[action.code] = true;
        });
    });
  initial.api['openapi:config:read'] = true;
  initial.api['openapi:config:subscribe'] = true;
  let state = clone(initial);
  let saved = clone(initial);
  let active = 'features';
  let featureModule = '系统管理';
  let apiService = '全部服务';
  let chosen = new Set();
  let previewPerson = 'lin';
  const featureLookup = new Map(
    catalog.pages.flatMap((page) => [
      [`page:${page.id}`, { page, name: `${page.name} / 页面入口` }],
      ...page.actions.map((action) => [
        action.code,
        { page, name: `${page.name} / ${action.name}` },
      ]),
    ]),
  );
  const featureCount = (page) =>
    page.actions.filter((action) => state.features[action.code]).length;
  const granted = (page) => !!state.features[`page:${page.id}`];
  const moduleOrder = [
    '系统管理',
    '会员管理',
    '内容管理',
    '配置中心',
    '任务中心',
    'Agent中心',
    '安全中心',
    '系统监控',
    'Server中心',
    '短信中心',
    '仪表盘',
    '租户管理',
    '开发工具',
  ];

  function change(mutate) {
    snapshot();
    mutate();
    render();
    onChange();
  }
  function featureRows() {
    const term = $('#function-search')?.value.trim().toLowerCase() ?? '';
    const onlyGranted = $('#function-granted')?.checked;
    return catalog.pages.filter(
      (page) =>
        (featureModule === '全部模块' || page.module === featureModule) &&
        (!onlyGranted || granted(page) || featureCount(page)) &&
        (!term ||
          `${page.name} ${page.module} ${page.path} ${page.actions.map((action) => `${action.name} ${action.code}`).join(' ')}`
            .toLowerCase()
            .includes(term)),
    );
  }
  function apiRows() {
    const term = $('#api-search')?.value.trim().toLowerCase() ?? '';
    return catalog.apis.filter(
      (api) =>
        (apiService === '全部服务' || api.service === apiService) &&
        (!$('#api-granted')?.checked || state.api[api.id]) &&
        (!term || `${api.name} ${api.path} ${api.method} ${api.id}`.toLowerCase().includes(term)),
    );
  }
  function empty(message, clear) {
    return `<div class="empty">${icon('search')}<strong>${message}</strong><button data-clear="${clear}">清除筛选</button></div>`;
  }
  function setFeature(page, mode) {
    if (page.platformOnly) return;
    if (mode === 'none') {
      delete state.features[`page:${page.id}`];
      page.actions.forEach((action) => delete state.features[action.code]);
    } else {
      state.features[`page:${page.id}`] = true;
      page.actions.forEach((action) => {
        if (!action.code.startsWith('platform:') && (mode === 'all' || action.read)) {
          state.features[action.code] = true;
        }
      });
    }
  }

  function featureShell() {
    return `<div class="intro"><p>按页面管理入口与操作。页面使用的后台接口随功能权限校验。</p><button class="text-button" data-rule="features">${icon('info')}授权规则</button></div>
      <div class="authorization-layout"><aside class="resource-panel"><div class="resource-header"><strong>功能模块</strong><span>${catalog.pages.length} 个页面</span></div>
      <nav id="function-nav" aria-label="功能模块"></nav><div class="resource-footnote">当前配置为租户角色</div></aside>
      <section class="authorization-panel"><div class="resource-title"><div><div class="eyebrow">功能权限</div><h2 id="function-title"></h2><p id="function-caption"></p></div><div class="compact-stat"><strong id="function-total"></strong><span>已授权页面</span></div></div>
      <div class="field-tools"><label class="search-box feature-search">${icon('search')}<input id="function-search" placeholder="查找页面、操作或权限码" aria-label="查找页面、操作或权限码" /></label><label class="checkbox"><input id="function-granted" type="checkbox" />仅已授权</label></div>
      <div class="catalog-batch"><label class="checkbox"><input id="function-all" type="checkbox" />选择当前结果</label><span id="function-selected"></span><div><button data-feature-batch="read">授予查看</button><button data-feature-batch="all">全部授权</button><button data-feature-batch="none">撤销授权</button></div></div>
      <div id="function-pages" class="catalog-scroll"></div><div class="table-caption">${icon('info')}选择操作会包含页面入口；撤销入口会同时撤销该页操作。</div></section></div>`;
  }
  function renderFeatures() {
    const rows = featureRows();
    const selectable = rows.filter((page) => !page.platformOnly);
    chosen = new Set([...chosen].filter((id) => selectable.some((page) => page.id === id)));
    $('#function-nav').innerHTML = ['全部模块', ...moduleOrder]
      .map((module) => {
        const pages = catalog.pages.filter(
          (page) => module === '全部模块' || page.module === module,
        );
        return `<button class="resource-button ${module === featureModule ? 'active' : ''}" data-function-module="${html(module)}"><span>${html(module)}</span><span class="resource-numbers">${pages.filter(granted).length} / ${pages.length}</span></button>`;
      })
      .join('');
    $('#function-title').textContent = featureModule;
    $('#function-caption').textContent = `${rows.length} 个页面 · 页面入口与操作独立配置`;
    $('#function-total').textContent = catalog.pages.filter(granted).length;
    $('#function-selected').textContent = `已选择 ${chosen.size} 个页面`;
    $('#function-all').disabled = !selectable.length;
    $('#function-all').checked =
      !!selectable.length && selectable.every((page) => chosen.has(page.id));
    $('#function-all').indeterminate = !!chosen.size && !$('#function-all').checked;
    document
      .querySelectorAll('[data-feature-batch]')
      .forEach((button) => (button.disabled = !chosen.size));
    $('#function-pages').innerHTML =
      rows
        .map(
          (page) => `<article class="feature-card ${page.platformOnly ? 'restricted' : ''}">
      <header><label class="page-select"><input type="checkbox" data-page-select="${page.id}" aria-label="选择${html(page.name)}" ${chosen.has(page.id) ? 'checked' : ''} ${page.platformOnly ? 'disabled' : ''} /><span><strong>${html(page.name)}</strong><small>${html(page.path)}</small></span></label>
      <div class="feature-card-meta"><span>${featureCount(page)} / ${page.actions.length} 项操作</span>${page.platformOnly ? '<span class="tag">平台专属</span>' : `<label class="checkbox"><input type="checkbox" data-page-entry="${page.id}" aria-label="进入${html(page.name)}" ${granted(page) ? 'checked' : ''} />页面入口</label>`}</div></header>
      ${page.platformOnly ? '<p class="restriction-reason">由平台角色管理，当前租户角色不可授予。</p>' : ''}
      <div class="feature-actions">${page.actions.map((action) => `<label class="action-option ${action.sensitive ? 'sensitive-action' : ''}" title="${html(action.code)}"><input type="checkbox" data-feature-code="${html(action.code)}" aria-label="${html(action.name)}" ${state.features[action.code] ? 'checked' : ''} ${page.platformOnly || action.code.startsWith('platform:') ? 'disabled' : ''} /><span>${html(action.name)}${action.code.startsWith('platform:') ? '<small>平台专属</small>' : ''}${action.sensitive ? '<small>敏感操作</small>' : ''}</span></label>`).join('') || '<span class="muted">该页面仅设置入口访问</span>'}</div></article>`,
        )
        .join('') || empty('没有匹配的功能', 'features');
  }

  function scopeShell() {
    return `<div class="intro"><p>配置这个角色能访问哪些记录。数据范围不会改变功能或字段权限。</p><button class="text-button" data-rule="scope">${icon('info')}范围规则</button></div>
      <div class="scope-layout"><section class="scope-settings"><div class="section-heading"><div><h2>基础数据范围</h2><p>按使用此角色的账号身份计算</p></div><span class="tag">当前租户</span></div>
      <div id="scope-modes" class="scope-modes" role="radiogroup" aria-label="基础数据范围"></div>
      <div class="section-heading extra-heading"><div><h2>额外可见部门</h2><p>在基础范围之外，补充所选部门及全部子部门</p></div><button id="clear-departments" class="text-button">清空补充</button></div>
      <label class="search-box">${icon('search')}<input id="department-search" aria-label="搜索补充部门" placeholder="搜索部门" /></label>
      <div id="department-note" class="inline-explanation"></div><div id="department-tree" class="department-tree" role="group" aria-label="额外可见部门"></div>
      <div class="note subtle-note">基础范围随账号所属部门计算；补充部门固定指向所选组织。</div></section>
      <aside class="scope-preview"><div class="section-heading"><div><h2>范围预览</h2><p>以演示账号解释当前角色的规则</p></div><span class="tag">示例</span></div>
      <label class="input-label" for="scope-person">预览账号</label><select id="scope-person">${people.map((person) => `<option value="${person.id}" ${person.id === previewPerson ? 'selected' : ''}>${person.name} · ${departmentName(person.dept)}</option>`).join('')}</select>
      <div id="scope-explanation" class="scope-explanation"></div><div id="scope-stats" class="scope-stats"></div>
      <label class="checkbox outside-toggle"><input id="scope-outside" type="checkbox" />显示范围外示例</label>
      <div class="scope-sample-scroll"><table class="scope-sample"><thead><tr><th>示例记录</th><th>归属部门</th><th>结果</th></tr></thead><tbody id="scope-samples"></tbody></table></div>
      <div class="scope-preview-note">这里只预览本角色。账号还有其他角色时，可见范围会合并；跨租户限制始终有效。</div></aside></div>`;
  }
  function scopeResult(row, person) {
    if (row.outside) return { allowed: false, reason: '租户隔离' };
    if (state.scope.mode === 1) return { allowed: true, reason: '全部数据' };
    if (state.scope.mode === 4 && row.id === person.id)
      return { allowed: true, reason: '本人记录' };
    if (state.scope.mode === 2 && row.dept === person.dept)
      return { allowed: true, reason: '本部门' };
    if (state.scope.mode === 3 && descendants(person.dept).includes(row.dept))
      return { allowed: true, reason: row.dept === person.dept ? '本部门' : '子部门' };
    if (state.scope.extra.some((id) => descendants(id).includes(row.dept)))
      return { allowed: true, reason: '补充部门' };
    return { allowed: false, reason: '范围之外' };
  }
  function renderScope() {
    $('#scope-modes').innerHTML = scopeModes
      .map(
        (mode) =>
          `<button class="scope-option ${mode.value === state.scope.mode ? 'selected' : ''}" role="radio" aria-label="${mode.name}" aria-checked="${mode.value === state.scope.mode}" data-scope-mode="${mode.value}">${icon(mode.icon)}<span><strong>${mode.name}</strong><small>${mode.description}</small></span>${mode.value === state.scope.mode ? icon('circle-check') : ''}</button>`,
      )
      .join('');
    const all = state.scope.mode === 1;
    $('#clear-departments').disabled = all || !state.scope.extra.length;
    $('#department-note').textContent = all
      ? '全部数据已覆盖这些部门。补充选择暂不参与计算，切换范围后仍保留。'
      : `已补充 ${state.scope.extra.length} 个部门；自动包含其子部门`;
    const term = $('#department-search').value.trim();
    function branch(parent, depth) {
      return departments
        .filter((dept) => dept.parent === parent)
        .map((dept) => {
          const childIds = descendants(dept.id);
          if (term && !childIds.some((id) => departmentName(id).includes(term))) return '';
          const explicit = state.scope.extra.includes(dept.id);
          const inherited = state.scope.extra.some(
            (id) => id !== dept.id && descendants(id).includes(dept.id),
          );
          return `<div class="department-node" style="--depth:${depth}"><label><input type="checkbox" data-department="${dept.id}" aria-label="补充${dept.name}" ${explicit || inherited ? 'checked' : ''} ${all || inherited ? 'disabled' : ''} />${icon(childIds.length > 1 ? 'folder-tree' : 'building-2')}<span>${dept.name}</span></label><small>${inherited ? '由上级包含' : childIds.length > 1 ? `含 ${childIds.length - 1} 个下级` : ''}</small></div>${branch(dept.id, depth + 1)}`;
        })
        .join('');
    }
    $('#department-tree').innerHTML =
      branch(null, 0) || '<div class="empty compact-empty">没有匹配的部门</div>';
    const person = people.find((entry) => entry.id === previewPerson);
    const results = samples.map((row) => ({ ...row, ...scopeResult(row, person) }));
    const allowed = results.filter((row) => row.allowed);
    const extras = all
      ? '不另计补充部门'
      : state.scope.extra.map(departmentName).join('、') || '没有补充部门';
    $('#scope-explanation').innerHTML =
      `<div><span>基础范围</span><strong>${scopeName(state.scope.mode)}</strong></div><div><span>所属部门</span><strong>${departmentName(person.dept)}</strong></div><div><span>补充范围</span><strong>${html(extras)}</strong></div>`;
    $('#scope-stats').innerHTML =
      `<div><strong>${allowed.length}<small> / ${samples.length}</small></strong><span>可见示例记录</span></div><div><strong>${new Set(allowed.map((row) => row.dept)).size}</strong><span>涉及部门</span></div>`;
    $('#scope-samples').innerHTML = results
      .filter((row) => row.allowed || $('#scope-outside').checked)
      .map(
        (row) =>
          `<tr><td>${row.name}</td><td>${departmentName(row.dept)}</td><td><span class="scope-result ${row.allowed ? 'allowed' : ''}">${icon(row.allowed ? 'check' : 'lock-keyhole')}${row.reason}</span></td></tr>`,
      )
      .join('');
    hydrateIcons();
  }

  function apiShell() {
    return `<div class="intro"><p>仅管理供外部应用调用的接口。后台管理页面使用的接口归功能权限管理。</p><button class="text-button" data-rule="api">${icon('info')}纳入规则</button></div>
      <div class="authorization-layout"><aside class="resource-panel"><div class="resource-header"><strong>开放服务</strong><span>${catalog.apis.length} 个接口</span></div><nav id="api-nav" aria-label="开放服务"></nav><div class="api-sidebar-note">${icon('key-round')}<strong>凭证与角色共同生效</strong><span>授予接口许可后，仍需外部应用凭证及对应资源授权。</span></div></aside>
      <section class="authorization-panel"><div class="resource-title"><div><div class="eyebrow">API 权限</div><h2 id="api-title"></h2><p>按服务管理外部应用的接口调用许可</p></div><div class="compact-stat"><strong id="api-total"></strong><span>允许调用</span></div></div>
      <div class="field-tools"><label class="search-box feature-search">${icon('search')}<input id="api-search" placeholder="查找接口名称、路径或权限码" aria-label="查找开放接口" /></label><label class="checkbox"><input type="checkbox" id="api-granted" />仅已授权接口</label></div>
      <div class="catalog-batch"><label class="checkbox"><input type="checkbox" id="api-all" />选择当前接口</label><span id="api-selected"></span><div><button data-api-batch="allow">允许调用</button><button data-api-batch="deny">撤销授权</button></div></div>
      <div id="api-list" class="catalog-scroll"></div><div class="api-scope-note">${icon('shield-check')}绑定本角色的外部应用凭证仍受租户、应用、命名空间或任务范围限制。</div></section></div>`;
  }
  function renderApis() {
    const rows = apiRows();
    chosen = new Set([...chosen].filter((id) => rows.some((api) => api.id === id)));
    $('#api-nav').innerHTML = ['全部服务', ...new Set(catalog.apis.map((api) => api.service))]
      .map((service) => {
        const apis = catalog.apis.filter(
          (api) => service === '全部服务' || api.service === service,
        );
        return `<button class="resource-button ${service === apiService ? 'active' : ''}" data-api-service="${service}"><span>${service}</span><span class="resource-numbers">${apis.filter((api) => state.api[api.id]).length} / ${apis.length}</span></button>`;
      })
      .join('');
    $('#api-title').textContent = apiService === '全部服务' ? '开放 API' : apiService;
    $('#api-total').textContent = catalog.apis.filter((api) => state.api[api.id]).length;
    $('#api-selected').textContent = `已选择 ${chosen.size} 项`;
    $('#api-all').disabled = !rows.length;
    $('#api-all').checked = !!rows.length && rows.every((api) => chosen.has(api.id));
    $('#api-all').indeterminate = !!chosen.size && !$('#api-all').checked;
    document
      .querySelectorAll('[data-api-batch]')
      .forEach((button) => (button.disabled = !chosen.size));
    $('#api-list').innerHTML =
      rows
        .map(
          (api) =>
            `<article class="api-card"><div class="api-card-main"><div class="api-card-title"><input type="checkbox" data-api-select="${api.id}" aria-label="选择${api.name}" ${chosen.has(api.id) ? 'checked' : ''} /><h3>${api.name}</h3><span class="tag ${api.kind === '执行' ? 'sensitive' : ''}">${api.kind}</span></div><div class="api-path"><span class="http-method ${api.method.toLowerCase()}">${api.method}</span><code>${html(api.path)}</code></div><p>${api.summary}</p><div class="api-credential">${icon('key-round')}${api.credential}</div></div><div class="api-card-actions"><button role="switch" aria-label="允许${api.name}" aria-checked="${!!state.api[api.id]}" data-api-toggle="${api.id}" class="grant-switch ${state.api[api.id] ? 'granted' : ''}">${state.api[api.id] ? icon('check') : icon('plus')}${state.api[api.id] ? '已授权' : '未授权'}</button><button class="text-button" data-api-detail="${api.id}">查看详情</button></div></article>`,
        )
        .join('') || empty('没有匹配的开放接口', 'api');
  }
  function apiDetail(id) {
    const api = catalog.apis.find((entry) => entry.id === id);
    showDialog(
      api.name,
      `<div class="api-path dialog-api-path"><span class="http-method ${api.method.toLowerCase()}">${api.method}</span><code>${html(api.path)}</code></div><p>${api.summary}</p><dl class="detail-list"><dt>所属服务</dt><dd>${api.service}</dd><dt>认证方式</dt><dd>${api.credential}</dd><dt>资源范围</dt><dd>${api.resourceScope}</dd><dt>当前角色</dt><dd>${state.api[id] ? '允许调用' : '未授权'}</dd><dt>拟定权限码</dt><dd><code>${id}</code></dd></dl><div class="note">接口已经存在。统一角色授权及凭证绑定是本次设计内容；原型不会创建凭证、发起接口调用或改变当前接入方式。</div>`,
    );
  }

  function handleChange(target) {
    if (['api-granted', 'function-granted'].includes(target.id)) {
      chosen.clear();
      render();
      return;
    }
    if (target.id === 'scope-person') {
      previewPerson = target.value;
      renderScope();
      return;
    }
    if (target.id === 'scope-outside') {
      renderScope();
      return;
    }
    if (target.id === 'function-all') {
      featureRows()
        .filter((page) => !page.platformOnly)
        .forEach((page) => (target.checked ? chosen.add(page.id) : chosen.delete(page.id)));
      render();
      return;
    }
    if (target.id === 'api-all') {
      apiRows().forEach((api) => (target.checked ? chosen.add(api.id) : chosen.delete(api.id)));
      render();
      return;
    }
    if (target.dataset.pageSelect || target.dataset.apiSelect) {
      const id = target.dataset.pageSelect || target.dataset.apiSelect;
      if (target.checked) chosen.add(id);
      else chosen.delete(id);
      render();
      return;
    }
    if (target.dataset.pageEntry) {
      const page = catalog.pages.find((entry) => entry.id === target.dataset.pageEntry);
      if (page.platformOnly) return;
      change(() => {
        if (target.checked) state.features[`page:${page.id}`] = true;
        else setFeature(page, 'none');
      });
      if (!target.checked) notify('已同时撤销该页面入口和操作，可撤销上一步');
    }
    if (target.dataset.featureCode) {
      const code = target.dataset.featureCode;
      const { page } = featureLookup.get(code);
      if (page.platformOnly || code.startsWith('platform:')) return;
      change(() => {
        if (target.checked) {
          state.features[code] = true;
          state.features[`page:${page.id}`] = true;
        } else delete state.features[code];
      });
    }
    if (target.dataset.department && state.scope.mode !== 1) {
      const id = target.dataset.department;
      change(() => {
        state.scope.extra = state.scope.extra.filter(
          (current) => !descendants(id).includes(current),
        );
        if (target.checked) state.scope.extra.push(id);
      });
    }
  }
  function handleClick(button) {
    if (!button) return;
    if (button.dataset.functionModule) {
      featureModule = button.dataset.functionModule;
      chosen.clear();
      render();
    }
    if (button.dataset.apiService) {
      apiService = button.dataset.apiService;
      chosen.clear();
      render();
    }
    if (button.dataset.featureBatch) {
      const pages = featureRows().filter((page) => chosen.has(page.id) && !page.platformOnly);
      if (!pages.length) return;
      change(() => pages.forEach((page) => setFeature(page, button.dataset.featureBatch)));
      notify(`已调整 ${pages.length} 个页面；可预览具体权限变更`);
    }
    if (button.dataset.apiBatch) {
      const apis = apiRows().filter((api) => chosen.has(api.id));
      if (!apis.length) return;
      change(() =>
        apis.forEach((api) => {
          if (button.dataset.apiBatch === 'allow') state.api[api.id] = true;
          else delete state.api[api.id];
        }),
      );
      notify(`已调整 ${apis.length} 项开放接口许可`);
    }
    if (button.dataset.apiToggle)
      change(() => {
        const id = button.dataset.apiToggle;
        if (state.api[id]) delete state.api[id];
        else state.api[id] = true;
      });
    if (button.dataset.apiDetail) apiDetail(button.dataset.apiDetail);
    if (button.dataset.scopeMode)
      change(() => (state.scope.mode = Number(button.dataset.scopeMode)));
    if (button.id === 'clear-departments' && state.scope.mode !== 1)
      change(() => (state.scope.extra = []));
    if (button.dataset.clear === 'features') {
      $('#function-search').value = '';
      $('#function-granted').checked = false;
      chosen.clear();
      render();
    }
    if (button.dataset.clear === 'api') {
      $('#api-search').value = '';
      $('#api-granted').checked = false;
      chosen.clear();
      render();
    }
    if (button.dataset.rule) showRule(button.dataset.rule);
  }
  function showRule(section) {
    const rules = {
      features: [
        '功能权限如何生效',
        '<p>页面入口决定菜单是否可进入，操作决定能做哪些事情。该页面调用的后台接口由同一套功能权限在服务端校验。</p><p>选择操作会自动包含页面入口；取消入口会同步撤销本角色在该页面的操作。「授予查看」只增加查询类操作，保留已有授权；导入、导出和修改需要分别选择。</p><div class="note">多角色功能许可合并。角色管理范围、套餐以及平台边界继续约束可授权内容，前端隐藏不是安全校验。</div>',
      ],
      scope: [
        '数据范围如何计算',
        '<p>本部门与子部门以使用角色的账号所在部门为准；补充部门在基础范围之外增加所选部门及全部下级。</p><p>同一账号有多个角色时，数据可见范围会合并；字段权限仍独立限制具体内容。选「全部数据」也不能跨出租户边界。</p><div class="note">预览使用虚构组织和账号，只解释当前角色的规则。真实生效范围由服务端根据身份、部门和有效角色计算；各资源必须绑定正确的归属字段。</div>',
      ],
      api: [
        '哪些接口进入 API 权限',
        '<table class="dialog-table"><thead><tr><th>接口类型</th><th>管理方式</th></tr></thead><tbody><tr><td>配置客户端、外部系统触发任务</td><td>进入开放 API 目录，叠加凭证及资源范围</td></tr><tr><td>后台管理页面调用的接口</td><td>由功能权限控制，不在 API 页重复配置</td></tr><tr><td>官网、会员自助、公开文档</td><td>按公开访问或会员身份规则管理</td></tr><tr><td>支付回调、签名附件、健康检查</td><td>沿用签名校验或基础设施规则</td></tr><tr><td>Agent 通信协议</td><td>沿用设备注册、证书与专用协议授权</td></tr></tbody></table><div class="note">是否进入目录由调用对象与业务用途明确登记，不仅根据 URL 是否含 /api 判断。现有后台接口不会因为这里授予许可而开放给第三方。</div>',
      ],
    };
    showDialog(...rules[section]);
  }

  function render() {
    const focused = document.activeElement;
    const focusAttribute = [
      'data-page-select',
      'data-page-entry',
      'data-feature-code',
      'data-department',
      'data-scope-mode',
      'data-api-select',
      'data-api-toggle',
      'data-api-service',
      'data-function-module',
    ].find((attribute) => focused?.hasAttribute(attribute));
    const focusValue = focusAttribute ? focused.getAttribute(focusAttribute) : null;
    if (active === 'features' && $('#function-pages')) renderFeatures();
    if (active === 'scope' && $('#department-tree')) renderScope();
    if (active === 'api' && $('#api-list')) renderApis();
    hydrateIcons();
    if (focusAttribute && !focused.isConnected) {
      $(`#other-tab [${focusAttribute}="${CSS.escape(focusValue)}"]`)?.focus({
        preventScroll: true,
      });
    }
  }
  function activate(tab) {
    active = tab;
    chosen.clear();
    if (tab === 'features') $('#other-tab').innerHTML = featureShell();
    if (tab === 'scope') $('#other-tab').innerHTML = scopeShell();
    if (tab === 'api') $('#other-tab').innerHTML = apiShell();
    render();
  }
  function changes() {
    const output = [];
    for (const key of new Set([...Object.keys(state.features), ...Object.keys(saved.features)])) {
      if (!!state.features[key] === !!saved.features[key]) continue;
      output.push({
        category: 'features',
        key: `features|${key}`,
        name: featureLookup.get(key).name,
        before: saved.features[key] ? '已授权' : '未授权',
        after: state.features[key] ? '已授权' : '未授权',
      });
    }
    if (state.scope.mode !== saved.scope.mode)
      output.push({
        category: 'scope',
        key: 'scope|mode',
        name: '基础数据范围',
        before: scopeName(saved.scope.mode),
        after: scopeName(state.scope.mode),
      });
    const extraNames = (values) =>
      [...values].sort().map(departmentName).join('、') || '未补充部门';
    if (extraNames(state.scope.extra) !== extraNames(saved.scope.extra))
      output.push({
        category: 'scope',
        key: 'scope|extra',
        name: '额外可见部门（包含子部门）',
        before: extraNames(saved.scope.extra),
        after: extraNames(state.scope.extra),
      });
    for (const api of catalog.apis) {
      if (!!state.api[api.id] !== !!saved.api[api.id])
        output.push({
          category: 'api',
          key: `api|${api.id}`,
          name: `${api.service} / ${api.name}`,
          before: saved.api[api.id] ? '允许调用' : '未授权',
          after: state.api[api.id] ? '允许调用' : '未授权',
        });
    }
    return output;
  }
  function revert(key) {
    const [category, id] = key.split('|');
    if (category === 'scope') state.scope[id] = clone(saved.scope[id]);
    if (category === 'api') {
      if (saved.api[id]) state.api[id] = true;
      else delete state.api[id];
    }
    if (category === 'features') {
      const { page } = featureLookup.get(id);
      if (saved.features[id]) {
        state.features[id] = true;
        state.features[`page:${page.id}`] = true;
      } else if (id.startsWith('page:')) setFeature(page, 'none');
      else delete state.features[id];
    }
    render();
  }

  // Event handlers are attached once; tab rendering does not multiply listeners.
  const root = $('#other-tab');
  root.addEventListener('input', (event) => {
    if (['api-search', 'function-search'].includes(event.target.id)) {
      chosen.clear();
      render();
    }
    if (event.target.id === 'department-search') renderScope();
  });
  root.addEventListener('change', (event) => handleChange(event.target));
  root.addEventListener('click', (event) => handleClick(event.target.closest('button')));
  root.addEventListener('keydown', (event) => {
    const button = event.target.closest('[data-scope-mode]');
    if (!button || !['ArrowDown', 'ArrowLeft', 'ArrowRight', 'ArrowUp'].includes(event.key)) return;
    event.preventDefault();
    const offset = ['ArrowLeft', 'ArrowUp'].includes(event.key) ? -1 : 1;
    const index = scopeModes.findIndex((mode) => mode.value === Number(button.dataset.scopeMode));
    const next = scopeModes[(index + offset + scopeModes.length) % scopeModes.length].value;
    change(() => (state.scope.mode = next));
    $(`[data-scope-mode="${next}"]`).focus();
  });

  return {
    activate,
    changes,
    render,
    revert,
    getState: () => clone(state),
    setState: (value) => {
      state = clone(value);
      chosen.clear();
      render();
    },
    saveBaseline: () => {
      saved = clone(state);
    },
    discard: () => {
      state = clone(saved);
      chosen.clear();
      render();
    },
  };
}
