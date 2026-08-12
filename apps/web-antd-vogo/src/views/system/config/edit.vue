<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { type ConfigApi, editConfigApi } from '#/api/system/config';
import { $t } from '#/locales';

defineOptions({ name: 'ConfigEdit' });

const props = defineProps<{
  record?: ConfigApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<ConfigApi.EditParams>({
  groupName: '',
  name: '',
  key: '',
  value: '',
  type: '',
  sort: 0,
  status: 1,
  remark: '',
});

const rules = computed(() => ({
  groupName: [{ message: $t('system.texts.enterAGroupName'), required: true, trigger: 'blur' }],
  key: [{ message: $t('system.texts.enterAConfigurationKey'), required: true, trigger: 'blur' }],
  name: [{ message: $t('system.texts.enterAConfigurationName'), required: true, trigger: 'blur' }],
  value: [
    { message: $t('system.texts.enterAConfigurationValue'), required: true, trigger: 'blur' },
  ],
}));

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        groupName: props.record.groupName,
        name: props.record.name,
        key: props.record.key,
        value: props.record.value,
        type: props.record.type,
        sort: props.record.sort,
        status: props.record.status,
        remark: props.record.remark,
      };
    } else {
      formState.value = {
        groupName: '',
        name: '',
        key: '',
        value: '',
        type: '',
        sort: 0,
        status: 1,
        remark: '',
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editConfigApi(formState.value);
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
    :title="record ? $t('system.texts.editConfiguration') : $t('system.texts.addConfiguration')"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.groupName')" name="groupName">
        <a-input
          v-model:value="formState.groupName"
          :placeholder="$t('system.texts.enterAGroupName')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.configurationName')" name="name">
        <a-input
          v-model:value="formState.name"
          :placeholder="$t('system.texts.enterAConfigurationName')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.configurationKey')" name="key">
        <a-input
          v-model:value="formState.key"
          :placeholder="$t('system.texts.enterAConfigurationKey')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.configurationValue')" name="value">
        <a-textarea
          v-model:value="formState.value"
          :rows="3"
          :placeholder="$t('system.texts.enterAConfigurationValue')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.configurationType')" name="type">
        <a-input
          v-model:value="formState.type"
          :placeholder="$t('system.texts.enterAConfigurationType')"
        />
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
          <a-select-option :value="0">{{ $t('system.texts.disabled') }}</a-select-option>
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
