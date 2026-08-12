<script lang="ts" setup>
import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { type JobCenterApi, saveExecutorGroupApi } from '#/api/job-center';
import { $t } from '#/locales';

defineOptions({ name: 'TaskExecutorGroupEditorDrawer' });

const props = defineProps<{ group?: JobCenterApi.ExecutorGroup }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { hasAccessByCodes } = useAccess();
const canManageScripts = computed(() => hasAccessByCodes(['job-center:job:script']));

const formRef = ref();
const saving = ref(false);

function defaultForm(): JobCenterApi.ExecutorGroupSaveParams {
  return {
    blockStrategy: 'serial',
    code: '',
    description: '',
    enabled: true,
    maxConcurrency: 10,
    name: '',
    routeStrategy: 'round_robin',
    trustedExecution: false,
  };
}

const formState = ref<JobCenterApi.ExecutorGroupSaveParams>(defaultForm());
const trustedExecutionEnableLocked = computed(
  () => !canManageScripts.value && !formState.value.trustedExecution,
);
const trustedExecutionPermissionMissing = computed(
  () => !canManageScripts.value && formState.value.trustedExecution,
);

watch(
  () => [open.value, props.group] as const,
  ([isOpen, group]) => {
    if (!isOpen) return;
    formState.value = group
      ? {
          blockStrategy: group.blockStrategy,
          code: group.code,
          description: group.description,
          enabled: group.status === 'enabled',
          id: group.id,
          maxConcurrency: group.maxConcurrency,
          name: group.name,
          routeStrategy: group.routeStrategy,
          trustedExecution: group.trustedExecution,
        }
      : defaultForm();
  },
);

async function submit() {
  try {
    await formRef.value?.validateFields();
    if (trustedExecutionPermissionMissing.value) {
      message.warning($t('task-center.validation.trustedExecutionPermission'));
      return;
    }
    saving.value = true;
    await saveExecutorGroupApi(formState.value);
    message.success($t('task-center.executorGroups.saved'));
    open.value = false;
    emit('success');
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <a-drawer
    v-model:open="open"
    :destroy-on-close="true"
    :title="group ? $t('task-center.executorGroups.edit') : $t('task-center.executorGroups.add')"
    width="min(640px, 96vw)"
  >
    <a-form ref="formRef" :label-col="{ span: 7 }" :model="formState">
      <a-form-item
        :label="$t('task-center.executorGroups.name')"
        name="name"
        :rules="[{ required: true, message: $t('task-center.validation.groupName') }]"
      >
        <a-input v-model:value="formState.name" />
      </a-form-item>
      <a-form-item
        :label="$t('task-center.executorGroups.code')"
        name="code"
        :rules="[{ required: true, message: $t('task-center.validation.groupCode') }]"
      >
        <a-input v-model:value="formState.code" :disabled="Boolean(group)" />
      </a-form-item>
      <a-form-item :label="$t('task-center.executorGroups.description')">
        <a-textarea v-model:value="formState.description" :rows="3" />
      </a-form-item>
      <a-form-item :label="$t('task-center.jobs.routeStrategy')">
        <a-select
          v-model:value="formState.routeStrategy"
          :options="
            [
              'first',
              'last',
              'round_robin',
              'random',
              'consistent_hash',
              'lfu',
              'lru',
              'failover',
              'busyover',
              'sharding_broadcast',
            ].map((value) => ({ label: $t(`task-center.options.route.${value}`), value }))
          "
        />
      </a-form-item>
      <a-form-item :label="$t('task-center.jobs.blockStrategy')">
        <a-select
          v-model:value="formState.blockStrategy"
          :options="
            ['serial', 'discard_later', 'cover_early'].map((value) => ({
              label: $t(`task-center.options.block.${value}`),
              value,
            }))
          "
        />
      </a-form-item>
      <a-form-item :label="$t('task-center.jobs.maxConcurrency')">
        <a-input-number v-model:value="formState.maxConcurrency" :max="100000" :min="1" />
      </a-form-item>
      <a-form-item :label="$t('task-center.executorGroups.trustedExecution')">
        <a-switch
          v-model:checked="formState.trustedExecution"
          :disabled="trustedExecutionEnableLocked"
        />
        <a-alert
          v-if="trustedExecutionPermissionMissing"
          class="mt-3"
          :message="$t('task-center.executorGroups.trustedExecutionPermissionWarning')"
          show-icon
          type="error"
        />
        <a-alert
          v-else-if="formState.trustedExecution"
          class="mt-3"
          :message="$t('task-center.executorGroups.trustedExecutionWarning')"
          show-icon
          type="warning"
        />
      </a-form-item>
      <a-form-item :label="$t('task-center.common.status')">
        <a-switch v-model:checked="formState.enabled" />
      </a-form-item>
    </a-form>

    <template #footer>
      <div class="text-right">
        <a-space>
          <a-button @click="open = false">{{ $t('task-center.common.cancel') }}</a-button>
          <a-button
            :disabled="trustedExecutionPermissionMissing"
            :loading="saving"
            type="primary"
            @click="submit"
          >
            {{ $t('task-center.common.confirm') }}
          </a-button>
        </a-space>
      </div>
    </template>
  </a-drawer>
</template>
