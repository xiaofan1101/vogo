package v1

type NotificationMessageTemplate struct {
	Id        int64    `json:"id,string"`
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	Channels  []string `json:"channels"`
	Variables []string `json:"variables"`
	Status    int      `json:"status"`
	Remark    string   `json:"remark"`
	UpdatedAt string   `json:"updatedAt"`
}

type Fields struct {
	Code     string   `json:"code" v:"required|max-length:80#notification.template_code_required|notification.template_code_too_long"`
	Name     string   `json:"name" v:"required|max-length:100#notification.template_name_required|notification.template_name_too_long"`
	Title    string   `json:"title" v:"required|max-length:128#notification.title_required|notification.title_too_long"`
	Content  string   `json:"content" v:"required|max-length:20000#notification.content_required|notification.content_max"`
	Channels []string `json:"channels" v:"max-length:8|foreach|max-length:16#notification.template_channels_too_many||notification.template_channel_code_too_long"`
	Status   int      `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Remark   string   `json:"remark" v:"max-length:500#common.remark_too_long"`
}
