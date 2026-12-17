<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  deleteCertificateAuthorityApi,
  getAgentConfigurationsApi,
  getCertificateAuthoritiesApi,
  getRuntimeEnvironmentOptionsApi,
  setAgentConfigurationStatusApi,
  setCertificateAuthorityStatusApi,
} from '#/api/agent-manager';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { LIST_WIDTH } from '#/utils/list-column-width';

import AuthorityEditor from './components/authority-editor.vue';
import ConfigurationEditor from './components/configuration-editor.vue';
import GatewayCertificatePanel from './components/gateway-certificate-panel.vue';
import PackageDialog from './components/package-dialog.vue';

defineOptions({ name: 'AgentConfiguration' });

const { hasAccessByCodes } = useAccess();
const userStore = useUserStore();
const isPlatformTenant = computed(() => userStore.userInfo?.tenantId === 'default');
const canViewConfigurations = computed(() =>
  hasAccessByCodes([
    'agent-manager:configuration:list',
    'agent-manager:configuration:manage',
    'agent-manager:configuration:package',
  ]),
);
const canViewAuthorities = computed(() =>
  hasAccessByCodes([
    'agent-manager:configuration:list',
    'agent-manager:configuration:manage',
    'agent-manager:ca:manage',
  ]),
);
const canManageGatewayCertificate = computed(
  () => isPlatformTenant.value && hasAccessByCodes(['agent-manager:configuration:manage']),
);
const canViewPage = computed(
  () =>
    canViewConfigurations.value || canViewAuthorities.value || canManageGatewayCertificate.value,
);
const activeTab = ref('configuration');
const loading = ref(false);

const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const configurations = ref<AgentManagerApi.AgentConfiguration[]>([]);
const authorities = ref<AgentManagerApi.CertificateAuthority[]>([]);

const configurationPagination = reactive({ current: 1, pageSize: 20, total: 0 });
const authorityPagination = reactive({ current: 1, pageSize: 20, total: 0 });
const configurationFilter = reactive({ environmentId: undefined as string | undefined });
const authorityFilter = reactive({ environmentId: undefined as string | undefined });

const environmentOptions = computed(() =>
  environments.value.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const configurationColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'environmentName',
    title: $t('agent-manager.common.environment'),
    width: 220,
  },
  { dataIndex: 'agentType', title: $t('agent-manager.common.agentType'), width: 110 },
  {
    align: 'right' as const,
    dataIndex: 'certificateValidityDays',
    title: $t('agent-manager.configuration.certificateValidity'),
    width: 160,
  },
  { dataIndex: 'revision', title: $t('agent-manager.configuration.revision'), width: 190 },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 340 },
]);
const authorityColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    title: $t('agent-manager.ca.name'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 200 },
  { dataIndex: 'fingerprint', title: $t('agent-manager.ca.fingerprint'), width: 280 },
  { dataIndex: 'validity', title: $t('agent-manager.ca.validity'), width: 260 },
  { dataIndex: 'privateKeyConfigured', title: $t('agent-manager.ca.privateKey'), width: 190 },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 220 },
]);
const {
  clearSelection: clearConfigurationBatchSelection,
  handleBatchStatus: handleConfigurationBatchStatus,
  loadingAction: configurationBatchLoadingAction,
  rowSelection: configurationBatchRowSelection,
  selectedRowKeys: configurationBatchSelectedRowKeys,
} = useTableBatchSelection<AgentManagerApi.AgentConfiguration>({
  onSuccess: loadConfigurations,
  statusRequest: setAgentConfigurationStatusApi,
});
const {
  clearSelection: clearAuthorityBatchSelection,
  handleBatchDelete: handleAuthorityBatchDelete,
  handleBatchStatus: handleAuthorityBatchStatus,
  loadingAction: authorityBatchLoadingAction,
  rowSelection: authorityBatchRowSelection,
  selectedRowKeys: authorityBatchSelectedRowKeys,
  selectedRows: authorityBatchSelectedRows,
} = useTableBatchSelection<AgentManagerApi.CertificateAuthority>({
  deleteRequest: deleteCertificateAuthorityApi,
  onSuccess: loadAuthorities,
  statusRequest: setCertificateAuthorityStatusApi,
});

async function loadEnvironments() {
  const result = await getRuntimeEnvironmentOptionsApi();
  environments.value = result.items;
}

async function loadConfigurations() {
  loading.value = true;
  try {
    const data = await getAgentConfigurationsApi({
      environmentId: configurationApplied.value.environmentId,
      page: configurationPagination.current,
      pageSize: configurationPagination.pageSize,
    });
    configurations.value = data.items;
    configurationPagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function configurationTableChange(page: { current: number; pageSize: number }) {
  configurationPagination.current = page.current;
  configurationPagination.pageSize = page.pageSize;
  loadConfigurations();
}

async function loadAuthorities() {
  loading.value = true;
  try {
    const data = await getCertificateAuthoritiesApi({
      environmentId: authorityApplied.value.environmentId,
      page: authorityPagination.current,
      pageSize: authorityPagination.pageSize,
    });
    authorities.value = data.items;
    authorityPagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function authorityTableChange(page: { current: number; pageSize: number }) {
  authorityPagination.current = page.current;
  authorityPagination.pageSize = page.pageSize;
  loadAuthorities();
}

const {
  applied: configurationApplied,
  refresh: refreshConfigurations,
  search: searchConfigurations,
} = useListQuery({
  filters: () => configurationFilter,
  load: loadConfigurations,
  pagination: configurationPagination,
  clearSelection: clearConfigurationBatchSelection,
});

function resetConfigurationFilter() {
  configurationFilter.environmentId = undefined;
  searchConfigurations();
}

const {
  applied: authorityApplied,
  refresh: refreshAuthorities,
  search: searchAuthorities,
} = useListQuery({
  filters: () => authorityFilter,
  load: loadAuthorities,
  pagination: authorityPagination,
  clearSelection: clearAuthorityBatchSelection,
});

function resetAuthorityFilter() {
  authorityFilter.environmentId = undefined;
  searchAuthorities();
}

async function changeAuthorityStatus(item: AgentManagerApi.CertificateAuthority, enabled: boolean) {
  await setCertificateAuthorityStatusApi([item.id], enabled);
  message.success($t('agent-manager.common.statusChanged'));
  await loadAuthorities();
}

async function changeConfigurationStatus(
  item: AgentManagerApi.AgentConfiguration,
  enabled: boolean,
) {
  await setAgentConfigurationStatusApi([item.id], enabled);
  message.success($t('agent-manager.common.statusChanged'));
  await loadConfigurations();
}

function removeAuthority(item: AgentManagerApi.CertificateAuthority) {
  Modal.confirm({
    content: $t('agent-manager.ca.deleteConfirm', { name: item.name }),
    title: $t('agent-manager.common.delete'),
    async onOk() {
      await deleteCertificateAuthorityApi([item.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearAuthorityBatchSelection();
      message.success($t('agent-manager.common.deleted'));
      await loadAuthorities();
    },
  });
}

onMounted(async () => {
  if (!canViewConfigurations.value && canViewAuthorities.value) activeTab.value = 'ca';
  if (
    !canViewConfigurations.value &&
    !canViewAuthorities.value &&
    canManageGatewayCertificate.value
  ) {
    activeTab.value = 'gateway-certificate';
  }
  await loadEnvironments();
  await loadPermittedLists();
});

// 只加载有权限查看的列表，没有权限的列表后端会拒绝。
function loadPermittedLists() {
  return Promise.all([
    canViewConfigurations.value ? loadConfigurations() : Promise.resolve(),
    canViewAuthorities.value ? loadAuthorities() : Promise.resolve(),
  ]);
}

function handleDataViewChange() {
  clearConfigurationBatchSelection();
  clearAuthorityBatchSelection();
  configurationPagination.current = 1;
  authorityPagination.current = 1;
  void loadPermittedLists();
}

useFieldAccess('agent-manager:configuration');

const configurationEditor = ref<InstanceType<typeof ConfigurationEditor>>();
const authorityEditor = ref<InstanceType<typeof AuthorityEditor>>();
const packageDialog = ref<InstanceType<typeof PackageDialog>>();
async function reloadConfiguration() {
  await Promise.all([loadConfigurations(), loadEnvironments()]);
}
</script>

<template>
  <BusinessDataView
    :title="$t('agent-manager.configuration.title')"
    :description="$t('agent-manager.configuration.description')"
    fill
    resource="agent-manager:configuration"
    :resources="[
      'agent-manager:configuration',
      'agent-manager:ca',
      'agent-manager:certificate',
      'agent-manager:enrollment',
    ]"
    @restored="loadPermittedLists"
    @change="handleDataViewChange"
  >
    <div v-if="canViewPage">
      <a-tabs v-model:active-key="activeTab">
        <a-tab-pane
          v-if="canViewConfigurations"
          key="configuration"
          :tab="$t('agent-manager.configuration.tab')"
        >
          <ListPageToolbar class="mb-4">
            <template #search>
              <a-form layout="inline" @submit.prevent="searchConfigurations">
                <a-form-item :label="$t('agent-manager.common.environment')">
                  <a-select
                    v-model:value="configurationFilter.environmentId"
                    :options="environmentOptions"
                    :placeholder="$t('agent-manager.common.allEnvironments')"
                    allow-clear
                    style="width: 260px"
                  />
                </a-form-item>
                <a-form-item>
                  <ListSearchActions
                    :loading="loading"
                    @reset="resetConfigurationFilter"
                    @refresh="refreshConfigurations"
                  />
                </a-form-item>
              </a-form>
            </template>
            <template #batch>
              <TableBatchActions
                allow-status
                :loading-action="configurationBatchLoadingAction"
                :selected-count="configurationBatchSelectedRowKeys.length"
                status-access-code="agent-manager:configuration:manage"
                @clear="clearConfigurationBatchSelection"
                @disable="handleConfigurationBatchStatus(false)"
                @enable="handleConfigurationBatchStatus(true)"
              />
            </template>
          </ListPageToolbar>

          <a-table
            :columns="configurationColumns"
            :data-source="configurations"
            :loading="loading"
            :pagination="configurationPagination"
            :scroll="{ x: 'max-content' }"
            :row-selection="configurationBatchRowSelection"
            row-key="id"
            @change="configurationTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'environmentName'">
                <div class="font-medium">{{ record.environmentName }}</div>
                <div class="font-mono text-xs text-muted-foreground">
                  {{ record.environmentCode }}
                </div>
              </template>
              <template v-else-if="column.dataIndex === 'agentType'">
                <a-tag>{{ record.agentType }}</a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'certificateValidityDays'">
                {{
                  $t('agent-manager.configuration.validityDaysValue', {
                    days: record.certificateValidityDays,
                  })
                }}
              </template>
              <template v-else-if="column.dataIndex === 'status'">
                <TableStatusSwitch
                  v-access:code="'agent-manager:configuration:manage'"
                  :checked="record.status === 'enabled'"
                  :request="(checked: boolean) => changeConfigurationStatus(record, checked)"
                />
              </template>
              <template v-else-if="column.key === 'action'">
                <a-space :size="2">
                  <a-button
                    v-access:code="'agent-manager:configuration:manage'"
                    size="small"
                    type="link"
                    @click="configurationEditor?.open(record)"
                  >
                    {{ $t('agent-manager.common.edit') }}
                  </a-button>
                  <a-tooltip
                    :title="
                      record.status !== 'enabled'
                        ? $t('agent-manager.configuration.readinessReasons.configuration_disabled')
                        : !record.certificateAuthorityId
                          ? $t(
                              'agent-manager.configuration.readinessReasons.certificate_authority_missing',
                            )
                          : undefined
                    "
                  >
                    <span>
                      <a-button
                        v-access:code="'agent-manager:configuration:package'"
                        :disabled="record.status !== 'enabled' || !record.certificateAuthorityId"
                        size="small"
                        type="link"
                        @click="packageDialog?.open(record)"
                      >
                        {{ $t('agent-manager.configuration.downloadPackage') }}
                      </a-button>
                    </span>
                  </a-tooltip>
                </a-space>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane v-if="canViewAuthorities" key="ca" :tab="$t('agent-manager.ca.tab')">
          <a-alert
            class="mb-4"
            :message="$t('agent-manager.ca.securityWarning')"
            show-icon
            type="warning"
          />
          <ListPageToolbar class="mb-4">
            <template #search>
              <a-form layout="inline" @submit.prevent="searchAuthorities">
                <a-form-item :label="$t('agent-manager.common.environment')">
                  <a-select
                    v-model:value="authorityFilter.environmentId"
                    :options="environmentOptions"
                    :placeholder="$t('agent-manager.common.allEnvironments')"
                    allow-clear
                    style="width: 260px"
                  />
                </a-form-item>
                <a-form-item>
                  <ListSearchActions
                    :loading="loading"
                    @reset="resetAuthorityFilter"
                    @refresh="refreshAuthorities"
                  />
                </a-form-item>
              </a-form>
            </template>
            <template #actions>
              <ListCreateButton
                v-access:code="'agent-manager:ca:manage'"
                @click="authorityEditor?.open()"
              >
                {{ $t('agent-manager.ca.add') }}
              </ListCreateButton>
            </template>
            <template #batch>
              <TableBatchActions
                allow-delete
                allow-disable
                :disable-disabled="
                  !authorityBatchSelectedRows.every((record) => record.status !== 'revoked')
                "
                allow-enable
                :enable-disabled="
                  !authorityBatchSelectedRows.every((record) => record.status !== 'revoked')
                "
                delete-access-code="agent-manager:ca:manage"
                :loading-action="authorityBatchLoadingAction"
                :selected-count="authorityBatchSelectedRowKeys.length"
                status-access-code="agent-manager:ca:manage"
                @clear="clearAuthorityBatchSelection"
                @delete="handleAuthorityBatchDelete"
                @disable="handleAuthorityBatchStatus(false)"
                @enable="handleAuthorityBatchStatus(true)"
              />
            </template>
          </ListPageToolbar>

          <a-table
            :columns="authorityColumns"
            data-field-resource="agent-manager:ca"
            :data-source="authorities"
            :loading="loading"
            :pagination="authorityPagination"
            :scroll="{ x: 'max-content' }"
            :row-selection="authorityBatchRowSelection"
            row-key="id"
            @change="authorityTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'name'">
                <div class="font-medium">{{ record.name }}</div>
                <div class="font-mono text-xs text-muted-foreground">
                  {{ record.serialNumber }}
                </div>
              </template>
              <template v-else-if="column.dataIndex === 'fingerprint'">
                <span class="font-mono text-xs">{{ record.fingerprint }}</span>
              </template>
              <template v-else-if="column.dataIndex === 'validity'">
                <div>{{ formatDateTime(record.notBefore) }}</div>
                <div>{{ formatDateTime(record.notAfter) }}</div>
              </template>
              <template v-else-if="column.dataIndex === 'privateKeyConfigured'">
                <a-tag :color="record.privateKeyConfigured ? 'green' : 'red'">
                  {{
                    record.privateKeyConfigured
                      ? $t('agent-manager.common.yes')
                      : $t('agent-manager.common.no')
                  }}
                </a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'status'">
                <TableStatusSwitch
                  v-if="record.status !== 'revoked'"
                  v-access:code="'agent-manager:ca:manage'"
                  :checked="record.status === 'enabled'"
                  :request="(checked: boolean) => changeAuthorityStatus(record, checked)"
                />
                <a-tag v-else color="red">
                  {{ $t(`agent-manager.status.${record.status}`) }}
                </a-tag>
              </template>
              <template v-else-if="column.key === 'action'">
                <a-space :size="2">
                  <a-button
                    v-access:code="'agent-manager:ca:manage'"
                    size="small"
                    type="link"
                    @click="authorityEditor?.open(record)"
                  >
                    {{ $t('agent-manager.common.edit') }}
                  </a-button>
                  <a-button
                    v-access:code="'agent-manager:ca:manage'"
                    danger
                    size="small"
                    type="link"
                    @click="removeAuthority(record)"
                  >
                    {{ $t('agent-manager.common.delete') }}
                  </a-button>
                </a-space>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane
          v-if="canManageGatewayCertificate"
          key="gateway-certificate"
          :tab="$t('agent-manager.gatewayCertificate.tab')"
        >
          <GatewayCertificatePanel />
        </a-tab-pane>
      </a-tabs>

      <ConfigurationEditor
        ref="configurationEditor"
        :environments="environments"
        :reload="reloadConfiguration"
      />
      <AuthorityEditor
        ref="authorityEditor"
        :environments="environments"
        :reload="loadAuthorities"
      />
      <PackageDialog ref="packageDialog" />
    </div>
  </BusinessDataView>
</template>
