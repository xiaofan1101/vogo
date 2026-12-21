import { computed, ref } from 'vue';

export interface RemoteOption {
  label: string;
  value: string;
}

/**
 * 能按关键字到后端搜的下拉选项：先列第一页，输入关键字再去后端搜，搜到的并进已有选项（按 value 去重），
 * 已经选中的选项不会因为换了关键字就从下拉里消失、只剩一串编号。一次只取一页时，超过一页的记录用搜索也能选到。
 * 只认最后一次搜索的结果，先发出、后返回的旧结果丢掉；搜索失败时保留已有选项（请求层已提示错误）。
 * resolveOptions 按编号查名称：编辑时选中的记录可能不在第一页，打开编辑时用 resolve 补上它们的名称。
 */
export function useRemoteOptions(
  fetchOptions: (keyword: string) => Promise<RemoteOption[]>,
  resolveOptions?: (values: string[]) => Promise<RemoteOption[]>,
) {
  const known = ref(new Map<string, RemoteOption>());
  const matched = ref<string[]>([]);
  const loading = ref(false);
  let version = 0;

  const options = computed(() =>
    matched.value
      .map((value) => known.value.get(value))
      .filter((item): item is RemoteOption => !!item),
  );
  /** 有没有取到过选项：页面据此决定用下拉还是文本框，不跟着某次搜索有没有结果变（搜不到时不能把下拉换成文本框）。 */
  const hasOptions = computed(() => known.value.size > 0);

  async function search(keyword = ''): Promise<void> {
    const current = ++version;
    loading.value = true;
    try {
      const items = await fetchOptions(keyword.trim());
      if (current !== version) return;
      known.value = new Map([...known.value, ...items.map((item) => [item.value, item] as const)]);
      matched.value = items.map((item) => item.value);
    } catch {
      // 请求层已提示错误；保留已有选项。
    } finally {
      if (current === version) loading.value = false;
    }
  }

  /** 补上还没见过的已选值的名称（只补名称，不改当前搜索结果）；查不到或查询失败的照旧显示编号。 */
  async function resolve(values: string[]): Promise<void> {
    const missing = [...new Set(values)].filter((value) => value && !known.value.has(value));
    if (!resolveOptions || missing.length === 0) return;
    try {
      const items = await resolveOptions(missing);
      known.value = new Map([...known.value, ...items.map((item) => [item.value, item] as const)]);
    } catch {
      // 请求层已提示错误（没有权限时不提示）；显示编号。
    }
  }

  /** 已选中的值都要在选项里：编辑时选中的记录可能不在当前这页搜索结果里（名称由 resolve 补上）。 */
  function optionsWith(selected: string[]): RemoteOption[] {
    const extra = selected
      .filter((value) => !matched.value.includes(value))
      .map((value) => known.value.get(value))
      .filter((item): item is RemoteOption => !!item);
    return [...extra, ...options.value];
  }

  return { hasOptions, loading, options, optionsWith, resolve, search };
}
