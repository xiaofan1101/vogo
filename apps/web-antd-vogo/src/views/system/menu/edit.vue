<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message, type TreeSelectProps } from 'ant-design-vue';

import { editMenuApi, getMenuListApi, type MenuApi } from '#/api/system/menu';
import { $t } from '#/locales';
import { localizeBuiltInMenuTitle } from '#/utils/navigation';

import { MENU_TYPE } from './menu-type';

defineOptions({ name: 'MenuEdit' });

const props = defineProps<{
  record?: MenuApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const menuList = ref<MenuApi.Item[]>([]);
const formRef = ref();
const formState = ref<MenuApi.EditParams>({
  affixTab: false,
  authCode: '',
  component: '',
  hideInMenu: false,
  icon: '',
  name: '',
  path: '',
  pid: '0',
  redirect: '',
  remark: '',
  sort: 0,
  status: 1,
  title: '',
  type: MENU_TYPE.directory,
});

const rules = computed(() => ({
  name: [{ message: $t('system.texts.enterAMenuName'), required: true, trigger: 'blur' }],
  title: [{ message: $t('system.texts.enterAMenuTitle'), required: true, trigger: 'blur' }],
}));

/** Menu type options. */
const menuTypeOptions = computed(() => [
  { label: $t('system.texts.directory'), value: MENU_TYPE.directory },
  { label: $t('system.texts.menu'), value: MENU_TYPE.menu },
  { label: $t('system.texts.button'), value: MENU_TYPE.button },
]);

/** Build tree data. */
function buildTreeData(list: MenuApi.Item[]): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children ? buildTreeData(item.children) : [],
    title: localizeBuiltInMenuTitle(item),
    value: item.id,
  }));
}

const menuTree = computed<TreeSelectProps['treeData']>(() => [
  {
    children: buildTreeData(menuList.value),
    title: $t('system.texts.topLevelMenu'),
    value: '0',
  },
]);

/** Load the menu tree. */
async function loadMenuTree() {
  menuList.value = await getMenuListApi();
}

watch(open, async (val) => {
  if (val) {
    await loadMenuTree();
    await nextTick();
    formState.value = props.record
      ? {
          affixTab: props.record.affixTab,
          authCode: props.record.authCode,
          component: props.record.component,
          hideInMenu: props.record.hideInMenu,
          icon: props.record.icon,
          id: props.record.id,
          name: props.record.name,
          path: props.record.path,
          pid: props.record.pid,
          redirect: props.record.redirect,
          remark: props.record.remark,
          sort: props.record.sort,
          status: props.record.status,
          title: props.record.title,
          type: props.record.type,
        }
      : {
          affixTab: false,
          authCode: '',
          component: '',
          hideInMenu: false,
          icon: '',
          name: '',
          path: '',
          pid: '0',
          redirect: '',
          remark: '',
          sort: 0,
          status: 1,
          title: '',
          type: MENU_TYPE.directory,
        };
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editMenuApi(formState.value);
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editMenu') : $t('system.texts.addMenu')"
    :width="640"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.parentMenu')" name="pid">
        <a-tree-select
          v-model:value="formState.pid"
          :tree-data="menuTree"
          allow-clear
          :placeholder="$t('system.texts.selectAParentMenu')"
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.menuType')" name="type">
        <a-radio-group v-model:value="formState.type" :options="menuTypeOptions" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.menuName')" name="name">
        <a-input
          v-model:value="formState.name"
          :placeholder="$t('system.texts.enterTheMenuNameRouteName')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.menuTitle')" name="title">
        <a-input
          v-model:value="formState.title"
          :placeholder="$t('system.texts.enterTheMenuTitleDisplayName')"
        />
      </a-form-item>
      <a-form-item
        v-if="formState.type !== MENU_TYPE.button"
        :label="$t('system.texts.routePath')"
        name="path"
      >
        <a-input v-model:value="formState.path" :placeholder="$t('system.texts.enterARoutePath')" />
      </a-form-item>
      <a-form-item
        v-if="formState.type === MENU_TYPE.menu"
        :label="$t('system.texts.componentPath')"
        name="component"
      >
        <a-input
          v-model:value="formState.component"
          :placeholder="$t('system.texts.enterAComponentPath')"
        />
      </a-form-item>
      <a-form-item
        v-if="formState.type !== MENU_TYPE.button"
        :label="$t('system.texts.icon')"
        name="icon"
      >
        <a-input v-model:value="formState.icon" :placeholder="$t('system.texts.enterAnIconName')" />
      </a-form-item>
      <a-form-item
        v-if="formState.type === MENU_TYPE.button"
        :label="$t('system.texts.permissionIdentifier')"
        name="authCode"
      >
        <a-input
          v-model:value="formState.authCode"
          :placeholder="$t('system.texts.enterAPermissionIdentifier')"
        />
      </a-form-item>
      <a-form-item
        v-if="formState.type === MENU_TYPE.directory"
        :label="$t('system.texts.redirect')"
        name="redirect"
      >
        <a-input
          v-model:value="formState.redirect"
          :placeholder="$t('system.texts.enterARedirectPath')"
        />
      </a-form-item>
      <a-form-item
        v-if="formState.type !== MENU_TYPE.button"
        :label="$t('system.texts.hideMenu')"
        name="hideInMenu"
      >
        <a-switch v-model:checked="formState.hideInMenu" />
      </a-form-item>
      <a-form-item
        v-if="formState.type === MENU_TYPE.menu"
        :label="$t('system.texts.pinnedTab')"
        name="affixTab"
      >
        <a-switch v-model:checked="formState.affixTab" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.sortOrder')" name="sort">
        <a-input-number
          v-model:value="formState.sort"
          :min="0"
          :placeholder="$t('system.texts.enterASortOrder')"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.status')" name="status">
        <a-select v-model:value="formState.status" :placeholder="$t('system.texts.selectAStatus')">
          <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
