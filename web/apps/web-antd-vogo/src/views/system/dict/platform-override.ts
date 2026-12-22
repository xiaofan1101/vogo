import type { DictTypeApi } from '#/api/system/dict-type';

import { getDictTypeListApi } from '#/api/system/dict-type';

import { DICT_TYPE_CODE_PATTERN, isPlatformDictType } from './dict-type-code';

type DictTypeLister = (
  params: DictTypeApi.ListParams,
) => Promise<{ items: Pick<DictTypeApi.Item, 'inherited' | 'name' | 'type'>[] }>;

/**
 * 查询输入的编码是否会覆盖平台字典。按编码查询列表，不依赖列表当前页；
 * 平台专属前缀和格式不对的编码不查询，查询失败时不提示。
 */
export async function findOverriddenPlatformDict(
  code: string,
  list: DictTypeLister = getDictTypeListApi,
): Promise<null | { name: string }> {
  const type = code.trim();
  if (!type || isPlatformDictType(type) || !DICT_TYPE_CODE_PATTERN.test(type)) return null;
  try {
    const data = await list({ page: 1, pageSize: 100, type });
    const platform = data.items.find((item) => item.inherited && item.type === type);
    return platform ? { name: platform.name } : null;
  } catch {
    return null;
  }
}
