import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:workflow",
      order: 8,
      title: "规则引擎",
    },
    name: "RuleEngine",
    path: "/rule",
    redirect: "/rule/workbench",
    children: [
      {
        name: "RuleWorkbench",
        path: "/rule/workbench",
        component: () => import("#/views/rule/workbench/index.vue"),
        meta: { icon: "lucide:gauge", title: "工作台" },
      },
      {
        name: "RuleList",
        path: "/rule/list",
        component: () => import("#/views/rule/list/index.vue"),
        meta: { icon: "lucide:list-checks", title: "规则管理" },
      },
      {
        name: "RuleActionList",
        path: "/rule/action",
        component: () => import("#/views/rule/action/index.vue"),
        meta: { icon: "lucide:shield-check", title: "动作定义" },
      },
      {
        name: "RuleTestRunner",
        path: "/rule/test",
        component: () => import("#/views/rule/test/index.vue"),
        meta: { icon: "lucide:play-circle", title: "测试运行" },
      },
      {
        name: "RuleExecutionLog",
        path: "/rule/log",
        component: () => import("#/views/rule/log/index.vue"),
        meta: { icon: "lucide:scroll-text", title: "执行日志" },
      },
      {
        name: "RuleIngestLog",
        path: "/rule/ingest-log",
        component: () => import("#/views/rule/ingest-log/index.vue"),
        meta: { icon: "lucide:inbox", title: "接入日志" },
      },
      {
        name: "RuleOutputLog",
        path: "/rule/output-log",
        component: () => import("#/views/rule/output-log/index.vue"),
        meta: { icon: "lucide:logs", title: "输出日志" },
      },
      {
        name: "RuleEventQueue",
        path: "/rule/event-queue",
        component: () => import("#/views/rule/event-queue/index.vue"),
        meta: { icon: "lucide:refresh-cw", title: "事件队列" },
      },
      {
        name: "RuleSecurityDetection",
        path: "/rule/security",
        component: () => import("#/views/rule/security/index.vue"),
        meta: { icon: "lucide:shield-alert", title: "安全检测" },
      },
    ],
  },
];

export default routes;
