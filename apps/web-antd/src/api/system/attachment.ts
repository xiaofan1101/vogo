import { requestClient } from "#/api/request";

export namespace AttachmentApi {
  export interface Item {
    id: number;
    name: string;
    url: string;
    size: number;
    ext: string;
    mimeType: string;
    driver: string;
    path: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    ext?: string;
    driver?: string;
  }
}

/** 获取文件列表 */
export async function getAttachmentListApi(params: AttachmentApi.ListParams) {
  return requestClient.get<{ items: AttachmentApi.Item[]; total: number }>("/admin/attachment/list", {
    params,
  });
}

/** 删除文件 */
export async function deleteAttachmentApi(ids: number[]) {
  return requestClient.post("/admin/attachment/delete", { ids });
}
