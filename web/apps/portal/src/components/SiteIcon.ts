import { defineComponent, h } from 'vue';

type Shape = [tag: string, attrs: Record<string, number | string>];

const path = (d: string): Shape => ['path', { d }];
const circle = (cx: number, cy: number, r: number): Shape => ['circle', { cx, cy, r }];
const rect = (x: number, y: number, width: number, height: number, rx = 0): Shape => [
  'rect',
  { height, rx, width, x, y },
];

/** 线性图标；前 16 个与服务端 SiteIcons 一致，其余为界面图标。 */
const ICONS: Record<string, Shape[]> = {
  activity: [path('M22 12h-4l-3 9L9 3l-3 9H2')],
  'arrow-right': [path('M5 12h14'), path('m12 5 7 7-7 7')],
  'bar-chart': [path('M12 20V10'), path('M18 20V4'), path('M6 20v-4')],
  bell: [path('M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9'), path('M13.73 21a2 2 0 0 1-3.46 0')],
  check: [path('M20 6 9 17l-5-5')],
  'chevron-right': [path('m9 18 6-6-6-6')],
  cloud: [path('M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z')],
  cpu: [
    rect(4, 4, 16, 16, 2),
    rect(9, 9, 6, 6),
    path('M9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3'),
  ],
  database: [
    ['ellipse', { cx: 12, cy: 5, rx: 9, ry: 3 }],
    path('M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5'),
    path('M3 12c0 1.66 4 3 9 3s9-1.34 9-3'),
  ],
  copy: [rect(9, 9, 13, 13, 2), path('M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1')],
  'file-text': [
    path('M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z'),
    path('M14 2v6h6'),
    path('M16 13H8'),
    path('M16 17H8'),
  ],
  'git-branch': [path('M6 3v12'), circle(18, 6, 3), circle(6, 18, 3), path('M18 9a9 9 0 0 1-9 9')],
  globe: [
    circle(12, 12, 10),
    path('M2 12h20'),
    path(
      'M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z',
    ),
  ],
  layers: [path('M12 2 2 7l10 5 10-5-10-5z'), path('m2 17 10 5 10-5'), path('m2 12 10 5 10-5')],
  lock: [rect(3, 11, 18, 11, 2), path('M7 11V7a5 5 0 0 1 10 0v4')],
  menu: [path('M4 6h16'), path('M4 12h16'), path('M4 18h16')],
  'message-square': [path('M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z')],
  minus: [path('M5 12h14')],
  moon: [path('M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z')],
  search: [circle(11, 11, 8), path('m21 21-4.3-4.3')],
  shield: [path('M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z')],
  sliders: [path('M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6')],
  sun: [
    circle(12, 12, 4),
    path(
      'M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4',
    ),
  ],
  user: [circle(12, 8, 4), path('M4 21a8 8 0 0 1 16 0')],
  users: [
    path('M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2'),
    circle(9, 7, 4),
    path('M22 21v-2a4 4 0 0 0-3-3.87'),
    path('M16 3.13a4 4 0 0 1 0 7.75'),
  ],
  x: [path('M18 6 6 18'), path('m6 6 12 12')],
  zap: [path('M13 2 3 14h9l-1 8 10-12h-9l1-8z')],
};

/** 按名称渲染线性图标；未知名称不渲染任何内容。 */
export default defineComponent({
  name: 'SiteIcon',
  props: { name: { required: true, type: String } },
  setup(props) {
    return () => {
      // 只查自有属性，避免 constructor、__proto__ 等原型键被当作图标。
      if (!Object.hasOwn(ICONS, props.name)) return null;
      const shapes = ICONS[props.name];
      return h(
        'svg',
        {
          'aria-hidden': 'true',
          class: 'site-icon',
          fill: 'none',
          stroke: 'currentColor',
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          'stroke-width': 2,
          viewBox: '0 0 24 24',
        },
        shapes.map(([tag, attrs]) => h(tag, attrs)),
      );
    };
  },
});
