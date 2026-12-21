<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { SmsApi } from '#/api/notification-center/sms';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  createSmsTemplateApi,
  deleteSmsTemplateApi,
  getSmsTemplateListApi,
  previewSmsApi,
  sendSmsApi,
  setSmsTemplateStatusApi,
  updateSmsTemplateApi,
} from '#/api/notification-center/sms';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { randomUUID } from '#/utils/random-uuid';

defineOptions({ name: 'SmsTemplate' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('smsTemplate', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'signature', label: $t('operations.sms.signature') },
  { key: 'providerTemplateId', label: $t('operations.sms.providerTemplateId') },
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
const sendOpen = ref(false);
const rows = ref<SmsApi.TemplateItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const search = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive({
  code: '',
  content: '',
  id: undefined as string | undefined,
  name: '',
  providerTemplateId: '',
  remark: '',
  signature: '',
  status: 1,
});
const sendForm = reactive({ phone: '', requestId: '', templateId: '', variablesText: '{}' });
const preview = ref('');
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'code',
    ellipsis: true,
    title: $t('operations.common.code'),
    width: 180,
  },
  { dataIndex: 'name', ellipsis: true, title: $t('operations.sms.templateName'), width: 200 },
  { dataIndex: 'content', ellipsis: true, title: $t('operations.sms.content'), width: 320 },
  { dataIndex: 'signature', ellipsis: true, title: $t('operations.sms.signature'), width: 160 },
  {
    dataIndex: 'providerTemplateId',
    ellipsis: true,
    title: $t('operations.sms.providerTemplateId'),
    width: 200,
  },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn(3, 210),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<SmsApi.TemplateItem>({
  deleteRequest: deleteSmsTemplateApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setSmsTemplateStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const data = await getSmsTemplateListApi({
      ...buildListFilterParams(applied.value.extraFilters),
      ...applied.value.search,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (!sortRequest.accept()) return;
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function edit(record?: SmsApi.TemplateItem) {
  Object.assign(
    form,
    record
      ? { ...record }
      : {
          code: '',
          content: '',
          id: undefined,
          name: '',
          providerTemplateId: '',
          remark: '',
          signature: '',
          status: 1,
        },
  );
  open.value = true;
}

async function save() {
  if (!form.code.trim() || !form.name.trim() || !form.content.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form;
    await (recordId
      ? updateSmsTemplateApi({ ...writeFields, id: recordId })
      : createSmsTemplateApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    open.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function remove(record: SmsApi.TemplateItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.sms.deleteTemplateConfirm', { name: record.name }),
    async onOk() {
      await deleteSmsTemplateApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      await loadData();
    },
  });
}
async function toggle(record: SmsApi.TemplateItem, checked: boolean) {
  await setSmsTemplateStatusApi([record.id], checked ? 1 : 2);
  await loadData();
}
function prepareSend(record: SmsApi.TemplateItem) {
  Object.assign(sendForm, {
    phone: '',
    requestId: randomUUID(),
    templateId: record.id,
    variablesText: '{}',
  });
  preview.value = '';
  sendOpen.value = true;
}
function parseVariables() {
  try {
    return JSON.parse(sendForm.variablesText || '{}') as Record<string, string>;
  } catch {
    message.warning($t('operations.sms.invalidVariables'));
    return undefined;
  }
}
async function previewMessage() {
  const variables = parseVariables();
  if (!variables) return;
  const data = await previewSmsApi(sendForm.templateId, variables);
  preview.value = data.content;
}
async function sendMessage() {
  const variables = parseVariables();
  if (!variables || !sendForm.phone.trim()) return;
  const result = await sendSmsApi(
    sendForm.templateId,
    sendForm.requestId,
    sendForm.phone.trim(),
    variables,
  );
  message.success(
    $t('operations.sms.sendAccepted', { status: $t(`operations.sms.statuses.${result.status}`) }),
  );
  sendOpen.value = false;
}

onMounted(loadData);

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

useFieldAccess('sms:template');
</script>

<template>
  <BusinessDataView
    :title="$t('operations.sms.templateTitle')"
    resource="sms:template"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
  >
    <template #search>
      <a-form
        v-access:code="'sms:template:list'"
        layout="inline"
        @submit.prevent="handleListSearch"
      >
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input v-model:value="search.keyword" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <DictSelect
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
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
      <div v-access:code="'sms:template:list'" class="flex flex-wrap items-center gap-2">
        <ListCreateButton v-access:code="'sms:template:manage'" @click="edit()">
          {{ $t('operations.common.add') }}
        </ListCreateButton>
      </div></template
    >
    <template #batch>
      <div v-access:code="'sms:template:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="sms:template:manage"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="sms:template:manage"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        /></div
    ></template>
    <div v-access:code="'sms:template:list'">
      <a-table
        :sorting="sorting"
        sort-resource="smsTemplate"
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
          <template v-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'sms:template:manage'"
              :checked="record.status === 1"
              :request="(checked: boolean) => toggle(record, checked)"
            />
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'prepareSend',
                label: $t('operations.sms.previewSend'),
                access: 'sms:send',
                run: () => prepareSend(record),
              },
              {
                key: 'edit',
                label: $t('operations.common.edit'),
                access: 'sms:template:manage',
                run: () => edit(record),
              },
              {
                key: 'remove',
                label: $t('operations.common.delete'),
                access: 'sms:template:manage',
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
        :title="form.id ? $t('operations.sms.editTemplate') : $t('operations.sms.addTemplate')"
        @ok="save"
        icon="lucide:message-square-text"
      >
        <a-form layout="vertical">
          <FormSection>
            <a-form-item :label="$t('operations.common.code')" required>
              <a-input v-model:value="form.code" />
            </a-form-item>
            <a-form-item :label="$t('operations.sms.templateName')" required>
              <a-input v-model:value="form.name" />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :extra="$t('operations.sms.contentProviderHint')"
              :label="$t('operations.sms.content')"
              required
            >
              <a-textarea
                v-model:value="form.content"
                :placeholder="$t('operations.sms.placeholderHint')"
                :rows="6"
              />
            </a-form-item>
            <a-form-item
              :extra="$t('operations.sms.providerTemplateIdHint')"
              :label="$t('operations.sms.providerTemplateId')"
            >
              <a-input v-model:value="form.providerTemplateId" />
            </a-form-item>
            <a-form-item
              :extra="$t('operations.sms.signatureHint')"
              :label="$t('operations.sms.signature')"
            >
              <a-input v-model:value="form.signature" />
            </a-form-item>
            <a-form-item :label="$t('operations.common.status')">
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
      <a-modal
        centered
        v-model:open="sendOpen"
        :title="$t('operations.sms.previewSend')"
        @ok="sendMessage"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('operations.sms.phone')" required>
            <a-input v-model:value="sendForm.phone" />
          </a-form-item>
          <a-form-item :label="$t('operations.sms.variablesJson')">
            <a-textarea v-model:value="sendForm.variablesText" :rows="6" />
          </a-form-item>
          <a-button class="mb-3" @click="previewMessage">
            {{ $t('operations.common.preview') }}
          </a-button>
          <a-alert v-if="preview" :message="preview" type="info" />
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
