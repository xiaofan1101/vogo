import { requestClient } from "#/api/request";

export namespace AttachmentApi {
  export interface Item {
    id: string;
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
  return requestClient.get<{ items: AttachmentApi.Item[]; total: number }>(
    "/admin/attachment/list",
    {
      params,
    },
  );
}

/** 删除文件 */
export async function deleteAttachmentApi(ids: string[]) {
  return requestClient.post("/admin/attachment/delete", { ids });
}

/** 获取临时访问地址 */
export async function signAttachmentUrlApi(id: string) {
  return requestClient.get<{ expiresAt: number; url: string }>("/admin/attachment/sign-url", {
    params: { id },
  });
}

/** 上传文件 */
export async function uploadAttachmentApi(file: File) {
  const formData = new FormData();
  formData.append("file", file);
  return requestClient.post<{ id: string }>("/admin/attachment/upload", formData, {
    headers: { "Content-Type": "multipart/form-data" },
  });
}
