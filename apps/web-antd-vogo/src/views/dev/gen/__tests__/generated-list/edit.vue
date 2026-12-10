<!-- vogo:generated -->
<script lang="ts" setup>
import type { AdminRoleApi } from './api';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';

import { editAdminRoleApi, getAdminRoleDetailApi } from './api';

defineOptions({ name: 'AdminRoleEdit' });

const props = defineProps<{ recordId: null | string }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });

const loading = ref(false);
const formData = ref<AdminRoleApi.EditParams>({});
const formRef = ref();
// 每次打开弹窗加一：取数回来时弹窗已经换成别的记录，就丢弃这次结果，不能把上一条的数据和 id 填进来。
let openCount = 0;

// 写成 computed：切换语言后提示文字跟着更新。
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

watch(open, (val) => {
  if (!val) {
    return;
  }
  openCount += 1;
  loading.value = false;
  if (props.recordId) {
    loadRecord(props.recordId, openCount);
  } else {
    formData.value = {};
  }
});

// 编辑时按 id 取完整数据作初值：列表行只有进列表的字段，不在列表里的字段会是空的，保存时被提交成空值。
// 取数期间确定按钮处于加载状态；取不到就关闭弹窗，不能拿空表单提交（没有 id 会新增一条）。
async function loadRecord(id: string, opened: number) {
  formData.value = {};
  loading.value = true;
  try {
    const record = await getAdminRoleDetailApi(id);
    if (opened === openCount) {
      formData.value = record;
    }
  } catch {
    if (opened === openCount) {
      open.value = false;
    }
  } finally {
    if (opened === openCount) {
      loading.value = false;
    }
  }
}

async function handleSubmit() {
  try {
    await formRef.value?.validateFields();
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
  loading.value = true;
  try {
    await editAdminRoleApi(formData.value);
    message.success($t('ui.actionMessage.operationSuccess'));
    open.value = false;
    emit('success');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :title="
      recordId
        ? $t('ui.actionTitle.edit', [$t('gencheck.generated.admin_role.title')])
        : $t('ui.actionTitle.create', [$t('gencheck.generated.admin_role.title')])
    "
    :confirm-loading="loading"
    @ok="handleSubmit"
  >
    <a-form ref="formRef" :model="formData" :rules="rules" layout="vertical">
      <a-row :gutter="16">
        <a-col :span="12">
          <a-form-item :label="$t('gencheck.generated.admin_role.fields.name')" name="name">
            <a-input
              v-model:value="formData.name"
              :placeholder="
                $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.name')])
              "
            />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item :label="$t('gencheck.generated.admin_role.fields.code')" name="code">
            <a-input
              v-model:value="formData.code"
              :placeholder="
                $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.code')])
              "
            />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item :label="$t('gencheck.generated.admin_role.fields.sort')" name="sort">
            <a-input-number
              v-model:value="formData.sort"
              style="width: 100%"
              :placeholder="
                $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.sort')])
              "
            />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item :label="$t('gencheck.generated.admin_role.fields.remark')" name="remark">
            <a-textarea
              v-model:value="formData.remark"
              :placeholder="
                $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.remark')])
              "
              :rows="4"
            />
          </a-form-item>
        </a-col>
      </a-row>
    </a-form>
  </a-modal>
</template>
