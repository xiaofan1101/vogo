import { describe, expect, it, vi } from 'vitest';

import catalog from '../../../../server/internal/library/listfilter/catalog.json';
import enFilters from '../../locales/langs/en-US/listFilter.json';
import enTasks from '../../locales/langs/en-US/task-center.json';
import zhFilters from '../../locales/langs/zh-CN/listFilter.json';
import zhTasks from '../../locales/langs/zh-CN/task-center.json';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

import {
  completeListFilterFields,
  matchesCompleteListFilters,
} from '../complete-list-filter-fields';
import {
  buildListFilterParams,
  filterListTree,
  getFilterCalendarRange,
  setFilterCalendarRange,
} from '../list-filters';

describe('complete list filters', () => {
  it('translates every catalog field and enum choice in both supported languages', () => {
    const permissions = [
      'validFrom',
      'validUntil',
      'phone',
      'email',
      'realName',
      'birthday',
      'balance',
      'points',
      'remark',
    ];
    for (const resource of Object.keys(catalog) as (keyof typeof catalog)[]) {
      const fields = completeListFilterFields(resource, [], permissions);
      expect(new Set(fields.map((field) => field.key)).size).toBe(fields.length);
      for (const translations of [
        { listFilter: zhFilters, 'task-center': zhTasks },
        { listFilter: enFilters, 'task-center': enTasks },
      ]) {
        for (const key of fields.flatMap((field) => [
          field.label,
          ...(field.options ?? []).map((option) => option.label),
        ])) {
          let value: unknown = translations;
          for (const part of key.split('.'))
            value = (value as Record<string, unknown> | undefined)?.[part];
          expect(typeof value, `${resource}: ${key}`).toBe('string');
        }
      }
    }
  });
  it('includes every missing user business field and audit condition', () => {
    const keys = completeListFilterFields('user', [], ['validFrom', 'validUntil']).map(
      (field) => field.key,
    );
    expect(keys).toEqual(
      expect.arrayContaining([
        'filter.id',
        'filter.gender',
        'filter.postId',
        'filter.deptScopeId',
        'filter.validFrom.from',
        'filter.validUntil.from',
        'filter.validityState',
        'filter.lockedUntil.from',
        'filter.sort.min',
        'filter.remark',
        'filter.createdByName',
        'filter.updatedByName',
        'filter.updatedAt.from',
      ]),
    );
    expect(new Set(keys).size).toBe(keys.length);
  });

  it('hides protected fields and dependent validity states until authorised', () => {
    expect(completeListFilterFields('user').map((field) => field.key)).not.toContain(
      'filter.validityState',
    );
    const keys = completeListFilterFields('member', [], ['phone']).map((field) => field.key);
    expect(keys).toContain('filter.phone');
    expect(keys).not.toContain('filter.balance.min');
    expect(keys).not.toContain('filter.email');
  });

  it('serializes separate filters without losing long IDs, zero, false or exclusive times', () => {
    expect(
      buildListFilterParams({
        username: ' admin ',
        'filter.id': '9007199254740993',
        'filter.sort.min': '0',
        'filter.sort.max': undefined,
        'filter.isBuiltin': false,
        'filter.remark': ' ',
        'filter.updatedAt.from': '2026-09-07T02:15:32Z',
        'filter.updatedAt.to': '2026-09-07T02:15:33Z',
      }),
    ).toEqual({
      username: 'admin',
      filters: JSON.stringify({
        id: '9007199254740993',
        sort: { min: '0' },
        isBuiltin: false,
        updatedAt: { from: '2026-09-07T02:15:32Z', to: '2026-09-07T02:15:33Z' },
      }),
    });
  });

  it('keeps birthday ranges as business dates across month and leap-day boundaries', () => {
    const values = {};
    setFilterCalendarRange(values, 'filter.birthday.from', 'filter.birthday.to', [
      '2024-02-28',
      '2024-02-29',
    ]);
    expect(JSON.parse(buildListFilterParams(values).filters as string)).toEqual({
      birthday: { from: '2024-02-28', to: '2024-03-01' },
    });
    expect(getFilterCalendarRange(values, 'filter.birthday.from', 'filter.birthday.to')).toEqual([
      '2024-02-28',
      '2024-02-29',
    ]);
  });

  it('filters the complete tree by combined conditions and retains ancestors', () => {
    interface Node {
      id: string;
      name: string;
      sort: number;
      hideInMenu?: boolean;
      children?: Node[];
    }
    const tree: Node[] = [
      {
        id: '1',
        name: 'parent',
        sort: 0,
        children: [{ id: '9007199254740993', name: 'child', sort: 8, hideInMenu: false }],
      },
    ];
    const filtered = filterListTree(tree, (item) =>
      matchesCompleteListFilters(item, {
        'filter.id': '9007199254740993',
        'filter.sort.min': '8',
        'filter.sort.max': '8',
        'filter.hideInMenu': 'false',
      }),
    );
    expect(filtered[0]?.children?.[0]?.name).toBe('child');
    expect(matchesCompleteListFilters(tree[0]!, { 'filter.sort.max': '-1' })).toBe(false);
  });
});
