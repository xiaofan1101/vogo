import type { UserApi } from '#/api/system/user';
import type { RemoteOption } from '#/composables/use-remote-options';

import { getUserListApi } from '#/api/system/user';

/** 接收人下拉一次最多取的用户数。 */
const NOTICE_USER_PAGE_SIZE = 100;

/**
 * 公告接收人下拉的搜索：不带关键字时列前 100 个启用的用户，带关键字时到后端搜，用户多于 100 个时后面的也能选到。
 * 下拉显示「姓名 (用户名)」：能看姓名的（列表返回的可搜索字段里有 realName）按用户名和姓名各搜一次再合并，
 * 输入姓名也能搜到；看不了姓名的只按用户名搜，不发会被拒绝的姓名查询。每个下拉用一个实例。
 */
export function searchNoticeUsers(): (keyword: string) => Promise<RemoteOption[]> {
  let canSearchRealName = false;
  return async (keyword) => {
    const query = { page: 1, pageSize: NOTICE_USER_PAGE_SIZE, status: 1 };
    const pages = keyword
      ? await Promise.all([
          getUserListApi({ ...query, username: keyword }),
          ...(canSearchRealName ? [getUserListApi({ ...query, realName: keyword })] : []),
        ])
      : [await getUserListApi(query)];
    canSearchRealName = pages[0]?.searchableFields.includes('realName') ?? false;
    const users = new Map<string, UserApi.Item>();
    for (const page of pages) {
      for (const user of page.items) users.set(user.id, user);
    }
    return [...users.values()].map((user) => ({
      label: `${user.realName || user.username} (${user.username})`,
      value: user.id,
    }));
  };
}
