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
    return entry.isDirectory() ? listVueFiles(path) : entry.name.endsWith('.vue') ? [path] : [];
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
  for (const [start, end] of ranges.reverse()) result = result.slice(0, start) + result.slice(end);
  return source.replace(script, result);
}

describe('list display consistency', () => {
  it('uses status instead of enabled status in system lists', () => {
    for (const path of ['views/system/user/index.vue', 'views/system/role/index.vue']) {
      const source = readSource(path);
      expect(source, path).toContain("$t('system.texts.status')");
      expect(source, path).not.toContain('system.texts.enabledStatus');
    }

    for (const path of ['locales/langs/en-US/system.json', 'locales/langs/zh-CN/system.json']) {
      expect(readSource(path), path).not.toContain('"enabledStatus"');
    }
  });

  it('shows sort for every sortable business table', () => {
    const expectedSortColumnCount: Record<string, number> = {
      'views/cms/article/index.vue': 1,
      'views/cms/block/index.vue': 1,
      'views/cms/category/index.vue': 1,
      'views/cms/docs/index.vue': 2,
      'views/cms/page/index.vue': 1,
      'views/config-center/config/index.vue': 1,
      'views/member/group/index.vue': 1,
      'views/member/level/index.vue': 1,
      'views/member/menu/index.vue': 1,
      'views/member/notice/index.vue': 1,
      'views/monitor/alert-rule/index.vue': 1,
      'views/system/app-config/components/app-config-table.vue': 1,
      'views/system/cron/index.vue': 1,
      'views/system/dept/members.vue': 1,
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

  it('keeps tenant list sort in its frontend contract', () => {
    const source = readSource('api/tenant/tenant.ts');
    const itemContract =
      source.match(/export interface Item(?: extends \w+)? \{[\s\S]*?\n  \}/)?.[0] ?? '';
    expect(itemContract).toContain('sort: number;');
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
    expect(source).toContain('selectedMember.registerAt');
    expect(source).toContain('selectedMember.registerIp');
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
      'views/cms/block/index.vue': ['columns'],
      'views/cms/category/index.vue': ['columns'],
      'views/cms/docs/index.vue': ['categoryColumns', 'documentColumns'],
      'views/cms/page/index.vue': ['columns'],
      'views/config-center/access/index.vue': ['keyColumns'],
      'views/config-center/config/index.vue': ['appColumns', 'itemColumns'],
      'views/member/group/index.vue': ['columns'],
      'views/member/level/index.vue': ['columns'],
      'views/member/list/index.vue': ['columns'],
      'views/member/menu/index.vue': ['columns'],
      'views/member/notice/index.vue': ['columns'],
      'views/monitor/alert-rule/index.vue': ['columns'],
      'views/notification-center/sms-template.vue': ['columns'],
      'views/notification-center/sms-variable.vue': ['columns'],
      'views/system/app-config/components/app-config-table.vue': ['columns'],
      'views/system/cron/index.vue': ['columns'],
      'views/system/dept/members.vue': ['columns'],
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
    const internalAuditFields = ['createdBy', 'deletedAt', 'deletedBy', 'updatedBy'];
    const viewsRoot = join(appRoot, 'views');

    for (const absolutePath of listVueFiles(viewsRoot)) {
      const relativePath = absolutePath.slice(appRoot.length + 1);
      const source = readFileSync(absolutePath, 'utf8');
      for (const definition of extractColumnDefinitions(source)) {
        const keys = extractColumnKeys(definition.body);
        expect(
          keys.filter((key) => internalAuditFields.includes(key)),
          `${relativePath}:${definition.name}`,
        ).toEqual([]);
      }
    }
  });

  it('uses business event labels for operational timestamps', () => {
    const expectedLabels: Record<string, string> = {
      'views/member/balance-log/index.vue': 'operations.member.changedAt',
      'views/member/checkin/index.vue': 'operations.member.checkinAt',
      'views/member/notice/index.vue': 'operations.member.sentAt',
      'views/member/points-log/index.vue': 'operations.member.changedAt',
      'views/notification-center/sms-log.vue': 'operations.sms.requestedAt',
      'views/system/export-task/index.vue': 'operations.export.submittedAt',
      'views/tenant/backup/index.vue': 'tenant.backup.submittedAt',
    };

    for (const [path, translationKey] of Object.entries(expectedLabels)) {
      expect(readSource(path), path).toContain(`$t('${translationKey}')`);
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
});
