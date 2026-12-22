<script setup lang="ts">
import type { BotConfigForm, BotConfigView, BotOwner, BotTestResult } from '#/api/bot';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { checkBotApi, resetBotLookupsApi, testBotApi } from '#/api/bot';
import { getIdentitySourcesApi } from '#/api/system/identity-source';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';

import BotGroupPicker from './bot-group-picker.vue';
import { missingBotField, supportsPrivate, supportsSigning, supportsWebhook } from './form';

defineOptions({ name: 'BotConfigForm' });

/**
 * 机器人配置表单，各模块的配置页面直接嵌入。配置存在哪、谁能改由模块自己决定；
 * owner 是模块在后端登记的名字（service/bot 的 RegisterOwner）。
 */
const props = withDefaults(
  defineProps<{
    /** 只用机器人应用私信，不显示群机器人地址和群。 */
    appOnly?: boolean;
    configId?: string;
    owner: BotOwner;
    /** 显示「私信给收件人」开关，只有按收件人发消息的模块需要。 */
    privateSwitch?: boolean;
    saved?: BotConfigView | null;
  }>(),
  { appOnly: false, configId: '0', privateSwitch: false, saved: undefined },
);
const form = defineModel<BotConfigForm>('value', { required: true });

const { hasAccessByCodes } = useAccess();
const busy = ref<'' | 'check' | 'reset' | 'test'>('');
const results = ref<BotTestResult[]>([]);
const sources = ref<{ label: string; value: string }[]>([]);

const platform = computed(() => form.value.platform);
const savedConfig = computed(() =>
  props.saved?.platform === platform.value ? props.saved : undefined,
);
const target = computed(() => ({
  config: form.value,
  configId: props.configId || '0',
  owner: props.owner,
}));
const secretPlaceholder = computed(() =>
  savedConfig.value?.app.hasSecret ? $t('bot.keepSecret') : $t('bot.enterSecret'),
);
const identityOptions = computed(() => [
  { label: $t('bot.identitySourceNone'), value: '0' },
  ...sources.value,
]);

async function run(action: 'check' | 'reset' | 'test', request: () => Promise<unknown>) {
  busy.value = action;
  results.value = [];
  try {
    return await request();
  } finally {
    busy.value = '';
  }
}
async function check() {
  await run('check', () => checkBotApi(target.value));
  message.success($t('bot.checkPassed'));
}
async function resetLookups() {
  await run('reset', () => resetBotLookupsApi(target.value));
  message.success($t('bot.lookupsReset'));
}
async function test() {
  const missing = missingBotField(form.value, props.saved);
  if (missing) {
    message.warning($t(missing));
    return;
  }
  const data = (await run('test', () => testBotApi(target.value))) as { items: BotTestResult[] };
  results.value = data.items ?? [];
}

// 没有身份源查看权限的管理员不能选关联的身份源，已经关联的保持不变。
const canLinkIdentity = computed(
  () =>
    supportsPrivate(platform.value) &&
    (hasAccessByCodes(['system:identity-source:list']) || form.value.app.identitySourceId !== '0'),
);
onMounted(async () => {
  if (!hasAccessByCodes(['system:identity-source:list'])) return;
  const data = await getIdentitySourcesApi({ page: 1, pageSize: 100 });
  sources.value = (data.items ?? [])
    .filter((item) => item.kind === platform.value)
    .map((item) => ({ label: item.name, value: item.id }));
});
</script>

<template>
  <!-- 不加外层元素：各组要和页面自己的分组并列，分隔线和间距才一致。 -->
  <FormSection
    v-if="!appOnly && supportsWebhook(platform)"
    :columns="1"
    :title="$t('bot.webhookTitle')"
    icon="lucide:webhook"
  >
    <a-form-item>
      <a-checkbox v-model:checked="form.webhook.enabled">{{ $t('bot.enable') }}</a-checkbox>
      <div class="mt-1 text-sm text-muted-foreground">{{ $t('bot.webhookHint') }}</div>
    </a-form-item>
    <template v-if="form.webhook.enabled">
      <a-form-item :label="$t('bot.webhookUrl')" required>
        <a-input-password
          v-model:value="form.webhook.webhookUrl"
          autocomplete="new-password"
          :maxlength="2000"
          :placeholder="savedConfig?.webhook.hasUrl ? $t('bot.keepUrl') : 'https://'"
        />
      </a-form-item>
      <a-form-item v-if="supportsSigning(platform)" :label="$t('bot.signingSecret')">
        <a-input-password
          v-model:value="form.webhook.secret"
          autocomplete="new-password"
          :maxlength="512"
          :placeholder="savedConfig?.webhook.hasSecret ? $t('bot.keepSecret') : $t('bot.optional')"
        />
      </a-form-item>
    </template>
  </FormSection>

  <FormSection :columns="1" :title="$t('bot.appTitle')" icon="lucide:bot">
    <a-form-item>
      <a-checkbox v-if="!appOnly" v-model:checked="form.app.enabled">
        {{ $t('bot.enable') }}
      </a-checkbox>
      <div class="mt-1 text-sm text-muted-foreground">
        {{ $t(`bot.appHint.${platform}`) }}
      </div>
    </a-form-item>
    <template v-if="form.app.enabled || appOnly">
      <a-form-item v-if="platform === 'wecom'" label="Corp ID" required>
        <a-input v-model:value="form.app.corpId" autocomplete="off" :maxlength="128" />
      </a-form-item>
      <a-form-item v-if="platform === 'wecom'" label="Agent ID" required>
        <a-input v-model:value="form.app.agentId" autocomplete="off" :maxlength="20" />
      </a-form-item>
      <a-form-item
        v-if="['dingtalk', 'feishu', 'lark'].includes(platform)"
        :label="platform === 'dingtalk' ? 'App Key' : 'App ID'"
        required
      >
        <a-input v-model:value="form.app.appId" autocomplete="off" :maxlength="128" />
      </a-form-item>
      <a-form-item :label="platform === 'telegram' ? 'Bot Token' : $t('bot.appSecret')" required>
        <a-input-password
          v-model:value="form.app.secret"
          autocomplete="new-password"
          :maxlength="512"
          :placeholder="secretPlaceholder"
        />
      </a-form-item>
      <template v-if="platform === 'dingtalk'">
        <a-form-item label="Robot Code" required>
          <a-input v-model:value="form.app.robotCode" autocomplete="off" :maxlength="128" />
        </a-form-item>
        <a-form-item label="Corp ID" :extra="$t('bot.dingtalkCorpIdHint')">
          <a-input v-model:value="form.app.corpId" autocomplete="off" :maxlength="128" />
        </a-form-item>
      </template>
      <a-form-item
        v-if="canLinkIdentity"
        :label="$t('bot.identitySource')"
        :extra="$t(platform === 'wecom' ? 'bot.identitySourceWecomHint' : 'bot.identitySourceHint')"
      >
        <a-select v-model:value="form.app.identitySourceId" :options="identityOptions" />
      </a-form-item>
      <a-form-item>
        <a-space wrap>
          <a-button :loading="busy === 'check'" @click="check">
            {{ $t('bot.check') }}
          </a-button>
          <a-button
            v-if="supportsPrivate(platform)"
            :loading="busy === 'reset'"
            :title="$t('bot.resetLookupsHint')"
            @click="resetLookups"
          >
            {{ $t('bot.resetLookups') }}
          </a-button>
        </a-space>
      </a-form-item>
      <a-form-item v-if="!appOnly" :label="$t('bot.groups')">
        <BotGroupPicker v-model:groups="form.app.groups" :target="target" />
      </a-form-item>
      <a-form-item v-if="privateSwitch && supportsPrivate(platform)">
        <a-checkbox v-model:checked="form.app.privateMessage">
          {{ $t('bot.privateMessage') }}
        </a-checkbox>
        <div class="mt-1 text-sm text-muted-foreground">{{ $t('bot.privateMessageHint') }}</div>
      </a-form-item>
    </template>
  </FormSection>

  <FormSection v-if="!appOnly" :columns="1" :title="$t('bot.testTitle')" icon="lucide:send">
    <a-alert
      v-if="form.webhook.enabled && form.app.enabled"
      type="warning"
      show-icon
      :message="$t('bot.bothHint')"
    />
    <a-form-item>
      <a-button :loading="busy === 'test'" @click="test">{{ $t('bot.test') }}</a-button>
      <ul v-if="results.length > 0" class="mb-0 mt-3 space-y-1 ps-0" data-test="bot-results">
        <li v-for="item in results" :key="item.name" class="flex flex-wrap items-center gap-2">
          <a-tag :color="item.status === 'sent' ? 'green' : 'red'" class="me-0">
            {{ $t(`bot.testStatus.${item.status}`) }}
          </a-tag>
          <span>{{ item.name }}</span>
          <span class="text-muted-foreground">{{ item.reason }}</span>
        </li>
      </ul>
    </a-form-item>
  </FormSection>
</template>
