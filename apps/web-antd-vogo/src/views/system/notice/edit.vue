<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { editNoticeApi, type NoticeApi } from '#/api/system/notice';
import { getUserListApi, type UserApi } from '#/api/system/user';
import { $t } from '#/locales';

defineOptions({ name: 'NoticeEdit' });

const props = defineProps<{
  record?: NoticeApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const userOptions = ref<{ label: string; value: string }[]>([]);
const formState = ref<NoticeApi.EditParams>({
  title: '',
  content: '',
  type: 1,
  targetType: 'all',
  targetIds: [],
  status: 1,
  sort: 0,
  remark: '',
});

const rules = computed(() => ({
  title: [{ message: $t('system.texts.enterATitle'), required: true, trigger: 'blur' }],
  content: [{ message: $t('system.texts.enterContent'), required: true, trigger: 'blur' }],
}));

watch(open, async (val) => {
  if (val) {
    const users = await getUserListApi({ page: 1, pageSize: 100, status: 1 });
    userOptions.value = users.items.map((user: UserApi.Item) => ({
      label: `${user.realName || user.username} (${user.username})`,
      value: user.id,
    }));
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        title: props.record.title,
        content: props.record.content,
        type: props.record.type,
        targetType: props.record.targetType,
        targetIds: props.record.targetIds || [],
        status: props.record.status,
        sort: props.record.sort,
        remark: props.record.remark,
      };
    } else {
      formState.value = {
        title: '',
        content: '',
        type: 1,
        targetType: 'all',
        targetIds: [],
        status: 1,
        sort: 0,
        remark: '',
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editNoticeApi(formState.value);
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
    :title="record ? $t('system.texts.editAnnouncement') : $t('system.texts.addAnnouncement')"
    width="600px"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.title')" name="title">
        <a-input v-model:value="formState.title" :placeholder="$t('system.texts.enterATitle')" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.type')" name="type">
        <a-select v-model:value="formState.type" :placeholder="$t('system.texts.selectAType')">
          <a-select-option :value="1">{{ $t('system.texts.notice') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.announcement') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.content')" name="content">
        <a-textarea
          v-model:value="formState.content"
          :rows="6"
          :placeholder="$t('system.texts.enterContent')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.recipientScope')" name="targetType">
        <a-segmented
          v-model:value="formState.targetType"
          :options="[
            { label: $t('system.texts.allUsers'), value: 'all' },
            { label: $t('system.texts.selectedUsers'), value: 'users' },
          ]"
        />
      </a-form-item>
      <a-form-item
        v-if="formState.targetType === 'users'"
        :label="$t('system.texts.recipients')"
        name="targetIds"
      >
        <a-select
          v-model:value="formState.targetIds"
          :options="userOptions"
          mode="multiple"
          option-filter-prop="label"
          :placeholder="$t('system.texts.selectRecipients')"
          show-search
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
