<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { FlowDetail, FlowProgress, FlowTask } from '#/api/flow-center';

import { computed, ref, toRaw, watch } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { actFlowApi, getFlowDetailApi, notifyFlowChanged } from '#/api/flow-center';
import ListPagination from '#/components/list-pagination.vue';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { withNote } from '#/utils/list-text';

import { peopleText, requestKey, statusColor, t, taskStatusText, timeText } from '../helpers';
import ActorSelect from './actor-select.vue';
import FlowForm from './flow-form.vue';
defineOptions({ name: 'FlowInstanceDetail' });
const props = defineProps<{ id: string }>();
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
// 审批要有办理权限；抄送不看办理权限派发，能打开详情就能标为已阅。
const canHandle = computed(() => hasAccessByCodes(['flow:task:handle']));
const myTasks = computed(
  () =>
    detail.value?.pendingTasks?.filter(
      (x) =>
        x.assigneeId === String(user.userInfo?.userId) &&
        x.status === 'pending' &&
        (x.kind === 'cc' || canHandle.value),
    ) || [],
);
// 自己发起的申请不能由自己换审批人，要请其他管理员处理。
const canReassign = computed(() => !!detail.value?.canManage && !mine.value);
// 停在某个审批节点上才有人可换；表单没有命中任何审批节点时没有。
const canReassignBlocked = computed(
  () =>
    canReassign.value &&
    detail.value?.instance.status === 'blocked' &&
    detail.value.instance.stepIndex < detail.value.config.steps.length,
);
// 转交、改派不能选自己、发起人和已经在当前节点里的人，后端也不收。
const excludedReceivers = computed(() => {
  if (!detail.value) return [];
  const { instance, progress } = detail.value;
  const people = progress[instance.stepIndex]?.people ?? [];
  return [
    String(user.userInfo?.userId),
    instance.initiatorId,
    ...people.map((person) => person.id),
  ];
});
const stepState = (status: FlowProgress['status']) =>
  ({
    blocked: 'error',
    current: 'process',
    done: 'finish',
    rejected: 'error',
    returned: 'error',
    skipped: 'wait',
    stopped: 'wait',
    waiting: 'wait',
  })[status];
const stepPeople = (step: FlowProgress) =>
  peopleText(
    step.people.map((person) => withNote(person.name, taskStatusText(person.status))),
    step.peopleTotal,
  );
// 每次请求加 1，只认最后发出的请求：上一张单子的结果晚到时不能盖掉当前这张。
let requests = 0;
async function load() {
  const current = ++requests;
  loading.value = true;
  try {
    pages.value.taskPage = 1;
    pages.value.eventPage = 1;
    const data = await getFlowDetailApi(props.id, pages.value);
    if (current !== requests) return;
    detail.value = data;
    form.value = structuredClone(toRaw(data.formData));
  } finally {
    if (current === requests) loading.value = false;
  }
}
async function loadHistory(
  kind: 'eventPage' | 'taskPage',
  page: number,
  pageSize = pages.value[`${kind}Size`],
) {
  const current = ++requests;
  loading.value = true;
  try {
    const next = { ...pages.value, [kind]: page, [`${kind}Size`]: pageSize };
    const data = await getFlowDetailApi(props.id, next);
    if (current !== requests) return;
    if (detail.value) {
      detail.value.tasks = data.tasks;
      detail.value.events = data.events;
      detail.value.taskTotal = data.taskTotal;
      detail.value.eventTotal = data.eventTotal;
    }
    pages.value = next;
  } finally {
    if (current === requests) loading.value = false;
  }
}
// 顶部铃铛和我的通知里用到时才加载这个组件，挂上来时已经是打开的，也要取数据。
watch(
  () => open.value,
  (v) => {
    if (!v) return;
    // 先清掉上一张单子：加载中或加载失败时还显示它的内容和按钮，操作就会发到新打开的这张上。
    detail.value = undefined;
    actionOpen.value = false;
    void load();
  },
  { immediate: true },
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
      id: detail.value.instance.id,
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
    notifyFlowChanged();
    await load();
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
        <div v-if="myTasks.length > 0" class="my-5 space-y-3">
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
          v-if="detail.instance.status === 'returned' && detail.instance.resubmitBy"
          class="my-5"
          type="warning"
          show-icon
          :message="t('resubmitBy', { time: timeText(detail.instance.resubmitBy) })"
        />
        <a-alert
          v-if="detail.instance.status === 'blocked'"
          class="my-5"
          type="warning"
          show-icon
          :message="detail.blockedReason || t('blocked')"
          :description="t('blockedHint')"
        />
        <a-alert
          v-if="detail.unavailableTasks?.length"
          class="my-5"
          type="warning"
          show-icon
          :message="t('unavailableHint')"
        >
          <template #description>
            <div
              v-for="item in detail.unavailableTasks"
              :key="item.id"
              class="mt-2 flex flex-wrap items-center justify-between gap-3"
            >
              <span>{{ item.stepName }} · {{ item.assigneeName }}</span>
              <a-button v-if="canReassign" size="small" @click="begin('reassign', item)">{{
                t('reassign')
              }}</a-button>
            </div>
            <p v-if="!canReassign" class="mt-2">{{ t('reassignOwnHint') }}</p>
          </template>
        </a-alert>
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
            <a-steps direction="vertical">
              <a-step
                v-for="(node, index) in detail.progress"
                :key="index"
                :title="node.name"
                :status="stepState(node.status)"
              >
                <template #description>
                  <div>
                    {{ t(`stepStatus.${node.status}`) }} · {{ t(node.kind) }} ·
                    {{ t(node.kind === 'cc' ? 'nonBlocking' : node.mode) }}
                  </div>
                  <div v-if="node.people.length > 0" class="mt-1">{{ stepPeople(node) }}</div>
                </template>
              </a-step></a-steps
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
                    {{ taskStatusText(record.status) }}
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
            <a-button v-if="canReassignBlocked" @click="begin('reassign')">
              {{ t('reassign') }} </a-button
            ><a-button v-if="detail.instance.status === 'blocked'" @click="begin('retry')">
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
        <a-form-item
          v-if="['reassign', 'transfer'].includes(action)"
          :label="t(action === 'reassign' ? 'reassignTo' : 'targetUser')"
          required
        >
          <ActorSelect
            v-model:value="target"
            purpose="handle"
            :exclude="excludedReceivers"
          /> </a-form-item
        ><a-form-item
          :label="t('comment')"
          :required="['reassign', 'reject', 'return', 'terminate', 'transfer'].includes(action)"
        >
          <a-textarea v-model:value="comment" :rows="4" :maxlength="2000" />
        </a-form-item>
      </a-form>
    </a-modal>
  </a-drawer>
</template>
