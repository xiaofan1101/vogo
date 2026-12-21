<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { LocalKeyRole, VerifyRequest, VerifyResult } from '../options';

import type { EncryptionApi } from '#/api/server-center/encryption';

import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { generateLocalMasterKeyApi, updateEncryptionApi } from '#/api/server-center/encryption';

import {
  describeLocalKeys,
  formatCount,
  formatDuration,
  KMS_PROVIDERS,
  localKeyGeneratedText,
  MASTER_KEY_ROLE_COLORS,
  masterKeyRoleText,
  masterKeySummary,
  MAX_ENTRIES_LIMIT,
  MAX_USES_LIMIT,
  officialKmsEndpoints,
  providerLabel,
  REGION_EXAMPLES,
  t,
  WINDOW_MAX_SECONDS,
  WINDOW_MIN_SECONDS,
} from '../options';
import GeneratedKeyDialog from './generated-key-dialog.vue';
import VerifyDialog from './verify-dialog.vue';

defineOptions({ name: 'EncryptionSettingsForm' });

const props = defineProps<{ canManage: boolean; status: EncryptionApi.Status }>();
const emit = defineEmits<{ dirtyChange: [dirty: boolean]; localKeysChanged: []; saved: [] }>();

interface SettingsForm extends EncryptionApi.Settings {
  mode: EncryptionApi.Mode;
  provider?: string;
  region: string;
  keyId: string;
  keyVersion: string;
  endpoint: string;
  fingerprint?: string;
}

type NumberField = keyof EncryptionApi.Settings;

const formRef = ref<FormInstance>();
const verifyOpen = ref(false);
const verifyRequest = ref<VerifyRequest>();

function openVerify(next: VerifyRequest) {
  verifyRequest.value = next;
  verifyOpen.value = true;
}
// 表单按打开时的配置建立；和它不一样就是有没保存的改动，系统配置页离开或刷新前据此确认。
const initial = initialForm(props.status);
const form = reactive<SettingsForm>({ ...initial });
const isDirty = computed(() =>
  (Object.keys(initial) as (keyof SettingsForm)[]).some((key) => form[key] !== initial[key]),
);
const generating = ref(false);
const generated = ref<EncryptionApi.GeneratedKey>();

const isKms = computed(() => form.mode === 'kms');
const providerOptions = computed(() =>
  KMS_PROVIDERS.map((value) => ({ label: providerLabel(value), value })),
);
// 每把本地主密钥标出身份（当前、历史、未启用）和生成时间，当前的排在最前。
const fingerprintOptions = computed(() =>
  describeLocalKeys(props.status.localKeys, props.status).map((key) => ({
    generatedAt: key.generatedAt,
    label: key.fingerprint,
    role: key.role,
    value: key.fingerprint,
  })),
);
const currentLocalFingerprint = computed(() =>
  props.status.current?.mode === 'local' ? props.status.current.fingerprint : '',
);
// 选了别的本地主密钥但还没保存时提示：点右上角「保存配置」后才会换成它。
const pendingNotice = computed(() => {
  if (isKms.value || !form.fingerprint || form.fingerprint === currentLocalFingerprint.value) {
    return '';
  }
  const params = { button: t('save'), selected: form.fingerprint };
  return props.status.current
    ? t('pendingSwitch', { ...params, current: masterKeySummary(props.status.current) })
    : t('pendingFirst', params);
});
const hasRegion = computed(() => form.provider !== 'gcp');
// AWS 的密钥编号填 ARN 时区域从 ARN 里取，可以不填。
const regionRequired = computed(
  () => !(form.provider === 'aws' && form.keyId.trim().startsWith('arn:')),
);
const regionExample = computed(
  () => REGION_EXAMPLES[form.provider as EncryptionApi.Provider] ?? '',
);
const regionLabel = computed(() => t(form.provider === 'azure' ? 'vaultUrl' : 'region'));
// Azure 访问 Key Vault 地址，不用「专属或内网地址」。
const hasEndpoint = computed(() => form.provider !== 'azure');
const officialEndpoints = computed(() =>
  officialKmsEndpoints(form.provider, form.region, form.keyId),
);
const endpointOptions = computed(() =>
  officialEndpoints.value.map((value) => ({ label: value, value })),
);
// 填的不是官方地址时提醒：保存前的自检会带着云服务器角色的访问凭据请求这个地址。
const isCustomEndpoint = computed(() => {
  const endpoint = form.endpoint.trim();
  return endpoint !== '' && !officialEndpoints.value.includes(endpoint);
});
const keyIdLabel = computed(() => {
  if (form.provider === 'azure') return t('keyName');
  if (form.provider === 'gcp') return t('cryptoKeyName');
  return t('keyId');
});

const numberFields = computed(() => {
  const cacheMaxAge = form.cacheMaxAgeSeconds ?? WINDOW_MAX_SECONDS;
  const fields: { kind: 'count' | 'duration'; max: number; min: number; name: NumberField }[] = [
    { kind: 'duration', max: WINDOW_MAX_SECONDS, min: WINDOW_MIN_SECONDS, name: 'reuseSeconds' },
    { kind: 'count', max: MAX_USES_LIMIT, min: 1, name: 'maxUses' },
    { kind: 'duration', max: cacheMaxAge, min: 1, name: 'cacheInitialSeconds' },
    { kind: 'duration', max: cacheMaxAge, min: 0, name: 'cacheExtendSeconds' },
    {
      kind: 'duration',
      max: WINDOW_MAX_SECONDS,
      min: WINDOW_MIN_SECONDS,
      name: 'cacheMaxAgeSeconds',
    },
    { kind: 'count', max: MAX_ENTRIES_LIMIT, min: 1, name: 'cacheMaxEntries' },
  ];
  return fields.map((field) => ({
    ...field,
    extra:
      field.kind === 'duration' ? formatDuration(form[field.name]) : formatCount(form[field.name]),
    rules: [
      { message: t('numberRequired'), required: true, type: 'number' as const },
      {
        max: field.max,
        message: t('numberRange', { max: field.max, min: field.min }),
        min: field.min,
        type: 'number' as const,
      },
    ],
  }));
});

const providerRules = [{ message: t('providerRequired'), required: true }];
const keyIdRules = [{ message: t('keyIdRequired'), required: true, whitespace: true }];
const keyVersionRules = [{ message: t('keyVersionRequired'), required: true, whitespace: true }];
const fingerprintRules = [{ message: t('fingerprintRequired'), required: true }];
const regionRules = computed(() => [
  {
    message: t(form.provider === 'azure' ? 'vaultUrlRequired' : 'regionRequired'),
    required: regionRequired.value,
    whitespace: true,
  },
]);

function initialForm(status: EncryptionApi.Status): SettingsForm {
  const kms = status.current?.mode === 'kms' ? status.current : undefined;
  const local = status.current?.mode === 'local' ? status.current : undefined;
  return {
    cacheExtendSeconds: status.cacheExtendSeconds,
    cacheInitialSeconds: status.cacheInitialSeconds,
    cacheMaxAgeSeconds: status.cacheMaxAgeSeconds,
    cacheMaxEntries: status.cacheMaxEntries,
    endpoint: kms?.endpoint ?? '',
    fingerprint: local?.fingerprint || undefined,
    keyId: kms?.keyId ?? '',
    keyVersion: kms?.keyVersion ?? '',
    maxUses: status.maxUses,
    mode: status.current?.mode ?? 'kms',
    provider: kms?.provider || undefined,
    region: kms?.region ?? '',
    reuseSeconds: status.reuseSeconds,
  };
}

/** 只发送当前模式和服务商用到的字段，切换过模式或服务商时残留的输入不会带上。 */
function buildParams(verification: VerifyResult): EncryptionApi.SaveParams {
  const provider = isKms.value ? (form.provider ?? '') : '';
  return {
    cacheExtendSeconds: form.cacheExtendSeconds,
    cacheInitialSeconds: form.cacheInitialSeconds,
    cacheMaxAgeSeconds: form.cacheMaxAgeSeconds,
    cacheMaxEntries: form.cacheMaxEntries,
    code: verification.code,
    endpoint: isKms.value && provider !== 'azure' ? form.endpoint.trim() : '',
    fingerprint: isKms.value ? '' : (form.fingerprint ?? ''),
    keyId: isKms.value ? form.keyId.trim() : '',
    keyVersion: provider === 'azure' ? form.keyVersion.trim() : '',
    maxUses: form.maxUses,
    mode: form.mode,
    password: verification.password,
    provider,
    region: isKms.value && provider !== 'gcp' ? form.region.trim() : '',
    resetSigningKey: verification.resetSigningKey,
    reuseSeconds: form.reuseSeconds,
  };
}

async function save() {
  if (!props.canManage) return;
  try {
    await formRef.value?.validate();
  } catch {
    return;
  }
  openVerify({
    allowSigningKeyReset: props.status.signingKeyState === 'unreadable',
    notice: t('saveNotice'),
    submit: async (verification) => {
      await updateEncryptionApi(buildParams(verification));
      message.success(t('saved'));
      emit('saved');
    },
    title: t('saveTitle'),
  });
}

async function generateKey() {
  generating.value = true;
  try {
    const result = await generateLocalMasterKeyApi();
    generated.value = result;
    // 已写进处理请求的 Server 节点的主密钥目录：刷新可选列表并直接选上，保存后生效。
    form.fingerprint = result.fingerprint;
    emit('localKeysChanged');
  } finally {
    generating.value = false;
  }
}

/** 生成弹窗里点「换成这把主密钥」：关掉弹窗，核对密码后按表单保存，原来的主密钥进入历史。 */
function adoptGenerated() {
  const fingerprint = generated.value?.fingerprint;
  generated.value = undefined;
  if (!fingerprint) return;
  form.mode = 'local';
  form.fingerprint = fingerprint;
  save();
}

watch(isDirty, (dirty) => emit('dirtyChange', dirty), { immediate: true });

defineExpose({ save });
</script>

<template>
  <div>
    <a-form
      ref="formRef"
      data-test="encryption-settings-form"
      :disabled="!canManage"
      layout="vertical"
      :model="form"
    >
      <a-form-item :label="t('mode')" name="mode">
        <a-radio-group v-model:value="form.mode" button-style="solid" data-test="encryption-mode">
          <a-radio-button value="kms">{{ t('modes.kms') }}</a-radio-button>
          <a-radio-button value="local">{{ t('modes.local') }}</a-radio-button>
        </a-radio-group>
      </a-form-item>

      <template v-if="isKms">
        <a-alert class="mb-4" show-icon type="info">
          <template #message>{{ t('kmsCredentialHint') }}</template>
          <template #description>{{ t('kmsDeletionProtectionHint') }}</template>
        </a-alert>
        <div class="grid gap-x-4 md:grid-cols-2" data-test="encryption-kms-fields">
          <a-form-item :label="t('provider')" name="provider" :rules="providerRules">
            <a-select
              v-model:value="form.provider"
              data-test="encryption-provider"
              :options="providerOptions"
              :placeholder="t('providerPlaceholder')"
            />
          </a-form-item>
          <a-form-item
            v-if="hasRegion"
            :extra="form.provider === 'aws' ? t('awsRegionHint') : undefined"
            :label="regionLabel"
            name="region"
            :rules="regionRules"
          >
            <a-input
              v-model:value="form.region"
              data-test="encryption-region"
              :placeholder="regionExample"
            />
          </a-form-item>
          <a-form-item
            :extra="form.provider ? t(`keyIdHints.${form.provider}`) : undefined"
            :label="keyIdLabel"
            name="keyId"
            :rules="keyIdRules"
          >
            <a-input v-model:value="form.keyId" data-test="encryption-key-id" />
          </a-form-item>
          <a-form-item
            v-if="form.provider === 'azure'"
            :label="t('keyVersion')"
            name="keyVersion"
            :rules="keyVersionRules"
          >
            <a-input v-model:value="form.keyVersion" data-test="encryption-key-version" />
          </a-form-item>
          <a-form-item
            v-if="hasEndpoint"
            :extra="t(isCustomEndpoint ? 'endpointCustomWarning' : 'endpointHint')"
            :label="t('endpoint')"
            name="endpoint"
            :validate-status="isCustomEndpoint ? 'warning' : undefined"
          >
            <a-auto-complete
              v-model:value="form.endpoint"
              allow-clear
              data-test="encryption-endpoint"
              :options="endpointOptions"
              :placeholder="t('endpointPlaceholder')"
            />
          </a-form-item>
        </div>
      </template>

      <template v-else>
        <a-alert
          v-if="status.localKeys.length === 0"
          class="mb-4"
          data-test="encryption-no-local-keys"
          :message="t('noLocalKeys')"
          show-icon
          type="warning"
        />
        <a-form-item
          :extra="t('fingerprintHint', { dir: status.localKeyDir })"
          :label="t('fingerprint')"
          name="fingerprint"
          :rules="fingerprintRules"
        >
          <div class="flex flex-wrap gap-2" data-test="encryption-local-fields">
            <a-select
              v-model:value="form.fingerprint"
              class="min-w-[240px] flex-1"
              data-test="encryption-fingerprint"
              :options="fingerprintOptions"
              :placeholder="t('fingerprintPlaceholder')"
            >
              <template #option="{ generatedAt, role, value }">
                <div class="flex items-center gap-2" data-test="encryption-fingerprint-option">
                  <span class="font-mono">{{ value }}</span>
                  <a-tag class="m-0" :color="MASTER_KEY_ROLE_COLORS[role as LocalKeyRole]">
                    {{ masterKeyRoleText(role as LocalKeyRole) }}
                  </a-tag>
                  <span class="ms-auto text-xs text-muted-foreground">
                    {{ localKeyGeneratedText(generatedAt) }}
                  </span>
                </div>
              </template>
            </a-select>
            <a-button v-if="canManage" :loading="generating" @click="generateKey">
              {{ t('generateKey') }}
            </a-button>
          </div>
        </a-form-item>
        <a-alert
          v-if="pendingNotice"
          class="mb-4"
          data-test="encryption-pending-switch"
          :message="pendingNotice"
          show-icon
          type="warning"
        />
      </template>

      <h4 class="mb-3 mt-2 text-sm font-semibold">{{ t('dataKeyTitle') }}</h4>
      <div class="grid gap-x-4 md:grid-cols-2 xl:grid-cols-3">
        <a-form-item
          v-for="field in numberFields"
          :key="field.name"
          :extra="field.extra"
          :label="t(`fields.${field.name}`)"
          :name="field.name"
          :rules="field.rules"
          :tooltip="t(`fieldHints.${field.name}`)"
        >
          <a-input-number
            v-model:value="form[field.name]"
            :addon-after="field.kind === 'duration' ? t('secondsUnit') : undefined"
            class="w-full"
            :data-test="`encryption-${field.name}`"
            :max="field.max"
            :min="field.min"
            :precision="0"
          />
        </a-form-item>
      </div>
    </a-form>
    <VerifyDialog v-model:open="verifyOpen" :request="verifyRequest" />
    <GeneratedKeyDialog
      :generated="generated"
      @adopt="adoptGenerated"
      @close="generated = undefined"
    />
  </div>
</template>
