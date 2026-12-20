import type { GenApi } from '#/api/dev/gen';

import { $t } from '#/locales';

import { controls, storage } from './controls';

export function propertyLabels(): Record<string, string> {
  return {
    placeholder: $t('dev.texts.placeholder'),
    disabled: $t('dev.texts.disabled'),
    fixed: $t('dev.texts.fixedColumn'),
    min: $t('dev.texts.minimumValue'),
    max: $t('dev.texts.maximumValue'),
    precision: $t('dev.texts.decimalPlaces'),
    rows: $t('dev.texts.rows'),
    count: $t('dev.texts.starCount'),
    accept: $t('dev.texts.fileType'),
    limit: $t('dev.texts.uploadLimit'),
    'checked-value': $t('dev.texts.onValue'),
    'unchecked-value': $t('dev.texts.offValue'),
  };
}

export function propertyLimits(key: string, kind: string, name?: string) {
  if (key === 'limit') return { min: 1, max: 20 };
  if (key === 'count' || key === 'rows') return { min: 1, max: 100 };
  if (kind === 'bigint') return { min: '-9223372036854775808', max: '9223372036854775807' };
  if (kind === 'numeric') return {};
  if (kind === 'smallint') return { min: name === 'sort' ? 0 : -32_768, max: 32_767 };
  return { min: name === 'sort' ? 0 : -2_147_483_648, max: 2_147_483_647 };
}

// 与生成器的属性契约一致。把十进制数按列的小数位补齐，比较上下限时不经过浮点数。
function bound(value: unknown, column: GenApi.MasterColumn) {
  const { kind, size, scale } = storage(column);
  if (kind === 'numeric' || kind === 'bigint') {
    if (
      typeof value !== 'string' ||
      value.length > 1002 ||
      !/^-?(?:0|[1-9]\d*)(?:\.\d+)?$/.test(value)
    )
      return undefined;
    if (kind === 'numeric') {
      const [whole = '', fraction = ''] = value.split('.');
      if (whole.replace(/^-?0*/, '').length > size - scale || fraction.length > scale)
        return undefined;
      return BigInt(whole + fraction.padEnd(scale, '0'));
    }
    if (value.includes('.')) return undefined;
  } else if (typeof value !== 'number' || !Number.isSafeInteger(value)) return undefined;
  const { min, max } = propertyLimits('min', kind, column.name);
  const n = BigInt(String(value));
  if (min !== undefined && max !== undefined && n >= BigInt(min) && n <= BigInt(max)) return n;
  return undefined;
}

const acceptType = /^(?:\.[\w.+-]+|[a-zA-Z0-9.+-]+\/(?:[a-zA-Z0-9.+-]+|\*))$/;

export function invalidProperty(column: GenApi.MasterColumn) {
  const { props, formMode } = column;
  const { kind } = storage(column);
  if (formMode === 'Switch' && kind !== 'boolean') {
    const on = bound(props['checked-value'], column);
    if (on === undefined) return 'checked-value';
    const off = bound(props['unchecked-value'], column);
    if (off === undefined || on === off) return 'unchecked-value';
  }
  for (const key of controls[formMode]?.props ?? []) {
    const value = props[key];
    if (value === undefined) continue;
    if (
      key === 'accept' &&
      value &&
      !String(value)
        .split(/,\s*/)
        .every((item) => acceptType.test(item))
    )
      return key;
    if (key === 'placeholder' && /[\p{Cc}\p{Cf}`'"\\<>{}$]/u.test(String(value))) return key;
    if (['count', 'limit', 'rows'].includes(key)) {
      const { min, max } = propertyLimits(key, kind, column.name);
      if (
        typeof value !== 'number' ||
        !Number.isInteger(value) ||
        value < Number(min) ||
        value > Number(max)
      )
        return key;
    }
  }
  const min = bound(props.min, column);
  const max = bound(props.max, column);
  if (props.min !== undefined && min === undefined) return 'min';
  if (props.max !== undefined && max === undefined) return 'max';
  if (min !== undefined && max !== undefined && min > max) return 'max';
  return '';
}
