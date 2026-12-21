<script setup lang="ts">
import type { CheckboxChangeEvent } from 'ant-design-vue/es/checkbox/interface';

import type { DeptIndex, DeptInfo } from './permission-draft';

import type { RoleApi, RoleScopePreview } from '#/api/system/role';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { DEPT_PAGE_SIZE } from '#/api/system/dept';
import { getRoleDepartmentsApi, previewRoleScopeApi } from '#/api/system/role';
import { getUserListApi } from '#/api/system/user';
import { LAZY_TREE_ROOT, LAZY_TREE_SEARCH, useLazyTree } from '#/composables/use-lazy-tree';
import { $t } from '#/locales';
import { joinList, labelValue } from '#/utils/list-text';

import { inheritedDepartment, normalizeDepartments } from './permission-draft';
defineOptions({ name: 'RoleDataPermissions' });
const props = defineProps<{
  canGrantAll: boolean;
  /** 已经见过的部门（名称和上级），由角色编辑页汇总。 */
  departments: DeptIndex;
  deptIds: string[];
  disabled?: boolean;
  scope: number;
}>();
const emit = defineEmits<{
  change: [scope: number, deptIds: string[]];
  departments: [departments: DeptIndex];
}>();
const { hasAccessByCodes } = useAccess();
const text = (key: string) => $t(`role-permissions.${key}`);
const SEARCH_DELAY_MS = 300;
const MORE_PREFIX = 'more-';
const account = ref<string>();
const failed = ref(false);
const loading = ref(false);
const preview = ref<RoleScopePreview>();
const search = ref('');
const keyword = ref('');
const users = ref<{ label: string; value: string }[]>([]);
const showOutside = ref(false);
const expandedKeys = ref<string[]>([]);
const scopeOptions = [
  { id: 4, icon: 'lucide:user-round' },
  { id: 2, icon: 'lucide:building-2' },
  { id: 3, icon: 'lucide:network' },
  { id: 1, icon: 'lucide:database' },
];
const reasonLabels: Record<RoleScopePreview['departments'][number]['reason'], string> = {
  base: 'byBase',
  extra: 'byExtra',
  outside: 'outside',
  tenant: 'byTenant',
};

// 部门按上级分批取；搜索时按部门名称在后端平铺查，结果带上级路径。
const tree = useLazyTree<RoleApi.PermissionDept>(({ page, pageSize, pid }) => {
  if (pid === LAZY_TREE_SEARCH)
    return getRoleDepartmentsApi({ keyword: keyword.value, page, pageSize });
  return getRoleDepartmentsApi({ page, pageSize, ...(pid === LAZY_TREE_ROOT ? {} : { pid }) });
}, DEPT_PAGE_SIZE);
const rootKey = computed(() => (keyword.value ? LAZY_TREE_SEARCH : LAZY_TREE_ROOT));

// 每取到一批，记下部门的名称和上级：下级的上级就是展开它的部门，搜索结果的上级来自 treePath。
watch(tree.groups, (groups) => {
  const entries = new Map<string, DeptInfo>();
  const ancestorsOf = (id: string) =>
    entries.get(id)?.ancestors ?? props.departments.get(id)?.ancestors ?? [];
  for (const [pid, group] of groups)
    for (const item of group.items) {
      const ancestors =
        pid === LAZY_TREE_ROOT || pid === LAZY_TREE_SEARCH
          ? (item.treePath ?? []).map((node) => node.id)
          : [...ancestorsOf(pid), pid];
      entries.set(item.id, { ancestors, name: item.name });
    }
  if (entries.size > 0) emit('departments', entries);
});

interface TreeNode extends Partial<RoleApi.PermissionDept> {
  children?: TreeNode[];
  id: string;
  isLeaf: boolean;
  more?: string;
  name: string;
}
function nodesOf(pid: string): TreeNode[] {
  const nodes: TreeNode[] = tree.children(pid).map((item) => ({
    ...item,
    isLeaf: pid === LAZY_TREE_SEARCH || !item.hasChildren,
    children: tree.groups.value.has(item.id) ? nodesOf(item.id) : undefined,
  }));
  if (tree.hasMore(pid))
    nodes.push({ id: `${MORE_PREFIX}${pid}`, isLeaf: true, more: pid, name: '' });
  return nodes;
}
const treeNodes = computed(() => nodesOf(rootKey.value));
const loadedKeys = computed(() => [...tree.groups.value.keys()]);
function loadChildren(node: { dataRef?: TreeNode }) {
  const id = node.dataRef?.id;
  return id && !node.dataRef?.more ? tree.loadPage(id) : Promise.resolve();
}
function reload() {
  tree.reset();
  expandedKeys.value = [];
  void tree.loadPage(rootKey.value);
}
let searchTimer: ReturnType<typeof setTimeout> | undefined;
watch(search, (value) => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    keyword.value = [...value.trim()].slice(0, 64).join('');
    reload();
  }, SEARCH_DELAY_MS);
});
onMounted(reload);

const inherited = (id: string) => inheritedDepartment(id, props.deptIds, props.departments);
const pathText = (node: TreeNode) => node.treePath?.map((item) => item.name).join(' / ') ?? '';
function toggle(id: string, checked: boolean) {
  emit(
    'change',
    props.scope,
    normalizeDepartments(
      checked ? [...props.deptIds, id] : props.deptIds.filter((value) => value !== id),
      props.departments,
    ),
  );
}
const deptName = (id: string) => props.departments.get(id)?.name ?? id;
let sequence = 0;
let userSequence = 0;
watch(
  () => [props.scope, props.deptIds, account.value, showOutside.value],
  async (_, __, onCleanup) => {
    const current = ++sequence;
    const timer = setTimeout(async () => {
      loading.value = true;
      failed.value = false;
      try {
        const data = await previewRoleScopeApi(props.scope, props.deptIds, {
          includeOutside: showOutside.value,
          userId: account.value,
        });
        if (current === sequence) preview.value = data;
      } catch {
        if (current === sequence) {
          failed.value = true;
          preview.value = undefined;
        }
      } finally {
        if (current === sequence) loading.value = false;
      }
    }, 180);
    onCleanup(() => clearTimeout(timer));
  },
  { immediate: true, deep: true },
);
onBeforeUnmount(() => {
  sequence++;
  userSequence++;
  clearTimeout(searchTimer);
});
async function findAccounts(username = '') {
  if (!hasAccessByCodes(['system:user:list'])) return;
  const current = ++userSequence;
  const data = await getUserListApi({ page: 1, pageSize: 50, username });
  if (current === userSequence)
    users.value = data.items.map((user) => ({ value: user.id, label: user.username }));
}
</script>
<template>
  <div class="data-permission-layout">
    <section class="data-policy">
      <h3>{{ text('baseScope') }}</h3>
      <p class="muted">{{ text('scopeDescription') }}</p>
      <div class="scope-options">
        <button
          v-for="option in scopeOptions"
          :key="option.id"
          :disabled="disabled || (option.id === 1 && !canGrantAll)"
          :class="{ active: scope === option.id }"
          @click="emit('change', option.id, deptIds)"
        >
          <IconifyIcon :icon="option.icon" /><span
            ><strong>{{ text(`scopes.${option.id}`) }}</strong
            ><small>{{ text(`scopeDetails.${option.id}`) }}</small></span
          ><IconifyIcon v-if="scope === option.id" icon="lucide:circle-check" />
        </button>
      </div>
      <div class="extra-dept-head">
        <div>
          <h3>{{ text('extraDepartments') }}</h3>
          <p class="muted">{{ text('extraDepartmentsRule') }}</p>
        </div>
        <a-button
          type="text"
          :disabled="disabled || scope === 1 || !deptIds.length"
          @click="emit('change', scope, [])"
        >
          {{ text('clearExtra') }}
        </a-button>
      </div>
      <a-alert
        v-if="scope === 1"
        type="info"
        :message="text('allPreservesExtra')"
        show-icon
        class="mb-3"
      />
      <a-input v-model:value="search" allow-clear :placeholder="text('findDepartment')">
        <template #prefix><IconifyIcon icon="lucide:search" /></template>
      </a-input>
      <p class="muted my-3">{{ text('extraSelected') }} {{ deptIds.length }}</p>
      <a-spin :spinning="tree.pending.value.has(rootKey)">
        <div class="department-tree">
          <a-empty
            v-if="!treeNodes.length && !tree.pending.value.has(rootKey)"
            :description="text('noResults')"
          />
          <a-tree
            v-else
            v-model:expanded-keys="expandedKeys"
            block-node
            :field-names="{ key: 'id', title: 'name', children: 'children' }"
            :load-data="loadChildren"
            :loaded-keys="loadedKeys"
            :selectable="false"
            :tree-data="treeNodes"
          >
            <template #title="node">
              <a-button
                v-if="node.more"
                size="small"
                type="link"
                :loading="tree.pending.value.has(node.more)"
                @click.stop="tree.loadPage(node.more, true)"
              >
                {{ $t('common.more') }}
              </a-button>
              <div v-else class="department-row">
                <a-checkbox
                  :checked="deptIds.includes(node.id) || inherited(node.id)"
                  :disabled="disabled || scope === 1 || !node.assignable || inherited(node.id)"
                  @change="(event: CheckboxChangeEvent) => toggle(node.id, event.target.checked)"
                >
                  <IconifyIcon icon="lucide:network" />{{ node.name }}
                  <small v-if="pathText(node)" class="muted">{{ pathText(node) }}</small>
                </a-checkbox>
                <small v-if="inherited(node.id)">{{ text('inheritedDepartment') }}</small>
                <small v-else-if="!node.assignable">{{ text('outsideGrantScope') }}</small>
              </div>
            </template>
          </a-tree>
        </div>
      </a-spin>
    </section>
    <section class="scope-preview">
      <header>
        <div>
          <h3>{{ text('scopePreview') }}</h3>
          <p>{{ text('previewOnlyRole') }}</p>
        </div>
        <a-tag>{{ text('liveCalculation') }}</a-tag>
      </header>
      <label>{{ text('previewAccount') }}</label
      ><a-select
        v-if="hasAccessByCodes(['system:user:list'])"
        v-model:value="account"
        show-search
        allow-clear
        :filter-option="false"
        :options="users"
        :placeholder="text('currentAccount')"
        @search="findAccounts"
        @focus="findAccounts()"
      />
      <div v-else>{{ text('currentAccount') }}</div>
      <a-spin :spinning="loading">
        <a-alert v-if="failed" type="error" :message="text('previewFailed')" show-icon /><template
          v-else-if="preview"
        >
          <dl>
            <div>
              <dt>{{ text('account') }}</dt>
              <dd>{{ preview.account }}</dd>
            </div>
            <div>
              <dt>{{ text('baseScope') }}</dt>
              <dd>{{ text(`scopes.${scope}`) }}</dd>
            </div>
            <div>
              <dt>{{ text('accountDepartment') }}</dt>
              <!-- 没有查看账号所属部门的字段权限时，后端不返回部门。 -->
              <dd>
                {{ preview.deptId ? preview.deptName || text('noDepartment') : text('hidden') }}
              </dd>
            </div>
            <div>
              <dt>{{ text('extraDepartments') }}</dt>
              <dd>{{ joinList(deptIds.map(deptName)) || text('none') }}</dd>
            </div>
          </dl>
          <div class="preview-result">
            <strong>{{ preview.proposedDeptTotal }}</strong
            ><span>{{ text('visibleDepartments') }}</span
            ><a-tag v-if="preview.selfIncluded" color="blue">{{ text('selfRecords') }}</a-tag>
          </div>
          <a-checkbox v-model:checked="showOutside">
            {{ text('showOutsideDepartments') }}
          </a-checkbox>
          <div class="scope-preview-rows">
            <div v-for="dept in preview.departments" :key="dept.id">
              <span>{{ dept.name }}</span
              ><span :class="{ included: dept.reason !== 'outside' }">{{
                text(reasonLabels[dept.reason])
              }}</span>
            </div>
            <a-empty v-if="!preview.departments.length" :description="text('selfRecordsOnly')" />
          </div>
          <p v-if="preview.departmentTotal > preview.departments.length" class="muted mt-2">
            {{
              $t('role-permissions.previewListLimit', {
                count: preview.departments.length,
                total: preview.departmentTotal,
              })
            }}
          </p>
          <a-divider />
          <p class="muted">
            {{ labelValue(text('currentAccountScope'), text(`scopes.${preview.currentScope}`)) }}
          </p>
          <p class="muted">{{ text('currentNotDraft') }}</p>
        </template>
      </a-spin>
    </section>
  </div>
</template>
