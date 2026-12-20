package v1

type SearchItem struct {
	AppId        string `json:"appId"`
	AppName      string `json:"appName"`
	Environment  string `json:"environment"`
	Cluster      string `json:"cluster"`
	NamespaceId  int64  `json:"namespaceId,string"`
	Namespace    string `json:"namespace"`
	Key          string `json:"key"`
	Value        string `json:"value"`
	ValueType    string `json:"valueType"`
	IsSecret     bool   `json:"isSecret"`
	LastModified string `json:"lastModified"`
}
