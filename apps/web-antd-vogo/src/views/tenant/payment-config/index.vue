<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message } from "ant-design-vue";

import {
  type CommerceApi,
  getCommercePaymentConfigApi,
  saveCommercePaymentConfigApi,
} from "#/api/platform/commerce";

defineOptions({ name: "TenantPaymentConfig" });

type PaymentConfigForm = CommerceApi.PaymentConfigSaveParams;

const loading = ref(false);
const saving = ref(false);
const activeCode = ref("alipay");
const configs = ref<CommerceApi.PaymentConfig[]>([]);
const forms = reactive<Record<string, PaymentConfigForm>>({});

const providerTabs = computed(() =>
  configs.value.filter((item) =>
    ["alipay", "generic_hmac", "mockpay", "wechat_pay"].includes(item.code),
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
    message.success("支付配置已保存");
    await loadData();
  } finally {
    saving.value = false;
  }
}

function secretStatus(configured?: boolean) {
  return configured ? "已配置" : "未配置";
}

function secretColor(configured?: boolean) {
  return configured ? "green" : "default";
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div class="text-lg font-medium">支付配置</div>
      <a-button
        v-access:code="'tenant:commerce:config'"
        :loading="saving"
        type="primary"
        @click="handleSave"
      >
        保存配置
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
        <a-form-item label="渠道名称">
          <a-input v-model:value="currentForm.name" placeholder="渠道显示名称" />
        </a-form-item>
        <a-form-item label="启用渠道">
          <a-switch v-model:checked="currentForm.enabled" />
        </a-form-item>
        <a-form-item label="允许手工确认">
          <a-switch v-model:checked="currentForm.manualConfirm" />
        </a-form-item>

        <template v-if="activeCode === 'alipay'">
          <a-form-item label="App ID">
            <a-input v-model:value="currentForm.appId" placeholder="支付宝应用 App ID" />
          </a-form-item>
          <a-form-item label="网关地址">
            <a-input
              v-model:value="currentForm.gatewayUrl"
              placeholder="https://openapi.alipay.com/gateway.do"
            />
          </a-form-item>
          <a-form-item label="异步通知地址">
            <a-input v-model:value="currentForm.notifyUrl" placeholder="支付宝 notify_url" />
          </a-form-item>
          <a-form-item label="应用私钥">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.privateKeyConfigured)">
                {{ secretStatus(currentConfig?.privateKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.privateKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                placeholder="留空保持原应用私钥"
              />
            </div>
          </a-form-item>
          <a-form-item label="支付宝公钥">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.alipayPublicKeyConfigured)">
                {{ secretStatus(currentConfig?.alipayPublicKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.alipayPublicKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                placeholder="留空保持原支付宝公钥"
              />
            </div>
          </a-form-item>
          <a-form-item label="App Auth Token">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.appAuthTokenConfigured)">
                {{ secretStatus(currentConfig?.appAuthTokenConfigured) }}
              </a-tag>
              <a-input v-model:value="currentForm.appAuthToken" placeholder="留空保持原授权令牌" />
            </div>
          </a-form-item>
        </template>

        <template v-if="activeCode === 'wechat_pay'">
          <a-form-item label="商户号">
            <a-input v-model:value="currentForm.mchId" placeholder="微信支付商户号" />
          </a-form-item>
          <a-form-item label="商户证书序列号">
            <a-input
              v-model:value="currentForm.merchantSerialNo"
              placeholder="商户 API 证书序列号"
            />
          </a-form-item>
          <a-form-item label="接口地址">
            <a-input
              v-model:value="currentForm.baseUrl"
              placeholder="https://api.mch.weixin.qq.com"
            />
          </a-form-item>
          <a-form-item label="异步通知地址">
            <a-input v-model:value="currentForm.notifyUrl" placeholder="微信支付 notify_url" />
          </a-form-item>
          <a-form-item label="商户私钥">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.merchantPrivateKeyConfigured)">
                {{ secretStatus(currentConfig?.merchantPrivateKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.merchantPrivateKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                placeholder="留空保持原商户私钥"
              />
            </div>
          </a-form-item>
          <a-form-item label="APIv3 Key">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.apiV3KeyConfigured)">
                {{ secretStatus(currentConfig?.apiV3KeyConfigured) }}
              </a-tag>
              <a-input v-model:value="currentForm.apiV3Key" placeholder="留空保持原 APIv3 Key" />
            </div>
          </a-form-item>
          <a-form-item label="平台公钥">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.platformPublicKeyConfigured)">
                {{ secretStatus(currentConfig?.platformPublicKeyConfigured) }}
              </a-tag>
              <a-textarea
                v-model:value="currentForm.platformPublicKey"
                :auto-size="{ minRows: 4, maxRows: 8 }"
                placeholder="留空保持原平台公钥"
              />
            </div>
          </a-form-item>
        </template>

        <template v-if="activeCode === 'generic_hmac' || activeCode === 'mockpay'">
          <a-form-item label="回调密钥">
            <div class="space-y-2">
              <a-tag :color="secretColor(currentConfig?.callbackSecretConfigured)">
                {{ secretStatus(currentConfig?.callbackSecretConfigured) }}
              </a-tag>
              <a-input
                v-model:value="currentForm.callbackSecret"
                placeholder="留空保持原回调密钥"
              />
            </div>
          </a-form-item>
        </template>
      </a-form>
    </a-spin>
  </div>
</template>
