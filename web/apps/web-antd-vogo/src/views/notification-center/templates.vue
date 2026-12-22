<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MessageTemplate } from '#/api/notification-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  createMessageTemplateApi,
  getMessageTemplatesApi,
  notificationChannels,
  setMessageTemplateStatusApi,
  updateMessageTemplateApi,
} from '#/api/notification-center';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

import TemplatePreview from './template-preview.vue';
defineOptions({ name: 'NotificationTemplates' });
const t = (key: string) => $t(`notification-center.${key}`);
const statusOptions = useDictOptions(() => 'sys_common_status');
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['notification:template:manage']));
const items = ref<MessageTemplate[]>([]);
const loading = ref(false);
const filters = reactive({ keyword: '', status: undefined as number | undefined });
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'name', title: t('templateName'), width: LIST_WIDTH.name },
  { dataIndex: 'code', title: $t('notification-center.templateCode'), width: 200 },
  { title: t('subject'), dataIndex: 'title', ellipsis: true, width: 300 },
  { title: t('channel'), key: 'channels', width: 240 },
  { title: t('status'), key: 'status', width: LIST_WIDTH.status },
  {
    customRender: renderDateTimeCell,
    title: t('updatedAt'),
    dataIndex: 'updatedAt',
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(3),
]);
const open = ref(false);
const saving = ref(false);
const form = ref<MessageTemplate>();
const previewOpen = ref(false);
const previewTemplate = ref<MessageTemplate>();
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchStatus,
} = useTableBatchSelection<MessageTemplate>({
  onSuccess: () => load(),
  statusRequest: (ids, enabled) => setMessageTemplateStatusApi(ids, enabled ? 1 : 2),
});
async function load() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const data = await getMessageTemplatesApi({
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      ...applied.value,
    });
    if (!sortRequest.accept()) return;
    items.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}
const { sorting, applied, refresh, search } = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => filters,
  load,
  pagination,
});
function reset() {
  sorting.reset();
  filters.keyword = '';
  filters.status = undefined;
  search();
}
function edit(item?: MessageTemplate, copy = false) {
  form.value = item
    ? {
        ...item,
        channels: [...item.channels],
        ...(copy ? { id: undefined, code: '', name: `${item.name} ${t('copy')}` } : {}),
      }
    : {
        code: '',
        name: '',
        title: '',
        content: '',
        channels: ['inbox'],
        variables: [],
        status: 1,
        remark: '',
      };
  open.value = true;
}
async function save() {
  if (!form.value) return;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form.value;
    await (recordId
      ? updateMessageTemplateApi({ ...writeFields, id: recordId })
      : createMessageTemplateApi(writeFields));
    message.success(t('saved'));
    open.value = false;
    await refresh();
  } finally {
    saving.value = false;
  }
}
function preview(item: MessageTemplate) {
  previewTemplate.value = item;
  previewOpen.value = true;
}
onMounted(load);
</script>
<template>
  <BusinessDataView :title="t('templatesTitle')" :description="t('templatesHint')">
    <template v-if="canManage" #batch
      ><TableBatchActions
        :busy="loading"
        :selected-count="batchIds.length"
        :loading-action="batchLoading"
        @clear="clearBatchSelection"
        allow-status
        status-access-code="notification:template:manage"
        @enable="handleBatchStatus(true)"
        @disable="handleBatchStatus(false)"
    /></template>
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input
            v-model:value="filters.keyword"
            allow-clear
            :placeholder="t('searchTemplates')"
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <DictSelect
            v-model:value="filters.status"
            allow-clear
            :placeholder="t('status')"
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton v-if="canManage" @click="edit()">
        {{ t('newTemplate') }}
      </ListCreateButton>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="templates"
      :row-selection="canManage ? batchSelection : undefined"
      size="middle"
      row-key="id"
      :loading="loading"
      :columns="columns"
      :data-source="items"
      :pagination="pagination"
      :scroll="{ x: 1200 }"
      @change="
        (page: TablePaginationConfig) => {
          pagination.current = page.current ?? 1;
          pagination.pageSize = page.pageSize ?? pagination.pageSize;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'channels'">
          <TableCellTags :items="record.channels?.map(t)" />
        </template>
        <template v-else-if="column.key === 'status'">
          <DictTag type="sys_common_status" :value="record.status" />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'preview', label: t('preview'), run: () => preview(record) },
            { key: 'edit', label: t('edit'), visible: Boolean(canManage), run: () => edit(record) },
            {
              key: 'copy',
              label: t('copy'),
              visible: Boolean(canManage),
              run: () => edit(record, true),
            },
          ]"
        />
      </template>
    </a-table>
    <FormDrawer
      v-model:open="open"
      :title="form?.id ? t('editTemplate') : t('newTemplate')"
      :confirm-loading="saving"
      @ok="save"
      @after-close="form = undefined"
      icon="lucide:file-pen-line"
    >
      <a-form v-if="form" layout="vertical">
        <FormSection :title="$t('formLayout.basic')" icon="lucide:file-text">
          <a-form-item :label="t('templateName')" required>
            <a-input v-model:value="form.name" :maxlength="100" />
          </a-form-item>
          <a-form-item :label="t('templateCode')" required>
            <a-input v-model:value="form.code" :maxlength="80" placeholder="ops_notice" />
          </a-form-item>

          <a-form-item class="field-wide" :label="t('subject')" required>
            <a-input v-model:value="form.title" :maxlength="128" />
          </a-form-item>
          <a-form-item class="field-wide" :label="t('content')" required>
            <a-textarea v-model:value="form.content" :rows="5" :maxlength="20000" />
            <span class="text-xs text-muted-foreground">
              {{ $t('notification-center.variableHint', { placeholder: '${name}' }) }}
            </span>
          </a-form-item>
        </FormSection>
        <FormSection :title="$t('formLayout.delivery')" icon="lucide:send">
          <a-form-item class="field-wide" :label="t('channel')">
            <a-checkbox-group
              v-model:value="form.channels"
              :options="
                notificationChannels.map((value) => ({
                  value,
                  label: t(value),
                  disabled: value === 'inbox',
                }))
              "
            />
          </a-form-item>
          <a-form-item :label="t('status')">
            <a-radio-group v-model:value="form.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item class="field-wide" :label="t('remark')">
            <a-textarea v-model:value="form.remark" :maxlength="500" :rows="2" />
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
    <TemplatePreview v-model:open="previewOpen" :template="previewTemplate" />
  </BusinessDataView>
</template>
