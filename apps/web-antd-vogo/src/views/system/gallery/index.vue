<script lang="ts" setup>
import type { GalleryApi } from '#/api/system/gallery';

import { computed, onMounted, reactive, ref } from 'vue';

import { useUserStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import { deleteGalleryImagesApi, getGalleryListApi } from '#/api/system/gallery';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListTotal } from '#/composables/use-list-total';
import { $t } from '#/locales';

import GalleryImageEdit from './edit.vue';
import { GALLERY_NAME_MAX_LENGTH, isGalleryListStale, PLATFORM_TENANT_ID } from './gallery-image';
import GalleryImageCard from './image-card.vue';

defineOptions({ name: 'GalleryManagement' });

const DEFAULT_PAGE_SIZE = 24;
const PAGE_SIZE_OPTIONS = ['12', '24', '48', '96'];

const userStore = useUserStore();
/** 平台租户的图片就是平台内置图片，两个来源返回同一份，只显示一个列表。 */
const isPlatformTenant = computed(() => userStore.userInfo?.tenantId === PLATFORM_TENANT_ID);
const source = ref<GalleryApi.Source>('tenant');
/** 普通租户查看平台内置图片：只读，服务端只返回启用的图片。 */
const isBuiltInView = computed(() => !isPlatformTenant.value && source.value === 'platform');
const sourceOptions = computed(() => [
  { label: $t('gallery.tenantImages'), value: 'tenant' },
  { label: $t('gallery.platformImages'), value: 'platform' },
]);

const loading = ref(false);
const items = ref<GalleryApi.Item[]>([]);
const listTotal = useListTotal();
const pagination = reactive({ current: 1, pageSize: DEFAULT_PAGE_SIZE, total: 0 });
const searchForm = reactive({ name: '', status: undefined as number | undefined });
const editOpen = ref(false);
const editRecord = ref<GalleryApi.Item>();
const preview = reactive({ open: false, src: '' });
let requestVersion = 0;

async function loadData() {
  const version = ++requestVersion;
  loading.value = true;
  try {
    const listParams = {
      name: searchForm.name.trim() || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      source: source.value,
      status: isBuiltInView.value ? undefined : searchForm.status,
    };
    const data = await getGalleryListApi(listParams);
    if (version !== requestVersion) return;
    items.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getGalleryListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (version === requestVersion) loading.value = false;
  }
}

function reloadFromFirstPage() {
  pagination.current = 1;
  void loadData();
}

function handleReset() {
  searchForm.name = '';
  searchForm.status = undefined;
  reloadFromFirstPage();
}

function handlePageChange(page: number, pageSize: number) {
  pagination.current = pageSize === pagination.pageSize ? page : 1;
  pagination.pageSize = pageSize;
  void loadData();
}

function handleUpload() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(item: GalleryApi.Item) {
  editRecord.value = item;
  editOpen.value = true;
}

function handleDelete(item: GalleryApi.Item) {
  Modal.confirm({
    content: $t('gallery.deleteConfirm', { name: item.name }),
    okButtonProps: { danger: true },
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteGalleryImagesApi([item.id]);
      message.success($t('system.texts.operationSuccessful'));
      if (items.value.length === 1 && pagination.current > 1) pagination.current -= 1;
      await loadData();
    },
  });
}

/** 临时地址快到期时先重新加载列表，再用新地址预览。 */
async function handlePreview(item: GalleryApi.Item) {
  if (isGalleryListStale(items.value, Date.now())) await loadData();
  const url = items.value.find((current) => current.id === item.id)?.url;
  if (!url) {
    message.warning($t('gallery.imageUnavailable'));
    return;
  }
  preview.src = url;
  preview.open = true;
}

function handlePreviewVisibleChange(visible: boolean) {
  preview.open = visible;
}

onMounted(() => {
  void loadData();
});

useFieldAccess('system:gallery');
</script>

<template>
  <BusinessDataView
    :description="$t('gallery.description')"
    :title="$t('navigation.GalleryManagement')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="reloadFromFirstPage">
        <a-form-item v-if="!isPlatformTenant" :label="$t('gallery.source')">
          <a-segmented
            v-model:value="source"
            :options="sourceOptions"
            @change="reloadFromFirstPage"
          />
        </a-form-item>
        <a-form-item :label="$t('gallery.imageName')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :maxlength="GALLERY_NAME_MAX_LENGTH"
            :placeholder="$t('gallery.enterImageName')"
          />
        </a-form-item>
        <a-form-item
          v-if="!isBuiltInView"
          :label="$t('system.texts.status')"
          data-field="status"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.status"
            allow-clear
            :placeholder="$t('system.texts.select')"
            :style="{ width: '120px' }"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="reloadFromFirstPage">
            {{ $t('system.texts.search2') }}
          </a-button>
          <a-button class="ms-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template v-if="!isBuiltInView" #actions>
      <a-button v-access:code="'system:gallery:add'" type="primary" @click="handleUpload">
        {{ $t('gallery.upload') }}
      </a-button>
    </template>
    <a-alert
      v-if="isBuiltInView"
      class="mb-4"
      :message="$t('gallery.builtInHint')"
      show-icon
      type="info"
    />
    <a-spin :spinning="loading">
      <div v-if="items.length > 0" class="gallery-grid">
        <GalleryImageCard
          v-for="item in items"
          :key="item.id"
          :item="item"
          @delete="handleDelete"
          @edit="handleEdit"
          @preview="handlePreview"
        />
      </div>
      <a-empty v-else class="py-10" :description="$t('gallery.empty')" />
    </a-spin>
    <div v-if="pagination.total > 0" class="mt-4 flex justify-end">
      <a-pagination
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :page-size-options="PAGE_SIZE_OPTIONS"
        show-size-changer
        :show-total="
          (total: number) =>
            listTotal.text(total, (count) => $t('system.texts.arg0Items', { arg0: count }))
        "
        :total="pagination.total"
        @change="handlePageChange"
      />
    </div>
    <GalleryImageEdit v-model:open="editOpen" :record="editRecord" @success="loadData" />
    <a-image
      v-if="preview.src"
      :preview="{
        onVisibleChange: handlePreviewVisibleChange,
        src: preview.src,
        visible: preview.open,
      }"
      :src="preview.src"
      :wrapper-style="{ display: 'none' }"
    />
  </BusinessDataView>
</template>

<style scoped>
.gallery-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 16px;
}
</style>
