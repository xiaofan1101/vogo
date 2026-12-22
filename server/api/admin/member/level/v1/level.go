package v1

import (
	memberapi "vogo/api/admin/member"
)

type Item struct {
	memberapi.AuditInfo
	Id        int64   `json:"id,string"`
	Name      string  `json:"name"`
	Code      string  `json:"code"`
	PointsMin int64   `json:"pointsMin"`
	Discount  float64 `json:"discount"`
	Status    int     `json:"status"`
	Remark    string  `json:"remark"`
}

type Fields struct {
	Name      string  `json:"name" v:"required|max-length:100#member.level_name_required|member.level_name_too_long"`
	Code      string  `json:"code" v:"required|max-length:64#member.level_code_required|member.level_code_too_long"`
	PointsMin int64   `json:"pointsMin" v:"min:0#member.points_min_negative"`
	Discount  float64 `json:"discount" d:"1"`
	Status    int     `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark    string  `json:"remark" v:"max-length:500#common.remark_too_long"`
}
