<script setup lang="ts">
import type { ChannelConfiguration, NotificationChannel } from '#/api/notification-center';

import { computed, onDeactivated, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import {
  getNotificationChannelsApi,
  saveNotificationChannelApi,
  simulateNotificationApi,
} from '#/api/notification-center';
import { $t } from '#/locales';
defineOptions({ name: 'NotificationChannels' });
const t = (key: string) => $t(`notification-center.${key}`);
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['notification:channel:manage']));
const items = ref<ChannelConfiguration[]>([]);
const keyword = ref('');
const status = ref<number>();
const visible = computed(() =>
  items.value.filter(
    (item) =>
      (!status.value || item.status === status.value) &&
      `${t(item.channel)} ${item.targetName || ''} ${item.from || ''}`
        .toLowerCase()
        .includes(keyword.value.toLowerCase()),
  ),
);
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const form = ref<
  ChannelConfiguration & {
    clearSecret?: boolean;
    password?: string;
    secret?: string;
    token?: string;
  }
>();
const icons: Record<NotificationChannel, string> = {
  inbox: 'lucide:inbox',
  email: 'lucide:mail',
  sms: 'lucide:message-square',
  telegram: 'lucide:send',
  lark: 'lucide:bird',
  wecom: 'lucide:messages-square',
  dingtalk: 'lucide:bell-ring',
  webhook: 'lucide:webhook',
};
const shared = (channel: string) => !['email', 'inbox', 'sms'].includes(channel);
const signed = computed(
  () => form.value && ['dingtalk', 'lark', 'webhook'].includes(form.value.channel),
);
const simulation = ref<{
  channel: NotificationChannel;
  content: string;
  outcome: string;
  title: string;
}>();
const simOpen = ref(false);
const simLoading = ref(false);
const result = ref<Awaited<ReturnType<typeof simulateNotificationApi>>>();
async function load() {
  loading.value = true;
  try {
    items.value = (await getNotificationChannelsApi()).items ?? [];
  } finally {
    loading.value = false;
  }
}
function edit(item: ChannelConfiguration) {
  form.value = { ...item, endpoint: '', password: '', token: '', secret: '', clearSecret: false };
  open.value = true;
}
async function save() {
  if (!form.value) return;
  saving.value = true;
  try {
    await saveNotificationChannelApi(form.value);
    message.success(t('saved'));
    open.value = false;
    form.value = undefined;
    await load();
  } finally {
    saving.value = false;
  }
}
function simulate(channel: NotificationChannel) {
  simulation.value = {
    channel,
    title: t('simulationTitle'),
    content: t('simulationContent'),
    outcome: 'accepted',
  };
  result.value = undefined;
  simOpen.value = true;
}
async function runSimulation() {
  if (!simulation.value) return;
  simLoading.value = true;
  result.value = undefined;
  try {
    result.value = await simulateNotificationApi(simulation.value);
  } finally {
    simLoading.value = false;
  }
}
onDeactivated(() => {
  open.value = false;
  form.value = undefined;
  simOpen.value = false;
  simulation.value = undefined;
});
onMounted(load);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
      <div>
        <h1 class="text-base font-semibold">{{ t('channelsTitle') }}</h1>
        <p class="mb-0 mt-1 text-sm text-muted-foreground">{{ t('channelsHint') }}</p>
      </div>
      <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button>
    </header>
    <div class="p-5">
      <div class="mb-5 flex flex-wrap items-center gap-3">
        <a-input
          v-model:value="keyword"
          allow-clear
          :placeholder="t('searchChannels')"
          class="!w-64"
        />
        <a-select
          v-model:value="status"
          allow-clear
          :placeholder="t('status')"
          class="!w-36"
          :options="[
            { label: t('enabled'), value: 1 },
            { label: t('disabled'), value: 2 },
          ]"
        />
        <span class="text-sm text-muted-foreground">{{
          $t('notification-center.channelCount', {
            total: items.length,
            enabled: items.filter((item) => item.status === 1).length,
          })
        }}</span>
      </div>
      <a-spin :spinning="loading">
        <div class="grid gap-4 lg:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          <article
            v-for="item in visible"
            :key="item.channel"
            class="flex flex-col rounded-lg border p-5"
          >
            <div class="flex items-center gap-3">
              <span
                class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary"
                ><IconifyIcon :icon="icons[item.channel]" class="size-5" /></span>
              <div class="min-w-0 flex-1">
                <h2 class="mb-1 text-base font-semibold">{{ t(item.channel) }}</h2>
                <span class="text-xs text-muted-foreground">{{
                  t(
                    item.channel === 'inbox'
                      ? 'builtIn'
                      : shared(item.channel)
                        ? 'sharedDestination'
                        : 'personalDestination',
                  )
                }}</span>
              </div>
              <a-tag :color="item.status === 1 ? 'green' : 'default'" class="!mr-0">
                {{ t(item.status === 1 ? 'enabled' : 'disabled') }}
              </a-tag>
            </div>
            <p class="mb-3 mt-4 min-h-10 text-sm text-muted-foreground">
              {{ t(`${item.channel}Description`) }}
            </p>
            <p class="mb-4 truncate text-sm" :title="item.targetName || item.from">
              {{
                item.channel === 'inbox'
                  ? t('inboxReady')
                  : item.targetName ||
                    item.from ||
                    (item.hasEndpoint ? t('configured') : t('notConfigured'))
              }}
            </p>
            <a-space v-if="canManage" class="mt-auto">
              <a-button v-if="item.channel !== 'inbox'" @click="edit(item)">
                {{ t('configure') }}
              </a-button>
              <a-button @click="simulate(item.channel)">{{ t('simulate') }}</a-button>
            </a-space>
          </article>
        </div>
        <a-empty v-if="!loading && !visible.length" />
      </a-spin>
    </div>
    <a-modal
      v-model:open="open"
      :title="form ? t(form.channel) : t('configure')"
      :confirm-loading="saving"
      :width="620"
      @ok="save"
      @after-close="form = undefined"
    >
      <a-form v-if="form" layout="vertical" :model="form" class="mt-5">
        <a-form-item :label="t('status')">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="2">{{ t('disabled') }}</a-radio><a-radio :value="1">{{ t('enabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <template v-if="form.channel === 'email'">
          <div class="grid grid-cols-2 gap-x-4">
            <a-form-item :label="t('smtpHost')" required>
              <a-input v-model:value="form.host" autocomplete="off" />
            </a-form-item>
            <a-form-item :label="t('smtpPort')" required>
              <a-input-number v-model:value="form.port" :min="1" :max="65535" class="w-full" />
            </a-form-item>
          </div>
          <a-form-item :label="t('transport')">
            <a-select
              v-model:value="form.tlsMode"
              :options="[
                { label: 'STARTTLS', value: 'starttls' },
                { label: 'TLS', value: 'tls' },
              ]"
            />
          </a-form-item>
          <a-form-item :label="t('sender')" required>
            <a-input v-model:value="form.from" autocomplete="off" />
          </a-form-item>
          <a-form-item :label="t('username')">
            <a-input v-model:value="form.username" autocomplete="off" />
          </a-form-item>
          <a-form-item :label="t('password')">
            <a-input-password
              v-model:value="form.password"
              autocomplete="new-password"
              :placeholder="form.hasSecret ? t('keepSecret') : t('enterSecret')"
            />
          </a-form-item>
        </template>
        <template v-else>
          <a-form-item v-if="shared(form.channel)" :label="t('targetName')" required>
            <a-input
              v-model:value="form.targetName"
              :maxlength="100"
              :placeholder="t('targetNamePlaceholder')"
            />
          </a-form-item>
          <a-form-item v-if="form.channel === 'telegram'" label="Chat ID" required>
            <a-input v-model:value="form.chatId" placeholder="-100… / @channel" />
          </a-form-item>
          <a-form-item
            v-else
            :label="form.channel === 'sms' ? t('smsEndpoint') : t('webhookEndpoint')"
            required
          >
            <a-input-password
              v-model:value="form.endpoint"
              autocomplete="new-password"
              :placeholder="form.hasEndpoint ? t('keepEndpoint') : 'https://'"
            />
          </a-form-item>
          <a-form-item
            v-if="['sms', 'telegram', 'webhook'].includes(form.channel)"
            :label="form.channel === 'telegram' ? 'Bot Token' : t('gatewayToken')"
            :required="form.channel !== 'webhook'"
          >
            <a-input-password
              v-model:value="form.token"
              autocomplete="new-password"
              :placeholder="form.hasSecret ? t('keepSecret') : t('enterSecret')"
            />
          </a-form-item>
          <a-form-item v-if="signed" :label="t('signingSecret')">
            <a-input-password
              v-model:value="form.secret"
              :disabled="form.clearSecret"
              autocomplete="new-password"
              :placeholder="form.hasSigningSecret ? t('keepSecret') : t('optionalSecret')"
            /><a-checkbox
              v-if="form.hasSigningSecret"
              v-model:checked="form.clearSecret"
              class="mt-2"
            >
              {{ t('clearSigningSecret') }}
            </a-checkbox>
          </a-form-item>
          <a-alert type="info" :message="t(`${form.channel}ConfigHint`)" show-icon />
        </template>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="simOpen"
      :title="`${t('simulate')} · ${simulation ? t(simulation.channel) : ''}`"
      :width="720"
      :confirm-loading="simLoading"
      :ok-text="t('runSimulation')"
      @ok="runSimulation"
      @after-close="
        simulation = undefined;
        result = undefined;
      "
    >
      <a-alert class="my-4" type="info" show-icon :message="t('simulationHint')" />
      <a-form v-if="simulation" layout="vertical">
        <a-form-item :label="t('subject')">
          <a-input v-model:value="simulation.title" :maxlength="128" />
        </a-form-item>
        <a-form-item :label="t('content')">
          <a-textarea v-model:value="simulation.content" :rows="3" :maxlength="20000" />
        </a-form-item>
        <a-form-item :label="t('simulateOutcome')">
          <a-select
            v-model:value="simulation.outcome"
            :options="
              ['accepted', 'rejected', 'timeout'].map((value) => ({ value, label: t(value) }))
            "
          />
        </a-form-item>
      </a-form>
      <div v-if="result" class="rounded border p-4">
        <a-tag
          :color="
            result.status === 'sent' ? 'green' : result.status === 'failed' ? 'red' : 'orange'
          "
        >
          {{ t('simulationResult') }} · {{ t(result.status) }}
        </a-tag>
        <pre class="mb-0 mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-all text-xs">{{
          result.request
        }}</pre>
      </div>
    </a-modal>
  </section>
</template>
