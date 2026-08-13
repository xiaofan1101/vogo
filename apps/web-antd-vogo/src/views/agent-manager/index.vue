<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { type AgentManagerApi, getAgentConnectionsApi } from '#/api/agent-manager';
import { $t } from '#/locales';

defineOptions({ name: 'AgentManager' });

const requiredChannels: AgentManagerApi.ChannelType[] = ['control', 'task', 'report', 'log'];
const loading = ref(false);
const errorMessage = ref('');
const items = ref<AgentManagerApi.AgentConnection[]>([]);

const columns = computed(() => [
  { dataIndex: 'agent', title: $t('agent-manager.agentId'), width: 240 },
  { dataIndex: 'protocolVersion', title: $t('agent-manager.protocolVersion'), width: 120 },
  { dataIndex: 'serverNode', title: $t('agent-manager.serverNode'), width: 180 },
  { dataIndex: 'channels', title: $t('agent-manager.channel') },
  { dataIndex: 'certificateFingerprint', title: $t('agent-manager.certificate'), width: 260 },
]);

function channelOf(item: AgentManagerApi.AgentConnection, channel: AgentManagerApi.ChannelType) {
  return item.channels.find((connection) => connection.channel === channel);
}

function channelLabel(channel: AgentManagerApi.ChannelType) {
  const suffix = channel[0]!.toUpperCase() + channel.slice(1);
  return $t(`agent-manager.channel${suffix}`);
}

function connectionRowKey(item: AgentManagerApi.AgentConnection) {
  return `${item.agentType}:${item.agentId}`;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    items.value = (await getAgentConnectionsApi()).items;
  } catch {
    errorMessage.value = $t('agent-manager.loadFailed');
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'agent-manager:connection:list'" class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('agent-manager.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ $t('agent-manager.description') }}</p>
      </div>
      <a-button :loading="loading" @click="loadData">{{ $t('agent-manager.refresh') }}</a-button>
    </div>

    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-card>
      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :row-key="connectionRowKey"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'agent'">
            <div class="font-medium">{{ record.agentId }}</div>
            <div class="text-xs text-muted-foreground">
              {{ record.agentType
              }}<template v-if="record.executorGroup"> · {{ record.executorGroup }}</template>
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'channels'">
            <div class="grid gap-2 md:grid-cols-2 xl:grid-cols-4">
              <div v-for="channel in requiredChannels" :key="channel" class="rounded border p-2">
                <div class="flex items-center justify-between gap-2">
                  <span>{{ channelLabel(channel) }}</span>
                  <a-tag :color="channelOf(record, channel)?.connected ? 'green' : 'default'">
                    {{
                      channelOf(record, channel)?.connected
                        ? $t('agent-manager.connected')
                        : $t('agent-manager.disconnected')
                    }}
                  </a-tag>
                </div>
                <div class="mt-1 text-xs text-muted-foreground">
                  {{ channelOf(record, channel)?.lastSeenAt || '-' }}
                </div>
                <div class="truncate text-xs text-muted-foreground">
                  {{ channelOf(record, channel)?.remoteAddress || '-' }}
                </div>
              </div>
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'certificateFingerprint'">
            <span class="font-mono text-xs">{{ record.certificateFingerprint || '-' }}</span>
          </template>
        </template>
        <template #emptyText>
          <a-empty :description="$t('agent-manager.empty')" />
        </template>
      </a-table>
    </a-card>
  </div>
</template>
