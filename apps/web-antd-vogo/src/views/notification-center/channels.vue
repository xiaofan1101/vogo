<script setup lang="ts">
import type { ChannelConfiguration } from '#/api/notification-center';

import { computed, onDeactivated, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { getNotificationChannelsApi, saveNotificationChannelApi } from '#/api/notification-center';
import { $t } from '#/locales';
defineOptions({ name: 'NotificationChannels' });
const t = (key: string) => $t(`notification-center.${key}`);
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['notification:channel:manage']));
const items = ref<ChannelConfiguration[]>([]);
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const form = ref<ChannelConfiguration & { password?: string; token?: string }>();
async function load() {
  loading.value = true;
  try {
    items.value = (await getNotificationChannelsApi()).items;
  } finally {
    loading.value = false;
  }
}
function edit(item: ChannelConfiguration) {
  form.value = { ...item, password: '', token: '' };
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
function close() {
  form.value = undefined;
}
onDeactivated(() => {
  open.value = false;
  close();
});
onMounted(load);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="flex items-center justify-between border-b px-5 py-4">
      <h1 class="text-base font-semibold">{{ t('channelsTitle') }}</h1>
      <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button>
    </header>
    <div class="p-5">
      <p class="mb-5 text-sm text-muted-foreground">{{ t('channelsHint') }}</p>
      <div class="grid gap-4 md:grid-cols-2">
        <article v-for="item in items" :key="item.channel" class="rounded-lg border p-5">
          <div class="flex items-center justify-between">
            <h2 class="text-base font-semibold">{{ t(item.channel) }}</h2>
            <a-tag :color="item.status === 1 ? 'green' : 'default'">
              {{ t(item.status === 1 ? 'enabled' : 'disabled') }}
            </a-tag>
          </div>
          <p class="my-4 break-all text-sm text-muted-foreground">
            {{
              item.channel === 'email'
                ? item.from || t('notConfigured')
                : item.endpoint || t('notConfigured')
            }}
          </p>
          <a-button v-if="canManage" @click="edit(item)">{{ t('configure') }}</a-button>
        </article>
      </div>
    </div>
    <a-modal
      v-model:open="open"
      :title="form ? t(form.channel) : t('configure')"
      :confirm-loading="saving"
      :width="580"
      @ok="save"
      @after-close="close"
    >
      <a-form v-if="form" layout="vertical" :model="form">
        <a-form-item :label="t('status')">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="2">{{ t('disabled') }}</a-radio><a-radio :value="1">{{ t('enabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <template v-if="form.channel === 'email'">
          <div class="grid grid-cols-2 gap-x-4">
            <a-form-item :label="t('smtpHost')" required>
              <a-input v-model:value="form.host" autocomplete="off" />
</a-form-item><a-form-item :label="t('smtpPort')" required>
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
          <a-form-item :label="t('smsEndpoint')" required>
            <a-input v-model:value="form.endpoint" placeholder="https://" autocomplete="off" />
          </a-form-item>
          <a-form-item :label="t('gatewayToken')" required>
            <a-input-password
              v-model:value="form.token"
              autocomplete="new-password"
              :placeholder="form.hasSecret ? t('keepSecret') : t('enterSecret')"
            />
          </a-form-item>
          <a-alert type="info" :message="t('smsGatewayHint')" show-icon />
        </template>
      </a-form>
    </a-modal>
  </section>
</template>
