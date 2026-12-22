<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { FlowDetail, FlowTask } from '#/api/flow-center';

import { computed, ref, toRaw, watch } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { actFlowApi, getFlowDetailApi } from '#/api/flow-center';
import ListPagination from '#/components/list-pagination.vue';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { requestKey, statusColor, t, timeText } from '../helpers';
import ActorSelect from './actor-select.vue';
import FlowForm from './flow-form.vue';
defineOptions({ name: 'FlowInstanceDetail' });
const props = defineProps<{ id: string }>();
const emit = defineEmits<{ changed: [] }>();
const open = defineModel<boolean>('open', { required: true });
const user = useUserStore();
const { hasAccessByCodes } = useAccess();
const detail = ref<FlowDetail>();
const loading = ref(false);
const saving = ref(false);
const action = ref('');
const actionOpen = ref(false);
const comment = ref('');
const target = ref<string>();
const task = ref<FlowTask>();
const form = ref<Record<string, any>>({});
const key = ref('');
const pages = ref({ taskPage: 1, taskPageSize: 10, eventPage: 1, eventPageSize: 10 });
const mine = computed(() => String(user.userInfo?.userId) === detail.value?.instance.initiatorId);
const active = computed(() =>
  ['blocked', 'returned', 'running'].includes(detail.value?.instance.status || ''),
);
const myTasks = computed(
  () =>
    detail.value?.pendingTasks?.filter(
      (x) => x.assigneeId === String(user.userInfo?.userId) && x.status === 'pending',
    ) || [],
);
async function load() {
  loading.value = true;
  try {
    pages.value.taskPage = 1;
    pages.value.eventPage = 1;
    detail.value = await getFlowDetailApi(props.id, pages.value);
    form.value = structuredClone(toRaw(detail.value.formData));
  } finally {
    loading.value = false;
  }
}
async function loadHistory(
  kind: 'eventPage' | 'taskPage',
  page: number,
  pageSize = pages.value[`${kind}Size`],
) {
  loading.value = true;
  try {
    const next = { ...pages.value, [kind]: page, [`${kind}Size`]: pageSize };
    const data = await getFlowDetailApi(props.id, next);
    if (detail.value) {
      detail.value.tasks = data.tasks;
      detail.value.events = data.events;
      detail.value.taskTotal = data.taskTotal;
      detail.value.eventTotal = data.eventTotal;
    }
    pages.value = next;
  } finally {
    loading.value = false;
  }
}
watch(
  () => open.value,
  (v) => {
    if (v) void load();
  },
);
function begin(value: string, selected?: FlowTask) {
  action.value = value;
  task.value = selected;
  comment.value = '';
  target.value = undefined;
  key.value = requestKey();
  actionOpen.value = true;
}
async function submit() {
  if (!detail.value) return;
  saving.value = true;
  try {
    await actFlowApi({
      id: props.id,
      revision: detail.value.instance.revision,
      taskId: task.value?.id,
      action: action.value,
      comment: comment.value,
      targetUserId: target.value,
      requestKey: key.value,
      formData: action.value === 'resubmit' ? form.value : undefined,
    });
    actionOpen.value = false;
    message.success(t('actionDone'));
    await load();
    emit('changed');
  } finally {
    saving.value = false;
  }
}
const columns = computed(() => [
  { title: t('nodeName'), key: 'nodeName', dataIndex: 'stepName', width: 200, ellipsis: true },
  { title: t('assignee'), key: 'assignee', dataIndex: 'assigneeName', width: 160, ellipsis: true },
  { title: t('round'), key: 'round', dataIndex: 'round', width: 90, ellipsis: true },
  { title: t('dueAt'), key: 'dueAt', width: LIST_WIDTH.dateTime, ellipsis: true },
  { title: t('completedAt'), key: 'completedAt', width: LIST_WIDTH.dateTime, ellipsis: true },
  { title: t('status'), key: 'status', width: 120 },
]);
</script>
<template>
  <a-drawer
    :open="open"
    :title="t('detail')"
    width="min(1060px, 100vw)"
    :destroy-on-close="true"
    @close="open = false"
  >
    <a-spin :spinning="loading">
      <template v-if="detail">
        <header class="mb-5 flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 class="text-xl font-semibold">{{ detail.instance.title }}</h2>
            <p class="mt-2 text-muted-foreground">
              {{ detail.instance.number }} · {{ detail.instance.flowName }} · v{{
                detail.instance.version
              }}
            </p>
          </div>
          <a-tag :color="statusColor(detail.instance.status)">
            {{ t(detail.instance.status) }}
          </a-tag>
        </header>
        <a-descriptions bordered :column="2" size="small">
          <a-descriptions-item :label="t('initiator')">
            {{ detail.instance.initiatorName }} </a-descriptions-item
          ><a-descriptions-item :label="t('priority')">
            {{ t(detail.instance.priority) }} </a-descriptions-item
          ><a-descriptions-item :label="t('createdAt')">
            {{ timeText(detail.instance.createdAt) }} </a-descriptions-item
          ><a-descriptions-item :label="t('endedAt')">
            {{ timeText(detail.instance.endedAt) }} </a-descriptions-item
          ><a-descriptions-item :label="t('businessKey')">
            {{ detail.instance.businessKey || '—' }} </a-descriptions-item
          ><a-descriptions-item :label="t('round')">
            {{ detail.instance.round }}
          </a-descriptions-item>
        </a-descriptions>
        <div v-if="hasAccessByCodes(['flow:task:handle'])" class="my-5 space-y-3">
          <article
            v-for="item in myTasks"
            :key="item.id"
            class="flex flex-wrap items-center justify-between gap-3 rounded border border-primary/30 bg-primary/5 p-4"
          >
            <div>
              <strong>{{ item.stepName }}</strong>
              <p class="mt-1 text-xs text-muted-foreground">
                {{ t(item.kind) }} · {{ t('dueAt') }} {{ timeText(item.dueAt) }}
              </p>
            </div>
            <a-space v-if="item.kind === 'approval' && detail.instance.status === 'running'" wrap>
              <a-button type="primary" @click="begin('approve', item)">{{ t('approve') }}</a-button
              ><a-button @click="begin('return', item)">{{ t('return') }}</a-button
              ><a-button @click="begin('transfer', item)">{{ t('transfer') }}</a-button
              ><a-button danger @click="begin('reject', item)">
                {{ t('reject') }}
              </a-button> </a-space
            ><a-button v-else-if="item.kind === 'cc'" type="primary" @click="begin('read', item)">
              {{ t('markRead') }}
            </a-button>
          </article>
        </div>
        <a-alert
          v-if="detail.instance.status === 'blocked'"
          class="my-5"
          type="warning"
          show-icon
          :message="t('blockedHint')"
        />
        <a-tabs>
          <a-tab-pane key="form" :tab="t('application')">
            <FlowForm
              v-model:value="form"
              :fields="detail.config.fields"
              :disabled="
                !(mine && detail.instance.status === 'returned' && hasAccessByCodes(['flow:start']))
              "
            />
          </a-tab-pane>
          <a-tab-pane key="progress" :tab="t('progress')">
            <a-steps
              direction="vertical"
              :current="detail.instance.stepIndex"
              :status="
                ['blocked', 'rejected'].includes(detail.instance.status) ? 'error' : 'process'
              "
            >
              <a-step
                v-for="node in detail.config.steps"
                :key="node.key"
                :title="node.name"
                :description="`${t(node.kind)} · ${t(node.kind === 'cc' ? 'nonBlocking' : node.mode)}`"
              /> </a-steps
            ><a-divider>{{ t('tasks') }}</a-divider
            ><a-table
              :columns="columns"
              :data-source="detail.tasks"
              row-key="id"
              :pagination="{
                current: pages.taskPage,
                pageSize: pages.taskPageSize,
                total: detail.taskTotal,
              }"
              @change="
                (p: TablePaginationConfig) => loadHistory('taskPage', p.current ?? 1, p.pageSize)
              "
              size="small"
              :scroll="{ x: 910 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'">
                  <a-tag :color="statusColor(record.status)">
                    {{ t(record.status) }}
                  </a-tag>
                </template>
                <template v-else-if="column.key === 'dueAt' || column.key === 'completedAt'">
                  {{ timeText(record[column.key]) }}
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="history" :tab="t('history')">
            <a-timeline class="pt-3">
              <a-timeline-item v-for="event in detail.events" :key="event.id">
                <div class="flex justify-between gap-3">
                  <strong>{{ event.actorName || t('system') }} · {{ t(event.action) }}</strong
                  ><time class="text-xs text-muted-foreground">{{
                    timeText(event.createdAt)
                  }}</time>
                </div>
                <p class="mt-2 whitespace-pre-wrap text-muted-foreground">
                  {{ event.comment }}
                </p>
              </a-timeline-item>
            </a-timeline>
            <ListPagination
              :loading="loading"
              :current="pages.eventPage"
              :page-size="pages.eventPageSize"
              :total="detail.eventTotal"
              @change="(page: number, size: number) => loadHistory('eventPage', page, size)"
            />
          </a-tab-pane>
        </a-tabs>
      </template> </a-spin
    ><template #footer>
      <div class="flex flex-wrap justify-between gap-3">
        <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button
        ><a-space wrap>
          <template v-if="mine && hasAccessByCodes(['flow:start'])">
            <a-button
              v-if="detail?.instance.status === 'returned'"
              type="primary"
              @click="begin('resubmit')"
            >
              {{ t('resubmit') }} </a-button
            ><a-button v-if="detail?.instance.status === 'running'" @click="begin('remind')">
              {{ t('remind') }} </a-button
            ><a-button v-if="active" danger @click="begin('cancel')">
              {{ t('cancel') }}
            </a-button> </template
          ><template v-if="detail?.canManage">
            <a-button v-if="detail.instance.status === 'blocked'" @click="begin('retry')">
              {{ t('retry') }} </a-button
            ><a-button v-if="active" danger @click="begin('terminate')">
              {{ t('terminate') }}
            </a-button>
          </template>
        </a-space>
      </div>
    </template>
    <a-modal
      centered
      v-model:open="actionOpen"
      :title="action ? t(action) : t('actions')"
      :confirm-loading="saving"
      :mask-closable="false"
      @ok="submit"
    >
      <p class="mb-4">{{ t(`${action}Hint`) }}</p>
      <a-form layout="vertical">
        <a-form-item v-if="action === 'transfer'" :label="t('targetUser')" required>
          <ActorSelect v-model:value="target" /> </a-form-item
        ><a-form-item
          :label="t('comment')"
          :required="['reject', 'return', 'terminate', 'transfer'].includes(action)"
        >
          <a-textarea v-model:value="comment" :rows="4" :maxlength="2000" />
        </a-form-item>
      </a-form>
    </a-modal>
  </a-drawer>
</template>
