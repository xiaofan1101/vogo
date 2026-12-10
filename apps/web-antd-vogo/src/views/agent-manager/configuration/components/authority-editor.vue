<script setup lang="ts">
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { saveCertificateAuthorityApi } from '#/api/agent-manager';
import { $t } from '#/locales';

defineOptions({ name: 'AgentAuthorityEditor' });
const props = defineProps<{
  environments: AgentManagerApi.RuntimeEnvironmentOption[];
  reload: () => Promise<void>;
}>();
const environmentOptions = computed(() =>
  props.environments.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const saving = ref(false);
const authorityEditorOpen = ref(false);

const editingAuthority = ref<AgentManagerApi.CertificateAuthority>();

const authorityFormRef = ref();

const authorityForm = reactive<AgentManagerApi.CertificateAuthoritySaveParams>({
  certificatePem: '',
  enabled: true,
  environmentId: '',
  name: '',
  privateKeyPem: '',
});

function editAuthority(item?: AgentManagerApi.CertificateAuthority) {
  editingAuthority.value = item;
  Object.assign(authorityForm, {
    certificatePem: item?.certificatePem ?? '',
    enabled: item ? item.status === 'enabled' : true,
    environmentId: item?.environmentId ?? props.environments[0]?.id ?? '',
    id: item?.id,
    name: item?.name ?? '',
    privateKeyPem: '',
  });
  authorityEditorOpen.value = true;
}

async function saveAuthority() {
  try {
    await authorityFormRef.value?.validateFields();
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
  saving.value = true;
  try {
    await saveCertificateAuthorityApi({ ...authorityForm });
    message.success($t('agent-manager.common.saved'));
    authorityForm.privateKeyPem = '';
    authorityEditorOpen.value = false;
    await props.reload();
  } finally {
    saving.value = false;
  }
}

defineExpose({ open: editAuthority });
</script>
<template>
  <a-modal
    v-model:open="authorityEditorOpen"
    :confirm-loading="saving"
    :title="editingAuthority ? $t('agent-manager.ca.edit') : $t('agent-manager.ca.add')"
    width="820px"
    @ok="saveAuthority"
  >
    <a-form ref="authorityFormRef" :label-col="{ span: 6 }" :model="authorityForm">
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
        :label="$t('agent-manager.ca.certificatePem')"
        name="certificatePem"
        :rules="[{ required: true }]"
        data-field-resource="agent-manager:ca"
      >
        <a-textarea v-model:value="authorityForm.certificatePem" :rows="8" class="font-mono" />
      </a-form-item>
      <a-form-item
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
    </a-form>
  </a-modal>
</template>
