<!-- vogo:generated -->
<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { AdminRoleApi } from './api';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import FormSection from '#/components/form-section.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { createAdminRoleApi, getAdminRoleDetailApi, updateAdminRoleApi } from './api';

defineOptions({ name: 'AdminRoleEdit' });

const props = defineProps<{ recordId: null | string }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });

const loading = ref(false);
const formData = ref<AdminRoleApi.EditParams>({});
const formRef = ref<FormInstance>();
let openCount = 0;

const rules = computed(() => ({
  name: [
    {
      required: true,
      message: $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.name')]),
    },
  ],
  code: [
    {
      required: true,
      message: $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.code')]),
    },
  ],
}));

// 详情和保存请求按打开次数隔离，迟到的响应不能覆盖新记录。
watch(
  [open, () => props.recordId],
  ([visible, id]) => {
    openCount += 1;
    loading.value = false;
    if (!visible) return;
    formRef.value?.clearValidate();
    if (id) {
      void loadRecord(id, openCount);
    } else {
      formData.value = {};
    }
  },
  { immediate: true },
);

async function loadRecord(id: string, opened: number) {
  formData.value = {};
  loading.value = true;
  try {
    const record = await getAdminRoleDetailApi(id);
    if (opened !== openCount) return;
    formData.value = {
      ...record,
      id,
    };
  } catch {
    if (opened === openCount) open.value = false;
  } finally {
    if (opened === openCount) loading.value = false;
  }
}

async function handleSubmit() {
  if (!open.value || loading.value) return;
  const opened = openCount;
  loading.value = true;
  try {
    if (!(await validateEditorForm(formRef.value)) || opened !== openCount) return;
    const { id: recordId, ...fields } = formData.value;
    await (recordId ? updateAdminRoleApi({ ...fields, id: recordId }) : createAdminRoleApi(fields));
    message.success($t('ui.actionMessage.operationSuccess'));
    if (opened === openCount) open.value = false;
    emit('success');
  } finally {
    if (opened === openCount) loading.value = false;
  }
}
</script>

<template>
  <a-modal
    centered
    destroy-on-close
    v-model:open="open"
    :title="
      recordId
        ? $t('ui.actionTitle.edit', [$t('gencheck.generated.admin_role.title')])
        : $t('ui.actionTitle.create', [$t('gencheck.generated.admin_role.title')])
    "
    :confirm-loading="loading"
    width="min(100vw, 680px)"
    @ok="handleSubmit"
  >
    <a-form
      v-if="!recordId || formData.id"
      ref="formRef"
      :model="formData"
      :rules="rules"
      layout="vertical"
      scroll-to-first-error
    >
      <FormSection :columns="2">
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.name')"
          name="name"
          data-field="name"
        >
          <a-input
            v-model:value="formData.name"
            :maxlength="64"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.name')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.code')"
          name="code"
          data-field="code"
        >
          <a-input
            v-model:value="formData.code"
            :maxlength="64"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.code')])
            "
          />
        </a-form-item>
        <ManualOrderInput
          v-model:value="formData.sort"
          :min="1"
          :max="20"
          :placeholder="$t('gencheck.generated.admin_role.placeholders.sort')"
          disabled
          :span="2"
        />
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.remark')"
          name="remark"
          data-field="remark"
        >
          <a-textarea
            v-model:value="formData.remark"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.remark')])
            "
            :rows="4"
          />
        </a-form-item>
      </FormSection>
    </a-form>
  </a-modal>
</template>
