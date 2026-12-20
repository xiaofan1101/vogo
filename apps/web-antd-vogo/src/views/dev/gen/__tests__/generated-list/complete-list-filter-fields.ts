import type { ListFilterField } from '#/utils/list-filters';

/**
 * 测试垫片：golden 页面的「更多筛选」资源 只在执行生成时才合并进
 * apps/server/internal/library/listfilter/catalog.json，真实的 completeListFilterFields 按目录收紧了资源键的类型。
 * 这里接受 golden 的资源键，只交回页面自己的字段（创建时间区间）；目录里的审计字段由 utils 的测试覆盖。
 */
export function completeListFilterFields(
  _resource: 'gencheck:admin-dept' | 'gencheck:admin-role' | 'gencheck:gen-control-matrix',
  existing: ListFilterField[] = [],
): ListFilterField[] {
  return existing;
}
