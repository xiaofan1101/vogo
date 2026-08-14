<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  type AgentManagerApi,
  deleteAgentNodeApi,
  drainAgentNodeApi,
  generateAgentNodeCredentialApi,
  getAgentConnectionsApi,
  getAgentNodesApi,
  getCertificateAuthoritiesApi,
  getRuntimeEnvironmentOptionsApi,
  issueAgentNodeCertificateApi,
  setAgentNodeStatusApi,
} from '#/api/agent-manager';
import { $t } from '#/locales';

defineOptions({ name: 'AgentNodes' });

const { hasAccessByCodes } = useAccess();
const canViewConnections = computed(() => hasAccessByCodes(['agent-manager:connection:list']));
const canIssueCertificates = computed(() => hasAccessByCodes(['agent-manager:node:certificate']));

const loading = ref(false);
const submitting = ref(false);
const items = ref<AgentManagerApi.AgentNode[]>([]);
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const authorities = ref<AgentManagerApi.CertificateAuthority[]>([]);
const connections = ref<AgentManagerApi.AgentConnection[]>([]);
const errorMessage = ref('');
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  environmentId: undefined as string | undefined,
  keyword: '',
  status: undefined as AgentManagerApi.NodeStatus | undefined,
});

const credentialOpen = ref(false);
const credentialFormRef = ref();
const credentialResult = ref<AgentManagerApi.NodeCredentialResult>();
const credentialExpiresAt = ref('');
const credentialForm = reactive<AgentManagerApi.NodeCredentialParams>({
  agentId: '',
  agentType: 'task',
  environmentId: '',
  name: '',
});

const certificateOpen = ref(false);
const certificateResultOpen = ref(false);
const certificateResult = ref<AgentManagerApi.NodeCertificateResult>();
const certificateFormRef = ref();
const certificateForm = reactive({
  certificateAuthorityId: '',
  nodeId: '',
  validityDays: 90,
});

const environmentOptions = computed(() =>
  environments.value.map((item) => ({
    label: `${item.name} (${item.code})`,
    value: item.id,
  })),
);
const authorityOptions = computed(() =>
  authorities.value
    .filter((item) => item.status === 'enabled')
    .map((item) => ({
      disabled: item.environmentId !== selectedNode.value?.environmentId,
      label: `${item.name} (${item.environmentName})`,
      value: item.id,
    })),
);
const selectedNode = computed(() => items.value.find((item) => item.id === certificateForm.nodeId));
const connectionMap = computed(() => {
  const result = new Map<string, AgentManagerApi.AgentConnection>();
  for (const item of connections.value) {
    result.set(`${item.environmentId}:${item.agentType}:${item.agentId}`, item);
  }
  return result;
});
const columns = computed(() => [
  { dataIndex: 'name', title: $t('agent-manager.nodes.name'), width: 230 },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 190 },
  { dataIndex: 'runtime', title: $t('agent-manager.nodes.runtime'), width: 210 },
  { dataIndex: 'labels', title: $t('agent-manager.nodes.labels'), width: 260 },
  { dataIndex: 'slots', title: $t('agent-manager.nodes.slots'), width: 130 },
  { dataIndex: 'configRevision', title: $t('agent-manager.configuration.revision'), width: 120 },
  { dataIndex: 'connection', title: $t('agent-manager.nodes.connection'), width: 150 },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  { dataIndex: 'lastSeenAt', title: $t('agent-manager.nodes.lastSeen'), width: 190 },
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 390 },
]);

function connectionFor(node: AgentManagerApi.AgentNode) {
  return connectionMap.value.get(`${node.environmentId}:${node.agentType}:${node.agentId}`);
}

function statusColor(status: AgentManagerApi.NodeStatus) {
  return {
    disabled: 'default',
    draining: 'orange',
    offline: 'default',
    online: 'green',
    pending: 'blue',
    revoked: 'red',
  }[status];
}

async function loadOptions() {
  environments.value = (await getRuntimeEnvironmentOptionsApi()).items;
  if (canIssueCertificates.value) {
    authorities.value = (await getCertificateAuthoritiesApi({ page: 1, pageSize: 100 })).items;
  }
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const requests: [
      Promise<AgentManagerApi.PageResult<AgentManagerApi.AgentNode>>,
      Promise<{ items: AgentManagerApi.AgentConnection[] }> | undefined,
    ] = [
      getAgentNodesApi({
        environmentId: filters.environmentId,
        keyword: filters.keyword || undefined,
        page: pagination.current,
        pageSize: pagination.pageSize,
        status: filters.status,
      }),
      canViewConnections.value ? getAgentConnectionsApi() : undefined,
    ];
    const [nodes, live] = await Promise.all([
      requests[0],
      requests[1] ?? Promise.resolve({ items: [] }),
    ]);
    items.value = nodes.items;
    pagination.total = nodes.total;
    connections.value = live.items;
  } catch {
    errorMessage.value = $t('agent-manager.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function search() {
  pagination.current = 1;
  loadData();
}

function reset() {
  filters.environmentId = undefined;
  filters.keyword = '';
  filters.status = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function createCredential() {
  credentialResult.value = undefined;
  credentialExpiresAt.value = '';
  Object.assign(credentialForm, {
    agentId: '',
    agentType: 'task',
    environmentId: environments.value[0]?.id ?? '',
    id: undefined,
    name: '',
  });
  credentialOpen.value = true;
}

function rotateCredential(node: AgentManagerApi.AgentNode) {
  Modal.confirm({
    content: $t('agent-manager.nodes.rotateConfirm', { name: node.name || node.agentId }),
    title: $t('agent-manager.nodes.credential'),
    async onOk() {
      credentialResult.value = await generateAgentNodeCredentialApi({ id: node.id });
      credentialExpiresAt.value = '';
      credentialOpen.value = true;
      await loadData();
    },
  });
}

async function submitCredential() {
  await credentialFormRef.value?.validateFields();
  submitting.value = true;
  try {
    credentialResult.value = await generateAgentNodeCredentialApi({
      ...credentialForm,
      expiresAt: credentialExpiresAt.value
        ? new Date(credentialExpiresAt.value).toISOString()
        : undefined,
    });
    await loadData();
  } finally {
    submitting.value = false;
  }
}

function closeCredential(open: boolean) {
  if (!open) {
    credentialResult.value = undefined;
    credentialForm.agentId = '';
    credentialForm.name = '';
  }
}

async function copy(value?: string) {
  if (!value) return;
  await navigator.clipboard.writeText(value);
  message.success($t('agent-manager.common.copied'));
}

function issueCertificate(node: AgentManagerApi.AgentNode) {
  certificateResult.value = undefined;
  Object.assign(certificateForm, {
    certificateAuthorityId:
      authorities.value.find(
        (item) => item.environmentId === node.environmentId && item.status === 'enabled',
      )?.id ?? '',
    nodeId: node.id,
    validityDays: 90,
  });
  certificateOpen.value = true;
}

async function submitCertificate() {
  await certificateFormRef.value?.validateFields();
  submitting.value = true;
  try {
    certificateResult.value = await issueAgentNodeCertificateApi(
      certificateForm.nodeId,
      certificateForm.certificateAuthorityId,
      certificateForm.validityDays,
    );
    certificateOpen.value = false;
    certificateResultOpen.value = true;
    await loadData();
  } finally {
    submitting.value = false;
  }
}

function closeCertificateResult(open: boolean) {
  if (!open) certificateResult.value = undefined;
}

async function changeStatus(node: AgentManagerApi.AgentNode, enabled: boolean) {
  await setAgentNodeStatusApi(node.id, enabled);
  message.success($t('agent-manager.common.statusChanged'));
  await loadData();
}

async function changeDrain(node: AgentManagerApi.AgentNode, draining: boolean) {
  await drainAgentNodeApi(node.id, draining);
  message.success(
    draining ? $t('agent-manager.nodes.drainStarted') : $t('agent-manager.nodes.resumed'),
  );
  await loadData();
}

function remove(node: AgentManagerApi.AgentNode) {
  Modal.confirm({
    content: $t('agent-manager.nodes.deleteConfirm', { name: node.name || node.agentId }),
    title: $t('agent-manager.common.delete'),
    async onOk() {
      await deleteAgentNodeApi(node.id);
      message.success($t('agent-manager.common.deleted'));
      await loadData();
    },
  });
}

onMounted(async () => {
  await loadOptions();
  await loadData();
});
</script>

<template>
  <div v-access:code="'agent-manager:node:list'" class="p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('agent-manager.nodes.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">
          {{ $t('agent-manager.nodes.description') }}
        </p>
      </div>
      <a-space>
        <a-button :loading="loading" @click="loadData">
          {{ $t('agent-manager.common.refresh') }}
        </a-button>
        <a-button
          v-access:code="'agent-manager:node:credential'"
          type="primary"
          @click="createCredential"
        >
          {{ $t('agent-manager.nodes.create') }}
        </a-button>
      </a-space>
    </div>

    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('agent-manager.common.keyword')">
          <a-input v-model:value="filters.keyword" allow-clear @press-enter="search" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.common.environment')">
          <a-select
            v-model:value="filters.environmentId"
            :options="environmentOptions"
            allow-clear
            style="width: 230px"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.common.status')">
          <a-select
            v-model:value="filters.status"
            :options="
              ['pending', 'online', 'offline', 'draining', 'disabled', 'revoked'].map((value) => ({
                label: $t(`agent-manager.status.${value}`),
                value,
              }))
            "
            allow-clear
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item>
          <a-space>
            <a-button type="primary" @click="search">
              {{ $t('agent-manager.common.search') }}
            </a-button>
            <a-button @click="reset">{{ $t('agent-manager.common.reset') }}</a-button>
          </a-space>
        </a-form-item>
      </a-form>
    </a-card>

    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-card>
      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          showSizeChanger: true,
          total: pagination.total,
        }"
        :scroll="{ x: 1900 }"
        row-key="id"
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">
            <div class="font-medium">{{ record.name || record.agentId }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.agentId }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'environmentName'">
            <div>{{ record.environmentName }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.environmentCode }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'runtime'">
            <div>{{ record.hostname || '-' }} · {{ record.ip || '-' }}</div>
            <div class="text-xs text-muted-foreground">
              {{ record.version || '-' }} · {{ record.os || '-' }}/{{ record.arch || '-' }}
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'labels'">
            <a-space :size="[4, 4]" wrap>
              <a-tag v-for="(value, key) in record.labels" :key="key">
                {{ key }}={{ value }}
              </a-tag>
              <span v-if="!Object.keys(record.labels || {}).length">-</span>
            </a-space>
          </template>
          <template v-else-if="column.dataIndex === 'slots'">
            {{ record.availableSlots }} / {{ record.totalSlots }}
          </template>
          <template v-else-if="column.dataIndex === 'connection'">
            <template v-if="canViewConnections">
              <a-tag :color="connectionFor(record) ? 'green' : 'default'">
                {{
                  connectionFor(record)
                    ? $t('agent-manager.nodes.channelsConnected', {
                        connected: connectionFor(record)?.channels.filter((item) => item.connected)
                          .length,
                        total: 6,
                      })
                    : $t('agent-manager.nodes.noConnection')
                }}
              </a-tag>
            </template>
            <span v-else>-</span>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="statusColor(record.status)">
              {{ $t(`agent-manager.status.${record.status}`) }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'lastSeenAt'">
            {{ record.lastSeenAt || '-' }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space :size="2">
              <a-switch
                v-if="record.status !== 'revoked'"
                v-access:code="'agent-manager:node:status'"
                :checked="record.status !== 'disabled'"
                size="small"
                @change="(checked: boolean) => changeStatus(record, checked)"
              />
              <a-button
                v-if="!['disabled', 'pending', 'revoked'].includes(record.status)"
                v-access:code="'agent-manager:node:drain'"
                size="small"
                type="link"
                @click="changeDrain(record, record.status !== 'draining')"
              >
                {{
                  record.status === 'draining'
                    ? $t('agent-manager.nodes.resume')
                    : $t('agent-manager.nodes.drain')
                }}
              </a-button>
              <a-button
                v-access:code="'agent-manager:node:credential'"
                size="small"
                type="link"
                @click="rotateCredential(record)"
              >
                {{ $t('agent-manager.nodes.credential') }}
              </a-button>
              <a-button
                v-access:code="'agent-manager:node:certificate'"
                size="small"
                type="link"
                @click="issueCertificate(record)"
              >
                {{ $t('agent-manager.nodes.issueCertificate') }}
              </a-button>
              <a-button
                v-access:code="'agent-manager:node:delete'"
                danger
                size="small"
                type="link"
                @click="remove(record)"
              >
                {{ $t('agent-manager.common.delete') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="credentialOpen"
      :confirm-loading="submitting"
      :footer="credentialResult ? null : undefined"
      :title="$t('agent-manager.nodes.credential')"
      width="680px"
      @after-open-change="closeCredential"
      @ok="submitCredential"
    >
      <template v-if="credentialResult">
        <a-alert
          class="mb-4"
          :message="$t('agent-manager.nodes.secretOnce')"
          show-icon
          type="warning"
        />
        <a-input-group compact>
          <a-input :value="credentialResult.token" readonly style="width: calc(100% - 90px)" />
          <a-button style="width: 90px" @click="copy(credentialResult.token)">
            {{ $t('agent-manager.common.copy') }}
          </a-button>
        </a-input-group>
        <div class="mt-3 text-sm text-muted-foreground">
          {{
            credentialResult.expiresAt
              ? $t('agent-manager.nodes.expiresAtValue', { value: credentialResult.expiresAt })
              : $t('agent-manager.nodes.longLived')
          }}
        </div>
      </template>
      <a-form v-else ref="credentialFormRef" :label-col="{ span: 6 }" :model="credentialForm">
        <a-form-item
          :label="$t('agent-manager.common.environment')"
          name="environmentId"
          :rules="[{ required: true }]"
        >
          <a-select v-model:value="credentialForm.environmentId" :options="environmentOptions" />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.nodes.agentId')"
          name="agentId"
          :rules="[{ required: true }, { pattern: /^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$/ }]"
        >
          <a-input v-model:value="credentialForm.agentId" />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.nodes.name')"
          name="name"
          :rules="[{ required: true }]"
        >
          <a-input v-model:value="credentialForm.name" :maxlength="128" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.nodes.expiresAt')">
          <a-input v-model:value="credentialExpiresAt" type="datetime-local" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="certificateOpen"
      :confirm-loading="submitting"
      :title="$t('agent-manager.nodes.issueCertificate')"
      @ok="submitCertificate"
    >
      <a-form ref="certificateFormRef" :label-col="{ span: 7 }" :model="certificateForm">
        <a-form-item :label="$t('agent-manager.nodes.node')">
          <a-input :value="selectedNode?.name || selectedNode?.agentId" disabled />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.nodes.ca')"
          name="certificateAuthorityId"
          :rules="[{ required: true }]"
        >
          <a-select
            v-model:value="certificateForm.certificateAuthorityId"
            :options="authorityOptions"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.nodes.validityDays')">
          <a-input-number v-model:value="certificateForm.validityDays" :max="825" :min="1" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="certificateResultOpen"
      :footer="null"
      :title="$t('agent-manager.nodes.certificateResult')"
      width="780px"
      @after-open-change="closeCertificateResult"
    >
      <a-alert
        class="mb-4"
        :message="$t('agent-manager.nodes.certificateOnce')"
        show-icon
        type="warning"
      />
      <div class="mb-2 font-medium">{{ $t('agent-manager.nodes.certificatePem') }}</div>
      <a-textarea :rows="8" :value="certificateResult?.certificatePem" readonly />
      <a-button class="mt-2" @click="copy(certificateResult?.certificatePem)">
        {{ $t('agent-manager.common.copy') }}
      </a-button>
      <div class="mb-2 mt-4 font-medium">{{ $t('agent-manager.nodes.privateKeyPem') }}</div>
      <a-textarea :rows="8" :value="certificateResult?.privateKeyPem" readonly />
      <a-button class="mt-2" @click="copy(certificateResult?.privateKeyPem)">
        {{ $t('agent-manager.common.copy') }}
      </a-button>
    </a-modal>
  </div>
</template>
