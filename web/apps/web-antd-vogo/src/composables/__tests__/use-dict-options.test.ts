import { nextTick } from 'vue';

import { resetPreferences, updatePreferences } from '@vben/preferences';

import { beforeEach, describe, expect, it, vi } from 'vitest';

import { invalidateDictOptions, loadDictOptions, useDictOptions } from '../use-dict-options';

const api = vi.hoisted(() => ({ options: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({ getDictOptionsApi: api.options }));

const male = {
  cssClass: '',
  isDefault: true,
  label: 'Male',
  listClass: 'blue',
  value: '1',
};

const chineseMale = { ...male, label: '男' };

async function settle() {
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

beforeEach(async () => {
  await resetPreferences();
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

  it('loads the labels again in the new interface language', async () => {
    api.options
      .mockResolvedValueOnce({ items: { sys_user_gender: [chineseMale] } })
      .mockResolvedValueOnce({ items: { sys_user_gender: [male] } });
    updatePreferences({ app: { locale: 'zh-CN' } });
    const chineseOptions = await loadDictOptions('sys_user_gender');
    expect(chineseOptions[0]?.label).toBe('男');

    updatePreferences({ app: { locale: 'en-US' } });
    const englishOptions = await loadDictOptions('sys_user_gender');
    expect(englishOptions[0]?.label).toBe('Male');
    expect(api.options).toHaveBeenCalledTimes(2);
  });

  it('reloads options already on screen when the interface language changes', async () => {
    api.options
      .mockResolvedValueOnce({ items: { sys_user_gender: [chineseMale] } })
      .mockResolvedValueOnce({ items: { sys_user_gender: [male] } });
    updatePreferences({ app: { locale: 'zh-CN' } });
    const options = useDictOptions(() => 'sys_user_gender');
    await settle();
    expect(options.value[0]?.label).toBe('男');

    updatePreferences({ app: { locale: 'en-US' } });
    await settle();
    expect(options.value[0]?.label).toBe('Male');
  });
});
