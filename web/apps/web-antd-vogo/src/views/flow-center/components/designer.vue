<script setup lang="ts">
import type {
  FlowConfig,
  FlowDefinition,
  FlowField,
  FlowStep,
  FlowVersion,
} from '#/api/flow-center';

import { computed, ref, toRaw, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  createFlowDefinitionApi,
  getFlowDefinitionApi,
  publishFlowDefinitionApi,
  updateFlowDefinitionApi,
} from '#/api/flow-center';

import { requestKey, t, timeText } from '../helpers';
import ActorSelect from './actor-select.vue';
import FlowForm from './flow-form.vue';
defineOptions({ name: 'FlowDesigner' });
const props = defineProps<{ id: string }>();
const emit = defineEmits<{ saved: [] }>();
const open = defineModel<boolean>('open', { required: true });
const { hasAccessByCodes } = useAccess();
const editable = computed(() => hasAccessByCodes(['flow:definition:manage']));
const empty = (): FlowDefinition => ({
  id: '0',
  code: '',
  name: '',
  category: '',
  description: '',
  enabled: false,
  revision: 0,
  publishedVersionId: '0',
  unpublishedChanges: false,
  updatedAt: '',
  roleIds: [],
  config: { fields: [], steps: [] },
});
const draft = ref<FlowDefinition>(empty());
const versions = ref<FlowVersion[]>([]);
const selected = ref(0);
const tab = ref('base');
const loading = ref(false);
const saving = ref(false);
const baseline = ref('');
const preview = ref<Record<string, any>>({});
const dirty = computed(() => JSON.stringify(draft.value) !== baseline.value);
const draftState = computed(() => {
  if (dirty.value) return t('unsaved');
  return t(draft.value.unpublishedChanges ? 'unpublishedChanges' : 'savedState');
});
const step = computed(() => draft.value.config.steps[selected.value]);
const types: FlowField['type'][] = ['text', 'textarea', 'integer', 'datetime', 'select', 'boolean'];
const ready = ref(false);
// 每次打开加 1，只认当前这次打开的结果：上一个流程的加载、保存结果晚到时不能盖掉新打开的。
let opened = 0;
function show(definition: FlowDefinition, history: FlowVersion[]) {
  draft.value = definition;
  draft.value.roleIds ??= [];
  draft.value.config.fields ??= [];
  draft.value.config.steps ??= [];
  versions.value = history;
  baseline.value = JSON.stringify(draft.value);
}
async function reread(id: string, current: number) {
  const data = await getFlowDefinitionApi(id);
  if (current !== opened) return false;
  show(data.definition, data.versions);
  return true;
}
async function load() {
  const current = ++opened;
  // 先清掉上一个流程：加载中或加载失败时还显示它，改的、存的就是上一个流程。
  show(empty(), []);
  selected.value = 0;
  tab.value = 'base';
  ready.value = props.id === '0';
  loading.value = !ready.value;
  if (ready.value) return;
  try {
    if (await reread(props.id, current)) ready.value = true;
  } finally {
    if (current === opened) loading.value = false;
  }
}
watch(
  () => open.value,
  (value) => {
    if (value) void load();
  },
);
function close() {
  if (dirty.value && editable.value) {
    Modal.confirm({
      title: t('discardTitle'),
      content: t('discardHint'),
      onOk() {
        open.value = false;
      },
    });
  } else open.value = false;
}
async function save() {
  const current = opened;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = draft.value;
    const { id } =
      recordId && recordId !== '0'
        ? await updateFlowDefinitionApi({ ...writeFields, id: recordId })
        : await createFlowDefinitionApi(writeFields);
    if (current === opened) {
      draft.value.id = id;
      await reread(id, current);
    }
    message.success(t('saved'));
    emit('saved');
  } finally {
    saving.value = false;
  }
}
function publish() {
  Modal.confirm({
    title: t('publishTitle'),
    content: t('publishHint'),
    async onOk() {
      const current = opened;
      const { id, revision } = draft.value;
      saving.value = true;
      try {
        await publishFlowDefinitionApi(id, revision);
        if (current === opened) await reread(id, current);
        message.success(t('published'));
        emit('saved');
      } finally {
        saving.value = false;
      }
    },
  });
}
function addField() {
  draft.value.config.fields.push({
    key: `field_${requestKey().slice(0, 8)}`,
    label: t('newField'),
    type: 'text',
    required: false,
  });
}
function addStep(kind: FlowStep['kind']) {
  draft.value.config.steps.push({
    key: `step_${requestKey().slice(0, 8)}`,
    name: t(kind),
    kind,
    mode: 'all',
    assigneeType: 'users',
    userIds: [],
    roleIds: [],
    dueHours: 0,
  });
  selected.value = draft.value.config.steps.length - 1;
}
function move(index: number, delta: number) {
  const steps = draft.value.config.steps;
  const target = index + delta;
  if (target < 0 || target >= steps.length) return;
  const value = steps.splice(index, 1)[0];
  if (value) steps.splice(target, 0, value);
  selected.value = target;
}
function removeStep() {
  draft.value.config.steps.splice(selected.value, 1);
  selected.value = Math.max(0, selected.value - 1);
}
function condition(enabled: boolean) {
  if (!step.value) return;
  step.value.condition = enabled ? { field: '', operator: 'eq', value: '' } : undefined;
}
// 日期时间不能做条件：只能比较是否等于某一刻，几乎不会成立，后端不让发布。
const conditionFields = computed(() =>
  draft.value.config.fields.filter((field) => field.type !== 'datetime'),
);
const conditionField = computed(() =>
  conditionFields.value.find((field) => field.key === step.value?.condition?.field),
);
// 大小比较只支持整数，其他字段只给「等于」「不等于」。
const operators = computed(() =>
  conditionField.value && conditionField.value.type !== 'integer'
    ? ['eq', 'neq']
    : ['eq', 'neq', 'gt', 'gte', 'lt', 'lte'],
);
// 开关和下拉字段只能和它可能出现的值比较，改成从这些值里选；其他字段返回 undefined，手工填写。
const conditionValues = computed(() => {
  const field = conditionField.value;
  if (field?.type === 'boolean') {
    return [
      { label: t('yes'), value: 'true' },
      { label: t('no'), value: 'false' },
    ];
  }
  if (field?.type === 'select') {
    return (field.options ?? []).map((value) => ({ label: value, value }));
  }
  return undefined;
});
// 不在可选值里的（字段改过类型或选项）显示为未选，要重新选。
const conditionValue = computed(() => {
  const value = step.value?.condition?.value;
  return conditionValues.value?.some((item) => item.value === value) ? value : undefined;
});
function selectConditionField(key: string) {
  const current = step.value?.condition;
  if (!current) return;
  current.field = key;
  current.value = '';
  if (!operators.value.includes(current.operator)) current.operator = 'eq';
}
function useVersion(config: FlowConfig) {
  Modal.confirm({
    title: t('copyVersionTitle'),
    content: t('copyVersionHint'),
    onOk() {
      draft.value.config = structuredClone(toRaw(config));
      selected.value = 0;
      tab.value = 'steps';
    },
  });
}
</script>
<template>
  <a-drawer
    :open="open"
    :title="draft.name || t(id === '0' ? 'newDefinition' : 'design')"
    width="min(1240px, 100vw)"
    :mask-closable="false"
    :destroy-on-close="true"
    @close="close"
  >
    <a-spin :spinning="loading">
      <a-tabs v-if="ready" v-model:active-key="tab">
        <a-tab-pane key="base" :tab="t('base')">
          <a-form layout="vertical" class="grid gap-x-6 md:grid-cols-2" :disabled="!editable">
            <a-form-item :label="t('name')" required>
              <a-input v-model:value="draft.name" :maxlength="128" /> </a-form-item
            ><a-form-item :label="t('code')" required>
              <a-input v-model:value="draft.code" :maxlength="80" :placeholder="t('codeHint')" />
            </a-form-item>
            <a-form-item :label="t('category')">
              <a-input v-model:value="draft.category" :maxlength="80" /> </a-form-item
            ><a-form-item :label="t('enabled')">
              <a-switch v-model:checked="draft.enabled" />
            </a-form-item>
            <a-form-item :label="t('description')" class="md:col-span-2">
              <a-textarea v-model:value="draft.description" :maxlength="1000" :rows="3" />
            </a-form-item>
            <a-form-item :label="t('launchRoles')" class="md:col-span-2">
              <ActorSelect
                v-model:value="draft.roleIds"
                kind="roles"
                multiple
                :disabled="!editable"
              />
              <p class="mt-2 text-muted-foreground">{{ t('grantHint') }}</p>
            </a-form-item>
          </a-form>
        </a-tab-pane>
        <a-tab-pane key="form" :tab="t('formDesigner')">
          <div class="mb-4 flex justify-between">
            <span>{{ t('formHint') }}</span
            ><a-button
              v-if="editable"
              :disabled="draft.config.fields.length >= 50"
              @click="addField"
            >
              {{ t('addField') }}
            </a-button>
          </div>
          <a-empty v-if="!draft.config.fields.length" :description="t('noFields')" />
          <div
            v-for="(field, index) in draft.config.fields"
            :key="index"
            class="mb-3 rounded border p-4"
          >
            <div class="grid gap-3 md:grid-cols-4">
              <a-input
                v-model:value="field.label"
                :disabled="!editable"
                :placeholder="t('fieldLabel')"
                :aria-label="t('fieldLabel')"
              /><a-input
                v-model:value="field.key"
                :disabled="!editable"
                :placeholder="t('fieldKey')"
                :aria-label="t('fieldKey')"
              /><a-select
                v-model:value="field.type"
                :disabled="!editable"
                :options="types.map((value) => ({ value, label: t(value) }))"
              />
              <div class="flex items-center justify-between">
                <a-checkbox v-model:checked="field.required" :disabled="!editable">
                  {{ t('required') }} </a-checkbox
                ><a-button
                  v-if="editable"
                  danger
                  type="text"
                  @click="draft.config.fields.splice(index, 1)"
                >
                  {{ t('remove') }}
                </a-button>
              </div>
            </div>
            <a-select
              v-if="field.type === 'select'"
              v-model:value="field.options"
              mode="tags"
              :disabled="!editable"
              :placeholder="t('optionsHint')"
              class="mt-3 w-full"
            />
          </div>
          <a-divider>{{ t('formPreview') }}</a-divider
          ><FlowForm v-model:value="preview" :fields="draft.config.fields" />
        </a-tab-pane>
        <a-tab-pane key="steps" :tab="t('stepDesigner')">
          <a-alert class="mb-4" type="info" show-icon :message="t('stepHint')" />
          <div class="grid gap-6 md:grid-cols-[300px_1fr]">
            <div class="rounded-lg bg-muted/40 p-5">
              <div class="mb-4 text-center font-medium">{{ t('flowStart') }}</div>
              <template v-for="(node, index) in draft.config.steps" :key="node.key">
                <div class="mb-2 text-center text-muted-foreground">↓</div>
                <button
                  type="button"
                  class="w-full rounded-md border bg-card p-4 text-start transition-colors"
                  :class="selected === index ? 'border-primary ring-1 ring-primary' : ''"
                  @click="selected = index"
                >
                  <div class="mb-2 flex justify-between">
                    <a-tag :color="node.kind === 'approval' ? 'blue' : 'purple'">
                      {{ t(node.kind) }} </a-tag
                    ><span class="text-muted-foreground">{{ index + 1 }}</span>
                  </div>
                  <strong>{{ node.name }}</strong>
                  <div class="mt-2 text-xs text-muted-foreground">
                    {{ t(node.assigneeType) }} ·
                    {{ t(node.kind === 'cc' ? 'nonBlocking' : node.mode)
                    }}<span v-if="node.condition"> · {{ t('conditional') }}</span>
                  </div>
                </button>
              </template>
              <div v-if="editable" class="my-5 flex flex-wrap justify-center gap-2">
                <a-button :disabled="draft.config.steps.length >= 50" @click="addStep('approval')">
                  + {{ t('approval') }} </a-button
                ><a-button :disabled="draft.config.steps.length >= 50" @click="addStep('cc')">
                  + {{ t('cc') }}
                </a-button>
              </div>
              <div class="mt-4 text-center font-medium">{{ t('flowEnd') }}</div>
            </div>
            <div v-if="step" class="rounded-lg border p-5">
              <div class="mb-5 flex items-center justify-between">
                <h3 class="text-base font-semibold">{{ t('nodeSettings') }}</h3>
                <a-space v-if="editable">
                  <a-button :disabled="selected === 0" @click="move(selected, -1)">
                    {{ t('up') }} </a-button
                  ><a-button
                    :disabled="selected === draft.config.steps.length - 1"
                    @click="move(selected, 1)"
                  >
                    {{ t('down') }} </a-button
                  ><a-button danger @click="removeStep">{{ t('remove') }}</a-button>
                </a-space>
              </div>
              <a-form layout="vertical" :disabled="!editable">
                <a-form-item :label="t('nodeName')" required>
                  <a-input v-model:value="step.name" :maxlength="80" /> </a-form-item
                ><a-form-item :label="t('fieldKey')">
                  <a-input v-model:value="step.key" :maxlength="80" /> </a-form-item
                ><a-form-item :label="t('assignees')">
                  <a-radio-group
                    v-model:value="step.assigneeType"
                    :options="
                      (step.kind === 'approval'
                        ? ['users', 'roles', 'deptLeader']
                        : ['users', 'roles', 'initiator', 'deptLeader']
                      ).map((value) => ({ value, label: t(value) }))
                    "
                  />
                </a-form-item>
                <a-form-item v-if="step.assigneeType === 'users'">
                  <ActorSelect
                    v-model:value="step.userIds"
                    multiple
                    :purpose="step.kind === 'approval' ? 'handle' : 'view'"
                    :disabled="!editable"
                  /> </a-form-item
                ><a-form-item v-if="step.assigneeType === 'roles'">
                  <ActorSelect
                    v-model:value="step.roleIds"
                    kind="roles"
                    multiple
                    :disabled="!editable"
                  />
                </a-form-item>
                <p v-if="step.assigneeType === 'deptLeader'" class="mb-6 text-muted-foreground">
                  {{ t('deptLeaderHint') }}
                </p>
                <a-form-item v-if="step.kind === 'approval'" :label="t('voteMode')">
                  <a-radio-group
                    v-model:value="step.mode"
                    :options="['all', 'any'].map((value) => ({ value, label: t(value) }))"
                  /> </a-form-item
                ><a-form-item v-if="step.kind === 'approval'" :label="t('dueHours')">
                  <a-input-number v-model:value="step.dueHours" :min="0" :max="8760" /><span
                    class="ms-3 text-muted-foreground"
                    >{{ t('dueHint') }}</span
                  >
                </a-form-item>
                <a-form-item :label="t('conditional')">
                  <a-switch
                    :checked="!!step.condition"
                    @change="(checked: unknown) => condition(!!checked)"
                  /> </a-form-item
                ><template v-if="step.condition">
                  <div class="grid grid-cols-2 gap-3">
                    <a-select
                      :value="conditionField?.key"
                      :placeholder="t('fieldLabel')"
                      :options="conditionFields.map((f) => ({ value: f.key, label: f.label }))"
                      @change="(key: unknown) => selectConditionField(String(key))"
                    /><a-select
                      v-model:value="step.condition.operator"
                      :options="operators.map((value) => ({ value, label: t(value) }))"
                    />
                  </div>
                  <a-select
                    v-if="conditionValues"
                    :value="conditionValue"
                    class="mt-3 w-full"
                    :placeholder="t('compareValue')"
                    :options="conditionValues"
                    @change="
                      (value: unknown) => step?.condition && (step.condition.value = String(value))
                    "
                  />
                  <a-input
                    v-else
                    v-model:value="step.condition.value"
                    class="mt-3"
                    :placeholder="t('compareValue')"
                  />
                  <p class="mt-2 text-muted-foreground">{{ t('conditionHint') }}</p>
                </template>
              </a-form>
            </div>
            <a-empty v-else :description="t('addStepHint')" />
          </div>
        </a-tab-pane>
        <a-tab-pane key="versions" :tab="t('versions')">
          <a-alert class="mb-4" show-icon :message="t('versionHint')" /><a-list
            :data-source="versions"
          >
            <template #renderItem="{ item }">
              <a-list-item>
                <a-list-item-meta
                  :title="`${item.name} · v${item.version}`"
                  :description="timeText(item.createdAt)"
                /><a-tag v-if="item.id === draft.publishedVersionId" color="green">
                  {{ t('currentVersion') }} </a-tag
                ><a-button v-if="editable" @click="useVersion(item.config)">
                  {{ t('copyAsDraft') }}
                </a-button>
              </a-list-item>
            </template>
          </a-list>
        </a-tab-pane>
      </a-tabs> </a-spin
    ><template #footer>
      <div class="flex items-center justify-between">
        <span class="text-muted-foreground">{{ draftState }}</span
        ><a-space>
          <a-button @click="close">{{ t('close') }}</a-button
          ><a-button
            v-if="hasAccessByCodes(['flow:definition:publish'])"
            :disabled="draft.id === '0' || dirty || loading"
            :loading="saving"
            @click="publish"
          >
            {{ t('publish') }} </a-button
          ><a-button
            v-if="editable"
            type="primary"
            :disabled="!dirty || loading"
            :loading="saving"
            @click="save"
          >
            {{ t('saveDraft') }}
          </a-button>
        </a-space>
      </div>
    </template>
  </a-drawer>
</template>
