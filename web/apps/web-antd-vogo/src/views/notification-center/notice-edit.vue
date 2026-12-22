<script lang="ts" setup>
import type {
  MessageTemplate,
  NotificationChannelOption,
  NotificationTemplate,
} from '#/api/notification-center';
import type { NoticeApi } from '#/api/notification-center/notice';

import { computed, nextTick, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  getMessageTemplatesApi,
  getNotificationChannelOptionsApi,
  getNotificationTemplatesApi,
} from '#/api/notification-center';
import { createNoticeApi, updateNoticeApi } from '#/api/notification-center/notice';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { referenceOptionsResolver } from '#/composables/use-reference-labels';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';
import { validateEditorForm } from '#/utils/validate-editor-form';
import { searchNoticeUsers } from '#/views/notification-center/notice-users';
import TemplatePreview from '#/views/notification-center/template-preview.vue';

defineOptions({ name: 'NoticeEdit' });

const props = defineProps<{
  record?: NoticeApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const { hasAccessByCodes } = useAccess();
const canSendExternal = computed(() => hasAccessByCodes(['notification:send']));
// 启用会发布并投递公告，与列表的启停开关一样要求“启停通知公告”权限；没有权限时新建为停用，状态不可改。
const canChangeStatus = computed(() => hasAccessByCodes(['system:notice:status']));
const messageTemplates = ref<MessageTemplate[]>([]);
const selectedTemplate = ref<MessageTemplate>();
const templatePreviewOpen = ref(false);
const canUseTemplates = computed(() =>
  hasAccessByCodes(['notification:template:list', 'notification:send']),
);
async function loadMessageTemplates(keyword = '') {
  const data = await getMessageTemplatesApi({ keyword, status: 1, page: 1, pageSize: 100 });
  messageTemplates.value = data.items;
}
function applyTemplate(value: {
  channels: MessageTemplate['channels'];
  content: string;
  title: string;
}) {
  formState.value.title = value.title;
  formState.value.content = value.content;
  if (canSendExternal.value && formState.value.deliverySettings)
    formState.value.deliverySettings.channels = [...value.channels];
}
const channelOptions = ref<NotificationChannelOption[]>([]);
// 勾选的企业聊天软件渠道会发到的群、地址和私信。
const botDestinations = computed(() =>
  channelOptions.value
    .filter(
      (item) =>
        formState.value.deliverySettings?.channels.includes(item.channel) &&
        ((item.targets?.length ?? 0) > 0 || item.privateMessage),
    )
    .map((item) => ({
      channel: item.channel,
      text: $t('notification-center.willSendTo', {
        channel: $t(`notification-center.${item.channel}`),
        targets: joinList([
          ...(item.targets ?? []),
          ...(item.privateMessage ? [$t('notification-center.privateToRecipients')] : []),
        ]),
      }),
    })),
);
const templates = ref<NotificationTemplate[]>([]);
const templateFields = computed(
  () =>
    templates.value.find((item) => item.id === formState.value.deliverySettings?.smsTemplateId)
      ?.variables || [],
);
const confirmLoading = ref(false);
const formRef = ref();
// 接收用户先列前 100 个，输入关键字再到后端搜（按用户名和姓名，见 searchNoticeUsers）。
const userSearch = useRemoteOptions(
  searchNoticeUsers(),
  referenceOptionsResolver('admin_user', (item) => {
    const username = item.fields.username || item.id;
    return `${item.fields.real_name || username} (${username})`;
  }),
);
const userOptions = computed(() => userSearch.optionsWith(formState.value.targetIds ?? []));
const formState = ref<NoticeApi.EditParams>({
  title: '',
  content: '',
  type: 1,
  targetType: 'all',
  targetIds: [],
  status: canChangeStatus.value ? 1 : 2,
  remark: '',
  deliverySettings: { channels: ['inbox'], smsVariables: {} },
});

const rules = computed(() => ({
  title: [{ message: $t('system.texts.enterATitle'), required: true, trigger: 'blur' }],
  content: [{ message: $t('system.texts.enterContent'), required: true, trigger: 'blur' }],
}));

function noticeFormState(record?: NoticeApi.Item): NoticeApi.EditParams {
  if (!record) {
    return {
      title: '',
      content: '',
      type: 1,
      targetType: 'all',
      targetIds: [],
      status: canChangeStatus.value ? 1 : 2,
      remark: '',
      deliverySettings: { channels: ['inbox'], smsVariables: {} },
    };
  }
  return {
    id: record.id,
    title: record.title,
    content: record.content,
    type: record.type,
    targetType: record.targetType,
    targetIds: record.targetIds || [],
    status: record.status,
    remark: record.remark,
    deliverySettings: record.deliverySettings
      ? {
          ...record.deliverySettings,
          channels: record.deliverySettings.channels?.length
            ? record.deliverySettings.channels
            : ['inbox'],
          smsVariables: { ...record.deliverySettings.smsVariables },
        }
      : { channels: ['inbox'], smsVariables: {} },
  };
}

const canListUsers = computed(() => hasAccessByCodes(['system:user:list']));

watch(open, async (val) => {
  if (!val) return;
  // 先按当前记录重置表单再加载选项：选项加载失败（例如没有用户列表权限）时不能保留上一次的内容，
  // 否则「编辑」会不带 id 保存成一条新公告。
  formState.value = noticeFormState(props.record);
  await nextTick();
  if (canListUsers.value) {
    await userSearch.search();
    await userSearch.resolve(formState.value.targetIds ?? []);
  }
  if (canUseTemplates.value) await loadMessageTemplates();
  if (canSendExternal.value) {
    const templateData = await getNotificationTemplatesApi();
    templates.value = templateData.items;
    const channelData = await getNotificationChannelOptionsApi();
    channelOptions.value = channelData.items;
  }
});

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const payload = { ...formState.value };
    if (!canSendExternal.value) delete payload.deliverySettings;
    const { id: recordId, ...writeFields } = payload;
    await (recordId
      ? updateNoticeApi({ ...writeFields, id: recordId })
      : createNoticeApi(writeFields));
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
    :title="record ? $t('system.texts.editAnnouncement') : $t('system.texts.addAnnouncement')"
    @ok="handleOk"
    icon="lucide:megaphone"
  >
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection :title="$t('formLayout.basic')" icon="lucide:file-text">
        <a-form-item
          class="field-wide"
          v-if="canUseTemplates && !record"
          :label="$t('notification-center.useTemplate')"
        >
          <a-select
            show-search
            :filter-option="false"
            :value="undefined"
            :placeholder="$t('notification-center.selectMessageTemplate')"
            :options="messageTemplates.map((item) => ({ value: item.id, label: item.name }))"
            @search="loadMessageTemplates"
            @change="
              (id: string) => {
                selectedTemplate = messageTemplates.find((item) => item.id === id);
                templatePreviewOpen = true;
              }
            "
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.title')" name="title">
          <a-input v-model:value="formState.title" :placeholder="$t('system.texts.enterATitle')" />
        </a-form-item>
        <a-form-item :label="$t('system.texts.type')" name="type">
          <a-select v-model:value="formState.type" :placeholder="$t('system.texts.selectAType')">
            <a-select-option :value="1">{{ $t('system.texts.notice') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.announcement') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item class="field-wide" :label="$t('system.texts.content')" name="content">
          <a-textarea
            v-model:value="formState.content"
            :rows="6"
            :placeholder="$t('system.texts.enterContent')"
          />
        </a-form-item>
      </FormSection>
      <FormSection :title="$t('formLayout.delivery')" icon="lucide:send">
        <template v-if="canSendExternal && formState.deliverySettings">
          <a-form-item class="field-wide" :label="$t('notification-center.deliveryChannels')">
            <a-checkbox-group
              v-model:value="formState.deliverySettings.channels"
              :options="
                channelOptions.map((item) => ({
                  value: item.channel,
                  label: [
                    $t(`notification-center.${item.channel}`),
                    item.targetName,
                    item.status === 1 ? '' : $t('notification-center.disabled'),
                  ]
                    .filter(Boolean)
                    .join(' · '),
                  disabled:
                    item.channel === 'inbox' ||
                    (item.status !== 1 &&
                      !formState.deliverySettings?.channels.includes(item.channel)),
                }))
              "
            />
            <p class="mt-2 text-xs text-muted-foreground">
              {{ $t('notification-center.deliverySettingsHint') }}
            </p>
            <!-- 企业聊天软件按渠道配置全部发出，发布前写明会发到哪些地方。 -->
            <p
              v-for="item in botDestinations"
              :key="item.channel"
              class="mb-0 mt-1 text-xs text-muted-foreground"
              data-test="bot-destinations"
            >
              {{ item.text }}
            </p>
          </a-form-item>
          <template v-if="formState.deliverySettings.channels.includes('sms')">
            <a-form-item class="field-wide" :label="$t('notification-center.smsTemplate')" required>
              <a-select
                v-model:value="formState.deliverySettings.smsTemplateId"
                show-search
                :filter-option="false"
                :placeholder="$t('notification-center.selectTemplate')"
                :options="templates.map((item) => ({ value: item.id, label: item.name }))"
                @search="
                  async (value: string) =>
                    (templates = (await getNotificationTemplatesApi(value)).items)
                "
                @change="
                  () => {
                    if (formState.deliverySettings) formState.deliverySettings.smsVariables = {};
                  }
                "
              />
            </a-form-item>
            <a-form-item v-for="field in templateFields" :key="field" :label="field" required>
              <a-input
                v-model:value="formState.deliverySettings.smsVariables[field]"
                :maxlength="512"
              />
            </a-form-item>
          </template>
        </template>
        <a-form-item
          class="field-wide"
          :label="$t('system.texts.recipientScope')"
          name="targetType"
        >
          <a-segmented
            v-model:value="formState.targetType"
            :options="[
              { label: $t('system.texts.allUsers'), value: 'all' },
              { label: $t('system.texts.selectedUsers'), value: 'users' },
            ]"
          />
        </a-form-item>
        <a-form-item
          class="field-wide"
          v-if="formState.targetType === 'users'"
          :label="$t('system.texts.recipients')"
          name="targetIds"
        >
          <a-select
            v-model:value="formState.targetIds"
            :filter-option="false"
            :loading="userSearch.loading.value"
            :options="userOptions"
            mode="multiple"
            :placeholder="$t('system.texts.selectRecipients')"
            show-search
            @search="userSearch.search"
          />
        </a-form-item>
      </FormSection>
      <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
        <a-form-item :label="$t('system.texts.status')" name="status">
          <DictSelect
            v-model:value="formState.status"
            :disabled="!canChangeStatus"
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
      </FormSection>
    </a-form>
  </FormDrawer>
  <TemplatePreview
    v-model:open="templatePreviewOpen"
    :template="selectedTemplate"
    allow-apply
    @apply="applyTemplate"
  />
</template>
