import { describe, expect, it, vi } from 'vitest';

import {
  importErrorReport,
  USER_IMPORT_HEADERS,
  userImportTemplate,
} from '../system/user/import-template';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

describe('user import template', () => {
  it('uses names and codes instead of raw ids', () => {
    expect(USER_IMPORT_HEADERS).toEqual([
      'username',
      'password',
      'real_name',
      'email',
      'phone',
      'gender',
      'dept',
      'role_codes',
      'post_codes',
      'valid_from',
      'valid_until',
      'status',
      'sort',
      'remark',
    ]);
    const lines = userImportTemplate().replace(/^﻿/, '').trim().split('\r\n');
    expect(lines[0]).toBe(USER_IMPORT_HEADERS.join(','));
    expect(lines).toHaveLength(2);
    expect(lines[1]).toContain('system.texts.importExampleDept');
  });

  it('lists every failed row in a downloadable report', () => {
    const report = importErrorReport(['第 2 行: 部门 X 不存在', '第 3 行: 角色编码 "a,b" 不存在']);
    const lines = report.replace(/^﻿/, '').trim().split('\r\n');
    expect(lines).toEqual([
      'error',
      '第 2 行: 部门 X 不存在',
      '"第 3 行: 角色编码 ""a,b"" 不存在"',
    ]);
  });
});
