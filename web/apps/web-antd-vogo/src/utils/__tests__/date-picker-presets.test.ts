import type { SFCDescriptor } from 'vue/compiler-sfc';

import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

import { setCurrentTimezone } from '@vben/utils';

import dayjs from 'dayjs';
import ts from 'typescript';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { parse } from 'vue/compiler-sfc';

import {
  createDatePickerPresets,
  createFutureDateRangePresets,
  createHistoryDateRangePresets,
} from '#/utils/date-picker-presets';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const translate = (key: string) => key;
const now = dayjs('2026-09-05 10:15:30');

const PRESETS_MODULE = '#/utils/date-picker-presets';
const SINGLE_FACTORIES = ['createDatePickerPresets'];
const RANGE_FACTORIES = ['createFutureDateRangePresets', 'createHistoryDateRangePresets'];
// Ant Design Vue 的日期类选择器（时间选择器不选日期，不在范围内），模板里写成 a-xxx-picker 或 XxxPicker。
const DATE_PICKER_TAGS = new Set([
  'adatepicker',
  'amonthpicker',
  'aquarterpicker',
  'arangepicker',
  'aweekpicker',
  'datepicker',
  'monthpicker',
  'quarterpicker',
  'rangepicker',
  'weekpicker',
]);
// 共享的历史区间选择器，自带 createHistoryDateRangePresets 快捷项。
const SHARED_HISTORY_PICKER = 'historyrangepicker';
// 不绑定 :presets 的选择器，值是理由：本身就提供共享快捷项，或业务规定了不同起点的专用快捷项。
const PRESET_PROVIDERS: Record<string, string> = {
  'components/history-range-picker.vue <RangePicker>':
    '共享历史区间选择器本身：快捷项是页脚按钮，来自 createHistoryDateRangePresets，由 components/__tests__/history-range-picker.test.ts 挂载验证',
  'views/tenant/list/renew-tenant.vue <a-date-picker>':
    '续费到期日：快捷项是选择器下方的 1/3/6 个月、1/2/3 年按钮，从当前到期时间（已过期或长期有效的从现在）起算，早于起算日的日期不可选；共享快捷项从现在算还含昨天、今天，不适用。由 views/tenant/list/__tests__/tenant-renew.test.ts 验证',
};

type TemplateRoot = NonNullable<NonNullable<SFCDescriptor['template']>['ast']>;
type TemplateChild = TemplateRoot['children'][number];
type TemplateElement = Extract<TemplateChild, { tag: string }>;

function listSourceFiles(directory: string, extensions: string[]): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory())
      return entry.name === '__tests__' ? [] : listSourceFiles(path, extensions);
    return extensions.some((extension) => entry.name.endsWith(extension)) ? [path] : [];
  });
}

function elements(children: TemplateChild[]): TemplateElement[] {
  return children.flatMap((child) => ('tag' in child ? [child, ...elements(child.children)] : []));
}

function presetsBinding(element: TemplateElement) {
  for (const prop of element.props) {
    if (!('exp' in prop) || prop.name !== 'bind') continue;
    const { arg, exp } = prop;
    if (arg && 'content' in arg && arg.content === 'presets' && exp && 'content' in exp) {
      return exp.content;
    }
  }
  return undefined;
}

// 找出 :presets 绑定最终调用的共享快捷项函数：直接调用，或经由脚本里的同名变量。
function presetFactories(script: string, expression: string) {
  const source = ts.createSourceFile('page.ts', script, ts.ScriptTarget.Latest, true);
  const imported: string[] = [];
  const initializers = new Map<string, string>();
  for (const statement of source.statements) {
    if (
      ts.isImportDeclaration(statement) &&
      ts.isStringLiteral(statement.moduleSpecifier) &&
      statement.moduleSpecifier.text === PRESETS_MODULE
    ) {
      const bindings = statement.importClause?.namedBindings;
      if (bindings && ts.isNamedImports(bindings)) {
        imported.push(...bindings.elements.map((element) => element.name.text));
      }
    }
    if (ts.isVariableStatement(statement)) {
      for (const declaration of statement.declarationList.declarations) {
        if (ts.isIdentifier(declaration.name) && declaration.initializer) {
          initializers.set(declaration.name.text, declaration.initializer.getText(source));
        }
      }
    }
  }
  const code = initializers.get(expression.trim()) ?? expression;
  return imported.filter((name) => new RegExp(`\\b${name}\\(`).test(code));
}

interface PickerScan {
  compliant: string[];
  violations: string[];
}

function scanTemplateDatePickers(): PickerScan {
  const compliant: string[] = [];
  const violations: string[] = [];
  for (const file of listSourceFiles(appRoot, ['.vue'])) {
    const path = relative(appRoot, file);
    const { descriptor } = parse(readFileSync(file, 'utf8'), { filename: file });
    const root = descriptor.template?.ast;
    if (!root) continue;
    const script = `${descriptor.script?.content ?? ''}\n${descriptor.scriptSetup?.content ?? ''}`;
    for (const element of elements(root.children)) {
      const tag = element.tag;
      const kind = tag.toLowerCase().replaceAll('-', '');
      const name = `${path} <${tag}>`;
      if (kind === SHARED_HISTORY_PICKER) {
        compliant.push(name);
        continue;
      }
      if (!DATE_PICKER_TAGS.has(kind) || PRESET_PROVIDERS[name]) continue;
      const binding = presetsBinding(element);
      const factories = binding ? presetFactories(script, binding) : [];
      const expected = kind.includes('range') ? RANGE_FACTORIES : SINGLE_FACTORIES;
      if (factories.some((factory) => expected.includes(factory))) compliant.push(name);
      else violations.push(name);
    }
  }
  return { compliant, violations };
}

afterEach(() => {
  vi.useRealTimers();
  setCurrentTimezone();
});

describe('date picker presets', () => {
  it('counts today from the interface time zone by default', () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    vi.useFakeTimers({ toFake: ['Date'] });
    // 此刻在 Kiritimati（UTC+14）已是 9 月 8 日 00:15:30，在 UTC 和东八区仍是 9 月 7 日。
    vi.setSystemTime(new Date('2026-09-07T10:15:30Z'));

    const [today] = createHistoryDateRangePresets(undefined, translate);
    const single = createDatePickerPresets(undefined, translate);

    expect(today?.value.map((date) => date.format())).toEqual([
      '2026-09-08T00:00:00+14:00',
      '2026-09-08T23:59:59+14:00',
    ]);
    expect(single[1]?.value.format()).toBe('2026-09-08T00:15:30+14:00');
  });

  it('provides common single-date shortcuts', () => {
    const presets = createDatePickerPresets(now, translate);

    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.yesterday',
      'core.datePicker.today',
      'core.datePicker.tomorrow',
      'core.datePicker.after7Days',
      'core.datePicker.after1Month',
      'core.datePicker.after3Months',
      'core.datePicker.after6Months',
      'core.datePicker.after1Year',
    ]);
    expect(presets.map(({ value }) => value.format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2026-09-04 10:15:30',
      '2026-09-05 10:15:30',
      '2026-09-06 10:15:30',
      '2026-09-12 10:15:30',
      '2026-10-05 10:15:30',
      '2026-12-05 10:15:30',
      '2027-03-05 10:15:30',
      '2027-09-05 10:15:30',
    ]);
  });

  it('provides the eight historical shortcuts from the first to the last second of their days', () => {
    const presets = createHistoryDateRangePresets(now, translate);
    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.today',
      'core.datePicker.yesterday',
      'core.datePicker.last7Days',
      'core.datePicker.last30Days',
      'core.datePicker.last90Days',
      'core.datePicker.thisWeek',
      'core.datePicker.thisMonth',
      'core.datePicker.lastMonth',
    ]);
    expect(
      presets.map(({ value }) => value.map((date) => date.format('YYYY-MM-DD HH:mm:ss'))),
    ).toEqual([
      ['2026-09-05 00:00:00', '2026-09-05 23:59:59'],
      ['2026-09-04 00:00:00', '2026-09-04 23:59:59'],
      ['2026-08-30 00:00:00', '2026-09-05 23:59:59'],
      ['2026-08-07 00:00:00', '2026-09-05 23:59:59'],
      ['2026-06-08 00:00:00', '2026-09-05 23:59:59'],
      ['2026-08-31 00:00:00', '2026-09-05 23:59:59'],
      ['2026-09-01 00:00:00', '2026-09-05 23:59:59'],
      ['2026-08-01 00:00:00', '2026-08-31 23:59:59'],
    ]);
  });

  it('starts weeks on Monday and handles Sundays, year changes and leap months', () => {
    for (const [anchor, weekStart, monthStart, lastMonthStart, lastMonthEnd] of [
      ['2026-09-06', '2026-08-31', '2026-09-01', '2026-08-01', '2026-08-31'],
      ['2026-09-07', '2026-09-07', '2026-09-01', '2026-08-01', '2026-08-31'],
      ['2026-01-01', '2025-12-29', '2026-01-01', '2025-12-01', '2025-12-31'],
      ['2024-03-01', '2024-02-26', '2024-03-01', '2024-02-01', '2024-02-29'],
    ]) {
      const ranges = createHistoryDateRangePresets(dayjs(anchor), translate);
      expect(ranges[5]?.value[0].format('YYYY-MM-DD')).toBe(weekStart);
      expect(ranges[6]?.value[0].format('YYYY-MM-DD')).toBe(monthStart);
      expect(ranges[7]?.value.map((value) => value.format('YYYY-MM-DD'))).toEqual([
        lastMonthStart,
        lastMonthEnd,
      ]);
      expect(ranges.every(({ value }) => !value[1].isAfter(dayjs(anchor).endOf('day')))).toBe(true);
    }
  });

  it('provides future validity ranges from now', () => {
    const presets = createFutureDateRangePresets(now, translate);

    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.next7Days',
      'core.datePicker.next1Month',
      'core.datePicker.next3Months',
      'core.datePicker.next6Months',
      'core.datePicker.next1Year',
    ]);
    expect(presets.map(({ value }) => value[1].format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2026-09-12 10:15:30',
      '2026-10-05 10:15:30',
      '2026-12-05 10:15:30',
      '2027-03-05 10:15:30',
      '2027-09-05 10:15:30',
    ]);
  });

  // 全仓扫描：每个日期选择器要么用共享的历史区间选择器，要么把 :presets 绑到
  // utils/date-picker-presets 里与它类型相符的快捷项（单日期用单日期快捷项，区间用区间快捷项）。
  it('connects every application date picker to the matching shared presets', () => {
    const { compliant, violations } = scanTemplateDatePickers();

    // 扫描确实覆盖到三类选择器。
    expect(compliant).toEqual(
      expect.arrayContaining([
        'components/list-more-filters.vue <HistoryRangePicker>',
        'views/security/login-log/index.vue <HistoryRangePicker>',
        'views/system/user/edit.vue <a-range-picker>',
        'views/system/user/components/lock-dialog.vue <a-date-picker>',
        'views/tenant/list/edit.vue <a-date-picker>',
      ]),
    );
    expect(violations).toEqual([]);
  });

  it('renders date pickers only from templates the preset scan reads', () => {
    const registration = join(appRoot, 'adapter/component/index.ts');
    for (const file of listSourceFiles(appRoot, ['.ts', '.tsx', '.vue'])) {
      if (file === registration) continue;
      const source = readFileSync(file, 'utf8');
      const path = relative(appRoot, file);
      expect(source, path).not.toMatch(
        /component:\s*['"](?:Date|Month|Quarter|Range|Week)Picker['"]|\bh\(\s*(?:\w+\.)?(?:Date|Month|Quarter|Range|Week)Picker\b/,
      );
    }
  });
});
