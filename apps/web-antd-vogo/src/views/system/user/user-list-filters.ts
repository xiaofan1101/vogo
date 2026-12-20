import type { Ref } from 'vue';

import type { ListFilterField } from '#/utils/list-filters';

import { computed } from 'vue';

import { useAccess } from '@vben/access';

import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';

type Options = Ref<{ label: string; value: string }[]>;

/** 用户列表「更多筛选」的字段：部门、角色、岗位按查看权限出现，邮箱和手机号按字段权限出现。 */
export function useUserFilterFields(source: {
  deptOptions: Options;
  postOptions: Options;
  roleOptions: Options;
  searchableFields: Ref<string[]>;
}) {
  const { hasAccessByCodes } = useAccess();
  const extraFilterFields = computed<ListFilterField[]>(
    () =>
      [
        {
          key: 'deptId',
          label: $t('listFilter.department'),
          kind: 'select',
          options: source.deptOptions.value,
        },
        {
          key: 'roleId',
          label: $t('listFilter.role'),
          kind: 'select',
          options: source.roleOptions.value,
        },
        { key: 'phone', label: $t('listFilter.phone') },
        { key: 'email', label: $t('listFilter.email') },
        {
          key: 'lockedState',
          label: $t('listFilter.lockedState'),
          kind: 'select',
          options: [
            { label: $t('listFilter.locked'), value: 'locked' },
            { label: $t('listFilter.unlocked'), value: 'unlocked' },
          ],
        },
        {
          key: 'createdFrom',
          toKey: 'createdTo',
          label: $t('listFilter.createdRange'),
          kind: 'date-range',
        },
      ].filter((field) => {
        if (['email', 'phone'].includes(field.key)) {
          return source.searchableFields.value.includes(field.key);
        }
        if (field.key === 'deptId') return hasAccessByCodes(['system:dept:list']);
        if (field.key === 'roleId') return hasAccessByCodes(['system:role:list']);
        return true;
      }) as ListFilterField[],
  );
  const completeFilterFields = computed(() =>
    completeListFilterFields('user', extraFilterFields.value, source.searchableFields.value).map(
      (field): ListFilterField => {
        if (field.key === 'filter.postId' && hasAccessByCodes(['system:post:list']))
          return {
            ...field,
            kind: 'select',
            label: $t('system.texts.post'),
            options: source.postOptions.value,
          };
        if (field.key === 'filter.deptScopeId' && hasAccessByCodes(['system:dept:list']))
          return { ...field, kind: 'select', options: source.deptOptions.value };
        return field;
      },
    ),
  );
  return { completeFilterFields, extraFilterFields };
}
