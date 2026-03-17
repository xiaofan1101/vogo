import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:settings",
      order: 10,
      title: "系统管理",
    },
    name: "System",
    path: "/system",
    children: [
      {
        name: "UserManagement",
        path: "/system/user",
        component: () => import("#/views/system/user/index.vue"),
        meta: { icon: "lucide:users", title: "用户管理" },
      },
      {
        name: "RoleManagement",
        path: "/system/role",
        component: () => import("#/views/system/role/index.vue"),
        meta: { icon: "lucide:shield", title: "角色管理" },
      },
      {
        name: "MenuManagement",
        path: "/system/menu",
        component: () => import("#/views/system/menu/index.vue"),
        meta: { icon: "lucide:list-tree", title: "菜单管理" },
      },
      {
        name: "DeptManagement",
        path: "/system/dept",
        component: () => import("#/views/system/dept/index.vue"),
        meta: { icon: "lucide:building-2", title: "部门管理" },
      },
      {
        name: "PostManagement",
        path: "/system/post",
        component: () => import("#/views/system/post/index.vue"),
        meta: { icon: "lucide:briefcase", title: "岗位管理" },
      },
    ],
  },
];

export default routes;
