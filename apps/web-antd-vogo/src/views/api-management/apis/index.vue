<script setup lang="ts">
import type { FormInstance, TablePaginationConfig } from 'ant-design-vue';

import type { APIRegistration, APIScope } from '#/api/open-api';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  createManagedAPIApi,
  deleteManagedAPIApi,
  getAPIDocApi,
  getManagedAPIsApi,
  updateManagedAPIApi,
} from '#/api/open-api';
import BusinessDataView from '#/components/business-data-view.vue';
import DictTag from '#/components/dict-tag.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { validateEditorForm } from '#/utils/validate-editor-form';

import ScopeFields from '../scope-fields.vue';

defineOptions({ name: 'APIRegistry' });
const { hasAccessByCodes } = useAccess();
const t = (key: string) => $t(`api-management.${key}`);
const statusOptions = useDictOptions(() => 'sys_common_status');
const canManage = computed(() => hasAccessByCodes(['open-api:api:manage']));
const canPublish = computed(() => hasAccessByCodes(['open-api:api:publish']));
const apis = ref<APIRegistration[]>([]);
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const keyword = ref('');
const statusFilter = ref<number>();
const pagination = reactive({ current: 1, pageSize: 10 });
const scopeDefaults = (): APIScope => ({
  configAppId: '0',
  configEnvironmentId: '0',
  namespaceScopes: [],
  jobId: '0',
});
const form = reactive<APIScope & Partial<APIRegistration>>({ ...scopeDefaults() });
const formRef = ref<FormInstance>();
let loadVersion = 0;

async function load() {
  const version = ++loadVersion;
  loading.value = true;
  try {
    const result = await getManagedAPIsApi();
    if (version === loadVersion) apis.value = result.items;
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}
const { applied, refresh, apply, sorting } = useListQuery({
  clearSelection: () => clearSelection(),
  filters: () => ({ keyword: keyword.value, statusFilter: statusFilter.value }),
  load,
  pagination,
});
// 接口目录只有几个，一次取全，在本地筛选。
const rows = computed(() =>
  apis.value.filter((row) => {
    const text = [row.name, row.code, row.path].join(' ').toLowerCase();
    const status = row.registered ? row.status : 0;
    return (
      text.includes(applied.value.keyword.trim().toLowerCase()) &&
      (applied.value.statusFilter === undefined || status === applied.value.statusFilter)
    );
  }),
);
const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'name', title: t('api'), width: 240 },
  { dataIndex: 'code', title: $t('operations.common.code'), width: 220 },
  { dataIndex: 'method', title: $t('operations.monitor.method'), width: 120 },
  { dataIndex: 'path', title: $t('listFilter.fields.path'), width: 320 },
  { title: t('service'), key: 'service', width: 140 },
  { title: t('accessMode'), key: 'authMode', width: 130 },
  { title: t('developerVisible'), key: 'developerVisible', width: 140 },
  { title: t('status'), key: 'status', width: 120 },
  createActionColumn(3),
]);
// 行键是接口编码，提交时取已注册记录的 ID；未注册的接口不能勾选。
const { clearSelection, handleBatchAction, loadingAction, rowSelection, selectedRows } =
  useTableBatchSelection<APIRegistration>({
    getCheckboxProps: (row) => ({ disabled: !row.registered }),
    onSuccess: load,
  });
const batchActions = computed(() =>
  canManage.value
    ? [
        {
          key: 'remove',
          label: t('batchUnregister'),
          danger: true,
          confirm: $t('api-management.batchUnregisterConfirm', {
            count: selectedRows.value.length,
          }),
          run: () =>
            handleBatchAction(() => deleteManagedAPIApi(selectedRows.value.map((row) => row.id))),
        },
      ]
    : [],
);
const rules = { required: true, message: t('required') };
const availableAPIs = computed(() =>
  apis.value
    .filter((api) => !api.registered || api.code === form.code)
    .map((api) => ({ label: `${api.name} · ${api.method} ${api.path}`, value: api.code })),
);
function pickCode(code: string) {
  const item = apis.value.find((api) => api.code === code);
  if (item) {
    form.name = item.nameZh;
    form.nameEn = item.nameEn;
  }
}
// 编辑已注册的接口带出整条记录；从未注册的接口新增时只带编码和名称。
function edit(record?: APIRegistration) {
  let source: Partial<APIRegistration> = {};
  if (record?.registered) source = { ...record, name: record.nameZh };
  else if (record) source = { code: record.code, name: record.nameZh, nameEn: record.nameEn };
  Object.assign(
    form,
    {
      ...scopeDefaults(),
      configAppName: '',
      configEnvironmentName: '',
      jobName: '',
      id: '0',
      code: undefined,
      name: '',
      nameEn: '',
      authMode: 'token',
      status: 2,
      developerVisible: false,
      remark: '',
    },
    source,
  );
  open.value = true;
}
async function save() {
  if (!(await validateEditorForm(formRef.value))) return;
  if (form.authMode === 'public' && form.status === 1) {
    Modal.confirm({
      title: t('publicConfirmTitle'),
      content: t('publicConfirmBody'),
      okText: t('publish'),
      onOk: performSave,
    });
  } else await performSave();
}
async function performSave() {
  saving.value = true;
  try {
    const { id: recordId, ...fields } = form;
    await (recordId && recordId !== '0'
      ? updateManagedAPIApi({ ...fields, id: recordId })
      : createManagedAPIApi(fields));
    open.value = false;
    message.success(t('saved'));
    await load();
  } finally {
    saving.value = false;
  }
}
function remove(record: APIRegistration) {
  Modal.confirm({
    title: t('unregisterTitle'),
    content: t('revokeHelp'),
    okButtonProps: { danger: true },
    onOk: async () => {
      await deleteManagedAPIApi([record.id]);
      clearSelection();
      message.success(t('saved'));
      await refresh();
    },
  });
}
const detail = ref<APIRegistration>();
const docMarkdown = ref('');
// 详情里附上接口文档（与开发者中心看到的是同一份，按界面语言选中文或英文）。
watch(detail, async (api) => {
  docMarkdown.value = '';
  if (!api) return;
  const { markdown } = await getAPIDocApi(api.code);
  if (detail.value?.code === api.code) docMarkdown.value = markdown;
});
const publicAddress = computed(() =>
  detail.value
    ? `${window.location.origin}${detail.value.path}?publicKey=${detail.value.publicKey}`
    : '',
);
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value);
    message.success(t('copied'));
  } catch {
    message.warning(t('copyManually'));
  }
}
function reset() {
  keyword.value = '';
  statusFilter.value = undefined;
  sorting.reset();
  apply();
}
onMounted(load);
</script>
<template>
  <BusinessDataView :description="t('apisDescription')" :title="t('apis')">
    <template #extra>
      <ListCreateButton v-if="canManage" @click="edit()">{{ t('registerAPI') }}</ListCreateButton>
    </template>
    <template v-if="canManage" #batch>
      <TableBatchActions
        :actions="batchActions"
        :busy="loading"
        :loading-action="loadingAction"
        :selected-count="selectedRows.length"
        @clear="clearSelection"
      />
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="apply">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="keyword"
            allow-clear
            :placeholder="t('search')"
            style="width: 260px"
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-select
            v-model:value="statusFilter"
            allow-clear
            :placeholder="t('allStatus')"
            style="width: 150px"
            :options="[
              { label: t('enabled'), value: 1 },
              { label: t('disabled'), value: 2 },
              { label: t('unregistered'), value: 0 },
            ]"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-alert class="mb-4" type="info" show-icon :message="t('defaultDeny')" />
    <a-table
      :sorting="sorting"
      :local-sort="['code', 'path']"
      :row-selection="canManage ? rowSelection : undefined"
      :loading="loading"
      :columns="columns"
      :data-source="rows"
      row-key="code"
      :scroll="{ x: 1000 }"
      :pagination="{ current: pagination.current, pageSize: pagination.pageSize }"
      @change="
        (page: TablePaginationConfig) => {
          pagination.current = page.current ?? 1;
          pagination.pageSize = page.pageSize ?? pagination.pageSize;
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'service'">{{
          record.serviceName || record.service
        }}</template>
        <template v-else-if="column.dataIndex === 'method'">
          <a-tag color="blue">{{ record.method }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'path'">
          <code class="block truncate" dir="ltr" :title="record.path">{{ record.path }}</code>
        </template>
        <template v-else-if="column.key === 'authMode'">
          <a-tag v-if="record.registered" :color="record.authMode === 'public' ? 'orange' : 'blue'">
            {{ t(record.authMode === 'public' ? 'public' : 'tokenAuth') }}
          </a-tag>
          <span v-else>—</span>
        </template>
        <template v-else-if="column.key === 'developerVisible'">
          <a-tag v-if="record.registered && record.developerVisible" color="green">
            {{ t('developerVisibleYes') }}
          </a-tag>
          <span v-else>—</span>
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag v-if="!record.registered">{{ t('unregistered') }}</a-tag>
          <DictTag v-else type="sys_common_status" :value="record.status" />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'detail', label: t('details'), run: () => (detail = record as APIRegistration) },
            {
              key: 'edit',
              label: t(record.registered ? 'edit' : 'register'),
              visible: canManage,
              run: () => edit(record as APIRegistration),
            },
            {
              key: 'remove',
              label: t('unregister'),
              visible: canManage && record.registered,
              danger: true,
              run: () => remove(record as APIRegistration),
            },
          ]"
        />
      </template>
    </a-table>
    <FormDrawer
      v-model:open="open"
      :title="t('registrationSettings')"
      :confirm-loading="saving"
      icon="lucide:blocks"
      @ok="save"
    >
      <a-form ref="formRef" scroll-to-first-error :model="form" layout="vertical">
        <FormSection>
          <a-form-item
            :label="t('codeDirectory')"
            name="code"
            :rules="[rules]"
            :extra="t('codeDirectoryHelp')"
          >
            <a-select
              v-model:value="form.code"
              :disabled="form.id !== '0'"
              show-search
              option-filter-prop="label"
              :options="availableAPIs"
              @change="pickCode($event as string)"
            />
          </a-form-item>
          <a-form-item :label="t('name')" name="name" :rules="[rules]">
            <a-input v-model:value="form.name" :maxlength="100" />
          </a-form-item>
          <a-form-item :label="t('englishName')">
            <a-input v-model:value="form.nameEn" :maxlength="150" />
          </a-form-item>
          <a-form-item class="field-wide" :label="t('accessMode')">
            <a-radio-group v-model:value="form.authMode">
              <a-radio-button value="token">{{ t('tokenAuth') }}</a-radio-button>
              <a-radio-button value="public" :disabled="!canPublish">{{
                t('public')
              }}</a-radio-button>
            </a-radio-group>
          </a-form-item>
          <a-form-item
            v-if="form.authMode === 'token'"
            class="field-wide"
            :label="t('developerVisible')"
            :extra="t('developerVisibleHelp')"
          >
            <a-switch v-model:checked="form.developerVisible" />
          </a-form-item>
          <a-alert
            v-if="form.authMode === 'public'"
            class="api-form-alert"
            type="warning"
            show-icon
            :message="t('publicScopeHelp')"
          />
          <ScopeFields
            v-if="form.authMode === 'public'"
            :value="form"
            :names="form"
            :codes="form.code ? [form.code] : []"
            public-mode
            @change="Object.assign(form, $event)"
          />
          <a-form-item :label="t('status')">
            <a-radio-group v-model:value="form.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item class="field-wide" :label="t('remark')">
            <a-textarea v-model:value="form.remark" :maxlength="500" />
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
    <a-drawer
      :open="!!detail"
      width="min(620px, 96vw)"
      :title="detail?.name"
      @close="detail = undefined"
    >
      <template v-if="detail">
        <a-tag color="blue">{{ detail.method }}</a-tag>
        <code class="api-detail-path" dir="ltr">{{ detail.path }}</code>
        <a-divider />
        <p>{{ t('permissionCode') }}</p>
        <code dir="ltr">{{ detail.code }}</code>
        <a-divider />
        <a-alert
          show-icon
          :type="detail.registered ? 'info' : 'warning'"
          :message="t(detail.registered ? 'defaultDeny' : 'notRegisteredHelp')"
        />
        <template v-if="detail.registered && detail.authMode === 'public'">
          <h3 class="api-detail-heading">{{ t('publicAddress') }}</h3>
          <code class="api-detail-path" dir="ltr">{{ publicAddress }}</code>
          <p class="api-subtext">{{ t('publicAddressHelp') }}</p>
          <a-button @click="copy(publicAddress)">{{ t('copy') }}</a-button>
        </template>
        <template v-else>
          <h3 class="api-detail-heading">{{ t('requestHeader') }}</h3>
          <code dir="ltr">Authorization: Bearer &lt;API Token&gt;</code>
        </template>
        <template v-if="detail.code === 'openapi:job:trigger'">
          <h3 class="api-detail-heading">{{ t('requestBody') }}</h3>
          <pre class="api-detail-path" dir="ltr">
{ "requestId": "external-request-001", "params": {} }</pre>
          <p class="api-subtext">{{ t('requestIdHelp') }}</p>
        </template>
        <template v-if="docMarkdown">
          <h3 class="api-detail-heading">{{ t('apiDoc') }}</h3>
          <pre class="api-doc">{{ docMarkdown }}</pre>
        </template>
      </template>
    </a-drawer>
  </BusinessDataView>
</template>
<style scoped>
.api-subtext {
  display: block;
  margin-top: 5px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.api-form-alert {
  margin-bottom: 20px;
}

.api-detail-path {
  display: block;
  line-height: 1.8;
  overflow-wrap: anywhere;
}

.api-doc {
  padding: 12px;
  font-size: 13px;
  line-height: 1.7;
  white-space: pre-wrap;
  background: hsl(var(--muted));
  border-radius: 6px;
}

.api-detail-heading {
  margin: 20px 0 10px;
  font-weight: 600;
}
</style>
