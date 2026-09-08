<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { getUserListApi, type UserApi } from '#/api/system/user';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { type ListFilterValues, resetListFilters } from '#/utils/list-filters';

import UserEdit from '../user/edit.vue';
defineOptions({ name: 'DepartmentMembers' });
const props = defineProps<{ deptId?: string }>();
useFieldAccess('system:user');
const { hasAccessByCodes } = useAccess();
const canView = computed(() => hasAccessByCodes(['system:user:list']));
const rows = ref<UserApi.Item[]>([]);
const busy = ref(false);
const form = reactive({ username: '', realName: '', status: undefined as number | undefined });
const extra = reactive<ListFilterValues>({});
const applied = ref({ ...form });
const appliedExtra = ref<ListFilterValues>({});
const paging = reactive({ current: 1, pageSize: 20, total: 0 });
const editing = ref<UserApi.Item>();
const editOpen = ref(false);
let request = 0;
const fields = computed(() => completeListFilterFields('user'));
const searchable = ref<string[]>([]);
const columns = computed(() => [
  { title: $t('system.texts.username'), dataIndex: 'username', width: 180, ellipsis: true },
  { title: $t('system.texts.name'), dataIndex: 'realName', width: 120, ellipsis: true },
  { title: $t('system.texts.department'), dataIndex: 'deptName', width: 160, ellipsis: true },
  { title: $t('system.texts.mobileNumber'), dataIndex: 'phone', width: 150, ellipsis: true },
  { title: $t('system.texts.status'), dataIndex: 'status', width: 90 },
  { title: $t('system.texts.sortOrder'), dataIndex: 'sort', width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, title: $t('system.texts.actions'), key: 'action', width: 100 },
]);
async function load() {
  const current = ++request;
  if (!canView.value) return;
  busy.value = true;
  try {
    const data = await getUserListApi({
      ...applied.value,
      deptId: props.deptId,
      page: paging.current,
      pageSize: paging.pageSize,
      filters: JSON.stringify(appliedExtra.value),
    });
    if (current !== request) return;
    rows.value = data.items;
    paging.total = data.total;
    searchable.value = data.searchableFields || [];
  } finally {
    if (current === request) busy.value = false;
  }
}
function search() {
  applied.value = { ...form };
  appliedExtra.value = { ...extra };
  paging.current = 1;
  void load();
}
function reset() {
  Object.assign(form, { username: '', realName: '', status: undefined });
  resetListFilters(extra);
  search();
}
watch(
  () => props.deptId,
  () => {
    paging.current = 1;
    void load();
  },
  { immediate: true },
);
</script>
<template>
  <template v-if="canView">
    <ListPageToolbar class="mb-4">
      <template #search>
        <a-form layout="inline" @submit.prevent="search">
          <a-form-item :label="$t('system.texts.username')">
            <a-input v-model:value="form.username" allow-clear style="width: 160px" />
          </a-form-item>
          <a-form-item v-if="searchable.includes('realName')" :label="$t('system.texts.name')">
            <a-input v-model:value="form.realName" allow-clear style="width: 160px" />
          </a-form-item>
          <a-form-item>
            <ListMoreFilters
              v-model="extra"
              :fields="fields.filter((f) => searchable.includes(f.key))"
              @search="search"
            />
          </a-form-item>
          <a-form-item>
            <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
            <a-button class="ml-2" @click="reset">{{ $t('listFilter.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </template>
      <template #actions>
        <a-button @click="load">{{ $t('identity.refresh') }}</a-button>
      </template>
    </ListPageToolbar>
    <a-table
      row-key="id"
      :data-source="rows"
      :columns="columns"
      :pagination="paging"
      :loading="busy"
      :scroll="{ x: 1400 }"
      @change="
        (p: { current?: number }) => {
          paging.current = p.current || 1;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <a-tag
          v-if="column.dataIndex === 'status'"
          :color="record.status === 1 ? 'green' : 'default'"
        >
          {{ record.status === 1 ? $t('listFilter.enabled') : $t('listFilter.disabled') }}
        </a-tag>
        <a-button
          v-if="column.key === 'action'"
          v-access:code="'system:user:edit'"
          type="link"
          @click="
            editing = record;
            editOpen = true;
          "
        >
          {{ $t('system.texts.edit') }}
        </a-button>
      </template>
    </a-table>
    <UserEdit v-model:open="editOpen" :record="editing" @success="load" />
  </template>
  <a-empty v-else :description="$t('identity.noMemberPermission')" />
</template>
