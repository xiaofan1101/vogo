import { describe, expect, it, vi } from 'vitest';

import { createGenTableApi } from '../gen';

const mocks = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { post: mocks.post } }));

describe('code generator api', () => {
  it('creates a designed table through the generator create-table endpoint', async () => {
    mocks.post.mockResolvedValue({ tableName: 'shop_coupon' });
    const params = {
      columns: [{ isPrimary: true, name: 'id', nullable: false, sqlType: 'bigint' }],
      tableComment: 'Coupons',
      tableName: 'shop_coupon',
    };

    await expect(createGenTableApi(params)).resolves.toEqual({ tableName: 'shop_coupon' });
    expect(mocks.post).toHaveBeenCalledWith('/admin/platform/gen/create-table', params);
  });
});
