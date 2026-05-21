import { requestClient } from "#/api/request";

export namespace AppApi {
  export interface Item {
    id: string;
    name: string;
    code: string;
    type: string;
    status: number;
    remark: string;
    createdAt: string;
  }
}

export async function getAppListApi(params: Record<string, any>) {
  return requestClient.get<{ items: AppApi.Item[]; total: number }>("/admin/app/list", {
    params,
  });
}

export async function saveAppApi(data: Record<string, any>) {
  return requestClient.post("/admin/app/edit", data);
}

export async function deleteAppApi(ids: string[]) {
  return requestClient.post("/admin/app/delete", { ids });
}

export async function setAppStatusApi(id: string, status: number) {
  return requestClient.post("/admin/app/status", { id, status });
}
