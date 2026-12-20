<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createCertificateAuthorityApi, updateCertificateAuthorityApi } from '#/api/agent-manager';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'AgentAuthorityEditor' });
const props = defineProps<{
  environments: AgentManagerApi.RuntimeEnvironmentOption[];
  record?: AgentManagerApi.CertificateAuthority;
  reload: () => Promise<void>;
}>();
const authorityEditorOpen = defineModel<boolean>('open', { default: false });
const environmentOptions = computed(() =>
  props.environments.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const saving = ref(false);

const editingAuthority = ref<AgentManagerApi.CertificateAuthority>();

const authorityFormRef = ref();

const authorityForm = reactive<AgentManagerApi.CertificateAuthoritySaveParams>({
  certificatePem: '',
  enabled: true,
  environmentId: '',
  name: '',
  privateKeyPem: '',
});

watch(authorityEditorOpen, (value) => {
  if (!value) return;
  const item = props.record;
  editingAuthority.value = item;
  Object.assign(authorityForm, {
    certificatePem: item?.certificatePem ?? '',
    enabled: item ? item.status === 'enabled' : true,
    environmentId: item?.environmentId ?? props.environments[0]?.id ?? '',
    id: item?.id,
    name: item?.name ?? '',
    privateKeyPem: '',
  });
});

async function saveAuthority() {
  if (!(await validateEditorForm(authorityFormRef.value))) return;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = { ...authorityForm };
    await (recordId
      ? updateCertificateAuthorityApi({ ...writeFields, id: recordId })
      : createCertificateAuthorityApi(writeFields));
    message.success($t('agent-manager.common.saved'));
    authorityForm.privateKeyPem = '';
    authorityEditorOpen.value = false;
    await props.reload();
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <FormDrawer
    icon="lucide:file-key-2"
    v-model:open="authorityEditorOpen"
    :confirm-loading="saving"
    :title="editingAuthority ? $t('agent-manager.ca.edit') : $t('agent-manager.ca.add')"
    @ok="saveAuthority"
  >
    <a-form ref="authorityFormRef" layout="vertical" :model="authorityForm">
      <FormSection>
        <a-form-item
          :label="$t('agent-manager.common.environment')"
          name="environmentId"
          :rules="[{ required: true }]"
          data-field-resource="agent-manager:ca"
        >
          <a-select
            v-model:value="authorityForm.environmentId"
            :disabled="Boolean(editingAuthority)"
            :options="environmentOptions"
          />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.ca.name')"
          name="name"
          :rules="[{ required: true }]"
          data-field-resource="agent-manager:ca"
        >
          <a-input v-model:value="authorityForm.name" :maxlength="128" />
        </a-form-item>
        <a-form-item
          class="field-wide"
          :label="$t('agent-manager.ca.certificatePem')"
          name="certificatePem"
          :rules="[{ required: true }]"
          data-field-resource="agent-manager:ca"
        >
          <a-textarea v-model:value="authorityForm.certificatePem" :rows="8" class="font-mono" />
        </a-form-item>
        <a-form-item
          class="field-wide"
          :label="$t('agent-manager.ca.privateKeyPem')"
          name="privateKeyPem"
          :rules="editingAuthority ? [] : [{ required: true }]"
          data-field-resource="agent-manager:ca"
        >
          <a-textarea
            v-model:value="authorityForm.privateKeyPem"
            :placeholder="
              editingAuthority
                ? $t('agent-manager.ca.privateKeyKeepPlaceholder')
                : $t('agent-manager.ca.privateKeyPlaceholder')
            "
            :rows="8"
            class="font-mono"
          />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.common.status')"
          data-field="enabled"
          data-field-resource="agent-manager:ca"
        >
          <a-switch v-model:checked="authorityForm.enabled" />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
