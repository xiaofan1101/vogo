<script setup lang="ts">
import type { AlertBot, AlertBotSave, BotPlatform } from '#/api/bot';

import { computed, ref, watch } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  botPlatforms,
  createAlertBotApi,
  deleteAlertBotApi,
  getAlertBotsApi,
  setAlertBotStatusApi,
  updateAlertBotApi,
} from '#/api/bot';
import BotConfigForm from '#/components/bot-config/bot-config-form.vue';
import { botFormFrom, missingBotField } from '#/components/bot-config/form';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'AlertBotManager' });

const emit = defineEmits<{ changed: [] }>();
/** 系统监控告警和任务中心告警共用的告警机器人，从「系统监控 → 告警规则」和「任务中心 → 任务告警」打开。 */
const open = defineModel<boolean>('open', { required: true });
const loading = ref(false);
const saving = ref(false);
const items = ref<AlertBot[]>([]);
const editorOpen = ref(false);
const current = ref<AlertBot>();
const form = ref<AlertBotSave>(emptyForm());

const columns = computed(() => [
  { dataIndex: 'name', title: $t('bot.name'), width: LIST_WIDTH.name },
  { key: 'platform', title: $t('bot.platform'), width: 120 },
  { key: 'ways', title: $t('bot.ways'), width: 220 },
  { dataIndex: 'status', title: $t('bot.status'), width: LIST_WIDTH.status },
  createActionColumn(2),
]);

function emptyForm(): AlertBotSave {
  return { config: botFormFrom('feishu'), name: '', remark: '', status: 1 };
}

async function load() {
  loading.value = true;
  try {
    const data = await getAlertBotsApi();
    items.value = data.items ?? [];
  } finally {
    loading.value = false;
  }
}
watch(open, (visible) => visible && load(), { immediate: true });

function edit(record?: AlertBot) {
  current.value = record;
  form.value = record
    ? {
        config: botFormFrom(record.config.platform, record.config),
        name: record.name,
        remark: record.remark,
        status: record.status,
      }
    : emptyForm();
  editorOpen.value = true;
}
function changePlatform(platform: BotPlatform) {
  form.value.config = botFormFrom(platform);
}
async function save() {
  const missing = form.value.name.trim()
    ? missingBotField(form.value.config, current.value?.config)
    : 'bot.nameRequired';
  if (missing) {
    message.warning($t(missing));
    return;
  }
  saving.value = true;
  try {
    await (current.value
      ? updateAlertBotApi({ ...form.value, id: current.value.id })
      : createAlertBotApi(form.value));
    message.success($t('bot.saved'));
    editorOpen.value = false;
    await reload();
  } finally {
    saving.value = false;
  }
}
async function reload() {
  await load();
  emit('changed');
}
async function changeStatus(record: AlertBot, enabled: boolean) {
  await setAlertBotStatusApi([record.id], enabled ? 1 : 2);
  await reload();
}
function remove(record: AlertBot) {
  Modal.confirm({
    content: $t('bot.deleteConfirm', { name: record.name }),
    title: $t('common.delete'),
    async onOk() {
      await deleteAlertBotApi([record.id]);
      await reload();
    },
  });
}
</script>

<template>
  <a-drawer v-model:open="open" :title="$t('bot.alertBots')" :width="860">
    <template #extra>
      <ListCreateButton @click="edit()">{{ $t('bot.add') }}</ListCreateButton>
    </template>
    <a-alert class="mb-4" type="info" show-icon :message="$t('bot.alertBotsHint')" />
    <a-table
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="false"
      :scroll="{ x: 'max-content' }"
      row-key="id"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'platform'">
          {{ $t(`bot.platforms.${record.config.platform}`) }}
        </template>
        <template v-else-if="column.key === 'ways'">
          <a-tag v-if="record.config.webhook.enabled">{{ $t('bot.webhookTitle') }}</a-tag>
          <a-tag v-if="record.config.app.enabled">{{ $t('bot.appTitle') }}</a-tag>
        </template>
        <TableStatusSwitch
          v-else-if="column.dataIndex === 'status'"
          :checked="record.status === 1"
          :request="(checked: boolean) => changeStatus(record, checked)"
        />
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'edit', label: $t('common.edit'), run: () => edit(record) },
            {
              key: 'delete',
              label: $t('common.delete'),
              danger: true,
              run: () => remove(record),
            },
          ]"
        />
      </template>
    </a-table>
    <FormDrawer
      v-model:open="editorOpen"
      :confirm-loading="saving"
      :title="current ? $t('bot.edit') : $t('bot.add')"
      icon="lucide:bot"
      @ok="save"
    >
      <a-form layout="vertical" :model="form">
        <FormSection :title="$t('formLayout.basic')" icon="lucide:settings">
          <a-form-item :label="$t('bot.name')" required>
            <a-input v-model:value="form.name" :maxlength="100" />
          </a-form-item>
          <a-form-item :label="$t('bot.platform')" required>
            <a-select
              :disabled="Boolean(current)"
              :value="form.config.platform"
              :options="
                botPlatforms.map((value) => ({ label: $t(`bot.platforms.${value}`), value }))
              "
              @change="(value: unknown) => changePlatform(value as BotPlatform)"
            />
          </a-form-item>
          <a-form-item class="field-wide" :label="$t('bot.remark')">
            <a-input v-model:value="form.remark" :maxlength="500" />
          </a-form-item>
        </FormSection>
        <BotConfigForm
          v-if="editorOpen"
          :key="form.config.platform"
          v-model:value="form.config"
          :config-id="current?.id"
          owner="alert"
          :saved="current?.config"
        />
      </a-form>
    </FormDrawer>
  </a-drawer>
</template>
