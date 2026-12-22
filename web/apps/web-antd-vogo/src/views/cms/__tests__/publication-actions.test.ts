import { describe, expect, it, vi } from 'vitest';

import { useTableBatchSelection } from '#/composables/use-table-batch-selection';

import { publicationActions } from '../publication-actions';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('ant-design-vue', () => ({ message: { success: vi.fn() } }));

describe('article and document publication', () => {
  it('checks every selected status and uses one request for the full selection', async () => {
    const post = vi.fn().mockResolvedValue({});
    const selection = useTableBatchSelection<{ status: number }>();
    const actions = (allowed = true) =>
      publicationActions(allowed, selection.allSelected, (status) =>
        selection.handleBatchAction((ids) => post(ids, status)),
      );
    const enabled = () =>
      actions()
        .filter((action) => !action.disabled)
        .map((action) => action.key);
    expect(enabled()).toEqual([]);
    const ids = ['9007199254740993', '9007199254740995'];
    selection.rowSelection.value.onChange(ids, [{ status: 0 }, { status: 2 }]);
    expect(actions(false)).toEqual([]);
    expect(enabled()).toEqual(['publish']);
    await actions()[0]!.run();
    expect(post).toHaveBeenCalledExactlyOnceWith(ids, 1);
    expect(selection.selectedIds.value).toEqual([]);
    selection.rowSelection.value.onChange(ids, [{ status: 1 }, { status: 1 }]);
    expect(enabled()).toEqual(['offline']);
    selection.rowSelection.value.onChange(ids, [{ status: 1 }, { status: 2 }]);
    expect(enabled()).toEqual([]);
    selection.rowSelection.value.onChange(ids, [{ status: 1 }]);
    expect(enabled()).toEqual([]);
  });
});
