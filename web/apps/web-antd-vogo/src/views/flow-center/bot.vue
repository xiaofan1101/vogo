<script setup lang="ts">
import type { BotConfigView, BotConfigForm as BotForm, BotPlatform } from '#/api/bot';

import { onMounted, ref } from 'vue';

import { message } from 'ant-design-vue';

import { botPlatforms, getFlowBotApi, updateFlowBotApi } from '#/api/bot';
import BotConfigForm from '#/components/bot-config/bot-config-form.vue';
import { botFormFrom, missingBotField, supportsPrivate } from '#/components/bot-config/form';
import BusinessDataView from '#/components/business-data-view.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';

defineOptions({ name: 'FlowBot' });

const loading = ref(false);
const saving = ref(false);
const enabled = ref(false);
const configId = ref('0');
// 私信里「查看流程」链接用的后台地址；还没加载时不提示。
const adminOrigin = ref<string>();
const saved = ref<BotConfigView | null>(null);
const form = ref<BotForm>(appForm('feishu'));
const platforms = botPlatforms.filter((item) => supportsPrivate(item));

// 流程只私信，不发群，所以机器人应用总是启用，开关只有页面顶部的一个。
function appForm(platform: BotPlatform, view?: BotConfigView | null): BotForm {
  const value = botFormFrom(platform, view);
  value.app.enabled = true;
  value.webhook.enabled = false;
  return value;
}
async function load() {
  loading.value = true;
  try {
    const data = await getFlowBotApi();
    configId.value = data.id;
    adminOrigin.value = data.adminOrigin;
    saved.value = data.config;
    enabled.value = data.status === 1;
    form.value = appForm(data.config?.platform ?? 'feishu', data.config);
  } finally {
    loading.value = false;
  }
}
async function save() {
  const missing = missingBotField(form.value, saved.value);
  if (missing) {
    message.warning($t(missing));
    return;
  }
  saving.value = true;
  try {
    await updateFlowBotApi({ config: form.value, status: enabled.value ? 1 : 2 });
    message.success($t('bot.saved'));
    await load();
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>

<template>
  <BusinessDataView :title="$t('bot.flowTitle')" :description="$t('bot.flowHint')">
    <a-spin :spinning="loading">
      <a-form class="max-w-3xl" layout="vertical" :model="form">
        <FormSection :title="$t('formLayout.basic')" icon="lucide:settings">
          <a-form-item :label="$t('bot.flowEnabled')">
            <a-switch v-model:checked="enabled" />
          </a-form-item>
          <a-alert
            v-if="adminOrigin !== undefined"
            class="field-wide mb-5"
            show-icon
            :type="adminOrigin ? 'info' : 'warning'"
            :message="
              adminOrigin
                ? $t('bot.flowLinkHint', { origin: adminOrigin })
                : $t('bot.flowLinkMissing')
            "
          />
          <a-form-item :label="$t('bot.platform')" required>
            <a-select
              :value="form.platform"
              :options="platforms.map((value) => ({ label: $t(`bot.platforms.${value}`), value }))"
              @change="(value: unknown) => (form = appForm(value as BotPlatform, saved))"
            />
          </a-form-item>
        </FormSection>
        <BotConfigForm
          :key="form.platform"
          v-model:value="form"
          app-only
          :config-id="saved?.platform === form.platform ? configId : '0'"
          owner="flow"
          :saved="saved"
        />
        <a-button class="mt-4" type="primary" :loading="saving" @click="save">
          {{ $t('bot.save') }}
        </a-button>
      </a-form>
    </a-spin>
  </BusinessDataView>
</template>
