<script setup lang="ts">
import type { MessageTemplate } from '#/api/notification-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  getMessageTemplatesApi,
  notificationChannels,
  saveMessageTemplateApi,
} from '#/api/notification-center';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import { $t } from '#/locales';

import TemplatePreview from './template-preview.vue';
defineOptions({ name: 'NotificationTemplates' });
const t = (key: string) => $t(`notification-center.${key}`);
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['notification:template:manage']));
const items = ref<MessageTemplate[]>([]);
const loading = ref(false);
const filters = reactive({ keyword: '', status: undefined as number | undefined });
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
const columns = computed(() => [
  { title: t('templateName'), key: 'name', width: 220 },
  { title: t('subject'), dataIndex: 'title', width: 300 },
  { title: t('channel'), key: 'channels', width: 240 },
  { title: t('status'), key: 'status', width: 100 },
  { title: t('updatedAt'), dataIndex: 'updatedAt', width: 180 },
  { title: t('actions'), key: 'action', width: 190, fixed: 'right' as const },
]);
const open = ref(false);
const saving = ref(false);
const form = ref<MessageTemplate>();
const previewOpen = ref(false);
const previewTemplate = ref<MessageTemplate>();
async function load() {
  loading.value = true;
  try {
    const data = await getMessageTemplatesApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      ...filters,
    });
    items.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}
function search() {
  pagination.current = 1;
  void load();
}
function edit(item?: MessageTemplate, copy = false) {
  form.value = item
    ? {
        ...item,
        channels: [...item.channels],
        ...(copy ? { id: undefined, code: '', name: `${item.name} ${t('copy')}` } : {}),
      }
    : {
        code: '',
        name: '',
        title: '',
        content: '',
        channels: ['inbox'],
        variables: [],
        status: 1,
        remark: '',
      };
  open.value = true;
}
async function save() {
  if (!form.value) return;
  saving.value = true;
  try {
    await saveMessageTemplateApi(form.value);
    message.success(t('saved'));
    open.value = false;
    await load();
  } finally {
    saving.value = false;
  }
}
function preview(item: MessageTemplate) {
  previewTemplate.value = item;
  previewOpen.value = true;
}
onMounted(load);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="border-b px-5 py-4">
      <h1 class="m-0 text-lg font-semibold">{{ t('templatesTitle') }}</h1>
      <p class="mb-0 mt-1 text-sm text-muted-foreground">{{ t('templatesHint') }}</p>
    </header>
    <div class="px-5 pb-5">
      <ListPageToolbar class="py-4">
        <template #search>
          <a-form layout="inline" @submit.prevent="search">
            <a-form-item :label="t('keyword')">
              <a-input
                v-model:value="filters.keyword"
                allow-clear
                :placeholder="t('searchTemplates')"
              />
            </a-form-item>
            <a-form-item :label="t('status')">
              <a-select
                v-model:value="filters.status"
                allow-clear
                :placeholder="t('status')"
                style="width: 120px"
                :options="[
                  { label: t('enabled'), value: 1 },
                  { label: t('disabled'), value: 2 },
                ]"
              />
            </a-form-item>
            <a-form-item>
              <a-space>
                <a-button type="primary" html-type="submit">{{ t('search') }}</a-button>
                <a-button
                  @click="
                    filters.keyword = '';
                    filters.status = undefined;
                    search();
                  "
                >
                  {{ t('reset') }}
                </a-button>
              </a-space>
            </a-form-item>
          </a-form>
</template><template #actions>
          <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button><a-button v-if="canManage" type="primary" @click="edit()">
            {{ t('newTemplate') }}
          </a-button>
        </template>
      </ListPageToolbar>
      <a-table
        size="middle"
        row-key="id"
        :loading="loading"
        :columns="columns"
        :data-source="items"
        :pagination="pagination"
        :scroll="{ x: 1200 }"
        @change="
          (page: any) => {
            pagination.current = page.current;
            pagination.pageSize = page.pageSize;
            load();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <div class="font-medium">{{ record.name }}</div>
            <code class="text-xs text-muted-foreground">{{ record.code }}</code>
</template><template v-else-if="column.key === 'channels'">
            <a-tag v-for="channel in record.channels" :key="channel" class="!my-1">
              {{ t(channel) }}
            </a-tag>
</template><template v-else-if="column.key === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'default'">
              {{ t(record.status === 1 ? 'enabled' : 'disabled') }}
            </a-tag>
</template><template v-else-if="column.key === 'action'">
            <a-space>
              <a-button type="link" size="small" @click="preview(record)">
                {{ t('preview') }}
</a-button><a-button v-if="canManage" type="link" size="small" @click="edit(record)">
                {{ t('edit') }}
</a-button><a-button v-if="canManage" type="link" size="small" @click="edit(record, true)">
                {{ t('copy') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </div>
    <a-modal
      v-model:open="open"
      :title="form?.id ? t('editTemplate') : t('newTemplate')"
      :width="720"
      :confirm-loading="saving"
      @ok="save"
      @after-close="form = undefined"
    >
      <a-form v-if="form" layout="vertical" class="mt-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <a-form-item :label="t('templateName')" required>
            <a-input v-model:value="form.name" :maxlength="100" />
</a-form-item><a-form-item :label="t('templateCode')" required>
            <a-input v-model:value="form.code" :maxlength="80" placeholder="ops_notice" />
          </a-form-item>
        </div>
        <a-form-item :label="t('subject')" required>
          <a-input v-model:value="form.title" :maxlength="128" />
        </a-form-item>
        <a-form-item :label="t('content')" required>
          <a-textarea v-model:value="form.content" :rows="5" :maxlength="20000" /><span
            class="text-xs text-muted-foreground"
            >{{ $t('notification-center.variableHint', { placeholder: '${name}' }) }}</span>
        </a-form-item>
        <a-form-item :label="t('channel')">
          <a-checkbox-group
            v-model:value="form.channels"
            :options="
              notificationChannels.map((value) => ({
                value,
                label: t(value),
                disabled: value === 'inbox',
              }))
            "
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="1">{{ t('enabled') }}</a-radio><a-radio :value="2">{{ t('disabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="t('remark')">
          <a-textarea v-model:value="form.remark" :maxlength="500" :rows="2" />
        </a-form-item>
      </a-form>
    </a-modal>
    <TemplatePreview v-model:open="previewOpen" :template="previewTemplate" />
  </section>
</template>
