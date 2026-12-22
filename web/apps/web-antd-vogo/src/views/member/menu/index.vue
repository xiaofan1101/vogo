<script lang="ts" setup>
import type { MemberApi } from '#/api/member/member';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  createMemberMenuApi,
  deleteMemberMenuApi,
  getMemberMenuListApi,
  setMemberMenuStatusApi,
  sortMemberMenuApi,
  updateMemberMenuApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import SiblingOrder from '#/components/sibling-order.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { hasOrderFilters, useSiblingOrder } from '#/composables/use-sibling-order';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import {
  completeListFilterFields,
  matchesCompleteListFilters,
} from '#/utils/complete-list-filter-fields';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { resetListFilters } from '#/utils/list-filters';
import { createSiblingOrderColumn } from '#/utils/manual-order-column';

defineOptions({ name: 'TenantMemberMenu' });

const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() => completeListFilterFields('memberMenu'));
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const rows = ref<MemberApi.MenuItem[]>([]);
const form = reactive({
  external: false,
  icon: '',
  id: undefined as string | undefined,
  menuType: 'menu' as 'link' | 'menu',
  name: '',
  path: '',
  pid: '0',
  remark: '',
  status: 1,
});
const parentOptions = computed(() => rows.value.filter((item) => item.id !== form.id));
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('operations.member.menuName'),
    width: LIST_WIDTH.name,
  },
  ...(canSort.value && !hasOrderFilters(applied.value) ? [createSiblingOrderColumn()] : []),
  { dataIndex: 'path', ellipsis: true, title: $t('operations.member.path'), width: 220 },
  { dataIndex: 'menuType', title: $t('operations.member.menuType'), width: 110 },
  { dataIndex: 'external', title: $t('operations.member.external'), width: 120 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<MemberApi.MenuItem>({
  deleteRequest: deleteMemberMenuApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setMemberMenuStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  try {
    const result = await getMemberMenuListApi();
    rows.value = result.items;
  } finally {
    loading.value = false;
  }
}

async function changeStatus(record: MemberApi.MenuItem, checked: boolean) {
  await setMemberMenuStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('operations.common.operationSuccess'));
}

function edit(record?: MemberApi.MenuItem) {
  Object.assign(
    form,
    record
      ? {
          external: record.external,
          icon: record.icon,
          id: record.id,
          menuType: record.menuType,
          name: record.name,
          path: record.path,
          pid: record.pid,
          remark: record.remark,
          status: record.status,
        }
      : {
          external: false,
          icon: '',
          id: undefined,
          menuType: 'menu',
          name: '',
          path: '',
          pid: '0',
          remark: '',
          status: 1,
        },
  );
  open.value = true;
}

async function save() {
  if (!form.name.trim() || !form.path.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form;
    await (recordId
      ? updateMemberMenuApi({ ...writeFields, id: recordId })
      : createMemberMenuApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    open.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function remove(record: MemberApi.MenuItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.member.deleteMenuConfirm', { name: record.name }),
    async onOk() {
      await deleteMemberMenuApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      await loadData();
    },
  });
}

onMounted(loadData);
const listSearch = reactive({
  keyword: '',
  status: undefined as number | undefined,
  type: undefined as string | undefined,
});
// 树和菜单对已加载的数据做本地筛选，只有刷新才重新请求列表。
const {
  applied,
  apply: handleListSearch,
  refresh,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => ({ listSearch, extraFilters }),
  load: loadData,
});
const filteredList = computed(() =>
  rows.value.filter((item) => {
    const keyword = applied.value.listSearch.keyword.trim().toLocaleLowerCase();
    return (
      matchesCompleteListFilters(item, applied.value.extraFilters) &&
      (!keyword ||
        [item.name, item.path, item.remark].some((value) =>
          value?.toLocaleLowerCase().includes(keyword),
        )) &&
      (applied.value.listSearch.status === undefined ||
        item.status === applied.value.listSearch.status) &&
      (applied.value.listSearch.type === undefined ||
        item.menuType === applied.value.listSearch.type)
    );
  }),
);
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(listSearch, { keyword: '', status: undefined, type: undefined });
  handleListSearch();
}

const { hasAccessByCodes } = useAccess();
const orderFields = useFieldAccess('member:menu');
const canSort = computed(
  () => hasAccessByCodes(['member:menu:manage']) && orderFields.canEdit('sort'),
);
const siblingOrder = useSiblingOrder(
  () => rows.value,
  () => !loading.value && canSort.value && !hasOrderFilters(applied.value),
  sortMemberMenuApi,
  loadData,
);
</script>

<template>
  <BusinessDataView
    fill
    :title="$t('operations.member.menuTitle')"
    resource="member:menu"
    :fields="[
      { key: 'name', title: $t('operations.member.menuName') },
      { key: 'path', title: $t('operations.member.path') },
    ]"
    @open-deleted="clearBatchSelection"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="listSearch.keyword"
            :placeholder="$t('listFilter.keyword')"
            allow-clear
            style="width: 280px"
          />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <DictSelect
            v-model:value="listSearch.status"
            :placeholder="$t('listFilter.all')"
            allow-clear
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item :label="$t('listFilter.type')">
          <a-select
            v-model:value="listSearch.type"
            allow-clear
            style="width: 120px"
            :options="[
              { label: $t('system.texts.menu'), value: 'menu' },
              { label: $t('listFilter.link'), value: 'link' },
            ]"
          /> </a-form-item
        ><a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleListReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <div v-access:code="'member:menu:list'" class="flex flex-wrap items-center gap-2">
        <ListCreateButton v-access:code="'member:menu:manage'" @click="edit()">
          {{ $t('operations.common.add') }}
        </ListCreateButton>
      </div></template
    >
    <template #batch>
      <div v-access:code="'member:menu:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="member:menu:manage"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="member:menu:manage"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        /></div
    ></template>
    <div v-access:code="'member:menu:list'">
      <a-table
        main-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="filteredList"
        :loading="loading"
        :pagination="false"
        :row-selection="batchRowSelection"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <SiblingOrder
            v-if="column.key === 'siblingOrder'"
            :id="record.id"
            :order="siblingOrder"
          />
          <template v-else-if="column.dataIndex === 'menuType'">
            {{
              record.menuType === 'link'
                ? $t('operations.member.link')
                : $t('operations.member.internalMenu')
            }}
          </template>
          <template v-else-if="column.dataIndex === 'external'">
            {{ record.external ? $t('operations.common.yes') : $t('operations.common.no') }}
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'member:menu:manage'"
              :checked="record.status === 1"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'edit',
                label: $t('operations.common.edit'),
                access: 'member:menu:manage',
                run: () => edit(record),
              },
              {
                key: 'remove',
                label: $t('operations.common.delete'),
                access: 'member:menu:manage',
                danger: true,
                run: () => remove(record),
              },
            ]"
          />
        </template>
      </a-table>

      <FormDrawer
        v-model:open="open"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.member.editMenu') : $t('operations.member.addMenu')"
        @ok="save"
        icon="lucide:panels-top-left"
      >
        <a-form layout="vertical" :model="form">
          <FormSection :title="$t('formLayout.basic')" icon="lucide:panel-top">
            <a-form-item :label="$t('operations.member.parentMenu')" data-field="pid">
              <a-select v-model:value="form.pid">
                <a-select-option value="0">{{ $t('operations.member.rootMenu') }}</a-select-option
                ><a-select-option v-for="item in parentOptions" :key="item.id" :value="item.id">
                  {{ item.name }}
                </a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item :label="$t('operations.member.menuName')" required data-field="name">
              <a-input v-model:value="form.name" />
            </a-form-item>
            <a-form-item :label="$t('operations.member.path')" required data-field="path">
              <a-input v-model:value="form.path" />
            </a-form-item>
            <a-form-item :label="$t('operations.member.icon')" data-field="icon">
              <a-input v-model:value="form.icon" />
            </a-form-item>
          </FormSection>
          <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
            <a-form-item :label="$t('operations.member.menuType')" data-field="menuType">
              <a-radio-group v-model:value="form.menuType">
                <a-radio value="menu">{{ $t('operations.member.internalMenu') }}</a-radio
                ><a-radio value="link">{{ $t('operations.member.link') }}</a-radio>
              </a-radio-group>
            </a-form-item>
            <a-form-item :label="$t('operations.member.external')" data-field="external">
              <a-switch v-model:checked="form.external" />
            </a-form-item>
            <a-form-item :label="$t('operations.common.status')" data-field="status">
              <DictSelect
                v-model:value="form.status"
                type="sys_common_status"
                value-type="number"
              />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.common.remark')"
              data-field="remark"
            >
              <a-textarea v-model:value="form.remark" />
            </a-form-item>
          </FormSection>
        </a-form>
      </FormDrawer>
    </div>
  </BusinessDataView>
</template>
