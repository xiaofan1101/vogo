<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  applyCommerceInvoiceApi,
  type CommerceApi,
  createCommerceOrderApi,
  createCommerceRefundApi,
  getCommerceContractListApi,
  getCommerceInvoiceListApi,
  getCommerceOrderListApi,
  getCommercePaymentChannelListApi,
  getCommercePaymentListApi,
  getCommerceRefundListApi,
  getSubscriptionListApi,
  payCommerceOrderApi,
  reconcileCommercePaymentApi,
  saveCommerceContractApi,
  updateCommerceContractStatusApi,
  updateCommerceInvoiceStatusApi,
} from "#/api/platform/commerce";
import { signAttachmentUrlApi } from "#/api/system/attachment";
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
const paymentChannels = ref<CommerceApi.PaymentChannel[]>([]);
const refunds = ref<CommerceApi.Refund[]>([]);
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

const refundOpen = ref(false);
const refundForm = reactive({
  amountCents: 0,
  orderId: "",
  reason: "",
});

const payOpen = ref(false);
const payForm = reactive({
  orderId: "",
  orderNo: "",
  provider: "",
  providerTradeNo: "",
});
const invoiceStatusOpen = ref(false);
const invoiceStatusForm = reactive({
  attachmentId: "",
  fileUrl: "",
  id: "",
  invoiceNo: "",
  remark: "",
  status: "",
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

const invoiceStatusMap: Record<string, { color: string; text: string }> = {
  applied: { color: "orange", text: "已申请" },
  issued: { color: "green", text: "已开具" },
  rejected: { color: "red", text: "已驳回" },
  voided: { color: "default", text: "已作废" },
};

const contractStatusMap: Record<string, { color: string; text: string }> = {
  approved: { color: "green", text: "已通过" },
  archived: { color: "default", text: "已归档" },
  draft: { color: "default", text: "草稿" },
  rejected: { color: "red", text: "已驳回" },
  reviewing: { color: "orange", text: "审核中" },
  signed: { color: "blue", text: "已签署" },
};

const manualPaymentChannels = computed(() =>
  paymentChannels.value.filter((channel) => channel.manualConfirm),
);

const orderColumns = [
  { dataIndex: "orderNo", title: "订单号", width: 190 },
  { dataIndex: "tenantName", title: "租户", width: 160 },
  { dataIndex: "packageName", title: "套餐", width: 120 },
  { dataIndex: "amountCents", title: "金额", width: 110 },
  { dataIndex: "months", title: "月数", width: 80 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 220 },
];

const invoiceColumns = [
  { dataIndex: "tenantName", title: "租户", width: 150 },
  { dataIndex: "orderNo", title: "订单号", width: 190 },
  { dataIndex: "title", title: "抬头", width: 180 },
  { dataIndex: "invoiceNo", title: "发票号", width: 150 },
  { dataIndex: "amountCents", title: "金额", width: 110 },
  { dataIndex: "fileUrl", title: "电子文件", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "issuedAt", title: "开具时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 170 },
];

const contractColumns = [
  { dataIndex: "tenantName", title: "租户", width: 150 },
  { dataIndex: "orderNo", title: "订单号", width: 190 },
  { dataIndex: "name", title: "合同名称", width: 220 },
  { dataIndex: "attachmentUrl", title: "附件", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "reviewedAt", title: "审核时间", width: 180 },
  { dataIndex: "archivedAt", title: "归档时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 230 },
];

function money(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

function hasAttachmentId(attachmentId?: string): boolean {
  return Boolean(attachmentId && attachmentId !== "0");
}

function resetPagination() {
  pagination.current = 1;
  pagination.total = 0;
}

async function loadOptions() {
  const [tenantRes, packageRes, channelRes] = await Promise.all([
    getTenantListApi({ page: 1, pageSize: 1000 }),
    getTenantPackageListApi({ page: 1, pageSize: 1000 }),
    getCommercePaymentChannelListApi(),
  ]);
  tenantOptions.value = tenantRes.items;
  packageOptions.value = packageRes.items;
  paymentChannels.value = channelRes.items;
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
      case "refunds": {
        const res = await getCommerceRefundListApi(params);
        refunds.value = res.items;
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

function openRefund(order: CommerceApi.Order) {
  refundForm.orderId = order.id;
  refundForm.amountCents = order.amountCents;
  refundForm.reason = "";
  refundOpen.value = true;
}

async function handleRefund() {
  if (refundForm.amountCents <= 0) {
    message.warning("请填写退款金额");
    return;
  }
  await createCommerceRefundApi(refundForm);
  message.success("退款已创建");
  refundOpen.value = false;
  await loadData();
}

async function handleReconcile() {
  const res = await reconcileCommercePaymentApi();
  message.success(`对账完成：检查 ${res.checked} 笔，异常 ${res.mismatch} 笔`);
}

async function handleInvoiceApply() {
  await applyCommerceInvoiceApi(invoiceForm);
  message.success("发票申请已提交");
  invoiceOpen.value = false;
  await loadData();
}

function openInvoiceStatus(invoice: CommerceApi.Invoice, status: string) {
  invoiceStatusForm.attachmentId = status === "issued" ? invoice.attachmentId : "";
  invoiceStatusForm.fileUrl = status === "issued" ? invoice.fileUrl : "";
  invoiceStatusForm.id = invoice.id;
  invoiceStatusForm.invoiceNo = status === "issued" ? invoice.invoiceNo : "";
  invoiceStatusForm.remark = "";
  invoiceStatusForm.status = status;
  invoiceStatusOpen.value = true;
}

async function handleInvoiceStatus() {
  if (invoiceStatusForm.status === "issued" && !invoiceStatusForm.invoiceNo.trim()) {
    message.warning("请填写发票号码");
    return;
  }
  await updateCommerceInvoiceStatusApi(invoiceStatusForm);
  message.success("发票状态已更新");
  invoiceStatusOpen.value = false;
  await loadData();
}

async function handleInvoiceFile(invoice: CommerceApi.Invoice) {
  if (hasAttachmentId(invoice.attachmentId)) {
    const data = await signAttachmentUrlApi(invoice.attachmentId);
    globalThis.open(data.url, "_blank", "noopener,noreferrer");
    return;
  }
  if (invoice.fileUrl) {
    globalThis.open(invoice.fileUrl, "_blank", "noopener,noreferrer");
  }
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

function updateContractStatus(contract: CommerceApi.Contract, status: string) {
  if (
    status === "reviewing" &&
    !hasAttachmentId(contract.attachmentId) &&
    !contract.attachmentUrl
  ) {
    message.warning("请先保存合同附件后再提交审核");
    return;
  }
  const targetText = contractStatusMap[status]?.text || status;
  Modal.confirm({
    content: `确认将合同 ${contract.name} 流转为「${targetText}」？`,
    title: "合同状态流转",
    async onOk() {
      await updateCommerceContractStatusApi({ id: contract.id, status });
      message.success("合同状态已更新");
      await loadData();
    },
  });
}

function openPay(order: CommerceApi.Order) {
  const firstChannel = manualPaymentChannels.value[0];
  if (!firstChannel) {
    message.warning("当前没有可手工确认的支付渠道");
    return;
  }
  payForm.orderId = order.id;
  payForm.orderNo = order.orderNo;
  payForm.provider = firstChannel.code;
  payForm.providerTradeNo = order.orderNo;
  payOpen.value = true;
}

async function handlePay() {
  if (!payForm.provider) {
    message.warning("请选择支付渠道");
    return;
  }
  await payCommerceOrderApi(payForm.orderId, payForm.provider, payForm.providerTradeNo);
  message.success("支付确认成功");
  payOpen.value = false;
  await loadData();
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
        <div>
          <a-button v-access:code="'tenant:commerce:pay'" class="mr-2" @click="handleReconcile">
            支付对账
          </a-button>
          <a-button
            v-access:code="'tenant:commerce:order'"
            type="primary"
            @click="orderOpen = true"
          >
            创建订单
          </a-button>
        </div>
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
              <template v-if="column.dataIndex === 'fileUrl'">
                <a-button
                  v-if="record.fileUrl || hasAttachmentId(record.attachmentId)"
                  size="small"
                  type="link"
                  @click="handleInvoiceFile(record)"
                >
                  查看
                </a-button>
                <span v-else>-</span>
              </template>
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="orderStatusMap[record.status as number]?.color">
                  {{ orderStatusMap[record.status as number]?.text }}
                </a-tag>
              </template>
              <template v-if="column.key === 'action'">
                <a-button
                  v-access:code="'tenant:commerce:pay'"
                  v-if="record.status === 1"
                  size="small"
                  type="link"
                  @click="openPay(record)"
                >
                  确认支付
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:invoice'"
                  v-if="record.status === 2"
                  size="small"
                  type="link"
                  @click="openInvoice(record)"
                >
                  申请发票
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:contract'"
                  size="small"
                  type="link"
                  @click="openContract(record)"
                >
                  合同
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:pay'"
                  v-if="record.status === 2"
                  size="small"
                  type="link"
                  @click="openRefund(record)"
                >
                  退款
                </a-button>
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
        <a-tab-pane key="refunds" tab="退款">
          <a-table
            :columns="[
              { dataIndex: 'orderNo', title: '订单号' },
              { dataIndex: 'amountCents', title: '退款金额' },
              { dataIndex: 'status', title: '状态' },
              { dataIndex: 'reason', title: '原因' },
              { dataIndex: 'refundedAt', title: '退款时间' },
            ]"
            :data-source="refunds"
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
            :columns="invoiceColumns"
            :data-source="invoices"
            :loading="loading"
            :pagination="false"
            :scroll="{ x: 1200 }"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'amountCents'">
                {{ money(record.amountCents) }}
              </template>
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="invoiceStatusMap[record.status as string]?.color">
                  {{ invoiceStatusMap[record.status as string]?.text || record.status }}
                </a-tag>
              </template>
              <template v-if="column.key === 'action'">
                <a-button
                  v-access:code="'tenant:commerce:invoice'"
                  v-if="record.status === 'applied'"
                  size="small"
                  type="link"
                  @click="openInvoiceStatus(record, 'issued')"
                >
                  开具
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:invoice'"
                  v-if="record.status === 'applied'"
                  size="small"
                  type="link"
                  @click="openInvoiceStatus(record, 'rejected')"
                >
                  驳回
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:invoice'"
                  v-if="record.status === 'issued'"
                  size="small"
                  type="link"
                  @click="openInvoiceStatus(record, 'voided')"
                >
                  作废
                </a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane key="contracts" tab="合同">
          <a-table
            :columns="contractColumns"
            :data-source="contracts"
            :loading="loading"
            :pagination="false"
            :scroll="{ x: 1200 }"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'attachmentUrl'">
                <a v-if="record.attachmentUrl" :href="record.attachmentUrl" target="_blank">
                  查看
                </a>
                <span v-else>-</span>
              </template>
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="contractStatusMap[record.status as string]?.color">
                  {{ contractStatusMap[record.status as string]?.text || record.status }}
                </a-tag>
              </template>
              <template v-if="column.key === 'action'">
                <a-button
                  v-access:code="'tenant:commerce:contract'"
                  v-if="record.status === 'draft' || record.status === 'rejected'"
                  size="small"
                  type="link"
                  @click="updateContractStatus(record, 'reviewing')"
                >
                  提交审核
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:contract'"
                  v-if="record.status === 'reviewing'"
                  size="small"
                  type="link"
                  @click="updateContractStatus(record, 'approved')"
                >
                  通过
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:contract'"
                  v-if="record.status === 'reviewing'"
                  size="small"
                  type="link"
                  @click="updateContractStatus(record, 'rejected')"
                >
                  驳回
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:contract'"
                  v-if="record.status === 'approved'"
                  size="small"
                  type="link"
                  @click="updateContractStatus(record, 'signed')"
                >
                  标记签署
                </a-button>
                <a-button
                  v-access:code="'tenant:commerce:contract'"
                  v-if="record.status === 'approved' || record.status === 'signed'"
                  size="small"
                  type="link"
                  @click="updateContractStatus(record, 'archived')"
                >
                  归档
                </a-button>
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

    <a-modal v-model:open="payOpen" title="确认支付" @ok="handlePay">
      <a-form :label-col="{ span: 6 }">
        <a-form-item label="订单号">
          <a-input v-model:value="payForm.orderNo" disabled />
        </a-form-item>
        <a-form-item label="支付渠道" required>
          <a-select v-model:value="payForm.provider" placeholder="请选择支付渠道">
            <a-select-option
              v-for="channel in manualPaymentChannels"
              :key="channel.code"
              :value="channel.code"
            >
              {{ channel.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="渠道流水号">
          <a-input v-model:value="payForm.providerTradeNo" allow-clear />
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

    <a-modal v-model:open="refundOpen" title="创建退款" @ok="handleRefund">
      <a-form :label-col="{ span: 6 }">
        <a-form-item label="退款金额(分)" required>
          <a-input-number v-model:value="refundForm.amountCents" :min="1" style="width: 100%" />
        </a-form-item>
        <a-form-item label="退款原因">
          <a-textarea v-model:value="refundForm.reason" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="invoiceStatusOpen" title="发票状态流转" @ok="handleInvoiceStatus">
      <a-form :label-col="{ span: 6 }">
        <a-form-item label="目标状态">
          <a-tag :color="invoiceStatusMap[invoiceStatusForm.status]?.color">
            {{ invoiceStatusMap[invoiceStatusForm.status]?.text }}
          </a-tag>
        </a-form-item>
        <a-form-item v-if="invoiceStatusForm.status === 'issued'" label="发票号码" required>
          <a-input v-model:value="invoiceStatusForm.invoiceNo" allow-clear />
        </a-form-item>
        <a-form-item v-if="invoiceStatusForm.status === 'issued'" label="附件ID">
          <a-input
            v-model:value="invoiceStatusForm.attachmentId"
            allow-clear
            placeholder="请输入附件ID"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item v-if="invoiceStatusForm.status === 'issued'" label="电子文件URL">
          <a-input v-model:value="invoiceStatusForm.fileUrl" allow-clear />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="invoiceStatusForm.remark" :rows="3" />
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
          <a-tag color="default">草稿</a-tag>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="contractForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
