<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteMemberMenuApi,
  getMemberMenuListApi,
  type MemberApi,
  saveMemberMenuApi,
  setMemberMenuStatusApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

defineOptions({ name: 'TenantMemberMenu' });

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
  sort: 0,
  status: 1,
});
const parentOptions = computed(() => rows.value.filter((item) => item.id !== form.id));
const columns = computed(() => [
  { dataIndex: 'name', title: $t('operations.member.menuName'), width: 220 },
  { dataIndex: 'path', title: $t('operations.member.path'), width: 220 },
  { dataIndex: 'menuType', title: $t('operations.member.menuType'), width: 100 },
  { dataIndex: 'external', title: $t('operations.member.external'), width: 100 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('operations.common.sort'), width: 80 },
  ...createAuditColumns(),
  { key: 'action', title: $t('operations.common.actions'), width: 160 },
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

function handleDataViewChange() {
  clearBatchSelection();
}

async function loadData() {
  loading.value = true;
  try {
    rows.value = (await getMemberMenuListApi()).items;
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
      ? { ...record }
      : {
          external: false,
          icon: '',
          id: undefined,
          menuType: 'menu',
          name: '',
          path: '',
          pid: '0',
          remark: '',
          sort: 0,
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
    await saveMemberMenuApi(form);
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
      await loadData();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <BusinessDataView
    resource="member:menu"
    :fields="[
      { key: 'name', title: $t('operations.member.menuName') },
      { key: 'path', title: $t('operations.member.path') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <div v-access:code="'member:menu:list'" class="p-4">
      <a-card :title="$t('operations.member.menuTitle')">
        <div class="mb-4 flex justify-end">
          <a-button v-access:code="'member:menu:manage'" type="primary" @click="edit()">
            {{ $t('operations.common.add') }}
          </a-button>
        </div>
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
        />
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="columns"
          :data-source="rows"
          :loading="loading"
          :pagination="false"
          :row-selection="batchRowSelection"
          row-key="id"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'external'">
              {{ record.external ? $t('operations.common.yes') : $t('operations.common.no') }}
            </template>
            <template v-else-if="column.dataIndex === 'status'">
              <TableStatusSwitch
                v-access:code="'member:menu:manage'"
                :checked="record.status === 1"
                :request="(checked: boolean) => changeStatus(record, checked)"
              />
            </template>
            <template v-else-if="column.key === 'action'">
              <a-space>
                <a-button
                  v-access:code="'member:menu:manage'"
                  size="small"
                  type="link"
                  @click="edit(record)"
                >
                  {{ $t('operations.common.edit') }}
</a-button><a-button
                  v-access:code="'member:menu:manage'"
                  danger
                  size="small"
                  type="link"
                  @click="remove(record)"
                >
                  {{ $t('operations.common.delete') }}
                </a-button>
              </a-space>
            </template>
          </template>
        </a-table>
      </a-card>
      <a-modal
        v-model:open="open"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.member.editMenu') : $t('operations.member.addMenu')"
        @ok="save"
      >
        <a-form :label-col="{ span: 6 }" :model="form">
          <a-form-item :label="$t('operations.member.parentMenu')">
            <a-select v-model:value="form.pid">
              <a-select-option value="0">{{ $t('operations.member.rootMenu') }}</a-select-option><a-select-option v-for="item in parentOptions" :key="item.id" :value="item.id">
                {{ item.name }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('operations.member.menuName')" required>
            <a-input v-model:value="form.name" />
          </a-form-item>
          <a-form-item :label="$t('operations.member.path')" required>
            <a-input v-model:value="form.path" />
          </a-form-item>
          <a-form-item :label="$t('operations.member.icon')">
            <a-input v-model:value="form.icon" />
          </a-form-item>
          <a-form-item :label="$t('operations.member.menuType')">
            <a-radio-group v-model:value="form.menuType">
              <a-radio value="menu">{{ $t('operations.member.internalMenu') }}</a-radio><a-radio value="link">{{ $t('operations.member.link') }}</a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item :label="$t('operations.member.external')">
            <a-switch v-model:checked="form.external" />
          </a-form-item>
          <a-form-item :label="$t('operations.common.sort')">
            <a-input-number v-model:value="form.sort" :min="0" />
          </a-form-item>
          <a-form-item :label="$t('operations.common.status')">
            <a-select v-model:value="form.status">
              <a-select-option :value="1">{{ $t('operations.common.enabled') }}</a-select-option><a-select-option :value="2">
                {{ $t('operations.common.disabled') }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('operations.common.remark')">
            <a-textarea v-model:value="form.remark" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
