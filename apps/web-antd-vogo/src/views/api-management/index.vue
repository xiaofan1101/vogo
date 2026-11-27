<script setup lang="ts">
import type { APIGroup, APIOption, APIRegistration, APIScope, APIToken } from '#/api/open-api';

import { computed, onDeactivated, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';
import dayjs from 'dayjs';

import {
  deleteAPIGroupApi,
  deleteAPITokenApi,
  deleteManagedAPIApi,
  getAPIBindingOptionsApi,
  getAPIGroupsApi,
  getAPITokensApi,
  getManagedAPIsApi,
  rotateAPITokenApi,
  saveAPIGroupApi,
  saveAPITokenApi,
  saveManagedAPIApi,
} from '#/api/open-api';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

import ScopeFields from './scope-fields.vue';
defineOptions({ name: 'OpenAPIManagement' });
const route = useRoute();
const { hasAccessByCodes } = useAccess();
const mode = computed<'apis' | 'groups' | 'tokens'>(() =>
  route.path.endsWith('/groups') ? 'groups' : route.path.endsWith('/tokens') ? 'tokens' : 'apis',
);
const t = (key: string) => $t(`api-management.${key}`);
const canManage = computed(() =>
  hasAccessByCodes([
    `open-api:${mode.value === 'apis' ? 'api' : mode.value === 'groups' ? 'group' : 'token'}:manage`,
  ]),
);
const canPublish = computed(() => hasAccessByCodes(['open-api:api:publish']));
const apis = ref<APIRegistration[]>([]);
const groups = ref<APIGroup[]>([]);
const tokens = ref<APIToken[]>([]);
const roles = ref<APIOption[]>([]);
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const secret = ref('');
const groupFilter = ref<string>();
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
const groupForm = reactive<Partial<APIGroup>>({});
const tokenForm = reactive<APIScope & Partial<APIToken>>({ ...scopeDefaults() });
const expiry = ref<ReturnType<typeof dayjs>>();
// 过期时间要明确选择：永不过期，或用时间选择器指定一个晚于现在的时间。
const expiryMode = ref<'at' | 'never'>('never');
const formRef = ref<{ validate: () => Promise<unknown> }>();
let loadVersion = 0;
async function load() {
  const version = ++loadVersion;
  loading.value = true;
  try {
    if (mode.value === 'apis') {
      const [apiResult, groupResult] = await Promise.all([getManagedAPIsApi(), getAPIGroupsApi()]);
      if (version === loadVersion) {
        apis.value = apiResult.items;
        groups.value = groupResult.items;
      }
    } else if (mode.value === 'groups') {
      const result = await getAPIGroupsApi();
      if (version === loadVersion) groups.value = result.items;
    } else {
      const result = await getAPITokensApi({
        page: pagination.current,
        pageSize: pagination.pageSize,
        keyword: keyword.value,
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
  const source = mode.value === 'apis' ? apis.value : groups.value;
  return source.filter(
    (row) =>
      [row.name, 'code' in row ? row.code : '', 'path' in row ? row.path : '']
        .join(' ')
        .toLowerCase()
        .includes(keyword.value.trim().toLowerCase()) &&
      (statusFilter.value === undefined || row.status === statusFilter.value) &&
      (!groupFilter.value || ('groupId' in row && row.groupId === groupFilter.value)),
  );
});
const apiColumns = computed(() => [
  { title: t('api'), key: 'name', width: 240 },
  { title: t('route'), key: 'route', width: 360 },
  { title: t('group'), dataIndex: 'groupName', width: 140 },
  { title: t('accessMode'), key: 'authMode', width: 130 },
  { title: t('status'), key: 'status', width: 120 },
  { title: t('actions'), key: 'action', fixed: 'right' as const, width: 155 },
]);
const groupColumns = computed(() => [
  { title: t('groupName'), dataIndex: 'name', width: 230 },
  { title: t('code'), dataIndex: 'code', width: 190 },
  { title: t('apiCount'), dataIndex: 'apiCount', width: 110 },
  { title: t('remark'), dataIndex: 'remark', width: 260 },
  { title: t('status'), key: 'status', width: 100 },
  { title: t('sort'), dataIndex: 'sort', width: 90 },
  { title: t('actions'), key: 'action', fixed: 'right' as const, width: 150 },
]);
const tokenColumns = computed(() => [
  { title: t('tokenName'), dataIndex: 'name', width: 220 },
  { title: t('tokenId'), dataIndex: 'tokenKey', width: 275 },
  { title: t('role'), dataIndex: 'roleName', width: 155 },
  { title: t('expiresAt'), key: 'expiresAt', width: 190 },
  { title: t('lastUsedAt'), key: 'lastUsedAt', width: 190 },
  { title: t('status'), key: 'status', width: 100 },
  { title: t('actions'), key: 'action', fixed: 'right' as const, width: 195 },
]);
const columns = computed(() =>
  mode.value === 'apis'
    ? apiColumns.value
    : mode.value === 'groups'
      ? groupColumns.value
      : tokenColumns.value,
);
// 过期时间只能选将来的时间，预设也只保留将来的选项。
const expiryPresets = computed(() =>
  createDatePickerPresets(dayjs(), $t).filter((preset) => preset.value.isAfter(dayjs())),
);
function isPastDay(current: ReturnType<typeof dayjs>) {
  return current.isBefore(dayjs(), 'day');
}
const expiryRules = [
  {
    validator: () => {
      if (expiryMode.value === 'never') return Promise.resolve();
      if (!expiry.value) return Promise.reject(new Error(t('expiryRequired')));
      return expiry.value.isAfter(dayjs())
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
    apiForm.name = item.name;
    apiForm.nameEn = item.nameEn;
  }
};
async function edit(record?: APIGroup | APIRegistration | APIToken) {
  if (mode.value === 'apis')
    Object.assign(
      apiForm,
      {
        ...scopeDefaults(),
        id: '0',
        groupId: undefined,
        code: undefined,
        name: '',
        nameEn: '',
        authMode: 'token',
        status: 2,
        remark: '',
      },
      record && 'registered' in record && !record.registered
        ? { code: record.code, name: record.name, nameEn: record.nameEn }
        : (record ?? {}),
    );
  else if (mode.value === 'groups')
    Object.assign(
      groupForm,
      { id: '0', code: '', name: '', nameEn: '', status: 1, sort: 0, remark: '' },
      record ?? {},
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
    expiry.value = tokenForm.expiresAt ? dayjs(tokenForm.expiresAt) : undefined;
    expiryMode.value = expiry.value ? 'at' : 'never';
    roles.value = (await getAPIBindingOptionsApi('role')).items;
  }
  open.value = true;
}
async function save() {
  try {
    await formRef.value?.validate();
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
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
    if (mode.value === 'apis') await saveManagedAPIApi(apiForm);
    else if (mode.value === 'groups') await saveAPIGroupApi(groupForm);
    else {
      const result = await saveAPITokenApi({
        ...tokenForm,
        expiresAt: expiryMode.value === 'at' ? (expiry.value?.toISOString() ?? '') : '',
      });
      secret.value = result.token ?? '';
    }
    open.value = false;
    message.success(t('saved'));
    await load();
  } finally {
    saving.value = false;
  }
}
function remove(record: APIGroup | APIRegistration | APIToken) {
  Modal.confirm({
    title: t(
      mode.value === 'apis'
        ? 'unregisterTitle'
        : mode.value === 'tokens'
          ? 'deleteTokenTitle'
          : 'deleteGroupTitle',
    ),
    content: t(mode.value === 'groups' ? 'deleteGroupHelp' : 'revokeHelp'),
    okButtonProps: { danger: true },
    onOk: async () => {
      if (mode.value === 'apis') await deleteManagedAPIApi(record.id);
      else if (mode.value === 'groups') await deleteAPIGroupApi(record.id);
      else await deleteAPITokenApi(record.id);
      message.success(t('saved'));
      await load();
    },
  });
}
function rotate(record: APIToken) {
  Modal.confirm({
    title: t('rotateTitle'),
    content: t('rotateHelp'),
    onOk: async () => {
      secret.value = (await rotateAPITokenApi(record.id)).token;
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
function search() {
  pagination.current = 1;
  if (mode.value === 'tokens') void load();
}
watch(mode, () => {
  keyword.value = '';
  groupFilter.value = undefined;
  statusFilter.value = undefined;
  open.value = false;
  pagination.current = 1;
  void load();
});
onDeactivated(() => {
  secret.value = '';
});
onMounted(load);
</script>
<template>
  <section class="api-management">
    <header class="api-management-head">
      <div>
        <div class="api-eyebrow"><IconifyIcon icon="lucide:plug-zap" />{{ t('title') }}</div>
        <h1>{{ t(mode) }}</h1>
        <p>{{ t(`${mode}Description`) }}</p>
      </div>
      <a-tag>{{ t('currentTenant') }}</a-tag>
    </header>
    <div v-if="mode === 'apis'" class="api-policy-note">
      <IconifyIcon icon="lucide:shield-check" /><span>{{ t('defaultDeny') }}</span>
    </div>
    <div v-if="mode === 'tokens'" class="api-policy-note">
      <IconifyIcon icon="lucide:key-round" /><span>{{ t('tokenRule') }}</span>
    </div>
    <div class="api-management-toolbar">
      <div class="api-search">
        <a-input-search
          v-model:value="keyword"
          allow-clear
          :placeholder="t('search')"
          @search="search"
        /><a-select
          v-if="mode === 'apis'"
          v-model:value="groupFilter"
          allow-clear
          :placeholder="t('allGroups')"
          :options="groups.map((group) => ({ label: group.name, value: group.id }))"
        /><a-select
          v-if="mode !== 'tokens'"
          v-model:value="statusFilter"
          allow-clear
          :placeholder="t('allStatus')"
          :options="[
            { label: t('enabled'), value: 1 },
            { label: t('disabled'), value: 2 },
            ...(mode === 'apis' ? [{ label: t('unregistered'), value: 0 }] : []),
          ]"
        />
      </div>
      <div class="api-actions">
        <a-button :loading="loading" @click="load">
          <IconifyIcon icon="lucide:refresh-cw" />{{ t('refresh') }}
</a-button><a-button v-if="canManage" type="primary" @click="edit()">
          <IconifyIcon icon="lucide:plus" />{{
            t(mode === 'apis' ? 'registerAPI' : mode === 'groups' ? 'newGroup' : 'newToken')
          }}
        </a-button>
      </div>
    </div>
    <a-table
      :loading="loading"
      :columns="columns"
      :data-source="rows"
      :row-key="(row: any) => row.code ?? row.id"
      :scroll="{ x: 1000 }"
      :pagination="mode === 'tokens' ? pagination : { pageSize: 20, hideOnSinglePage: true }"
      @change="
        (page: any) => {
          if (mode === 'tokens') {
            pagination.current = page.current;
            pagination.pageSize = page.pageSize;
            load();
          }
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <strong>{{ record.name }}</strong><small class="api-subtext">{{ record.code }}</small>
        </template>
        <template v-else-if="column.key === 'route'">
          <a-tag color="blue">{{ record.method }}</a-tag><code>{{ record.path }}</code>
        </template>
        <template v-else-if="column.key === 'authMode'">
          <a-tag v-if="record.registered" :color="record.authMode === 'public' ? 'orange' : 'blue'">
            {{ t(record.authMode === 'public' ? 'public' : 'tokenAuth') }}
</a-tag><span v-else>—</span>
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="record.status === 1 && record.groupStatus !== 2 ? 'green' : undefined">
            {{
              t(
                mode === 'apis' && !record.registered
                  ? 'unregistered'
                  : record.status === 1 && record.groupStatus === 2
                    ? 'groupDisabled'
                    : record.status === 1
                      ? 'enabled'
                      : 'disabled',
              )
            }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'expiresAt'">
          {{
            record.expiresAt
              ? dayjs(record.expiresAt).format('YYYY-MM-DD HH:mm:ss')
              : t('neverExpires')
          }}
        </template>
        <template v-else-if="column.key === 'lastUsedAt'">
          {{ record.lastUsedAt ? dayjs(record.lastUsedAt).format('YYYY-MM-DD HH:mm:ss') : '—' }}
        </template>
        <template v-else-if="column.key === 'action'">
          <div class="api-row-actions">
            <a-button v-if="mode === 'apis'" type="link" size="small" @click="detail = record">
              {{ t('details') }}
</a-button><a-button v-if="canManage" type="link" size="small" @click="edit(record)">
              {{ t(mode === 'apis' && !record.registered ? 'register' : 'edit') }}
</a-button><a-button
              v-if="canManage && mode === 'tokens'"
              type="link"
              size="small"
              @click="rotate(record)"
            >
              {{ t('rotate') }}
</a-button><a-button
              v-if="canManage && (mode !== 'apis' || record.registered)"
              type="link"
              danger
              size="small"
              @click="remove(record)"
            >
              {{ t(mode === 'apis' ? 'unregister' : 'delete') }}
            </a-button>
          </div>
        </template>
      </template>
    </a-table>
    <a-drawer
      :open="open"
      width="min(560px, 96vw)"
      :title="
        t(
          mode === 'apis'
            ? 'registrationSettings'
            : mode === 'groups'
              ? 'groupSettings'
              : 'tokenSettings',
        )
      "
      destroy-on-close
      @close="open = false"
    >
      <a-form v-if="mode === 'groups'" ref="formRef" :model="groupForm" layout="vertical">
        <a-form-item :label="t('groupName')" name="name" :rules="[rules]">
          <a-input v-model:value="groupForm.name" :maxlength="100" />
        </a-form-item>
        <a-form-item :label="t('englishName')">
          <a-input v-model:value="groupForm.nameEn" :maxlength="150" />
        </a-form-item>
        <a-form-item :label="t('code')" name="code" :rules="[rules]">
          <a-input
            v-model:value="groupForm.code"
            :maxlength="64"
            :placeholder="t('groupCodeHint')"
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-radio-group v-model:value="groupForm.status">
            <a-radio :value="1">{{ t('enabled') }}</a-radio><a-radio :value="2">{{ t('disabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="t('sort')">
          <a-input-number v-model:value="groupForm.sort" :precision="0" />
        </a-form-item>
        <a-form-item :label="t('remark')">
          <a-textarea v-model:value="groupForm.remark" :maxlength="500" />
        </a-form-item>
      </a-form>
      <a-form v-else-if="mode === 'apis'" ref="formRef" :model="apiForm" layout="vertical">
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
        <a-form-item
          :label="t('group')"
          name="groupId"
          :rules="[rules]"
          :extra="groups.length ? '' : t('createGroupFirst')"
        >
          <a-select
            v-model:value="apiForm.groupId"
            :options="groups.map((group) => ({ label: group.name, value: group.id }))"
          />
        </a-form-item>
        <a-form-item :label="t('accessMode')">
          <a-radio-group v-model:value="apiForm.authMode">
            <a-radio-button value="token">{{ t('tokenAuth') }}</a-radio-button><a-radio-button value="public" :disabled="!canPublish">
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
            <a-radio :value="2">{{ t('disabled') }}</a-radio><a-radio :value="1">{{ t('enabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="t('remark')">
          <a-textarea v-model:value="apiForm.remark" :maxlength="500" />
        </a-form-item>
      </a-form>
      <a-form v-else ref="formRef" :model="tokenForm" layout="vertical">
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
        <a-divider orientation="left">{{ t('businessScope') }}</a-divider><ScopeFields :value="tokenForm" @change="Object.assign(tokenForm, $event)" />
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
            <a-radio :value="1">{{ t('enabled') }}</a-radio><a-radio :value="2">{{ t('disabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="t('remark')">
          <a-textarea v-model:value="tokenForm.remark" :maxlength="500" />
        </a-form-item>
      </a-form>
      <template #footer>
        <div class="api-drawer-footer">
          <a-button @click="open = false">{{ t('cancel') }}</a-button><a-button type="primary" :loading="saving" @click="save">{{ t('save') }}</a-button>
        </div>
      </template>
    </a-drawer>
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
        <a-button @click="copy(secret)">{{ t('copy') }}</a-button><a-button type="primary" @click="secret = ''">{{ t('stored') }}</a-button>
      </div>
    </a-modal>
    <a-drawer
      :open="!!detail"
      width="min(620px, 96vw)"
      :title="detail?.name"
      @close="detail = undefined"
    >
      <template v-if="detail">
        <a-tag color="blue">{{ detail.method }}</a-tag><code class="api-detail-path">{{ detail.path }}</code><a-divider />
        <p>{{ t('permissionCode') }}</p>
        <code>{{ detail.code }}</code><a-divider /><a-alert
          show-icon
          :type="detail.registered ? 'info' : 'warning'"
          :message="t(detail.registered ? 'defaultDeny' : 'notRegisteredHelp')"
        /><template v-if="detail.registered && detail.authMode === 'public'">
          <h3 class="api-detail-heading">{{ t('publicAddress') }}</h3>
          <code class="api-detail-path">{{ publicAddress }}</code>
          <p class="api-subtext">{{ t('publicAddressHelp') }}</p>
          <a-button @click="copy(publicAddress)">{{ t('copy') }}</a-button>
</template><template v-else>
          <h3 class="api-detail-heading">{{ t('requestHeader') }}</h3>
          <code>Authorization: Bearer &lt;API Token&gt;</code>
        </template>
        <template v-if="detail.code === 'openapi:job:trigger'">
          <h3 class="api-detail-heading">{{ t('requestBody') }}</h3>
          <pre class="api-detail-path">{ "requestId": "external-request-001", "params": {} }</pre>
          <p class="api-subtext">{{ t('requestIdHelp') }}</p>
        </template>
      </template>
    </a-drawer>
  </section>
</template>
<style scoped>
.api-management {
  min-width: 0;
  margin: 16px;
  overflow: hidden;
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
}

.api-management-head {
  display: flex;
  gap: 16px;
  align-items: flex-start;
  justify-content: space-between;
  padding: 24px;
  border-bottom: 1px solid hsl(var(--border));
}

.api-eyebrow {
  display: flex;
  gap: 8px;
  align-items: center;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.api-management-head h1 {
  margin: 6px 0;
  font-size: 22px;
  font-weight: 600;
}

.api-management-head p {
  margin: 0;
  font-size: 13px;
  color: hsl(var(--muted-foreground));
}

.api-policy-note {
  display: flex;
  gap: 9px;
  align-items: center;
  padding: 13px 24px;
  font-size: 13px;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--muted) / 45%);
}

.api-policy-note svg {
  flex-shrink: 0;
}

.api-management-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  padding: 20px 24px;
}

.api-search,
.api-actions,
.api-row-actions,
.api-drawer-footer {
  display: flex;
  gap: 8px;
  align-items: center;
}

.api-search {
  flex-wrap: wrap;
}

.api-search :deep(.ant-input-search) {
  width: 260px;
}

.api-search :deep(.ant-select) {
  width: 150px;
}

.api-actions :deep(.ant-btn) {
  display: inline-flex;
  gap: 6px;
  align-items: center;
}

.api-subtext {
  display: block;
  margin-top: 5px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.api-management :deep(.ant-table-wrapper) {
  padding: 0 24px 16px;
}

.api-row-actions {
  gap: 0;
}

.api-drawer-footer {
  justify-content: flex-end;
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

@media (max-width: 700px) {
  .api-management {
    margin: 8px;
  }

  .api-management-head {
    padding: 16px;
  }

  .api-management-toolbar {
    padding: 16px;
  }

  .api-search {
    width: 100%;
  }

  .api-search :deep(.ant-input-search) {
    width: 100%;
  }

  .api-actions {
    margin-left: auto;
  }

  .api-management :deep(.ant-table-wrapper) {
    padding: 0 16px 12px;
  }

  .api-policy-note {
    padding: 12px 16px;
  }

  .api-management-head h1 {
    font-size: 19px;
  }
}
</style>
