package v1

type Item struct {
	Id            int64  `json:"id,string"`
	MemberId      int64  `json:"memberId,string"`
	Username      string `json:"username"`
	ChangeType    string `json:"changeType"`
	Amount        int64  `json:"amount"`
	BeforeBalance int64  `json:"beforeBalance"`
	AfterBalance  int64  `json:"afterBalance"`
	BizNo         string `json:"bizNo"`
	Reason        string `json:"reason"`
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedAt     string `json:"createdAt"`
}
