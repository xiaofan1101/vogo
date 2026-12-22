package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

func (c *ControllerV1) CSVImport(ctx context.Context, req *v1.CSVImportReq) (*v1.CSVImportRes, error) {
	if req.File == nil || req.File.FileHeader == nil {
		return nil, inputerror.New(consts.CodeParamMissing, "member.csv_file_required")
	}
	file, err := c.attachmentSvc.OpenScannedImport(ctx, req.File.FileHeader)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, err := c.memberSvc.ImportCSV(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.CSVImportRes{Imported: result.Imported, Failed: result.Failed, Errors: result.Errors}, nil
}
