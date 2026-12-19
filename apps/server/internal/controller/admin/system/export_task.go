package system

import (
	"context"
	"io"
	"mime"
	"strconv"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/service/system/exporttask"
)

var ExportTask = cExportTask{}

type cExportTask struct{}

func (c *cExportTask) Preview(ctx context.Context, req *v1.ExportTaskPreviewReq) (*v1.ExportTaskPreviewRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	total, confirm, err := exporttask.ExportTask().Preview(ctx, &model.ExportTaskCreateInput{ExportType: req.ExportType, Query: req.Query, ActorUserId: r.GetCtxVar(consts.CtxKeyUserId).Int64(), ActorSessionVersion: r.GetCtxVar(consts.CtxKeySessionVersion).Int64()})
	if err != nil {
		return nil, err
	}
	return &v1.ExportTaskPreviewRes{Total: total, ConfirmRequired: confirm}, nil
}

func (c *cExportTask) Create(ctx context.Context, req *v1.ExportTaskCreateReq) (*v1.ExportTaskCreateRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	id, err := exporttask.ExportTask().Create(ctx, &model.ExportTaskCreateInput{ExportType: req.ExportType, Query: req.Query, Confirmed: req.Confirmed,
		ActorUserId: r.GetCtxVar(consts.CtxKeyUserId).Int64(), ActorSessionVersion: r.GetCtxVar(consts.CtxKeySessionVersion).Int64()})
	return &v1.ExportTaskCreateRes{Id: id}, err
}

func (c *cExportTask) List(ctx context.Context, req *v1.ExportTaskListReq) (*v1.ExportTaskListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "exportTask", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := exporttask.ExportTask().List(ctx, &model.ExportTaskListInput{Page: req.Page, PageSize: req.PageSize,
		ExportType: req.ExportType, Status: req.Status, All: req.All})
	if err != nil {
		return nil, err
	}
	items := make([]v1.ExportTaskItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, mapExportTaskItem(item))
	}
	return &v1.ExportTaskListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}

func (c *cExportTask) Detail(ctx context.Context, req *v1.ExportTaskDetailReq) (*v1.ExportTaskDetailRes, error) {
	item, err := exporttask.ExportTask().Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.ExportTaskDetailRes{Item: mapExportTaskItem(*item)}, nil
}

func (c *cExportTask) Cancel(ctx context.Context, req *v1.ExportTaskCancelReq) (*v1.ExportTaskCancelRes, error) {
	return &v1.ExportTaskCancelRes{}, exporttask.ExportTask().BatchCancel(ctx, req.Ids, req.PendingOnly)
}

func (c *cExportTask) Retry(ctx context.Context, req *v1.ExportTaskRetryReq) (*v1.ExportTaskRetryRes, error) {
	sessionVersion := ghttp.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeySessionVersion).Int64()
	return &v1.ExportTaskRetryRes{}, exporttask.ExportTask().BatchRetry(ctx, req.Ids, sessionVersion)
}

func (c *cExportTask) Download(ctx context.Context, req *v1.ExportTaskDownloadReq) (*v1.ExportTaskDownloadRes, error) {
	output, err := exporttask.ExportTask().Download(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	defer output.Reader.Close()
	r := ghttp.RequestFromCtx(ctx)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": output.FileName})
	r.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	r.Response.Header().Set("Content-Disposition", disposition)
	r.Response.Header().Set("Content-Length", strconv.FormatInt(output.Size, 10))
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	written, err := io.CopyN(r.Response.RawWriter(), output.Reader, output.Size)
	if err == io.EOF || (err == nil && written != output.Size) {
		err = io.ErrUnexpectedEOF
	}
	return nil, err
}

func mapExportTaskItem(item model.ExportTaskItem) v1.ExportTaskItem {
	return v1.ExportTaskItem{Id: item.Id, ExportType: item.ExportType, Query: item.Query, Status: item.Status,
		Progress: item.Progress, RowCount: item.RowCount, FileName: item.FileName, FileSize: item.FileSize,
		Error: item.Error, ExpiresAt: item.ExpiresAt, StartedAt: item.StartedAt, FinishedAt: item.FinishedAt,
		CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt}
}
