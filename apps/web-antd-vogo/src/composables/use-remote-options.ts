import { computed, ref } from 'vue';

export interface RemoteOption {
  label: string;
  value: string;
}

/**
 * 能按关键字到后端搜的下拉选项：先列第一页，输入关键字再去后端搜，搜到的并进已有选项（按 value 去重），
 * 已经选中的选项不会因为换了关键字就从下拉里消失、只剩一串编号。一次只取一页时，超过一页的记录用搜索也能选到。
 * 只认最后一次搜索的结果，先发出、后返回的旧结果丢掉；搜索失败时保留已有选项（请求层已提示错误）。
 */
export function useRemoteOptions(fetchOptions: (keyword: string) => Promise<RemoteOption[]>) {
  const known = ref(new Map<string, RemoteOption>());
  const matched = ref<string[]>([]);
  const loading = ref(false);
  let version = 0;

  const options = computed(() =>
    matched.value
      .map((value) => known.value.get(value))
      .filter((item): item is RemoteOption => !!item),
  );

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

  /** 已选中的值都要在选项里：编辑时选中的记录可能不在当前这页搜索结果里。 */
  function optionsWith(selected: string[]): RemoteOption[] {
    const extra = selected
      .filter((value) => !matched.value.includes(value))
      .map((value) => known.value.get(value))
      .filter((item): item is RemoteOption => !!item);
    return [...extra, ...options.value];
  }

  return { loading, options, optionsWith, search };
}
