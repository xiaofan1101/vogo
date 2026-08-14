<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  type AgentManagerApi,
  deleteCertificateAuthorityApi,
  getAgentConfigurationsApi,
  getCertificateAuthoritiesApi,
  getRuntimeEnvironmentOptionsApi,
  issueAgentEnrollmentTicketApi,
  saveAgentConfigurationApi,
  saveCertificateAuthorityApi,
  setCertificateAuthorityStatusApi,
} from '#/api/agent-manager';
import { $t } from '#/locales';

import { validateSecretSettings } from './secret-setting-options';
import SecretSettingsEditor from './secret-settings-editor.vue';

defineOptions({ name: 'AgentConfiguration' });

const { hasAccessByCodes } = useAccess();
const canViewConfigurations = computed(() =>
  hasAccessByCodes(['agent-manager:configuration:list', 'agent-manager:configuration:manage']),
);
const canViewAuthorities = computed(() =>
  hasAccessByCodes([
    'agent-manager:configuration:list',
    'agent-manager:configuration:manage',
    'agent-manager:ca:manage',
  ]),
);
const canViewPage = computed(() => canViewConfigurations.value || canViewAuthorities.value);
const activeTab = ref('configuration');
const loading = ref(false);
const saving = ref(false);
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const configurations = ref<AgentManagerApi.AgentConfiguration[]>([]);
const authorities = ref<AgentManagerApi.CertificateAuthority[]>([]);
const configurationAuthorities = ref<AgentManagerApi.CertificateAuthority[]>([]);
const configurationEditorOpen = ref(false);
const enrollmentTicketOpen = ref(false);
const enrollmentTicket = ref('');
const enrollmentTicketExpiresAt = ref('');
const enrollmentTicketValidityMinutes = ref(30);
const enrollmentTicketConfiguration = ref<AgentManagerApi.AgentConfiguration>();
const authorityEditorOpen = ref(false);
const editingConfiguration = ref<AgentManagerApi.AgentConfiguration>();
const editingAuthority = ref<AgentManagerApi.CertificateAuthority>();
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
});
const authorityForm = reactive<AgentManagerApi.CertificateAuthoritySaveParams>({
  certificatePem: '',
  enabled: true,
  environmentId: '',
  name: '',
  privateKeyPem: '',
});

const environmentOptions = computed(() =>
  environments.value.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);
const configurationAuthorityOptions = computed(() =>
  configurationAuthorities.value.map((item) => ({ label: item.name, value: item.id })),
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
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 220 },
]);
const authorityColumns = computed(() => [
  { dataIndex: 'name', title: $t('agent-manager.ca.name'), width: 220 },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 200 },
  { dataIndex: 'fingerprint', title: $t('agent-manager.ca.fingerprint'), width: 280 },
  { dataIndex: 'validity', title: $t('agent-manager.ca.validity'), width: 260 },
  { dataIndex: 'privateKeyConfigured', title: $t('agent-manager.ca.privateKey'), width: 130 },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 220 },
]);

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

async function configurationFormEnvironmentChanged() {
  configurationForm.certificateAuthorityId = '';
  await loadConfigurationAuthorities(configurationForm.environmentId);
}

function authorityEnvironmentChanged() {
  authorityPagination.current = 1;
  loadAuthorities();
}

async function editConfiguration(item?: AgentManagerApi.AgentConfiguration) {
  editingConfiguration.value = item;
  Object.assign(configurationForm, {
    agentType: 'task',
    certificateAuthorityId: item?.certificateAuthorityId ?? '',
    certificateValidityDays: item?.certificateValidityDays ?? 90,
    enabled: item ? item.status === 'enabled' : true,
    environmentId: item?.environmentId ?? environments.value[0]?.id ?? '',
    id: item?.id,
    secretSettings: (item?.secretSettings ?? []).map((secret) => ({
      ...secret,
      authConfig: {},
      value: '',
    })),
  });
  await loadConfigurationAuthorities(configurationForm.environmentId);
  configurationEditorOpen.value = true;
}

function openEnrollmentTicket(item: AgentManagerApi.AgentConfiguration) {
  enrollmentTicket.value = '';
  enrollmentTicketExpiresAt.value = '';
  enrollmentTicketValidityMinutes.value = 30;
  enrollmentTicketConfiguration.value = item;
  enrollmentTicketOpen.value = true;
}

async function issueEnrollmentTicket() {
  const configuration = enrollmentTicketConfiguration.value;
  if (!configuration) return;
  const result = await issueAgentEnrollmentTicketApi(
    configuration.id,
    enrollmentTicketValidityMinutes.value,
  );
  enrollmentTicket.value = result.token;
  enrollmentTicketExpiresAt.value = result.expiresAt;
}

async function copyEnrollmentTicket() {
  if (!enrollmentTicket.value) return;
  await navigator.clipboard.writeText(enrollmentTicket.value);
  message.success($t('agent-manager.common.copied'));
}

function closeEnrollmentTicket(open: boolean) {
  if (!open) {
    enrollmentTicket.value = '';
    enrollmentTicketExpiresAt.value = '';
    enrollmentTicketConfiguration.value = undefined;
  }
}

async function saveConfiguration() {
  await configurationFormRef.value?.validateFields();
  const secretValidation = validateSecretSettings(configurationForm.secretSettings);
  if (secretValidation) {
    message.warning($t(`agent-manager.secret.validation.${secretValidation}`));
    return;
  }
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
  await setCertificateAuthorityStatusApi(item.id, enabled);
  message.success($t('agent-manager.common.statusChanged'));
  await loadAuthorities();
}

function removeAuthority(item: AgentManagerApi.CertificateAuthority) {
  Modal.confirm({
    content: $t('agent-manager.ca.deleteConfirm', { name: item.name }),
    title: $t('agent-manager.common.delete'),
    async onOk() {
      await deleteCertificateAuthorityApi(item.id);
      message.success($t('agent-manager.common.deleted'));
      await loadAuthorities();
    },
  });
}

onMounted(async () => {
  if (!canViewConfigurations.value && canViewAuthorities.value) activeTab.value = 'ca';
  await loadEnvironments();
  await Promise.all([
    canViewConfigurations.value ? loadConfigurations() : Promise.resolve(),
    canViewAuthorities.value ? loadAuthorities() : Promise.resolve(),
  ]);
});
</script>

<template>
  <div v-if="canViewPage" class="p-4">
    <div class="mb-4">
      <h1 class="text-xl font-semibold">{{ $t('agent-manager.configuration.title') }}</h1>
      <p class="mt-1 text-sm text-muted-foreground">
        {{ $t('agent-manager.configuration.description') }}
      </p>
    </div>
    <a-card>
      <a-tabs v-model:active-key="activeTab">
        <a-tab-pane
          v-if="canViewConfigurations"
          key="configuration"
          :tab="$t('agent-manager.configuration.tab')"
        >
          <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <a-select
              v-model:value="configurationFilter.environmentId"
              :options="environmentOptions"
              :placeholder="$t('agent-manager.common.allEnvironments')"
              allow-clear
              style="width: 260px"
              @change="configurationEnvironmentChanged"
            />
            <a-button
              v-access:code="'agent-manager:configuration:manage'"
              type="primary"
              @click="editConfiguration()"
            >
              {{ $t('agent-manager.configuration.add') }}
            </a-button>
          </div>
          <a-table
            :columns="configurationColumns"
            :data-source="configurations"
            :loading="loading"
            :pagination="configurationPagination"
            :scroll="{ x: 1250 }"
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
                <a-tag :color="record.status === 'enabled' ? 'green' : 'default'">
                  {{ $t(`agent-manager.status.${record.status}`) }}
                </a-tag>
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
                  <a-button
                    v-access:code="'agent-manager:configuration:manage'"
                    :disabled="record.status !== 'enabled'"
                    size="small"
                    type="link"
                    @click="openEnrollmentTicket(record)"
                  >
                    {{ $t('agent-manager.configuration.issueEnrollmentTicket') }}
                  </a-button>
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
          <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <a-select
              v-model:value="authorityFilter.environmentId"
              :options="environmentOptions"
              :placeholder="$t('agent-manager.common.allEnvironments')"
              allow-clear
              style="width: 260px"
              @change="authorityEnvironmentChanged"
            />
            <a-button
              v-access:code="'agent-manager:ca:manage'"
              type="primary"
              @click="editAuthority()"
            >
              {{ $t('agent-manager.ca.add') }}
            </a-button>
          </div>
          <a-table
            :columns="authorityColumns"
            :data-source="authorities"
            :loading="loading"
            :pagination="authorityPagination"
            :scroll="{ x: 1400 }"
            row-key="id"
            @change="authorityTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'name'">
                <div class="font-medium">{{ record.name }}</div>
                <div class="font-mono text-xs text-muted-foreground">{{ record.serialNumber }}</div>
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
                <a-tag :color="record.status === 'enabled' ? 'green' : 'default'">
                  {{ $t(`agent-manager.status.${record.status}`) }}
                </a-tag>
              </template>
              <template v-else-if="column.key === 'action'">
                <a-space :size="2">
                  <a-switch
                    v-access:code="'agent-manager:ca:manage'"
                    :checked="record.status === 'enabled'"
                    size="small"
                    @change="(checked: boolean) => changeAuthorityStatus(record, checked)"
                  />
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
      </a-tabs>
    </a-card>

    <a-modal
      v-model:open="configurationEditorOpen"
      :confirm-loading="saving"
      :title="
        editingConfiguration
          ? $t('agent-manager.configuration.edit')
          : $t('agent-manager.configuration.add')
      "
      width="1040px"
      @ok="saveConfiguration"
    >
      <a-form ref="configurationFormRef" :label-col="{ span: 7 }" :model="configurationForm">
        <a-form-item
          :label="$t('agent-manager.common.environment')"
          name="environmentId"
          :rules="[{ required: true }]"
        >
          <a-select
            v-model:value="configurationForm.environmentId"
            :disabled="Boolean(editingConfiguration)"
            :options="environmentOptions"
            @change="configurationFormEnvironmentChanged"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.common.agentType')">
          <a-input value="task" disabled />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.configuration.certificateAuthority')"
          name="certificateAuthorityId"
          :rules="[{ required: true }]"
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
        >
          <a-input-number
            v-model:value="configurationForm.certificateValidityDays"
            :max="3650"
            :min="1"
          />
        </a-form-item>
        <a-divider orientation="left">{{ $t('agent-manager.secret.title') }}</a-divider>
        <SecretSettingsEditor v-model="configurationForm.secretSettings" />
        <a-form-item :label="$t('agent-manager.common.status')">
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
        >
          <a-select
            v-model:value="authorityForm.environmentId"
            :disabled="Boolean(editingAuthority)"
            :options="environmentOptions"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.ca.name')" name="name" :rules="[{ required: true }]">
          <a-input v-model:value="authorityForm.name" :maxlength="128" />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.ca.certificatePem')"
          name="certificatePem"
          :rules="[{ required: true }]"
        >
          <a-textarea v-model:value="authorityForm.certificatePem" :rows="8" class="font-mono" />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.ca.privateKeyPem')"
          name="privateKeyPem"
          :rules="editingAuthority ? [] : [{ required: true }]"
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
        <a-form-item :label="$t('agent-manager.common.status')">
          <a-switch v-model:checked="authorityForm.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="enrollmentTicketOpen"
      :footer="enrollmentTicket ? null : undefined"
      :title="$t('agent-manager.configuration.enrollmentTicket')"
      width="760px"
      @after-open-change="closeEnrollmentTicket"
      @ok="issueEnrollmentTicket"
    >
      <template v-if="enrollmentTicket">
        <a-alert
          class="mb-4"
          :description="$t('agent-manager.configuration.enrollmentTicketHint')"
          :message="$t('agent-manager.configuration.enrollmentTicketOnce')"
          show-icon
          type="warning"
        />
        <a-input-group compact>
          <a-input :value="enrollmentTicket" readonly style="width: calc(100% - 90px)" />
          <a-button style="width: 90px" @click="copyEnrollmentTicket">
            {{ $t('agent-manager.common.copy') }}
          </a-button>
        </a-input-group>
        <div class="mt-3 text-sm text-muted-foreground">
          {{
            $t('agent-manager.configuration.enrollmentTicketExpiresAt', {
              value: enrollmentTicketExpiresAt,
            })
          }}
        </div>
      </template>
      <a-form v-else :label-col="{ span: 8 }">
        <a-alert
          class="mb-4"
          :message="$t('agent-manager.configuration.enrollmentTicketIssueHint')"
          show-icon
          type="info"
        />
        <a-form-item :label="$t('agent-manager.configuration.enrollmentTicketValidity')">
          <a-input-number v-model:value="enrollmentTicketValidityMinutes" :max="43200" :min="1" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
