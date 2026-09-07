package model

type RoleScopePreviewInput struct {
	UserId    int64
	DataScope int
	DeptIds   []int64
}
type RoleScopePreview struct {
	UserId          string   `json:"userId"`
	Account         string   `json:"account"`
	DeptId          string   `json:"deptId"`
	CurrentScope    int      `json:"currentScope"`
	CurrentDeptIds  []string `json:"currentDeptIds"`
	ProposedScope   int      `json:"proposedScope"`
	ProposedDeptIds []string `json:"proposedDeptIds"`
	SelfIncluded    bool     `json:"selfIncluded"`
}
