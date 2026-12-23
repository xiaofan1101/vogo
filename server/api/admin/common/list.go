package common

// LargeListQuery 是大表列表（一个租户就能有几百万行）翻页时的定位参数，和列表自己的筛选、页码一起传。
// 都可以不传：不传时从列表开头数到要看的那一页，页码越靠后越慢。
type LargeListQuery struct {
	ExactTotal  bool  `json:"exactTotal" dc:"为 true 时总数数全（最多 30 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
	KnownTotal  int   `json:"knownTotal" v:"min:0#common.page_invalid" dc:"上一次查询数出的真实总数；要看的页离末尾更近时从末尾倒着取"`
	AnchorId    int64 `json:"anchorId,string" v:"min:0#common.page_invalid" dc:"当前页首行（往前翻）或末行（往后翻）的 ID；从这一行接着取"`
	AnchorIndex int   `json:"anchorIndex" v:"min:0#common.page_invalid" dc:"anchorId 那一行在整个列表里的序号，从 0 起"`
}
