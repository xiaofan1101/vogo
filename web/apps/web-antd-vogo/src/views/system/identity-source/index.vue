<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type {
  IdentityAccount,
  IdentityKind,
  IdentityRun,
  IdentitySource,
} from '#/api/system/identity-source';
import type { RoleApi } from '#/api/system/role';

import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  createIdentitySourceApi,
  deleteIdentitySourceApi,
  getIdentityAccountsApi,
  getIdentityMetadataApi,
  getIdentityRunsApi,
  getIdentitySourceApi,
  getIdentitySourcesApi,
  previewIdentitySourceApi,
  revokeIdentityAccountApi,
  setIdentitySourceStatusApi,
  updateIdentitySourceApi,
} from '#/api/system/identity-source';
import { getRoleListApi } from '#/api/system/role';
import BusinessDataView from '#/components/business-data-view.vue';
import DictTag from '#/components/dict-tag.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useListQuery } from '#/composables/use-list-query';
import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';

import DepartmentEmployees from '../dept/employees.vue';
import AccountBindDialog from './components/account-bind-dialog.vue';
import ConnectionTestDialog from './components/connection-test-dialog.vue';
import MappingFields from './components/mapping-fields.vue';
import RunPreviewDialog from './components/run-preview-dialog.vue';
import FederationFields from './federation-fields.vue';
import { defaultFederation, ldapFlavorDefaults, newIdentitySource } from './identity-defaults';
import { IDENTITY_ACCOUNT_STATUSES, runCount } from './identity-display';
import OrganizationFields from './organization-fields.vue';
import {
  dataOnly,
  enterpriseKinds,
  federationKinds,
  loginOnly,
  providerFields,
} from './provider-fields';
import { useIdentityColumns } from './use-identity-columns';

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
const paging = reactive({ current: 1, pageSize: 10, total: 0 });
const drawer = ref(false);
const organizationFields = ref<InstanceType<typeof OrganizationFields>>();
const tab = ref('base');
const form = ref<IdentitySource>();
const savingSource = shallowRef<IdentitySource>();
const saving = computed(() => !!savingSource.value && savingSource.value === form.value);
const fieldsDisabled = computed(() => saving.value || !can('manage') || !can('mapping'));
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
const previewingSources = reactive(new Set<string>());
const syncRunning = ref(false);
const subLoading = ref(false);
const subPaging = reactive({ current: 1, pageSize: 10, total: 0 });
const accountKeyword = ref('');
const accountStatus = ref<string>();
const selectedRun = ref<IdentityRun>();
const previewOpen = ref(false);
const bindOpen = ref(false);
const binding = ref<IdentityAccount>();
const testOpen = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;
let listRequest = 0;
let subRequest = 0;
let editRequest = 0;

const { accountColumns, columns, runColumns } = useIdentityColumns(isDataOnly);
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
  const request = ++listRequest;
  busy.value = true;
  try {
    const data = await getIdentitySourcesApi({
      keyword: applied.value.keyword,
      page: paging.current,
      pageSize: paging.pageSize,
    });
    if (request !== listRequest) return;
    rows.value = data.items;
    paging.total = data.total;
  } finally {
    if (request === listRequest) busy.value = false;
  }
}
async function edit(row?: IdentitySource) {
  // 旧版本尚未提交时不能再为同一条记录拉取编辑副本，新建和其他来源不受影响。
  if (row && row.id === savingSource.value?.id) return;
  const request = ++editRequest;
  const source = row ? await getIdentitySourceApi(row.id) : newIdentitySource();
  if (request !== editRequest) return;
  form.value = source;
  tab.value = 'base';
  drawer.value = true;
  if (can('mapping')) {
    const result = await getRoleListApi({ page: 1, pageSize: 1000 });
    if (request === editRequest) roles.value = result.items;
  }
}
function switchKind(value: IdentityKind) {
  if (!form.value) return;
  form.value.kind = value;
  form.value.config = { ...newIdentitySource().config, kind: value };
  if (loginOnly(value)) {
    delete form.value.config.organization;
    form.value.config.federation = defaultFederation(value);
  }
  form.value.mappings = [];
  form.value.autoCreate = false;
  form.value.hasSecret = false;
  form.value.hasDirectorySecret = false;
}
function switchFlavor(value: string) {
  if (!form.value) return;
  Object.assign(form.value.config, ldapFlavorDefaults(value));
}
async function save() {
  const source = form.value;
  if (!drawer.value || !source || savingSource.value) return;
  if (organizationFields.value && !organizationFields.value.validate()) return;
  savingSource.value = source;
  // 新建草稿的 id 都是 0，只锁定和回填发起保存的表单。
  const isCurrent = () => drawer.value && form.value === source;
  try {
    // 新建草稿的 id 是 '0'（见 newIdentitySource），不能当作已有记录走修改接口。
    const { id: recordId, ...writeFields } = source;
    const data =
      recordId === '0'
        ? await createIdentitySourceApi(writeFields)
        : await updateIdentitySourceApi({ ...writeFields, id: recordId });
    message.success(t('saved'));
    if (isCurrent()) {
      try {
        const saved = await getIdentitySourceApi(data.id);
        if (isCurrent()) form.value = saved;
      } catch {
        // 请求层已提示回读失败。原表单仍带新建标记或旧版本，不能再次提交。
        if (isCurrent()) {
          drawer.value = false;
          form.value = undefined;
        }
      }
    }
  } catch (error) {
    if (error instanceof StepUpInterrupted) return;
    throw error;
  } finally {
    savingSource.value = undefined;
  }
  await load();
}
async function downloadMetadata() {
  const id = form.value?.id;
  if (!id || id === '0') return;
  const { xml } = await getIdentityMetadataApi(id);
  const url = URL.createObjectURL(new Blob([xml], { type: 'application/samlmetadata+xml' }));
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `saml-sp-${id}.xml`;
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
function invalidateRecords() {
  subRequest++;
  if (timer) clearTimeout(timer);
  subLoading.value = false;
}

// 抽屉销毁后页面仍在，切换来源时连同之前的选中行、确认弹窗一起清空。
watch(
  [drawer, () => form.value?.id],
  () => {
    invalidateRecords();
    accounts.value = [];
    accountKeyword.value = '';
    accountStatus.value = undefined;
    runs.value = [];
    syncRunning.value = false;
    subPaging.current = 1;
    subPaging.total = 0;
    previewOpen.value = false;
    testOpen.value = false;
    selectedRun.value = undefined;
    bindOpen.value = false;
    binding.value = undefined;
  },
  { flush: 'sync' },
);

async function readSub(current = subPaging.current, pageSize = subPaging.pageSize) {
  invalidateRecords();
  const sourceId = form.value?.id;
  const activeTab = tab.value;
  if (!drawer.value || !sourceId || sourceId === '0' || !['accounts', 'runs'].includes(activeTab))
    return;
  const request = subRequest;
  const params = { sourceId, page: current, pageSize };
  // 页码只和成功加载的记录一起更新。切换页、大小或刷新失败时仍显示原来那一页。
  function setPage(total: number) {
    Object.assign(subPaging, { current, pageSize, total });
  }
  function trackLatest(items: IdentityRun[]) {
    if (request !== subRequest) return;
    syncRunning.value = items.some((run) => ['queued', 'running'].includes(run.status));
  }
  subLoading.value = true;
  try {
    if (activeTab === 'accounts') {
      const data = await getIdentityAccountsApi({
        ...params,
        keyword: accountKeyword.value,
        status: accountStatus.value,
      });
      if (request !== subRequest) return;
      accounts.value = data.items;
      setPage(data.total);
    } else {
      const page = getIdentityRunsApi(params);
      // 最新任务独立更新轮询状态。任一请求失败或较慢都不丢弃另一个请求的结果。
      const latest = current === 1 ? page : getIdentityRunsApi({ sourceId, page: 1, pageSize: 1 });
      await Promise.allSettled([
        latest.then((data) => trackLatest(data.items)),
        page.then((data) => {
          if (request !== subRequest) return;
          runs.value = data.items;
          setPage(data.total);
          if (previewOpen.value) {
            const id = selectedRun.value?.id;
            selectedRun.value = data.items.find((row) => row.id === id);
            if (!selectedRun.value) previewOpen.value = false;
          }
        }),
      ]);
    }
  } catch {
    // 请求层已提示。保留原页和已知的在途状态。
  } finally {
    if (request === subRequest) {
      subLoading.value = false;
      if (activeTab === 'runs' && syncRunning.value) timer = setTimeout(readSub, 3000);
    }
  }
}
function changeSubPage(page: TablePaginationConfig) {
  void readSub(page.current ?? 1, page.pageSize);
}
function changeTab() {
  accounts.value = [];
  runs.value = [];
  subPaging.current = 1;
  subPaging.total = 0;
  void readSub();
}
async function preview() {
  const id = form.value?.id;
  if (!id || id === '0' || previewingSources.has(id) || syncRunning.value || subLoading.value)
    return;
  previewingSources.add(id);
  try {
    await previewIdentitySourceApi(id);
    message.success(t('previewQueued'));
    // 入队提示属于本次提交，刷新只针对仍在查看这个来源的同步记录。
    if (!drawer.value || form.value?.id !== id || tab.value !== 'runs') return;
    syncRunning.value = true;
    await readSub(1);
  } catch {
    // 请求层已提示入队失败，允许重试。
  } finally {
    previewingSources.delete(id);
  }
}
function openPreview(run: IdentityRun) {
  if (run.sourceId !== form.value?.id) return;
  selectedRun.value = run;
  previewOpen.value = true;
}
async function afterApply(sourceId: string) {
  if (drawer.value && form.value?.id === sourceId && tab.value === 'runs') await readSub();
  await load();
}
function openBind(row: IdentityAccount) {
  if (row.sourceId !== form.value?.id) return;
  binding.value = row;
  bindOpen.value = true;
}
async function afterBind(sourceId: string) {
  message.success(t('pendingVerification'));
  if (drawer.value && form.value?.id === sourceId && tab.value === 'accounts') await readSub();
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
  if (row.sourceId !== form.value?.id) return;
  Modal.confirm({
    title: t('revokeConfirm'),
    content: row.username,
    async onOk() {
      try {
        await revokeIdentityAccountApi(row.id);
        if (drawer.value && form.value?.id === row.sourceId && tab.value === 'accounts')
          await readSub();
      } catch (error) {
        if (!(error instanceof StepUpInterrupted)) throw error;
      }
    },
  });
}
onMounted(load);
onBeforeUnmount(() => {
  // 仍在入队或读取详情的请求可能在页面离开后完成，不能再打开抽屉或启动新轮询。
  editRequest++;
  drawer.value = false;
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
        (p: TablePaginationConfig) => {
          paging.current = p.current ?? 1;
          paging.pageSize = p.pageSize ?? paging.pageSize;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'kind'">{{ t(record.kind) }}</template>
        <template v-else-if="column.key === 'status' && can('manage')">
          <TableStatusSwitch
            :checked="record.status === 1"
            :disabled="savingSource?.id === record.id"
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
            {
              key: 'configure',
              label: t('configure'),
              disabled: savingSource?.id === record.id,
              run: () => edit(record),
            },
            {
              key: 'delete',
              label: $t('system.texts.delete'),
              access: 'system:identity-source:manage',
              visible: record.status !== 1,
              disabled: savingSource?.id === record.id,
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
    :push="false"
    :title="form?.name || t('add')"
    :destroy-on-close="true"
  >
    <template v-if="form">
      <a-tabs v-model:active-key="tab" @change="changeTab">
        <a-tab-pane key="base" :tab="t('base')">
          <a-form layout="vertical" :disabled="fieldsDisabled">
            <div class="identity-grid">
              <a-form-item :label="t('name')" required>
                <a-input v-model:value="form.name" :maxlength="64" />
              </a-form-item>
              <a-form-item :label="t('kind')">
                <a-select
                  :value="form.kind"
                  :disabled="fieldsDisabled || form.id !== '0'"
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
            :disabled="fieldsDisabled"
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
          <MappingFields
            v-model:form="form"
            :data-only="isDataOnly"
            :disabled="fieldsDisabled"
            :login-only="isLoginOnly"
            :role-options="roleOptions"
          />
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
              @search="readSub(1)"
            />
            <a-select
              v-model:value="accountStatus"
              allow-clear
              :options="IDENTITY_ACCOUNT_STATUSES.map((value) => ({ label: t(value), value }))"
              :placeholder="t('status')"
              style="width: 160px"
              @change="readSub(1)"
            />
            <a-button @click="readSub()">{{ t('refresh') }}</a-button>
          </div>
          <a-table
            row-key="id"
            :columns="accountColumns"
            :data-source="accounts"
            :loading="subLoading"
            :pagination="subPaging"
            :scroll="{ x: 1260 }"
            @change="changeSubPage"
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
            <a-button @click="readSub()">{{ t('refresh') }}</a-button>
            <a-button
              v-if="can('sync')"
              type="primary"
              :loading="previewingSources.has(form.id)"
              :disabled="syncRunning || subLoading"
              @click="preview"
            >
              {{ t('preview') }}
            </a-button>
          </div>
          <!-- 有排队或运行中的记录时每 3 秒刷新一次，已有数据时不转圈，免得表格一直闪。 -->
          <a-table
            row-key="id"
            :columns="runColumns"
            :data-source="runs"
            :loading="subLoading && runs.length === 0"
            :pagination="subPaging"
            :scroll="{ x: 900 }"
            @change="changeSubPage"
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
          :loading="saving"
          :disabled="!!savingSource"
          @click="save"
        >
          {{ t('save') }}
        </a-button>
      </a-space>
    </template>
  </a-drawer>
  <RunPreviewDialog
    v-model:open="previewOpen"
    :can-apply="can('sync') && can('mapping')"
    :data-only="isDataOnly"
    :run="selectedRun"
    @applied="afterApply"
  />
  <AccountBindDialog
    v-model:open="bindOpen"
    :login-only="isLoginOnly"
    :record="binding"
    @success="afterBind"
  />
  <ConnectionTestDialog
    v-if="form"
    v-model:open="testOpen"
    :data-only="isDataOnly"
    :kind="form.kind"
    :login-only="isLoginOnly"
    :source-id="form.id"
  />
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

  .identity-toolbar {
    flex-wrap: wrap;
  }
}
</style>
