package v1

type Item struct {
	Id           int64  `json:"id,string"`
	MemberId     int64  `json:"memberId,string"`
	Username     string `json:"username"`
	CheckinDate  string `json:"checkinDate"`
	RewardPoints int64  `json:"rewardPoints"`
	CreatedAt    string `json:"createdAt"`
}
