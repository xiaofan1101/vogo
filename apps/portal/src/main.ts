import { createApp } from 'vue';

import { setupSelectableLabels } from '../../../packages/utils/src/selectable-labels';
import App from './App.vue';
import { createPortalRouter } from './router';

import './styles.css';

// 表单项名称可以双击或拖选后复制，不会被点击跳到输入框而取消选中。
setupSelectableLabels();
createApp(App).use(createPortalRouter()).mount('#app');
