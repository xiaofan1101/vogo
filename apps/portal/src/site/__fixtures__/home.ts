import type { ArticleItem, BlockItem, SiteConfig } from '../../api';
import type { SiteState } from '../use-site';

function block(code: string, overrides: Partial<BlockItem>): BlockItem {
  return {
    code,
    content: '',
    extra: {},
    id: code,
    image: '',
    linkUrl: '',
    pageSlug: 'home',
    sort: 0,
    status: 1,
    subtitle: '',
    title: '',
    ...overrides,
  };
}

function site(name: string, primaryColor: string): SiteConfig {
  return {
    adminEntryEnabled: false,
    copyrightOwner: name,
    domain: '',
    favicon: '',
    icp: '京ICP备1号',
    logo: '',
    name,
    primaryColor,
    serviceEmail: 'help@nova.example.com',
    servicePhone: '400-000-0000',
    systemName: name,
    template: 'clean',
    tenantId: 'tenant-a',
  };
}

export const fullBlocks: BlockItem[] = [
  block('announcement', { linkUrl: '/news', title: '5.7 已发布' }),
  block('hero', {
    extra: {
      badge: '新版本',
      highlights: ['数据库行级隔离', '企业登录'],
      primaryAction: { text: '免费试用', url: '/member' },
      secondaryAction: { text: '查看文档', url: '/docs' },
    },
    subtitle: '一体化的 SaaS 底座',
    title: '一套系统，交付每一个租户',
  }),
  block('features', {
    extra: {
      items: ['layers', 'users', 'file-text', 'sliders', 'cpu', 'activity'].map((icon, index) => ({
        description: `说明 ${index + 1}`,
        icon,
        points: ['要点 A', '要点 B'],
        title: `能力 ${index + 1}`,
      })),
    },
    subtitle: '从开通到运营',
    title: '平台核心能力',
  }),
  block('showcase', {
    extra: {
      items: [
        {
          description: '多环境发布',
          kicker: '配置中心',
          link: { text: '了解', url: '/docs' },
          points: [{ text: '可回滚', title: '版本化' }],
          title: '多环境配置',
        },
      ],
    },
  }),
  block('pricing', {
    extra: {
      plans: [
        { highlighted: false, name: '标准版', note: '起步' },
        { highlighted: true, name: '专业版', note: '推荐' },
      ],
      rows: [
        { label: '官网', values: ['yes', 'yes'] },
        { label: '技术支持', values: ['社区', '工单'] },
      ],
    },
    title: '版本对比',
  }),
  block('cases', { extra: { items: [{ name: 'Acme', summary: '案例简介' }] }, title: '客户案例' }),
  block('cta', {
    extra: { primaryAction: { text: '开始使用', url: '/member' } },
    title: '准备好了吗？',
  }),
  block('footer', {
    content: '运营底座',
    extra: {
      columns: [{ links: [{ text: '文档', url: '/docs' }], title: '资源' }],
    },
  }),
];

export const articles: ArticleItem[] = [
  {
    content: '',
    cover: '',
    id: '1',
    publishedAt: '2026-10-01',
    slug: 'release',
    summary: '新版本发布',
    title: '版本发布',
    type: 'article',
  },
];

/** 构造模板渲染所需的站点状态。 */
export function siteState(options: {
  blocks: BlockItem[];
  brandColor?: string;
  name: string;
  withArticles?: boolean;
}): SiteState {
  const brandColor = options.brandColor ?? '#10b981';
  return {
    articles: options.withArticles ? articles : [],
    brandColor,
    error: '',
    hasDocs: false,
    loaded: true,
    loading: false,
    sections: Object.fromEntries(options.blocks.map((item) => [item.code, item])),
    site: site(options.name, brandColor),
    template: 'clean',
  };
}
