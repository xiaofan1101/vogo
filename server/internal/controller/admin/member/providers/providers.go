package providers

import (
	providersv1 "vogo/api/admin/member/providers/v1"
	"vogo/internal/model"
)

func mapOAuthHealth(out *model.MemberAuthHealth, err error) (*providersv1.HealthRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &providersv1.HealthRes{}
	if out.FailedRevocations != nil {
		res.FailedRevocations = make([]providersv1.RevokeItem, 0, len(out.FailedRevocations))
		for _, item := range out.FailedRevocations {
			res.FailedRevocations = append(res.FailedRevocations, providersv1.RevokeItem{
				ID:        item.ID,
				Attempts:  item.Attempts,
				ErrorCode: item.ErrorCode,
				Error:     item.Error,
			})
		}
	}
	return res, nil
}
