import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

import ts from 'typescript';
import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const FORM_VALIDATION_METHODS = new Set(['validate', 'validateFields']);

function listSourceFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return ['__tests__', 'node_modules'].includes(entry.name) ? [] : listSourceFiles(path);
    }
    return /\.(?:ts|vue)$/.test(entry.name) && !entry.name.endsWith('.d.ts') ? [path] : [];
  });
}

function scriptsOf(path: string, source: string) {
  if (!path.endsWith('.vue')) return [{ offset: 0, text: source }];
  return [...source.matchAll(/(<script\b[^>]*>)([\s\S]*?)<\/script>/g)].map((match) => ({
    offset: match.index + match[1]!.length,
    text: match[2]!,
  }));
}

function outerExpression(node: ts.Node) {
  let current = node;
  while (ts.isParenthesizedExpression(current.parent) || ts.isNonNullExpression(current.parent)) {
    current = current.parent;
  }
  return current;
}

function isFunctionBoundary(node: ts.Node) {
  return ts.isFunctionLike(node) || ts.isClassStaticBlockDeclaration(node);
}

// 调用结果直接接 .catch(...)，失败已在调用处处理。
function hasCatchChain(call: ts.CallExpression) {
  const parent = outerExpression(call).parent;
  return (
    ts.isPropertyAccessExpression(parent) &&
    parent.name.text === 'catch' &&
    ts.isCallExpression(parent.parent)
  );
}

// await 写在同一函数内某个带 catch 的 try 块里。
function isInsideTryCatch(node: ts.Node) {
  let child = node;
  let current = node.parent;
  while (current && !isFunctionBoundary(current)) {
    if (ts.isTryStatement(current) && current.catchClause && current.tryBlock === child) {
      return true;
    }
    child = current;
    current = current.parent;
  }
  return false;
}

interface ValidationCall {
  handled: boolean;
  location: string;
}

// 表单校验调用：x.validate() / x.validateFields() 的结果被 await、接 .then/.catch 或用 void 丢弃。
function validationCalls(path: string): ValidationCall[] {
  const source = readFileSync(path, 'utf8');
  const file = relative(appRoot, path);
  const calls: ValidationCall[] = [];
  for (const script of scriptsOf(path, source)) {
    const ast = ts.createSourceFile(path, script.text, ts.ScriptTarget.Latest, true);
    const visit = (node: ts.Node) => {
      if (
        ts.isCallExpression(node) &&
        ts.isPropertyAccessExpression(node.expression) &&
        FORM_VALIDATION_METHODS.has(node.expression.name.text)
      ) {
        const usage = outerExpression(node).parent;
        const awaited = ts.isAwaitExpression(usage);
        const chained =
          ts.isPropertyAccessExpression(usage) && ['catch', 'then'].includes(usage.name.text);
        if (awaited || chained || ts.isVoidExpression(usage)) {
          const line = source.slice(0, script.offset + node.getStart(ast)).split('\n').length;
          calls.push({
            handled: hasCatchChain(node) || (awaited && isInsideTryCatch(usage)),
            location: `${file}:${line}`,
          });
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(ast);
  }
  return calls;
}

// 表单校验不通过时 validate()/validateFields() 以校验错误结束：错误已显示在字段下方，
// 保存处理函数要接住它并停止保存，否则会留下未处理的 Promise 错误。
// 挂载页面的行为测试见 system/user、tenant/list 等页面旁的 __tests__。
describe('form validation failure handling', () => {
  it('handles a failed form validation wherever it is awaited', () => {
    const calls = listSourceFiles(appRoot).flatMap((path) => validationCalls(path));

    expect(calls.length).toBeGreaterThan(0);
    expect(calls.filter((call) => !call.handled).map((call) => call.location)).toEqual([]);
  });
});
