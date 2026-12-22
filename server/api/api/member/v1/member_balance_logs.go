package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type BalanceLogsReq struct {
	g.Meta `path:"/member/balance/logs" method:"get" tags:"会员中心" summary:"获取资金流水" auth:"memberSession"`
	PageParams
}

type BalanceLogsRes struct {
	Balance int64            `json:"balance"`
	Items   []BalanceLogItem `json:"items"`
	Total   int              `json:"total"`
}
