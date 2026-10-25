import { $t } from '#/locales';

/** 用户导入模板列，与服务端 ImportCSV 一致：部门填名称路径，角色、岗位填编码（多个用 | 分隔）。 */
export const USER_IMPORT_HEADERS = [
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
];

/**
 * 示例行随界面语言显示姓名、部门路径和备注。
 * 密码留空：忘记删除示例行时这一行会导入失败，而不是建出一个密码公开的账号。
 */
function exampleRow() {
  return [
    'zhangsan',
    '',
    $t('system.texts.importExampleRealName'),
    'zhangsan@example.com',
    '13800000000',
    '1',
    $t('system.texts.importExampleDept'),
    'user',
    'dev',
    '',
    '',
    '1',
    '0',
    $t('system.texts.importExampleRemark'),
  ];
}

function csvCell(value: string) {
  return /[",\r\n]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value;
}

// 带 BOM，Excel 打开时中文不乱码。
function toCsv(rows: string[][]) {
  return `﻿${rows.map((row) => row.map(csvCell).join(',')).join('\r\n')}\r\n`;
}

export function userImportTemplate() {
  return toCsv([USER_IMPORT_HEADERS, exampleRow()]);
}

export function importErrorReport(errors: string[]) {
  return toCsv([['error'], ...errors.map((error) => [error])]);
}

export function downloadCsv(fileName: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  link.click();
  URL.revokeObjectURL(url);
}
