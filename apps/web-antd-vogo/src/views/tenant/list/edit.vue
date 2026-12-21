<script lang="ts" setup>
import type { TenantPackageApi } from '#/api/tenant/package';
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, h, nextTick, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import { getTenantPackageDetailApi, getTenantPackageListApi } from '#/api/tenant/package';
import {
  createTenantApi,
  getTenantDetailApi,
  TENANT_RATE_LIMIT_SCALE,
  updateTenantApi,
  updateTenantQuotaApi,
} from '#/api/tenant/tenant';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow } from '#/utils/interface-time';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'TenantEdit' });

const props = defineProps<{
  record?: TenantApi.EditRecord;
  /** 重新开通的已清除租户：新增时预填它的租户号（不能改）和名称，提交时带上 reprovision。 */
  reprovision?: TenantApi.PurgedItem;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const { hasAccessByCodes } = useAccess();
const canEditQuota = computed(() => hasAccessByCodes(['tenant:quota']));

const datePickerPresets = computed(() => createDatePickerPresets());
// 到期时间是一个时刻：只点日期时取当天最后一秒，即这一天仍可使用。
// 只点日期时取当天 23:59:59，按界面时区算（与选择器显示一致）。
const expireTimeOptions = { defaultValue: interfaceNow().endOf('day') };
const confirmLoading = ref(false);
const formRef = ref();
const activeTab = ref('basic');
const packageOptions = ref<TenantPackageApi.Item[]>([]);

/** Tenant edit form state. */
const formState = ref<TenantApi.EditParams>({
  contactEmail: '',
  contactName: '',
  contactPhone: '',
  domain: '',
  expireAt: '',
  graceDays: 7,
  name: '',
  packageId: '',
  remark: '',
  status: 1,
});

/** Quota override row state. */
interface QuotaRow {
  customEnabled: boolean;
  key: string;
  labelKey: string;
  max?: number;
  min: number;
  overrideValue: null | number;
  packageDefault: number;
  /** Whether 0 means unlimited; the rate limit scale is a multiplier, not a usage cap. */
  zeroUnlimited: boolean;
}

/** Create quota rows with their defaults; the rate limit scale does not come from the package. */
function createQuotaRows(): QuotaRow[] {
  const usageRow = (key: string, labelKey: string): QuotaRow => ({
    customEnabled: false,
    key,
    labelKey,
    min: 0,
    overrideValue: null,
    packageDefault: 0,
    zeroUnlimited: true,
  });
  return [
    usageRow('max_users', 'tenant.list.maxUsers'),
    usageRow('max_storage', 'tenant.list.maxStorage'),
    {
      customEnabled: false,
      key: TENANT_RATE_LIMIT_SCALE.key,
      labelKey: 'tenant.list.rateLimitScale',
      max: TENANT_RATE_LIMIT_SCALE.max,
      min: TENANT_RATE_LIMIT_SCALE.min,
      overrideValue: null,
      packageDefault: TENANT_RATE_LIMIT_SCALE.default,
      zeroUnlimited: false,
    },
  ];
}

const quotaRows = ref<QuotaRow[]>(createQuotaRows());
/** Overrides could not be loaded: saving must not clear them. */
const quotaLoadFailed = ref(false);
const editDetailLoadFailed = ref(false);

const currentPackageName = computed(() => {
  const pkg = packageOptions.value.find((p) => p.id === formState.value.packageId);
  return pkg?.name ?? '';
});

const isEditing = computed(() => !!props.record);
const isReprovisioning = computed(() => !props.record && !!props.reprovision);
/** The platform tenant has no package, expiry or status to manage. */
const isPlatformTenant = computed(() => props.record?.id === 'default');

// Expiry and status are only set on creation: renewals and status changes have their own actions.
const rules = computed(() => ({
  contactName: [{ message: $t('tenant.list.validateContact'), required: true, trigger: 'blur' }],
  expireAt: [
    { message: $t('tenant.list.validateExpireAt'), required: !isEditing.value, trigger: 'change' },
  ],
  name: [{ message: $t('tenant.list.validateName'), required: true, trigger: 'blur' }],
  packageId: [
    {
      message: $t('tenant.list.validatePackage'),
      required: !isPlatformTenant.value,
      trigger: 'change',
    },
  ],
}));

const quotaColumns = computed(() => [
  { dataIndex: 'labelKey', title: $t('tenant.list.quotaItem'), width: 140 },
  { dataIndex: 'packageDefault', title: $t('tenant.list.packageDefault'), width: 130 },
  { key: 'custom', title: $t('tenant.list.useCustom'), width: 80 },
  { key: 'override', title: $t('tenant.list.override'), width: 140 },
  { key: 'effective', title: $t('tenant.list.effective'), width: 120 },
]);

/** Load package options. */
async function loadPackageOptions() {
  try {
    const data = await getTenantPackageListApi({ page: 1, pageSize: 1000 });
    packageOptions.value = data.items;
  } catch {
    // Keep the form usable when package options fail to load.
  }
}

/** Load package defaults after the selected package changes. */
async function loadPackageDefaults(packageId: string) {
  if (!packageId) return;
  try {
    const detail = await getTenantPackageDetailApi(packageId);
    const defaultMap: Record<string, number> = {
      max_storage: detail.maxStorage,
      max_users: detail.maxUsers,
    };
    quotaRows.value = quotaRows.value.map((row) =>
      row.key in defaultMap ? { ...row, packageDefault: defaultMap[row.key] ?? 0 } : row,
    );
  } catch {
    // Preserve the current quota values when package details fail to load.
  }
}

/**
 * 编辑时按租户详情回填列表行里没有的联系邮箱、宽限天数和备注，再按需回填配额。保存会整张表单一起提交，
 * 不回填的话这三项会被空值和默认的 7 天覆盖；详情读不到时不允许保存（editDetailLoadFailed）。
 */
async function loadEditDetail(tenantId: string) {
  editDetailLoadFailed.value = false;
  quotaLoadFailed.value = false;
  let detail: TenantApi.Detail;
  try {
    detail = await getTenantDetailApi(tenantId);
  } catch {
    editDetailLoadFailed.value = true;
    quotaLoadFailed.value = true;
    return;
  }
  formState.value = {
    ...formState.value,
    contactEmail: detail.contactEmail,
    graceDays: detail.graceDays,
    remark: detail.remark,
  };
  if (canEditQuota.value) {
    applyQuotaOverrides(detail);
  }
}

/** Apply the tenant's current quota overrides so that saving keeps them. */
function applyQuotaOverrides(detail: TenantApi.Detail) {
  try {
    const quotaMap = new Map(detail.quotas.map((quota) => [quota.key, quota]));
    quotaRows.value = quotaRows.value.map((row) => {
      const quota = quotaMap.get(row.key);
      if (!quota) return row;
      const overrideValue = quota.overrideValue ?? null;
      return {
        ...row,
        customEnabled: overrideValue !== null,
        overrideValue,
        packageDefault: row.zeroUnlimited ? row.packageDefault : quota.packageValue,
      };
    });
  } catch {
    quotaLoadFailed.value = true;
  }
}

/** Reset an override after custom quota is disabled. */
function handleCustomToggle(row: QuotaRow) {
  if (!row.customEnabled) {
    row.overrideValue = null;
  }
}

/** Format a quota value; 0 means unlimited only for usage quotas. */
function formatQuotaValue(row: QuotaRow, value: number): number | string {
  return row.zeroUnlimited && value === 0 ? $t('tenant.common.unlimited') : value;
}

/** Get the effective quota value. */
function getEffectiveValue(row: QuotaRow): number | string {
  if (row.customEnabled && row.overrideValue !== null) {
    return formatQuotaValue(row, row.overrideValue);
  }
  return formatQuotaValue(row, row.packageDefault);
}

/** Get the override input placeholder. */
function getOverridePlaceholder(row: QuotaRow): string {
  return row.zeroUnlimited
    ? $t('tenant.list.valueUnlimited')
    : $t('tenant.list.rateLimitScaleRange', { max: row.max, min: row.min });
}

/** Quota overrides from the form; a cleared override (null) restores the default. */
function quotaParams(): TenantApi.QuotaParam[] {
  return quotaRows.value.map((row) => ({
    key: row.key,
    value: row.customEnabled && row.overrideValue !== null ? row.overrideValue : null,
  }));
}

/**
 * Save quota overrides of an existing tenant. A new tenant sends its quotas with the create request instead and gets
 * them when it is built in the background.
 */
async function saveQuotas(tenantId: string) {
  try {
    await updateTenantQuotaApi(tenantId, quotaParams());
  } catch {
    message.warning($t('tenant.list.quotaSaveFailed'));
  }
}

watch(open, async (val) => {
  if (val) {
    activeTab.value = 'basic';
    await loadPackageOptions();
    await nextTick();
    if (props.record) {
      // Populate basic information in edit mode.
      formState.value = {
        contactEmail: '',
        contactName: props.record.contactName,
        contactPhone: props.record.contactPhone,
        domain: props.record.domain,
        expireAt: props.record.expireAt,
        graceDays: 7,
        id: props.record.id,
        name: props.record.name,
        packageId: props.record.packageId,
        remark: '',
        status: props.record.status,
      };
      // Load package defaults, then the tenant's current overrides.
      quotaRows.value = createQuotaRows();
      await loadPackageDefaults(props.record.packageId);
      await loadEditDetail(props.record.id);
    } else {
      formState.value = {
        contactEmail: '',
        contactName: '',
        contactPhone: '',
        domain: '',
        expireAt: '',
        graceDays: 7,
        id: props.reprovision?.id,
        name: props.reprovision?.name ?? '',
        packageId: '',
        remark: '',
        status: 1,
      };
      // Reset quota overrides.
      quotaRows.value = createQuotaRows();
      quotaLoadFailed.value = false;
      editDetailLoadFailed.value = false;
    }
  }
});

/** 抽屉打开时跟随当前选择的套餐更新配额。 */
watch(
  () => formState.value.packageId,
  (val) => {
    if (val && open.value) {
      loadPackageDefaults(val);
    }
  },
);

async function handleOk() {
  if (isEditing.value && editDetailLoadFailed.value) {
    message.error($t('tenant.list.editDetailLoadFailed'));
    return;
  }
  if (
    !(await validateEditorForm(formRef.value, () => {
      activeTab.value = 'basic';
    }))
  )
    return;
  try {
    confirmLoading.value = true;
    const { id: recordId, ...writeFields } = {
      ...formState.value,
      // 编辑不改到期时间（走续费），不回传列表里只用于显示的到期时间。
      expireAt: isEditing.value ? '' : formState.value.expireAt,
      // 新增时配额随新增请求一起提交（只发填了值的项），租户在后台建好时一起写入；编辑时配额另外保存。
      quotas:
        !isEditing.value && canEditQuota.value
          ? quotaParams().filter((quota) => quota.value !== null)
          : undefined,
      reprovision: isReprovisioning.value || undefined,
    };
    const result = recordId
      ? await updateTenantApi({ ...writeFields, id: recordId })
      : await createTenantApi(writeFields);
    if (props.record && canEditQuota.value && !quotaLoadFailed.value) {
      await saveQuotas(props.record.id);
    }
    message.success($t('tenant.common.operationSuccess'));
    open.value = false;
    emit('success');

    // Show the initial administrator password once; the tenant itself is still being created in the background.
    if (!props.record && result?.adminPassword) {
      Modal.info({
        content: h('div', [
          h('p', $t('tenant.list.createdAdminPassword', { password: result.adminPassword })),
          h('p', $t('tenant.list.createdInBackground')),
        ]),
        title: $t('tenant.list.createQueued'),
      });
    }
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="
      isEditing
        ? $t('tenant.list.edit')
        : isReprovisioning
          ? $t('tenant.list.reprovisionTitle')
          : $t('tenant.list.new')
    "
    @ok="handleOk"
    icon="lucide:building-2"
    width="min(960px, 100vw)"
  >
    <a-tabs v-model:active-key="activeTab">
      <!-- Basic information tab -->
      <a-tab-pane key="basic" :tab="$t('tenant.list.tabBasic')">
        <a-alert
          v-if="isReprovisioning"
          class="mb-4"
          :message="$t('tenant.list.reprovisionHint')"
          show-icon
          type="warning"
        />
        <a-form
          layout="vertical"
          ref="formRef"
          scroll-to-first-error
          :model="formState"
          :rules="rules"
        >
          <FormSection>
            <a-form-item :label="$t('tenant.list.name')" name="name">
              <a-input
                v-model:value="formState.name"
                :placeholder="$t('tenant.list.validateName')"
              />
            </a-form-item>

            <!-- 租户ID由系统生成，新增时不显示；编辑、重新开通时只读显示，可以复制 -->
            <a-form-item v-if="formState.id" :label="$t('tenant.common.tenantId')">
              <a-typography-text class="font-mono" copyable data-field="tenant-id">
                {{ formState.id }}
              </a-typography-text>
            </a-form-item>

            <a-form-item
              v-if="!isPlatformTenant"
              :label="$t('tenant.common.package')"
              name="packageId"
            >
              <a-select
                v-model:value="formState.packageId"
                :placeholder="$t('tenant.list.validatePackage')"
              >
                <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
                  {{ pkg.name }}
                </a-select-option>
              </a-select>
            </a-form-item>

            <a-form-item :label="$t('tenant.list.contactName')" name="contactName">
              <a-input
                v-model:value="formState.contactName"
                :placeholder="$t('tenant.list.validateContact')"
              />
            </a-form-item>

            <a-form-item :label="$t('tenant.list.contactPhone')" name="contactPhone">
              <a-input
                v-model:value="formState.contactPhone"
                :placeholder="$t('tenant.list.validateContactPhone')"
              />
            </a-form-item>

            <a-form-item :label="$t('tenant.list.contactEmail')" name="contactEmail">
              <a-input
                v-model:value="formState.contactEmail"
                :placeholder="$t('tenant.list.validateContactEmail')"
              />
            </a-form-item>

            <a-form-item v-if="!isEditing" :label="$t('tenant.list.expireAt')" name="expireAt">
              <a-date-picker
                v-model:value="formState.expireAt"
                :presets="datePickerPresets"
                :placeholder="$t('tenant.list.validateExpireAt')"
                :show-time="expireTimeOptions"
                style="width: 100%"
                value-format="YYYY-MM-DDTHH:mm:ssZ"
              />
            </a-form-item>

            <a-form-item :label="$t('tenant.list.graceDays')" name="graceDays">
              <a-input-number
                v-model:value="formState.graceDays"
                :max="365"
                :min="0"
                :placeholder="$t('tenant.list.validateGraceDays')"
                style="width: 100%"
              />
            </a-form-item>

            <a-form-item v-if="!isEditing" :label="$t('tenant.common.status')" name="status">
              <DictSelect
                v-model:value="formState.status"
                :placeholder="$t('tenant.list.validateStatus')"
                type="sys_common_status"
                value-type="number"
              />
            </a-form-item>

            <a-form-item
              class="field-wide"
              :label-col="{ span: 3 }"
              :label="$t('tenant.common.remark')"
              name="remark"
            >
              <a-textarea
                v-model:value="formState.remark"
                :rows="3"
                :placeholder="$t('tenant.list.remarkPlaceholder')"
              />
            </a-form-item>
          </FormSection>
        </a-form>
      </a-tab-pane>

      <!-- Domain tab -->
      <a-tab-pane key="domain" :tab="$t('tenant.list.tabDomain')">
        <a-form layout="vertical" :model="formState">
          <FormSection>
            <a-form-item class="field-wide" :label="$t('tenant.list.domain')" name="domain">
              <a-input
                v-model:value="formState.domain"
                :placeholder="$t('tenant.list.domainPlaceholder')"
              />
              <a-alert class="mt-2" :message="$t('tenant.list.domainHint')" show-icon type="info" />
            </a-form-item>
          </FormSection>
        </a-form>
      </a-tab-pane>

      <!-- Quota settings tab -->
      <a-tab-pane v-if="canEditQuota" key="quota" :tab="$t('tenant.list.quotaSettings')">
        <a-alert
          v-if="quotaLoadFailed"
          :message="$t('tenant.list.quotaLoadFailed')"
          class="mb-4"
          show-icon
          type="error"
        />
        <a-alert
          v-if="currentPackageName"
          :message="$t('tenant.list.currentPackage', { name: currentPackageName })"
          class="mb-4"
          show-icon
          type="info"
        />
        <a-alert
          v-else
          class="mb-4"
          :message="$t('tenant.list.noPackage')"
          show-icon
          type="warning"
        />
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="quotaColumns"
          :data-source="quotaRows"
          :pagination="false"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record: row }">
            <template v-if="column.dataIndex === 'labelKey'">
              {{ $t(row.labelKey) }}
            </template>
            <template v-if="column.dataIndex === 'packageDefault'">
              {{ formatQuotaValue(row, row.packageDefault) }}
            </template>
            <template v-if="column.key === 'custom'">
              <a-checkbox v-model:checked="row.customEnabled" @change="handleCustomToggle(row)" />
            </template>
            <template v-if="column.key === 'override'">
              <a-input-number
                v-model:value="row.overrideValue"
                :disabled="!row.customEnabled"
                :max="row.max"
                :min="row.min"
                :placeholder="getOverridePlaceholder(row)"
                :precision="0"
                size="small"
                style="width: 100%"
              />
            </template>
            <template v-if="column.key === 'effective'">
              <span class="font-medium">{{ getEffectiveValue(row) }}</span>
            </template>
          </template>
        </a-table>
        <div class="mt-2 text-xs text-gray-500">
          {{
            $t('tenant.list.rateLimitScaleHint', {
              default: TENANT_RATE_LIMIT_SCALE.default,
              max: TENANT_RATE_LIMIT_SCALE.max,
              min: TENANT_RATE_LIMIT_SCALE.min,
            })
          }}
        </div>
      </a-tab-pane>
    </a-tabs>
  </FormDrawer>
</template>
