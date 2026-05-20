import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:workflow",
      order: 16,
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
        meta: { icon: "lucide:gauge", title: "风控工作台" },
      },
      {
        name: "RuleIngestTask",
        path: "/rule/ingest-task",
        component: () => import("#/views/rule/ingest-task/index.vue"),
        meta: { icon: "lucide:radio-receiver", title: "输入任务" },
      },
      {
        name: "RuleOutputRoute",
        path: "/rule/output-route",
        component: () => import("#/views/rule/output-route/index.vue"),
        meta: { icon: "lucide:route", title: "输出任务" },
      },
      {
        name: "RuleList",
        path: "/rule/list",
        component: () => import("#/views/rule/list/index.vue"),
        meta: { icon: "lucide:list-checks", title: "规则管理" },
      },
      {
        name: "RuleEventSchema",
        path: "/rule/event-schema",
        component: () => import("#/views/rule/event-schema/index.vue"),
        meta: { icon: "lucide:braces", title: "事件模型" },
      },
      {
        name: "RuleDataSource",
        path: "/rule/data-source",
        component: () => import("#/views/rule/data-source/index.vue"),
        meta: { icon: "lucide:database", title: "数据输入" },
      },
      {
        name: "RuleOutputSource",
        path: "/rule/output-source",
        component: () => import("#/views/rule/output-source/index.vue"),
        meta: { icon: "lucide:send", title: "数据输出" },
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
