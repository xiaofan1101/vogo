<script setup lang="ts">
import { computed, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  getCertificateAuthoritiesApi,
  saveAgentConfigurationApi,
  testAgentSecretApi,
} from '#/api/agent-manager';
import { type AgentManagerApi } from '#/api/agent-manager';
import { $t } from '#/locales';

import { authMethods, validateSecretSettings } from '../secret-setting-options';
import SecretSettingsEditor from '../secret-settings-editor.vue';

defineOptions({ name: 'AgentConfigurationEditor' });
const props = defineProps<{
  environments: AgentManagerApi.RuntimeEnvironmentOption[];
  reload: () => Promise<void>;
}>();
const environmentOptions = computed(() =>
  props.environments.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const saving = ref(false);
const secretTestErrorCodes = new Set([
  'configuration_not_found',
  'kms_authentication_failed',
  'kms_decryption_failed',
  'kms_provider_unavailable',
  'secret_not_found',
]);

const configurationAuthorities = ref<AgentManagerApi.CertificateAuthority[]>([]);

const configurationEditorOpen = ref(false);

const secretTestingKey = ref('');

const configurationHadSecrets = ref(false);

const configurationFormRef = ref();

const configurationForm = reactive<AgentManagerApi.ConfigurationSaveParams>({
  agentType: 'task',
  certificateAuthorityId: '',
  certificateValidityDays: 90,
  enabled: true,
  environmentId: '',
  secretSettings: [],
  secretSettingsMode: 'preserve',
});

const configurationAuthorityOptions = computed(() =>
  configurationAuthorities.value.map((item) => ({ label: item.name, value: item.id })),
);

async function loadConfigurationAuthorities(environmentId: string) {
  if (!environmentId) {
    configurationAuthorities.value = [];
    return;
  }
  const data = await getCertificateAuthoritiesApi({
    environmentId,
    page: 1,
    pageSize: 200,
    status: 'enabled',
  });
  configurationAuthorities.value = data.items;
}

async function editConfiguration(item: AgentManagerApi.AgentConfiguration) {
  configurationHadSecrets.value = item.secretSettings.length > 0;
  Object.assign(configurationForm, {
    agentType: 'task',
    certificateAuthorityId: item.certificateAuthorityId,
    certificateValidityDays: item.certificateValidityDays,
    enabled: item.status === 'enabled',
    environmentId: item.environmentId,
    id: item.id,
    secretSettings: item.secretSettings.map((secret) => {
      const sanitized = { ...secret };
      delete sanitized.endpoint;
      const allowedMethod =
        secret.provider === 'plaintext'
          ? undefined
          : authMethods[secret.provider].find((method) => method.value === secret.authMethod)
              ?.value || authMethods[secret.provider][0]?.value;
      return {
        ...sanitized,
        authConfigured: allowedMethod === secret.authMethod ? secret.authConfigured : false,
        authConfig: {},
        authMethod: allowedMethod,
        value: '',
      };
    }),
    secretSettingsMode: 'preserve',
  });
  await loadConfigurationAuthorities(configurationForm.environmentId);
  configurationEditorOpen.value = true;
}

function configurationSecretsChanged(next: AgentManagerApi.SecretSettingSaveParams[]) {
  configurationForm.secretSettings = next;
  configurationForm.secretSettingsMode = next.length ? 'replace' : 'clear';
}

function diagnosticReference(value: unknown) {
  if (typeof value !== 'string' || value.length > 128) return '';
  return /^[a-zA-Z0-9._:-]+$/.test(value) ? value : '';
}

async function testSecret(item: AgentManagerApi.SecretSettingSaveParams) {
  if (!configurationForm.id || !item.key || item.provider === 'plaintext') return;
  secretTestingKey.value = item.key;
  try {
    const result = await testAgentSecretApi({ id: configurationForm.id, key: item.key });
    if (!result.success) {
      const errorCode =
        result.code && secretTestErrorCodes.has(result.code) ? result.code : 'unknown';
      const errorText = $t(`agent-manager.errors.${errorCode}`);
      const reference = diagnosticReference(result.traceId || result.requestId);
      message.error(
        reference
          ? $t('agent-manager.common.errorWithReference', {
              message: errorText,
              reference,
            })
          : errorText,
      );
      return;
    }
    message.success(
      $t('agent-manager.secret.testSucceeded', {
        provider: result.provider || item.provider,
        time: result.testedAt,
      }),
    );
  } finally {
    secretTestingKey.value = '';
  }
}

async function persistConfiguration() {
  saving.value = true;
  try {
    await saveAgentConfigurationApi({ ...configurationForm });
    message.success($t('agent-manager.common.saved'));
    configurationEditorOpen.value = false;
    await props.reload();
  } finally {
    saving.value = false;
  }
}

async function saveConfiguration() {
  await configurationFormRef.value?.validateFields();
  const secretValidation = validateSecretSettings(configurationForm.secretSettings);
  if (secretValidation) {
    message.warning($t(`agent-manager.secret.validation.${secretValidation}`));
    return;
  }
  if (configurationHadSecrets.value && configurationForm.secretSettingsMode === 'clear') {
    Modal.confirm({
      content: $t('agent-manager.secret.clearConfirm'),
      okType: 'danger',
      title: $t('agent-manager.secret.clearTitle'),
      async onOk() {
        await persistConfiguration();
      },
    });
    return;
  }
  await persistConfiguration();
}

defineExpose({ open: editConfiguration });
</script>
<template>
  <a-modal
    v-model:open="configurationEditorOpen"
    :confirm-loading="saving"
    :title="$t('agent-manager.configuration.edit')"
    width="1040px"
    @ok="saveConfiguration"
  >
    <a-form ref="configurationFormRef" :label-col="{ span: 7 }" :model="configurationForm">
      <a-form-item
        :label="$t('agent-manager.common.environment')"
        name="environmentId"
        :rules="[{ required: true }]"
        data-field-resource="agent-manager:configuration"
      >
        <a-select
          v-model:value="configurationForm.environmentId"
          disabled
          :options="environmentOptions"
        />
      </a-form-item>
      <a-form-item :label="$t('agent-manager.common.agentType')">
        <a-input value="task" disabled />
      </a-form-item>
      <a-form-item
        :label="$t('agent-manager.configuration.certificateAuthority')"
        name="certificateAuthorityId"
        :rules="[{ required: true }]"
        data-field-resource="agent-manager:configuration"
      >
        <a-select
          v-model:value="configurationForm.certificateAuthorityId"
          :not-found-content="$t('agent-manager.configuration.noAvailableAuthority')"
          :options="configurationAuthorityOptions"
        />
        <div class="text-xs text-muted-foreground">
          {{ $t('agent-manager.configuration.certificateAuthorityHint') }}
        </div>
      </a-form-item>
      <a-form-item
        :label="$t('agent-manager.configuration.certificateValidity')"
        name="certificateValidityDays"
        :rules="[{ required: true }]"
        data-field-resource="agent-manager:configuration"
      >
        <a-input-number
          v-model:value="configurationForm.certificateValidityDays"
          :max="3650"
          :min="1"
        />
      </a-form-item>
      <a-divider orientation="left">{{ $t('agent-manager.secret.title') }}</a-divider>
      <SecretSettingsEditor
        :configuration-id="configurationForm.id"
        :model-value="configurationForm.secretSettings"
        :testing-key="secretTestingKey"
        @test="testSecret"
        @update:model-value="configurationSecretsChanged"
      />
      <a-form-item
        :label="$t('agent-manager.common.status')"
        data-field="enabled"
        data-field-resource="agent-manager:configuration"
      >
        <a-switch v-model:checked="configurationForm.enabled" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
