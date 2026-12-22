<script setup lang="ts">
import type { UserApi } from '#/api/system/user';

import { computed, onBeforeUnmount, ref } from 'vue';

import { getUserListApi } from '#/api/system/user';

defineOptions({ name: 'UserSelect' });

const props = withDefaults(
  defineProps<{
    disabled?: boolean;
    /** 已选用户的显示名，避免未搜索前只显示用户 ID。 */
    initialOptions?: UserOption[];
    mode?: 'multiple';
    placeholder?: string;
  }>(),
  { disabled: false, initialOptions: () => [], mode: undefined, placeholder: undefined },
);

export interface UserOption {
  label: string;
  value: string;
}

const value = defineModel<string | string[] | undefined>('value');

const SEARCH_DELAY_MS = 300;
const SEARCH_PAGE_SIZE = 50;

const searched = ref<UserOption[]>([]);
const loading = ref(false);
let sequence = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

function userLabel(user: Pick<UserApi.Item, 'realName' | 'username'>) {
  return user.realName ? `${user.realName} (${user.username})` : user.username;
}

const options = computed(() => {
  const seen = new Set<string>();
  return [...props.initialOptions, ...searched.value].filter((option) => {
    if (seen.has(option.value)) return false;
    seen.add(option.value);
    return true;
  });
});

async function load(keyword: string) {
  const current = ++sequence;
  loading.value = true;
  try {
    const data = await getUserListApi({
      page: 1,
      pageSize: SEARCH_PAGE_SIZE,
      username: keyword || undefined,
    });
    if (current === sequence) {
      searched.value = data.items.map((user) => ({ label: userLabel(user), value: user.id }));
    }
  } finally {
    if (current === sequence) loading.value = false;
  }
}

function handleSearch(keyword: string) {
  clearTimeout(timer);
  timer = setTimeout(() => load(keyword.trim()), SEARCH_DELAY_MS);
}

function handleFocus() {
  if (searched.value.length === 0) load('');
}

onBeforeUnmount(() => {
  clearTimeout(timer);
  sequence++;
});
</script>

<template>
  <a-select
    v-model:value="value"
    :disabled="disabled"
    :filter-option="false"
    :loading="loading"
    :mode="mode"
    :options="options"
    :placeholder="placeholder"
    allow-clear
    show-search
    @focus="handleFocus"
    @search="handleSearch"
  />
</template>
