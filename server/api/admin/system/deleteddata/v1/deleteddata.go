package v1

type Item struct {
	Id                   string            `json:"id"`
	Values               map[string]string `json:"values"`
	DeletedAt            string            `json:"deletedAt"`
	DeletedBy            string            `json:"deletedBy"`
	RestoreBlockedReason string            `json:"restoreBlockedReason" dc:"missingDeletionBatch 表示记录缺少关联删除批次"`
	PurgeBlockedReason   string            `json:"purgeBlockedReason" dc:"不能永久删除的业务原因码"`
}
