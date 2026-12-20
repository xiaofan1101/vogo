<script lang="ts" setup>
import type { PostApi } from '#/api/system/post';

import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createPostApi, updatePostApi } from '#/api/system/post';
import DictSelect from '#/components/dict-select.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'PostEdit' });

const props = defineProps<{
  record?: PostApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<PostApi.EditParams>({
  code: '',
  name: '',
  sort: undefined,
  status: 1,
  remark: '',
});

const rules = computed(() => ({
  code: [{ message: $t('system.texts.enterAPostCode'), required: true, trigger: 'blur' }],
  name: [{ message: $t('system.texts.enterAPostName'), required: true, trigger: 'blur' }],
}));

watch(open, async (val) => {
  if (val) {
    await nextTick();
    formState.value = props.record
      ? {
          code: props.record.code,
          id: props.record.id,
          name: props.record.name,
          remark: props.record.remark,
          sort: props.record.sort,
          status: props.record.status,
        }
      : {
          code: '',
          name: '',
          remark: '',
          sort: undefined,
          status: 1,
        };
  }
});

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const { id: recordId, ...writeFields } = formState.value;
    await (recordId ? updatePostApi({ ...writeFields, id: recordId }) : createPostApi(writeFields));
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editPost') : $t('system.texts.addPost')"
    @ok="handleOk"
  >
    <a-form ref="formRef" layout="vertical" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.postName')" name="name">
        <a-input v-model:value="formState.name" :placeholder="$t('system.texts.enterAPostName')" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.postCode')" name="code">
        <a-input v-model:value="formState.code" :placeholder="$t('system.texts.enterAPostCode')" />
      </a-form-item>

      <a-form-item :label="$t('system.texts.status')" name="status">
        <DictSelect
          v-model:value="formState.status"
          :placeholder="$t('system.texts.selectAStatus')"
          type="sys_common_status"
          value-type="number"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
      <ManualOrderInput v-model:value="formState.sort" />
    </a-form>
  </a-modal>
</template>
