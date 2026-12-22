<script setup lang="ts">
import type { BotConfigForm as BotForm } from '#/api/bot';
import type {
  ChannelConfiguration,
  NotificationChannel,
  SmsProvider,
} from '#/api/notification-center';

import { computed, onDeactivated, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import { botPlatforms, updateNotificationBotChannelApi } from '#/api/bot';
import {
  getNotificationChannelsApi,
  simulateNotificationApi,
  smsProviders,
  testNotificationEmailApi,
  updateNotificationChannelApi,
} from '#/api/notification-center';
import BotConfigForm from '#/components/bot-config/bot-config-form.vue';
import { botFormFrom, missingBotField } from '#/components/bot-config/form';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useListQuery } from '#/composables/use-list-query';
import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

defineOptions({ name: 'NotificationChannels' });
const t = (key: string) => $t(`notification-center.${key}`);
const statusOptions = useDictOptions(() => 'sys_common_status');
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['notification:channel:manage']));
const items = ref<ChannelConfiguration[]>([]);
const keyword = ref('');
const status = ref<number>();
const visible = computed(() =>
  items.value.filter(
    (item) =>
      (!applied.value.status || item.status === applied.value.status) &&
      `${t(item.channel)} ${item.targetName || ''} ${item.from || ''}`
        .toLowerCase()
        .includes(applied.value.keyword.toLowerCase()),
  ),
);
const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const form = ref<
  ChannelConfiguration & {
    accessKeySecret?: string;
    clearSecret?: boolean;
    clearToken?: boolean;
    password?: string;
    secret?: string;
    token?: string;
  }
>();
// 打开配置框时已保存的渠道配置：切换回已保存的短信服务商时恢复其非密钥字段，切到其他服务商需重新填写全部凭据。
const saved = ref<ChannelConfiguration>();
const smsProviderLabels: Record<SmsProvider, string> = {
  http: 'smsProviderHttp',
  aliyun: 'smsProviderAliyun',
  tencent: 'smsProviderTencent',
};
const smsProviderOptions = computed(() =>
  smsProviders.map((value) => ({ value, label: t(smsProviderLabels[value]) })),
);
const smsHintKeys: Record<SmsProvider, string> = {
  http: 'smsHttpConfigHint',
  aliyun: 'smsAliyunConfigHint',
  tencent: 'smsTencentConfigHint',
};
// 已保存的地址和密钥只对同一服务商有效：切换服务商后提示重新输入。
const sameSmsProvider = computed(
  () => !!form.value && !!saved.value && form.value.provider === saved.value.provider,
);
// 企业聊天软件渠道：群机器人地址和机器人应用两种配置，启用了哪种就发哪种，都启用就都发。
const botForm = ref<BotForm>();
function isBot(channel: string): channel is BotForm['platform'] {
  return (botPlatforms as readonly string[]).includes(channel);
}
function channelSummary(item: ChannelConfiguration) {
  if (item.bot) {
    const ways = [
      item.bot.webhook.enabled ? $t('bot.webhookTitle') : '',
      item.bot.app.enabled ? $t('bot.appTitle') : '',
    ].filter(Boolean);
    return ways.length > 0 ? joinList(ways) : t('notConfigured');
  }
  if (item.channel === 'inbox') return t('inboxReady');
  if (item.channel === 'sms' && item.provider) return t(smsProviderLabels[item.provider]);
  return item.targetName || item.from || (item.hasEndpoint ? t('configured') : t('notConfigured'));
}
const icons: Record<NotificationChannel, string> = {
  inbox: 'lucide:inbox',
  email: 'lucide:mail',
  sms: 'lucide:message-square',
  telegram: 'lucide:send',
  feishu: 'lucide:bird',
  lark: 'lucide:bird',
  wecom: 'lucide:messages-square',
  dingtalk: 'lucide:bell-ring',
  webhook: 'lucide:webhook',
};
const shared = (channel: string) => !['email', 'inbox', 'sms'].includes(channel);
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
    const data = await getNotificationChannelsApi();
    items.value = data.items ?? [];
  } finally {
    loading.value = false;
  }
}
const { applied, refresh, search } = useListQuery({
  filters: () => ({ keyword: keyword.value, status: status.value }),
  load,
});
function reset() {
  keyword.value = '';
  status.value = undefined;
  search();
}
function edit(item: ChannelConfiguration) {
  saved.value = item;
  botForm.value = isBot(item.channel) ? botFormFrom(item.channel, item.bot) : undefined;
  form.value = {
    ...item,
    provider: item.channel === 'sms' ? item.provider || 'http' : '',
    endpoint: '',
    password: '',
    token: '',
    secret: '',
    accessKeySecret: '',
    clearSecret: false,
    clearToken: false,
  };
  emailTest.value = undefined;
  open.value = true;
}
function changeSmsProvider(provider: SmsProvider) {
  if (!form.value) return;
  const same = saved.value?.provider === provider;
  form.value = {
    ...form.value,
    provider,
    endpoint: '',
    token: '',
    accessKeySecret: '',
    accessKeyId: same ? (saved.value?.accessKeyId ?? '') : '',
    apiHost: same ? (saved.value?.apiHost ?? '') : '',
    sdkAppId: same ? (saved.value?.sdkAppId ?? '') : '',
    region: same ? (saved.value?.region ?? '') : '',
  };
}
async function save() {
  if (!form.value) return;
  if (botForm.value) {
    const missing = missingBotField(botForm.value, saved.value?.bot);
    if (missing) {
      message.warning($t(missing));
      return;
    }
  }
  saving.value = true;
  try {
    await (botForm.value
      ? updateNotificationBotChannelApi({ config: botForm.value, status: form.value.status })
      : updateNotificationChannelApi(form.value));
    message.success(t('saved'));
    open.value = false;
    form.value = undefined;
    saved.value = undefined;
    await load();
  } finally {
    saving.value = false;
  }
}
const emailTesting = ref(false);
const emailTest = ref<Awaited<ReturnType<typeof testNotificationEmailApi>>>();
async function testEmail() {
  if (!form.value) return;
  const { from, host, password, port, tlsMode, username } = form.value;
  emailTesting.value = true;
  emailTest.value = undefined;
  try {
    emailTest.value = await testNotificationEmailApi({
      from,
      host,
      password,
      port,
      tlsMode,
      username,
    });
  } finally {
    emailTesting.value = false;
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
  botForm.value = undefined;
  simOpen.value = false;
  simulation.value = undefined;
});
onMounted(load);
</script>
<template>
  <BusinessDataView :title="t('channelsTitle')" :description="t('channelsHint')">
    <!-- 渠道列表一次取全，筛选在前端随输入即时生效；「搜索」重新取一次渠道配置。 -->
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input v-model:value="keyword" allow-clear :placeholder="t('searchChannels')" />
        </a-form-item>
        <a-form-item :label="t('status')">
          <DictSelect
            v-model:value="status"
            allow-clear
            :placeholder="t('status')"
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <span class="text-sm text-muted-foreground">
        {{
          $t('notification-center.channelCount', {
            total: items.length,
            enabled: items.filter((item) => item.status === 1).length,
          })
        }}
      </span>
    </template>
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
            >
              <IconifyIcon :icon="icons[item.channel]" class="size-5" />
            </span>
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
            <DictTag type="sys_common_status" :value="item.status" class="!me-0" />
          </div>
          <p class="mb-3 mt-4 min-h-10 text-sm text-muted-foreground">
            {{ t(`${item.channel}Description`) }}
          </p>
          <p class="mb-4 truncate text-sm" :title="item.targetName || item.from">
            {{ channelSummary(item) }}
          </p>
          <a-space v-if="canManage" class="mt-auto">
            <a-button v-if="item.channel !== 'inbox'" @click="edit(item)">
              {{ t('configure') }}
            </a-button>
            <a-button v-if="!isBot(item.channel)" @click="simulate(item.channel)">
              {{ t('simulate') }}
            </a-button>
          </a-space>
        </article>
      </div>
      <a-empty v-if="!loading && !visible.length" />
    </a-spin>
    <FormDrawer
      v-model:open="open"
      :title="form ? t(form.channel) : t('configure')"
      :confirm-loading="saving"
      @ok="save"
      @after-close="
        form = undefined;
        saved = undefined;
        botForm = undefined;
      "
      icon="lucide:radio-tower"
    >
      <a-form v-if="form" layout="vertical" :model="form">
        <FormSection :title="$t('formLayout.basic')" icon="lucide:settings">
          <a-form-item :label="t('status')">
            <a-radio-group v-model:value="form.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
        </FormSection>
        <BotConfigForm
          v-if="botForm"
          v-model:value="botForm"
          :config-id="saved?.id"
          owner="notification"
          private-switch
          :saved="saved?.bot"
        />
        <FormSection v-else :title="$t('formLayout.connection')" icon="lucide:cable">
          <template v-if="form.channel === 'email'">
            <a-form-item :label="t('smtpHost')" required>
              <a-input v-model:value="form.host" autocomplete="off" />
            </a-form-item>
            <a-form-item :label="t('smtpPort')" required>
              <a-input-number v-model:value="form.port" :min="1" :max="65535" class="w-full" />
            </a-form-item>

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
          <template v-else-if="form.channel === 'sms'">
            <a-form-item :label="t('smsProvider')" required>
              <a-select
                :value="form.provider || undefined"
                :options="smsProviderOptions"
                @change="(value: unknown) => changeSmsProvider(value as SmsProvider)"
              />
            </a-form-item>
            <template v-if="form.provider === 'http'">
              <a-form-item :label="t('smsEndpoint')" required>
                <a-input-password
                  v-model:value="form.endpoint"
                  autocomplete="new-password"
                  :placeholder="
                    sameSmsProvider && form.hasEndpoint ? t('keepEndpoint') : 'https://'
                  "
                />
              </a-form-item>
              <a-form-item :label="t('gatewayToken')" required>
                <a-input-password
                  v-model:value="form.token"
                  autocomplete="new-password"
                  :placeholder="
                    sameSmsProvider && form.hasSecret ? t('keepSecret') : t('enterSecret')
                  "
                />
              </a-form-item>
            </template>
            <template v-else>
              <a-form-item
                :label="t(form.provider === 'aliyun' ? 'aliyunAccessKeyId' : 'tencentSecretId')"
                required
              >
                <a-input v-model:value="form.accessKeyId" autocomplete="off" :maxlength="128" />
              </a-form-item>
              <a-form-item
                :label="
                  t(form.provider === 'aliyun' ? 'aliyunAccessKeySecret' : 'tencentSecretKey')
                "
                required
              >
                <a-input-password
                  v-model:value="form.accessKeySecret"
                  autocomplete="new-password"
                  :maxlength="256"
                  :placeholder="
                    sameSmsProvider && form.hasSecret ? t('keepSecret') : t('enterSecret')
                  "
                />
              </a-form-item>
              <a-form-item v-if="form.provider === 'aliyun'" :label="t('aliyunApiHost')">
                <a-input
                  v-model:value="form.apiHost"
                  autocomplete="off"
                  :maxlength="255"
                  placeholder="dysmsapi.aliyuncs.com"
                />
              </a-form-item>
              <template v-else>
                <a-form-item :label="t('tencentSdkAppId')" required>
                  <a-input v-model:value="form.sdkAppId" autocomplete="off" :maxlength="32" />
                </a-form-item>
                <a-form-item :label="t('tencentRegion')">
                  <a-input
                    v-model:value="form.region"
                    autocomplete="off"
                    :maxlength="32"
                    placeholder="ap-guangzhou"
                  />
                </a-form-item>
              </template>
            </template>
            <a-alert
              v-if="form.provider"
              type="info"
              :message="t(smsHintKeys[form.provider])"
              show-icon
            />
          </template>
          <template v-else>
            <a-form-item :label="t('targetName')" required>
              <a-input
                v-model:value="form.targetName"
                :maxlength="100"
                :placeholder="t('targetNamePlaceholder')"
              />
            </a-form-item>
            <a-form-item :label="t('webhookEndpoint')" required>
              <a-input-password
                v-model:value="form.endpoint"
                autocomplete="new-password"
                :placeholder="form.hasEndpoint ? t('keepEndpoint') : 'https://'"
              />
            </a-form-item>
            <a-form-item :label="t('gatewayToken')">
              <a-input-password
                v-model:value="form.token"
                :disabled="form.clearToken"
                autocomplete="new-password"
                :placeholder="form.hasSecret ? t('keepSecret') : t('optionalSecret')"
              /><a-checkbox v-if="form.hasSecret" v-model:checked="form.clearToken" class="mt-2">
                {{ t('clearGatewayToken') }}
              </a-checkbox>
            </a-form-item>
            <a-form-item :label="t('signingSecret')">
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
            <a-alert type="info" :message="t('webhookConfigHint')" show-icon />
          </template>
        </FormSection>
        <FormSection
          v-if="form.channel === 'email'"
          :columns="1"
          :title="t('testEmailTitle')"
          icon="lucide:send"
        >
          <a-form-item>
            <a-button :loading="emailTesting" @click="testEmail">{{ t('testEmail') }}</a-button>
            <div class="mt-2 text-sm text-muted-foreground">{{ t('testEmailHint') }}</div>
            <div
              v-if="emailTest"
              class="mt-3 flex flex-wrap items-center gap-2"
              data-test="email-result"
            >
              <a-tag :color="emailTest.status === 'sent' ? 'green' : 'red'" class="me-0">
                {{ t(emailTest.status) }}
              </a-tag>
              <span dir="ltr">{{ emailTest.receiver }}</span>
              <span class="text-muted-foreground">{{ emailTest.reason }}</span>
            </div>
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
    <a-modal
      centered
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
        <pre
          class="mb-0 mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-all text-xs"
          dir="ltr"
          >{{ result.request }}</pre>
      </div>
    </a-modal>
  </BusinessDataView>
</template>
