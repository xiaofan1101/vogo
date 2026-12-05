import type { RoleApi } from '#/api/system/role';

import { readFileSync } from 'node:fs';

import { beforeEach, describe, expect, it, vi } from 'vitest';

import en from '../../locales/langs/en-US/navigation.json';
import zh from '../../locales/langs/zh-CN/navigation.json';
import { fieldChangeTitle, fieldResourceTitle } from '../system/role/field-resource-titles';

const locale = vi.hoisted(() => ({ value: 'zh-CN' }));
vi.mock('@vben/preferences', () => ({
  preferences: {
    app: {
      get locale() {
        return locale.value;
      },
    },
  },
}));
vi.mock('#/locales', () => ({
  $t: (key: string) =>
    (locale.value === 'en-US' ? en : zh)[key.replace('navigation.', '') as keyof typeof zh],
}));

type CatalogItem = { name: string; nameEn?: string };
type CatalogField = CatalogItem & Omit<RoleApi.FieldPermissionField, 'name'>;
type CatalogResource = CatalogItem &
  Omit<RoleApi.FieldPermissionResource, 'fields' | 'name'> & {
    fields: CatalogField[];
  };
const catalog: CatalogResource[] = JSON.parse(
  readFileSync('apps/server/internal/fieldpolicy/catalog.json', 'utf8'),
).resources;
/** 服务端按界面语言选好资源和字段的名称后返回（目录里存了中英文两份）。 */
function served(lang: string): RoleApi.FieldPermissionResource[] {
  const pick = (item: CatalogItem) => (lang === 'en-US' && item.nameEn ? item.nameEn : item.name);
  return catalog.map(({ nameEn: _resourceEn, ...item }) => ({
    ...item,
    fields: item.fields.map(({ nameEn: _fieldEn, ...field }) => ({
      ...field,
      name: pick({ ...field, nameEn: _fieldEn }),
    })),
    name: pick({ name: item.name, nameEn: _resourceEn }),
  }));
}
let resources = served('zh-CN');
const resource = (code: string) => resources.find((item) => item.code === code)!;
beforeEach(() => {
  locale.value = 'zh-CN';
  resources = served('zh-CN');
});

describe('field resource menu titles', () => {
  it('uses page titles across modules instead of independent resource abbreviations', () => {
    for (const [code, title] of Object.entries({
      'system:dept': '部门管理',
      'system:role': '角色管理',
      'system:user': '用户管理',
      'system:menu': '菜单管理',
      'system:post': '岗位管理',
      'system:attachment': '文件管理',
      'system:export-task': '导出任务',
      'member:tenant-member': '会员列表',
      'cms:article': '文章管理',
      'job-center:job': '任务管理',
      'agent-manager:node': 'Agent管理',
      'tenant:package': '套餐管理',
      'tenant:backup': '备份恢复',
      'sms:log': '短信明细',
    }))
      expect(fieldResourceTitle(resource(code))).toBe(title);
  });

  it('keeps shared-page resources distinct and leaves resources without a page named', () => {
    expect(fieldResourceTitle(resource('system:dict-type'))).toBe('字典管理 / 字典类型');
    expect(fieldResourceTitle(resource('system:dict-data'))).toBe('字典管理 / 字典数据');
    expect(fieldResourceTitle(resource('config-center:app'))).toBe('配置管理 / 配置应用');
    expect(fieldResourceTitle(resource('tenant:order'))).toBe('订阅订单 / 订单');
    expect(fieldResourceTitle(resource('tenant:contract'))).toBe('订阅订单 / 合同');
    expect(fieldResourceTitle(resource('agent-manager:certificate'))).toBe('节点证书');
    const unknown = { ...resource('system:dept'), code: 'custom:resource', name: '自定义资源' };
    expect(fieldResourceTitle(unknown)).toBe('自定义资源');
  });

  it('uses the same menu localization in English without changing catalog data', () => {
    locale.value = 'en-US';
    resources = served('en-US');
    const before = JSON.stringify(resources);
    expect(fieldResourceTitle(resource('system:dept'))).toBe(en.DeptManagement);
    expect(fieldResourceTitle(resource('system:dict-type'))).toBe(
      `${en.DictManagement} / Dictionary types`,
    );
    expect(fieldResourceTitle(resource('agent-manager:certificate'))).toBe('Node certificates');
    for (const item of resources) expect(fieldResourceTitle(item)).not.toMatch(/[\u3400-\u9fff]/u);
    expect(JSON.stringify(resources)).toBe(before);
  });

  it('uses the same titles for change previews and keeps exact field identifiers', () => {
    expect(fieldChangeTitle('system:dept.leaderUserName', resources)).toBe('部门管理 · 负责人姓名');
    expect(fieldChangeTitle('system:dict-type.name', resources)).toBe('字典管理 / 字典类型 · 名称');
    expect(fieldChangeTitle('system:dept.unknown', resources)).toBeUndefined();
    locale.value = 'en-US';
    resources = served('en-US');
    expect(fieldChangeTitle('system:dept.leaderUserName', resources)).toBe(
      `${en.DeptManagement} · Leader user name`,
    );
  });
});
