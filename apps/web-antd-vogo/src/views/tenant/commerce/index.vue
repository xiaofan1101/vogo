<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  applyCommerceInvoiceApi,
  type CommerceApi,
  createCommerceOrderApi,
  getCommerceContractListApi,
  getCommerceInvoiceListApi,
  getCommerceOrderListApi,
  getCommercePaymentListApi,
  getSubscriptionListApi,
  payCommerceOrderApi,
  saveCommerceContractApi,
} from "#/api/platform/commerce";
import { getTenantPackageListApi, type TenantPackageApi } from "#/api/tenant/package";
import { getTenantListApi, type TenantApi } from "#/api/tenant/tenant";

defineOptions({ name: "TenantCommerce" });

const activeTab = ref("orders");
const loading = ref(false);
const tenantOptions = ref<TenantApi.Item[]>([]);
const packageOptions = ref<TenantPackageApi.Item[]>([]);
const filters = reactive({
  orderNo: "",
  status: undefined as number | undefined,
  tenantId: undefined as string | undefined,
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});

const subscriptions = ref<CommerceApi.Subscription[]>([]);
const orders = ref<CommerceApi.Order[]>([]);
const payments = ref<CommerceApi.Payment[]>([]);
const invoices = ref<CommerceApi.Invoice[]>([]);
const contracts = ref<CommerceApi.Contract[]>([]);

const orderOpen = ref(false);
const orderForm = reactive({
  months: 12,
  packageId: undefined as string | undefined,
  subject: "",
  tenantId: undefined as string | undefined,
  unitAmountCents: 0,
});

const invoiceOpen = ref(false);
const invoiceForm = reactive({
  orderId: "",
  remark: "",
  taxNo: "",
  title: "",
});

const contractOpen = ref(false);
const contractForm = reactive({
  attachmentUrl: "",
  name: "",
  orderId: "",
  remark: "",
  status: "draft",
});

const orderStatusMap: Record<number, { color: string; text: string }> = {
  1: { color: "orange", text: "待支付" },
  2: { color: "green", text: "已支付" },
  3: { color: "default", text: "已关闭" },
};

const orderColumns = [
  { dataIndex: "orderNo", title: "订单号", width: 190 },
  { dataIndex: "tenantName", title: "租户", width: 160 },
  { dataIndex: "packageName", title: "套餐", width: 120 },
  { dataIndex: "amountCents", title: "金额", width: 110 },
  { dataIndex: "months", title: "月数", width: 80 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 180 },
];

function money(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

function resetPagination() {
  pagination.current = 1;
  pagination.total = 0;
}

async function loadOptions() {
  const [tenantRes, packageRes] = await Promise.all([
    getTenantListApi({ page: 1, pageSize: 1000 }),
    getTenantPackageListApi({ page: 1, pageSize: 1000 }),
  ]);
  tenantOptions.value = tenantRes.items;
  packageOptions.value = packageRes.items;
}

async function loadData() {
  loading.value = true;
  try {
    const params = {
      orderNo: filters.orderNo || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
      tenantId: filters.tenantId,
    };
    switch (activeTab.value) {
      case "invoices": {
        const res = await getCommerceInvoiceListApi(params);
        invoices.value = res.items;
        pagination.total = res.total;

        break;
      }
      case "orders": {
        const res = await getCommerceOrderListApi(params);
        orders.value = res.items;
        pagination.total = res.total;

        break;
      }
      case "payments": {
        const res = await getCommercePaymentListApi(params);
        payments.value = res.items;
        pagination.total = res.total;

        break;
      }
      case "subscriptions": {
        const res = await getSubscriptionListApi(params);
        subscriptions.value = res.items;
        pagination.total = res.total;

        break;
      }
      default: {
        const res = await getCommerceContractListApi(params);
        contracts.value = res.items;
        pagination.total = res.total;
      }
    }
  } finally {
    loading.value = false;
  }
}

function handleTabChange() {
  resetPagination();
  loadData();
}

function handleSearch() {
  resetPagination();
  loadData();
}

function handleReset() {
  filters.orderNo = "";
  filters.status = undefined;
  filters.tenantId = undefined;
  handleSearch();
}

async function handleCreateOrder() {
  await createCommerceOrderApi(orderForm);
  message.success("订单已创建");
  orderOpen.value = false;
  await loadData();
}

function openInvoice(order: CommerceApi.Order) {
  invoiceForm.orderId = order.id;
  invoiceForm.title = order.tenantName;
  invoiceForm.taxNo = "";
  invoiceForm.remark = "";
  invoiceOpen.value = true;
}

async function handleInvoiceApply() {
  await applyCommerceInvoiceApi(invoiceForm);
  message.success("发票申请已提交");
  invoiceOpen.value = false;
  await loadData();
}

function openContract(order: CommerceApi.Order) {
  contractForm.orderId = order.id;
  contractForm.name = `${order.tenantName}-${order.packageName}-合同`;
  contractForm.attachmentUrl = "";
  contractForm.status = "draft";
  contractForm.remark = "";
  contractOpen.value = true;
}

async function handleContractSave() {
  await saveCommerceContractApi(contractForm);
  message.success("合同已保存");
  contractOpen.value = false;
  await loadData();
}

function handlePay(order: CommerceApi.Order) {
  Modal.confirm({
    content: `确认将订单 ${order.orderNo} 标记为已支付并续期租户？`,
    title: "确认支付",
    async onOk() {
      await payCommerceOrderApi(order.id, order.orderNo);
      message.success("支付确认成功");
      await loadData();
    },
  });
}

onMounted(async () => {
  await loadOptions();
  await loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="租户">
          <a-select
            v-model:value="filters.tenantId"
            :style="{ width: '180px' }"
            allow-clear
            placeholder="请选择租户"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="订单号">
          <a-input v-model:value="filters.orderNo" allow-clear placeholder="请输入订单号" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="filters.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="订单状态"
          >
            <a-select-option :value="1">待支付</a-select-option>
            <a-select-option :value="2">已支付</a-select-option>
            <a-select-option :value="3">已关闭</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">查询</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">订阅与订单</span>
        <a-button type="primary" @click="orderOpen = true">创建订单</a-button>
      </div>
      <a-tabs v-model:active-key="activeTab" @change="handleTabChange">
        <a-tab-pane key="orders" tab="订单">
          <a-table
            :columns="orderColumns"
            :data-source="orders"
            :loading="loading"
            :pagination="{
              current: pagination.current,
              pageSize: pagination.pageSize,
              total: pagination.total,
              showSizeChanger: true,
            }"
            :scroll="{ x: 1200 }"
            row-key="id"
            @change="
              (p: any) => {
                pagination.current = p.current || 1;
                pagination.pageSize = p.pageSize || 10;
                loadData();
              }
            "
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'amountCents'">
                {{ money(record.amountCents) }}
              </template>
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="orderStatusMap[record.status as number]?.color">
                  {{ orderStatusMap[record.status as number]?.text }}
                </a-tag>
              </template>
              <template v-if="column.key === 'action'">
                <a-button
                  v-if="record.status === 1"
                  size="small"
                  type="link"
                  @click="handlePay(record)"
                >
                  确认支付
                </a-button>
                <a-button
                  v-if="record.status === 2"
                  size="small"
                  type="link"
                  @click="openInvoice(record)"
                >
                  申请发票
                </a-button>
                <a-button size="small" type="link" @click="openContract(record)">合同</a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="subscriptions" tab="订阅">
          <a-table
            :columns="[
              { dataIndex: 'tenantName', title: '租户' },
              { dataIndex: 'packageName', title: '套餐' },
              { dataIndex: 'status', title: '状态' },
              { dataIndex: 'expireAt', title: '到期时间' },
              { dataIndex: 'autoRenew', title: '自动续费' },
              { dataIndex: 'createdAt', title: '创建时间' },
            ]"
            :data-source="subscriptions"
            :loading="loading"
            :pagination="false"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'status'">
                <a-tag color="green">{{ record.status }}</a-tag>
              </template>
              <template v-if="column.dataIndex === 'autoRenew'">
                {{ record.autoRenew ? "是" : "否" }}
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="payments" tab="支付流水">
          <a-table
            :columns="[
              { dataIndex: 'orderNo', title: '订单号' },
              { dataIndex: 'provider', title: '渠道' },
              { dataIndex: 'providerTradeNo', title: '渠道流水' },
              { dataIndex: 'amountCents', title: '金额' },
              { dataIndex: 'status', title: '状态' },
              { dataIndex: 'paidAt', title: '支付时间' },
            ]"
            :data-source="payments"
            :loading="loading"
            :pagination="false"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'amountCents'">
                {{ money(record.amountCents) }}
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="invoices" tab="发票">
          <a-table
            :columns="[
              { dataIndex: 'tenantName', title: '租户' },
              { dataIndex: 'orderNo', title: '订单号' },
              { dataIndex: 'title', title: '抬头' },
              { dataIndex: 'amountCents', title: '金额' },
              { dataIndex: 'status', title: '状态' },
              { dataIndex: 'createdAt', title: '申请时间' },
            ]"
            :data-source="invoices"
            :loading="loading"
            :pagination="false"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'amountCents'">
                {{ money(record.amountCents) }}
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="contracts" tab="合同">
          <a-table
            :columns="[
              { dataIndex: 'tenantName', title: '租户' },
              { dataIndex: 'orderNo', title: '订单号' },
              { dataIndex: 'name', title: '合同名称' },
              { dataIndex: 'attachmentUrl', title: '附件' },
              { dataIndex: 'status', title: '状态' },
              { dataIndex: 'createdAt', title: '创建时间' },
            ]"
            :data-source="contracts"
            :loading="loading"
            :pagination="false"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'attachmentUrl'">
                <a v-if="record.attachmentUrl" :href="record.attachmentUrl" target="_blank">
                  查看
                </a>
                <span v-else>-</span>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </a-card>

    <a-modal v-model:open="orderOpen" title="创建订单" @ok="handleCreateOrder">
      <a-form :label-col="{ span: 6 }">
        <a-form-item label="租户" required>
          <a-select v-model:value="orderForm.tenantId" placeholder="请选择租户">
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="套餐" required>
          <a-select v-model:value="orderForm.packageId" placeholder="请选择套餐">
            <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
              {{ pkg.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="月数" required>
          <a-input-number v-model:value="orderForm.months" :min="1" style="width: 100%" />
        </a-form-item>
        <a-form-item label="单月金额(分)">
          <a-input-number v-model:value="orderForm.unitAmountCents" :min="0" style="width: 100%" />
        </a-form-item>
        <a-form-item label="订单标题">
          <a-input v-model:value="orderForm.subject" allow-clear />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="invoiceOpen" title="申请发票" @ok="handleInvoiceApply">
      <a-form :label-col="{ span: 6 }">
        <a-form-item label="发票抬头" required>
          <a-input v-model:value="invoiceForm.title" />
        </a-form-item>
        <a-form-item label="税号">
          <a-input v-model:value="invoiceForm.taxNo" />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="invoiceForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="contractOpen" title="保存合同" @ok="handleContractSave">
      <a-form :label-col="{ span: 6 }">
        <a-form-item label="合同名称" required>
          <a-input v-model:value="contractForm.name" />
        </a-form-item>
        <a-form-item label="附件URL">
          <a-input v-model:value="contractForm.attachmentUrl" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select v-model:value="contractForm.status">
            <a-select-option value="draft">草稿</a-select-option>
            <a-select-option value="signed">已签署</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="contractForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
