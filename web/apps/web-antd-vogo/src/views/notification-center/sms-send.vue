<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { SmsSendContent } from './sms-request-ids';

import type { SmsApi } from '#/api/notification-center/sms';

import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { previewSmsApi, sendSmsApi } from '#/api/notification-center/sms';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { createSmsRequestIds } from './sms-request-ids';

defineOptions({ name: 'SmsSend' });

const props = defineProps<{ template?: SmsApi.TemplateItem }>();
const open = defineModel<boolean>('open', { default: false });

const formRef = ref<FormInstance>();
const form = reactive({ phone: '', variables: {} as Record<string, string> });
const variableNames = ref<string[]>([]);
const preview = ref('');
const loading = ref(false);
const requestIds = createSmsRequestIds();

const phoneRules = computed(() => [
  { message: $t('operations.sms.phoneRequired'), required: true, whitespace: true },
]);
const variableRules = (name: string) => [
  { message: $t('operations.sms.variableRequired', { name }), required: true, whitespace: true },
];

/** 已填写的变量；没填的不传，预览里由后端显示成 [变量名]。 */
function filledVariables() {
  return Object.fromEntries(
    variableNames.value
      .map((name) => [name, form.variables[name] ?? ''] as const)
      .filter(([, value]) => value.trim() !== ''),
  );
}

let openCount = 0;
watch(open, async (value) => {
  const current = ++openCount;
  if (!value || !props.template) return;
  Object.assign(form, { phone: '', variables: {} });
  variableNames.value = [];
  preview.value = '';
  requestIds.reopen();
  loading.value = true;
  try {
    const data = await previewSmsApi(props.template.id, {});
    if (current !== openCount) return;
    variableNames.value = data.variables;
    preview.value = data.content;
  } catch {
    // 请求层已提示；不知道有哪些变量就没法填，关掉弹窗。
    if (current === openCount) open.value = false;
  } finally {
    if (current === openCount) loading.value = false;
  }
});

async function previewMessage() {
  if (!props.template) return;
  const current = openCount;
  const data = await previewSmsApi(props.template.id, filledVariables());
  if (current === openCount) preview.value = data.content;
}

/** 请求报错时没有拿到结果（校验没过，或网络中断），请求标识留着，内容不变时下次沿用。 */
async function requestSend(content: SmsSendContent): Promise<SmsApi.SendStatus> {
  const { status } = await sendSmsApi(
    content.templateId,
    requestIds.next(content),
    content.phone,
    content.variables,
  );
  requestIds.record(content, status);
  return status;
}

const { modalProps, submit, submitting } = useModalSubmit(
  open,
  async (close) => {
    if (loading.value || !props.template || !(await validateEditorForm(formRef.value))) return;
    const status = await requestSend({
      phone: form.phone.trim(),
      templateId: props.template.id,
      variables: filledVariables(),
    });
    if (status === 'sent') {
      message.success($t('operations.sms.sendSucceeded'));
      close();
    } else if (status === 'failed') {
      message.error($t('operations.sms.sendFailed'));
    } else {
      const text = $t(`operations.sms.statuses.${status}`);
      message.warning($t('operations.sms.sendUnconfirmed', { status: text }));
    }
  },
  () => props.template?.id,
);
</script>

<template>
  <a-modal
    v-model:open="open"
    centered
    v-bind="modalProps"
    :ok-button-props="{ disabled: loading }"
    :ok-text="$t('operations.sms.send')"
    :title="$t('operations.sms.previewSend')"
    @ok="submit"
  >
    <a-spin :spinning="loading">
      <a-form ref="formRef" :disabled="submitting" layout="vertical" :model="form">
        <a-form-item :label="$t('operations.sms.phone')" name="phone" :rules="phoneRules">
          <a-input v-model:value="form.phone" />
        </a-form-item>
        <a-form-item
          v-for="name in variableNames"
          :key="name"
          :label="name"
          :name="['variables', name]"
          :rules="variableRules(name)"
        >
          <a-input v-model:value="form.variables[name]" />
        </a-form-item>
        <a-button v-if="variableNames.length > 0" class="mb-3" @click="previewMessage">
          {{ $t('operations.common.preview') }}
        </a-button>
        <a-alert v-if="preview" :message="preview" type="info" />
      </a-form>
    </a-spin>
  </a-modal>
</template>
