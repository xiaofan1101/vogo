import { describe, expect, it, vi } from 'vitest';

import { applyParent, changeControl } from '../modules/column-rules';
import {
  allowedControls,
  controlOptions,
  controls,
  controlTypes,
  defaultProps,
} from '../modules/controls';
import { syncTableFields, tableColumnToField } from '../modules/field-mapping';
import catalog from './control-catalog.json';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

describe('generator control catalog', () => {
  it('matches the backend capabilities for all controls', () => {
    expect(controls).toEqual(catalog.controls);
  });
  it.each(catalog.samples)(
    'infers $name ($sqlType) and offers the same typed controls as Go',
    (sample) => {
      const field = tableColumnToField(
        {
          ...sample,
          type: sample.sqlType,
          index: '',
          comment: '',
          isNullable: true,
          isPrimary: sample.name === 'id',
          length: 0,
          goType: '',
          tsType: '',
        },
        sample.genType,
      );
      expect(field).toMatchObject({
        formMode: sample.mode,
        dictType: sample.dict,
        queryWhere: sample.query,
      });
      const modes = Object.fromEntries(
        allowedControls(field, sample.genType).map((mode) => {
          const { goType: go, tsType: ts } = controlTypes(field, mode);
          return [mode, { go, ts, props: defaultProps(field, mode) }];
        }),
      );
      expect(modes).toEqual(sample.modes);
    },
  );
});

function physical(name: string, sqlType: string) {
  return {
    name,
    sqlType,
    type: sqlType,
    index: '',
    comment: name,
    isNullable: true,
    isPrimary: false,
    length: 0,
    goType: '',
    tsType: '',
  };
}

describe('synchronizing control settings with the table', () => {
  it('keeps display props but removes incompatible switch values and updates numeric bounds', () => {
    const enabled = tableColumnToField(physical('enabled', 'boolean'));
    enabled.props.fixed = 'right';
    const active = tableColumnToField(physical('active', 'integer'));
    changeControl(active, 'Switch', 10, 'shop_demo');
    active.props = { 'checked-value': 2, 'unchecked-value': 0, disabled: true };
    const status = tableColumnToField(physical('status', 'text'));
    const rank = tableColumnToField(physical('rank', 'integer'));
    rank.props = { min: 2, max: 12 };
    const fields = syncTableFields(
      [enabled, active, status, rank],
      [
        physical('enabled', 'integer'),
        physical('active', 'boolean'),
        physical('status', 'smallint'),
        physical('rank', 'bigint'),
      ],
    );
    expect(fields[0]?.props).toEqual({ fixed: 'right' });
    expect(fields[1]?.props).toEqual({
      'checked-value': true,
      'unchecked-value': false,
      disabled: true,
    });
    expect(fields[2]).toMatchObject({
      formMode: 'Select',
      dictType: 'sys_common_status',
      props: {},
    });
    expect(fields[3]?.props).toEqual({ min: '2', max: '12' });
  });
  it('keeps exactly one parent control when both candidate columns exist', () => {
    const first = tableColumnToField(physical('pid', 'bigint'));
    const second = tableColumnToField(physical('parent_id', 'bigint'));
    applyParent([first, second], 11, 'pid', 'shop_demo');
    expect(controlOptions(first, 11, []).map((option) => option.value)).toEqual(['PidTreeSelect']);
    expect(controlOptions(second, 11, []).map((option) => option.value)).not.toContain(
      'PidTreeSelect',
    );
    applyParent([first, second], 11, 'parent_id', 'shop_demo');
    expect(first).toMatchObject({ formMode: 'Reference', refTable: 'shop_demo' });
    expect(second).toMatchObject({ formMode: 'PidTreeSelect', refTable: 'shop_demo' });
  });
});
