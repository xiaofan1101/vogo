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

  it('leaves the example password empty so an unedited example row cannot create a usable account', () => {
    const lines = userImportTemplate().replace(/^﻿/, '').trim().split('\r\n');
    const example = lines[1]!.split(',');
    expect(example[USER_IMPORT_HEADERS.indexOf('password')]).toBe('');
  });

  it('uses an ordinary role and an existing post in the example row', () => {
    const lines = userImportTemplate().replace(/^﻿/, '').trim().split('\r\n');
    const example = lines[1]!.split(',');
    expect(example[USER_IMPORT_HEADERS.indexOf('role_codes')]).toBe('user');
    expect(example[USER_IMPORT_HEADERS.indexOf('post_codes')]).toBe('dev');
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
