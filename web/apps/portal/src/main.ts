import { createApp } from 'vue';

import { setupSelectableLabels } from '../../../packages/utils/src/selectable-labels';
import App from './App.vue';
import { portalDirection, portalLanguage } from './locales/language';
import { createPortalRouter } from './router';

import './styles.css';
import './markdown.css';

// 页面语言跟随文案语言，读屏软件和浏览器翻译按它识别。
document.documentElement.lang = portalLanguage;
document.documentElement.dir = portalDirection(portalLanguage);
// 表单项名称可以双击或拖选后复制，不会被点击跳到输入框而取消选中。
setupSelectableLabels();
createApp(App).use(createPortalRouter()).mount('#app');
