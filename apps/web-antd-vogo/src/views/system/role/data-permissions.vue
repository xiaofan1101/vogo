<script setup lang="ts">
import type { CheckboxChangeEvent } from 'ant-design-vue/es/checkbox/interface';

import type { RoleApi, RoleScopePreview } from '#/api/system/role';

import { computed, onBeforeUnmount, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { previewRoleScopeApi } from '#/api/system/role';
import { getUserListApi } from '#/api/system/user';
import { $t } from '#/locales';
import { joinList, labelValue } from '#/utils/list-text';

import { descendants, normalizeDepartments } from './permission-draft';
defineOptions({ name: 'RoleDataPermissions' });
const props = defineProps<{
  canGrantAll: boolean;
  departments: RoleApi.PermissionDept[];
  deptIds: string[];
  disabled?: boolean;
  scope: number;
}>();
const emit = defineEmits<{ change: [scope: number, deptIds: string[]] }>();
const { hasAccessByCodes } = useAccess();
const text = (key: string) => $t(`role-permissions.${key}`);
const account = ref<string>();
const failed = ref(false);
const loading = ref(false);
const preview = ref<RoleScopePreview>();
const search = ref('');
const users = ref<{ label: string; value: string }[]>([]);
const showOutside = ref(false);
const scopeOptions = [
  { id: 4, icon: 'lucide:user-round' },
  { id: 2, icon: 'lucide:building-2' },
  { id: 3, icon: 'lucide:network' },
  { id: 1, icon: 'lucide:database' },
];
const included = computed(
  () => new Set(props.deptIds.flatMap((id) => descendants(id, props.departments))),
);
const depts = computed(() =>
  props.departments.filter((dept) =>
    dept.name.toLowerCase().includes(search.value.trim().toLowerCase()),
  ),
);
function depth(id: string) {
  let value = 0;
  const visited = new Set<string>();
  let dept = props.departments.find((item) => item.id === id);
  while (dept && !visited.has(dept.id)) {
    visited.add(dept.id);
    dept = props.departments.find((item) => item.id === dept?.pid);
    if (dept) value++;
  }
  return value;
}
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
const deptName = (id: string) =>
  props.departments.find((dept) => dept.id === id)?.name || text('noDepartment');
const previewDepts = computed(() =>
  props.departments.filter(
    (dept) =>
      showOutside.value ||
      preview.value?.proposedScope === 1 ||
      preview.value?.proposedDeptIds.includes(dept.id),
  ),
);
let sequence = 0;
let userSequence = 0;
watch(
  () => [props.scope, props.deptIds, account.value],
  async (_, __, onCleanup) => {
    const current = ++sequence;
    const timer = setTimeout(async () => {
      loading.value = true;
      failed.value = false;
      try {
        const data = await previewRoleScopeApi(props.scope, props.deptIds, account.value);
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
      <div class="department-tree">
        <a-empty v-if="!depts.length" :description="text('noResults')" />
        <div
          v-for="dept in depts"
          :key="dept.id"
          class="department-row"
          :style="{ paddingInlineStart: `${12 + depth(dept.id) * 20}px` }"
        >
          <a-checkbox
            :checked="included.has(dept.id)"
            :disabled="
              disabled ||
              scope === 1 ||
              !dept.assignable ||
              (included.has(dept.id) && !deptIds.includes(dept.id))
            "
            @change="(event: CheckboxChangeEvent) => toggle(dept.id, event.target.checked)"
          >
            <IconifyIcon icon="lucide:network" />{{ dept.name }} </a-checkbox
          ><small v-if="included.has(dept.id) && !deptIds.includes(dept.id)">{{
            text('inheritedDepartment')
          }}</small
          ><small v-else-if="!dept.assignable">{{ text('outsideGrantScope') }}</small>
        </div>
      </div>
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
              <dd>{{ preview.deptId ? deptName(preview.deptId) : text('hidden') }}</dd>
            </div>
            <div>
              <dt>{{ text('extraDepartments') }}</dt>
              <dd>{{ joinList(deptIds.map(deptName)) || text('none') }}</dd>
            </div>
          </dl>
          <div class="preview-result">
            <strong>{{ scope === 1 ? departments.length : preview.proposedDeptIds.length }}</strong
            ><span>{{ text('visibleDepartments') }}</span
            ><a-tag v-if="preview.selfIncluded" color="blue">{{ text('selfRecords') }}</a-tag>
          </div>
          <a-checkbox v-model:checked="showOutside">
            {{ text('showOutsideDepartments') }}
          </a-checkbox>
          <div class="scope-preview-rows">
            <div v-for="dept in previewDepts" :key="dept.id">
              <span>{{ dept.name }}</span
              ><span
                :class="{ included: scope === 1 || preview.proposedDeptIds.includes(dept.id) }"
                >{{
                  text(
                    scope === 1
                      ? 'byTenant'
                      : preview.proposedDeptIds.includes(dept.id)
                        ? included.has(dept.id)
                          ? 'byExtra'
                          : 'byBase'
                        : 'outside',
                  )
                }}</span
              >
            </div>
            <a-empty v-if="!previewDepts.length" :description="text('selfRecordsOnly')" />
          </div>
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
