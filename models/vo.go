package models

import "time"

// QuotaDivisor 额度换算除数：外部系统额度值除以此常量得到真实货币金额
const QuotaDivisor = 500000

// ConvertQuota 将额度转换为真实金额
func ConvertQuota(quota int64) float64 {
	return float64(quota) / float64(QuotaDivisor)
}

// DataScope 数据隔离查询参数
type DataScope struct {
	Role      string // platform_admin / agent_admin / sales
	AgentID   uint   // 代理商 ID（agent_admin/sales 使用）
	Domain    string // 代理商域名
	ChannelID string // 渠道 ID（sales 使用）
}

// CustomerVO 客户列表视图对象
type CustomerVO struct {
	ID              uint       `json:"id"`
	Username        string     `json:"username"`
	DisplayName     string     `json:"display_name"`
	Domain          string     `json:"domain"`
	Channel         string     `json:"channel"`
	Balance         float64    `json:"balance"`           // (quota - used_quota) / 500000
	NewCustomerTime *time.Time `json:"new_customer_time"` // 首次充值时间
}

// DashboardStatsVO 仪表盘指标卡片视图对象
type DashboardStatsVO struct {
	AgentCount    int64   `json:"agent_count"` // 仅 platform_admin
	SalesCount    int64   `json:"sales_count"`
	CustomerCount int64   `json:"customer_count"`
	TotalTopUp    float64 `json:"total_top_up"`  // 充值总额（原始值，不换算）
	TotalConsume  float64 `json:"total_consume"` // 消费总额（换算后）
}

// TrendDataVO 趋势图数据视图对象
type TrendDataVO struct {
	Dates        []string  `json:"dates"`
	TopUps       []float64 `json:"top_ups"`
	Consumes     []float64 `json:"consumes"`
	NewCustomers []int64   `json:"new_customers"`
}

// SalesPerformanceVO 销售业绩汇总视图对象
type SalesPerformanceVO struct {
	SalesID       uint    `json:"sales_id"`
	SalesName     string  `json:"sales_name"`
	ChannelID     string  `json:"channel_id"`
	CustomerCount int64   `json:"customer_count"`
	TotalTopUp    float64 `json:"total_top_up"`
	TotalConsume  float64 `json:"total_consume"`
}

// TopUpVO 充值记录视图对象
// amount 直接使用原始值，不进行额度换算（Requirements 8.3）
type TopUpVO struct {
	ID           uint       `json:"id"`
	UserID       int64      `json:"user_id"`
	Amount       float64    `json:"amount"` // 充值金额，直接使用不换算
	CompleteTime *time.Time `json:"complete_time"`
}

// QuotaDataVO 消费记录视图对象
// amount 已经过 ConvertQuota 换算（Requirements 8.2）
type QuotaDataVO struct {
	ID        uint      `json:"id"`
	UserID    int64     `json:"user_id"`
	Amount    float64   `json:"amount"` // 消费金额，已除以 500000
	CreatedAt time.Time `json:"created_at"`
}

// LogVO 使用明细视图对象
// quota 已经过 ConvertQuota 换算（Requirements 8.2）
type LogVO struct {
	ID               uint      `json:"id"`
	CreatedAt        time.Time `json:"created_at"`
	ModelName        string    `json:"model_name"`
	TokenName        string    `json:"token_name"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	Quota            float64   `json:"quota"` // 额度消耗，已除以 500000
	UseTime          int       `json:"use_time"`
	RequestID        string    `json:"request_id"`
}

// CustomerDetailVO 客户详情视图对象
type CustomerDetailVO struct {
	Customer  CustomerVO    `json:"customer"`
	TopUps    []TopUpVO     `json:"top_ups"`
	QuotaData []QuotaDataVO `json:"quota_data"`
	Logs      []LogVO       `json:"logs"`
}
