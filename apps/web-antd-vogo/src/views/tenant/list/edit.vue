<script lang="ts" setup>
import { computed, nextTick, reactive, ref, watch } from "vue";

import { Modal, message } from "ant-design-vue";

import { getTenantPackageDetailApi, getTenantPackageListApi, type TenantPackageApi } from "#/api/tenant/package";
import { editTenantApi, type TenantApi } from "#/api/tenant/tenant";

defineOptions({ name: "TenantEdit" });

const props = defineProps<{
  record?: TenantApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const activeTab = ref("basic");
const packageOptions = ref<TenantPackageApi.Item[]>([]);

/** 编辑表单状态 */
const formState = ref<TenantApi.EditParams>({
  contactEmail: "",
  contactName: "",
  contactPhone: "",
  domain: "",
  expireAt: "",
  graceDays: 7,
  logo: "",
  name: "",
  packageId: "",
  remark: "",
  schemaMode: "shared",
  sort: 0,
  status: 1,
  theme: { darkMode: "auto", primaryColor: "#1677ff" },
});

/** 配额覆盖状态 */
interface QuotaRow {
  customEnabled: boolean;
  key: string;
  label: string;
  overrideValue: null | number;
  packageDefault: number;
}

const quotaRows = reactive<QuotaRow[]>([
  { customEnabled: false, key: "max_users", label: "最大用户数", overrideValue: null, packageDefault: 0 },
  { customEnabled: false, key: "max_storage", label: "最大存储(MB)", overrideValue: null, packageDefault: 0 },
  { customEnabled: false, key: "max_apps", label: "最大应用数", overrideValue: null, packageDefault: 0 },
]);

const currentPackageName = computed(() => {
  const pkg = packageOptions.value.find((p) => p.id === formState.value.packageId);
  return pkg?.name ?? "";
});

const isEditing = computed(() => !!props.record);

const rules = {
  contactName: [{ message: "请输入联系人", required: true, trigger: "blur" }],
  expireAt: [{ message: "请选择到期时间", required: true, trigger: "change" }],
  name: [{ message: "请输入租户名称", required: true, trigger: "blur" }],
  packageId: [{ message: "请选择套餐", required: true, trigger: "change" }],
};

/** 加载套餐选项 */
async function loadPackageOptions() {
  try {
    const data = await getTenantPackageListApi({ page: 1, pageSize: 1000 });
    packageOptions.value = data.items;
  } catch {
    // 忽略
  }
}

/** 套餐变更时加载套餐详情以获取默认配额 */
async function loadPackageDefaults(packageId: string) {
  if (!packageId) return;
  try {
    const detail = await getTenantPackageDetailApi(packageId);
    const defaultMap: Record<string, number> = {
      max_apps: detail.maxApps,
      max_storage: detail.maxStorage,
      max_users: detail.maxUsers,
    };
    for (const row of quotaRows) {
      row.packageDefault = defaultMap[row.key] ?? 0;
    }
  } catch {
    // 忽略
  }
}

/** 切换自定义配额 */
function handleCustomToggle(row: QuotaRow) {
  if (!row.customEnabled) {
    row.overrideValue = null;
  }
}

/** 获取实际生效值 */
function getEffectiveValue(row: QuotaRow): number | string {
  if (row.customEnabled && row.overrideValue !== null) {
    return row.overrideValue === 0 ? "不限" : row.overrideValue;
  }
  return row.packageDefault === 0 ? "不限" : row.packageDefault;
}

watch(open, async (val) => {
  if (val) {
    activeTab.value = "basic";
    await loadPackageOptions();
    await nextTick();
    if (props.record) {
      // 编辑模式：从列表项填充基本信息
      formState.value = {
        contactEmail: "",
        contactName: props.record.contactName,
        contactPhone: props.record.contactPhone,
        domain: props.record.domain,
        expireAt: props.record.expireAt,
        graceDays: 7,
        id: props.record.id,
        logo: "",
        name: props.record.name,
        packageId: props.record.packageId,
        remark: "",
        schemaMode: props.record.schemaMode,
        sort: 0,
        status: props.record.status,
        theme: { darkMode: "auto", primaryColor: "#1677ff" },
      };
      // 加载套餐默认值
      await loadPackageDefaults(props.record.packageId);
    } else {
      formState.value = {
        contactEmail: "",
        contactName: "",
        contactPhone: "",
        domain: "",
        expireAt: "",
        graceDays: 7,
        logo: "",
        name: "",
        packageId: "",
        remark: "",
        schemaMode: "shared",
        sort: 0,
        status: 1,
        theme: { darkMode: "auto", primaryColor: "#1677ff" },
      };
      // 重置配额
      for (const row of quotaRows) {
        row.customEnabled = false;
        row.overrideValue = null;
        row.packageDefault = 0;
      }
    }
  }
});

/** 监听套餐变化 */
watch(
  () => formState.value.packageId,
  (val) => {
    if (val && open.value) {
      loadPackageDefaults(val);
    }
  },
);

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    const result = await editTenantApi({
      ...formState.value,
    });
    message.success("操作成功");
    open.value = false;
    emit("success");

    // 新增时显示管理员密码
    if (!props.record && result?.adminPassword) {
      Modal.info({
        content: `管理员初始密码：${result.adminPassword}，请妥善保管。`,
        title: "租户创建成功",
      });
    }
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="isEditing ? '编辑租户' : '新增租户'"
    :width="720"
    @ok="handleOk"
  >
    <a-tabs v-model:activeKey="activeTab">
      <!-- Tab 1: 基本信息 -->
      <a-tab-pane key="basic" tab="基本信息">
        <a-form
          ref="formRef"
          :label-col="{ span: 6 }"
          :model="formState"
          :rules="rules"
        >
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="租户名称" name="name">
                <a-input v-model:value="formState.name" placeholder="请输入租户名称" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="租户ID" name="id">
                <a-input
                  v-model:value="formState.id"
                  :disabled="isEditing"
                  placeholder="留空自动生成"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="套餐" name="packageId">
                <a-select
                  v-model:value="formState.packageId"
                  placeholder="请选择套餐"
                >
                  <a-select-option
                    v-for="pkg in packageOptions"
                    :key="pkg.id"
                    :value="pkg.id"
                  >
                    {{ pkg.name }}
                  </a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="Schema模式" name="schemaMode">
                <a-radio-group
                  v-model:value="formState.schemaMode"
                  :disabled="isEditing"
                >
                  <a-radio value="shared">共享</a-radio>
                  <a-radio value="isolated">独立</a-radio>
                </a-radio-group>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="联系人" name="contactName">
                <a-input v-model:value="formState.contactName" placeholder="请输入联系人" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="联系电话" name="contactPhone">
                <a-input v-model:value="formState.contactPhone" placeholder="请输入联系电话" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="联系邮箱" name="contactEmail">
                <a-input v-model:value="formState.contactEmail" placeholder="请输入联系邮箱" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="到期时间" name="expireAt">
                <a-date-picker
                  v-model:value="formState.expireAt"
                  placeholder="请选择到期时间"
                  style="width: 100%"
                  value-format="YYYY-MM-DD"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="宽限天数" name="graceDays">
                <a-input-number
                  v-model:value="formState.graceDays"
                  :min="0"
                  placeholder="请输入宽限天数"
                  style="width: 100%"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="状态" name="status">
                <a-select v-model:value="formState.status" placeholder="请选择状态">
                  <a-select-option :value="1">启用</a-select-option>
                  <a-select-option :value="2">停用</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="排序" name="sort">
                <a-input-number
                  v-model:value="formState.sort"
                  :min="0"
                  placeholder="请输入排序"
                  style="width: 100%"
                />
              </a-form-item>
            </a-col>
            <a-col :span="24">
              <a-form-item :label-col="{ span: 3 }" label="备注" name="remark">
                <a-textarea v-model:value="formState.remark" :rows="3" placeholder="请输入备注" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-form>
      </a-tab-pane>

      <!-- Tab 2: 域名与主题 -->
      <a-tab-pane key="domain" tab="域名与主题">
        <a-form :label-col="{ span: 5 }" :model="formState">
          <a-form-item label="域名" name="domain">
            <a-input v-model:value="formState.domain" placeholder="例如 tenant.example.com" />
            <a-alert
              class="mt-2"
              message="绑定后需在 DNS 中添加 CNAME 记录指向平台域名"
              show-icon
              type="info"
            />
          </a-form-item>
          <a-form-item label="Logo URL" name="logo">
            <a-input v-model:value="formState.logo" placeholder="请输入 Logo 图片 URL" />
          </a-form-item>
          <a-form-item label="主题色">
            <a-input
              v-model:value="formState.theme!.primaryColor"
              placeholder="#1677ff"
              type="color"
            />
          </a-form-item>
          <a-form-item label="暗色模式">
            <a-radio-group v-model:value="formState.theme!.darkMode">
              <a-radio value="auto">自动</a-radio>
              <a-radio value="light">浅色</a-radio>
              <a-radio value="dark">深色</a-radio>
            </a-radio-group>
          </a-form-item>
        </a-form>
      </a-tab-pane>

      <!-- Tab 3: 配额设置 -->
      <a-tab-pane key="quota" tab="配额设置">
        <a-alert
          v-if="currentPackageName"
          :message="`当前套餐：${currentPackageName}`"
          class="mb-4"
          show-icon
          type="info"
        />
        <a-alert
          v-else
          class="mb-4"
          message="请先选择套餐"
          show-icon
          type="warning"
        />
        <a-table
          :columns="[
            { dataIndex: 'label', title: '配额项', width: 140 },
            { dataIndex: 'packageDefault', title: '套餐默认值', width: 120 },
            { key: 'custom', title: '自定义', width: 80 },
            { key: 'override', title: '覆盖值', width: 140 },
            { key: 'effective', title: '实际生效', width: 120 },
          ]"
          :data-source="quotaRows"
          :pagination="false"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record: row }">
            <template v-if="column.dataIndex === 'packageDefault'">
              {{ row.packageDefault === 0 ? "不限" : row.packageDefault }}
            </template>
            <template v-if="column.key === 'custom'">
              <a-checkbox
                v-model:checked="row.customEnabled"
                @change="handleCustomToggle(row)"
              />
            </template>
            <template v-if="column.key === 'override'">
              <a-input-number
                v-model:value="row.overrideValue"
                :disabled="!row.customEnabled"
                :min="0"
                placeholder="0=不限"
                size="small"
                style="width: 100%"
              />
            </template>
            <template v-if="column.key === 'effective'">
              <span class="font-medium">{{ getEffectiveValue(row) }}</span>
            </template>
          </template>
        </a-table>
      </a-tab-pane>
    </a-tabs>
  </a-modal>
</template>
