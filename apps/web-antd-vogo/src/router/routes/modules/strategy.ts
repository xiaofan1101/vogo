import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:workflow",
      order: 8,
      title: "策略引擎",
    },
    name: "StrategyEngine",
    path: "/strategy",
    redirect: "/strategy/workbench",
    children: [
      {
        name: "StrategyWorkbench",
        path: "/strategy/workbench",
        component: () => import("#/views/strategy/workbench/index.vue"),
        meta: { icon: "lucide:gauge", title: "工作台" },
      },
      {
        name: "StrategyList",
        path: "/strategy/list",
        component: () => import("#/views/strategy/list/index.vue"),
        meta: { icon: "lucide:list-checks", title: "策略管理" },
      },
      {
        name: "StrategyEventSchema",
        path: "/strategy/event-schema",
        component: () => import("#/views/strategy/event-schema/index.vue"),
        meta: { icon: "lucide:braces", title: "事件模型" },
      },
      {
        name: "StrategyActionList",
        path: "/strategy/action",
        component: () => import("#/views/strategy/action/index.vue"),
        meta: { icon: "lucide:shield-check", title: "动作定义" },
      },
      {
        name: "StrategyTestRunner",
        path: "/strategy/test",
        component: () => import("#/views/strategy/test/index.vue"),
        meta: { icon: "lucide:play-circle", title: "测试运行" },
      },
      {
        name: "StrategyExecutionLog",
        path: "/strategy/log",
        component: () => import("#/views/strategy/log/index.vue"),
        meta: { icon: "lucide:scroll-text", title: "执行日志" },
      },
      {
        name: "StrategyIngestLog",
        path: "/strategy/ingest-log",
        component: () => import("#/views/strategy/ingest-log/index.vue"),
        meta: { icon: "lucide:inbox", title: "接入日志" },
      },
      {
        name: "StrategyOutputLog",
        path: "/strategy/output-log",
        component: () => import("#/views/strategy/output-log/index.vue"),
        meta: { icon: "lucide:logs", title: "输出日志" },
      },
      {
        name: "StrategyEventQueue",
        path: "/strategy/event-queue",
        component: () => import("#/views/strategy/event-queue/index.vue"),
        meta: { icon: "lucide:refresh-cw", title: "事件队列" },
      },
      {
        name: "StrategySecurityDetection",
        path: "/strategy/security",
        component: () => import("#/views/strategy/security/index.vue"),
        meta: { icon: "lucide:shield-alert", title: "安全检测" },
      },
      {
        name: "StrategyConfig",
        path: "/strategy/config",
        component: () => import("#/views/strategy/config/index.vue"),
        meta: { icon: "lucide:settings-2", title: "策略配置" },
      },
    ],
  },
];

export default routes;
