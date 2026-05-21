import { requestClient } from "#/api/request";

export namespace NoticeApi {
  export interface Item {
    id: string;
    title: string;
    content: string;
    type: number;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    title?: string;
    type?: number;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    title: string;
    content: string;
    type?: number;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取通知公告列表 */
export async function getNoticeListApi(params: NoticeApi.ListParams) {
  return requestClient.get<{ items: NoticeApi.Item[]; total: number }>("/admin/notice/list", {
    params,
  });
}

/** 编辑通知公告 */
export async function editNoticeApi(data: NoticeApi.EditParams) {
  return requestClient.post("/admin/notice/edit", data);
}

/** 删除通知公告 */
export async function deleteNoticeApi(ids: string[]) {
  return requestClient.post("/admin/notice/delete", { ids });
}

/** 设置通知公告状态 */
export async function setNoticeStatusApi(id: string, status: number) {
  return requestClient.post("/admin/notice/status", { id, status });
}
