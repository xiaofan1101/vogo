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
import {
  createNoticeApi,
  previewNoticePublishApi,
  updateNoticeApi,
} from '#/api/notification-center/notice';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';
import { validateEditorForm } from '#/utils/validate-editor-form';
import TemplatePreview from '#/views/notification-center/template-preview.vue';

import NoticeRecipients from './notice-recipients.vue';
import { confirmNoticeSend } from './notice-send-confirm';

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
const NOTICE_ENABLED = 1;
const NOTICE_DISABLED = 2;
const fieldAccess = useFieldAccess();
/** 发布过的公告只保存修改，启停在列表里操作；没发布过的是草稿。 */
const isPublished = computed(
  () => !!props.record && (!!props.record.publishedAt || props.record.status === NOTICE_ENABLED),
);
// 发布会群发，与列表的启停开关一样要求“启停通知公告”权限；没有权限的人只能存草稿。
const canPublish = computed(
  () =>
    !isPublished.value &&
    hasAccessByCodes(['system:notice:status']) &&
    fieldAccess.canEdit('status'),
);
const okText = computed(() => {
  if (canPublish.value) return $t('notification-center.publish');
  return isPublished.value ? undefined : $t('notification-center.saveDraft');
});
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
const formState = ref<NoticeApi.EditParams>({
  title: '',
  content: '',
  type: 1,
  targetType: 'all',
  targetIds: [],
  status: NOTICE_DISABLED,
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
      status: NOTICE_DISABLED,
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

watch(open, async (val) => {
  if (!val) return;
  // 先按当前记录重置表单再加载选项：选项加载失败（例如没有用户列表权限）时不能保留上一次的内容，
  // 否则「编辑」会不带 id 保存成一条新公告。
  formState.value = noticeFormState(props.record);
  await nextTick();
  if (canUseTemplates.value) await loadMessageTemplates();
  if (canSendExternal.value) {
    const templateData = await getNotificationTemplatesApi();
    templates.value = templateData.items;
    const channelData = await getNotificationChannelOptionsApi();
    channelOptions.value = channelData.items;
  }
});

async function save(status: number) {
  const { id: recordId, ...fields } = formState.value;
  const payload = { ...fields, status };
  if (!canSendExternal.value) delete payload.deliverySettings;
  confirmLoading.value = true;
  try {
    await (recordId ? updateNoticeApi({ ...payload, id: recordId }) : createNoticeApi(payload));
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}

async function handleSave(status: number) {
  if (await validateEditorForm(formRef.value)) await save(status);
}

/** 发布前先由后端算好接收人数和发送量，确认后才保存并发布；取消时留在表单里。 */
async function handlePublish() {
  if (!(await validateEditorForm(formRef.value))) return;
  const { deliverySettings, id, targetIds, targetType, title } = formState.value;
  confirmLoading.value = true;
  try {
    const preview = await previewNoticePublishApi({
      id,
      targetIds,
      targetType,
      ...(canSendExternal.value ? { deliverySettings } : {}),
    });
    await confirmNoticeSend('publish', title, preview, () => save(NOTICE_ENABLED));
  } finally {
    confirmLoading.value = false;
  }
}

async function handleOk() {
  if (canPublish.value) return handlePublish();
  await handleSave(isPublished.value ? (props.record?.status ?? NOTICE_DISABLED) : NOTICE_DISABLED);
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :ok-text="okText"
    :title="record ? $t('system.texts.editAnnouncement') : $t('system.texts.addAnnouncement')"
    @ok="handleOk"
    icon="lucide:megaphone"
  >
    <template v-if="canPublish" #secondary-action>
      <a-button
        class="min-w-24"
        data-test="save-draft"
        :disabled="confirmLoading"
        @click="handleSave(NOTICE_DISABLED)"
      >
        {{ $t('notification-center.saveDraft') }}
      </a-button>
    </template>
    <a-alert
      v-if="isPublished"
      class="mb-4"
      type="info"
      show-icon
      :message="$t('notification-center.publishedEditHint')"
    />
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
        <NoticeRecipients
          v-model:target-type="formState.targetType"
          v-model:target-ids="formState.targetIds"
        />
      </FormSection>
      <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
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
