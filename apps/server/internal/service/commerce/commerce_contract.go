package commerce

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
	"vogo/utility/weburl"
)

func normalizeCommerceContractStatus(status string) (string, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case commerceContractStatusDraft,
		commerceContractStatusReviewing,
		commerceContractStatusApproved,
		commerceContractStatusRejected,
		commerceContractStatusSigned,
		commerceContractStatusArchived:
		return status, nil
	default:
		return "", inputerror.New(consts.CodeParamInvalid, "commerce.contract_status_invalid")
	}
}

func canTransitCommerceContractStatus(from, to string) bool {
	if from == to {
		return true
	}
	switch from {
	case commerceContractStatusDraft, commerceContractStatusRejected:
		return to == commerceContractStatusReviewing
	case commerceContractStatusReviewing:
		return to == commerceContractStatusApproved || to == commerceContractStatusRejected
	case commerceContractStatusApproved:
		return to == commerceContractStatusSigned || to == commerceContractStatusArchived
	case commerceContractStatusSigned:
		return to == commerceContractStatusArchived
	default:
		return false
	}
}

func (s *Service) ContractList(ctx context.Context, req *model.CommerceContractListInput) (*model.CommerceContractListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantContract).As("c").WhereNull("c.deleted_at")
	if req.TenantId != "" {
		query = query.Where("c.tenant_id", req.TenantId)
	}
	if req.Status != "" {
		query = query.Where("c.status", req.Status)
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	order := listfilter.Order(ctx, "tenantContract", "c.", "c.created_at DESC, c.id DESC")
	var items []model.CommerceContractItem
	if err = pgmodel.OrderedPage(query, "c.id", order, req.Page, req.PageSize).
		LeftJoin("public.tenant", "t", "t.id = c.tenant_id").
		LeftJoin("public.tenant_order", "o", "o.id = c.order_id").
		Fields(`c.id, c.tenant_id, COALESCE(t.name, '') AS tenant_name, c.order_id,
			COALESCE(o.order_no, '') AS order_no, c.name, c.attachment_id,
			c.attachment_url, c.status, c.remark,
			COALESCE(to_char(c.reviewed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS reviewed_at,
			COALESCE(to_char(c.archived_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS archived_at,
			COALESCE(to_char(c.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommerceContractItem{}
	}
	return &model.CommerceContractListOutput{Items: items, Total: total}, nil
}

func (s *Service) ContractCreate(ctx context.Context, req *model.CommerceContractCreateInput) (*model.CommerceContractSaveOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	id := ""
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = commerceContractStatusDraft
	}
	status, err := normalizeCommerceContractStatus(status)
	if err != nil {
		return nil, err
	}
	if status != commerceContractStatusDraft {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.contract_save_draft_only")
	}
	attachmentId, err := normalizeCommerceAttachmentID(req.AttachmentId, i18n.M("commerce.contract_attachment_id"))
	if err != nil {
		return nil, err
	}
	if err = weburl.Validate(req.AttachmentUrl, "commerce.contract_attachment_url_invalid"); err != nil {
		return nil, err
	}

	id = fmt.Sprintf("%d", snowflake.GenID())

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id       string `json:"id"`
			TenantId string `json:"tenant_id"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Fields("id, tenant_id").
			Where(do.TenantOrder{Id: req.OrderId}).WhereNull("deleted_at").LockUpdate().Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if order.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.order_not_found")
		}

		_, err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).Data(do.TenantContract{
			Id: id, TenantId: order.TenantId, OrderId: order.Id, Name: req.Name,
			AttachmentId: attachmentId, AttachmentUrl: req.AttachmentUrl, Status: status,
			Remark: req.Remark, CreatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_contract", "save", id, nil, req)
	return &model.CommerceContractSaveOutput{Id: id}, nil
}

func (s *Service) ContractUpdate(ctx context.Context, req *model.CommerceContractUpdateInput) (*model.CommerceContractSaveOutput, error) {
	if req.Id == "" {
		return nil, inputerror.Invalid("common.id_required")
	}
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	id := req.Id
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = commerceContractStatusDraft
	}
	status, err := normalizeCommerceContractStatus(status)
	if err != nil {
		return nil, err
	}
	if status != commerceContractStatusDraft {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.contract_save_draft_only")
	}
	attachmentId, err := normalizeCommerceAttachmentID(req.AttachmentId, i18n.M("commerce.contract_attachment_id"))
	if err != nil {
		return nil, err
	}
	if err = weburl.Validate(req.AttachmentUrl, "commerce.contract_attachment_url_invalid"); err != nil {
		return nil, err
	}

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id       string `json:"id"`
			TenantId string `json:"tenant_id"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Fields("id, tenant_id").
			Where(do.TenantOrder{Id: req.OrderId}).WhereNull("deleted_at").LockUpdate().Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if order.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.order_not_found")
		}

		var current struct {
			Id     string `json:"id"`
			Status string `json:"status"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).Fields("id, status").
			Where(do.TenantContract{Id: id, TenantId: order.TenantId, OrderId: order.Id}).
			WhereNull("deleted_at").LockUpdate().Scan(&current); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if current.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_order_mismatch")
		}
		if current.Status != commerceContractStatusDraft && current.Status != commerceContractStatusRejected {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_not_editable")
		}
		updateResult, err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).
			Data(do.TenantContract{
				Name: req.Name, AttachmentId: attachmentId, AttachmentUrl: req.AttachmentUrl,
				Status: status, Remark: req.Remark, UpdatedBy: bizctx.UserID(ctx),
			}).
			Where(do.TenantContract{Id: id, TenantId: order.TenantId, OrderId: order.Id}).
			WhereNull("deleted_at").Update()
		if err != nil {
			return err
		}
		return requireSingleCommerceRow(updateResult, "合同状态已变化，请重新查询")
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_contract", "save", id, nil, req)
	return &model.CommerceContractSaveOutput{Id: id}, nil
}

func (s *Service) ContractStatus(ctx context.Context, req *model.CommerceContractStatusInput) (*model.CommerceContractStatusOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	status, err := normalizeCommerceContractStatus(req.Status)
	if err != nil {
		return nil, err
	}
	if status == commerceContractStatusDraft {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.contract_cannot_revert_draft")
	}

	var result model.CommerceContractStatusOutput
	// 合同状态机依赖 FOR UPDATE 和条件时间字段更新，保留参数化 Raw SQL 以保证并发流转原子性。
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var contract struct {
			Id            string `json:"id"`
			TenantId      string `json:"tenant_id"`
			Status        string `json:"status"`
			AttachmentId  int64  `json:"attachment_id"`
			AttachmentUrl string `json:"attachment_url"`
		}
		if err := tx.Ctx(ctx).Raw(`
				SELECT id, tenant_id, status, attachment_id, attachment_url
			  FROM public.tenant_contract
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, req.Id).Scan(&contract); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if contract.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_not_found")
		}
		if status == commerceContractStatusReviewing && contract.AttachmentId == 0 && strings.TrimSpace(contract.AttachmentUrl) == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_attachment_required")
		}
		if !canTransitCommerceContractStatus(contract.Status, status) {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_transition_invalid")
		}

		now := time.Now().UTC()
		updateResult, err := tx.ExecContext(ctx, `
				UPDATE public.tenant_contract
			   SET status = $1::text,
			       remark = $2,
			       reviewed_by = CASE WHEN $1::text IN ('approved', 'rejected') THEN $3 ELSE reviewed_by END,
			       reviewed_at = CASE WHEN $1::text IN ('approved', 'rejected') THEN $4 ELSE reviewed_at END,
			       archived_at = CASE WHEN $1::text = 'archived' THEN $4 ELSE archived_at END,
			       updated_by = $3,
			       updated_at = $4
				 WHERE id = $5 AND tenant_id = $6 AND deleted_at IS NULL
			`, status, req.Remark, bizctx.UserID(ctx), now, contract.Id, contract.TenantId)
		if err != nil {
			return err
		}
		if err = requireSingleCommerceRow(updateResult, "合同状态已变化，请重新查询"); err != nil {
			return err
		}
		result.Id = contract.Id
		result.Status = status
		return nil
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_contract", "status", req.Id, nil, req)
	return &result, nil
}
