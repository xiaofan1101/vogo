import type { GenApi } from '#/api/dev/gen';

import { describe, expect, it, vi } from 'vitest';

import {
  applyParent,
  changeControl,
  configurationError,
  restoreDraft,
  setEditable,
  updateTree,
} from '../modules/column-rules';
import {
  allowedControls,
  controlOptions,
  controls,
  controlTypes,
  defaultProps,
  formRoleOptions,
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

const roles = ['none', 'email', 'ip', 'phone', 'idCard', 'num', 'amount'];
const selects: GenApi.SelectsData = {
  formRoles: roles.map((value) => ({ label: value, value })),
  formModes: [],
  genTypes: [],
  dictTypes: [],
  refTables: [],
  queryWheres: [],
  tableAligns: [],
};
function detail(): GenApi.CodesDetail {
  return {
    id: '1',
    tableName: 'shop_order',
    genType: 10,
    genTemplate: 0,
    varName: 'Order',
    dbName: '',
    tableComment: '',
    moduleName: 'shop',
    businessName: 'order',
    schemaName: 'shared',
    genStatus: 0,
    createdAt: '',
    options: {
      tree: { pidColumn: '', titleColumn: '' },
      autoOps: [],
      menu: { name: '', pid: '', icon: '' },
      presetStep: { formGridCols: 2 },
    },
    masterColumns: [tableColumnToField(physical('title', 'varchar(32)'))],
  };
}

describe('validation shared by both configuration pages', () => {
  it.each([
    ['varchar(255)', roles],
    ['integer', ['none', 'num', 'amount']],
    ['bigint', ['none', 'num', 'amount']],
    ['int2', ['none', 'num', 'amount']],
    ['int4', ['none', 'num', 'amount']],
    ['int8', ['none', 'num', 'amount']],
    ['numeric(12,3)', ['none', 'amount']],
    ['text', ['none']],
    ['boolean', ['none']],
  ] as const)('offers compatible rules for editable %s fields only', (type, expected) => {
    const field = tableColumnToField(physical('code', type));
    const options = () => formRoleOptions(field, selects.formRoles).map(({ value }) => value);
    expect(options()).toEqual(expected);
    setEditable(field, false);
    expect(options()).toEqual(['none']);
  });

  it('discards incompatible rules after a change of editor, editability, or column type', () => {
    const field = tableColumnToField(physical('custom', 'varchar(24)'));
    field.formRole = 'phone';
    changeControl(field, 'InputTextarea', 10, 'shop_order');
    expect(field.formRole).toBe('none');
    changeControl(field, 'Input', 10, 'shop_order');
    field.formRole = 'idCard';
    setEditable(field, false);
    expect(field.formRole).toBe('none');
    setEditable(field, true);
    field.formRole = 'email';
    const [updated] = syncTableFields([field], [physical('custom', 'integer')]);
    expect(updated).toMatchObject({ formMode: 'InputNumber', formRole: 'none' });
  });

  it.each([
    ['integer', 'Switch', { 'checked-value': 1, 'unchecked-value': 1 }, false],
    ['smallint', 'Switch', { 'checked-value': 32_768, 'unchecked-value': 0 }, false],
    ['integer', 'Switch', { 'checked-value': 1, 'unchecked-value': 0 }, true],
    ['bigint', 'InputNumber', { min: '9007199254740993', max: '9007199254740992' }, false],
    ['bigint', 'InputNumber', { max: '9223372036854775808' }, false],
    ['numeric(19,2)', 'InputDecimal', { min: '-0.01', max: '-0.1' }, false],
    ['numeric(19,2)', 'InputDecimal', { min: '-0.1', max: '-0.01' }, true],
    ['numeric(4,2)', 'InputDecimal', { min: '1.234' }, false],
    ['numeric(4,2)', 'InputDecimal', { max: '100' }, false],
    ['text', 'InputTextarea', { rows: 101 }, false],
    ['integer', 'Rate', { count: 1.5 }, false],
    ['jsonb', 'UploadImages', { limit: 21 }, false],
    ['jsonb', 'UploadFiles', { accept: '.pdf, image/*' }, true],
    ['bigint', 'UploadImage', { accept: '???' }, false],
  ] as const)('checks %s %s properties %j before saving', (type, mode, props, valid) => {
    const field = tableColumnToField(physical('custom', type));
    changeControl(field, mode, 10, 'shop_order');
    Object.assign(field.props, props);
    const error = configurationError([field], 10, detail().options, 'shop_order', selects);
    expect(!error).toBe(valid);
  });

  it('requires an explicit choice on an unresolved bigint reference candidate', () => {
    const field = tableColumnToField(physical('vendor_id', 'bigint'));
    const error = () => configurationError([field], 10, detail().options, 'shop_order', selects);
    expect(error()).toBeTruthy();
    field.refTable = '-';
    expect(error()).toBeFalsy();
  });

  it('preserves the selected tree columns across sync and clears deleted choices', () => {
    const fields = [
      tableColumnToField(physical('pid', 'bigint')),
      tableColumnToField(physical('parent_id', 'bigint')),
      tableColumnToField(physical('title', 'varchar(32)')),
      tableColumnToField(physical('name', 'text')),
    ];
    const tree = { pidColumn: 'parent_id', titleColumn: 'name' };
    updateTree(fields, tree, 11, 'shop_order');
    expect(tree).toEqual({ pidColumn: 'parent_id', titleColumn: 'name' });
    updateTree(fields.slice(0, 1), tree, 11, 'shop_order');
    expect(tree).toEqual({ pidColumn: '', titleColumn: '' });
  });

  it('merges independent edits to individual properties without restoring an incompatible editor', () => {
    const base = detail();
    base.masterColumns[0]!.props = { fixed: 'left', disabled: true };
    const draft = structuredClone(base);
    const current = structuredClone(base);
    draft.masterColumns[0]!.props = { disabled: false, placeholder: 'Name' };
    current.masterColumns[0]!.props = { fixed: 'left', disabled: true, min: 4 };
    current.masterColumns[0]!.formMode = 'InputNumber';
    current.masterColumns[0]!.sqlType = 'integer';
    restoreDraft(base, draft, current, false);
    expect(current.masterColumns[0]).toMatchObject({ formMode: 'InputNumber', sqlType: 'integer' });
    expect(current.masterColumns[0]!.props).toEqual({
      min: 4,
      disabled: false,
      placeholder: 'Name',
    });
  });
});
