<script setup lang="ts">
import type {
  IdentityAccount,
  IdentityItem,
  IdentityKind,
  IdentityRun,
  IdentitySource,
} from '#/api/system/identity-source';
import type { RoleApi } from '#/api/system/role';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  applyIdentitySyncApi,
  bindIdentityAccountApi,
  deleteIdentitySourceApi,
  getIdentityAccountsApi,
  getIdentityItemsApi,
  getIdentityMetadataApi,
  getIdentityRunsApi,
  getIdentitySourceApi,
  getIdentitySourcesApi,
  previewIdentitySourceApi,
  revokeIdentityAccountApi,
  saveIdentitySourceApi,
  setIdentitySourceStatusApi,
  testIdentitySourceApi,
} from '#/api/system/identity-source';
import { getRoleListApi } from '#/api/system/role';
import { getUserListApi } from '#/api/system/user';
import BusinessDataView from '#/components/business-data-view.vue';
import DictTag from '#/components/dict-tag.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useListQuery } from '#/composables/use-list-query';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { StepUpInterrupted } from '#/utils/response-error-code';

import DepartmentEmployees from '../dept/employees.vue';
import FederationFields from './federation-fields.vue';
import { IDENTITY_ACCOUNT_STATUSES, runCount } from './identity-display';
import OrganizationFields from './organization-fields.vue';
import {
  dataOnly,
  enterpriseKinds,
  federationKinds,
  loginOnly,
  providerFields,
} from './provider-fields';

defineOptions({ name: 'IdentitySourceManagement' });
const t = (key: string) => $t(`identity.${key}`);
const statusOptions = useDictOptions(() => 'sys_common_status');
const { hasAccessByCodes } = useAccess();
const can = (code: string) => hasAccessByCodes([`system:identity-source:${code}`]);
const kinds = computed(() =>
  ['ldap', 'wecom', 'feishu', 'lark', 'dingtalk', ...enterpriseKinds, ...federationKinds].map(
    (value) => ({
      value,
      label: t(value),
    }),
  ),
);
const rows = ref<IdentitySource[]>([]);
const busy = ref(false);
const keyword = ref('');
const paging = reactive({ current: 1, pageSize: 20, total: 0 });
const drawer = ref(false);
const organizationFields = ref<InstanceType<typeof OrganizationFields>>();
const tab = ref('base');
const form = ref<IdentitySource>();
const isLoginOnly = computed(() => loginOnly(form.value?.kind));
const isDataOnly = computed(() => dataOnly(form.value?.kind));
const isEnterprise = computed(() => !!form.value && enterpriseKinds.includes(form.value.kind));
const connectionFields = computed(() => (form.value ? providerFields[form.value.kind] || [] : []));
const secretLabelKey = computed(() => {
  if (form.value?.kind === 'moka') return 'mokaApiKey';
  if (form.value?.kind === 'beisen') return 'beisenSecret';
  return isEnterprise.value ? 'oidcClientSecret' : 'secret';
});
const roles = ref<RoleApi.Item[]>([]);
const accounts = ref<IdentityAccount[]>([]);
const runs = ref<IdentityRun[]>([]);
const items = ref<IdentityItem[]>([]);
const itemsLoading = ref(false);
const subPaging = reactive({ current: 1, pageSize: 20, total: 0 });
const accountKeyword = ref('');
const accountStatus = ref<string>();
const itemPaging = reactive({ current: 1, pageSize: 20, total: 0 });
const selectedRun = ref<IdentityRun>();
const previewOpen = ref(false);
const bindOpen = ref(false);
const binding = ref<IdentityAccount>();
const bindUserId = ref<string>();
const userOptions = ref<{ label: string; value: string }[]>([]);
const testOpen = ref(false);
const testUser = ref('');
const testPassword = ref('');
let timer: ReturnType<typeof setTimeout> | undefined;

function identityField(key: string, width: number) {
  return { key, dataIndex: key, title: t(key), width };
}

function identityTime(key: string) {
  return { ...identityField(key, LIST_WIDTH.dateTime), customRender: renderDateTimeCell };
}

const columns = computed(() => [
  identityField('name', LIST_WIDTH.name),
  identityField('kind', 140),
  identityField('status', LIST_WIDTH.status),
  identityField('boundUsers', 130),
  identityTime('lastSyncAt'),
  identityField('lastError', 300),
  createActionColumn(2),
]);
const accountColumns = computed(() => [
  identityField('username', LIST_WIDTH.username),
  identityField('displayName', LIST_WIDTH.personName),
  ...(isDataOnly.value
    ? [
        identityField('email', LIST_WIDTH.email),
        identityField('phone', LIST_WIDTH.phone),
        identityField('departmentIds', 240),
        identityField('status', 130),
        identityTime('verifiedAt'),
      ]
    : [
        identityField('externalId', 240),
        identityField('userId', LIST_WIDTH.id),
        identityField('status', 130),
        identityField('reason', 260),
        createActionColumn(2),
      ]),
]);
const runColumns = computed(() => [
  identityField('mode', 120),
  identityField('status', 130),
  { key: 'users', title: $t('listColumns.usersCount'), width: 135, align: 'right' as const },
  {
    key: 'departments',
    title: $t('listColumns.departmentsCount'),
    width: 135,
    align: 'right' as const,
  },
  { key: 'revoked', title: $t('listColumns.revokedCount'), width: 135, align: 'right' as const },
  identityField('errorMessage', 300),
  identityTime('createdAt'),
  identityTime('finishedAt'),
  createActionColumn(1, 120),
]);
const itemColumns = computed(() => [
  identityField('objectType', 130),
  identityField('name', LIST_WIDTH.name),
  identityField('externalId', 240),
  identityField('action', 120),
  identityField('reason', 260),
]);
const roleOptions = computed(() =>
  roles.value
    .filter((r) => !r.isBuiltin && r.status === 1)
    .map((r) => ({ value: r.id, label: r.name })),
);
const {
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ keyword: keyword.value }),
  load,
  pagination: paging,
});
function handleReset() {
  keyword.value = '';
  handleSearch();
}
async function load() {
  busy.value = true;
  try {
    const data = await getIdentitySourcesApi({
      keyword: applied.value.keyword,
      page: paging.current,
      pageSize: paging.pageSize,
    });
    rows.value = data.items;
    paging.total = data.total;
  } finally {
    busy.value = false;
  }
}
function initial(): IdentitySource {
  return {
    id: '0',
    version: 0,
    name: '',
    kind: 'ldap',
    status: 2,
    autoCreate: false,
    syncInterval: 3600,
    staleSeconds: 600,
    maxRevokePercent: 20,
    mappings: [],
    config: {
      organization: { mode: 'independent', rootDeptId: '0', mappings: [] },
      rootIds: [],
      allowedGroups: [],
      flavor: 'ad',
      tlsMode: 'ldaps',
      idAttr: 'objectGUID',
      loginAttr: 'sAMAccountName',
      nameAttr: 'displayName',
      emailAttr: 'mail',
      phoneAttr: 'telephoneNumber',
      userFilter: '(&(objectClass=user)(sAMAccountName={username}))',
      redirectUrl: `${location.origin}${import.meta.env.BASE_URL}auth/identity-callback`,
    },
  };
}
async function edit(row?: IdentitySource) {
  form.value = row ? await getIdentitySourceApi(row.id) : initial();
  tab.value = 'base';
  drawer.value = true;
  if (can('mapping')) {
    const result = await getRoleListApi({ page: 1, pageSize: 1000 });
    roles.value = result.items;
  }
}
/** 新建登录型身份源时用户标识字段的默认路径。 */
function defaultSubjectField(kind: IdentityKind) {
  if (kind === 'oidc') return '/sub';
  if (kind === 'oauth2') return '/id';
  return '';
}
function switchKind(value: IdentityKind) {
  if (!form.value) return;
  form.value.kind = value;
  form.value.config = { ...initial().config, kind: value };
  if (loginOnly(value)) {
    delete form.value.config.organization;
    form.value.config.federation = {
      authorizationUrl: '',
      tokenUrl: '',
      userInfoUrl: '',
      jwksUrl: '',
      tokenAuthMethod: 'client_secret_basic',
      scopes: value === 'oidc' ? ['profile', 'email'] : [],
      fields: {
        subject: defaultSubjectField(value),
        username: value === 'oidc' ? '/preferred_username' : '',
        name: value === 'saml' ? '' : '/name',
        email: value === 'saml' ? '' : '/email',
        phone: '',
        groups: '',
        active: '',
        activeValue: '',
      },
      saml: {
        ssoUrl: '',
        acsUrl: `${location.origin}/api/v1/admin/auth/identity/saml/acs`,
        idpCert: '',
        certificate: '',
        nameIdFormat: 'persistent',
      },
    };
  }
  form.value.mappings = [];
  form.value.autoCreate = false;
  form.value.hasSecret = false;
  form.value.hasDirectorySecret = false;
}
function switchFlavor(value: string) {
  if (!form.value) return;
  Object.assign(
    form.value.config,
    value === 'ad'
      ? {
          idAttr: 'objectGUID',
          loginAttr: 'sAMAccountName',
          userFilter: '(&(objectClass=user)(sAMAccountName={username}))',
        }
      : {
          idAttr: 'entryUUID',
          loginAttr: 'uid',
          userFilter: '(&(objectClass=inetOrgPerson)(uid={username}))',
        },
  );
}
async function save() {
  if (!form.value || (organizationFields.value && !organizationFields.value.validate())) return;
  busy.value = true;
  try {
    const data = await saveIdentitySourceApi(form.value);
    form.value = await getIdentitySourceApi(data.id);
    message.success(t('saved'));
    await load();
  } catch (error) {
    if (!(error instanceof StepUpInterrupted)) throw error;
  } finally {
    busy.value = false;
  }
}
async function downloadMetadata() {
  if (!form.value || form.value.id === '0') return;
  const { xml } = await getIdentityMetadataApi(form.value.id);
  const url = URL.createObjectURL(new Blob([xml], { type: 'application/samlmetadata+xml' }));
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `saml-sp-${form.value.id}.xml`;
  anchor.click();
  URL.revokeObjectURL(url);
}
// 停用会使已签发的会话失效并收回目录授予的角色，先确认。
function changeStatus(row: IdentitySource, enabled: boolean) {
  const save = async () => {
    await setIdentitySourceStatusApi(row.id, row.version, enabled ? 1 : 2);
    message.success(t('saved'));
    await load();
  };
  if (enabled) return save();
  return new Promise<void>((resolve, reject) => {
    Modal.confirm({
      content: t('disableConfirm'),
      okType: 'danger',
      title: t('disable'),
      onCancel: () => reject(new Error('cancelled')),
      onOk: () => save().then(resolve, reject),
    });
  });
}
async function readSub() {
  if (!drawer.value || !form.value || form.value.id === '0') return;
  const sourceId = form.value.id;
  const activeTab = tab.value;
  if (timer) clearTimeout(timer);
  busy.value = true;
  try {
    const params = {
      sourceId: form.value.id,
      page: subPaging.current,
      pageSize: subPaging.pageSize,
      keyword: accountKeyword.value,
      status: accountStatus.value,
    };
    if (tab.value === 'accounts') {
      const data = await getIdentityAccountsApi(params);
      accounts.value = data.items;
      subPaging.total = data.total;
    } else if (tab.value === 'runs') {
      const data = await getIdentityRunsApi(params);
      runs.value = data.items;
      subPaging.total = data.total;
      if (
        drawer.value &&
        form.value?.id === sourceId &&
        tab.value === activeTab &&
        data.items.some((row) => ['queued', 'running'].includes(row.status))
      )
        timer = setTimeout(readSub, 3000);
    }
  } finally {
    busy.value = false;
  }
}
function changeTab() {
  subPaging.current = 1;
  void readSub();
}
async function preview() {
  if (!form.value) return;
  await previewIdentitySourceApi(form.value.id);
  tab.value = 'runs';
  subPaging.current = 1;
  await readSub();
  message.success(t('previewQueued'));
}
async function openPreview(run: IdentityRun) {
  selectedRun.value = run;
  itemPaging.current = 1;
  previewOpen.value = true;
  await readItems();
}
async function readItems() {
  if (!selectedRun.value) return;
  itemsLoading.value = true;
  try {
    const data = await getIdentityItemsApi({
      runId: selectedRun.value.id,
      page: itemPaging.current,
      pageSize: itemPaging.pageSize,
    });
    items.value = data.items;
    itemPaging.total = data.total;
  } finally {
    itemsLoading.value = false;
  }
}
function apply(run: IdentityRun) {
  Modal.confirm({
    title: t('applyConfirm'),
    content: t(isDataOnly.value ? 'hrApplyHint' : 'applyHint'),
    async onOk() {
      await applyIdentitySyncApi(run.id);
      previewOpen.value = false;
      await readSub();
      await load();
    },
  });
}
async function test() {
  if (!form.value) return;
  busy.value = true;
  try {
    const result = await testIdentitySourceApi({
      id: form.value.id,
      username: testUser.value,
      password: testPassword.value,
    });
    message.success(result.message);
  } finally {
    testPassword.value = '';
    busy.value = false;
  }
}
async function searchUsers(value = '') {
  const result = await getUserListApi({ username: value, page: 1, pageSize: 50 });
  userOptions.value = result.items
    .filter((row) => !row.isPlatformSuperAdmin)
    .map((row) => ({ label: `${row.realName} (${row.username})`, value: row.id }));
}
async function openBind(row: IdentityAccount) {
  binding.value = row;
  bindUserId.value = undefined;
  bindOpen.value = true;
  await searchUsers();
}
async function bind() {
  if (!binding.value || !bindUserId.value) return;
  await bindIdentityAccountApi(binding.value.id, bindUserId.value);
  bindOpen.value = false;
  await readSub();
  message.success(t('pendingVerification'));
}
function removeSource(row: IdentitySource) {
  Modal.confirm({
    content: t('deleteSourceHint'),
    okButtonProps: { danger: true },
    title: `${t('deleteSourceConfirm')}${row.name}`,
    async onOk() {
      await deleteIdentitySourceApi(row.id);
      message.success($t('system.texts.operationSuccessful'));
      await load();
    },
  });
}
function revoke(row: IdentityAccount) {
  Modal.confirm({
    title: t('revokeConfirm'),
    content: row.username,
    async onOk() {
      try {
        await revokeIdentityAccountApi(row.id);
        await readSub();
      } catch (error) {
        if (!(error instanceof StepUpInterrupted)) throw error;
      }
    },
  });
}
function stopPolling() {
  if (timer) clearTimeout(timer);
}
onMounted(load);
onBeforeUnmount(() => {
  if (timer) clearTimeout(timer);
});
</script>
<template>
  <BusinessDataView :title="t('title')" resource="system:identity-source">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="t('name')">
          <a-input v-model:value="keyword" allow-clear style="width: 240px" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="busy" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton v-if="can('manage') && can('mapping')" @click="edit()">
        {{ t('add') }}
      </ListCreateButton>
    </template>
    <a-alert class="mb-4" :message="t('scopeHint')" type="info" show-icon />
    <a-table
      row-key="id"
      :columns="columns"
      :data-source="rows"
      :loading="busy"
      :pagination="paging"
      :scroll="{ x: 1080 }"
      @change="
        (p: { current?: number }) => {
          paging.current = p.current || 1;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'kind'">{{ t(record.kind) }}</template>
        <template v-else-if="column.key === 'status' && can('manage')">
          <TableStatusSwitch
            :checked="record.status === 1"
            :request="(checked: boolean) => changeStatus(record, checked)"
          />
        </template>
        <template v-else-if="column.key === 'status'">
          <DictTag type="sys_common_status" :value="record.status" />
        </template>
        <template v-else-if="column.key === 'lastSyncAt' && loginOnly(record.kind)">
          {{ t('loginOnly') }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'configure', label: t('configure'), run: () => edit(record) },
            {
              key: 'delete',
              label: $t('system.texts.delete'),
              access: 'system:identity-source:manage',
              visible: record.status !== 1,
              danger: true,
              run: () => removeSource(record as IdentitySource),
            },
          ]"
        />
      </template>
    </a-table>
  </BusinessDataView>
  <a-drawer
    v-model:open="drawer"
    width="min(960px, 100vw)"
    :title="form?.name || t('add')"
    :destroy-on-close="true"
    @close="stopPolling"
  >
    <template v-if="form">
      <a-tabs v-model:active-key="tab" @change="changeTab">
        <a-tab-pane key="base" :tab="t('base')">
          <a-form layout="vertical" :disabled="!can('manage') || !can('mapping')">
            <div class="identity-grid">
              <a-form-item :label="t('name')" required>
                <a-input v-model:value="form.name" :maxlength="64" />
              </a-form-item>
              <a-form-item :label="t('kind')">
                <a-select
                  :value="form.kind"
                  :disabled="form.id !== '0'"
                  :options="kinds"
                  @change="switchKind"
                />
              </a-form-item>
            </div>
            <a-form-item :label="t('status')">
              <a-radio-group v-model:value="form.status">
                <a-radio
                  v-for="item in statusOptions"
                  :key="item.value"
                  :value="Number(item.value)"
                >
                  {{ item.label }}
                </a-radio>
              </a-radio-group>
              <p class="identity-help">
                {{
                  t(
                    isLoginOnly
                      ? 'federationEnabledHint'
                      : isDataOnly
                        ? 'hrEnabledHint'
                        : 'enabledHint',
                  )
                }}
              </p>
            </a-form-item>
            <div v-if="isEnterprise" class="mb-4 flex items-center justify-between">
              <a-tag>{{ t(isDataOnly ? 'directoryOnly' : 'oidcAndDirectory') }}</a-tag>
              <a-popover trigger="click" placement="bottomRight">
                <template #content>
                  <p style="max-width: 420px; white-space: pre-line">
                    {{ t(`providerHelp.${form.kind}`) }}
                  </p>
                </template>
                <a-button type="link">{{ t('integrationHelp') }}</a-button>
              </a-popover>
            </div>
            <template v-if="form.kind === 'ldap'">
              <div class="identity-grid">
                <a-form-item :label="t('directoryType')">
                  <a-select
                    v-model:value="form.config.flavor"
                    :options="[
                      { value: 'ad', label: 'Active Directory' },
                      { value: 'openldap', label: 'OpenLDAP' },
                    ]"
                    @change="switchFlavor"
                  />
                </a-form-item>
                <a-form-item :label="t('ldapUrl')" required>
                  <a-input
                    v-model:value="form.config.ldapUrl"
                    placeholder="ldaps://directory.example.com:636"
                  />
                </a-form-item>
                <a-form-item :label="t('tlsMode')">
                  <a-select
                    v-model:value="form.config.tlsMode"
                    :options="[
                      { value: 'ldaps', label: 'LDAPS' },
                      { value: 'starttls', label: 'StartTLS' },
                    ]"
                  />
                </a-form-item>
                <a-form-item :label="t('bindDn')" required>
                  <a-input v-model:value="form.config.bindDn" autocomplete="off" />
                </a-form-item>
                <a-form-item :label="t('userBase')" required>
                  <a-input
                    v-model:value="form.config.userBase"
                    placeholder="ou=People,dc=example,dc=com"
                  />
                </a-form-item>
                <a-form-item :label="t('deptBase')">
                  <a-input v-model:value="form.config.deptBase" />
                </a-form-item>
                <a-form-item :label="t('groupBase')">
                  <a-input v-model:value="form.config.groupBase" />
                </a-form-item>
              </div>
              <a-form-item :label="t('userFilter')" required>
                <a-input v-model:value="form.config.userFilter" />
              </a-form-item>
              <a-form-item :label="t('userQuery')">
                <a-input v-model:value="form.config.userQuery" />
              </a-form-item>
              <div class="identity-grid">
                <a-form-item
                  v-for="key in [
                    'idAttr',
                    'loginAttr',
                    'nameAttr',
                    'emailAttr',
                    'phoneAttr',
                    'disabledAttr',
                    'disabledValue',
                  ] as const"
                  :key="key"
                  :label="t(key)"
                >
                  <a-input v-model:value="form.config[key]" />
                </a-form-item>
              </div>
              <a-form-item :label="t('caPem')">
                <a-textarea v-model:value="form.config.caPem" :rows="3" />
              </a-form-item>
              <a-alert class="mb-4" :message="t('ldapHint')" type="info" show-icon />
            </template>
            <FederationFields
              v-else-if="isLoginOnly"
              v-model:config="form.config"
              :kind="form.kind"
              :has-secret="form.hasSecret"
            />
            <template v-else-if="isEnterprise">
              <div class="identity-grid">
                <a-form-item
                  v-for="field in connectionFields"
                  :key="field.key"
                  :label="t(field.label)"
                  :required="!field.secret || !form.hasDirectorySecret"
                >
                  <a-textarea
                    v-if="field.multiline"
                    v-model:value="form.config[field.key]"
                    :rows="4"
                    autocomplete="off"
                    :placeholder="form.hasDirectorySecret ? t('keepSecret') : field.placeholder"
                  />
                  <a-input-password
                    v-else-if="field.secret"
                    v-model:value="form.config[field.key]"
                    autocomplete="new-password"
                    :placeholder="form.hasDirectorySecret ? t('keepSecret') : field.placeholder"
                  />
                  <a-input
                    v-else
                    v-model:value="form.config[field.key]"
                    :placeholder="field.placeholder"
                    autocomplete="off"
                  />
                </a-form-item>
              </div>
              <a-form-item v-if="!isDataOnly" :label="t('redirectUrl')" required>
                <a-input v-model:value="form.config.redirectUrl" />
              </a-form-item>
              <a-form-item v-if="form.kind === 'beisen'" :label="t('beisenRootId')" required>
                <a-input
                  :value="form.config.rootIds[0] || ''"
                  @update:value="
                    (value: string) => form && (form.config.rootIds = value ? [value] : [])
                  "
                />
              </a-form-item>
            </template>
            <template v-else>
              <div class="identity-grid">
                <a-form-item v-if="form.kind !== 'wecom'" :label="t('appId')" required>
                  <a-input v-model:value="form.config.appId" />
                </a-form-item>
                <a-form-item
                  v-if="['wecom', 'dingtalk'].includes(form.kind)"
                  :label="t('corpId')"
                  required
                >
                  <a-input v-model:value="form.config.corpId" />
                </a-form-item>
                <a-form-item v-if="form.kind === 'wecom'" :label="t('agentId')" required>
                  <a-input v-model:value="form.config.agentId" />
                </a-form-item>
              </div>
              <a-form-item :label="t('redirectUrl')" required>
                <a-input v-model:value="form.config.redirectUrl" />
              </a-form-item>
              <a-form-item :label="t('rootIds')">
                <a-select
                  v-model:value="form.config.rootIds"
                  mode="tags"
                  :token-separators="[',']"
                />
              </a-form-item>
            </template>
            <a-form-item v-if="!isLoginOnly" :label="t(secretLabelKey)" :required="!form.hasSecret">
              <a-input-password
                v-model:value="form.config.secret"
                autocomplete="new-password"
                :placeholder="form.hasSecret ? t('keepSecret') : t(secretLabelKey)"
              />
            </a-form-item>
          </a-form>
        </a-tab-pane>
        <a-tab-pane v-if="!isLoginOnly" key="organization" :tab="t('organization.title')">
          <OrganizationFields
            ref="organizationFields"
            v-model="form.config"
            :disabled="!can('mapping') || !can('manage')"
            :source-id="form.id"
            :kind="form.kind"
            :key="`${form.id}:${form.kind}`"
          />
        </a-tab-pane>
        <a-tab-pane
          v-if="!isLoginOnly && form.id !== '0'"
          key="employees"
          :tab="t('employees.title')"
        >
          <DepartmentEmployees :source-id="form.id" />
        </a-tab-pane>
        <a-tab-pane key="mapping" :tab="t(isDataOnly ? 'syncSettings' : 'mapping')">
          <a-form layout="vertical" :disabled="!can('mapping') || !can('manage')">
            <template v-if="!isDataOnly">
              <a-form-item :label="t(isLoginOnly ? 'federationGroups' : 'allowedGroups')">
                <a-select v-model:value="form.config.allowedGroups" mode="tags" />
                <p class="identity-help">
                  {{ t(isLoginOnly ? 'federationGroupsHint' : 'groupsHint') }}
                </p>
              </a-form-item>
              <a-form-item :label="t(isLoginOnly ? 'loginAutoCreate' : 'autoCreate')">
                <a-switch v-model:checked="form.autoCreate" />
                <p class="identity-help">{{ t('autoHint') }}</p>
              </a-form-item>
              <div v-for="(mapping, index) in form.mappings" :key="index" class="identity-mapping">
                <a-input
                  v-model:value="mapping.externalGroup"
                  :placeholder="t(isLoginOnly ? 'federationGroups' : 'groupPlaceholder')"
                />
                <a-select
                  v-model:value="mapping.roleId"
                  :options="roleOptions"
                  show-search
                  option-filter-prop="label"
                  :placeholder="t('role')"
                />
                <a-button danger @click="form.mappings.splice(index, 1)">
                  {{ t('remove') }}
                </a-button>
              </div>
              <a-button class="my-4" @click="form.mappings.push({ externalGroup: '', roleId: '' })">
                {{ t('addMapping') }}
              </a-button>
            </template>
            <div class="identity-grid">
              <a-form-item v-if="!isLoginOnly" :label="t('syncInterval')">
                <a-input-number v-model:value="form.syncInterval" :min="300" :max="86400" />
              </a-form-item>
              <a-form-item
                v-if="!isDataOnly"
                :label="t(isLoginOnly ? 'loginValidity' : 'staleSeconds')"
              >
                <a-input-number v-model:value="form.staleSeconds" :min="60" :max="3600" />
              </a-form-item>
              <a-form-item v-if="!isDataOnly && !isLoginOnly" :label="t('maxRevokePercent')">
                <a-input-number v-model:value="form.maxRevokePercent" :min="0" :max="100" />
              </a-form-item>
            </div>
            <p class="identity-help">
              {{
                t(isLoginOnly ? 'federationSessionHint' : isDataOnly ? 'hrSyncHint' : 'syncHint')
              }}
            </p>
          </a-form>
        </a-tab-pane>
        <a-tab-pane
          key="accounts"
          :tab="t(isDataOnly ? 'employees' : 'accounts')"
          :disabled="form.id === '0'"
        >
          <div class="identity-toolbar">
            <a-input-search
              v-model:value="accountKeyword"
              style="width: 260px"
              :placeholder="t('accountSearch')"
              @search="
                subPaging.current = 1;
                readSub();
              "
            />
            <a-select
              v-model:value="accountStatus"
              allow-clear
              :options="IDENTITY_ACCOUNT_STATUSES.map((value) => ({ label: t(value), value }))"
              :placeholder="t('status')"
              style="width: 160px"
              @change="
                subPaging.current = 1;
                readSub();
              "
            />
            <a-button @click="readSub">{{ t('refresh') }}</a-button>
          </div>
          <a-table
            row-key="id"
            :columns="accountColumns"
            :data-source="accounts"
            :loading="busy"
            :pagination="subPaging"
            :scroll="{ x: 1260 }"
            @change="
              (p: { current?: number }) => {
                subPaging.current = p.current || 1;
                readSub();
              }
            "
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'status'">{{ t(record.status) }}</template>
              <template v-else-if="column.key === 'departmentIds'">
                {{ record.departmentIds?.join(', ') || '—' }}
              </template>
              <TableRowActions
                v-else-if="column.key === 'action' && !isDataOnly && can('bind')"
                :items="[
                  { key: 'bind', label: t('bind'), run: () => openBind(record) },
                  { key: 'revoke', label: t('revoke'), danger: true, run: () => revoke(record) },
                ]"
              />
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane v-if="!isLoginOnly" key="runs" :tab="t('runs')" :disabled="form.id === '0'">
          <div class="identity-toolbar">
            <a-button @click="readSub">{{ t('refresh') }}</a-button>
            <a-button v-if="can('sync')" type="primary" @click="preview">
              {{ t('preview') }}
            </a-button>
          </div>
          <!-- 有排队或运行中的记录时每 3 秒刷新一次，已有数据时不转圈，免得表格一直闪。 -->
          <a-table
            row-key="id"
            :columns="runColumns"
            :data-source="runs"
            :loading="busy && runs.length === 0"
            :pagination="subPaging"
            :scroll="{ x: 900 }"
            @change="
              (p: { current?: number }) => {
                subPaging.current = p.current || 1;
                readSub();
              }
            "
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'status' || column.key === 'mode'">
                {{ t(record[column.key]) }}
              </template>
              <template v-else-if="['users', 'departments', 'revoked'].includes(column.key)">
                {{ runCount(record.summary, column.key) }}
              </template>
              <TableRowActions
                v-else-if="column.key === 'action'"
                :items="[{ key: 'changes', label: t('changes'), run: () => openPreview(record) }]"
              />
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </template>
    <template #footer>
      <a-space style="float: inline-end">
        <a-button v-if="form?.kind === 'saml' && form.id !== '0'" @click="downloadMetadata">
          {{ t('samlMetadata') }}
        </a-button>
        <a-button v-if="form?.id !== '0' && can('test')" @click="testOpen = true">
          {{ t(isLoginOnly ? 'protocolTest' : isDataOnly ? 'directoryTest' : 'test') }}
        </a-button>
        <a-button @click="drawer = false">{{ t('close') }}</a-button>
        <a-button
          v-if="can('manage') && can('mapping')"
          type="primary"
          :loading="busy"
          @click="save"
        >
          {{ t('save') }}
        </a-button>
      </a-space>
    </template>
  </a-drawer>
  <a-modal
    v-model:open="previewOpen"
    :title="t('changes')"
    width="min(1050px, 96vw)"
    :footer="null"
  >
    <a-alert class="mb-4" :message="selectedRun?.errorMessage || t('previewHint')" type="info" />
    <a-table
      :columns="itemColumns"
      :data-source="items"
      :loading="itemsLoading"
      :pagination="itemPaging"
      :scroll="{ x: 900 }"
      row-key="id"
      @change="
        (p: { current?: number }) => {
          itemPaging.current = p.current || 1;
          readItems();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'action' || column.key === 'objectType'">
          {{ t(record[column.key]) }}
        </template>
      </template>
    </a-table>
    <a-button
      v-if="selectedRun?.status === 'ready' && can('sync') && can('mapping')"
      type="primary"
      @click="apply(selectedRun)"
    >
      {{ t('apply') }}
    </a-button>
  </a-modal>
  <a-modal centered v-model:open="bindOpen" :title="t('bind')" @ok="bind">
    <a-alert class="mb-4" type="warning" :message="t('bindHint')" />
    <p v-if="!isLoginOnly" class="mb-4 text-muted-foreground">
      {{ t('directoryBindPersonnelHint') }}
    </p>
    <a-select
      v-model:value="bindUserId"
      style="width: 100%"
      show-search
      :filter-option="false"
      :options="userOptions"
      @search="searchUsers"
    />
  </a-modal>
  <a-modal
    centered
    v-model:open="testOpen"
    :title="t(isLoginOnly ? 'protocolTest' : isDataOnly ? 'directoryTest' : 'test')"
    :confirm-loading="busy"
    :ok-text="t(isLoginOnly ? 'protocolTest' : isDataOnly ? 'directoryTest' : 'test')"
    @ok="test"
    @cancel="testPassword = ''"
  >
    <a-alert class="mb-4" :message="t(isDataOnly ? 'hrTestHint' : 'testHint')" type="info" />
    <a-form v-if="form?.kind === 'ldap'" layout="vertical">
      <a-form-item :label="t('username')">
        <a-input v-model:value="testUser" autocomplete="off" />
      </a-form-item>
      <a-form-item :label="t('password')">
        <a-input-password v-model:value="testPassword" autocomplete="new-password" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
<style scoped>
.identity-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
}

.identity-help {
  margin-top: 8px;
  font-size: 12px;
  color: var(--ant-color-text-secondary);
}

.identity-mapping {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 12px;
  margin-bottom: 12px;
}

.identity-toolbar {
  display: flex;
  gap: 16px;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}

@media (max-width: 640px) {
  .identity-grid {
    grid-template-columns: 1fr;
  }

  .identity-mapping {
    grid-template-columns: 1fr;
  }

  .identity-toolbar {
    flex-wrap: wrap;
  }
}
</style>
