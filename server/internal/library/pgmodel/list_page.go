package pgmodel

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ListPosition 是页面翻页时告诉后端的定位线索：上一次查询数出的真实总数，和当前页首行或末行的编号、序号（从 0 起）。
// 只用来少跳过一些行，不影响权限和筛选；为零表示没有线索。
type ListPosition struct {
	KnownTotal  int
	AnchorId    int64
	AnchorIndex int
}

type listPositionKey struct{}

// WithListPosition 标记这次列表请求带的定位线索，列表接口在控制器里按请求参数调用，由 LargePage、LargePageKeys 使用。
func WithListPosition(ctx context.Context, position ListPosition) context.Context {
	return context.WithValue(ctx, listPositionKey{}, position)
}

func listPosition(ctx context.Context) ListPosition {
	position, _ := ctx.Value(listPositionKey{}).(ListPosition)
	return position
}

// OrderedPage 在一条 SQL 内先对主键和排序键分页，只取本页的详情列，避免把大段文本、JSON 等一起排序写入临时文件。
// 传入已限定租户和数据范围、每个主键只有一行的查询。字段投影放在返回值上，内外层按相同的唯一顺序取数。
// 一个租户就能有几百万行的表用 LargePage。
func OrderedPage(query *gdb.Model, key, order string, page, size int) *gdb.Model {
	return detailsOf(query, key, query.Clone().Fields(key).Order(gdb.Raw(order)).Limit(pageStart(page, size), size), order)
}

// ListPage 是要取的一页，和这次查询先数出的总数（ListTotal 的结果）。
type ListPage struct {
	Page, Size  int
	Total       int
	TotalCapped bool
}

// LargePage 和 OrderedPage 一样取一页，用在一个租户就能有几百万行的表上：翻到第几页都要能用，见 LargePageKeys。
// 排序列和主键要有索引，跳过的行才只读索引。
func LargePage(query *gdb.Model, key, order string, page ListPage) (*gdb.Model, error) {
	keys, err := LargePageKeys(query, key, order, page)
	if err != nil {
		return nil, err
	}
	return detailsOf(query, key, keys, order), nil
}

func detailsOf(query *gdb.Model, key string, keys *gdb.Model, order string) *gdb.Model {
	return query.Clone().WhereIn(key, keys).Order(gdb.Raw(order))
}

// LargePageKeys 返回只取这一页主键的查询。取出的主键不保证按 order 排列，调用方取详情时要再按 order 排序。
//
// 总数已经数准、不超过 ListTotalCap 条时，先按筛选条件取出全部命中的行再排序（见 matchedKeys）。更多时翻到第几页都要能用，
// 而跳过的行越多越慢，所以从三处里选离这一页最近的开始数（见 nearestSlice）。从末尾和当前页取时，页码对应的是用户翻页时
// 看到的那份列表：期间新增的行不会让同一条记录在前后两页里重复出现。
func LargePageKeys(query *gdb.Model, key, order string, page ListPage) (*gdb.Model, error) {
	start, size := pageStart(page.Page, page.Size), page.Size
	terms, ok := parseOrder(order)
	if !ok {
		return query.Clone().Fields(key).Order(gdb.Raw(order)).Limit(start, size), nil
	}
	if !page.TotalCapped && page.Total <= ListTotalCap {
		return matchedKeys(query, key, terms).Limit(start, size), nil
	}
	position := listPosition(query.GetCtx())
	if !terms.comparable() {
		position.AnchorId = 0
	}
	slice := nearestSlice(start, size, position)
	if slice.from == fromAnchor {
		// 当前页的那一行可能已被删除，或不再符合条件、权限：找不到就不从它数。
		found, err := query.Clone().Where(key, position.AnchorId).Count()
		if err != nil {
			return nil, err
		}
		if found != 1 {
			position.AnchorId = 0
			slice = nearestSlice(start, size, position)
		}
	}
	keys := query.Clone().Fields(key)
	if slice.from == fromAnchor {
		anchor := query.Clone().Fields(gdb.Raw(terms.columns())).Where(key, position.AnchorId)
		keys = keys.Where("("+terms.columns()+") "+terms.operator(!slice.backward)+" ?", anchor)
	}
	if slice.backward {
		order = terms.reversed().String()
	}
	return keys.Order(gdb.Raw(order)).Limit(slice.skip, slice.count), nil
}

// matchedKeys 先取出全部命中的行、再排序。子查询带 OFFSET 0，数据库不会把它并进外层，只能按筛选条件取数；不用 LIMIT，
// 否则数据库以为数到上限就能停，会改成从最旧的行顺序扫起，实际要把整张表扫完。
// 直接带排序取一页时，数据库估计筛选条件能命中很多行，会顺着排序的索引边扫边筛，想凑够一页就停；实际只命中几条甚至一条没有时，
// 要把这个租户的行全部扫完（1000 万条的租户超过 60 秒）。命中的行数刚数过，全部取出的代价和数总数差不多。
func matchedKeys(query *gdb.Model, key string, terms orderTerms) *gdb.Model {
	fields, order := []string{key + " AS page_key"}, orderTerms{}
	for i, term := range terms {
		alias := "page_order_" + strconv.Itoa(i)
		fields = append(fields, term.column+" AS "+alias)
		order = append(order, orderTerm{column: alias, desc: term.desc, nulls: term.nulls})
	}
	matched := query.Clone().Fields(gdb.Raw(strings.Join(fields, ", ")))
	// 外层要 Unscoped，理由同 countUpTo：不让 GoFrame 在外层补子查询里那些表的条件。
	return g.DB().Ctx(query.GetCtx()).Model("(? OFFSET 0) AS matched", matched).Unscoped().Fields("page_key").Order(gdb.Raw(order.String()))
}

type sliceOrigin int

const (
	fromStart sliceOrigin = iota
	fromEnd
	fromAnchor
)

// pageSlice 是取一页的办法：从 from 处开始，跳过 skip 行取 count 行；backward 表示按相反的顺序往前取。
type pageSlice struct {
	from        sliceOrigin
	backward    bool
	skip, count int
}

// nearestSlice 选跳过行数最少的办法：列表开头；列表末尾（知道真实总数时）；当前页的首行或末行（知道它的编号和序号，
// 且不在要取的这一页里面时）。一样近时取前面的。start 是这一页第一行的序号。
func nearestSlice(start, size int, position ListPosition) pageSlice {
	nearest := pageSlice{from: fromStart, skip: start, count: size}
	if start < position.KnownTotal {
		count := min(size, position.KnownTotal-start)
		if skip := position.KnownTotal - start - count; skip < nearest.skip {
			nearest = pageSlice{from: fromEnd, backward: true, skip: skip, count: count}
		}
	}
	if position.AnchorId <= 0 || position.AnchorIndex < 0 {
		return nearest
	}
	backward := position.AnchorIndex >= start
	skip := start - position.AnchorIndex - 1
	if backward {
		skip = position.AnchorIndex - start - size
	}
	if skip >= 0 && skip < nearest.skip {
		return pageSlice{from: fromAnchor, backward: backward, skip: skip, count: size}
	}
	return nearest
}

// pageStart 是这一页第一行的序号（从 0 起）；页码大到乘法溢出时返回最大值，查出来是空页。
func pageStart(page, size int) int {
	if page <= 1 || size <= 0 {
		return 0
	}
	if page-1 > (math.MaxInt-size)/size {
		return math.MaxInt - size
	}
	return (page - 1) * size
}

// orderTerm 是排序里的一列；nulls 是显式写出的 FIRST、LAST，没写时为空。
type orderTerm struct {
	column string
	desc   bool
	nulls  string
}

type orderTerms []orderTerm

var orderTermRe = regexp.MustCompile(`(?is)^(.+?)(?:\s+(ASC|DESC))?(?:\s+NULLS\s+(FIRST|LAST))?$`)

// parseOrder 拆开代码里写的排序。函数参数里的逗号不拆；认不出时返回 false，调用方只从列表开头数。
func parseOrder(order string) (orderTerms, bool) {
	var terms orderTerms
	depth, begin := 0, 0
	for i := 0; i <= len(order); i++ {
		if i < len(order) {
			switch order[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if order[i] != ',' || depth != 0 {
				continue
			}
		}
		match := orderTermRe.FindStringSubmatch(strings.TrimSpace(order[begin:i]))
		if match == nil {
			return nil, false
		}
		terms = append(terms, orderTerm{column: match[1], desc: strings.EqualFold(match[2], "DESC"), nulls: strings.ToUpper(match[3])})
		begin = i + 1
	}
	return terms, depth == 0
}

func (t orderTerms) String() string {
	parts := make([]string, 0, len(t))
	for _, term := range t {
		part := term.column + " ASC"
		if term.desc {
			part = term.column + " DESC"
		}
		if term.nulls != "" {
			part += " NULLS " + term.nulls
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

// reversed 是正好相反的顺序。没写 NULLS 时空值的位置随方向自动反过来，写了的要一起反。
func (t orderTerms) reversed() orderTerms {
	opposite := map[string]string{"FIRST": "LAST", "LAST": "FIRST"}
	terms := make(orderTerms, 0, len(t))
	for _, term := range t {
		terms = append(terms, orderTerm{column: term.column, desc: !term.desc, nulls: opposite[term.nulls]})
	}
	return terms
}

// comparable 判断能不能用一次行比较表达「排在某一行之后」：各列方向相同，且没有单独指定空值的位置。
func (t orderTerms) comparable() bool {
	for _, term := range t {
		if term.desc != t[0].desc || term.nulls != "" {
			return false
		}
	}
	return len(t) > 0
}

func (t orderTerms) columns() string {
	columns := make([]string, 0, len(t))
	for _, term := range t {
		columns = append(columns, term.column)
	}
	return strings.Join(columns, ", ")
}

// operator 是取某一行之后（after）或之前的行用的比较符。
func (t orderTerms) operator(after bool) string {
	if t[0].desc == after {
		return "<"
	}
	return ">"
}
