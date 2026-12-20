package v1

type NotificationTemplateItem struct {
	Id        int64    `json:"id,string"`
	Name      string   `json:"name"`
	Content   string   `json:"content"`
	Variables []string `json:"variables"`
}
