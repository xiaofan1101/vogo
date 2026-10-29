import { describe, expect, it, vi } from 'vitest';

import { findOverriddenPlatformDict } from '../system/dict/platform-override';

vi.mock('#/api/system/dict-type', () => ({ getDictTypeListApi: vi.fn() }));

const item = (type: string, inherited: boolean, name = '订单状态') => ({ inherited, name, type });

describe('platform dictionary override hint', () => {
  it('looks the code up instead of relying on the current page', async () => {
    const list = vi
      .fn()
      .mockResolvedValue({ items: [item('order_status_x', true), item('order_status', true)] });
    await expect(findOverriddenPlatformDict(' order_status ', list)).resolves.toEqual({
      name: '订单状态',
    });
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ type: 'order_status' }));
  });

  it('ignores tenant dictionaries and partial matches', async () => {
    const list = vi
      .fn()
      .mockResolvedValue({ items: [item('order_status', false), item('order_status_x', true)] });
    await expect(findOverriddenPlatformDict('order_status', list)).resolves.toBeNull();
  });

  it('does not look up reserved or malformed codes and survives lookup failures', async () => {
    const list = vi.fn().mockRejectedValue(new Error('offline'));
    await expect(findOverriddenPlatformDict('sys_user_gender', list)).resolves.toBeNull();
    await expect(findOverriddenPlatformDict('Bad-Code', list)).resolves.toBeNull();
    expect(list).not.toHaveBeenCalled();
    await expect(findOverriddenPlatformDict('order_status', list)).resolves.toBeNull();
  });
});
