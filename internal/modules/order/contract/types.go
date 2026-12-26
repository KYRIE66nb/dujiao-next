package contract

import "time"

// ListFilter 查询订单列表的过滤条件。
type ListFilter struct {
	Page           int
	PageSize       int
	UserID         uint
	UserKeyword    string
	Status         string
	OrderNo        string
	GuestEmail     string
	ProductKeyword string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
	SortBy         string
	SortOrder      string
}

// TenantScope 表示前台订单查询的分销租户范围。
//
// ResellerID == nil 表示主站。独立账号模式下，主站原账号也可查本人历史分站订单。
// 游客查询始终限定当前站点。
// 后台列表不要使用该结构，后台 nil 语义是“不按分销商过滤”。
type TenantScope struct {
	ResellerID          *uint
	IndependentAccounts bool
}

// RefundRecordListFilter 查询订单退款记录的过滤条件。
type RefundRecordListFilter struct {
	Page           int
	PageSize       int
	UserID         uint
	UserKeyword    string
	OrderNo        string
	GuestEmail     string
	ProductKeyword string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
}
