import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import ts from 'typescript';
import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
// 以 At、Time、Until 结尾的时间字段，加上监控趋势的 at 和证书有效期的 notBefore、notAfter。
const TIME_FIELD = /(?:At|Time|Until)$|^(?:at|notAfter|notBefore)$/;
const TRANSLATE_FUNCTIONS = new Set(['$t', 't']);

function listSourceFiles(directory: string, extensions: string[]): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return ['__tests__', 'node_modules'].includes(entry.name)
        ? []
        : listSourceFiles(path, extensions);
    }
    return extensions.some((extension) => entry.name.endsWith(extension)) ? [path] : [];
  });
}

function listVueFiles(directory: string): string[] {
  return listSourceFiles(directory, ['.vue']);
}

const LOCALE_TIME_METHODS = new Set(['toLocaleDateString', 'toLocaleString', 'toLocaleTimeString']);

// new Date(value).toLocaleString() 按浏览器的时区显示，与按界面时区的 formatDateTime 不一致；
// 带格式选项的短格式（如图表的 HH:mm 标签）也一样，改用 @vben/utils 的 formatDate。
function localeTimeCalls(code: string) {
  const ast = ts.createSourceFile('code.ts', code, ts.ScriptTarget.Latest, true);
  const calls: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      LOCALE_TIME_METHODS.has(node.expression.name.text)
    ) {
      let receiver: ts.Expression = node.expression.expression;
      while (ts.isParenthesizedExpression(receiver)) receiver = receiver.expression;
      if (
        ts.isNewExpression(receiver) &&
        ts.isIdentifier(receiver.expression) &&
        receiver.expression.text === 'Date'
      ) {
        calls.push(node.getText(ast));
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(ast);
  return calls;
}

// dayjs() 取的是浏览器时区的现在：按天比较（isBefore(now, 'day')）、取当天零点、生成文件名时
// 会和按界面时区显示的日期差一天。界面上的「现在」用 utils/interface-time.ts 的 interfaceNow。
const BROWSER_NOW_ALLOWED = new Set([
  // 选择器适配层把浏览器的现在换成界面时区的同一时刻。
  'adapter/date-picker-timezone.ts',
  // interfaceNow 自己从 dayjs() 换算到界面时区。
  'utils/interface-time.ts',
]);

function browserNowCalls(code: string) {
  const ast = ts.createSourceFile('code.ts', code, ts.ScriptTarget.Latest, true);
  const calls: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      ts.isCallExpression(node) &&
      ts.isIdentifier(node.expression) &&
      node.expression.text === 'dayjs' &&
      node.arguments.length === 0
    ) {
      calls.push(node.parent.getText(ast));
    }
    ts.forEachChild(node, visit);
  };
  visit(ast);
  return calls;
}

// 单文件组件里的脚本、模板插值和绑定属性的表达式。
function vueExpressions(source: string) {
  const scripts = [...source.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/g)].map(
    ([, code]) => code ?? '',
  );
  const template = source.replaceAll(/<(script|style)\b[^>]*>[\s\S]*?<\/\1>/g, '');
  const interpolations = [...template.matchAll(/\{\{([\s\S]*?)\}\}/g)];
  const bindings = [...template.matchAll(/\s(?::|v-bind:|@|v-on:)[\w.:-]+="([^"]*)"/g)];
  return [...scripts, ...[...interpolations, ...bindings].map(([, code]) => `(${code})`)];
}

// 时间字段的读取：record.createdAt、record['createdAt'] 或直接引用的 createdAt。
function timeFieldName(node: ts.Node) {
  if (ts.isPropertyAccessExpression(node)) return node.name.text;
  if (ts.isElementAccessExpression(node) && ts.isStringLiteralLike(node.argumentExpression)) {
    return node.argumentExpression.text;
  }
  if (!ts.isIdentifier(node)) return undefined;
  const parent = node.parent;
  const isMemberName =
    (ts.isPropertyAccessExpression(parent) && parent.name === node) ||
    (ts.isPropertyAssignment(parent) && parent.name === node);
  return isMemberName ? undefined : node.text;
}

// $t('key', { time: detail.createdAt }) 只把值原样拼进文案，不算格式化。
function isTranslationParameter(property: ts.PropertyAssignment) {
  const call = property.parent.parent;
  return (
    ts.isCallExpression(call) &&
    ts.isIdentifier(call.expression) &&
    TRANSLATE_FUNCTIONS.has(call.expression.text)
  );
}

// 这个值会不会原样成为插值的输出：经过 ||、??、+、模板字符串或三元的分支时会，
// 作为函数参数（格式化）、条件判断、比较或 && 的左边时不会。
function reachesOutput(node: ts.Node): boolean {
  const parent = node.parent;
  if (ts.isExpressionStatement(parent)) return true;
  if (ts.isParenthesizedExpression(parent) || ts.isNonNullExpression(parent)) {
    return reachesOutput(parent);
  }
  if (ts.isConditionalExpression(parent)) {
    return parent.condition !== node && reachesOutput(parent);
  }
  if (ts.isTemplateSpan(parent)) return reachesOutput(parent.parent);
  if (ts.isPropertyAssignment(parent)) {
    return parent.initializer === node && isTranslationParameter(parent);
  }
  if (!ts.isBinaryExpression(parent)) return false;
  switch (parent.operatorToken.kind) {
    case ts.SyntaxKind.AmpersandAmpersandToken: {
      return parent.right === node && reachesOutput(parent);
    }
    case ts.SyntaxKind.BarBarToken:
    case ts.SyntaxKind.PlusToken:
    case ts.SyntaxKind.QuestionQuestionToken: {
      return reachesOutput(parent);
    }
    default: {
      return false;
    }
  }
}

function rawTimeFields(expression: string) {
  const ast = ts.createSourceFile('text.ts', `(${expression})`, ts.ScriptTarget.Latest, true);
  const fields: string[] = [];
  const visit = (node: ts.Node) => {
    const field = timeFieldName(node);
    if (field && TIME_FIELD.test(field) && reachesOutput(node)) fields.push(node.getText(ast));
    ts.forEachChild(node, visit);
  };
  visit(ast);
  return fields;
}

// 列表的时间列见 list-display-consistency.test.ts；这里查详情页、抽屉、卡片等模板文字。
// 按变量取字段的 detail[key] 查不出来，挂载页面验证见 system/oper-log/__tests__
// 和 system/export-task/__tests__（抽屉按字段名循环显示）。
describe('template time display', () => {
  it('formats every time field shown in template text instead of showing the raw value', () => {
    const rawFields: string[] = [];
    let templateCount = 0;

    for (const absolutePath of listVueFiles(appRoot)) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      const template = readFileSync(absolutePath, 'utf8').replaceAll(
        /<(script|style)\b[^>]*>[\s\S]*?<\/\1>/g,
        '',
      );
      const interpolations = [...template.matchAll(/\{\{([\s\S]*?)\}\}/g)];
      if (interpolations.length === 0) continue;
      templateCount += 1;
      for (const [, expression] of interpolations) {
        for (const field of rawTimeFields(expression ?? '')) {
          rawFields.push(`${relativePath}: ${field}`);
        }
      }
    }

    expect(templateCount).toBeGreaterThan(0);
    expect(rawFields).toEqual([]);
  });

  it('formats dates with formatDateTime instead of the browser locale format', () => {
    const localeCalls: string[] = [];

    for (const absolutePath of listSourceFiles(appRoot, ['.ts', '.vue'])) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      const source = readFileSync(absolutePath, 'utf8');
      const codes = absolutePath.endsWith('.vue') ? vueExpressions(source) : [source];
      for (const code of codes) {
        for (const call of localeTimeCalls(code)) localeCalls.push(`${relativePath}: ${call}`);
      }
    }

    expect(localeCalls).toEqual([]);
  });

  it('takes now in the interface timezone instead of the browser timezone', () => {
    const calls: string[] = [];

    for (const absolutePath of listSourceFiles(appRoot, ['.ts', '.vue'])) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      if (BROWSER_NOW_ALLOWED.has(relativePath)) continue;
      const source = readFileSync(absolutePath, 'utf8');
      const codes = absolutePath.endsWith('.vue') ? vueExpressions(source) : [source];
      for (const code of codes) {
        for (const call of browserNowCalls(code)) calls.push(`${relativePath}: ${call}`);
      }
    }

    expect(calls).toEqual([]);
  });
});
