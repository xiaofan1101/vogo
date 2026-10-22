import type { Component } from 'vue';

import type { SiteTemplate } from '../site/templates';

import CleanHome from './clean/Home.vue';
import CleanLayout from './clean/Layout.vue';
import GradientHome from './gradient/Home.vue';
import GradientLayout from './gradient/Layout.vue';
import MidnightHome from './midnight/Home.vue';
import MidnightLayout from './midnight/Layout.vue';

export interface SiteTemplateComponents {
  Home: Component;
  Layout: Component;
}

/** 模板只负责呈现；数据读取、显隐与兜底由 site 目录统一提供。 */
export const templateRegistry: Record<SiteTemplate, SiteTemplateComponents> = {
  clean: { Home: CleanHome, Layout: CleanLayout },
  gradient: { Home: GradientHome, Layout: GradientLayout },
  midnight: { Home: MidnightHome, Layout: MidnightLayout },
};
