<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { editPostApi, type PostApi } from '#/api/system/post';
import { $t } from '#/locales';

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
  sort: 0,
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
    if (props.record) {
      formState.value = {
        code: props.record.code,
        id: props.record.id,
        name: props.record.name,
        remark: props.record.remark,
        sort: props.record.sort,
        status: props.record.status,
      };
    } else {
      formState.value = {
        code: '',
        name: '',
        remark: '',
        sort: 0,
        status: 1,
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
  try {
    confirmLoading.value = true;
    await editPostApi(formState.value);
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
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editPost') : $t('system.texts.addPost')"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.postName')" name="name">
        <a-input v-model:value="formState.name" :placeholder="$t('system.texts.enterAPostName')" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.postCode')" name="code">
        <a-input v-model:value="formState.code" :placeholder="$t('system.texts.enterAPostCode')" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.sortOrder')" name="sort">
        <a-input-number
          v-model:value="formState.sort"
          :min="0"
          :placeholder="$t('system.texts.enterASortOrder')"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.status')" name="status">
        <a-select v-model:value="formState.status" :placeholder="$t('system.texts.selectAStatus')">
          <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
