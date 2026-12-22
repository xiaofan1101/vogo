<script setup lang="ts">
import type { Employee, EmployeeDepartment } from '#/api/system/employee';

import { computed } from 'vue';

import { $t } from '#/locales';
import { withNote } from '#/utils/list-text';

import EmployeeAccount from './employee-account.vue';
import { departmentSummary, isActiveMembership } from './employee-departments';

interface MembershipEntry {
  key: string;
  deptName: string;
  isPrimary: boolean;
  status: string;
  items: EmployeeDepartment[];
}

defineOptions({ name: 'EmployeeDetail' });
const props = defineProps<{ record?: Employee }>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`identity.employees.${key}`);

// 待映射的记录需要处理，排在已移除的历史记录前面。
const OTHER_STATUS_ORDER: Record<string, number> = { unresolved: 0, missing: 1 };

// 有效任职按部门归并，数量与列表的部门数一致；同一部门的多个来源列在同一条下。
function activeEntries(record: Employee): MembershipEntry[] {
  const byDept = new Map<string, MembershipEntry>();
  for (const item of record.departments.filter(isActiveMembership)) {
    const entry = byDept.get(item.deptId);
    if (entry) {
      entry.items.push(item);
      continue;
    }
    byDept.set(item.deptId, {
      key: `dept:${item.deptId}`,
      deptName: item.deptName,
      isPrimary: item.deptId === record.primaryDeptId,
      status: item.status,
      items: [item],
    });
  }
  return [...byDept.values()].toSorted((a, b) => Number(b.isPrimary) - Number(a.isPrimary));
}

function otherEntries(record: Employee): MembershipEntry[] {
  return record.departments
    .filter((item) => !isActiveMembership(item))
    .toSorted((a, b) => (OTHER_STATUS_ORDER[a.status] ?? 2) - (OTHER_STATUS_ORDER[b.status] ?? 2))
    .map((item) => ({
      key: `${item.identityId}:${item.externalDeptId}`,
      deptName: item.deptName,
      isPrimary: false,
      status: item.status,
      items: [item],
    }));
}

const sections = computed(() => {
  if (!props.record) return [];
  const active = activeEntries(props.record);
  const others = otherEntries(props.record);
  return [
    { key: 'memberships', title: withNote(t('memberships'), active.length), entries: active },
    ...(others.length > 0
      ? [
          {
            key: 'otherMemberships',
            title: withNote(t('otherMemberships'), others.length),
            entries: others,
          },
        ]
      : []),
  ];
});

function statusColor(status: string) {
  if (status === 'unresolved') return 'orange';
  return status === 'active' ? 'success' : 'default';
}
</script>

<template>
  <a-drawer v-model:open="open" :title="t('detail')" width="min(560px, 100vw)" destroy-on-close>
    <template v-if="record">
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <h3 class="m-0 min-w-0 break-all text-lg font-semibold">
          {{ record.displayName || record.username || '—' }}
        </h3>
        <a-tag :color="record.employmentStatus === 'active' ? 'success' : 'default'">
          {{ t(`states.${record.employmentStatus}`) }}
        </a-tag>
      </div>
      <a-descriptions :column="1" size="small" bordered>
        <a-descriptions-item :label="t('sourceName')">
          {{ record.local ? t('localSource') : record.sourceName }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('primaryDept')">
          <a-space wrap>
            <span>{{ departmentSummary(record).label }}</span>
            <a-tag v-if="!record.local && record.primaryMode !== 'pending'">
              {{ t(`modes.${record.primaryMode}`) }}
            </a-tag>
          </a-space>
        </a-descriptions-item>
        <a-descriptions-item :label="t('account')">
          <EmployeeAccount :user-id="record.userId" @navigate="open = false" />
        </a-descriptions-item>
      </a-descriptions>

      <section v-for="section in sections" :key="section.key" class="mt-6">
        <h4 class="mb-2 font-semibold">{{ section.title }}</h4>
        <a-empty v-if="section.entries.length === 0" :description="$t('common.noData')" />
        <ul v-else class="m-0 list-none divide-y rounded-lg border px-4">
          <li v-for="entry in section.entries" :key="entry.key" class="py-3">
            <div class="flex flex-wrap items-center gap-2">
              <span class="min-w-0 break-all font-medium" :title="t('department')">
                {{ entry.deptName || '—' }}
              </span>
              <a-tag v-if="entry.isPrimary" class="!me-0" color="blue">
                {{ t('primaryDept') }}
              </a-tag>
              <a-tag
                class="!me-0 ms-auto"
                :title="t('membershipState')"
                :color="statusColor(entry.status)"
              >
                {{ t(`states.${entry.status}`) }}
              </a-tag>
            </div>
            <dl class="mb-0 mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm">
              <template
                v-for="item in entry.items"
                :key="`${item.identityId}:${item.externalDeptId}`"
              >
                <dt class="text-muted-foreground">{{ t('membershipSource') }}</dt>
                <dd class="m-0 break-all">
                  {{ item.sourceId === '0' ? t('localSource') : item.sourceName }}
                </dd>
                <template v-if="item.externalDeptId">
                  <dt class="text-muted-foreground">{{ t('externalId') }}</dt>
                  <dd class="m-0 break-all font-mono" dir="ltr">{{ item.externalDeptId }}</dd>
                </template>
              </template>
            </dl>
          </li>
        </ul>
      </section>
    </template>
  </a-drawer>
</template>
