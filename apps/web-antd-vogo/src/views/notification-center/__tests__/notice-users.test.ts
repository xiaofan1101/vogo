import { beforeEach, describe, expect, it, vi } from 'vitest';

import { searchNoticeUsers } from '../notice-users';

const api = vi.hoisted(() => ({ users: vi.fn() }));
vi.mock('#/api/system/user', () => ({ getUserListApi: api.users }));

const alice = { id: '7', realName: '张三', username: 'alice' };
const bob = { id: '8', realName: '', username: 'bob' };

beforeEach(() => {
  api.users.mockReset();
});

describe('notice receiver search', () => {
  // 下拉显示「姓名 (用户名)」，输入姓名也要能搜到；同一个人两边都搜到时只列一次。
  it('finds users by real name when the viewer can see real names', async () => {
    api.users.mockImplementation(async (query: { realName?: string; username?: string }) => {
      let items = [alice, bob];
      if (query.username) items = [];
      if (query.realName === '张三') items = [alice];
      return { items, searchableFields: ['realName'], total: items.length };
    });
    const search = searchNoticeUsers();

    const firstPage = await search('');
    expect(firstPage.map((item) => item.label)).toEqual(['张三 (alice)', 'bob (bob)']);
    expect(await search('张三')).toEqual([{ label: '张三 (alice)', value: '7' }]);
    expect(api.users).toHaveBeenCalledWith(expect.objectContaining({ realName: '张三' }));
  });

  // 看不了姓名的人按姓名搜会被后端拒绝（还会弹出报错），只按用户名搜。
  it('searches usernames only when real names are hidden', async () => {
    api.users.mockResolvedValue({ items: [bob], searchableFields: [], total: 1 });
    const search = searchNoticeUsers();

    await search('');
    await search('bo');

    expect(api.users).toHaveBeenCalledTimes(2);
    expect(api.users).not.toHaveBeenCalledWith(expect.objectContaining({ realName: 'bo' }));
  });
});
