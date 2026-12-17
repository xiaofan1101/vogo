<script setup lang="ts">
import type { DeptApi } from '#/api/system/dept';
import type { IdentityConfig, IdentityOrgUnit } from '#/api/system/identity-source';

import { computed, onMounted, ref } from 'vue';

import { message } from 'ant-design-vue';

import { getDeptListApi } from '#/api/system/dept';
import { getIdentityOrgUnitsApi } from '#/api/system/identity-source';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';
defineOptions({ name: 'IdentityOrganizationFields' });
const props = defineProps<{ disabled?: boolean; kind: string; sourceId: string }>();
const config = defineModel<IdentityConfig>({ required: true });
const t = (key: string) => $t(`identity.organization.${key}`);
const departments = ref<DeptApi.Item[]>([]);
const units = ref<IdentityOrgUnit[]>([]);
const busy = ref(false);
// 只有目录来源显示本组件，目录来源一定带组织配置（见 IdentityConfig.organization）。
const organization = computed(() => {
  const value = config.value.organization;
  if (!value) throw new Error('directory identity source requires organization config');
  return value;
});
function flatten(nodes: DeptApi.Item[]): DeptApi.Item[] {
  return nodes.flatMap((n) => [n, ...flatten(n.children || [])]);
}
const targets = computed(() => {
  const root = flatten(departments.value).find((d) => d.id === organization.value.rootDeptId);
  return root ? [root] : [];
});
const tree = computed(() => {
  type Node = { children: Node[]; key: string; title: string };
  const map = new Map<string, Node>(
    units.value.map((u) => [
      u.externalId,
      {
        key: u.externalId,
        title: `${u.externalName || u.externalId} · ${u.externalId}`,
        children: [],
      },
    ]),
  );
  const roots: Node[] = [];
  for (const u of units.value) {
    const node = map.get(u.externalId);
    if (!node) continue;
    const parent = map.get(u.parentExternalId);
    if (parent) parent.children.push(node);
    else roots.push(node);
  }
  return roots;
});
function modeChanged(value: string) {
  if (value === 'independent') {
    organization.value.rootDeptId = '0';
    organization.value.mappings = [];
  }
}
const ldapRows = ref(
  Object.entries(config.value.departmentValues || {}).map(([value, externalId]) => ({
    value,
    externalId,
  })),
);
function updateLDAP() {
  config.value.departmentValues = Object.fromEntries(
    ldapRows.value.filter((r) => r.value && r.externalId).map((r) => [r.value, r.externalId]),
  );
}
function validate() {
  if (props.kind !== 'ldap' || !config.value.departmentAttribute) return true;
  const seen = new Set<string>();
  if (
    ldapRows.value.some(
      (row) =>
        !row.value.trim() || !row.externalId.trim() || seen.has(row.value) || !seen.add(row.value),
    )
  ) {
    message.warning(t('ldapInvalid'));
    return false;
  }
  updateLDAP();
  return true;
}
defineExpose({ validate });
onMounted(async () => {
  busy.value = true;
  try {
    departments.value = await getDeptListApi();
    if (props.sourceId !== '0') {
      const result = await getIdentityOrgUnitsApi(props.sourceId);
      units.value = result.items;
    }
  } finally {
    busy.value = false;
  }
});
</script>
<template>
  <a-spin :spinning="busy">
    <a-form layout="vertical" :disabled="disabled">
      <a-form-item :label="t('mode')">
        <a-radio-group v-model:value="organization.mode" @change="modeChanged($event.target.value)">
          <a-radio-button value="independent">
            {{ t('independent') }}
          </a-radio-button>
          <a-radio-button value="mapped">
            {{ t('mapped') }}
          </a-radio-button>
        </a-radio-group>
      </a-form-item>
      <p class="mb-5 text-muted-foreground">
        {{ t(organization.mode === 'mapped' ? 'mappedHelp' : 'independentHelp') }}
      </p>
      <template v-if="organization.mode === 'mapped'">
        <a-form-item :label="t('root')">
          <a-tree-select
            :value="organization.rootDeptId === '0' ? undefined : organization.rootDeptId"
            :placeholder="t('selectRoot')"
            @change="organization.rootDeptId = $event"
            :tree-data="departments"
            :field-names="{ value: 'id', label: 'name', children: 'children' }"
            show-search
            tree-node-filter-prop="name"
            class="w-full"
          />
        </a-form-item>
        <a-form-item :label="t('mapping')">
          <div
            v-for="(mapping, index) in organization.mappings"
            :key="index"
            class="mb-3 grid grid-cols-[1fr_1fr_auto] gap-3"
          >
            <a-auto-complete
              v-model:value="mapping.externalId"
              :options="
                units.map((u) => ({
                  value: u.externalId,
                  label: `${u.externalName} · ${u.externalId}`,
                }))
              "
              :placeholder="t('externalId')"
            />
            <a-tree-select
              v-model:value="mapping.deptId"
              :tree-data="targets"
              :field-names="{ value: 'id', label: 'name', children: 'children' }"
              :placeholder="t('localDept')"
              show-search
              tree-node-filter-prop="name"
            />
            <a-button danger @click="organization.mappings.splice(index, 1)">
              {{ $t('common.delete') }}
            </a-button>
          </div>
          <a-button @click="organization.mappings.push({ externalId: '', deptId: '' })">
            {{ t('addMapping') }}
          </a-button>
        </a-form-item>
      </template>
      <template v-if="kind === 'ldap'">
        <a-divider />
        <a-form-item :label="t('ldapAttribute')" :extra="t('ldapHelp')">
          <a-input
            v-model:value="config.departmentAttribute"
            placeholder="departmentNumber"
            allow-clear
          />
        </a-form-item>
        <a-form-item v-if="config.departmentAttribute" :label="t('ldapValues')">
          <div
            v-for="(row, index) in ldapRows"
            :key="index"
            class="mb-3 grid grid-cols-[1fr_1fr_auto] gap-3"
          >
            <a-input
              v-model:value="row.value"
              :placeholder="t('attributeValue')"
              @change="updateLDAP"
            />
            <a-input
              v-model:value="row.externalId"
              :placeholder="t('externalId')"
              @change="updateLDAP"
            />
            <a-button
              danger
              @click="
                ldapRows.splice(index, 1);
                updateLDAP();
              "
            >
              {{ $t('common.delete') }}
            </a-button>
          </div>
          <a-button @click="ldapRows.push({ value: '', externalId: '' })">
            {{ t('addMapping') }}
          </a-button>
        </a-form-item>
      </template>
    </a-form>
    <a-collapse v-if="sourceId !== '0'" class="mt-5" ghost>
      <a-collapse-panel key="tree" :header="t('sourceTree')">
        <a-tree v-if="tree.length" :tree-data="tree" />
        <a-empty v-else :description="t('treeEmpty')" />
        <a-table
          v-if="units.length"
          :data-source="units"
          :scroll="{ x: 'max-content' }"
          row-key="externalId"
          size="small"
          :pagination="{ pageSize: 10 }"
          class="mt-4"
          :columns="[
            { title: t('externalId'), dataIndex: 'externalId', width: 240 },
            { title: t('localDept'), dataIndex: 'deptId', width: LIST_WIDTH.id },
            { title: $t('identity.status'), dataIndex: 'status', width: LIST_WIDTH.status },
          ]"
        >
          <template #bodyCell="{ column, record }">
            <a-tag
              v-if="column.dataIndex === 'status'"
              :color="record.status === 'unresolved' ? 'orange' : 'default'"
            >
              {{ $t(`identity.employees.states.${record.status}`) }}
            </a-tag>
            <span v-else-if="column.dataIndex === 'deptId'">{{
              flatten(departments).find((d) => d.id === record.deptId)?.name || '—'
            }}</span>
          </template>
        </a-table>
      </a-collapse-panel>
    </a-collapse>
  </a-spin>
</template>
