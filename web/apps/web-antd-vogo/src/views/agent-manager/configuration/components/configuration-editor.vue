<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  createAgentConfigurationApi,
  getCertificateAuthoritiesApi,
  updateAgentConfigurationApi,
} from '#/api/agent-manager';
import { $t } from '#/locales';
import { agentTypeLabel } from '#/utils/code-labels';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'AgentConfigurationEditor' });
const props = defineProps<{
  environments: AgentManagerApi.RuntimeEnvironmentOption[];
  record?: AgentManagerApi.AgentConfiguration;
  reload: () => Promise<void>;
}>();
const configurationEditorOpen = defineModel<boolean>('open', { default: false });
const environmentOptions = computed(() =>
  props.environments.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const saving = ref(false);

const configurationAuthorities = ref<AgentManagerApi.CertificateAuthority[]>([]);

const configurationFormRef = ref();

const configurationForm = reactive<AgentManagerApi.ConfigurationSaveParams>({
  agentType: 'task',
  certificateAuthorityId: '',
  certificateValidityDays: 90,
  enabled: true,
  environmentId: '',
});

const configurationAuthorityOptions = computed(() =>
  configurationAuthorities.value.map((item) => ({ label: item.name, value: item.id })),
);

const authoritiesLoading = ref(false);
let authoritiesRequest = 0;

async function loadConfigurationAuthorities(environmentId: string) {
  const request = ++authoritiesRequest;
  configurationAuthorities.value = [];
  if (!environmentId) return;
  authoritiesLoading.value = true;
  try {
    const data = await getCertificateAuthoritiesApi({
      environmentId,
      page: 1,
      pageSize: 200,
      status: 'enabled',
    });
    // 关掉后很快又打开别的配置时，丢弃上一次晚到的结果。
    if (request === authoritiesRequest) configurationAuthorities.value = data.items;
  } finally {
    if (request === authoritiesRequest) authoritiesLoading.value = false;
  }
}

watch(configurationEditorOpen, async (value) => {
  const item = props.record;
  if (!value || !item) return;
  Object.assign(configurationForm, {
    agentType: 'task',
    // 还没选 CA 时后端返回 0：显示为空，保存前必须选。
    certificateAuthorityId:
      item.certificateAuthorityId === '0' ? undefined : item.certificateAuthorityId,
    certificateValidityDays: item.certificateValidityDays,
    enabled: item.status === 'enabled',
    environmentId: item.environmentId,
    id: item.id,
  });
  await loadConfigurationAuthorities(configurationForm.environmentId);
});

async function saveConfiguration() {
  if (!(await validateEditorForm(configurationFormRef.value))) return;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = { ...configurationForm };
    await (recordId
      ? updateAgentConfigurationApi({ ...writeFields, id: recordId })
      : createAgentConfigurationApi(writeFields));
    message.success($t('agent-manager.common.saved'));
    configurationEditorOpen.value = false;
    await props.reload();
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="configurationEditorOpen"
    :confirm-loading="saving"
    :title="$t('agent-manager.configuration.edit')"
    width="720px"
    @ok="saveConfiguration"
  >
    <a-form ref="configurationFormRef" layout="vertical" :model="configurationForm">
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
        <a-input :value="agentTypeLabel('task')" disabled />
      </a-form-item>
      <a-form-item
        :label="$t('agent-manager.configuration.certificateAuthority')"
        name="certificateAuthorityId"
        :rules="[{ required: true }]"
        data-field-resource="agent-manager:configuration"
      >
        <a-select
          v-model:value="configurationForm.certificateAuthorityId"
          :loading="authoritiesLoading"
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
