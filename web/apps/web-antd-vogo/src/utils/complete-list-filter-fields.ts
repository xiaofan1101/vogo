import type { ListFilterField, ListFilterValues } from './list-filters';

import dayjs from 'dayjs';

import { $t } from '#/locales';

import catalog from '../../../../../server/internal/library/listfilter/catalog.json';
import { smsProviderLabel, storageDriverLabel } from './code-labels';

export type ListFilterResource = keyof typeof catalog;
interface FieldDefinition {
  key: string;
  kind: string;
  choices?: string[];
  permissions?: string[];
}

/** 取值的名称和列表里显示的一致：别处已有名称的用已有的，其余在 listFilter.options.<字段>.<取值>。 */
const enumOptionLabels: Partial<Record<string, (value: string) => string>> = {
  blockStrategy: (value) => $t(`task-center.options.block.${value}`),
  driver: storageDriverLabel,
  handlerType: (value) => $t(`task-center.options.handler.${value}`),
  provider: smsProviderLabel,
  routeStrategy: (value) => $t(`task-center.options.route.${value}`),
};

function enumOptionLabel(field: string, value: string) {
  return enumOptionLabels[field]?.(value) ?? $t(`listFilter.options.${field}.${value}`);
}

export function completeListFilterFields(
  resource: ListFilterResource,
  existing: ListFilterField[] = [],
  searchableFields: string[] = [],
): ListFilterField[] {
  const definition = catalog[resource];
  const fields: FieldDefinition[] = [{ key: 'id', kind: 'id' }, ...definition.fields];
  if (!existing.some((field) => field.key === 'createdFrom'))
    fields.push({ key: 'createdAt', kind: 'timestamp' });
  if ('audit' in definition && definition.audit) {
    fields.push(...['createdBy', 'updatedBy'].map((key) => ({ key, kind: 'id' })), {
      key: 'updatedAt',
      kind: 'timestamp',
    });
  }
  for (const actor of ['createdBy', 'updatedBy']) {
    if (fields.some((field) => field.key === actor))
      fields.push({ key: `${actor}Name`, kind: 'text' });
  }
  return [
    ...existing.map((field): ListFilterField =>
      field.key === 'createdFrom' ? { ...field, group: 'audit' } : field,
    ),
    ...fields
      .filter((field) => field.permissions?.every((key) => searchableFields.includes(key)) ?? true)
      .map((field): ListFilterField => {
        const key = `filter.${field.key}`;
        const result: ListFilterField = {
          key,
          label: $t(
            `listFilter.fields.${resource === 'memberPointsLog' && field.key === 'balance' ? 'pointsBalance' : field.key}`,
          ),
          group: [
            'createdAt',
            'createdBy',
            'createdByName',
            'updatedAt',
            'updatedBy',
            'updatedByName',
          ].includes(field.key)
            ? 'audit'
            : 'business',
        };
        if (field.kind === 'timestamp' || field.kind === 'date')
          return {
            ...result,
            key: `${key}.from`,
            toKey: `${key}.to`,
            kind: field.kind === 'date' ? 'calendar-range' : 'date-range',
          };
        if (field.kind === 'integer' || field.kind === 'decimal')
          return {
            ...result,
            key: `${key}.min`,
            toKey: `${key}.max`,
            kind: 'number-range',
            integer: field.kind === 'integer',
          };
        if (field.kind === 'boolean')
          return {
            ...result,
            kind: 'select',
            options: ['true', 'false'].map((value) => ({
              value,
              label: $t(`listFilter.options.boolean.${value}`),
            })),
          };
        if (field.kind === 'enum')
          return {
            ...result,
            kind: 'select',
            options: (field.choices ?? []).map((value) => ({
              value,
              label: enumOptionLabel(field.key, value),
            })),
          };
        return result;
      }),
  ];
}

/** 单元格按文字比较：筛选字段都是标量（见 catalog.json 的 kind），对象和数组没有可比较的文字。 */
function cellText(value: unknown): string {
  if (typeof value === 'string') return value;
  if (typeof value === 'number' || typeof value === 'boolean' || typeof value === 'bigint')
    return String(value);
  return '';
}

/** Tree endpoints already return the complete authorised tree, before pagination. */
export function matchesCompleteListFilters(item: object, values: ListFilterValues): boolean {
  const row = item as Record<string, unknown>;
  return Object.entries(values).every(([key, value]) => {
    if (value === undefined || String(value).trim() === '' || !key.startsWith('filter.'))
      return true;
    const [, field, bound] = key.split('.');
    if (!field) return true;
    let current = row[field];
    if (field.endsWith('ByName') && !current && String(row[field.slice(0, -4)]) === '0')
      current = $t('operations.common.systemUser');
    if (current === undefined || current === null || current === '') return false;
    const text = cellText(current);
    if (bound === 'from' || bound === 'to') {
      const time = dayjs(text).valueOf();
      const limit = dayjs(String(value)).valueOf();
      return bound === 'from' ? time >= limit : time < limit;
    }
    if (bound === 'min' || bound === 'max') {
      try {
        const number = BigInt(text);
        const limit = BigInt(String(value));
        return bound === 'min' ? number >= limit : number <= limit;
      } catch {
        return false;
      }
    }
    if (field === 'id' || field === 'pid' || field.endsWith('By') || typeof current === 'boolean')
      return text === String(value).trim();
    return text.toLocaleLowerCase().includes(String(value).trim().toLocaleLowerCase());
  });
}
