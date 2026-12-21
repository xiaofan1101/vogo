<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { SafeMarkdownBody } from '@vben/common-ui';

import { message, Modal } from 'ant-design-vue';

import {
  createMemberNoticeApi,
  deleteMemberNoticeApi,
  getMemberGroupListApi,
  getMemberListApi,
  getMemberNoticeListApi,
  getMemberNoticeRecipientsApi,
  setMemberNoticeStatusApi,
  updateMemberNoticeApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableExportScope from '#/components/table-export-scope.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { referenceOptionsResolver } from '#/composables/use-reference-labels';
import { useRemoteOptions } from '#/composables/use-remote-options';
import {
  useTableBatchSelection,
  useTableExportSelection,
} from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

defineOptions({ name: 'TenantMemberNotice' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberNotice', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const previewOpen = ref(false);
const recipientCount = useListTotal();
const recipientPage = ref(1);
const recipientPageSize = ref(10);
let recipientRequest = 0;
const recipientsOpen = ref(false);
const rows = ref<MemberApi.NoticeItem[]>([]);
const groups = ref<MemberApi.GroupItem[]>([]);
const recipients = ref<MemberApi.NoticeRecipientItem[]>([]);
const recipientSelection = useTableExportSelection(() =>
  recipients.value.map((row) => row.memberId),
);
const recipientTotal = ref(0);
const recipientNoticeId = ref('');
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const search = reactive({
  keyword: '',
  status: undefined as number | undefined,
  targetType: undefined as string | undefined,
});
const form = reactive({
  content: '',
  id: undefined as string | undefined,
  remark: '',
  status: 2,
  targetIds: [] as string[],
  targetType: 'all' as 'all' | 'groups' | 'members',
  title: '',
});
const { hasAccessByCodes } = useAccess();
// 发布、撤回和修改已发布的通知都要求“发布会员通知”权限：没有权限时状态不可改，已发布的通知不能编辑。
const canPublish = computed(() => hasAccessByCodes(['member:notice:publish']));
// 指定会员时先列前 100 个，输入关键字再到后端搜：会员多于 100 个时后面的也能选到。
const memberSearch = useRemoteOptions(async (keyword) => {
  const data = await getMemberListApi({
    keyword: keyword || undefined,
    page: 1,
    pageSize: 100,
    status: 1,
  });
  return data.items.map((item) => ({ label: `${item.username} (${item.userId})`, value: item.id }));
}, referenceOptionsResolver('tenant_member'));
const targetOptions = computed(() =>
  form.targetType === 'groups'
    ? groups.value.map((item) => ({ label: item.name, value: item.id }))
    : memberSearch.optionsWith(form.targetIds),
);
function searchTargets(keyword: string) {
  if (form.targetType === 'members') void memberSearch.search(keyword);
}
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'title',
    ellipsis: true,
    title: $t('operations.member.noticeTitleField'),
    width: 260,
  },
  { dataIndex: 'targetType', title: $t('operations.member.targetType'), width: 120 },
  {
    dataIndex: 'recipientCount',
    align: 'right' as const,
    title: $t('operations.member.recipientCount'),
    width: 120,
  },
  {
    dataIndex: 'readCount',
    align: 'right' as const,
    title: $t('operations.member.readCount'),
    width: 120,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'publishedAt',
    title: $t('operations.member.publishedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn('more'),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchAction,
  allSelected,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<MemberApi.NoticeItem>({
  deleteRequest: deleteMemberNoticeApi,
  onSuccess: loadData,
});
const batchActions = computed(() =>
  canPublish.value
    ? [
        {
          key: 'withdraw',
          label: $t('operations.common.batchWithdraw'),
          danger: true,
          disabled: !allSelected((row) => row.status === 1),
          run: () => handleBatchAction((ids) => setMemberNoticeStatusApi(ids, 2)),
        },
      ]
    : [],
);

const recipientColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    title: $t('operations.member.username'),
    width: LIST_WIDTH.account,
  },
  { dataIndex: 'memberId', title: $t('operations.member.memberId'), width: LIST_WIDTH.id },
  { dataIndex: 'isRead', title: $t('operations.member.readStatus'), width: 120 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'readAt',
    title: $t('operations.member.readAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.member.sentAt'),
    width: LIST_WIDTH.dateTime,
  },
]);

async function loadOptions() {
  const [groupData] = await Promise.all([
    getMemberGroupListApi({ page: 1, pageSize: 100, status: 1 }),
    memberSearch.search(),
  ]);
  groups.value = groupData.items;
}

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      ...applied.value.search,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberNoticeListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('member_notice', listParams, data);

    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function edit(record?: MemberApi.NoticeItem) {
  Object.assign(
    form,
    record
      ? { ...record, targetIds: [...record.targetIds] }
      : {
          content: '',
          id: undefined,
          remark: '',
          status: 2,
          targetIds: [],
          targetType: 'all',
          title: '',
        },
  );
  open.value = true;
  // 编辑时选中的会员可能不在下拉第一页：补上名称，不只显示编号。
  if (form.targetType === 'members') void memberSearch.resolve(form.targetIds);
}

async function save() {
  if (
    !form.title.trim() ||
    !form.content.trim() ||
    (form.targetType !== 'all' && form.targetIds.length === 0)
  ) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = {
      ...form,
      targetIds: form.targetType === 'all' ? [] : form.targetIds,
    };
    await (recordId
      ? updateMemberNoticeApi({ ...writeFields, id: recordId })
      : createMemberNoticeApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    open.value = false;
    await refresh();
  } finally {
    saving.value = false;
  }
}

async function changeStatus(record: MemberApi.NoticeItem, status: number) {
  await setMemberNoticeStatusApi([record.id], status);
  message.success($t('operations.common.operationSuccess'));
  await refresh();
}

function remove(record: MemberApi.NoticeItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.member.deleteNoticeConfirm', { title: record.title }),
    async onOk() {
      await deleteMemberNoticeApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      await loadData();
    },
  });
}

function showPreview(record: MemberApi.NoticeItem) {
  Object.assign(form, { ...record, targetIds: [...record.targetIds] });
  previewOpen.value = true;
}

async function loadRecipients(page = 1, pageSize = recipientPageSize.value) {
  const seq = ++recipientRequest;
  const params = {
    noticeId: recipientNoticeId.value,
    page,
    pageSize,
  };
  const data = await getMemberNoticeRecipientsApi(params);
  if (seq !== recipientRequest) return false;
  recipientPage.value = page;
  recipientPageSize.value = pageSize;
  recipients.value = data.items;
  recipientTotal.value = data.total;
  recipientCount.update(data, (options) =>
    getMemberNoticeRecipientsApi({ ...params, exactTotal: true }, options),
  );
  return true;
}

async function showRecipients(record: MemberApi.NoticeItem) {
  recipientSelection.clearSelection();
  recipientNoticeId.value = record.id;
  if (await loadRecipients()) recipientsOpen.value = true;
}

onMounted(async () => {
  await Promise.all([loadData(), loadOptions()]);
});

const initialListSearch = { ...search };
const {
  sorting,
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  filters: () => ({ search, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});
function handleListReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  Object.assign(search, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:notice');
function moreActions(record: MemberApi.NoticeItem) {
  return [
    {
      key: 'edit',
      access: 'member:notice:edit',
      label: $t('operations.common.edit'),
      run: () => edit(record),
      visible: Boolean(record.status !== 1 || canPublish.value),
    },
    {
      key: 'publish',
      access: 'member:notice:publish',
      label:
        record.status === 1 ? $t('operations.member.unpublish') : $t('operations.member.publish'),
      run: () => changeStatus(record, record.status === 1 ? 2 : 1),
    },
    {
      key: 'delete',
      access: 'member:notice:delete',
      label: $t('operations.common.delete'),
      run: () => remove(record),
      danger: true,
    },
  ];
}
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('operations.member.noticeManagementTitle')"
    resource="member:notice"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
  >
    <template #search>
      <a-form
        v-access:code="'member:notice:list'"
        layout="inline"
        @submit.prevent="handleListSearch"
      >
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input v-model:value="search.keyword" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('operations.member.targetType')">
          <a-select
            v-model:value="search.targetType"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 140px"
          >
            <a-select-option value="all">{{ $t('operations.member.targetAll') }}</a-select-option>
            <a-select-option value="groups">
              {{ $t('operations.member.targetGroups') }}
            </a-select-option>
            <a-select-option value="members">
              {{ $t('operations.member.targetMembers') }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <a-select
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
          >
            <a-select-option :value="1">{{ $t('operations.member.published') }}</a-select-option>
            <a-select-option :value="2">{{ $t('operations.member.draft') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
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
      <div v-access:code="'member:notice:list'" class="flex flex-wrap items-center gap-2">
        <ListCreateButton v-access:code="'member:notice:add'" @click="edit()">
          {{ $t('operations.common.add') }}
        </ListCreateButton>
      </div></template
    >
    <template #batch>
      <div v-access:code="'member:notice:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          delete-access-code="member:notice:delete"
          :busy="loading"
          :actions="batchActions"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
        /></div
    ></template>
    <div v-access:code="'member:notice:list'">
      <a-table
        :sorting="sorting"
        sort-resource="memberNotice"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        :row-selection="batchRowSelection"
        row-key="id"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current ?? 1;
            pagination.pageSize = page.pageSize ?? pagination.pageSize;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'targetType'">
            {{ $t(`operations.member.target_${record.targetType}`) }}
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'default'">
              {{
                record.status === 1
                  ? $t('operations.member.published')
                  : $t('operations.member.draft')
              }}
            </a-tag>
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'showPreview',
                label: $t('operations.common.preview'),
                run: () => showPreview(record),
              },
              {
                key: 'showRecipients',
                label: $t('operations.member.recipients'),
                run: () => showRecipients(record),
              },
              ...moreActions(record as MemberApi.NoticeItem),
            ]"
          />
        </template>
      </a-table>

      <FormDrawer
        v-model:open="open"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.member.editNotice') : $t('operations.member.addNotice')"
        @ok="save"
        icon="lucide:megaphone"
      >
        <a-form layout="vertical" :model="form">
          <FormSection>
            <a-form-item
              :label="$t('operations.member.noticeTitleField')"
              required
              data-field="title"
            >
              <a-input v-model:value="form.title" />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.member.targetType')"
              required
              data-field="targetType"
            >
              <a-radio-group v-model:value="form.targetType" @change="form.targetIds = []">
                <a-radio value="all">{{ $t('operations.member.targetAll') }}</a-radio>
                <a-radio value="groups">{{ $t('operations.member.targetGroups') }}</a-radio>
                <a-radio value="members">
                  {{ $t('operations.member.targetMembers') }}
                </a-radio>
              </a-radio-group>
            </a-form-item>
            <a-form-item
              class="field-wide"
              v-if="form.targetType !== 'all'"
              :label="$t('operations.member.targets')"
              required
              data-field="targetIds"
            >
              <a-select
                v-model:value="form.targetIds"
                :filter-option="form.targetType === 'members' ? false : undefined"
                :loading="form.targetType === 'members' && memberSearch.loading.value"
                :options="targetOptions"
                mode="multiple"
                option-filter-prop="label"
                @search="searchTargets"
              />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.member.markdownContent')"
              required
              data-field="content"
            >
              <a-textarea v-model:value="form.content" :rows="12" />
            </a-form-item>
            <a-form-item :label="$t('operations.common.status')" data-field="status">
              <a-select v-model:value="form.status" :disabled="!canPublish">
                <a-select-option :value="2">{{ $t('operations.member.draft') }}</a-select-option>
                <a-select-option :value="1">
                  {{ $t('operations.member.published') }}
                </a-select-option>
              </a-select>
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
      <a-modal v-model:open="previewOpen" :footer="null" :title="form.title" :width="760">
        <article class="prose max-w-none">
          <SafeMarkdownBody :content="form.content" />
        </article>
      </a-modal>
      <a-drawer
        v-model:open="recipientsOpen"
        :title="$t('operations.member.recipients')"
        :width="720"
      >
        <TableExportScope :selection="recipientSelection" v-slot="{ rowSelection }">
          <a-table
            :row-selection="rowSelection"
            :scroll="{ x: 'max-content' }"
            :columns="recipientColumns"
            :data-source="recipients"
            :pagination="{
              current: recipientPage,
              pageSize: recipientPageSize,
              total: recipientTotal,
              showTotal: recipientCount.text,
            }"
            row-key="memberId"
            @change="
              (page: TablePaginationConfig) => loadRecipients(page.current ?? 1, page.pageSize)
            "
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'username'">{{
                record.username || '—'
              }}</template>
              <template v-else-if="column.dataIndex === 'isRead'">
                <a-tag :color="record.isRead ? 'green' : 'default'">
                  {{
                    record.isRead ? $t('operations.member.read') : $t('operations.member.unread')
                  }}
                </a-tag>
              </template>
            </template>
          </a-table>
        </TableExportScope>
      </a-drawer>
    </div>
  </BusinessDataView>
</template>
