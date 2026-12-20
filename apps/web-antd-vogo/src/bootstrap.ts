import { createApp, watchEffect } from 'vue';

import { registerAccessDirective } from '@vben/access';
import { registerLoadingDirective } from '@vben/common-ui/es/loading';
import { preferences } from '@vben/preferences';
import { initStores } from '@vben/stores';
import '@vben/styles';
import '@vben/styles/antd';
import { setupSelectableLabels } from '@vben/utils';

import { useTitle } from '@vueuse/core';
import Antd from 'ant-design-vue';

import { $t, registerMenuTitleSource, setupI18n } from '#/locales';

import { syncStaticFeedback } from './adapter/antd-config';
import { initComponentAdapter } from './adapter/component';
import { setupDatePickerTimezone } from './adapter/date-picker-timezone';
import { initSetupVbenForm } from './adapter/form';
import App from './app.vue';
import { registerFieldAwareControls } from './components/field-aware-controls';
import { registerResizableTable } from './components/resizable-table';
import { setupAccountTimezone } from './composables/account-timezone';
import { router } from './router';
import { createMenuTitleSource } from './router/menu-titles';
import { syncAccessAcrossTabs } from './store/cross-tab-session';

async function bootstrap(namespace: string) {
  // 初始化组件适配器
  await initComponentAdapter();

  // 初始化表单组件
  await initSetupVbenForm();

  // // 设置弹窗的默认配置
  // setDefaultModalProps({
  //   fullscreenButton: false,
  // });
  // // 设置抽屉的默认配置
  // setDefaultDrawerProps({
  //   zIndex: 1020,
  // });

  const app = createApp(App);

  // 全局注册 Ant Design Vue 组件（a-card、a-table、a-form 等）
  app.use(Antd);
  registerFieldAwareControls(app);
  // 所有列表按字段权限去掉看不到的列，并且都可以拖动列宽（<a-table> 和加了 v-resizable-columns 的原生表格）。
  registerResizableTable(app);

  // 注册v-loading指令
  registerLoadingDirective(app, {
    loading: 'loading', // 在这里可以自定义指令名称，也可以明确提供false表示不注册这个指令
    spinning: 'spinning',
  });

  // 国际化 i18n 配置
  await setupI18n(app);

  // 配置 pinia-tore
  await initStores(app, { namespace });
  // 时区随偏好设置保存到账号，选项为浏览器支持的全部时区。
  setupAccountTimezone();
  // 日期时间选择器按界面时区显示和收发，与 formatDateTime 显示的钟点一致。
  setupDatePickerTimezone();
  // 其他标签页退出、换账号或锁屏时本页跟随。
  syncAccessAcrossTabs(namespace);
  // 表单项名称可以双击或拖选后复制，不会被点击跳到输入框而取消选中。
  setupSelectableLabels();

  // 安装权限指令
  registerAccessDirective(app);

  // 初始化 tippy
  const { initTippy } = await import('@vben/common-ui/es/tippy');
  initTippy(app);

  // 首次导航可能在根组件挂载前就触发菜单加载提示或请求报错。
  syncStaticFeedback();
  app.use(router);
  // 切换语言时，内置菜单标题按新语言重新取。
  registerMenuTitleSource(createMenuTitleSource(router));

  // 配置Motion插件
  const { MotionPlugin } = await import('@vben/plugins/motion');
  app.use(MotionPlugin);

  // 动态更新标题
  watchEffect(() => {
    if (preferences.app.dynamicTitle) {
      const routeTitle = router.currentRoute.value.meta?.title;
      const pageTitle = (routeTitle ? `${$t(routeTitle)} - ` : '') + preferences.app.name;
      useTitle(pageTitle);
    }
  });

  app.mount('#app');
}

export { bootstrap };
