<script lang="ts" setup>
import type { ProfilingApi } from '#/api/profiling';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { collectProfilingApi, getProfilingTargetsApi } from '#/api/profiling';
import { joinList } from '#/utils/list-text';

import { DEFAULT_PROFILE_TYPES, isTimed, PROFILE_TYPES, profileTypeLabel, t } from './options';

defineOptions({ name: 'ProfilingCollectDialog' });

const props = defineProps<{ scope: ProfilingApi.Scope }>();
const emit = defineEmits<{ collected: [] }>();

const visible = defineModel<boolean>('open', { default: false });
const loading = ref(false);
const submitting = ref(false);
const targets = ref<ProfilingApi.Target[]>([]);
const limits = ref({ max: 120, min: 5 });
const targetId = ref<string>();
const profileTypes = ref<ProfilingApi.ProfileType[]>([...DEFAULT_PROFILE_TYPES]);
const seconds = ref(30);

const targetOptions = computed(() =>
  targets.value.map((target) => ({
    disabled: !target.online,
    label: targetLabel(target),
    value: target.id,
  })),
);
const timed = computed(() => profileTypes.value.some((type) => isTimed(type)));
const canSubmit = computed(() => Boolean(targetId.value) && profileTypes.value.length > 0);

function targetLabel(target: ProfilingApi.Target) {
  const parts = [target.name];
  if (target.detail) parts.push(target.detail);
  if (target.current) parts.push(t('currentInstance'));
  if (!target.online) parts.push(t('offline'));
  return joinList(parts);
}

watch(visible, async (value) => {
  if (!value) return;
  loading.value = true;
  try {
    const data = await getProfilingTargetsApi(props.scope);
    targets.value = data.items;
    limits.value = { max: data.maxSeconds, min: data.minSeconds };
    seconds.value = data.seconds;
    const first =
      data.items.find((target) => target.online && target.current) ??
      data.items.find((target) => target.online);
    targetId.value = first?.id;
  } finally {
    loading.value = false;
  }
});

async function submit() {
  if (!canSubmit.value || !targetId.value) return;
  submitting.value = true;
  try {
    await collectProfilingApi(props.scope, {
      profileTypes: PROFILE_TYPES.filter((type) => profileTypes.value.includes(type)),
      seconds: timed.value ? seconds.value : 0,
      targetId: targetId.value,
    });
    message.success(t('collectStarted'));
    visible.value = false;
    emit('collected');
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <a-modal
    centered
    v-model:open="visible"
    :confirm-loading="submitting"
    :ok-button-props="{ disabled: !canSubmit }"
    :ok-text="t('collect')"
    :title="t(`collectTitle.${scope}`)"
    :width="620"
    @ok="submit"
  >
    <a-spin :spinning="loading">
      <a-form layout="vertical">
        <a-form-item :label="t(`target.${scope}`)" required>
          <a-select
            v-model:value="targetId"
            data-test="profiling-target"
            :not-found-content="t(`noTargets.${scope}`)"
            :options="targetOptions"
            :placeholder="t(`targetPlaceholder.${scope}`)"
            show-search
            option-filter-prop="label"
          />
        </a-form-item>
        <a-form-item :extra="t('profileTypesHint')" :label="t('profileTypes')" required>
          <a-checkbox-group
            v-model:value="profileTypes"
            class="flex flex-col gap-2"
            data-test="profiling-profile-types"
          >
            <a-checkbox v-for="type in PROFILE_TYPES" :key="type" :value="type">
              <span class="font-medium">{{ profileTypeLabel(type) }}</span>
              <span class="ms-2 text-xs text-muted-foreground">{{
                t(`profileHints.${type}`)
              }}</span>
            </a-checkbox>
          </a-checkbox-group>
        </a-form-item>
        <a-form-item v-if="timed" :extra="t('secondsHint', limits)" :label="t('seconds')" required>
          <a-input-number
            v-model:value="seconds"
            data-test="profiling-seconds"
            :max="limits.max"
            :min="limits.min"
            :precision="0"
            :addon-after="t('secondsUnit')"
          />
        </a-form-item>
      </a-form>
      <a-alert :message="t(`collectNotice.${scope}`)" show-icon type="info" />
    </a-spin>
  </a-modal>
</template>
