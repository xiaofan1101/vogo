package v1

type Item struct {
	Id                int64             `json:"id,string"`
	RequestId         string            `json:"requestId"`
	TemplateId        int64             `json:"templateId,string"`
	TemplateCode      string            `json:"templateCode"`
	PhoneMasked       string            `json:"phoneMasked"`
	TemplateSnapshot  string            `json:"templateSnapshot"`
	Variables         map[string]string `json:"variables"`
	Provider          string            `json:"provider"`
	ProviderMessageId string            `json:"providerMessageId"`
	Status            string            `json:"status"`
	Error             string            `json:"error"`
	SentAt            string            `json:"sentAt"`
	CreatedAt         string            `json:"createdAt"`
}
