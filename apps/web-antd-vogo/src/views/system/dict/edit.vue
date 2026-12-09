<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { type DictTypeApi, editDictTypeApi } from '#/api/system/dict-type';
import { invalidateDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';

import { dictTypeActions } from './dict-permissions';
import { DICT_TYPE_CODE_PATTERN, PLATFORM_DICT_TYPE_PREFIX } from './dict-type-code';
import { findOverriddenPlatformDict } from './platform-override';

defineOptions({ name: 'DictTypeEdit' });

const props = defineProps<{
  record?: DictTypeApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();
const actions = computed(() => dictTypeActions(props.record ?? {}));
const userStore = useUserStore();
const isPlatformTenant = computed(() => userStore.userInfo?.tenantId === 'default');

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<DictTypeApi.EditParams>({
  name: '',
  type: '',
  sort: 0,
  status: 1,
  remark: '',
});

// 新建与平台同编码的字典会覆盖平台字典，租户看到的选项改为自己的。按输入的编码查询，不依赖列表当前页。
const OVERRIDE_LOOKUP_DELAY_MS = 300;
const overriddenPlatform = ref<null | { name: string }>(null);
let overrideLookup = 0;
watch(
  () => [open.value, props.record, formState.value.type] as const,
  ([isOpen, record, type]) => {
    const lookup = ++overrideLookup;
    overriddenPlatform.value = null;
    if (!isOpen || record || isPlatformTenant.value) return;
    setTimeout(async () => {
      if (lookup !== overrideLookup) return;
      const platform = await findOverriddenPlatformDict(type);
      if (lookup === overrideLookup) overriddenPlatform.value = platform;
    }, OVERRIDE_LOOKUP_DELAY_MS);
  },
);

const rules = computed(() => ({
  name: [{ message: $t('system.texts.enterADictionaryName'), required: true, trigger: 'blur' }],
  type: [
    { message: $t('system.texts.enterADictionaryType'), required: true, trigger: 'blur' },
    {
      message: $t('system.texts.dictionaryTypeCodeRule'),
      pattern: DICT_TYPE_CODE_PATTERN,
      trigger: 'blur',
    },
    // 平台前缀的编码只给平台字典用，租户不能新建。
    ...(isPlatformTenant.value
      ? []
      : [
          {
            message: $t('system.texts.reservedPlatformDictionaryCode', {
              prefix: PLATFORM_DICT_TYPE_PREFIX,
            }),
            pattern: new RegExp(`^(?!${PLATFORM_DICT_TYPE_PREFIX})`),
            trigger: 'change',
          },
        ]),
  ],
}));

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        name: props.record.name,
        type: props.record.type,
        remark: props.record.remark,
        sort: props.record.sort,
        status: props.record.status,
      };
    } else {
      formState.value = {
        name: '',
        type: '',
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
    await editDictTypeApi(formState.value);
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
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editDictionaryType') : $t('system.texts.addDictionaryType')"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.dictionaryName')" name="name">
        <a-input
          v-model:value="formState.name"
          :placeholder="$t('system.texts.enterADictionaryName')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.dictionaryType')" name="type">
        <a-input
          v-model:value="formState.type"
          :disabled="!actions.editCode"
          :placeholder="$t('system.texts.enterADictionaryType')"
        />
        <a-alert
          v-if="overriddenPlatform"
          class="mt-2"
          :message="
            $t('system.texts.overridePlatformDictionary', { name: overriddenPlatform.name })
          "
          show-icon
          type="warning"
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
        <a-select
          v-model:value="formState.status"
          :disabled="!actions.toggle"
          :placeholder="$t('system.texts.selectAStatus')"
        >
          <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :maxlength="500"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
