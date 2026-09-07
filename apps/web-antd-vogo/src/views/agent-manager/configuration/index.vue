<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';
import { downloadFileFromBlob } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  type AgentManagerApi,
  deleteCertificateAuthorityApi,
  downloadAgentPackageApi,
  getAgentConfigurationsApi,
  getAgentPackageReadinessApi,
  getCertificateAuthoritiesApi,
  getPlatformGatewayCertificateApi,
  getRuntimeEnvironmentOptionsApi,
  saveAgentConfigurationApi,
  saveCertificateAuthorityApi,
  savePlatformGatewayCertificateApi,
  setAgentConfigurationStatusApi,
  setCertificateAuthorityStatusApi,
  testAgentSecretApi,
} from '#/api/agent-manager';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import { authMethods, validateSecretSettings } from './secret-setting-options';
import SecretSettingsEditor from './secret-settings-editor.vue';

defineOptions({ name: 'AgentConfiguration' });

interface DownloadedPackageMetadata {
  fileName: string;
  sha256?: string;
  version?: string;
}

const readinessReasonCodes = new Set([
  'certificate_authority_missing',
  'certificate_authority_unavailable',
  'certificate_private_key_unavailable',
  'configuration_disabled',
  'configuration_not_found',
  'environment_unavailable',
  'no_available_target',
  'template_invalid',
  'template_missing',
]);
const secretTestErrorCodes = new Set([
  'configuration_not_found',
  'kms_authentication_failed',
  'kms_decryption_failed',
  'kms_provider_unavailable',
  'secret_not_found',
]);
const gatewayCertificateReasonCodes = new Set([
  'certificate_missing',
  'certificate_unavailable',
  'gateway_context_closed',
  'gateway_disabled',
  'gateway_not_initialized',
  'gateway_not_running',
  'gateway_serve_failed',
  'gateway_start_failed',
]);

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
const saving = ref(false);
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const configurations = ref<AgentManagerApi.AgentConfiguration[]>([]);
const authorities = ref<AgentManagerApi.CertificateAuthority[]>([]);
const configurationAuthorities = ref<AgentManagerApi.CertificateAuthority[]>([]);
const configurationEditorOpen = ref(false);
const packageDialogOpen = ref(false);
const packaging = ref(false);
const packageReadinessLoading = ref(false);
const packageReadinessError = ref('');
const packageReadiness = ref<AgentManagerApi.ConfigurationPackageReadiness>();
const downloadedPackageMetadata = ref<DownloadedPackageMetadata>();
const packageConfiguration = ref<AgentManagerApi.AgentConfiguration>();
const secretTestingKey = ref('');
const authorityEditorOpen = ref(false);
const editingAuthority = ref<AgentManagerApi.CertificateAuthority>();
const configurationHadSecrets = ref(false);
const gatewayCertificate = ref<AgentManagerApi.PlatformGatewayCertificateStatus>();
const gatewayCertificateEditorOpen = ref(false);
const gatewayCertificateLoading = ref(false);
const gatewayCertificateSaving = ref(false);
const gatewayCertificateError = ref('');
const gatewayCertificateFormRef = ref();
const configurationFormRef = ref();
const authorityFormRef = ref();
const configurationPagination = reactive({ current: 1, pageSize: 20, total: 0 });
const authorityPagination = reactive({ current: 1, pageSize: 20, total: 0 });
const configurationFilter = reactive({ environmentId: undefined as string | undefined });
const authorityFilter = reactive({ environmentId: undefined as string | undefined });
const configurationForm = reactive<AgentManagerApi.ConfigurationSaveParams>({
  agentType: 'task',
  certificateAuthorityId: '',
  certificateValidityDays: 90,
  enabled: true,
  environmentId: '',
  secretSettings: [],
  secretSettingsMode: 'preserve',
});
const authorityForm = reactive<AgentManagerApi.CertificateAuthoritySaveParams>({
  certificatePem: '',
  enabled: true,
  environmentId: '',
  name: '',
  privateKeyPem: '',
});
const gatewayCertificateForm = reactive<AgentManagerApi.PlatformGatewayCertificateSaveParams>({
  certificatePem: '',
  privateKeyPem: '',
});
const packageForm = reactive<AgentManagerApi.ConfigurationPackageParams>({
  activation: 'pending',
  arch: 'amd64',
  id: '',
  os: 'linux',
  validityMinutes: 30,
});

const environmentOptions = computed(() =>
  environments.value.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);
const configurationAuthorityOptions = computed(() =>
  configurationAuthorities.value.map((item) => ({ label: item.name, value: item.id })),
);
const availablePackageTargets = computed(
  () => packageReadiness.value?.targets.filter((target) => target.available) ?? [],
);
const selectedPackageTarget = computed(() =>
  availablePackageTargets.value.find(
    (target) => target.os === packageForm.os && target.arch === packageForm.arch,
  ),
);
const selectedPackageFileName = computed(() => {
  const configuration = packageConfiguration.value;
  if (!configuration) return '';
  const suffix = packageForm.os === 'windows' ? '.exe' : '';
  return `vogo-agent-task-${configuration.environmentCode}-${packageForm.os}-${packageForm.arch}${suffix}`;
});
const selectedPackageTargetKey = computed({
  get: () => `${packageForm.os}/${packageForm.arch}`,
  set: (value: string) => {
    const target = availablePackageTargets.value.find(
      (item) => `${item.os}/${item.arch}` === value,
    );
    if (!target) return;
    packageForm.os = target.os;
    packageForm.arch = target.arch;
  },
});
const packageReadinessReasons = computed(() => {
  const readiness = packageReadiness.value;
  if (!readiness) return [];
  return [
    ...readiness.reasons.map((reason) => ({
      key: `global:${reason}`,
      text: packageReasonText(reason),
    })),
    ...readiness.targets
      .filter((target) => !target.available && target.reason)
      .map((target) => ({
        key: `${target.os}/${target.arch}:${target.reason}`,
        text: $t('agent-manager.configuration.targetReadinessReason', {
          reason: packageReasonText(target.reason!),
          target: packageTargetLabel(target),
        }),
      })),
  ];
});
const canDownloadPackage = computed(
  () =>
    !packageReadinessLoading.value &&
    !packageReadinessError.value &&
    !downloadedPackageMetadata.value &&
    Boolean(packageReadiness.value?.ready && selectedPackageTarget.value),
);
const configurationColumns = computed(() => [
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 220 },
  { dataIndex: 'agentType', title: $t('agent-manager.common.agentType'), width: 110 },
  {
    dataIndex: 'certificateValidityDays',
    title: $t('agent-manager.configuration.certificateValidity'),
    width: 150,
  },
  { dataIndex: 'revision', title: $t('agent-manager.configuration.revision'), width: 100 },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 340 },
]);
const authorityColumns = computed(() => [
  { dataIndex: 'name', title: $t('agent-manager.ca.name'), width: 220 },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 200 },
  { dataIndex: 'fingerprint', title: $t('agent-manager.ca.fingerprint'), width: 280 },
  { dataIndex: 'validity', title: $t('agent-manager.ca.validity'), width: 260 },
  { dataIndex: 'privateKeyConfigured', title: $t('agent-manager.ca.privateKey'), width: 130 },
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
  environments.value = (await getRuntimeEnvironmentOptionsApi()).items;
}

async function loadConfigurations() {
  loading.value = true;
  try {
    const data = await getAgentConfigurationsApi({
      environmentId: configurationFilter.environmentId,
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
      environmentId: authorityFilter.environmentId,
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

function configurationEnvironmentChanged() {
  configurationPagination.current = 1;
  loadConfigurations();
}

async function loadConfigurationAuthorities(environmentId: string) {
  if (!environmentId) {
    configurationAuthorities.value = [];
    return;
  }
  const data = await getCertificateAuthoritiesApi({
    environmentId,
    page: 1,
    pageSize: 200,
    status: 'enabled',
  });
  configurationAuthorities.value = data.items;
}

function authorityEnvironmentChanged() {
  authorityPagination.current = 1;
  loadAuthorities();
}

async function editConfiguration(item: AgentManagerApi.AgentConfiguration) {
  configurationHadSecrets.value = item.secretSettings.length > 0;
  Object.assign(configurationForm, {
    agentType: 'task',
    certificateAuthorityId: item.certificateAuthorityId,
    certificateValidityDays: item.certificateValidityDays,
    enabled: item.status === 'enabled',
    environmentId: item.environmentId,
    id: item.id,
    secretSettings: item.secretSettings.map((secret) => {
      const sanitized = { ...secret };
      delete sanitized.endpoint;
      const allowedMethod =
        secret.provider === 'plaintext'
          ? undefined
          : authMethods[secret.provider].find((method) => method.value === secret.authMethod)
              ?.value || authMethods[secret.provider][0]?.value;
      return {
        ...sanitized,
        authConfigured: allowedMethod === secret.authMethod ? secret.authConfigured : false,
        authConfig: {},
        authMethod: allowedMethod,
        value: '',
      };
    }),
    secretSettingsMode: 'preserve',
  });
  await loadConfigurationAuthorities(configurationForm.environmentId);
  configurationEditorOpen.value = true;
}

function configurationSecretsChanged(next: AgentManagerApi.SecretSettingSaveParams[]) {
  configurationForm.secretSettings = next;
  configurationForm.secretSettingsMode = next.length ? 'replace' : 'clear';
}

function packageTargetLabel(target: AgentManagerApi.ConfigurationPackageTarget) {
  const os = { darwin: 'macOS', linux: 'Linux', windows: 'Windows' }[target.os];
  return `${os} / ${target.arch.toUpperCase()}`;
}

function packageReasonText(reason: string) {
  const safeCode = /^[a-z0-9_]+$/.test(reason) ? reason : 'unknown';
  if (!readinessReasonCodes.has(safeCode)) {
    return $t('agent-manager.configuration.readinessReasonUnknown', { code: safeCode });
  }
  return $t(`agent-manager.configuration.readinessReasons.${safeCode}`);
}

function responseHeader(
  headers: AgentManagerApi.ConfigurationPackageDownloadResponse['headers'],
  name: string,
) {
  const value = headers.get?.(name) ?? headers[name] ?? headers[name.toLowerCase()];
  return typeof value === 'string' ? value.trim() : '';
}

function contentDispositionFileName(value: string) {
  if (!value) return '';
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(value)?.[1];
  const plain = /filename="?([^";]+)"?/i.exec(value)?.[1];
  let fileName = encoded || plain || '';
  if (encoded) {
    try {
      fileName = decodeURIComponent(encoded);
    } catch {
      fileName = '';
    }
  }
  return fileName.split(/[/\\]/).pop()?.trim() ?? '';
}

function diagnosticReference(value: unknown) {
  if (typeof value !== 'string' || value.length > 128) return '';
  return /^[a-zA-Z0-9._:-]+$/.test(value) ? value : '';
}

function gatewayCertificateReasonText(reason: string) {
  const safeCode = /^[a-z0-9_]+$/.test(reason) ? reason : 'unknown';
  return gatewayCertificateReasonCodes.has(safeCode)
    ? $t(`agent-manager.gatewayCertificate.reasons.${safeCode}`)
    : $t('agent-manager.gatewayCertificate.reasons.unknown', { code: safeCode });
}

function gatewayCertificateSourceText(source: string) {
  return ['database', 'file', 'none'].includes(source)
    ? $t(`agent-manager.gatewayCertificate.sources.${source}`)
    : $t('agent-manager.gatewayCertificate.sources.unknown', { source });
}

function gatewayCertificateTrustStatusText(status: string) {
  return status === 'operator_verification_required'
    ? $t('agent-manager.gatewayCertificate.trustStatuses.operator_verification_required')
    : $t('agent-manager.gatewayCertificate.trustStatuses.unknown');
}

function gatewayCertificateTrustRequirementText(requirement: string) {
  return requirement === 'certificate_chain_must_match_embedded_agent_server_root'
    ? $t(
        'agent-manager.gatewayCertificate.trustRequirements.certificate_chain_must_match_embedded_agent_server_root',
      )
    : $t('agent-manager.gatewayCertificate.trustRequirements.unknown');
}

async function loadGatewayCertificate() {
  if (!canManageGatewayCertificate.value) return;
  gatewayCertificateLoading.value = true;
  gatewayCertificateError.value = '';
  try {
    gatewayCertificate.value = await getPlatformGatewayCertificateApi();
  } catch {
    gatewayCertificateError.value = $t('agent-manager.gatewayCertificate.loadFailed');
  } finally {
    gatewayCertificateLoading.value = false;
  }
}

function editGatewayCertificate() {
  gatewayCertificateForm.certificatePem = '';
  gatewayCertificateForm.privateKeyPem = '';
  gatewayCertificateEditorOpen.value = true;
}

function clearGatewayCertificateForm() {
  gatewayCertificateForm.certificatePem = '';
  gatewayCertificateForm.privateKeyPem = '';
}

async function saveGatewayCertificate() {
  await gatewayCertificateFormRef.value?.validateFields();
  gatewayCertificateSaving.value = true;
  try {
    const saved = await savePlatformGatewayCertificateApi({
      ...gatewayCertificateForm,
    });
    gatewayCertificate.value = saved;
    gatewayCertificateForm.certificatePem = '';
    gatewayCertificateForm.privateKeyPem = '';
    gatewayCertificateEditorOpen.value = false;
    if (saved.ready && saved.running) {
      message.success($t('agent-manager.gatewayCertificate.saved'));
    } else {
      const reason = saved.reason
        ? gatewayCertificateReasonText(saved.reason)
        : $t('agent-manager.gatewayCertificate.notRunningAfterSave');
      message.warning(
        $t('agent-manager.gatewayCertificate.savedButInactive', {
          reason,
        }),
      );
    }
  } finally {
    gatewayCertificateSaving.value = false;
  }
}

async function loadPackageReadiness(configurationId: string) {
  packageReadinessLoading.value = true;
  packageReadinessError.value = '';
  try {
    const readiness = await getAgentPackageReadinessApi(configurationId);
    packageReadiness.value = readiness;
    const firstTarget = readiness.targets.find((target) => target.available);
    if (firstTarget) {
      packageForm.os = firstTarget.os;
      packageForm.arch = firstTarget.arch;
    }
  } catch {
    packageReadinessError.value = $t('agent-manager.configuration.readinessLoadFailed');
  } finally {
    packageReadinessLoading.value = false;
  }
}

async function openPackageDialog(item: AgentManagerApi.AgentConfiguration) {
  packageConfiguration.value = item;
  packageReadiness.value = undefined;
  packageReadinessError.value = '';
  downloadedPackageMetadata.value = undefined;
  Object.assign(packageForm, {
    activation: 'pending',
    arch: 'amd64',
    id: item.id,
    os: 'linux',
    validityMinutes: 30,
  });
  packageDialogOpen.value = true;
  await loadPackageReadiness(item.id);
}

async function testSecret(item: AgentManagerApi.SecretSettingSaveParams) {
  if (!configurationForm.id || !item.key || item.provider === 'plaintext') return;
  secretTestingKey.value = item.key;
  try {
    const result = await testAgentSecretApi({ id: configurationForm.id, key: item.key });
    if (!result.success) {
      const errorCode =
        result.code && secretTestErrorCodes.has(result.code) ? result.code : 'unknown';
      const errorText = $t(`agent-manager.errors.${errorCode}`);
      const reference = diagnosticReference(result.traceId || result.requestId);
      message.error(
        reference
          ? $t('agent-manager.common.errorWithReference', {
              message: errorText,
              reference,
            })
          : errorText,
      );
      return;
    }
    message.success(
      $t('agent-manager.secret.testSucceeded', {
        provider: result.provider || item.provider,
        time: result.testedAt,
      }),
    );
  } finally {
    secretTestingKey.value = '';
  }
}

async function downloadPackage() {
  const configuration = packageConfiguration.value;
  const target = selectedPackageTarget.value;
  if (!configuration || !target || !canDownloadPackage.value) return;
  packaging.value = true;
  try {
    const response = await downloadAgentPackageApi({ ...packageForm });
    const fileName =
      contentDispositionFileName(responseHeader(response.headers, 'content-disposition')) ||
      target.fileName ||
      selectedPackageFileName.value;
    downloadedPackageMetadata.value = {
      fileName,
      sha256: responseHeader(response.headers, 'x-vogo-agent-sha256') || undefined,
      version:
        responseHeader(response.headers, 'x-vogo-agent-version') ||
        target.version ||
        packageReadiness.value?.version,
    };
    downloadFileFromBlob({
      fileName,
      source: response.data,
    });
    message.success($t('agent-manager.configuration.packageDownloaded'));
  } finally {
    packaging.value = false;
  }
}

async function persistConfiguration() {
  saving.value = true;
  try {
    await saveAgentConfigurationApi({ ...configurationForm });
    message.success($t('agent-manager.common.saved'));
    configurationEditorOpen.value = false;
    await Promise.all([loadConfigurations(), loadEnvironments()]);
  } finally {
    saving.value = false;
  }
}

async function saveConfiguration() {
  await configurationFormRef.value?.validateFields();
  const secretValidation = validateSecretSettings(configurationForm.secretSettings);
  if (secretValidation) {
    message.warning($t(`agent-manager.secret.validation.${secretValidation}`));
    return;
  }
  if (configurationHadSecrets.value && configurationForm.secretSettingsMode === 'clear') {
    Modal.confirm({
      content: $t('agent-manager.secret.clearConfirm'),
      okType: 'danger',
      title: $t('agent-manager.secret.clearTitle'),
      async onOk() {
        await persistConfiguration();
      },
    });
    return;
  }
  await persistConfiguration();
}

function editAuthority(item?: AgentManagerApi.CertificateAuthority) {
  editingAuthority.value = item;
  Object.assign(authorityForm, {
    certificatePem: item?.certificatePem ?? '',
    enabled: item ? item.status === 'enabled' : true,
    environmentId: item?.environmentId ?? environments.value[0]?.id ?? '',
    id: item?.id,
    name: item?.name ?? '',
    privateKeyPem: '',
  });
  authorityEditorOpen.value = true;
}

async function saveAuthority() {
  await authorityFormRef.value?.validateFields();
  saving.value = true;
  try {
    await saveCertificateAuthorityApi({ ...authorityForm });
    message.success($t('agent-manager.common.saved'));
    authorityForm.privateKeyPem = '';
    authorityEditorOpen.value = false;
    await loadAuthorities();
  } finally {
    saving.value = false;
  }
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
  await Promise.all([
    canViewConfigurations.value ? loadConfigurations() : Promise.resolve(),
    canViewAuthorities.value ? loadAuthorities() : Promise.resolve(),
    canManageGatewayCertificate.value ? loadGatewayCertificate() : Promise.resolve(),
  ]);
});

function handleDataViewChange() {
  clearConfigurationBatchSelection();
  clearAuthorityBatchSelection();
  configurationPagination.current = 1;
  authorityPagination.current = 1;
  void loadConfigurations();
  void loadAuthorities();
}

useFieldAccess('agent-manager:configuration');
</script>

<template>
  <BusinessDataView
    :title="$t('agent-manager.configuration.title')"
    :description="$t('agent-manager.configuration.description')"
    resource="agent-manager:configuration"
    :resources="[
      'agent-manager:configuration',
      'agent-manager:ca',
      'agent-manager:certificate',
      'agent-manager:enrollment',
    ]"
    @restored="
      loadConfigurations();
      loadAuthorities();
    "
    @change="handleDataViewChange"
  >
    <div v-if="canViewPage" class="px-5 py-4">
      <a-card>
        <a-tabs v-model:active-key="activeTab">
          <a-tab-pane
            v-if="canViewConfigurations"
            key="configuration"
            :tab="$t('agent-manager.configuration.tab')"
          >
            <ListPageToolbar class="mb-4">
              <template #search>
                <a-select
                  v-model:value="configurationFilter.environmentId"
                  :options="environmentOptions"
                  :placeholder="$t('agent-manager.common.allEnvironments')"
                  allow-clear
                  style="width: 260px"
                  @change="configurationEnvironmentChanged"
                />
              </template>
              <template #actions>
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
                      @click="editConfiguration(record)"
                    >
                      {{ $t('agent-manager.common.edit') }}
                    </a-button>
                    <a-tooltip
                      :title="
                        record.status !== 'enabled'
                          ? $t(
                              'agent-manager.configuration.readinessReasons.configuration_disabled',
                            )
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
                          @click="openPackageDialog(record)"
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
                <a-select
                  v-model:value="authorityFilter.environmentId"
                  :options="environmentOptions"
                  :placeholder="$t('agent-manager.common.allEnvironments')"
                  allow-clear
                  style="width: 260px"
                  @change="authorityEnvironmentChanged"
                />
              </template>
              <template #actions>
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
                <a-button
                  v-access:code="'agent-manager:ca:manage'"
                  type="primary"
                  @click="editAuthority()"
                >
                  {{ $t('agent-manager.ca.add') }}
                </a-button>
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
                  <div>{{ record.notBefore }}</div>
                  <div>{{ record.notAfter }}</div>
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
                      @click="editAuthority(record)"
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
            <a-alert
              class="mb-4"
              :description="$t('agent-manager.gatewayCertificate.fullchainRequirement')"
              :message="$t('agent-manager.gatewayCertificate.trustTitle')"
              show-icon
              type="warning"
            />
            <a-alert
              v-if="gatewayCertificateError"
              class="mb-4"
              :message="gatewayCertificateError"
              show-icon
              type="error"
            />
            <a-spin :spinning="gatewayCertificateLoading">
              <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
                <div>
                  <a-tag :color="gatewayCertificate?.ready ? 'green' : 'orange'">
                    {{
                      gatewayCertificate?.ready
                        ? $t('agent-manager.gatewayCertificate.ready')
                        : $t('agent-manager.gatewayCertificate.notReady')
                    }}
                  </a-tag>
                  <a-tag :color="gatewayCertificate?.running ? 'green' : 'default'">
                    {{
                      gatewayCertificate?.running
                        ? $t('agent-manager.gatewayCertificate.running')
                        : $t('agent-manager.gatewayCertificate.notRunning')
                    }}
                  </a-tag>
                </div>
                <a-space>
                  <a-button :loading="gatewayCertificateLoading" @click="loadGatewayCertificate">
                    {{ $t('agent-manager.common.refresh') }}
                  </a-button>
                  <a-button type="primary" @click="editGatewayCertificate">
                    {{
                      gatewayCertificate?.configured
                        ? $t('agent-manager.gatewayCertificate.replace')
                        : $t('agent-manager.gatewayCertificate.configure')
                    }}
                  </a-button>
                </a-space>
              </div>
              <a-alert
                v-if="gatewayCertificate?.reason"
                class="mb-4"
                :message="gatewayCertificateReasonText(gatewayCertificate.reason)"
                show-icon
                type="warning"
              />
              <a-descriptions bordered :column="2" size="small">
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.configured')">
                  {{
                    gatewayCertificate?.configured
                      ? $t('agent-manager.common.yes')
                      : $t('agent-manager.common.no')
                  }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.source')">
                  {{ gatewayCertificateSourceText(gatewayCertificate?.source || 'none') }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.address')">
                  <span class="font-mono">{{ gatewayCertificate?.address || '-' }}</span>
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.subject')">
                  {{ gatewayCertificate?.subject || '-' }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.fingerprint')">
                  <a-typography-text
                    v-if="gatewayCertificate?.fingerprint"
                    class="break-all"
                    code
                    copyable
                  >
                    {{ gatewayCertificate.fingerprint }}
                  </a-typography-text>
                  <span v-else>-</span>
                </a-descriptions-item>
                <a-descriptions-item
                  :label="$t('agent-manager.gatewayCertificate.rootFingerprint')"
                >
                  <a-typography-text
                    v-if="gatewayCertificate?.rootFingerprint"
                    class="break-all"
                    code
                    copyable
                  >
                    {{ gatewayCertificate.rootFingerprint }}
                  </a-typography-text>
                  <span v-else>-</span>
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.chainCount')">
                  {{ gatewayCertificate?.chainCertificateCount ?? '-' }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.chainVerified')">
                  <a-tag :color="gatewayCertificate?.chainVerified ? 'green' : 'orange'">
                    {{
                      gatewayCertificate?.chainVerified
                        ? $t('agent-manager.common.yes')
                        : $t('agent-manager.common.no')
                    }}
                  </a-tag>
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.trustStatus')">
                  {{ gatewayCertificateTrustStatusText(gatewayCertificate?.trustStatus || '') }}
                </a-descriptions-item>
                <a-descriptions-item
                  :label="$t('agent-manager.gatewayCertificate.trustRequirement')"
                >
                  {{
                    gatewayCertificateTrustRequirementText(
                      gatewayCertificate?.trustRequirement || '',
                    )
                  }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.gatewayCertificate.validity')">
                  {{ gatewayCertificate?.notBefore || '-' }} —
                  {{ gatewayCertificate?.notAfter || '-' }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.common.updatedAt')" :span="2">
                  {{ gatewayCertificate?.updatedAt || '-' }}
                </a-descriptions-item>
              </a-descriptions>
              <a-alert
                v-if="gatewayCertificate?.rootFingerprint"
                class="mt-4"
                :description="
                  $t('agent-manager.gatewayCertificate.verifyRootFingerprint', {
                    fingerprint: gatewayCertificate.rootFingerprint,
                  })
                "
                :message="$t('agent-manager.gatewayCertificate.operatorVerification')"
                show-icon
                type="info"
              />
            </a-spin>
          </a-tab-pane>
        </a-tabs>
      </a-card>

      <a-modal
        v-model:open="gatewayCertificateEditorOpen"
        :after-close="clearGatewayCertificateForm"
        :confirm-loading="gatewayCertificateSaving"
        :title="
          gatewayCertificate?.configured
            ? $t('agent-manager.gatewayCertificate.replace')
            : $t('agent-manager.gatewayCertificate.configure')
        "
        width="860px"
        @ok="saveGatewayCertificate"
      >
        <a-alert
          class="mb-4"
          :description="$t('agent-manager.gatewayCertificate.saveWarning')"
          :message="$t('agent-manager.gatewayCertificate.fullchainRequirement')"
          show-icon
          type="warning"
        />
        <a-form
          ref="gatewayCertificateFormRef"
          :label-col="{ span: 6 }"
          :model="gatewayCertificateForm"
        >
          <a-form-item
            :label="$t('agent-manager.gatewayCertificate.certificatePem')"
            name="certificatePem"
            :rules="[{ required: true }]"
          >
            <a-textarea
              v-model:value="gatewayCertificateForm.certificatePem"
              class="font-mono"
              :placeholder="$t('agent-manager.gatewayCertificate.certificatePemPlaceholder')"
              :rows="10"
            />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.gatewayCertificate.privateKeyPem')"
            name="privateKeyPem"
            :rules="[{ required: true }]"
          >
            <a-textarea
              v-model:value="gatewayCertificateForm.privateKeyPem"
              autocomplete="off"
              class="font-mono"
              :placeholder="$t('agent-manager.gatewayCertificate.privateKeyPemPlaceholder')"
              :rows="8"
            />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="configurationEditorOpen"
        :confirm-loading="saving"
        :title="$t('agent-manager.configuration.edit')"
        width="1040px"
        @ok="saveConfiguration"
      >
        <a-form ref="configurationFormRef" :label-col="{ span: 7 }" :model="configurationForm">
          <a-form-item
            :label="$t('agent-manager.common.environment')"
            name="environmentId"
            :rules="[{ required: true }]"
            data-field-resource="agent-manager:configuration"
          >
            <a-select
              v-model:value="configurationForm.environmentId"
              disabled
              :options="environmentOptions"
            />
          </a-form-item>
          <a-form-item :label="$t('agent-manager.common.agentType')">
            <a-input value="task" disabled />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.configuration.certificateAuthority')"
            name="certificateAuthorityId"
            :rules="[{ required: true }]"
            data-field-resource="agent-manager:configuration"
          >
            <a-select
              v-model:value="configurationForm.certificateAuthorityId"
              :not-found-content="$t('agent-manager.configuration.noAvailableAuthority')"
              :options="configurationAuthorityOptions"
            />
            <div class="text-xs text-muted-foreground">
              {{ $t('agent-manager.configuration.certificateAuthorityHint') }}
            </div>
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.configuration.certificateValidity')"
            name="certificateValidityDays"
            :rules="[{ required: true }]"
            data-field-resource="agent-manager:configuration"
          >
            <a-input-number
              v-model:value="configurationForm.certificateValidityDays"
              :max="3650"
              :min="1"
            />
          </a-form-item>
          <a-divider orientation="left">{{ $t('agent-manager.secret.title') }}</a-divider>
          <SecretSettingsEditor
            :configuration-id="configurationForm.id"
            :model-value="configurationForm.secretSettings"
            :testing-key="secretTestingKey"
            @test="testSecret"
            @update:model-value="configurationSecretsChanged"
          />
          <a-form-item
            :label="$t('agent-manager.common.status')"
            data-field="enabled"
            data-field-resource="agent-manager:configuration"
          >
            <a-switch v-model:checked="configurationForm.enabled" />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="authorityEditorOpen"
        :confirm-loading="saving"
        :title="editingAuthority ? $t('agent-manager.ca.edit') : $t('agent-manager.ca.add')"
        width="820px"
        @ok="saveAuthority"
      >
        <a-form ref="authorityFormRef" :label-col="{ span: 6 }" :model="authorityForm">
          <a-form-item
            :label="$t('agent-manager.common.environment')"
            name="environmentId"
            :rules="[{ required: true }]"
            data-field-resource="agent-manager:ca"
          >
            <a-select
              v-model:value="authorityForm.environmentId"
              :disabled="Boolean(editingAuthority)"
              :options="environmentOptions"
            />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.ca.name')"
            name="name"
            :rules="[{ required: true }]"
            data-field-resource="agent-manager:ca"
          >
            <a-input v-model:value="authorityForm.name" :maxlength="128" />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.ca.certificatePem')"
            name="certificatePem"
            :rules="[{ required: true }]"
            data-field-resource="agent-manager:ca"
          >
            <a-textarea v-model:value="authorityForm.certificatePem" :rows="8" class="font-mono" />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.ca.privateKeyPem')"
            name="privateKeyPem"
            :rules="editingAuthority ? [] : [{ required: true }]"
            data-field-resource="agent-manager:ca"
          >
            <a-textarea
              v-model:value="authorityForm.privateKeyPem"
              :placeholder="
                editingAuthority
                  ? $t('agent-manager.ca.privateKeyKeepPlaceholder')
                  : $t('agent-manager.ca.privateKeyPlaceholder')
              "
              :rows="8"
              class="font-mono"
            />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.common.status')"
            data-field="enabled"
            data-field-resource="agent-manager:ca"
          >
            <a-switch v-model:checked="authorityForm.enabled" />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="packageDialogOpen"
        :confirm-loading="packaging"
        :ok-button-props="{ disabled: !canDownloadPackage }"
        :ok-text="$t('agent-manager.configuration.downloadPackage')"
        :title="$t('agent-manager.configuration.downloadPackage')"
        width="720px"
        @ok="downloadPackage"
      >
        <a-alert
          class="mb-4"
          :description="$t('agent-manager.configuration.packageHint')"
          :message="$t('agent-manager.configuration.packageSecurityTitle')"
          show-icon
          type="info"
        />
        <a-spin :spinning="packageReadinessLoading">
          <a-alert
            v-if="packageReadinessError"
            class="mb-4"
            :message="packageReadinessError"
            show-icon
            type="error"
          >
            <template #action>
              <a-button size="small" @click="loadPackageReadiness(packageForm.id)">
                {{ $t('agent-manager.common.refresh') }}
              </a-button>
            </template>
          </a-alert>
          <a-alert
            v-if="packageReadinessReasons.length"
            class="mb-4"
            :message="$t('agent-manager.configuration.readinessBlocked')"
            show-icon
            type="warning"
          >
            <template #description>
              <ul class="m-0 pl-5">
                <li v-for="reason in packageReadinessReasons" :key="reason.key">
                  {{ reason.text }}
                </li>
              </ul>
            </template>
          </a-alert>
          <a-form :label-col="{ span: 8 }" :model="packageForm">
            <a-form-item :label="$t('agent-manager.common.environment')">
              <a-input
                :value="`${packageConfiguration?.environmentName ?? ''} (${packageConfiguration?.environmentCode ?? ''})`"
                disabled
              />
            </a-form-item>
            <a-form-item :label="$t('agent-manager.configuration.target')">
              <a-radio-group
                v-model:value="selectedPackageTargetKey"
                :disabled="Boolean(downloadedPackageMetadata)"
              >
                <a-radio-button
                  v-for="target in availablePackageTargets"
                  :key="`${target.os}/${target.arch}`"
                  :value="`${target.os}/${target.arch}`"
                >
                  {{ packageTargetLabel(target) }}
                </a-radio-button>
              </a-radio-group>
              <a-empty
                v-if="!packageReadinessLoading && !availablePackageTargets.length"
                :description="$t('agent-manager.configuration.noAvailableTarget')"
                :image="null"
              />
            </a-form-item>
            <a-form-item :label="$t('agent-manager.configuration.activation')">
              <a-radio-group
                v-model:value="packageForm.activation"
                :disabled="Boolean(downloadedPackageMetadata)"
              >
                <a-radio value="pending">
                  {{ $t('agent-manager.configuration.activationPending') }}
                </a-radio>
                <a-radio value="ticket">
                  {{ $t('agent-manager.configuration.activationTicket') }}
                </a-radio>
              </a-radio-group>
            </a-form-item>
            <a-form-item
              v-if="packageForm.activation === 'ticket'"
              :label="$t('agent-manager.configuration.enrollmentTicketValidity')"
            >
              <a-input-number
                v-model:value="packageForm.validityMinutes"
                :disabled="Boolean(downloadedPackageMetadata)"
                :max="43200"
                :min="1"
              />
            </a-form-item>
            <a-alert
              class="mb-4"
              :message="
                packageForm.activation === 'ticket'
                  ? $t('agent-manager.configuration.activationTicketHint')
                  : $t('agent-manager.configuration.activationPendingHint')
              "
              show-icon
              type="warning"
            />
            <a-descriptions v-if="selectedPackageTarget" :column="1" bordered size="small">
              <a-descriptions-item :label="$t('agent-manager.configuration.fileName')">
                {{
                  downloadedPackageMetadata?.fileName ||
                  selectedPackageTarget?.fileName ||
                  selectedPackageFileName
                }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('agent-manager.configuration.version')">
                {{
                  downloadedPackageMetadata?.version ||
                  selectedPackageTarget?.version ||
                  packageReadiness?.version ||
                  '-'
                }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('agent-manager.configuration.sha256')">
                <a-typography-text v-if="downloadedPackageMetadata?.sha256" code copyable>
                  {{ downloadedPackageMetadata.sha256 }}
                </a-typography-text>
                <span v-else-if="downloadedPackageMetadata">
                  {{ $t('agent-manager.configuration.sha256Unavailable') }}
                </span>
                <span v-else>{{ $t('agent-manager.configuration.sha256AfterDownload') }}</span>
              </a-descriptions-item>
              <a-descriptions-item :label="$t('agent-manager.configuration.templateSha256')">
                <a-typography-text v-if="selectedPackageTarget?.templateSha256" code copyable>
                  {{ selectedPackageTarget.templateSha256 }}
                </a-typography-text>
                <span v-else>-</span>
              </a-descriptions-item>
            </a-descriptions>
            <a-alert
              v-if="downloadedPackageMetadata"
              class="mt-4"
              :message="$t('agent-manager.configuration.downloadCompleteHint')"
              show-icon
              type="success"
            />
            <a-alert
              v-if="selectedPackageTarget"
              class="mt-4"
              :description="
                packageForm.os === 'windows'
                  ? $t('agent-manager.configuration.installWindows', {
                      fileName:
                        downloadedPackageMetadata?.fileName ||
                        selectedPackageTarget.fileName ||
                        selectedPackageFileName,
                    })
                  : $t('agent-manager.configuration.installLinuxDarwin', {
                      fileName:
                        downloadedPackageMetadata?.fileName ||
                        selectedPackageTarget.fileName ||
                        selectedPackageFileName,
                    })
              "
              :message="$t('agent-manager.configuration.installTitle')"
              show-icon
              type="info"
            />
          </a-form>
        </a-spin>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
