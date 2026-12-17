<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { getCertificateAuthoritiesApi, saveAgentConfigurationApi } from '#/api/agent-manager';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'AgentConfigurationEditor' });
const props = defineProps<{
  environments: AgentManagerApi.RuntimeEnvironmentOption[];
  reload: () => Promise<void>;
}>();
const environmentOptions = computed(() =>
  props.environments.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const saving = ref(false);

const configurationAuthorities = ref<AgentManagerApi.CertificateAuthority[]>([]);

const configurationEditorOpen = ref(false);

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
  Object.assign(configurationForm, {
    agentType: 'task',
    certificateAuthorityId: item.certificateAuthorityId,
    certificateValidityDays: item.certificateValidityDays,
    enabled: item.status === 'enabled',
    environmentId: item.environmentId,
    id: item.id,
  });
  await loadConfigurationAuthorities(configurationForm.environmentId);
  configurationEditorOpen.value = true;
}

async function saveConfiguration() {
  if (!(await validateEditorForm(configurationFormRef.value))) return;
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

defineExpose({ open: editConfiguration });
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
