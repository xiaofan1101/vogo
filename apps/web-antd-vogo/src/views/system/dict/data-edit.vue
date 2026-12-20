<script lang="ts" setup>
import type { DictDataApi } from '#/api/system/dict-data';

import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createDictDataApi, updateDictDataApi } from '#/api/system/dict-data';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import { invalidateDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'DictDataEdit' });

const props = defineProps<{
  dictType: string;
  record?: DictDataApi.Item;
  /** 内置字典的字典项只能改显示，值和状态固定 */
  valueLocked?: boolean;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<DictDataApi.EditParams>({
  dictType: '',
  label: '',
  value: '',
  cssClass: '',
  listClass: '',
  isDefault: false,
  sort: undefined,
  status: 1,
  remark: '',
});

const rules = computed(() => ({
  label: [{ message: $t('system.texts.enterADictionaryLabel'), required: true, trigger: 'blur' }],
  value: [{ message: $t('system.texts.enterADictionaryValue'), required: true, trigger: 'blur' }],
}));

watch(open, async (val) => {
  if (val) {
    await nextTick();
    formState.value = props.record
      ? {
          id: props.record.id,
          dictType: props.record.dictType,
          label: props.record.label,
          value: props.record.value,
          cssClass: props.record.cssClass,
          listClass: props.record.listClass,
          isDefault: props.record.isDefault,
          sort: props.record.sort,
          status: props.record.status,
          remark: props.record.remark,
        }
      : {
          dictType: props.dictType,
          label: '',
          value: '',
          cssClass: '',
          listClass: '',
          isDefault: false,
          sort: undefined,
          status: 1,
          remark: '',
        };
  }
});

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const { id: recordId, ...writeFields } = formState.value;
    await (recordId
      ? updateDictDataApi({ ...writeFields, id: recordId })
      : createDictDataApi(writeFields));
    invalidateDictOptions();
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editDictionaryEntry') : $t('system.texts.addDictionaryEntry')"
    @ok="handleOk"
    icon="lucide:book-open"
  >
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection>
        <a-form-item :label="$t('system.texts.dictionaryLabel')" name="label">
          <a-input
            v-model:value="formState.label"
            :placeholder="$t('system.texts.enterADictionaryLabel')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.dictionaryValue')" name="value">
          <a-input
            v-model:value="formState.value"
            :disabled="valueLocked"
            :placeholder="$t('system.texts.enterADictionaryValue')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.styleAttribute')" name="cssClass">
          <a-input
            v-model:value="formState.cssClass"
            :placeholder="$t('system.texts.enterAStyleAttribute')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.displayStyle')" name="listClass">
          <a-select
            v-model:value="formState.listClass"
            allow-clear
            :placeholder="$t('system.texts.selectADisplayStyle')"
          >
            <a-select-option value="default">{{ $t('system.texts.default') }}</a-select-option>
            <a-select-option value="success">{{ $t('system.texts.succeeded') }}</a-select-option>
            <a-select-option value="warning">{{ $t('system.texts.warning') }}</a-select-option>
            <a-select-option value="error">{{ $t('system.texts.error') }}</a-select-option>
            <a-select-option value="processing">{{
              $t('system.texts.processing')
            }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('system.texts.defaultStatus')" name="isDefault">
          <a-select v-model:value="formState.isDefault" :placeholder="$t('system.texts.select')">
            <a-select-option :value="true">{{ $t('system.texts.yes') }}</a-select-option>
            <a-select-option :value="false">{{ $t('system.texts.no') }}</a-select-option>
          </a-select>
        </a-form-item>

        <a-form-item :label="$t('system.texts.status')" name="status">
          <DictSelect
            v-model:value="formState.status"
            :disabled="valueLocked"
            :placeholder="$t('system.texts.selectAStatus')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item class="field-wide" :label="$t('system.texts.remarks')" name="remark">
          <a-textarea
            v-model:value="formState.remark"
            :maxlength="500"
            :rows="3"
            :placeholder="$t('system.texts.enterRemarks')"
          />
        </a-form-item>
        <ManualOrderInput v-model:value="formState.sort" />
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
