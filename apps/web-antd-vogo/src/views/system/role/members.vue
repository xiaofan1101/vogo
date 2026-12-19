<script lang="ts" setup>
import type { RoleApi } from '#/api/system/role';
import type { UserApi } from '#/api/system/user';

import { computed, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import { addRoleMembersApi, removeRoleMembersApi } from '#/api/system/role';
import { getUserListApi } from '#/api/system/user';
import DictTag from '#/components/dict-tag.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import UserSelect from '#/components/user-select.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { StepUpInterrupted } from '#/utils/response-error-code';

defineOptions({ name: 'RoleMembers' });

const props = defineProps<{
  role?: Pick<RoleApi.Item, 'id' | 'name'>;
}>();

const open = defineModel<boolean>('open', { default: false });

const PAGE_SIZE = 10;
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['system:role:edit']));
const loading = ref(false);
const adding = ref(false);
const members = ref<UserApi.Item[]>([]);
const keyword = ref('');
const selected = ref<string | string[] | undefined>();
const pagination = reactive({ current: 1, pageSize: PAGE_SIZE, total: 0 });

const selectedUserIds = computed(() => {
  if (!selected.value) return [];
  return Array.isArray(selected.value) ? selected.value : [selected.value];
});

const columns = computed(() => [
  { dataIndex: 'username', title: $t('system.texts.username'), width: LIST_WIDTH.username },
  { dataIndex: 'realName', title: $t('system.texts.name'), width: LIST_WIDTH.personName },
  { dataIndex: 'deptName', title: $t('system.texts.department'), width: LIST_WIDTH.deptName },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  ...(canManage.value ? [createActionColumn(1, 110)] : []),
]);

function removeSelected() {
  if (!props.role || !canManage.value) return;
  const id = props.role.id;
  return handleBatchAction((ids) => removeRoleMembersApi(id, ids));
}
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchAction,
  selectedRows: batchRows,
} = useTableBatchSelection<UserApi.Item>({
  onSuccess: () => loadMembers(),
});
const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => keyword.value.trim(),
  load: loadMembers,
  pagination,
  clearSelection: clearBatchSelection,
});
async function loadMembers() {
  if (!props.role) return;
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const data = await getUserListApi({
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      roleId: props.role.id,
      username: applied.value || undefined,
    });
    if (!sortRequest.accept()) return;
    members.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? PAGE_SIZE;
  loadMembers();
}

async function handleAdd() {
  if (!props.role || selectedUserIds.value.length === 0) return;
  adding.value = true;
  try {
    await addRoleMembersApi(props.role.id, selectedUserIds.value);
    message.success($t('system.texts.operationSuccessful'));
    selected.value = undefined;
    await refresh();
  } finally {
    adding.value = false;
  }
}

function handleRemove(member: UserApi.Item) {
  const role = props.role;
  if (!role) return;
  Modal.confirm({
    content: $t('system.texts.removeRoleMemberArg0', { arg0: member.realName || member.username }),
    title: $t('system.texts.removeRoleMember'),
    async onOk() {
      try {
        await removeRoleMembersApi(role.id, [member.id]);
        message.success($t('system.texts.operationSuccessful'));
        await refresh();
      } catch (error) {
        if (!(error instanceof StepUpInterrupted)) throw error;
      }
    },
  });
}

watch([open, () => props.role?.id], ([isOpen]) => {
  sorting.reset(true);
  if (!isOpen) return;
  keyword.value = '';
  selected.value = undefined;
  void handleSearch();
});
</script>

<template>
  <a-drawer
    v-model:open="open"
    :title="$t('system.texts.roleMembersArg0', { arg0: role?.name ?? '' })"
    :width="720"
  >
    <div v-if="canManage" class="role-members-add" data-test="add-members">
      <UserSelect
        v-model:value="selected"
        class="role-members-picker"
        mode="multiple"
        :placeholder="$t('system.texts.selectUsersToAdd')"
      />
      <a-button
        type="primary"
        :disabled="selectedUserIds.length === 0"
        :loading="adding"
        @click="handleAdd"
      >
        {{ $t('system.texts.addToRole') }}
      </a-button>
    </div>
    <a-input-search
      v-model:value="keyword"
      class="mb-3"
      allow-clear
      :placeholder="$t('system.texts.enterAUsername')"
      @search="handleSearch"
    />
    <TableBatchActions
      v-if="canManage"
      class="mb-3"
      :busy="loading"
      :selected-count="batchIds.length"
      :loading-action="batchLoading"
      @clear="clearBatchSelection"
      :actions="[
        {
          key: 'remove',
          label: $t('system.texts.removeRoleMember'),
          danger: true,
          confirm: $t('system.texts.removeRoleMemberArg0', {
            arg0: batchRows.map((row) => row.realName || row.username).join(', '),
          }),
          run: removeSelected,
        },
      ]"
    />
    <a-table
      :sorting="sorting"
      sort-resource="user"
      :sort-fields="['username']"
      :row-selection="canManage ? batchSelection : undefined"
      :columns="columns"
      :data-source="members"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 640 }"
      row-key="id"
      size="small"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <DictTag type="sys_common_status" :value="record.status" />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleRemove',
              label: $t('system.texts.removeFromRole'),
              danger: true,
              testId: 'remove-member',
              run: () => handleRemove(record as UserApi.Item),
            },
          ]"
        />
      </template>
    </a-table>
  </a-drawer>
</template>

<style scoped>
.role-members-add {
  display: flex;
  gap: 8px;
  margin-bottom: 16px;
}

.role-members-picker {
  flex: 1;
  min-width: 0;
}
</style>
