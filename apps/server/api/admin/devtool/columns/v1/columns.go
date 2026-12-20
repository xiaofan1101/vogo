package v1

type Item struct {
	HasDefault bool   `json:"hasDefault"`
	RefTable   string `json:"refTable"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	SqlType    string `json:"sqlType"`
	Length     int64  `json:"length"`
	GoType     string `json:"goType"`
	TsType     string `json:"tsType"`
	Comment    string `json:"comment"`
	IsNullable bool   `json:"isNullable"`
	IsPrimary  bool   `json:"isPrimary"`
	Index      string `json:"index"`
}
