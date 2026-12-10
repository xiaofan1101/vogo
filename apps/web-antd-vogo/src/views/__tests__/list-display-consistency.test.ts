import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import ts from 'typescript';
import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');

function readSource(relativePath: string) {
  return readFileSync(join(appRoot, relativePath), 'utf8');
}

function listVueFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) return listVueFiles(path);
    return entry.name.endsWith('.vue') ? [path] : [];
  });
}

function extractColumnDefinitions(source: string) {
  const definitions: Array<{ body: string; name: string }> = [];
  const computedPattern = /const\s+(\w*[Cc]olumns)\s*=\s*computed\(\(\)\s*=>\s*\[([\s\S]*?)\]\);/g;
  const inlinePattern = /:columns="\[([\s\S]*?)\]"/g;

  for (const match of source.matchAll(computedPattern)) {
    definitions.push({ body: match[2] ?? '', name: match[1] ?? 'columns' });
  }
  for (const [index, match] of [...source.matchAll(inlinePattern)].entries()) {
    definitions.push({ body: match[1] ?? '', name: `inlineColumns#${index + 1}` });
  }

  return definitions;
}

function extractColumnKeys(body: string) {
  const keys: string[] = [];
  for (const match of body.matchAll(
    /\b(?:dataIndex|key):\s*['"]([^'"]+)['"]|\.\.\.createAuditColumns\(\)/g,
  )) {
    if (match[1]) {
      keys.push(match[1]);
    } else {
      keys.push('createdByName', 'createdAt', 'updatedByName', 'updatedAt');
    }
  }
  return keys;
}

function withoutFilterDefinitions(source: string) {
  const script = source.match(/<script[^>]*>([\s\S]*?)<\/script>/)?.[1] ?? '';
  const ast = ts.createSourceFile('page.ts', script, ts.ScriptTarget.Latest, true);
  const ranges: Array<[number, number]> = [];
  for (const statement of ast.statements) {
    if (!ts.isVariableStatement(statement)) continue;
    if (
      statement.declarationList.declarations.some((declaration) => {
        const init = declaration.initializer;
        return (
          init &&
          ts.isCallExpression(init) &&
          init.typeArguments?.some((type) => type.getText(ast) === 'ListFilterField[]')
        );
      })
    )
      ranges.push([statement.getFullStart(), statement.end]);
  }
  let result = script;
  for (const [start, end] of ranges.toReversed())
    result = result.slice(0, start) + result.slice(end);
  return source.replace(script, result);
}

// 以 At、Time、Until 结尾的时间字段，加上监控趋势的 at 和证书有效期的 notBefore、notAfter。
const TIME_FIELD = /(?:At|Time|Until)$|^(?:at|notAfter|notBefore)$/;

function listSourceFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return ['__tests__', 'node_modules'].includes(entry.name) ? [] : listSourceFiles(path);
    }
    return /\.(?:ts|vue)$/.test(entry.name) && !entry.name.endsWith('.d.ts') ? [path] : [];
  });
}

function stringProperty(node: ts.ObjectLiteralExpression, name: string) {
  for (const property of node.properties) {
    if (
      ts.isPropertyAssignment(property) &&
      property.name.getText() === name &&
      ts.isStringLiteralLike(property.initializer)
    ) {
      return property.initializer.text;
    }
  }
  return undefined;
}

interface TimeColumn {
  customRender: boolean;
  field: string;
  names: string[];
}

// ['name', 'createdAt'].map((key) => ({ dataIndex: key, title: t(key) })) 这样按字段名生成的列。
function mappedFieldNames(node: ts.ObjectLiteralExpression) {
  const property = node.properties.find(
    (item): item is ts.PropertyAssignment =>
      ts.isPropertyAssignment(item) && ['dataIndex', 'key'].includes(item.name.getText()),
  );
  let current: ts.Node | undefined = node.parent;
  while (current && !ts.isArrowFunction(current)) current = current.parent;
  const map = current?.parent;
  if (
    !property ||
    !ts.isIdentifier(property.initializer) ||
    !map ||
    !ts.isCallExpression(map) ||
    !ts.isPropertyAccessExpression(map.expression) ||
    map.expression.name.text !== 'map'
  ) {
    return [];
  }
  const names: string[] = [];
  const collect = (item: ts.Node) => {
    if (ts.isStringLiteralLike(item)) names.push(item.text);
    else ts.forEachChild(item, collect);
  };
  collect(map.expression.expression);
  return names;
}

// 表格时间列：带 title、dataIndex 或 key 以 At/Time 结尾的列定义（脚本里和模板 :columns 里的）。
function timeColumns(path: string, source: string): TimeColumn[] {
  const expressions = path.endsWith('.vue')
    ? [
        ...[...source.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/g)].map((match) => match[1]!),
        ...[...source.matchAll(/:columns="([^"]*)"/g)].map((match) => `(${match[1]})`),
      ]
    : [source];
  const columns: TimeColumn[] = [];
  for (const expression of expressions) {
    const ast = ts.createSourceFile('columns.ts', expression, ts.ScriptTarget.Latest, true);
    const visit = (node: ts.Node) => {
      if (
        ts.isObjectLiteralExpression(node) &&
        node.properties.some((property) => property.name?.getText() === 'title')
      ) {
        const customRender = node.getText().includes('customRender');
        const names = [stringProperty(node, 'dataIndex'), stringProperty(node, 'key')].filter(
          (name): name is string => Boolean(name),
        );
        const fields = names.length > 0 ? names.slice(0, 1) : mappedFieldNames(node);
        for (const field of fields.filter((name) => TIME_FIELD.test(name))) {
          columns.push({ customRender, field, names: names.length > 0 ? names : [field] });
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(ast);
  }
  return columns;
}

const COLUMN_PROPERTY = /\b\w*[Cc]olumn\.(?:dataIndex|key)\b/;

// 模板里的 <template v-if/v-else-if/v-else> 分支：condition 为空表示 v-else。
function templateBranches(source: string) {
  const template = source.replaceAll(/<(script|style)\b[^>]*>[\s\S]*?<\/\1>/g, '');
  const branches: Array<{ condition: string; content: string }> = [];
  for (const match of template.matchAll(
    /<template\s+v-(?:else-if="([^"]*)"|if="([^"]*)"|else)\s*>/g,
  )) {
    const start = match.index + match[0].length;
    const tags = /<template\b|<\/template>/g;
    tags.lastIndex = start;
    let depth = 1;
    let end = template.length;
    for (let tag = tags.exec(template); tag; tag = tags.exec(template)) {
      depth += tag[0] === '</template>' ? -1 : 1;
      if (depth === 0) {
        end = tag.index;
        break;
      }
    }
    branches.push({ condition: match[1] ?? match[2] ?? '', content: template.slice(start, end) });
  }
  return branches;
}

// bodyCell 里这一列的单元格分支：<template v-if="column.dataIndex === 'x'">…</template>；
// 条件里还带 && 的分支只覆盖部分行。
function columnBranches(source: string, names: string[]) {
  return templateBranches(source)
    .filter(
      ({ condition }) =>
        COLUMN_PROPERTY.test(condition) && names.some((name) => condition.includes(`'${name}'`)),
    )
    .map(({ condition, content }) => ({ content, partial: condition.includes('&&') }));
}

// 没有单独分支的列落到 <template v-else> 里时，按列名原样取值显示，不经过 customRender。
function catchAllBranches(source: string) {
  return templateBranches(source)
    .filter(({ condition }) => !condition)
    .map(({ content }) => content);
}

// 读取这个字段：row.createdAt，或按列名取值 row[column.dataIndex]。
function readsRecordField(node: ts.Node, field: string) {
  if (ts.isPropertyAccessExpression(node)) {
    return ts.isIdentifier(node.expression) && node.name.text === field;
  }
  return (
    ts.isElementAccessExpression(node) && COLUMN_PROPERTY.test(node.argumentExpression.getText())
  );
}

// 字段作为函数参数（格式化）或只用作条件判断时，不算原样显示。
function isFormattedOrTested(node: ts.Node) {
  let child = node;
  for (let parent = node.parent; parent && !ts.isSourceFile(parent); parent = parent.parent) {
    if (ts.isCallExpression(parent) && parent.arguments.some((argument) => argument === child)) {
      return true;
    }
    if (ts.isConditionalExpression(parent) && parent.condition === child) return true;
    child = parent;
  }
  return false;
}

function showsRawValue(branch: string, field: string) {
  return [...branch.matchAll(/\{\{([\s\S]*?)\}\}/g)].some(([, expression]) => {
    const ast = ts.createSourceFile('cell.ts', `(${expression})`, ts.ScriptTarget.Latest, true);
    let raw = false;
    const visit = (node: ts.Node) => {
      if (readsRecordField(node, field) && !isFormattedOrTested(node)) raw = true;
      ts.forEachChild(node, visit);
    };
    visit(ast);
    return raw;
  });
}

// 用户、角色列表的状态列标题，租户列表的排序列，以及流水、日志和任务列表的记录时间标题，
// 挂载页面验证：见各页面旁的 __tests__ 和 views/__tests__/operational-timestamp-labels.test.ts。
describe('list display consistency', () => {
  it('shows sort for every sortable business table', () => {
    const expectedSortColumnCount: Record<string, number> = {
      'views/cms/article/index.vue': 1,
      'views/cms/docs/index.vue': 2,
      'views/config-center/config/index.vue': 1,
      'views/member/group/index.vue': 1,
      'views/member/level/index.vue': 1,
      'views/member/menu/index.vue': 1,
      'views/member/notice/index.vue': 1,
      'views/monitor/alert-rule/index.vue': 1,
      'views/system/cron/index.vue': 1,
      'views/system/dict/data.vue': 1,
      'views/system/dict/index.vue': 1,
      'views/system/menu/index.vue': 1,
      'views/notification-center/publish.vue': 1,
      'views/system/post/index.vue': 1,
      'views/system/role/index.vue': 1,
      'views/system/user/index.vue': 1,
      'views/tenant/list/index.vue': 1,
      'views/tenant/package/index.vue': 1,
    };

    for (const [path, expectedCount] of Object.entries(expectedSortColumnCount)) {
      const matches = readSource(path).match(/dataIndex:\s*['"]sort['"]/g) ?? [];
      expect(matches.length, path).toBe(expectedCount);
    }
  });

  it('groups member identity and contact fields in the member list', () => {
    const source = readSource('views/member/list/index.vue');
    const columns = extractColumnDefinitions(source).find(
      (definition) => definition.name === 'columns',
    );
    const keys = extractColumnKeys(columns?.body ?? '');

    expect(keys).toContain('memberInfo');
    expect(keys).toContain('contactInfo');
    for (const redundantColumn of [
      'email',
      'nickname',
      'phone',
      'realName',
      'registerAt',
      'registerIp',
      'userId',
      'username',
    ]) {
      expect(keys).not.toContain(redundantColumn);
    }
    const editor = readSource('views/member/list/components/member-editor.vue');
    expect(editor).toContain('selectedMember.registerAt');
    expect(editor).toContain('selectedMember.registerIp');
  });

  it('groups member IDs and accounts in member activity lists', () => {
    const targets = [
      ['views/member/balance-log/index.vue', 'columns'],
      ['views/member/checkin/index.vue', 'columns'],
      ['views/member/notice/index.vue', 'recipientColumns'],
    ] as const;

    for (const [path, columnName] of targets) {
      const columns = extractColumnDefinitions(readSource(path)).find(
        (definition) => definition.name === columnName,
      );
      const keys = extractColumnKeys(columns?.body ?? '');
      expect(keys, `${path}:${columnName}`).toContain('memberInfo');
      expect(keys, `${path}:${columnName}`).not.toContain('memberId');
      expect(keys, `${path}:${columnName}`).not.toContain('username');
    }
  });

  it('shows tenant and backup file identities instead of internal storage fields', () => {
    const source = readSource('views/tenant/backup/index.vue');
    const columns = extractColumnDefinitions(source).find(
      (definition) => definition.name === 'columns',
    );
    const keys = extractColumnKeys(columns?.body ?? '');

    expect(keys).toContain('tenantInfo');
    expect(keys).toContain('fileName');
    expect(keys).not.toContain('tenantId');
    expect(keys).not.toContain('path');
  });

  it('shows creator and last modifier with both timestamps in mutable management lists', () => {
    const auditedColumns: Record<string, string[]> = {
      'views/agent-manager/configuration/index.vue': ['configurationColumns', 'authorityColumns'],
      'views/agent-manager/environments/index.vue': ['columns'],
      'views/agent-manager/nodes/index.vue': ['columns'],
      'views/cms/article/index.vue': ['columns'],
      'views/cms/docs/index.vue': ['categoryColumns', 'documentColumns'],
      'views/config-center/config/index.vue': ['appColumns', 'itemColumns'],
      'views/member/group/index.vue': ['columns'],
      'views/member/level/index.vue': ['columns'],
      'views/member/list/index.vue': ['columns'],
      'views/member/menu/index.vue': ['columns'],
      'views/member/notice/index.vue': ['columns'],
      'views/monitor/alert-rule/index.vue': ['columns'],
      'views/notification-center/sms-template.vue': ['columns'],
      'views/system/cron/index.vue': ['columns'],
      'views/system/dict/data.vue': ['columns'],
      'views/system/dict/index.vue': ['columns'],
      'views/system/menu/index.vue': ['columns'],
      'views/notification-center/publish.vue': ['columns'],
      'views/system/post/index.vue': ['columns'],
      'views/system/role/index.vue': ['columns'],
      'views/system/user/index.vue': ['columns'],
      'views/task-center/alerts/rules-panel.vue': ['inlineColumns#1'],
      'views/task-center/configuration/index.vue': ['columns'],
      'views/task-center/jobs/index.vue': ['columns'],
      'views/tenant/list/index.vue': ['columns'],
      'views/tenant/package/index.vue': ['columns'],
    };
    const expected = ['createdByName', 'createdAt', 'updatedByName', 'updatedAt'];

    for (const [path, columnNames] of Object.entries(auditedColumns)) {
      const definitions = extractColumnDefinitions(readSource(path));
      for (const columnName of columnNames) {
        const definition = definitions.find((item) => item.name === columnName);
        expect(definition, `${path}:${columnName}`).toBeDefined();
        expect(extractColumnKeys(definition?.body ?? ''), `${path}:${columnName}`).toEqual(
          expect.arrayContaining(expected),
        );
      }
    }
  });

  it('keeps raw actor IDs and soft-delete metadata out of ordinary list columns', () => {
    const internalAuditFields = new Set(['createdBy', 'deletedAt', 'deletedBy', 'updatedBy']);
    const viewsRoot = join(appRoot, 'views');

    for (const absolutePath of listVueFiles(viewsRoot)) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      const source = readFileSync(absolutePath, 'utf8');
      for (const definition of extractColumnDefinitions(source)) {
        const keys = extractColumnKeys(definition.body);
        expect(
          keys.filter((key) => internalAuditFields.has(key)),
          `${relativePath}:${definition.name}`,
        ).toEqual([]);
      }
    }
  });

  it('keeps status, sort and audit fields as the final columns in that order', () => {
    const canonicalOrder = [
      'status',
      'sort',
      'createdByName',
      'createdAt',
      'updatedByName',
      'updatedAt',
    ];
    const viewsRoot = join(appRoot, 'views');

    for (const absolutePath of listVueFiles(viewsRoot)) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      const source = readFileSync(absolutePath, 'utf8');
      const definitions = extractColumnDefinitions(source);
      const parsedTargetCount = definitions
        .flatMap((definition) => extractColumnKeys(definition.body))
        .filter((key) => canonicalOrder.includes(key)).length;
      const sourceTargetCount =
        [
          ...withoutFilterDefinitions(source).matchAll(
            /\b(?:dataIndex|key):\s*['"](status|sort|createdByName|createdAt|updatedByName|updatedAt)['"]/g,
          ),
        ].length +
        (source.match(/\.\.\.createAuditColumns\(\)/g)?.length ?? 0) * 4;
      expect(parsedTargetCount, `${relativePath}:column coverage`).toBe(sourceTargetCount);

      for (const definition of definitions) {
        const keys = extractColumnKeys(definition.body);
        if (keys.at(-1) === 'action') keys.pop();

        const presentTargets = canonicalOrder.filter((key) => keys.includes(key));
        if (presentTargets.length === 0) continue;

        const actualTargets = keys.filter((key) => canonicalOrder.includes(key));
        const context = `${relativePath}:${definition.name}`;
        expect(actualTargets, context).toEqual(presentTargets);
        expect(keys.slice(-presentTargets.length), context).toEqual(presentTargets);
      }
    }
  });

  // 后端返回的时间有 UTC 的 RFC 3339 字符串，原样显示会出现 2026-12-09T03:30:47Z。
  // 挂载页面验证见 member/group/__tests__/member-group-list.test.ts。
  it('formats every time column instead of showing the raw value', () => {
    const rawColumns: string[] = [];
    let columnCount = 0;

    for (const absolutePath of listSourceFiles(appRoot)) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      const source = readFileSync(absolutePath, 'utf8');
      for (const column of timeColumns(absolutePath, source)) {
        columnCount += 1;
        const isVue = absolutePath.endsWith('.vue');
        const branches = isVue ? columnBranches(source, column.names) : [];
        const ownBranch = branches.some((branch) => !branch.partial);
        const rawFallback =
          !ownBranch &&
          isVue &&
          catchAllBranches(source).some((content) => showsRawValue(content, column.field));
        const formatted =
          (column.customRender || ownBranch) &&
          !rawFallback &&
          !branches.some((branch) => showsRawValue(branch.content, column.field));
        if (!formatted) rawColumns.push(`${relativePath}:${column.field}`);
      }
    }

    expect(columnCount).toBeGreaterThan(0);
    expect(rawColumns).toEqual([]);
  });
});
