<script setup lang="ts">
import type { FormInstance, TablePaginationConfig } from 'ant-design-vue';
import type { Dayjs } from 'dayjs';

import type { APIOption, APIRegistration, APIScope, APIToken } from '#/api/open-api';

import { computed, onDeactivated, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  createAPITokenApi,
  createManagedAPIApi,
  deleteAPITokenApi,
  deleteManagedAPIApi,
  getAPIBindingOptionsApi,
  getAPITokensApi,
  getManagedAPIsApi,
  rotateAPITokenApi,
  updateAPITokenApi,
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
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { validateEditorForm } from '#/utils/validate-editor-form';

import ScopeFields from './scope-fields.vue';
// 「接口」「令牌」两个菜单共用的页面内容；菜单各自的页面组件（apis/index.vue、tokens/index.vue）传入 mode，
// 标签页缓存按菜单名分别缓存两个页面。
defineOptions({ name: 'OpenAPIManagement' });
const props = defineProps<{ mode: 'apis' | 'tokens' }>();
const { hasAccessByCodes } = useAccess();
const mode = computed(() => props.mode);
const t = (key: string) => $t(`api-management.${key}`);
const statusOptions = useDictOptions(() => 'sys_common_status');
const canManage = computed(() =>
  hasAccessByCodes([`open-api:${mode.value === 'apis' ? 'api' : 'token'}:manage`]),
);
const canPublish = computed(() => hasAccessByCodes(['open-api:api:publish']));
const apis = ref<APIRegistration[]>([]);
const tokens = ref<APIToken[]>([]);
const roles = ref<APIOption[]>([]);
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const secret = ref('');
const keyword = ref('');
const statusFilter = ref<number>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
const scopeDefaults = (): APIScope => ({
  configAppId: '0',
  configEnvironmentId: '0',
  namespaceScopes: [],
  jobId: '0',
});
const apiForm = reactive<APIScope & Partial<APIRegistration>>({ ...scopeDefaults() });
const tokenForm = reactive<APIScope & Partial<APIToken>>({ ...scopeDefaults() });
const expiry = ref<Dayjs>();
// 过期时间要明确选择：永不过期，或用时间选择器指定一个晚于现在的时间。
const expiryMode = ref<'at' | 'never'>('never');
const formRef = ref<FormInstance>();
let loadVersion = 0;
async function load() {
  const version = ++loadVersion;
  loading.value = true;
  try {
    if (mode.value === 'apis') {
      const result = await getManagedAPIsApi();
      if (version === loadVersion) apis.value = result.items;
    } else {
      const result = await getAPITokensApi({
        page: pagination.current,
        pageSize: pagination.pageSize,
        keyword: applied.value.keyword,
      });
      if (version === loadVersion) {
        tokens.value = result.items;
        pagination.total = result.total;
      }
    }
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}
const rows = computed(() => {
  if (mode.value === 'tokens') return tokens.value;
  return apis.value.filter(
    (row) =>
      [row.name, row.code, row.path]
        .join(' ')
        .toLowerCase()
        .includes(applied.value.keyword.trim().toLowerCase()) &&
      (applied.value.statusFilter === undefined || row.status === applied.value.statusFilter),
  );
});
// 接口分类和接口名称由服务端按界面语言翻译或选好；没有服务名时显示服务编码。
const serviceName = (api: APIRegistration) => api.serviceName || api.service;
const apiColumns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'name', title: t('api'), width: 240 },
  { dataIndex: 'code', title: $t('operations.common.code'), width: 220 },
  { dataIndex: 'method', title: $t('operations.monitor.method'), width: 120 },
  { dataIndex: 'path', title: $t('listFilter.fields.path'), width: 320 },
  { title: t('service'), key: 'service', width: 140 },
  { title: t('accessMode'), key: 'authMode', width: 130 },
  { title: t('status'), key: 'status', width: 120 },
  createActionColumn(3),
]);
const tokenColumns = computed(() => [
  {
    fixed: 'left' as const,
    title: t('tokenName'),
    dataIndex: 'name',
    ellipsis: true,
    width: LIST_WIDTH.name,
  },
  { title: t('tokenId'), dataIndex: 'tokenKey', width: 275 },
  { title: t('role'), dataIndex: 'roleName', width: 180 },
  { title: t('expiresAt'), key: 'expiresAt', width: LIST_WIDTH.dateTime },
  { title: t('lastUsedAt'), key: 'lastUsedAt', width: LIST_WIDTH.dateTime },
  { title: t('status'), key: 'status', width: LIST_WIDTH.status },
  createActionColumn(3),
]);
const columns = computed(() => (mode.value === 'apis' ? apiColumns.value : tokenColumns.value));
// 接口行的行键是接口编码，提交时取已注册记录的 ID；未注册的接口不能勾选。
const { clearSelection, handleBatchAction, loadingAction, rowSelection, selectedRows } =
  useTableBatchSelection<APIRegistration | APIToken>({
    getCheckboxProps: (row) => ({
      disabled: mode.value === 'apis' && !(row as APIRegistration).registered,
    }),
    onSuccess: load,
  });
function removeRecords(ids: string[]) {
  return mode.value === 'apis' ? deleteManagedAPIApi(ids) : deleteAPITokenApi(ids);
}
const batchActions = computed(() =>
  canManage.value
    ? [
        {
          key: 'remove',
          label: $t(
            mode.value === 'apis'
              ? 'api-management.batchUnregister'
              : 'operations.common.batchDelete',
          ),
          danger: true,
          confirm: $t(
            `api-management.${mode.value === 'apis' ? 'batchUnregisterConfirm' : 'batchDeleteTokensConfirm'}`,
            { count: selectedRows.value.length },
          ),
          run: () =>
            handleBatchAction(() => removeRecords(selectedRows.value.map((row) => row.id))),
        },
      ]
    : [],
);
// 过期时间只能选将来的时间，预设也只保留将来的选项。
const expiryPresets = computed(() => {
  const now = interfaceNow();
  return createDatePickerPresets(now, $t).filter((preset) => preset.value.isAfter(now));
});
function isPastDay(current: Dayjs) {
  return current.isBefore(interfaceNow(), 'day');
}
const expiryRules = [
  {
    validator: () => {
      if (expiryMode.value === 'never') return Promise.resolve();
      if (!expiry.value) return Promise.reject(new Error(t('expiryRequired')));
      return expiry.value.isAfter(interfaceNow())
        ? Promise.resolve()
        : Promise.reject(new Error(t('expiryInPast')));
    },
  },
];
const rules = { required: true, message: t('required') };
const registeredCodes = computed(
  () => new Set(apis.value.filter((api) => api.registered).map((api) => api.code)),
);
const availableAPIs = computed(() =>
  apis.value
    .filter((api) => !registeredCodes.value.has(api.code) || api.code === apiForm.code)
    .map((api) => ({ label: `${api.name} · ${api.method} ${api.path}`, value: api.code })),
);
const codeName = (code: string) => {
  const item = apis.value.find((api) => api.code === code);
  if (item) {
    apiForm.name = item.nameZh;
    apiForm.nameEn = item.nameEn;
  }
};
// 编辑已登记接口带出整条记录；从未登记接口新增时只带编码和名称；令牌记录原样带入。
function apiFormSource(record?: APIRegistration | APIToken) {
  if (!record || !('registered' in record)) return record ?? {};
  if (record.registered) return { ...record, name: record.nameZh };
  return { code: record.code, name: record.nameZh, nameEn: record.nameEn };
}
async function edit(record?: APIRegistration | APIToken) {
  if (mode.value === 'apis')
    Object.assign(
      apiForm,
      {
        ...scopeDefaults(),
        id: '0',
        code: undefined,
        name: '',
        nameEn: '',
        authMode: 'token',
        status: 2,
        remark: '',
      },
      apiFormSource(record),
    );
  else {
    Object.assign(
      tokenForm,
      {
        ...scopeDefaults(),
        id: '0',
        name: '',
        roleId: undefined,
        status: 1,
        expiresAt: '',
        remark: '',
      },
      record ?? {},
    );
    expiry.value = tokenForm.expiresAt ? parseInterfaceTime(tokenForm.expiresAt) : undefined;
    expiryMode.value = expiry.value ? 'at' : 'never';
    const roleOptions = await getAPIBindingOptionsApi('role');
    roles.value = roleOptions.items;
  }
  open.value = true;
}
async function save() {
  if (!(await validateEditorForm(formRef.value))) return;
  if (mode.value === 'apis' && apiForm.authMode === 'public' && apiForm.status === 1) {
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
    if (mode.value === 'apis') {
      const { id: recordId, ...writeFields } = apiForm;
      await (recordId && recordId !== '0'
        ? updateManagedAPIApi({ ...writeFields, id: recordId })
        : createManagedAPIApi(writeFields));
    } else {
      const { id: recordId, ...writeFields } = {
        ...tokenForm,
        expiresAt: expiryMode.value === 'at' ? (expiry.value?.toISOString() ?? '') : '',
      };
      const result =
        recordId && recordId !== '0'
          ? await updateAPITokenApi({ ...writeFields, id: recordId })
          : await createAPITokenApi(writeFields);
      secret.value = result.token ?? '';
    }
    open.value = false;
    message.success(t('saved'));
    await load();
  } finally {
    saving.value = false;
  }
}
function remove(record: APIRegistration | APIToken) {
  Modal.confirm({
    title: t(mode.value === 'apis' ? 'unregisterTitle' : 'deleteTokenTitle'),
    content: t('revokeHelp'),
    okButtonProps: { danger: true },
    onOk: async () => {
      await removeRecords([record.id]);
      message.success(t('saved'));
      await refresh();
    },
  });
}
function rotate(record: APIToken) {
  Modal.confirm({
    title: t('rotateTitle'),
    content: t('rotateHelp'),
    onOk: async () => {
      const rotated = await rotateAPITokenApi(record.id);
      secret.value = rotated.token;
      await load();
    },
  });
}
const detail = ref<APIRegistration>();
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
const { applied, refresh, apply, sorting } = useListQuery({
  clearSelection,
  filters: () => ({ keyword: keyword.value, statusFilter: statusFilter.value }),
  load,
  pagination,
});

function search() {
  apply();
  if (mode.value === 'tokens') void load();
}
function reset() {
  keyword.value = '';
  statusFilter.value = undefined;
  sorting.reset();
  search();
}
onDeactivated(() => {
  secret.value = '';
});
onMounted(load);
</script>
<template>
  <BusinessDataView :description="t(`${mode}Description`)" :title="t(mode)">
    <template #extra>
      <a-tag>{{ t('currentTenant') }}</a-tag>

      <ListCreateButton v-if="canManage" @click="edit()">
        {{ t(mode === 'apis' ? 'registerAPI' : 'newToken') }}
      </ListCreateButton>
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
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="keyword"
            allow-clear
            :placeholder="t('search')"
            style="width: 260px"
          />
        </a-form-item>
        <a-form-item v-if="mode === 'apis'" :label="t('status')">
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

    <a-alert
      class="mb-4"
      type="info"
      show-icon
      :message="t(mode === 'apis' ? 'defaultDeny' : 'tokenRule')"
    />
    <a-table
      :sorting="mode === 'apis' ? sorting : undefined"
      :local-sort="mode === 'apis' ? ['code', 'path'] : []"
      :row-selection="canManage ? rowSelection : undefined"
      :loading="loading"
      :columns="columns"
      :data-source="rows"
      :row-key="(row: APIRegistration | APIToken) => ('code' in row ? row.code : row.id)"
      :scroll="{ x: 1000 }"
      :pagination="
        mode === 'tokens'
          ? pagination
          : { current: pagination.current, pageSize: pagination.pageSize, hideOnSinglePage: true }
      "
      @change="
        (page: TablePaginationConfig) => {
          pagination.current = page.current ?? 1;
          pagination.pageSize = page.pageSize ?? pagination.pageSize;
          if (mode === 'tokens') load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'service'">
          {{ serviceName(record) }}
        </template>
        <template v-else-if="column.dataIndex === 'method'">
          <a-tag color="blue">{{ record.method }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'path'">
          <code class="block truncate" dir="ltr" :title="record.path">{{ record.path }}</code>
        </template>
        <template v-else-if="column.key === 'authMode'">
          <a-tag v-if="record.registered" :color="record.authMode === 'public' ? 'orange' : 'blue'">
            {{ t(record.authMode === 'public' ? 'public' : 'tokenAuth') }} </a-tag
          ><span v-else>—</span>
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag v-if="mode === 'apis' && !record.registered">{{ t('unregistered') }}</a-tag>
          <DictTag v-else type="sys_common_status" :value="record.status" />
        </template>
        <template v-else-if="column.key === 'expiresAt'">
          {{ formatDateTime(record.expiresAt) || t('neverExpires') }}
        </template>
        <template v-else-if="column.key === 'lastUsedAt'">
          {{ formatDateTime(record.lastUsedAt) || '—' }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'detail',
              label: t('details'),
              visible: Boolean(mode === 'apis'),
              run: () => {
                detail = record;
              },
            },
            {
              key: 'edit',
              label: t(mode === 'apis' && !record.registered ? 'register' : 'edit'),
              visible: Boolean(canManage),
              run: () => edit(record),
            },
            {
              key: 'rotate',
              label: t('rotate'),
              visible: Boolean(canManage && mode === 'tokens'),
              run: () => rotate(record),
            },
            {
              key: 'remove',
              label: t(mode === 'apis' ? 'unregister' : 'delete'),
              visible: Boolean(canManage && (mode !== 'apis' || record.registered)),
              danger: true,
              run: () => remove(record),
            },
          ]"
        />
      </template>
    </a-table>
    <FormDrawer
      v-model:open="open"
      :title="t(mode === 'apis' ? 'registrationSettings' : 'tokenSettings')"
      :confirm-loading="saving"
      @ok="save"
      icon="lucide:blocks"
    >
      <a-form
        v-if="mode === 'apis'"
        ref="formRef"
        scroll-to-first-error
        :model="apiForm"
        layout="vertical"
      >
        <FormSection>
          <a-form-item
            :label="t('codeDirectory')"
            name="code"
            :rules="[rules]"
            :extra="t('codeDirectoryHelp')"
          >
            <a-select
              v-model:value="apiForm.code"
              :disabled="apiForm.id !== '0'"
              show-search
              option-filter-prop="label"
              :options="availableAPIs"
              @change="codeName"
            />
          </a-form-item>
          <a-form-item :label="t('name')" name="name" :rules="[rules]">
            <a-input v-model:value="apiForm.name" :maxlength="100" />
          </a-form-item>
          <a-form-item :label="t('englishName')">
            <a-input v-model:value="apiForm.nameEn" :maxlength="150" />
          </a-form-item>
          <a-form-item class="field-wide" :label="t('accessMode')">
            <a-radio-group v-model:value="apiForm.authMode">
              <a-radio-button value="token">{{ t('tokenAuth') }}</a-radio-button
              ><a-radio-button value="public" :disabled="!canPublish">
                {{ t('public') }}
              </a-radio-button>
            </a-radio-group>
          </a-form-item>
          <a-alert
            v-if="apiForm.authMode === 'public'"
            class="api-form-alert"
            type="warning"
            show-icon
            :message="t('publicScopeHelp')"
          />
          <ScopeFields
            v-if="apiForm.authMode === 'public'"
            :value="apiForm"
            :kind="apiForm.code"
            public-mode
            @change="Object.assign(apiForm, $event)"
          />
          <a-form-item :label="t('status')">
            <a-radio-group v-model:value="apiForm.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item class="field-wide" :label="t('remark')">
            <a-textarea v-model:value="apiForm.remark" :maxlength="500" />
          </a-form-item>
        </FormSection>
      </a-form>
      <a-form v-else ref="formRef" scroll-to-first-error :model="tokenForm" layout="vertical">
        <FormSection>
          <a-form-item :label="t('tokenName')" name="name" :rules="[rules]">
            <a-input
              v-model:value="tokenForm.name"
              :maxlength="100"
              :placeholder="t('tokenNameHint')"
            />
          </a-form-item>
          <a-form-item :label="t('role')" name="roleId" :rules="[rules]" :extra="t('roleHelp')">
            <a-select
              v-model:value="tokenForm.roleId"
              show-search
              :filter-option="false"
              :options="roles.map((role) => ({ label: role.name, value: role.id }))"
              @search="
                async (value: string) => {
                  roles = (await getAPIBindingOptionsApi('role', value)).items;
                }
              "
            />
          </a-form-item>
        </FormSection>
        <FormSection :title="t('businessScope')" icon="lucide:shield-check">
          <ScopeFields :value="tokenForm" @change="Object.assign(tokenForm, $event)" />
          <a-form-item :label="t('expiresAt')" name="expiresAt" :rules="expiryRules">
            <a-space direction="vertical" class="w-full">
              <a-segmented
                v-model:value="expiryMode"
                :options="[
                  { label: t('neverExpires'), value: 'never' },
                  { label: t('expiresAtTime'), value: 'at' },
                ]"
              />
              <a-date-picker
                v-if="expiryMode === 'at'"
                v-model:value="expiry"
                :disabled-date="isPastDay"
                :presets="expiryPresets"
                show-time
                format="YYYY-MM-DD HH:mm:ss"
                class="w-full"
              />
            </a-space>
          </a-form-item>
          <a-form-item :label="t('status')">
            <a-radio-group v-model:value="tokenForm.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item class="field-wide" :label="t('remark')">
            <a-textarea v-model:value="tokenForm.remark" :maxlength="500" />
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
    <a-modal
      :open="!!secret"
      :title="t('tokenCreated')"
      :footer="null"
      destroy-on-close
      @cancel="secret = ''"
    >
      <a-alert type="warning" show-icon :message="t('showOnce')" /><a-textarea
        :value="secret"
        readonly
        :rows="4"
        class="api-secret"
      />
      <div class="api-drawer-footer">
        <a-button @click="copy(secret)">{{ t('copy') }}</a-button
        ><a-button type="primary" @click="secret = ''">{{ t('stored') }}</a-button>
      </div>
    </a-modal>
    <a-drawer
      :open="!!detail"
      width="min(620px, 96vw)"
      :title="detail?.name"
      @close="detail = undefined"
    >
      <template v-if="detail">
        <a-tag color="blue">{{ detail.method }}</a-tag
        ><code class="api-detail-path">{{ detail.path }}</code
        ><a-divider />
        <p>{{ t('permissionCode') }}</p>
        <code>{{ detail.code }}</code
        ><a-divider /><a-alert
          show-icon
          :type="detail.registered ? 'info' : 'warning'"
          :message="t(detail.registered ? 'defaultDeny' : 'notRegisteredHelp')"
        /><template v-if="detail.registered && detail.authMode === 'public'">
          <h3 class="api-detail-heading">{{ t('publicAddress') }}</h3>
          <code class="api-detail-path">{{ publicAddress }}</code>
          <p class="api-subtext">{{ t('publicAddressHelp') }}</p>
          <a-button @click="copy(publicAddress)">{{ t('copy') }}</a-button> </template
        ><template v-else>
          <h3 class="api-detail-heading">{{ t('requestHeader') }}</h3>
          <code>Authorization: Bearer &lt;API Token&gt;</code>
        </template>
        <template v-if="detail.code === 'openapi:job:trigger'">
          <h3 class="api-detail-heading">{{ t('requestBody') }}</h3>
          <pre class="api-detail-path" dir="ltr">
{ "requestId": "external-request-001", "params": {} }</pre>
          <p class="api-subtext">{{ t('requestIdHelp') }}</p>
        </template>
      </template>
    </a-drawer>
  </BusinessDataView>
</template>
<style scoped>
.api-drawer-footer {
  display: flex;
  gap: 8px;
  align-items: center;
  justify-content: flex-end;
}

.api-subtext {
  display: block;
  margin-top: 5px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.api-form-alert {
  margin-bottom: 20px;
}

.api-secret {
  margin: 18px 0;
  font-family: monospace;
}

.api-detail-path {
  display: block;
  line-height: 1.8;
  overflow-wrap: anywhere;
}

.api-detail-heading {
  margin: 20px 0 10px;
  font-weight: 600;
}
</style>
