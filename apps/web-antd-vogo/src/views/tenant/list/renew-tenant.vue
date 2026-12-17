<script lang="ts" setup>
import type { Dayjs } from 'dayjs';

import type { RenewShortcut } from './renewal';

import type { TenantApi } from '#/api/tenant/tenant';

import { computed, reactive, ref, watch } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import { getTenantRenewRecordsApi, renewTenantApi } from '#/api/tenant/tenant';
import { $t } from '#/locales';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { validateEditorForm } from '#/utils/validate-editor-form';

import TenantRenewRecordsDrawer from './renew-records-drawer.vue';
import TenantRenewTimeline from './renew-timeline.vue';
import {
  isRenewDayDisabled,
  RENEW_SHORTCUTS,
  renewBase,
  renewDayEnd,
  renewExpireAt,
  renewSpan,
  renewSpanText,
  renewUnitText,
  shortcutDay,
} from './renewal';

interface Props {
  open: boolean;
  tenant?: TenantApi.Item;
}

defineOptions({ name: 'TenantRenew' });

const props = defineProps<Props>();
const emit = defineEmits<{ success: []; 'update:open': [value: boolean] }>();

/** 弹窗里只看最近几次续费，其余在「查看全部」的抽屉里翻页看。 */
const RECENT_RECORD_COUNT = 3;

const formRef = ref();
const submitting = ref(false);
const recordsLoading = ref(false);
const records = ref<TenantApi.RenewRecord[]>([]);
const recordsTotal = ref(0);
const recordsDrawerOpen = ref(false);
/** 打开弹窗时的现在：起算时刻和快捷项都从它算，弹窗开着时不跟着变。 */
const openedAt = ref<Dayjs>(interfaceNow());
const form = reactive({ remark: '', renewDay: undefined as string | undefined });

const rules = {
  renewDay: [{ message: $t('tenant.list.validateRenewTo'), required: true, trigger: 'change' }],
};

const currentExpireAt = computed(() => props.tenant?.expireAt ?? '');
const base = computed(() => renewBase(currentExpireAt.value, openedAt.value));
const remainingDays = computed(() =>
  currentExpireAt.value
    ? Math.ceil(parseInterfaceTime(currentExpireAt.value).diff(openedAt.value) / 86_400_000)
    : undefined,
);
/** 日期面板直接打开到起算那天所在的月份，不用从本月往后翻。 */
const pickerStartDay = computed(() => base.value.format('YYYY-MM-DD'));
const shortcuts = computed(() =>
  RENEW_SHORTCUTS.map((shortcut) => ({
    label: shortcutLabel(shortcut),
    value: shortcutDay(base.value, shortcut),
  })),
);
const preview = computed(() => {
  if (!form.renewDay) return undefined;
  const end = renewDayEnd(form.renewDay);
  return { span: renewSpanText(renewSpan(base.value, end)), time: formatDateTime(end) };
});

function shortcutLabel(shortcut: RenewShortcut): string {
  return renewUnitText(shortcut.unit, shortcut.amount);
}

function disabledDate(day: Dayjs): boolean {
  return isRenewDayDisabled(day, base.value);
}

async function loadRecords(tenantId: string) {
  recordsLoading.value = true;
  try {
    const data = await getTenantRenewRecordsApi(tenantId, 1, RECENT_RECORD_COUNT);
    records.value = data.items;
    recordsTotal.value = data.total;
  } catch {
    // 请求层已提示；记录读不到不影响续费。
    records.value = [];
  } finally {
    recordsLoading.value = false;
  }
}

watch(
  () => [props.open, props.tenant?.id] as const,
  ([open, tenantId]) => {
    if (!open || !tenantId) return;
    openedAt.value = interfaceNow();
    form.renewDay = undefined;
    form.remark = '';
    formRef.value?.clearValidate();
    records.value = [];
    recordsTotal.value = 0;
    loadRecords(tenantId);
  },
  { immediate: true },
);

function close() {
  emit('update:open', false);
}

async function handleSubmit() {
  if (!props.tenant) return;
  if (!(await validateEditorForm(formRef.value))) return;
  if (!form.renewDay) return;
  submitting.value = true;
  try {
    await renewTenantApi(props.tenant.id, renewExpireAt(form.renewDay), form.remark);
    message.success($t('tenant.list.renewSuccess'));
    close();
    emit('success');
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <a-modal
    centered
    :confirm-loading="submitting"
    :open="open"
    :title="$t('tenant.list.renewTitle')"
    width="560px"
    @cancel="close"
    @ok="handleSubmit"
  >
    <a-form ref="formRef" layout="vertical" :model="form" :rules="rules">
      <!-- 只读的两行排得紧一点。 -->
      <a-form-item :label="$t('tenant.common.tenant')" class="!mb-2">
        <span class="font-medium">{{ tenant?.name }}</span>
        <span class="text-muted-foreground ms-2" dir="ltr">{{ tenant?.id }}</span>
      </a-form-item>
      <a-form-item :label="$t('tenant.list.currentExpireAt')" class="!mb-4">
        <template v-if="currentExpireAt">
          <span>{{ formatDateTime(currentExpireAt) }}</span>
          <a-tag v-if="remainingDays !== undefined && remainingDays < 0" class="ms-2" color="red">
            {{ $t('tenant.list.daysExpired', { days: Math.abs(remainingDays) }) }}
          </a-tag>
          <a-tag v-else-if="remainingDays !== undefined" class="ms-2">
            {{ $t('tenant.list.daysRemaining', { days: remainingDays }) }}
          </a-tag>
        </template>
        <span v-else>{{ $t('tenant.detail.noExpiry') }}</span>
      </a-form-item>
      <a-form-item :label="$t('tenant.list.renewTo')" name="renewDay">
        <a-date-picker
          v-model:value="form.renewDay"
          :default-picker-value="pickerStartDay"
          :disabled-date="disabledDate"
          :placeholder="$t('tenant.list.validateRenewTo')"
          :show-today="false"
          style="width: 100%"
          value-format="YYYY-MM-DD"
        />
        <!-- 快捷时长和选择器改的是同一个值，不单独作为表单字段收集。 -->
        <a-form-item-rest>
          <a-radio-group
            v-model:value="form.renewDay"
            button-style="solid"
            class="renew-tenant__shortcuts"
            size="small"
            @change="formRef?.clearValidate('renewDay')"
          >
            <a-radio-button v-for="item in shortcuts" :key="item.value" :value="item.value">
              {{ item.label }}
            </a-radio-button>
          </a-radio-group>
        </a-form-item-rest>
        <div v-if="preview" class="text-muted-foreground mt-1.5 text-xs">
          {{ $t('tenant.list.renewPreview', preview) }}
        </div>
      </a-form-item>
      <a-form-item :label="$t('tenant.common.remark')">
        <a-textarea v-model:value="form.remark" :maxlength="500" :rows="2" />
      </a-form-item>
    </a-form>

    <div class="border-border mb-3 mt-1 flex items-center justify-between border-t pt-3">
      <span class="font-medium">{{ $t('tenant.list.renewRecords') }}</span>
      <a-button
        v-if="recordsTotal > records.length"
        class="!px-0"
        size="small"
        type="link"
        @click="recordsDrawerOpen = true"
      >
        {{ $t('tenant.list.renewRecordsAll', { total: recordsTotal }) }}
      </a-button>
    </div>
    <a-spin :spinning="recordsLoading">
      <TenantRenewTimeline v-if="records.length > 0" :records="records" />
      <div v-else-if="!recordsLoading" class="text-muted-foreground py-2 text-center text-xs">
        {{ $t('tenant.list.renewRecordsEmpty') }}
      </div>
    </a-spin>
    <TenantRenewRecordsDrawer v-model:open="recordsDrawerOpen" :tenant="tenant" />
  </a-modal>
</template>

<style scoped>
/* 快捷时长做成一排分开的小按钮，不连成一条。 */
.renew-tenant__shortcuts {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.renew-tenant__shortcuts :deep(.ant-radio-button-wrapper) {
  border-inline-start-width: 1px;
  border-radius: 4px;
}

.renew-tenant__shortcuts :deep(.ant-radio-button-wrapper::before) {
  display: none;
}
</style>
