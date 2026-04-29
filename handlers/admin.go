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

// AdminHandler 平台管理员控制器
type AdminHandler struct {
	DB            *gorm.DB
	AuthService   *services.AuthService
	DataService   *services.DataService
	ExportService *services.ExportService
}

// platformAdminScope 从 gin.Context 构建平台管理员的 DataScope
// platform_admin 默认可查看全平台数据，若传入 domain 参数则按代理商过滤（Req 10.4）
func platformAdminScope(c *gin.Context) models.DataScope {
	scope := models.DataScope{Role: "platform_admin"}
	if domain := c.Query("domain"); domain != "" {
		scope.Domain = domain
	}
	return scope
}

// parsePagination 从查询参数解析分页信息，默认 page=1, pageSize=20
func parsePagination(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	return page, pageSize
}

// parseTimeRange 从查询参数解析时间范围
func parseTimeRange(c *gin.Context) (*time.Time, *time.Time) {
	var startTime, endTime *time.Time
	if s := c.Query("start_time"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			startTime = &t
		}
	}
	if s := c.Query("end_time"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			end := t.Add(24*time.Hour - time.Second) // 当天 23:59:59
			endTime = &end
		}
	}
	return startTime, endTime
}

// ==================== 代理商管理 ====================

// AgentList 代理商列表（GET /admin/agents）
// 支持分页和按名称/域名模糊搜索，按创建时间倒序（Req 5.3, 5.4）
func (h *AdminHandler) AgentList(c *gin.Context) {
	page, pageSize := parsePagination(c)
	search := c.Query("search")

	query := h.DB.Model(&models.Agent{})
	if search != "" {
		like := "%" + search + "%"
		query = query.Where("name LIKE ? OR domain LIKE ?", like, like)
	}

	var total int64
	query.Count(&total)

	var agents []models.Agent
	offset := (page - 1) * pageSize
	query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&agents)

	c.HTML(http.StatusOK, "admin/agents.html", gin.H{
		"agents":   agents,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"search":   search,
		"role":     "platform_admin",
	})
}

// CreateAgent 创建代理商（POST /admin/agents）
// 校验名称和域名非空，域名唯一性（Req 5.1, 5.2）
func (h *AdminHandler) CreateAgent(c *gin.Context) {
	name := c.PostForm("name")
	domain := c.PostForm("domain")

	if name == "" || domain == "" {
		c.HTML(http.StatusBadRequest, "admin/agents.html", gin.H{
			"error": "名称和域名不能为空",
			"role":  "platform_admin",
		})
		return
	}

	// 域名唯一性校验
	var count int64
	h.DB.Model(&models.Agent{}).Where("domain = ?", domain).Count(&count)
	if count > 0 {
		c.HTML(http.StatusOK, "admin/agents.html", gin.H{
			"error": "域名已被使用",
			"role":  "platform_admin",
		})
		return
	}

	agent := models.Agent{
		Name:   name,
		Domain: domain,
		Status: 1,
	}
	if err := h.DB.Create(&agent).Error; err != nil {
		c.HTML(http.StatusInternalServerError, "admin/agents.html", gin.H{
			"error": "创建失败",
			"role":  "platform_admin",
		})
		return
	}

	c.Redirect(http.StatusFound, "/admin/agents")
}

// ToggleAgent 启用/禁用代理商（POST /admin/agents/:id/toggle）
// 翻转 status 字段：0→1 或 1→0（Req 5.5）
func (h *AdminHandler) ToggleAgent(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的ID"})
		return
	}

	var agent models.Agent
	if err := h.DB.First(&agent, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "代理商不存在"})
		return
	}

	newStatus := int8(1)
	if agent.Status == 1 {
		newStatus = 0
	}
	h.DB.Model(&agent).Update("status", newStatus)

	c.Redirect(http.StatusFound, "/admin/agents")
}

// ==================== 用户管理 ====================

// UserList 用户列表（GET /admin/users）
// 分页查询，预加载关联的 Agent 信息，按创建时间倒序（Req 6.5）
func (h *AdminHandler) UserList(c *gin.Context) {
	page, pageSize := parsePagination(c)

	query := h.DB.Model(&models.AgentUser{})

	var total int64
	query.Count(&total)

	var users []models.AgentUser
	offset := (page - 1) * pageSize
	h.DB.Preload("Agent").Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&users)

	// 获取代理商列表供创建表单使用
	var agents []models.Agent
	h.DB.Where("status = ?", 1).Find(&agents)

	c.HTML(http.StatusOK, "admin/users.html", gin.H{
		"users":    users,
		"agents":   agents,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
		"role":     "platform_admin",
	})
}

// CreateUser 创建用户（POST /admin/users）
// 支持创建 platform_admin、agent_admin、sales 三种角色（Req 6.1-6.4）
func (h *AdminHandler) CreateUser(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	role := c.PostForm("role")
	agentIDStr := c.PostForm("agent_id")
	channelID := c.PostForm("channel_id")

	// 角色校验
	validRoles := map[string]bool{"platform_admin": true, "agent_admin": true, "sales": true}
	if !validRoles[role] {
		c.HTML(http.StatusBadRequest, "admin/users.html", gin.H{
			"error": "无效的角色",
			"role":  "platform_admin",
		})
		return
	}

	if username == "" || password == "" {
		c.HTML(http.StatusBadRequest, "admin/users.html", gin.H{
			"error": "用户名和密码不能为空",
			"role":  "platform_admin",
		})
		return
	}

	// agent_admin 和 sales 必须关联代理商（Req 6.3）
	var agentID *uint
	if role == "agent_admin" || role == "sales" {
		if agentIDStr == "" {
			c.HTML(http.StatusBadRequest, "admin/users.html", gin.H{
				"error": "代理商管理员和销售必须关联代理商",
				"role":  "platform_admin",
			})
			return
		}
		aid, err := strconv.ParseUint(agentIDStr, 10, 64)
		if err != nil {
			c.HTML(http.StatusBadRequest, "admin/users.html", gin.H{
				"error": "无效的代理商ID",
				"role":  "platform_admin",
			})
			return
		}
		aidUint := uint(aid)
		agentID = &aidUint
	}

	// sales 必须填写 channel_id（Req 6.2）
	var channelIDPtr *string
	if role == "sales" {
		if channelID == "" {
			c.HTML(http.StatusBadRequest, "admin/users.html", gin.H{
				"error": "销售必须填写渠道ID",
				"role":  "platform_admin",
			})
			return
		}
		channelIDPtr = &channelID
	}

	// 用户名唯一性校验（Req 6.4）
	var count int64
	h.DB.Model(&models.AgentUser{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		c.HTML(http.StatusOK, "admin/users.html", gin.H{
			"error": "用户名已存在",
			"role":  "platform_admin",
		})
		return
	}

	// 密码哈希
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "admin/users.html", gin.H{
			"error": "系统错误",
			"role":  "platform_admin",
		})
		return
	}

	user := models.AgentUser{
		Username:     username,
		PasswordHash: string(hash),
		Role:         role,
		AgentID:      agentID,
		ChannelID:    channelIDPtr,
		Status:       1,
	}
	if err := h.DB.Create(&user).Error; err != nil {
		c.HTML(http.StatusInternalServerError, "admin/users.html", gin.H{
			"error": "创建失败",
			"role":  "platform_admin",
		})
		return
	}

	c.Redirect(http.StatusFound, "/admin/users")
}

// ToggleUser 启用/禁用用户（POST /admin/users/:id/toggle）
// 翻转 status 字段（Req 6.6）
func (h *AdminHandler) ToggleUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的ID"})
		return
	}

	var user models.AgentUser
	if err := h.DB.First(&user, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	newStatus := int8(1)
	if user.Status == 1 {
		newStatus = 0
	}
	h.DB.Model(&user).Update("status", newStatus)

	c.Redirect(http.StatusFound, "/admin/users")
}

// ResetUserPassword 重置用户密码（POST /admin/users/:id/reset-password）
func (h *AdminHandler) ResetUserPassword(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的ID"})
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

// Dashboard 渲染仪表盘页面（GET /admin/dashboard）
// 获取代理商列表供筛选下拉框使用（Req 10.4）
func (h *AdminHandler) Dashboard(c *gin.Context) {
	var agents []models.Agent
	h.DB.Find(&agents)

	c.HTML(http.StatusOK, "admin/dashboard.html", gin.H{
		"agents": agents,
		"role":   "platform_admin",
	})
}

// DashboardData 返回仪表盘 JSON 数据（GET /admin/dashboard/data）
// 解析时间范围和代理商筛选，返回统计指标和趋势数据（Req 10.1-10.4）
func (h *AdminHandler) DashboardData(c *gin.Context) {
	scope := platformAdminScope(c)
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

// ==================== 客户查询 ====================

// CustomerList 客户列表（GET /admin/customers）
// 支持分页和按用户名/显示名称模糊搜索（Req 11.1）
func (h *AdminHandler) CustomerList(c *gin.Context) {
	scope := platformAdminScope(c)
	page, pageSize := parsePagination(c)
	search := c.Query("search")

	customers, total, err := h.DataService.GetCustomers(scope, search, page, pageSize)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "admin/customers.html", gin.H{
			"error": "查询客户失败",
			"role":  "platform_admin",
		})
		return
	}

	c.HTML(http.StatusOK, "admin/customers.html", gin.H{
		"customers": customers,
		"total":     total,
		"page":      page,
		"pageSize":  pageSize,
		"search":    search,
		"role":      "platform_admin",
	})
}

// CustomerDetail 客户详情（GET /admin/customers/:id）
// 展示客户余额、充值记录、消费记录和使用明细（Req 11.2, 11.1.1）
func (h *AdminHandler) CustomerDetail(c *gin.Context) {
	scope := platformAdminScope(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.HTML(http.StatusBadRequest, "admin/customer_detail.html", gin.H{
			"error": "无效的客户ID",
			"role":  "platform_admin",
		})
		return
	}
	customerID := uint(id)

	detail, err := h.DataService.GetCustomerDetail(scope, customerID)
	if err != nil {
		c.HTML(http.StatusNotFound, "admin/customer_detail.html", gin.H{
			"error": "客户不存在",
			"role":  "platform_admin",
		})
		return
	}

	topUps, topUpTotal, _ := h.DataService.GetCustomerTopUps(scope, customerID, 1, 20)
	quotaData, quotaTotal, _ := h.DataService.GetCustomerQuotaData(scope, customerID, 1, 20)
	logs, logTotal, _ := h.DataService.GetCustomerLogs(scope, customerID, 1, 20)

	c.HTML(http.StatusOK, "admin/customer_detail.html", gin.H{
		"customer":   detail.Customer,
		"topUps":     topUps,
		"topUpTotal": topUpTotal,
		"quotaData":  quotaData,
		"quotaTotal": quotaTotal,
		"logs":       logs,
		"logTotal":   logTotal,
		"role":       "platform_admin",
	})
}

// CustomerLogs 客户使用明细分页（GET /admin/customers/:id/logs）
// 返回 JSON 格式的分页使用明细数据（Req 11.1.1, 11.1.2）
func (h *AdminHandler) CustomerLogs(c *gin.Context) {
	scope := platformAdminScope(c)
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

// Export 数据导出（GET /admin/export/:type）
// 根据 type 参数调用对应的 ExportService 方法（Req 11.3, 11.1.3, 17.1-17.4）
func (h *AdminHandler) Export(c *gin.Context) {
	scope := platformAdminScope(c)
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
