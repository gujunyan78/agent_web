package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"agent_web/models"
	"agent_web/services"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AgentHandler 代理商管理员控制器
type AgentHandler struct {
	DB            *gorm.DB
	AuthService   *services.AuthService
	DataService   *services.DataService
	ExportService *services.ExportService
}

// agentAdminScope 从 gin.Context 构建代理商管理员的 DataScope
// agent_admin 仅可查看本代理商范围内的数据（Req 4.3）
func agentAdminScope(c *gin.Context) models.DataScope {
	user := c.MustGet("user").(*models.AgentUser)
	domain, _ := c.Get("domain")
	return models.DataScope{
		Role:    "agent_admin",
		AgentID: *user.AgentID,
		Domain:  domain.(string),
	}
}

// ==================== 销售管理 ====================

// SalesList 销售列表（GET /agent/sales）
// 仅返回与当前 Agent_Admin 相同 agent_id 的销售账户，分页，按创建时间倒序（Req 7.4）
func (h *AgentHandler) SalesList(c *gin.Context) {
	user := c.MustGet("user").(*models.AgentUser)
	page, pageSize := parsePagination(c)

	query := h.DB.Model(&models.AgentUser{}).
		Where("role = ? AND agent_id = ?", "sales", *user.AgentID)

	var total int64
	query.Count(&total)

	var sales []models.AgentUser
	offset := (page - 1) * pageSize
	query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&sales)

	c.HTML(http.StatusOK, "agent/sales.html", gin.H{
		"role":     "agent_admin",
		"sales":    sales,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	})
}

// CreateSales 创建销售账户（POST /agent/sales）
// 自动关联当前 Agent_Admin 的 agent_id，要求 username+password+channel_id（Req 7.1, 7.2, 7.3）
func (h *AgentHandler) CreateSales(c *gin.Context) {
	user := c.MustGet("user").(*models.AgentUser)

	username := c.PostForm("username")
	password := c.PostForm("password")
	channelID := c.PostForm("channel_id")

	if username == "" || password == "" {
		c.HTML(http.StatusBadRequest, "agent/sales.html", gin.H{
			"role":  "agent_admin",
			"error": "用户名和密码不能为空",
		})
		return
	}

	if channelID == "" {
		c.HTML(http.StatusBadRequest, "agent/sales.html", gin.H{
			"role":  "agent_admin",
			"error": "销售必须填写渠道ID",
		})
		return
	}

	// 用户名唯一性校验（Req 7.3）
	var count int64
	h.DB.Model(&models.AgentUser{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		c.HTML(http.StatusOK, "agent/sales.html", gin.H{
			"role":  "agent_admin",
			"error": "用户名已存在",
		})
		return
	}

	// 密码哈希
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "agent/sales.html", gin.H{
			"role":  "agent_admin",
			"error": "系统错误",
		})
		return
	}

	agentID := *user.AgentID
	salesUser := models.AgentUser{
		Username:     username,
		PasswordHash: string(hash),
		Role:         "sales",
		AgentID:      &agentID,
		ChannelID:    &channelID,
		Status:       1,
	}
	if err := h.DB.Create(&salesUser).Error; err != nil {
		c.HTML(http.StatusInternalServerError, "agent/sales.html", gin.H{
			"role":  "agent_admin",
			"error": "创建失败",
		})
		return
	}

	c.Redirect(http.StatusFound, "/agent/sales")
}

// ToggleSales 启用/禁用销售（POST /agent/sales/:id/toggle）
// 仅允许操作相同 agent_id 的销售账户（Req 7.5）
func (h *AgentHandler) ToggleSales(c *gin.Context) {
	currentUser := c.MustGet("user").(*models.AgentUser)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的ID"})
		return
	}

	var salesUser models.AgentUser
	if err := h.DB.First(&salesUser, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	// 验证同 agent_id
	if salesUser.AgentID == nil || *salesUser.AgentID != *currentUser.AgentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	newStatus := int8(1)
	if salesUser.Status == 1 {
		newStatus = 0
	}
	h.DB.Model(&salesUser).Update("status", newStatus)

	c.Redirect(http.StatusFound, "/agent/sales")
}

// ResetSalesPassword 重置销售密码（POST /agent/sales/:id/reset-password）
// 仅允许操作相同 agent_id 的销售账户
func (h *AgentHandler) ResetSalesPassword(c *gin.Context) {
	currentUser := c.MustGet("user").(*models.AgentUser)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的ID"})
		return
	}

	var salesUser models.AgentUser
	if err := h.DB.First(&salesUser, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	// 验证同 agent_id
	if salesUser.AgentID == nil || *salesUser.AgentID != *currentUser.AgentID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	newPassword := c.PostForm("new_password")
	if newPassword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新密码不能为空"})
		return
	}

	if err := h.AuthService.ResetPassword(uint(id), newPassword); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置密码失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "密码重置成功"})
}

// ==================== 仪表盘 ====================

// Dashboard 渲染代理商仪表盘页面（GET /agent/dashboard）
// Req 12.1, 12.2
func (h *AgentHandler) Dashboard(c *gin.Context) {
	c.HTML(http.StatusOK, "agent/dashboard.html", gin.H{
		"role": "agent_admin",
	})
}

// DashboardData 返回代理商仪表盘 JSON 数据（GET /agent/dashboard/data）
// 返回本代理商范围内的统计指标和趋势数据（Req 12.1, 12.2, 12.3）
func (h *AgentHandler) DashboardData(c *gin.Context) {
	scope := agentAdminScope(c)
	startTime, endTime := parseTimeRange(c)

	// 如果时间参数无效，使用当月时间范围
	if startTime == nil || endTime == nil {
		now := time.Now()
		startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		endOfMonth := time.Date(now.Year(), now.Month()+1, 0, 23, 59, 59, 0, now.Location())
		startTime = &startOfMonth
		endTime = &endOfMonth
	}

	stats, err := h.DataService.GetDashboardStats(scope, startTime, endTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取统计数据失败"})
		return
	}

	trend, err := h.DataService.GetTrendData(scope, startTime, endTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取趋势数据失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stats": stats,
		"trend": trend,
	})
}

// ==================== 销售业绩汇总 ====================

// Performance 销售业绩汇总页面（GET /agent/performance）
// 按销售维度展示业绩数据，支持时间筛选（Req 13.1, 13.2）
func (h *AgentHandler) Performance(c *gin.Context) {
	scope := agentAdminScope(c)
	startTime, endTime := parseTimeRange(c)

	performances, err := h.DataService.GetSalesPerformance(scope, startTime, endTime)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "agent/performance.html", gin.H{
			"role":  "agent_admin",
			"error": "查询销售业绩失败",
		})
		return
	}

	c.HTML(http.StatusOK, "agent/performance.html", gin.H{
		"role":         "agent_admin",
		"performances": performances,
		"startTime":    formatTimeParam(startTime),
		"endTime":      formatTimeParam(endTime),
	})
}

// formatTimeParam 将时间指针格式化为查询参数字符串，nil 返回空字符串
func formatTimeParam(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// ==================== 客户查询 ====================

// CustomerList 客户列表（GET /agent/customers）
// 本代理商范围内分页+搜索（Req 14.1）
func (h *AgentHandler) CustomerList(c *gin.Context) {
	scope := agentAdminScope(c)
	page, pageSize := parsePagination(c)
	search := c.Query("search")

	customers, total, err := h.DataService.GetCustomers(scope, search, page, pageSize)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "agent/customers.html", gin.H{
			"role":  "agent_admin",
			"error": "查询客户失败",
		})
		return
	}

	c.HTML(http.StatusOK, "agent/customers.html", gin.H{
		"role":      "agent_admin",
		"customers": customers,
		"total":     total,
		"page":      page,
		"pageSize":  pageSize,
		"search":    search,
	})
}

// CustomerDetail 客户详情（GET /agent/customers/:id）
// 展示客户余额、充值记录、消费记录和使用明细（Req 14.2, 14.1.1）
func (h *AgentHandler) CustomerDetail(c *gin.Context) {
	scope := agentAdminScope(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.HTML(http.StatusBadRequest, "agent/customer_detail.html", gin.H{
			"role":  "agent_admin",
			"error": "无效的客户ID",
		})
		return
	}
	customerID := uint(id)

	detail, err := h.DataService.GetCustomerDetail(scope, customerID)
	if err != nil {
		c.HTML(http.StatusNotFound, "agent/customer_detail.html", gin.H{
			"role":  "agent_admin",
			"error": "客户不存在",
		})
		return
	}

	topUps, topUpTotal, _ := h.DataService.GetCustomerTopUps(scope, customerID, 1, 20)
	quotaData, quotaTotal, _ := h.DataService.GetCustomerQuotaData(scope, customerID, 1, 20)
	logs, logTotal, _ := h.DataService.GetCustomerLogs(scope, customerID, 1, 20)

	c.HTML(http.StatusOK, "agent/customer_detail.html", gin.H{
		"role":       "agent_admin",
		"customer":   detail.Customer,
		"topUps":     topUps,
		"topUpTotal": topUpTotal,
		"quotaData":  quotaData,
		"quotaTotal": quotaTotal,
		"logs":       logs,
		"logTotal":   logTotal,
	})
}

// CustomerLogs 客户使用明细分页（GET /agent/customers/:id/logs）
// 返回 JSON 格式的分页使用明细数据（Req 14.1.1, 14.1.2）
func (h *AgentHandler) CustomerLogs(c *gin.Context) {
	scope := agentAdminScope(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的客户ID"})
		return
	}
	customerID := uint(id)
	page, pageSize := parsePagination(c)

	logs, total, err := h.DataService.GetCustomerLogs(scope, customerID, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询使用明细失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"logs":  logs,
		"total": total,
		"page":  page,
	})
}

// ==================== 导出 ====================

// Export 数据导出（GET /agent/export/:type）
// 根据 type 参数调用对应的 ExportService 方法（Req 13.3, 14.3, 14.1.3, 17.1-17.4）
func (h *AgentHandler) Export(c *gin.Context) {
	scope := agentAdminScope(c)
	exportType := c.Param("type")

	var filename string
	var exportErr error

	switch exportType {
	case "customers":
		filename = fmt.Sprintf("客户列表_%s.csv", time.Now().Format("20060102"))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		search := c.Query("search")
		exportErr = h.ExportService.ExportCustomers(c.Writer, scope, search)

	case "topups":
		customerID, _ := strconv.ParseUint(c.Query("customer_id"), 10, 64)
		filename = fmt.Sprintf("充值记录_%s.csv", time.Now().Format("20060102"))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		exportErr = h.ExportService.ExportTopUps(c.Writer, scope, uint(customerID))

	case "quota_data":
		customerID, _ := strconv.ParseUint(c.Query("customer_id"), 10, 64)
		filename = fmt.Sprintf("消费记录_%s.csv", time.Now().Format("20060102"))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		exportErr = h.ExportService.ExportQuotaData(c.Writer, scope, uint(customerID))

	case "logs":
		customerID, _ := strconv.ParseUint(c.Query("customer_id"), 10, 64)
		filename = fmt.Sprintf("使用明细_%s.csv", time.Now().Format("20060102"))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		exportErr = h.ExportService.ExportLogs(c.Writer, scope, uint(customerID))

	case "performance":
		startTime, endTime := parseTimeRange(c)
		filename = fmt.Sprintf("销售业绩_%s.csv", time.Now().Format("20060102"))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		exportErr = h.ExportService.ExportSalesPerformance(c.Writer, scope, startTime, endTime)

	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的导出类型"})
		return
	}

	if exportErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "导出失败"})
	}
}
