<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { publishConfigApi } from '#/api/config-center';
import { $t } from '#/locales';
defineOptions({ name: 'ConfigPublishDialog' });
const props = defineProps<{
  namespace?: ConfigCenterApi.Namespace;
  requireApproval?: boolean;
  reload: () => Promise<void>;
}>();
const saving = ref(false);
const publishOpen = ref(false);

const publishForm = reactive({
  comment: '',
  ips: '',
  labelKey: '',
  labelValues: '',
  releaseType: 'normal',
  title: '',
});

async function handlePublish() {
  if (!props.namespace) return;
  const labels: Record<string, string[]> = {};
  if (publishForm.labelKey.trim())
    labels[publishForm.labelKey.trim()] = publishForm.labelValues
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
  saving.value = true;
  try {
    const result = await publishConfigApi({
      comment: publishForm.comment,
      expectedDraftVersion: props.namespace.draftVersion,
      grayRule: {
        ips: publishForm.ips
          .split(/[\n,]/)
          .map((item) => item.trim())
          .filter(Boolean),
        labels,
      },
      namespaceId: props.namespace.id,
      releaseType: publishForm.releaseType,
      title: publishForm.title,
    });
    message.success(
      result.status === 'pending'
        ? $t('config-center.config.submittedForApproval')
        : $t('config-center.config.publishSuccess'),
    );
    publishOpen.value = false;
    await props.reload();
  } finally {
    saving.value = false;
  }
}

defineExpose({
  open: () => {
    publishOpen.value = true;
  },
});
</script>
<template>
  <a-modal
    v-model:open="publishOpen"
    :confirm-loading="saving"
    :title="$t('config-center.config.publishConfiguration')"
    @ok="handlePublish"
  >
    <a-form layout="vertical">
      <a-form-item :label="$t('config-center.config.releaseTitle')" required>
        <a-input v-model:value="publishForm.title" :maxlength="128" />
      </a-form-item>
      <a-form-item :label="$t('config-center.config.releaseMethod')">
        <a-radio-group v-model:value="publishForm.releaseType" option-type="button">
          <a-radio-button value="normal">
            {{ $t('config-center.config.fullRelease') }}
          </a-radio-button>
          <a-radio-button
            :disabled="!namespace?.currentReleaseId || namespace?.currentReleaseId === '0'"
            value="gray"
          >
            {{ $t('config-center.config.grayRelease') }}
          </a-radio-button>
        </a-radio-group>
      </a-form-item>
      <template v-if="publishForm.releaseType === 'gray'">
        <a-form-item :label="$t('config-center.common.clientIp')">
          <a-textarea
            v-model:value="publishForm.ips"
            :rows="3"
            :placeholder="$t('config-center.config.clientIpPlaceholder')"
          />
        </a-form-item>
        <div class="form-grid">
          <a-form-item :label="$t('config-center.config.labelName')">
            <a-input
              v-model:value="publishForm.labelKey"
              :placeholder="$t('config-center.config.labelNamePlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('config-center.config.labelValue')">
            <a-input
              v-model:value="publishForm.labelValues"
              :placeholder="$t('config-center.config.labelValuesPlaceholder')"
            />
          </a-form-item>
        </div>
      </template>
      <a-form-item :label="$t('config-center.releases.releaseNotes')">
        <a-textarea v-model:value="publishForm.comment" :maxlength="1000" :rows="3" show-count />
      </a-form-item>
      <a-alert
        v-if="requireApproval"
        show-icon
        type="warning"
        :message="$t('config-center.config.approvalRequiredTip')"
      />
    </a-form>
  </a-modal>
</template>
<style scoped src="./form-layout.css"></style>
