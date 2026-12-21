<script setup lang="ts">
import type { AsyncComponentLoader, Component } from 'vue';

import type {
  DeptIndex,
  PermissionChange,
  PermissionDraft,
  PermissionSection,
} from './permission-draft';

import type { RoleApi } from '#/api/system/role';

import {
  computed,
  defineAsyncComponent,
  h,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  watch,
} from 'vue';
import { onBeforeRouteLeave } from 'vue-router';

import { IconifyIcon } from '@vben/icons';

import { message, Modal, Spin, theme } from 'ant-design-vue';
import dayjs from 'dayjs';

import { DEPT_PAGE_SIZE } from '#/api/system/dept';
import {
  createRolePermissionsApi,
  getRoleDepartmentsApi,
  getRoleWorkspaceApi,
  updateRolePermissionsApi,
} from '#/api/system/role';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import { refreshFieldAccess, useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { createFutureDateRangePresets } from '#/utils/date-picker-presets';

import { fieldChangeTitle } from './field-resource-titles';
import {
  copyDraftFromWorkspace,
  draftFromWorkspace,
  permissionChanges,
  revertPermissionChange,
} from './permission-draft';

import './permission-workspace.css';

defineOptions({ name: 'RoleEdit' });
// copyFrom 只在新建时使用：以该角色的权限配置作为新角色的初稿。
const props = defineProps<{ copyFrom?: RoleApi.Item; record?: RoleApi.Item }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
function permissionPanel<T extends Component>(loader: AsyncComponentLoader<T>) {
  return defineAsyncComponent<T>({
    loader,
    delay: 100,
    loadingComponent: { render: () => h(Spin, { class: 'workspace-loading' }) },
  });
}
const FunctionPermissions = permissionPanel(() => import('./function-permissions.vue'));
const DataPermissions = permissionPanel(() => import('./data-permissions.vue'));
const FieldPermissions = permissionPanel(() => import('./field-permissions.vue'));
const APIPermissions = permissionPanel(() => import('./api-permissions.vue'));
const access = useFieldAccess('system:role');
const text = (key: string) => $t(`role-permissions.${key}`);
const { token } = theme.useToken();
const colors = computed(() => ({
  '--permission-bg': token.value.colorBgContainer,
  '--permission-muted-bg': token.value.colorFillAlter,
  '--permission-border': token.value.colorBorderSecondary,
  '--permission-text': token.value.colorText,
  '--permission-muted': token.value.colorTextSecondary,
  '--permission-primary': token.value.colorPrimary,
  '--permission-selected': token.value.colorPrimaryBg,
}));
const baseline = ref<PermissionDraft>();
const draft = ref<PermissionDraft>();
// Catalogs are read-only snapshots; avoid proxying every menu and field during rendering.
const workspace = shallowRef<RoleApi.Workspace>();
const conflict = ref(false);
const history = ref<PermissionDraft[]>([]);
const loadFailed = ref(false);
const loading = ref(false);
const saving = ref(false);
const previewOpen = ref(false);
const tab = ref<PermissionSection>('basic');
const tabs: PermissionSection[] = ['basic', 'features', 'data', 'fields', 'api'];
type ValidityMode = 'limited' | 'permanent';
const validityMode = ref<ValidityMode>('permanent');
const futureDateRangePresets = computed(() => createFutureDateRangePresets());
const validityRange = computed<[null | string, null | string]>({
  get: (): [null | string, null | string] => [
    draft.value?.validFrom || null,
    draft.value?.validUntil || null,
  ],
  set: (value: [null | string, null | string]) =>
    update({ validFrom: value?.[0] || undefined, validUntil: value?.[1] || undefined }),
});
watch(
  () => [draft.value?.validFrom, draft.value?.validUntil],
  (value) => {
    validityMode.value = value.some(Boolean) ? 'limited' : 'permanent';
  },
);
function changeValidityMode(value: ValidityMode) {
  validityMode.value = value;
  if (value === 'permanent') update({ validFrom: undefined, validUntil: undefined });
}
function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value));
}
const changes = computed(() =>
  workspace.value && draft.value && baseline.value
    ? permissionChanges(baseline.value, draft.value, workspace.value, departments.value)
    : [],
);
const protectedRole = computed(() => workspace.value?.role.code === 'superadmin');
// 内置角色停用或过期会让管理员失去登录管理的能力，状态与有效期固定。
const lifecycleLocked = computed(() => Boolean(workspace.value?.role.isBuiltin));
const displayedMenuIds = computed(() =>
  protectedRole.value
    ? workspace.value?.menus.map((menu) => menu.id) || []
    : draft.value?.menuIds || [],
);
function update(values: Partial<PermissionDraft>) {
  if (!draft.value) return;
  const next = { ...clone(draft.value), ...values };
  if (JSON.stringify(next) === JSON.stringify(draft.value)) return;
  history.value.push(clone(draft.value));
  if (history.value.length > 100) history.value.shift();
  draft.value = next;
}
function undo() {
  const previous = history.value.pop();
  if (previous) draft.value = previous;
}
function discard() {
  if (baseline.value) {
    draft.value = clone(baseline.value);
    history.value = [];
    conflict.value = false;
  }
}
function revert(change: PermissionChange) {
  if (draft.value && baseline.value && workspace.value)
    update(
      revertPermissionChange(
        draft.value,
        baseline.value,
        change,
        workspace.value,
        departments.value,
      ),
    );
}
// 已见过的部门（名称和上级）：数据权限页按上级分批取部门，角色已选的部门打开时按编号回显，
// 用于显示变更和去掉已被上级包含的部门。
const departments = ref<DeptIndex>(new Map());
function rememberDepartments(entries: DeptIndex) {
  departments.value = new Map([...departments.value, ...entries]);
}
async function echoDepartments(ids: string[], current: number) {
  for (let i = 0; i < ids.length; i += DEPT_PAGE_SIZE) {
    try {
      const data = await getRoleDepartmentsApi({ ids: ids.slice(i, i + DEPT_PAGE_SIZE) });
      if (current !== sequence) return;
      rememberDepartments(
        new Map(
          data.items.map((item) => [
            item.id,
            { ancestors: (item.treePath ?? []).map((node) => node.id), name: item.name },
          ]),
        ),
      );
    } catch {
      // 请求层已提示；没取到名称的部门在变更里显示部门 ID。
      if (current !== sequence) return;
    }
  }
}
let sequence = 0;
async function load() {
  const current = ++sequence;
  loading.value = true;
  loadFailed.value = false;
  try {
    const copyFromId = props.record?.id ? undefined : props.copyFrom?.id;
    const [data, source] = await Promise.all([
      getRoleWorkspaceApi(props.record?.id),
      copyFromId ? getRoleWorkspaceApi(copyFromId) : undefined,
    ]);
    if (current !== sequence) return;
    workspace.value = data;
    baseline.value = draftFromWorkspace(data);
    draft.value = source
      ? copyDraftFromWorkspace(source, $t('system.texts.copyNameSuffix'))
      : clone(baseline.value);
    void echoDepartments(
      [...new Set([...baseline.value.deptIds, ...draft.value.deptIds])],
      current,
    );
    history.value = [];
    conflict.value = false;
  } catch {
    if (current === sequence) loadFailed.value = true;
  } finally {
    if (current === sequence) loading.value = false;
  }
}
watch(
  () => [open.value, props.record?.id, props.copyFrom?.id],
  () => {
    if (open.value) {
      tab.value = 'basic';
      previewOpen.value = false;
      workspace.value = undefined;
      departments.value = new Map();
      baseline.value = undefined;
      draft.value = undefined;
      void load();
    } else {
      sequence++;
    }
  },
  { immediate: true },
);
async function confirmLeave() {
  if (!open.value) return true;
  if (saving.value) return false;
  if (changes.value.length === 0) return true;
  return new Promise<boolean>((resolve) =>
    Modal.confirm({
      title: text('unsavedTitle'),
      content: text('unsavedBody'),
      okText: text('discardAndLeave'),
      cancelText: text('continueEditing'),
      onOk: () => resolve(true),
      onCancel: () => resolve(false),
    }),
  );
}
async function back() {
  if (await confirmLeave()) {
    discard();
    open.value = false;
  }
}
onBeforeRouteLeave(confirmLeave);
function beforeUnload(event: BeforeUnloadEvent) {
  if (open.value && changes.value.length > 0) {
    event.preventDefault();
    event.returnValue = '';
  }
}
onMounted(() => window.addEventListener('beforeunload', beforeUnload));
onBeforeUnmount(() => {
  sequence++;
  window.removeEventListener('beforeunload', beforeUnload);
});
async function save() {
  if (!draft.value || !workspace.value) return;
  if (
    ((!props.record?.id || access.canEdit('name')) && !draft.value.name.trim()) ||
    ((!props.record?.id || access.canEdit('code')) && !draft.value.code.trim())
  ) {
    tab.value = 'basic';
    message.warning(text('requiredBasic'));
    return;
  }
  if (validityMode.value === 'limited' && !draft.value.validFrom && !draft.value.validUntil) {
    tab.value = 'basic';
    message.warning($t('system.texts.setAtLeastAnEffectiveTimeOrAnExpirationTime'));
    return;
  }
  // 带时区偏移的时间按文字比较先后，遇到偏移不同（如夏令时切换）会出错，按时刻比较。
  if (
    draft.value.validFrom &&
    draft.value.validUntil &&
    dayjs(draft.value.validUntil).isBefore(draft.value.validFrom)
  ) {
    tab.value = 'basic';
    message.warning(text('invalidValidity'));
    return;
  }
  saving.value = true;
  conflict.value = false;
  try {
    const { id: recordId, ...writeFields } = {
      ...clone(draft.value),
      id: props.record?.id,
      version: workspace.value.version,
      catalogVersion: workspace.value.catalogVersion,
    };
    await (recordId
      ? updateRolePermissionsApi({ ...writeFields, id: recordId })
      : createRolePermissionsApi(writeFields));
    baseline.value = clone(draft.value);
    history.value = [];
    previewOpen.value = false;
    message.success(text('saved'));
    emit('success');
    void refreshFieldAccess().catch(() => {});
    if (props.record?.id) await load();
    else open.value = false;
  } catch (error: unknown) {
    const failure = (error ?? {}) as {
      code?: unknown;
      response?: { data?: { code?: unknown }; status?: unknown };
      status?: unknown;
    };
    conflict.value =
      failure.response?.status === 409 ||
      failure.status === 409 ||
      failure.code === 30_005 ||
      failure.response?.data?.code === 30_005;
  } finally {
    saving.value = false;
  }
}
async function reloadAfterConflict() {
  if (!draft.value || !workspace.value || !baseline.value) return;
  const previousBaseline = clone(baseline.value);
  const previousWorkspace = workspace.value;
  const savedDraft = clone(draft.value);
  const edits = permissionChanges(
    previousBaseline,
    savedDraft,
    previousWorkspace,
    departments.value,
  );
  const fresh = await getRoleWorkspaceApi(props.record?.id);
  workspace.value = fresh;
  baseline.value = draftFromWorkspace(fresh);
  // Reapply only individually changed values; unrelated newer permissions survive.
  let merged = clone(baseline.value);
  for (const change of edits)
    merged = revertPermissionChange(merged, savedDraft, change, fresh, departments.value);
  draft.value = merged;
  history.value = [];
  conflict.value = false;
  previewOpen.value = true;
}
function changeLabel(change: PermissionChange) {
  if (change.section === 'basic' || change.key === 'dataScope')
    return text(`basicFields.${change.key}`);
  if (change.section === 'features') {
    const menu = workspace.value?.menus.find((item) => item.id === change.key);
    if (menu) return menu.title;
  }
  if (change.section === 'fields' && workspace.value) {
    return (
      fieldChangeTitle(change.key, workspace.value.fields, workspace.value.menus) || change.label
    );
  }
  return change.label.includes('.') && change.section === 'features'
    ? $t(change.label)
    : change.label;
}
function changeValue(change: PermissionChange, value: string) {
  if (value === 'true' || value === 'false')
    return text(value === 'true' ? 'granted' : 'notGranted');
  if (change.key === 'dataScope') return text(`scopes.${value}`);
  if (['default', 'editable', 'hidden', 'readonly'].includes(value)) return text(value);
  return value || text('none');
}
</script>

<template>
  <a-drawer
    :open="open"
    :aria-label="text('title')"
    :closable="false"
    :keyboard="!saving"
    :mask-closable="!saving"
    destroy-on-close
    placement="right"
    width="min(1440px, 94vw)"
    root-class-name="role-edit-drawer"
    @close="back"
  >
    <div class="permission-workspace" :style="colors">
      <a-spin v-if="loading && !workspace" class="workspace-loading" />
      <a-result v-else-if="loadFailed" status="error" :title="text('loadFailed')">
        <template #extra>
          <a-button @click="back">{{ text('back') }}</a-button
          ><a-button type="primary" @click="load">{{ text('retry') }}</a-button>
        </template>
      </a-result>
      <template v-else-if="workspace && draft">
        <header class="workspace-header">
          <a-button type="text" :aria-label="text('close')" :disabled="saving" @click="back">
            <IconifyIcon icon="lucide:x" />
          </a-button>
          <div class="workspace-title">
            <h1>
              {{ text('title') }}<span>{{ draft.name || text('newRole') }}</span>
            </h1>
            <p>
              {{ text('roleCode') }} <code>{{ draft.code || '—' }}</code
              ><DictTag type="sys_common_status" :value="draft.status" />
            </p>
          </div>
          <a-button @click="previewOpen = true">
            <IconifyIcon icon="lucide:eye" />{{ text('previewChanges')
            }}<a-badge :count="changes.length" :show-zero="true" :overflow-count="9999" />
          </a-button>
        </header>
        <nav class="workspace-tabs" :aria-label="text('permissionTypes')">
          <button
            v-for="item in tabs"
            :key="item"
            :class="{ active: tab === item }"
            :aria-current="tab === item ? 'page' : undefined"
            @click="tab = item"
          >
            {{ text(item)
            }}<small v-if="changes.some((change) => change.section === item)">{{
              changes.filter((change) => change.section === item).length
            }}</small>
          </button>
        </nav>
        <div class="workspace-description">
          {{ text(`descriptions.${tab}`)
          }}<span v-if="protectedRole">{{ text('protectedRole') }}</span>
        </div>
        <a-alert
          v-if="conflict"
          type="warning"
          show-icon
          :message="text('conflictTitle')"
          :description="text('conflictBody')"
        >
          <template #action>
            <a-button @click="reloadAfterConflict">{{ text('reloadAndMerge') }}</a-button>
          </template>
        </a-alert>
        <div class="workspace-content" :aria-busy="saving || loading">
          <section v-if="tab === 'basic'" class="role-basic">
            <h2>{{ text('basic') }}</h2>
            <a-form layout="vertical">
              <div class="basic-grid">
                <a-form-item :label="text('basicFields.name')" data-field="name" required>
                  <a-input
                    :value="draft.name"
                    :maxlength="64"
                    @update:value="(name: string) => update({ name })"
                  /> </a-form-item
                ><a-form-item :label="text('basicFields.code')" data-field="code" required>
                  <a-input
                    :value="draft.code"
                    :disabled="workspace.role.isBuiltin"
                    :maxlength="64"
                    @update:value="(code: string) => update({ code })"
                  /> </a-form-item
                ><a-form-item :label="text('basicFields.status')" data-field="status">
                  <DictSelect
                    :value="draft.status"
                    :disabled="lifecycleLocked"
                    type="sys_common_status"
                    value-type="number"
                    @update:value="(status) => update({ status: Number(status) })"
                  /> </a-form-item
                ><ManualOrderInput
                  :value="draft.sort"
                  @update:value="(sort) => update({ sort })"
                /><a-form-item
                  :label="$t('system.texts.roleValidity')"
                  data-field="validityRange"
                  class="col-span-full"
                >
                  <a-space direction="vertical" class="w-full">
                    <a-segmented
                      :value="validityMode"
                      :disabled="lifecycleLocked || saving"
                      :options="[
                        { label: $t('system.texts.permanent'), value: 'permanent' },
                        { label: $t('system.texts.customValidityPeriod'), value: 'limited' },
                      ]"
                      @change="changeValidityMode"
                    /><a-range-picker
                      v-if="validityMode === 'limited'"
                      v-model:value="validityRange"
                      :allow-empty="[true, true]"
                      :disabled="lifecycleLocked || saving"
                      :presets="futureDateRangePresets"
                      value-format="YYYY-MM-DDTHH:mm:ssZ"
                      show-time
                      class="w-full"
                    />
                  </a-space>
                </a-form-item>
              </div>
              <a-form-item :label="text('basicFields.remark')" data-field="remark">
                <a-textarea
                  :value="draft.remark"
                  :rows="4"
                  :maxlength="2000"
                  @update:value="(remark: string) => update({ remark })"
                />
              </a-form-item>
              <p class="muted">{{ text('emptyValidity') }}</p>
            </a-form>
          </section>
          <KeepAlive>
            <FunctionPermissions
              v-if="tab === 'features'"
              :menus="workspace.menus"
              :retained="baseline?.menuIds"
              :value="displayedMenuIds"
              :disabled="protectedRole || saving"
              @change="(menuIds) => update({ menuIds })"
            />
            <DataPermissions
              v-else-if="tab === 'data'"
              :departments="departments"
              :scope="draft.dataScope"
              :dept-ids="draft.deptIds"
              :can-grant-all="workspace.canGrantAllData"
              :disabled="protectedRole || saving"
              @change="(dataScope, deptIds) => update({ dataScope, deptIds })"
              @departments="rememberDepartments"
            />
            <FieldPermissions
              v-else-if="tab === 'fields'"
              :resources="workspace.fields"
              :menus="workspace.menus"
              :menu-ids="draft.menuIds"
              :value="draft.fieldPermissions"
              :disabled="protectedRole || saving"
              @change="(fieldPermissions) => update({ fieldPermissions })"
            />
            <APIPermissions
              v-else-if="tab === 'api'"
              :apis="workspace.apis"
              :value="draft.apiPermissions"
              :disabled="saving"
              @change="(apiPermissions) => update({ apiPermissions })"
            />
          </KeepAlive>
        </div>
        <footer class="workspace-footer">
          <div>
            <strong>{{
              changes.length ? `${text('unsavedChanges')} ${changes.length}` : text('noChanges')
            }}</strong>
            <p>{{ text('takesEffect') }}</p>
          </div>
          <div>
            <a-button :disabled="!history.length || saving" @click="undo">
              <IconifyIcon icon="lucide:undo-2" />{{ text('undo') }} </a-button
            ><a-button :disabled="!changes.length || saving" @click="discard">
              {{ text('discard') }} </a-button
            ><a-button
              type="primary"
              :loading="saving"
              :disabled="(!changes.length && !!record?.id) || conflict"
              @click="save"
            >
              {{ text('save') }}
            </a-button>
          </div>
        </footer>
        <a-modal
          v-model:open="previewOpen"
          :title="text('previewChanges')"
          width="min(900px, 95vw)"
          :footer="null"
          class="permission-change-modal"
        >
          <a-empty v-if="!changes.length" :description="text('noChanges')" />
          <div v-else class="permission-changes">
            <section
              v-for="section in tabs.filter((item) =>
                changes.some((change) => change.section === item),
              )"
              :key="section"
            >
              <h3>
                {{ text(section) }}
                <a-tag>{{ changes.filter((change) => change.section === section).length }}</a-tag>
              </h3>
              <div class="change-head">
                <span>{{ text('changeItem') }}</span
                ><span>{{ text('before') }}</span
                ><span>{{ text('after') }}</span
                ><span></span>
              </div>
              <div
                v-for="change in changes.filter((item) => item.section === section)"
                :key="`${section}.${change.key}`"
                class="change-row"
              >
                <strong>{{ changeLabel(change) }}</strong
                ><span>{{ changeValue(change, change.before) }}</span
                ><span>{{ changeValue(change, change.after) }}</span
                ><a-button type="link" size="small" :disabled="saving" @click="revert(change)">
                  {{ text('revert') }}
                </a-button>
              </div>
            </section>
          </div>
          <div class="change-footer">
            <a-button @click="previewOpen = false">{{ text('continueEditing') }}</a-button
            ><a-button
              type="primary"
              :loading="saving"
              :disabled="!changes.length || conflict"
              @click="save"
            >
              {{ text('save') }}
            </a-button>
          </div>
        </a-modal>
      </template>
    </div>
  </a-drawer>
</template>
