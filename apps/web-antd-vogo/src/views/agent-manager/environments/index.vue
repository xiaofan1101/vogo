<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AgentManagerApi,
  deleteRuntimeEnvironmentApi,
  getRuntimeEnvironmentsApi,
  saveRuntimeEnvironmentApi,
  setRuntimeEnvironmentStatusApi,
} from '#/api/agent-manager';
import { $t } from '#/locales';

defineOptions({ name: 'AgentRuntimeEnvironments' });

const loading = ref(false);
const saving = ref(false);
const errorMessage = ref('');
const items = ref<AgentManagerApi.RuntimeEnvironment[]>([]);
const editorOpen = ref(false);
const editing = ref<AgentManagerApi.RuntimeEnvironment>();
const formRef = ref();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  keyword: '',
  status: undefined as AgentManagerApi.EnabledStatus | undefined,
});
const formState = reactive<AgentManagerApi.RuntimeEnvironmentSaveParams>({
  code: '',
  description: '',
  enabled: true,
  name: '',
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('agent-manager.environments.name'), width: 240 },
  { dataIndex: 'code', title: $t('agent-manager.environments.code'), width: 180 },
  { dataIndex: 'nodes', title: $t('agent-manager.environments.nodes'), width: 150 },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  { dataIndex: 'updatedAt', title: $t('agent-manager.common.updatedAt'), width: 190 },
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 220 },
]);

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const data = await getRuntimeEnvironmentsApi({
      keyword: filters.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
    });
    items.value = data.items;
    pagination.total = data.total;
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
  filters.keyword = '';
  filters.status = undefined;
  search();
}

function openEditor(item?: AgentManagerApi.RuntimeEnvironment) {
  editing.value = item;
  Object.assign(formState, {
    code: item?.code ?? '',
    description: item?.description ?? '',
    enabled: item ? item.status === 'enabled' : true,
    id: item?.id,
    name: item?.name ?? '',
  });
  editorOpen.value = true;
}

async function save() {
  await formRef.value?.validateFields();
  saving.value = true;
  try {
    await saveRuntimeEnvironmentApi({ ...formState });
    message.success($t('agent-manager.common.saved'));
    editorOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function changeStatus(item: AgentManagerApi.RuntimeEnvironment, enabled: boolean) {
  await setRuntimeEnvironmentStatusApi(item.id, enabled);
  message.success($t('agent-manager.common.statusChanged'));
  await loadData();
}

function remove(item: AgentManagerApi.RuntimeEnvironment) {
  Modal.confirm({
    content: $t('agent-manager.environments.deleteConfirm', { name: item.name }),
    title: $t('agent-manager.environments.delete'),
    async onOk() {
      await deleteRuntimeEnvironmentApi(item.id);
      message.success($t('agent-manager.common.deleted'));
      await loadData();
    },
  });
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'agent-manager:environment:list'" class="p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('agent-manager.environments.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">
          {{ $t('agent-manager.environments.description') }}
        </p>
      </div>
      <a-button
        v-access:code="'agent-manager:environment:manage'"
        type="primary"
        @click="openEditor()"
      >
        {{ $t('agent-manager.environments.add') }}
      </a-button>
    </div>

    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('agent-manager.common.keyword')">
          <a-input v-model:value="filters.keyword" allow-clear @press-enter="search" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.common.status')">
          <a-select
            v-model:value="filters.status"
            :options="[
              { label: $t('agent-manager.status.enabled'), value: 'enabled' },
              { label: $t('agent-manager.status.disabled'), value: 'disabled' },
            ]"
            allow-clear
            style="width: 140px"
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
        :scroll="{ x: 1100 }"
        row-key="id"
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">
            <div class="font-medium">
              {{ record.name }}
              <a-tag v-if="record.isDefault" color="blue">
                {{ $t('agent-manager.environments.default') }}
              </a-tag>
            </div>
            <div class="truncate text-xs text-muted-foreground">
              {{ record.description || '-' }}
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'code'">
            <span class="font-mono text-xs">{{ record.code }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'nodes'">
            {{ record.onlineCount }} / {{ record.nodeCount }}
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 'enabled' ? 'green' : 'default'">
              {{ $t(`agent-manager.status.${record.status}`) }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space :size="2">
              <a-switch
                v-access:code="'agent-manager:environment:manage'"
                :checked="record.status === 'enabled'"
                size="small"
                @change="(checked: boolean) => changeStatus(record, checked)"
              />
              <a-button
                v-access:code="'agent-manager:environment:manage'"
                size="small"
                type="link"
                @click="openEditor(record)"
              >
                {{ $t('agent-manager.common.edit') }}
              </a-button>
              <a-button
                v-if="!record.isDefault"
                v-access:code="'agent-manager:environment:manage'"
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
      v-model:open="editorOpen"
      :confirm-loading="saving"
      :title="
        editing ? $t('agent-manager.environments.edit') : $t('agent-manager.environments.add')
      "
      @ok="save"
    >
      <a-form ref="formRef" :label-col="{ span: 6 }" :model="formState">
        <a-form-item
          :label="$t('agent-manager.environments.code')"
          name="code"
          :rules="[{ required: true, pattern: /^[a-z0-9][a-z0-9_-]{0,63}$/ }]"
        >
          <a-input v-model:value="formState.code" :disabled="Boolean(editing)" />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.environments.name')"
          name="name"
          :rules="[{ required: true }]"
        >
          <a-input v-model:value="formState.name" :maxlength="128" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.environments.descriptionField')">
          <a-textarea v-model:value="formState.description" :maxlength="2000" :rows="3" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.common.status')">
          <a-switch v-model:checked="formState.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
