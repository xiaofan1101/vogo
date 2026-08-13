<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AgentStatus,
  deleteAgentApi,
  deleteExecutorGroupApi,
  drainAgentApi,
  generateAgentCredentialApi,
  getAgentsApi,
  getExecutorGroupsApi,
  type JobCenterApi,
  setAgentStatusApi,
  setExecutorGroupStatusApi,
} from '#/api/job-center';
import { $t } from '#/locales';

import { statusColor, statusText } from '../shared';
import GroupEditorDrawer from './group-editor-drawer.vue';

defineOptions({ name: 'TaskCenterAgents' });

const loading = ref(false);
const errorMessage = ref('');
const agents = ref<JobCenterApi.Agent[]>([]);
const groups = ref<JobCenterApi.ExecutorGroup[]>([]);
const currentGroup = ref<JobCenterApi.ExecutorGroup>();
const groupEditorOpen = ref(false);
const credentialOpen = ref(false);
const credential = ref<JobCenterApi.AgentCredentialResult>();
const credentialFormRef = ref();
const credentialSubmitting = ref(false);
const credentialForm = reactive({ agentId: '', groupId: '', name: '' });
const agentIdPattern = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$/;
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  groupId: undefined as string | undefined,
  keyword: '',
  status: undefined as AgentStatus | undefined,
});

const columns = [
  { dataIndex: 'name', title: $t('task-center.agents.name'), width: 220 },
  { dataIndex: 'groupName', title: $t('task-center.agents.executorGroup'), width: 150 },
  { dataIndex: 'host', title: $t('task-center.agents.address'), width: 210 },
  { dataIndex: 'version', title: $t('task-center.agents.version'), width: 110 },
  { dataIndex: 'slots', title: $t('task-center.agents.running'), width: 140 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 105 },
  { dataIndex: 'lastSeenAt', title: $t('task-center.agents.lastHeartbeat'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('task-center.common.actions'), width: 300 },
];

async function loadGroups() {
  groups.value = (await getExecutorGroupsApi({ page: 1, pageSize: 100 })).items;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const data = await getAgentsApi({
      groupId: filters.groupId,
      keyword: filters.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
    });
    agents.value = data.items;
    pagination.total = data.total;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function search() {
  pagination.current = 1;
  loadData();
}

function reset() {
  filters.groupId = undefined;
  filters.keyword = '';
  filters.status = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function editGroup(group?: JobCenterApi.ExecutorGroup) {
  currentGroup.value = group;
  groupEditorOpen.value = true;
}

async function groupSaved() {
  await Promise.all([loadGroups(), loadData()]);
}

function changeGroupStatus(group: JobCenterApi.ExecutorGroup) {
  const enabled = group.status === 'disabled';
  Modal.confirm({
    content: enabled
      ? $t('task-center.executorGroups.enableConfirm', { name: group.name })
      : $t('task-center.executorGroups.disableConfirm', { name: group.name }),
    title: enabled
      ? $t('task-center.executorGroups.enable')
      : $t('task-center.executorGroups.disable'),
    async onOk() {
      await setExecutorGroupStatusApi(group.id, enabled);
      message.success($t('task-center.executorGroups.statusChanged'));
      await loadGroups();
    },
  });
}

function removeGroup(group: JobCenterApi.ExecutorGroup) {
  Modal.confirm({
    content: $t('task-center.executorGroups.deleteConfirm', { name: group.name }),
    title: $t('task-center.executorGroups.delete'),
    async onOk() {
      await deleteExecutorGroupApi(group.id);
      message.success($t('task-center.executorGroups.deleted'));
      if (filters.groupId === group.id) filters.groupId = undefined;
      await Promise.all([loadGroups(), loadData()]);
    },
  });
}

function showCreateCredential() {
  credential.value = undefined;
  credentialForm.agentId = '';
  credentialForm.groupId = '';
  credentialForm.name = '';
  credentialOpen.value = true;
}

async function submitCredential() {
  try {
    await credentialFormRef.value?.validateFields();
    credentialSubmitting.value = true;
    credential.value = await generateAgentCredentialApi({ ...credentialForm });
    await loadData();
  } finally {
    credentialSubmitting.value = false;
  }
}

function rotateCredential(record: JobCenterApi.Agent) {
  Modal.confirm({
    content: $t('task-center.agents.rotateCredentialConfirm', { name: record.name }),
    title: $t('task-center.agents.credential'),
    async onOk() {
      credential.value = await generateAgentCredentialApi({ id: record.id });
      credentialOpen.value = true;
    },
  });
}

function credentialOpenChanged(value: boolean) {
  if (!value) credential.value = undefined;
}

async function copyCredential() {
  if (!credential.value?.token) return;
  await navigator.clipboard.writeText(credential.value.token);
  message.success($t('task-center.common.copied'));
}

function changeStatus(record: JobCenterApi.Agent) {
  const enabled = record.status === 'disabled';
  Modal.confirm({
    content: enabled
      ? $t('task-center.agents.enableConfirm', { name: record.name })
      : $t('task-center.agents.disableConfirm', { name: record.name }),
    title: enabled ? $t('task-center.agents.enable') : $t('task-center.agents.disable'),
    async onOk() {
      await setAgentStatusApi(record.id, enabled);
      message.success($t('task-center.agents.statusChanged'));
      await loadData();
    },
  });
}

function drain(record: JobCenterApi.Agent) {
  const draining = record.status !== 'draining';
  Modal.confirm({
    content: draining
      ? $t('task-center.agents.drainConfirm')
      : $t('task-center.agents.resumeConfirm'),
    title: draining ? $t('task-center.agents.drain') : $t('task-center.agents.resume'),
    async onOk() {
      await drainAgentApi(record.id, draining);
      message.success(
        draining ? $t('task-center.agents.drainStarted') : $t('task-center.agents.resumed'),
      );
      await loadData();
    },
  });
}

function removeAgent(record: JobCenterApi.Agent) {
  Modal.confirm({
    content: $t('task-center.agents.deleteConfirm', { name: record.name }),
    title: $t('task-center.agents.delete'),
    async onOk() {
      await deleteAgentApi(record.id);
      message.success($t('task-center.agents.deleted'));
      await Promise.all([loadGroups(), loadData()]);
    },
  });
}

onMounted(async () => {
  try {
    await Promise.all([loadGroups(), loadData()]);
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
});
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('task-center.agents.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ $t('task-center.agents.description') }}</p>
      </div>
      <a-space>
        <a-button :loading="loading" @click="loadData">
          {{ $t('task-center.common.refresh') }}
        </a-button>
        <a-button v-access:code="'job-center:agent:credential'" @click="showCreateCredential">
          {{ $t('task-center.agents.createCredential') }}
        </a-button>
        <a-button
          v-access:code="'job-center:executor-group:manage'"
          type="primary"
          @click="editGroup()"
        >
          {{ $t('task-center.executorGroups.add') }}
        </a-button>
      </a-space>
    </div>

    <a-row class="mb-4" :gutter="[12, 12]">
      <a-col v-for="group in groups" :key="group.id" :lg="8" :md="12" :xs="24">
        <a-card size="small">
          <div class="flex items-start justify-between">
            <div>
              <div class="font-medium">{{ group.name }}</div>
              <div class="mt-1 font-mono text-xs text-muted-foreground">{{ group.code }}</div>
            </div>
            <a-space :size="2">
              <a-tag :color="statusColor(group.status)">{{ statusText(group.status) }}</a-tag>
              <a-button
                v-access:code="'job-center:executor-group:manage'"
                size="small"
                type="link"
                @click="editGroup(group)"
              >
                {{ $t('task-center.executorGroups.edit') }}
              </a-button>
              <a-button
                v-access:code="'job-center:executor-group:manage'"
                size="small"
                type="link"
                @click="changeGroupStatus(group)"
              >
                {{
                  group.status === 'enabled'
                    ? $t('task-center.executorGroups.disable')
                    : $t('task-center.executorGroups.enable')
                }}
              </a-button>
              <a-button
                v-access:code="'job-center:executor-group:manage'"
                danger
                size="small"
                type="link"
                @click="removeGroup(group)"
              >
                {{ $t('task-center.executorGroups.delete') }}
              </a-button>
            </a-space>
          </div>
          <a-progress
            class="mt-3"
            :percent="
              group.agentCount ? Math.round((group.onlineAgentCount / group.agentCount) * 100) : 0
            "
            size="small"
          />
          <div class="text-xs text-muted-foreground">
            {{ group.onlineAgentCount }} / {{ group.agentCount }}
            {{ $t('task-center.status.online') }}
          </div>
          <div class="mt-2 text-xs text-muted-foreground">
            {{ $t(`task-center.options.route.${group.routeStrategy}`) }} ·
            {{ $t(`task-center.options.block.${group.blockStrategy}`) }} ·
            {{ $t('task-center.jobs.maxConcurrency') }} {{ group.maxConcurrency }}
          </div>
        </a-card>
      </a-col>
    </a-row>

    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('task-center.agents.name')">
          <a-input v-model:value="filters.keyword" allow-clear @press-enter="search" />
        </a-form-item>
        <a-form-item :label="$t('task-center.agents.executorGroup')">
          <a-select
            v-model:value="filters.groupId"
            :options="groups.map((item) => ({ label: item.name, value: item.id }))"
            allow-clear
            style="width: 180px"
          />
        </a-form-item>
        <a-form-item :label="$t('task-center.common.status')">
          <a-select
            v-model:value="filters.status"
            :options="
              ['pending', 'online', 'offline', 'draining', 'disabled', 'revoked'].map((value) => ({
                label: $t(`task-center.status.${value}`),
                value,
              }))
            "
            allow-clear
            style="width: 140px"
          />
        </a-form-item>
        <a-form-item>
          <a-space>
            <a-button type="primary" @click="search">
              {{ $t('task-center.common.search') }}
            </a-button>
            <a-button @click="reset">{{ $t('task-center.common.reset') }}</a-button>
          </a-space>
        </a-form-item>
      </a-form>
    </a-card>

    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-card>
      <a-table
        :columns="columns"
        :data-source="agents"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          showSizeChanger: true,
          showTotal: (total: number) => $t('task-center.common.total', { total }),
          total: pagination.total,
        }"
        :scroll="{ x: 1350 }"
        row-key="id"
        size="middle"
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">
            <div class="font-medium">{{ record.name }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.agentId }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'host'">
            <div>{{ record.hostname || '-' }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.ip || '-' }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'version'">
            <div>{{ record.version || '-' }}</div>
            <div class="text-xs text-muted-foreground">{{ record.os }}/{{ record.arch }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'slots'">
            {{ record.totalSlots - record.availableSlots }} / {{ record.totalSlots }}
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'lastSeenAt'">
            {{ record.lastSeenAt || '-' }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space :size="2">
              <a-button
                v-if="record.status !== 'revoked'"
                v-access:code="'job-center:agent:credential'"
                size="small"
                type="link"
                @click="rotateCredential(record)"
              >
                {{ $t('task-center.agents.credential') }}
              </a-button>
              <a-button
                v-if="record.status !== 'revoked'"
                v-access:code="'job-center:agent:status'"
                :danger="record.status !== 'disabled'"
                size="small"
                type="link"
                @click="changeStatus(record)"
              >
                {{
                  record.status === 'disabled'
                    ? $t('task-center.agents.enable')
                    : $t('task-center.agents.disable')
                }}
              </a-button>
              <a-button
                v-if="['draining', 'online'].includes(record.status)"
                v-access:code="'job-center:agent:drain'"
                size="small"
                type="link"
                @click="drain(record)"
              >
                {{
                  record.status === 'draining'
                    ? $t('task-center.agents.resume')
                    : $t('task-center.agents.drain')
                }}
              </a-button>
              <a-button
                v-access:code="'job-center:agent:delete'"
                danger
                size="small"
                type="link"
                @click="removeAgent(record)"
              >
                {{ $t('task-center.agents.delete') }}
              </a-button>
            </a-space>
          </template>
        </template>
        <template #emptyText>
          <a-empty :description="$t('task-center.common.empty')" />
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="credentialOpen"
      :footer="null"
      :title="$t('task-center.agents.credential')"
      width="620px"
      @after-open-change="credentialOpenChanged"
    >
      <template v-if="credential">
        <a-alert
          class="mb-4"
          :message="$t('task-center.agents.credentialOnce')"
          show-icon
          type="warning"
        />
        <a-input-group compact>
          <a-input :value="credential.token" readonly style="width: calc(100% - 90px)" />
          <a-button style="width: 90px" @click="copyCredential">
            {{ $t('task-center.common.copy') }}
          </a-button>
        </a-input-group>
        <div class="mt-2 text-xs text-muted-foreground">
          <template v-if="credential.expiresAt">
            {{ $t('task-center.agents.expiresAt') }}: {{ credential.expiresAt }}
          </template>
          <template v-else>
            {{ $t('task-center.agents.credentialLongLived') }}
          </template>
        </div>
      </template>
      <a-form v-else ref="credentialFormRef" :label-col="{ span: 6 }" :model="credentialForm">
        <a-form-item
          :label="$t('task-center.agents.executorGroup')"
          name="groupId"
          :rules="[{ required: true, message: $t('task-center.validation.group') }]"
        >
          <a-select
            v-model:value="credentialForm.groupId"
            :options="groups.map((item) => ({ label: item.name, value: item.id }))"
          />
        </a-form-item>
        <a-form-item
          :label="$t('task-center.agents.agentId')"
          name="agentId"
          :rules="[
            { required: true, message: $t('task-center.validation.agentId') },
            { pattern: agentIdPattern, message: $t('task-center.validation.agentIdFormat') },
          ]"
        >
          <a-input v-model:value="credentialForm.agentId" />
        </a-form-item>
        <a-form-item
          :label="$t('task-center.agents.name')"
          name="name"
          :rules="[{ required: true, message: $t('task-center.validation.agentName') }]"
        >
          <a-input v-model:value="credentialForm.name" />
        </a-form-item>
        <div class="text-right">
          <a-button :loading="credentialSubmitting" type="primary" @click="submitCredential">
            {{ $t('task-center.agents.createCredential') }}
          </a-button>
        </div>
      </a-form>
    </a-modal>

    <GroupEditorDrawer v-model:open="groupEditorOpen" :group="currentGroup" @success="groupSaved" />
  </div>
</template>
