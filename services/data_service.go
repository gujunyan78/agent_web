package services

import (
	"agent_web/models"
	"time"

	"gorm.io/gorm"
)

// DataService 数据服务：客户查询、统计、仪表盘数据
type DataService struct {
	DB *gorm.DB
}

// applyDataScope 根据用户角色应用数据隔离过滤
// platform_admin: 不过滤，可查看全平台数据
// agent_admin: 按 domain 过滤，仅查看本代理商数据
// sales: 按 domain + channel 过滤，仅查看本销售名下数据
func (s *DataService) applyDataScope(query *gorm.DB, scope models.DataScope) *gorm.DB {
	switch scope.Role {
	case "platform_admin":
		return query
	case "agent_admin":
		return query.Where("domain = ?", scope.Domain)
	case "sales":
		return query.Where("domain = ? AND channel = ?", scope.Domain, scope.ChannelID)
	default:
		// 未知角色，返回空结果集以确保安全
		return query.Where("1 = 0")
	}
}

// baseCustomerQuery 返回带有软删除过滤、状态过滤和数据隔离的客户基础查询
func (s *DataService) baseCustomerQuery(scope models.DataScope) *gorm.DB {
	query := s.DB.Model(&models.User{}).Where("deleted_at IS NULL AND status = 1")
	return s.applyDataScope(query, scope)
}

// GetCustomers 分页查询客户列表，支持按用户名或显示名称模糊搜索
// 默认每页 20 条，按 id 倒序排列（作为时间排序的代理）
func (s *DataService) GetCustomers(scope models.DataScope, search string, page, pageSize int) ([]models.CustomerVO, int64, error) {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}

	query := s.baseCustomerQuery(scope)

	if search != "" {
		like := "%" + search + "%"
		query = query.Where("username LIKE ? OR display_name LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []models.User
	offset := (page - 1) * pageSize
	if err := query.Order("id DESC").Offset(offset).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, 0, err
	}

	customers := make([]models.CustomerVO, len(users))
	for i, u := range users {
		customers[i] = models.CustomerVO{
			ID:              u.ID,
			Username:        u.Username,
			DisplayName:     u.DisplayName,
			Domain:          u.Domain,
			Channel:         u.Channel,
			Balance:         models.ConvertQuota(u.Quota - u.UsedQuota),
			NewCustomerTime: nil, // populated later by handler or separate query
		}
	}

	return customers, total, nil
}

// GetCustomerDetail 获取客户详情（含余额换算）
// 先验证客户存在且在数据隔离范围内，返回 CustomerDetailVO（不含关联列表，由前端分页单独请求）
func (s *DataService) GetCustomerDetail(scope models.DataScope, customerID uint) (*models.CustomerDetailVO, error) {
	var user models.User
	if err := s.baseCustomerQuery(scope).Where("id = ?", customerID).First(&user).Error; err != nil {
		return nil, err
	}

	detail := &models.CustomerDetailVO{
		Customer: models.CustomerVO{
			ID:          user.ID,
			Username:    user.Username,
			DisplayName: user.DisplayName,
			Domain:      user.Domain,
			Channel:     user.Channel,
			Balance:     models.ConvertQuota(user.Quota - user.UsedQuota),
		},
	}
	return detail, nil
}

// GetCustomerTopUps 获取客户充值记录（分页）
// 先验证客户在数据隔离范围内，然后查询 top_ups 表
// amount 直接使用，不进行额度换算（Requirements 8.3）
func (s *DataService) GetCustomerTopUps(scope models.DataScope, customerID uint, page, pageSize int) ([]models.TopUpVO, int64, error) {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}

	// 验证客户在数据隔离范围内
	var count int64
	if err := s.baseCustomerQuery(scope).Where("id = ?", customerID).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if count == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}

	query := s.DB.Model(&models.TopUp{}).Where("user_id = ?", customerID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var topUps []models.TopUp
	offset := (page - 1) * pageSize
	if err := query.Order("complete_time DESC").Offset(offset).Limit(pageSize).Find(&topUps).Error; err != nil {
		return nil, 0, err
	}

	vos := make([]models.TopUpVO, len(topUps))
	for i, t := range topUps {
		var completeTime *time.Time
		if t.CompleteTime.Valid {
			ct := t.CompleteTime.Time()
			completeTime = &ct
		}
		vos[i] = models.TopUpVO{
			ID:           t.ID,
			UserID:       t.UserID,
			Amount:       t.Amount,
			CompleteTime: completeTime,
		}
	}
	return vos, total, nil
}

// GetCustomerQuotaData 获取客户消费记录（分页，金额换算）
// 先验证客户在数据隔离范围内，然后查询 quota_data 表
// quota 需除以 500,000 转换为真实金额（Requirements 8.2）
func (s *DataService) GetCustomerQuotaData(scope models.DataScope, customerID uint, page, pageSize int) ([]models.QuotaDataVO, int64, error) {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}

	// 验证客户在数据隔离范围内
	var count int64
	if err := s.baseCustomerQuery(scope).Where("id = ?", customerID).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if count == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}

	query := s.DB.Model(&models.QuotaData{}).Where("user_id = ?", customerID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var quotaData []models.QuotaData
	offset := (page - 1) * pageSize
	if err := query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&quotaData).Error; err != nil {
		return nil, 0, err
	}

	vos := make([]models.QuotaDataVO, len(quotaData))
	for i, q := range quotaData {
		vos[i] = models.QuotaDataVO{
			ID:        q.ID,
			UserID:    q.UserID,
			Amount:    models.ConvertQuota(q.Quota),
			CreatedAt: q.CreatedAt.Time(),
		}
	}
	return vos, total, nil
}

// GetCustomerLogs 获取客户使用明细（分页，金额换算）
// 先验证客户在数据隔离范围内，然后查询 logs 表
// quota 需除以 500,000 转换为真实金额（Requirements 8.2）
func (s *DataService) GetCustomerLogs(scope models.DataScope, customerID uint, page, pageSize int) ([]models.LogVO, int64, error) {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}

	// 验证客户在数据隔离范围内
	var count int64
	if err := s.baseCustomerQuery(scope).Where("id = ?", customerID).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if count == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}

	query := s.DB.Model(&models.Log{}).Where("user_id = ?", customerID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []models.Log
	offset := (page - 1) * pageSize
	if err := query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	vos := make([]models.LogVO, len(logs))
	for i, l := range logs {
		vos[i] = models.LogVO{
			ID:               l.ID,
			CreatedAt:        l.CreatedAt.Time(),
			ModelName:        l.ModelName,
			TokenName:        l.TokenName,
			PromptTokens:     l.PromptTokens,
			CompletionTokens: l.CompletionTokens,
			Quota:            models.ConvertQuota(l.Quota),
			UseTime:          l.UseTime,
			RequestID:        l.RequestID,
		}
	}
	return vos, total, nil
}

// scopedCustomerIDs returns a subquery selecting user IDs that match the data scope.
// Used to filter top_ups and quota_data by joining through the users table.
func (s *DataService) scopedCustomerIDs(scope models.DataScope) *gorm.DB {
	sub := s.DB.Model(&models.User{}).Select("id").Where("deleted_at IS NULL AND status = 1")
	switch scope.Role {
	case "platform_admin":
		// If platform_admin has a domain filter (agent-specific dashboard, Req 10.4),
		// apply domain filtering.
		if scope.Domain != "" {
			sub = sub.Where("domain = ?", scope.Domain)
		}
	case "agent_admin":
		sub = sub.Where("domain = ?", scope.Domain)
	case "sales":
		sub = sub.Where("domain = ? AND channel = ?", scope.Domain, scope.ChannelID)
	default:
		sub = sub.Where("1 = 0")
	}
	return sub
}

// GetDashboardStats 获取仪表盘指标卡片数据
// AgentCount: 代理商总数（仅 platform_admin）
// SalesCount: 销售总数（platform_admin 全部；agent_admin 同 agent_id；sales 为 0）
// CustomerCount: 客户总数（按 scope 过滤，时间范围内首次充值的客户）
// TotalTopUp: 充值总额（按 scope 过滤，complete_time 在时间范围内）
// TotalConsume: 消费总额（按 scope 过滤，created_at 在时间范围内，quota / 500000）
func (s *DataService) GetDashboardStats(scope models.DataScope, startTime, endTime *time.Time) (*models.DashboardStatsVO, error) {
	stats := &models.DashboardStatsVO{}

	// 1. AgentCount: only for platform_admin
	if scope.Role == "platform_admin" {
		if err := s.DB.Model(&models.Agent{}).Count(&stats.AgentCount).Error; err != nil {
			return nil, err
		}
	}

	// 2. SalesCount
	switch scope.Role {
	case "platform_admin":
		q := s.DB.Model(&models.AgentUser{}).Where("role = ?", "sales")
		if scope.AgentID != 0 {
			q = q.Where("agent_id = ?", scope.AgentID)
		} else if scope.Domain != "" {
			// Find agent by domain, then filter sales
			var agent models.Agent
			if err := s.DB.Where("domain = ?", scope.Domain).First(&agent).Error; err == nil {
				q = q.Where("agent_id = ?", agent.ID)
			}
		}
		if err := q.Count(&stats.SalesCount).Error; err != nil {
			return nil, err
		}
	case "agent_admin":
		if err := s.DB.Model(&models.AgentUser{}).
			Where("role = ? AND agent_id = ?", "sales", scope.AgentID).
			Count(&stats.SalesCount).Error; err != nil {
			return nil, err
		}
	default:
		// sales role: 0
		stats.SalesCount = 0
	}

	// 3. CustomerCount: customers whose first top-up time falls within [startTime, endTime]
	customerIDsSub := s.scopedCustomerIDs(scope)

	if startTime != nil || endTime != nil {
		// Convert time.Time to Unix timestamp (int64) for comparison with database
		// Use start of day for start time and end of day for end time
		var startTS, endTS int64
		if startTime != nil {
			startOfDay := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, startTime.Location())
			startTS = startOfDay.Unix()
		}
		if endTime != nil {
			endOfDay := time.Date(endTime.Year(), endTime.Month(), endTime.Day(), 23, 59, 59, 0, endTime.Location())
			endTS = endOfDay.Unix()
		}

		// Count customers whose first top-up (min complete_time) is within the time range
		firstTopUpQuery := s.DB.Model(&models.TopUp{}).
			Select("user_id, MIN(complete_time) as first_time").
			Where("user_id IN (?)", customerIDsSub).
			Group("user_id")

		wrappedQuery := s.DB.Table("(?) as ft", firstTopUpQuery)
		if startTime != nil {
			wrappedQuery = wrappedQuery.Where("ft.first_time >= ?", startTS)
		}
		if endTime != nil {
			wrappedQuery = wrappedQuery.Where("ft.first_time <= ?", endTS)
		}
		if err := wrappedQuery.Count(&stats.CustomerCount).Error; err != nil {
			return nil, err
		}
	} else {
		// No time filter: count all customers in scope
		// For platform_admin with domain filter, use scopedCustomerIDs to respect the filter
		if scope.Role == "platform_admin" && scope.Domain != "" {
			if err := s.DB.Table("(?) as u", customerIDsSub).Count(&stats.CustomerCount).Error; err != nil {
				return nil, err
			}
		} else {
			if err := s.baseCustomerQuery(scope).Count(&stats.CustomerCount).Error; err != nil {
				return nil, err
			}
		}
	}

	// 4. TotalTopUp: SUM(top_ups.amount) filtered by complete_time in [startTime, endTime]
	topUpQuery := s.DB.Model(&models.TopUp{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("user_id IN (?)", customerIDsSub)
	if startTime != nil {
		startOfDay := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, startTime.Location())
		topUpQuery = topUpQuery.Where("complete_time >= ?", startOfDay.Unix())
	}
	if endTime != nil {
		endOfDay := time.Date(endTime.Year(), endTime.Month(), endTime.Day(), 23, 59, 59, 0, endTime.Location())
		topUpQuery = topUpQuery.Where("complete_time <= ?", endOfDay.Unix())
	}
	if err := topUpQuery.Scan(&stats.TotalTopUp).Error; err != nil {
		return nil, err
	}

	// 5. TotalConsume: SUM(quota_data.quota) / 500000 filtered by created_at in [startTime, endTime]
	var totalQuota int64
	consumeQuery := s.DB.Model(&models.QuotaData{}).
		Select("COALESCE(SUM(quota), 0)").
		Where("user_id IN (?)", customerIDsSub)
	if startTime != nil {
		startOfDay := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, startTime.Location())
		consumeQuery = consumeQuery.Where("created_at >= ?", startOfDay.Unix())
	}
	if endTime != nil {
		endOfDay := time.Date(endTime.Year(), endTime.Month(), endTime.Day(), 23, 59, 59, 0, endTime.Location())
		consumeQuery = consumeQuery.Where("created_at <= ?", endOfDay.Unix())
	}
	if err := consumeQuery.Scan(&totalQuota).Error; err != nil {
		return nil, err
	}
	stats.TotalConsume = models.ConvertQuota(totalQuota)

	return stats, nil
}

// GetTrendData 获取趋势数据（按日聚合）
// 返回时间范围内每天的充值总额、消费总额（换算后）、新增客户数
func (s *DataService) GetTrendData(scope models.DataScope, startTime, endTime *time.Time) (*models.TrendDataVO, error) {
	if startTime == nil || endTime == nil {
		return &models.TrendDataVO{
			Dates:        []string{},
			TopUps:       []float64{},
			Consumes:     []float64{},
			NewCustomers: []int64{},
		}, nil
	}

	// Build date range
	start := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, startTime.Location())
	// End should be end of day (23:59:59) to include all data on the last day
	end := time.Date(endTime.Year(), endTime.Month(), endTime.Day(), 23, 59, 59, 0, endTime.Location())

	// Convert to Unix timestamps for database comparison
	startTS := start.Unix()
	endTS := end.Unix()

	var dates []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format("2006-01-02"))
	}

	// Build lookup maps initialized with zeros
	topUpMap := make(map[string]float64)
	consumeMap := make(map[string]float64)
	newCustMap := make(map[string]int64)
	for _, d := range dates {
		topUpMap[d] = 0
		consumeMap[d] = 0
		newCustMap[d] = 0
	}

	// Query daily top-up aggregation using JOIN for better performance
	type dailyAmount struct {
		Day    string  `gorm:"column:day"`
		Amount float64 `gorm:"column:amount"`
	}
	var topUpRows []dailyAmount
	topUpSQL := s.DB.Table("top_ups t").
		Select("DATE(FROM_UNIXTIME(t.complete_time)) as day, SUM(t.amount) as amount").
		Joins("JOIN users u ON t.user_id = u.id").
		Where("u.deleted_at IS NULL AND u.status = 1")

	// Apply data scope filters
	switch scope.Role {
	case "agent_admin":
		topUpSQL = topUpSQL.Where("u.domain = ?", scope.Domain)
	case "sales":
		topUpSQL = topUpSQL.Where("u.domain = ? AND u.channel = ?", scope.Domain, scope.ChannelID)
	}

	// For platform_admin with domain filter
	if scope.Role == "platform_admin" && scope.Domain != "" {
		topUpSQL = topUpSQL.Where("u.domain = ?", scope.Domain)
	}

	topUpSQL = topUpSQL.Where("t.complete_time >= ? AND t.complete_time <= ?", startTS, endTS).
		Group("day")

	if err := topUpSQL.Find(&topUpRows).Error; err != nil {
		return nil, err
	}
	for _, r := range topUpRows {
		topUpMap[r.Day] = r.Amount
	}

	// Query daily consumption aggregation using JOIN
	type dailyQuota struct {
		Day   string `gorm:"column:day"`
		Quota int64  `gorm:"column:quota"`
	}
	var consumeRows []dailyQuota
	consumeSQL := s.DB.Table("quota_data q").
		Select("DATE(FROM_UNIXTIME(q.created_at)) as day, SUM(q.quota) as quota").
		Joins("JOIN users u ON q.user_id = u.id").
		Where("u.deleted_at IS NULL AND u.status = 1")

	// Apply data scope filters
	switch scope.Role {
	case "agent_admin":
		consumeSQL = consumeSQL.Where("u.domain = ?", scope.Domain)
	case "sales":
		consumeSQL = consumeSQL.Where("u.domain = ? AND u.channel = ?", scope.Domain, scope.ChannelID)
	}

	if scope.Role == "platform_admin" && scope.Domain != "" {
		consumeSQL = consumeSQL.Where("u.domain = ?", scope.Domain)
	}

	consumeSQL = consumeSQL.Where("q.created_at >= ? AND q.created_at <= ?", startTS, endTS).
		Group("day")

	if err := consumeSQL.Find(&consumeRows).Error; err != nil {
		return nil, err
	}
	for _, r := range consumeRows {
		consumeMap[r.Day] = models.ConvertQuota(r.Quota)
	}

	// Query daily new customers using JOIN
	type dailyCount struct {
		Day   string `gorm:"column:day"`
		Count int64  `gorm:"column:count"`
	}
	var newCustRows []dailyCount

	// First, get first top-up date for each user
	firstTopUpSQL := s.DB.Table("top_ups t").
		Select("t.user_id, DATE(FROM_UNIXTIME(MIN(t.complete_time))) as first_day").
		Joins("JOIN users u ON t.user_id = u.id").
		Where("u.deleted_at IS NULL AND u.status = 1")

	switch scope.Role {
	case "agent_admin":
		firstTopUpSQL = firstTopUpSQL.Where("u.domain = ?", scope.Domain)
	case "sales":
		firstTopUpSQL = firstTopUpSQL.Where("u.domain = ? AND u.channel = ?", scope.Domain, scope.ChannelID)
	}

	if scope.Role == "platform_admin" && scope.Domain != "" {
		firstTopUpSQL = firstTopUpSQL.Where("u.domain = ?", scope.Domain)
	}

	firstTopUpSQL = firstTopUpSQL.Where("t.complete_time >= ? AND t.complete_time <= ?", startTS, endTS).
		Group("t.user_id")

	newCustSQL := s.DB.Table("(?) as ft", firstTopUpSQL).
		Select("ft.first_day as day, COUNT(*) as count").
		Group("ft.first_day")

	if err := newCustSQL.Find(&newCustRows).Error; err != nil {
		return nil, err
	}
	for _, r := range newCustRows {
		newCustMap[r.Day] = r.Count
	}

	// Assemble result arrays
	topUps := make([]float64, len(dates))
	consumes := make([]float64, len(dates))
	newCustomers := make([]int64, len(dates))
	for i, d := range dates {
		topUps[i] = topUpMap[d]
		consumes[i] = consumeMap[d]
		newCustomers[i] = newCustMap[d]
	}

	return &models.TrendDataVO{
		Dates:        dates,
		TopUps:       topUps,
		Consumes:     consumes,
		NewCustomers: newCustomers,
	}, nil
}

// GetNewCustomerTime 获取客户首次充值时间
func (s *DataService) GetNewCustomerTime(userID uint) (*time.Time, error) {
	var topUp models.TopUp
	err := s.DB.Where("user_id = ?", userID).
		Order("complete_time ASC").
		First(&topUp).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	if !topUp.CompleteTime.Valid {
		return nil, nil
	}
	ct := topUp.CompleteTime.Time()
	return &ct, nil
}

// GetSalesPerformance 获取销售业绩汇总
func (s *DataService) GetSalesPerformance(scope models.DataScope, startTime, endTime *time.Time) ([]models.SalesPerformanceVO, error) {
	// Get all sales users for this agent
	var salesUsers []models.AgentUser
	salesQuery := s.DB.Where("role = ?", "sales")
	if scope.AgentID != 0 {
		salesQuery = salesQuery.Where("agent_id = ?", scope.AgentID)
	}
	if err := salesQuery.Find(&salesUsers).Error; err != nil {
		return nil, err
	}

	var results []models.SalesPerformanceVO
	for _, su := range salesUsers {
		channelID := ""
		if su.ChannelID != nil {
			channelID = *su.ChannelID
		}

		salesScope := models.DataScope{
			Role:      "sales",
			AgentID:   scope.AgentID,
			Domain:    scope.Domain,
			ChannelID: channelID,
		}

		// Customer count
		var customerCount int64
		if err := s.baseCustomerQuery(salesScope).Count(&customerCount).Error; err != nil {
			return nil, err
		}

		// Total top-up
		customerIDsSub := s.scopedCustomerIDs(salesScope)
		var totalTopUp float64
		topUpQ := s.DB.Model(&models.TopUp{}).
			Select("COALESCE(SUM(amount), 0)").
			Where("user_id IN (?)", customerIDsSub)
		if startTime != nil {
			topUpQ = topUpQ.Where("complete_time >= ?", *startTime)
		}
		if endTime != nil {
			topUpQ = topUpQ.Where("complete_time <= ?", *endTime)
		}
		if err := topUpQ.Scan(&totalTopUp).Error; err != nil {
			return nil, err
		}

		// Total consume
		var totalQuota int64
		consumeQ := s.DB.Model(&models.QuotaData{}).
			Select("COALESCE(SUM(quota), 0)").
			Where("user_id IN (?)", customerIDsSub)
		if startTime != nil {
			consumeQ = consumeQ.Where("created_at >= ?", *startTime)
		}
		if endTime != nil {
			consumeQ = consumeQ.Where("created_at <= ?", *endTime)
		}
		if err := consumeQ.Scan(&totalQuota).Error; err != nil {
			return nil, err
		}

		results = append(results, models.SalesPerformanceVO{
			SalesID:       su.ID,
			SalesName:     su.Username,
			ChannelID:     channelID,
			CustomerCount: customerCount,
			TotalTopUp:    totalTopUp,
			TotalConsume:  models.ConvertQuota(totalQuota),
		})
	}

	if results == nil {
		results = []models.SalesPerformanceVO{}
	}

	return results, nil
}
