<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { MenuPageMode } from './menu-page-mode';

import type { MenuApi } from '#/api/system/menu';

import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { editMenuApi, getMenuListApi } from '#/api/system/menu';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { isWebAddress, menuEditPayload, menuPageMode } from './menu-page-mode';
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
const pageMode = ref<MenuPageMode>('page');
const formState = ref<MenuApi.EditParams>({
  affixTab: false,
  authCode: '',
  component: '',
  hideInMenu: false,
  icon: '',
  iframeSrc: '',
  keepAlive: false,
  link: '',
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

/** 外链与内嵌地址的必填和格式校验。 */
function webAddressRule(required: boolean) {
  return {
    trigger: 'blur',
    validator: (_rule: unknown, value?: string) => {
      if (!value?.trim()) {
        return required
          ? Promise.reject(new Error($t('system.texts.enterAWebAddress')))
          : Promise.resolve();
      }
      return isWebAddress(value)
        ? Promise.resolve()
        : Promise.reject(new Error($t('system.texts.webAddressMustStartWithHttp')));
    },
  };
}

const rules = computed(() => ({
  iframeSrc: [webAddressRule(pageMode.value === 'iframe')],
  link: [webAddressRule(pageMode.value === 'link')],
  name: [{ message: $t('system.texts.enterAMenuName'), required: true, trigger: 'blur' }],
  title: [{ message: $t('system.texts.enterAMenuTitle'), required: true, trigger: 'blur' }],
}));

const pageModeOptions = computed(() => [
  { label: $t('system.texts.systemPage'), value: 'page' },
  { label: $t('system.texts.externalLink'), value: 'link' },
  { label: $t('system.texts.embeddedPage'), value: 'iframe' },
]);
const isMenuPage = computed(() => formState.value.type === MENU_TYPE.menu);

/** Menu type options. */
const menuTypeOptions = computed(() => [
  { label: $t('system.texts.directory'), value: MENU_TYPE.directory },
  { label: $t('system.texts.menu'), value: MENU_TYPE.menu },
  { label: $t('system.texts.button'), value: MENU_TYPE.button },
]);

/** Build tree data. Buttons cannot have children, so they are not offered as parents. */
function buildTreeData(list: MenuApi.Item[]): TreeSelectProps['treeData'] {
  return list
    .filter((item) => item.type !== MENU_TYPE.button)
    .map((item) => ({
      children: item.children ? buildTreeData(item.children) : [],
      title: item.title,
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
          iframeSrc: props.record.iframeSrc,
          keepAlive: props.record.keepAlive,
          link: props.record.link,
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
          iframeSrc: '',
          keepAlive: false,
          link: '',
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
    pageMode.value = menuPageMode(props.record);
  }
});

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    await editMenuApi(menuEditPayload(formState.value, pageMode.value));
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } catch (error) {
    if (!(error instanceof StepUpInterrupted)) throw error;
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editMenu') : $t('system.texts.addMenu')"
    @ok="handleOk"
    icon="lucide:panels-top-left"
  >
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection :title="$t('formLayout.basic')" icon="lucide:panel-top">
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
      </FormSection>
      <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
        <a-form-item
          v-if="formState.type !== MENU_TYPE.button"
          :label="$t('system.texts.routePath')"
          name="path"
        >
          <a-input
            v-model:value="formState.path"
            :placeholder="$t('system.texts.enterARoutePath')"
          />
        </a-form-item>
        <a-form-item v-if="isMenuPage" :label="$t('system.texts.openMode')">
          <a-radio-group v-model:value="pageMode" :options="pageModeOptions" />
        </a-form-item>
        <a-form-item
          v-if="isMenuPage && pageMode === 'page'"
          :label="$t('system.texts.componentPath')"
          name="component"
        >
          <a-input
            v-model:value="formState.component"
            :placeholder="$t('system.texts.enterAComponentPath')"
          />
        </a-form-item>
        <a-form-item
          v-if="isMenuPage && pageMode === 'link'"
          :label="$t('system.texts.externalLink')"
          name="link"
        >
          <a-input v-model:value="formState.link" placeholder="https://" />
        </a-form-item>
        <a-form-item
          v-if="isMenuPage && pageMode === 'iframe'"
          :label="$t('system.texts.embeddedPage')"
          name="iframeSrc"
        >
          <a-input v-model:value="formState.iframeSrc" placeholder="https://" />
        </a-form-item>
        <a-form-item
          v-if="formState.type !== MENU_TYPE.button"
          :label="$t('system.texts.icon')"
          name="icon"
        >
          <a-input
            v-model:value="formState.icon"
            :placeholder="$t('system.texts.enterAnIconName')"
          />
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
      </FormSection>
      <FormSection :title="$t('formLayout.more')" icon="lucide:sliders-horizontal">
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
        <a-form-item
          v-if="isMenuPage && pageMode !== 'link'"
          :label="$t('system.texts.keepPageAlive')"
          name="keepAlive"
        >
          <a-switch v-model:checked="formState.keepAlive" />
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
          <DictSelect
            v-model:value="formState.status"
            :placeholder="$t('system.texts.selectAStatus')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item class="field-wide" :label="$t('system.texts.remarks')" name="remark">
          <a-textarea
            v-model:value="formState.remark"
            :rows="3"
            :placeholder="$t('system.texts.enterRemarks')"
          />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
