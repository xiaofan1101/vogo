import { beforeEach, describe, expect, it, vi } from 'vitest';

import { invalidateDictOptions, loadDictOptions } from '../use-dict-options';

const api = vi.hoisted(() => ({ options: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({ getDictOptionsApi: api.options }));

const male = {
  cssClass: '',
  isDefault: true,
  label: 'Male',
  listClass: 'blue',
  value: '1',
};

beforeEach(() => {
  invalidateDictOptions();
  api.options.mockReset();
});

describe('dictionary options', () => {
  it('loads each dictionary once until it is invalidated', async () => {
    api.options.mockResolvedValue({ items: { sys_user_gender: [male] } });
    const [first, second] = await Promise.all([
      loadDictOptions('sys_user_gender'),
      loadDictOptions('sys_user_gender'),
    ]);
    expect(first).toEqual([male]);
    expect(second).toEqual([male]);
    expect(api.options).toHaveBeenCalledTimes(1);
    expect(api.options).toHaveBeenCalledWith(['sys_user_gender']);

    invalidateDictOptions();
    await loadDictOptions('sys_user_gender');
    expect(api.options).toHaveBeenCalledTimes(2);
  });

  it('retries a dictionary whose load failed', async () => {
    api.options
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ items: { sys_common_status: [] } });
    await expect(loadDictOptions('sys_common_status')).rejects.toThrow('offline');
    await expect(loadDictOptions('sys_common_status')).resolves.toEqual([]);
  });
});
