package v1

type Item struct {
	Id         int64  `json:"id,string"`
	MemberId   int64  `json:"memberId,string"`
	Username   string `json:"username"`
	ChangeType string `json:"changeType"`
	Points     int64  `json:"points"`
	Balance    int64  `json:"balance"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"createdAt"`
}
