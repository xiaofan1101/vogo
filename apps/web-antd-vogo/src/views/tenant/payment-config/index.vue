<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import {
  type CommerceApi,
  getCommercePaymentConfigApi,
  saveCommercePaymentConfigApi,
} from '#/api/platform/commerce';
import { $t } from '#/locales';

defineOptions({ name: 'TenantPaymentConfig' });

type PaymentConfigForm = CommerceApi.PaymentConfigSaveParams;

const loading = ref(false);
const saving = ref(false);
const activeCode = ref('alipay');
const configs = ref<CommerceApi.PaymentConfig[]>([]);
const forms = reactive<Record<string, PaymentConfigForm>>({});

const providerTabs = computed(() =>
  configs.value.filter((item) =>
    ['alipay', 'generic_hmac', 'offline', 'wechat_pay'].includes(item.code),
  ),
);

const currentConfig = computed(() => configs.value.find((item) => item.code === activeCode.value));
const currentForm = computed(() => forms[activeCode.value]);

function emptyForm(code: string): PaymentConfigForm {
  return {
    code,
    enabled: false,
    manualConfirm: false,
  };
}

function assignForm(item: CommerceApi.PaymentConfig) {
  forms[item.code] = {
    appId: item.appId,
    baseUrl: item.baseUrl,
    code: item.code,
    enabled: item.enabled,
    gatewayUrl: item.gatewayUrl,
    manualConfirm: item.manualConfirm,
    mchId: item.mchId,
    merchantSerialNo: item.merchantSerialNo,
    name: item.name,
    notifyUrl: item.notifyUrl,
  };
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getCommercePaymentConfigApi();
    configs.value = data.items;
    for (const item of data.items) {
      assignForm(item);
    }
    if (!forms[activeCode.value] && data.items[0]) {
      activeCode.value = data.items[0].code;
    }
  } finally {
    loading.value = false;
  }
}

async function handleSave() {
  const form = currentForm.value || emptyForm(activeCode.value);
  saving.value = true;
  try {
    await saveCommercePaymentConfigApi(form);
    message.success($t('tenant.paymentConfig.saveSuccess'));
    await loadData();
  } finally {
    saving.value = false;
  }
}

function secretStatus(configured?: boolean) {
  return configured
    ? $t('tenant.paymentConfig.configured')
    : $t('tenant.paymentConfig.unconfigured');
}

function secretColor(configured?: boolean) {
  return configured ? 'green' : 'default';
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div class="text-lg font-medium">{{ $t('tenant.paymentConfig.title') }}</div>
      <a-button
        v-access:code="'tenant:commerce:config'"
        :loading="saving"
        type="primary"
        @click="handleSave"
      >
        {{ $t('tenant.paymentConfig.save') }}
      </a-button>
    </div>

    <a-spin :spinning="loading">
      <a-tabs v-model:active-key="activeCode">
        <a-tab-pane v-for="provider in providerTabs" :key="provider.code" :tab="provider.name" />
      </a-tabs>

      <a-form
        v-if="currentForm"
        :label-col="{ span: 5 }"
        :model="currentForm"
        :wrapper-col="{ span: 14 }"
        class="mt-4 max-w-5xl"
      >
        <a-form-item :label="$t('tenant.paymentConfig.channelName')">
          <a-input
            v-model:value="currentForm.name"
            :placeholder="$t('tenant.paymentConfig.channelNamePlaceholder')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.paymentConfig.enableChannel')">
          <a-switch v-model:checked="currentForm.enabled" />
        </a-form-item>
        <a-form-item :label="$t('tenant.paymentConfig.manualConfirm')">
          <a-switch v-model:checked="currentForm.manualConfirm" />
        </a-form-item>

        <template v-if="activeCode === 'alipay'">
          <a-form-item label="App ID">
            <a-input
              v-model:value="currentForm.appId"
              :placeholder="$t('tenant.paymentConfig.alipayAppIdPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.gatewayUrl')">
            <a-input
              v-model:value="currentForm.gatewayUrl"
              placeholder="https://openapi.alipay.com/gateway.do"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.notifyUrl')">
            <a-input
              v-model:value="currentForm.notifyUrl"
              :placeholder="$t('tenant.paymentConfig.alipayNotifyPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.appPrivateKey')">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.privateKeyConfigured)">
                {{ secretStatus(currentConfig?.privateKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.privateKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                :placeholder="$t('tenant.paymentConfig.keepAppPrivateKey')"
              />
            </div>
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.alipayPublicKey')">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.alipayPublicKeyConfigured)">
                {{ secretStatus(currentConfig?.alipayPublicKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.alipayPublicKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                :placeholder="$t('tenant.paymentConfig.keepAlipayPublicKey')"
              />
            </div>
          </a-form-item>
          <a-form-item label="App Auth Token">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.appAuthTokenConfigured)">
                {{ secretStatus(currentConfig?.appAuthTokenConfigured) }}
              </a-tag>
              <a-input
                v-model:value="currentForm.appAuthToken"
                :placeholder="$t('tenant.paymentConfig.keepAuthToken')"
              />
            </div>
          </a-form-item>
        </template>

        <template v-if="activeCode === 'wechat_pay'">
          <a-form-item :label="$t('tenant.paymentConfig.merchantId')">
            <a-input
              v-model:value="currentForm.mchId"
              :placeholder="$t('tenant.paymentConfig.merchantIdPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.merchantSerial')">
            <a-input
              v-model:value="currentForm.merchantSerialNo"
              :placeholder="$t('tenant.paymentConfig.merchantSerialPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.serviceUrl')">
            <a-input
              v-model:value="currentForm.baseUrl"
              placeholder="https://api.mch.weixin.qq.com"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.notifyUrl')">
            <a-input
              v-model:value="currentForm.notifyUrl"
              :placeholder="$t('tenant.paymentConfig.wechatNotifyPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.merchantPrivateKey')">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.merchantPrivateKeyConfigured)">
                {{ secretStatus(currentConfig?.merchantPrivateKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.merchantPrivateKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                :placeholder="$t('tenant.paymentConfig.keepMerchantPrivateKey')"
              />
            </div>
          </a-form-item>
          <a-form-item label="APIv3 Key">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.apiV3KeyConfigured)">
                {{ secretStatus(currentConfig?.apiV3KeyConfigured) }}
              </a-tag>
              <a-input
                v-model:value="currentForm.apiV3Key"
                :placeholder="$t('tenant.paymentConfig.apiV3KeyPlaceholder')"
              />
            </div>
          </a-form-item>
          <a-form-item :label="$t('tenant.paymentConfig.platformPublicKey')">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.platformPublicKeyConfigured)">
                {{ secretStatus(currentConfig?.platformPublicKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.platformPublicKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                :placeholder="$t('tenant.paymentConfig.keepPlatformPublicKey')"
              />
            </div>
          </a-form-item>
        </template>

        <a-form-item v-if="activeCode === 'offline'" :wrapper-col="{ offset: 5, span: 14 }">
          <a-alert :message="$t('tenant.paymentConfig.offlineHint')" show-icon type="info" />
        </a-form-item>

        <template v-if="activeCode === 'generic_hmac'">
          <a-form-item :label="$t('tenant.paymentConfig.callbackSecret')">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.callbackSecretConfigured)">
                {{ secretStatus(currentConfig?.callbackSecretConfigured) }}
              </a-tag>
              <a-input
                v-model:value="currentForm.callbackSecret"
                :placeholder="$t('tenant.paymentConfig.callbackSecretPlaceholder')"
              />
            </div>
          </a-form-item>
        </template>
      </a-form>
    </a-spin>
  </div>
</template>
