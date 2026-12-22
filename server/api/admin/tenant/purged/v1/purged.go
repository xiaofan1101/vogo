package v1

// Item 一个数据已清除的租户：租户号、名称和删除时间（删除前归档完成的时间）。
type Item struct {
	Id         string `json:"id"`
	Name       string `json:"name"`
	ArchivedAt string `json:"archivedAt"`
}
