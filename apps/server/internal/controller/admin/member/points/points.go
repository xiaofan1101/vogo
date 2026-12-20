package points

import (
	pointsv1 "vogo/api/admin/member/points/v1"
	"vogo/internal/model"
)

func mapMemberPointsAdjustInput(req *pointsv1.AdjustReq) *model.MemberPointsAdjustInput {
	return &model.MemberPointsAdjustInput{RequestID: req.RequestID, MemberId: req.MemberId, Points: req.Points, Reason: req.Reason}
}
