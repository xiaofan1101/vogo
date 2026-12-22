import type { AuditInfo } from '#/api/core/audit';
import type { SiblingOrder } from '#/api/core/sibling-order';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';
import { stepUpPost } from '#/api/step-up';

export namespace MenuApi {
  export interface Item extends AuditInfo {
    id: string;
    pid: string;
    name: string;
    title: string;
    path: string;
    component: string;
    icon: string;
    type: number;
    authCode: string;
    redirect: string;
    hideInMenu: boolean;
    affixTab: boolean;
    /** 缓存页面状态。 */
    keepAlive: boolean;
    /** 在新窗口打开的外部地址。 */
    link: string;
    /** 在系统内嵌入的外部页面地址。 */
    iframeSrc: string;
    status: number;
    canReorder?: boolean;
    sort: number;
    remark: string;
    /** 只属于平台租户的菜单，不能放进租户套餐。 */
    platformOnly: boolean;
    /** 所有租户都有的基础菜单（我的套餐），套餐里固定勾选、不能取消。 */
    tenantBaseline: boolean;
    children?: Item[];
  }
  export interface EditParams {
    id?: string;
    pid?: string;
    name: string;
    title: string;
    path?: string;
    component?: string;
    icon?: string;
    type?: number;
    authCode?: string;
    redirect?: string;
    hideInMenu?: boolean;
    affixTab?: boolean;
    keepAlive?: boolean;
    link?: string;
    iframeSrc?: string;
    status?: number;
    remark?: string;
  }
}

/** 获取菜单列表 */
export async function getMenuListApi() {
  return requestClient.get<MenuApi.Item[]>('/admin/menu/list');
}

/** 新增菜单 */
export async function createMenuApi(data: CreatePayload<MenuApi.EditParams>) {
  return stepUpPost('/admin/menu/create', data);
}

/** 修改菜单 */
export async function updateMenuApi(data: UpdatePayload<MenuApi.EditParams>) {
  return stepUpPost('/admin/menu/update', data);
}

/** 删除菜单 */
export async function deleteMenuApi(ids: string[]) {
  return stepUpPost('/admin/menu/delete', { ids });
}

/** 设置菜单状态 */
export async function setMenuStatusApi(ids: string[], status: number) {
  return stepUpPost('/admin/menu/status', { ids, status });
}

/** 按拖拽结果保存同一父级下全部菜单的顺序 */

export function sortMenuApi(order: SiblingOrder) {
  return requestClient.post('/admin/menu/sort', order);
}
