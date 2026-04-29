package handlers

import (
	"net/http"
	"strconv"
	"time"

	"agent_web/models"
	"agent_web/services"

	"github.com/gin-gonic/gin"
)

// SalesHandler 销售控制器
type SalesHandler struct {
	DataService *services.DataService
}

// salesScope 从 gin.Context 构建销售的 DataScope
// sales 仅可查看自己 channel_id + 所属代理商 domain 范围内的数据（Req 4.2）
func salesScope(c *gin.Context) models.DataScope {
	user := c.MustGet("user").(*models.AgentUser)
	domain, _ := c.Get("domain")
	channelID := ""
	if user.ChannelID != nil {
		channelID = *user.ChannelID
	}
	return models.DataScope{
		Role:      "sales",
		AgentID:   *user.AgentID,
		Domain:    domain.(string),
		ChannelID: channelID,
	}
}

// ==================== 仪表盘 ====================

// Dashboard 渲染销售仪表盘页面（GET /sales/dashboard）
// Req 15.1, 15.2
func (h *SalesHandler) Dashboard(c *gin.Context) {
	c.HTML(http.StatusOK, "sales/dashboard.html", gin.H{
		"role": "sales",
	})
}

// DashboardData 返回销售仪表盘 JSON 数据（GET /sales/dashboard/data）
// 返回该销售名下（channel_id + domain）的统计指标和趋势数据（Req 15.1, 15.2, 15.3）
func (h *SalesHandler) DashboardData(c *gin.Context) {
	scope := salesScope(c)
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

// CustomerList 客户列表（GET /sales/customers）
// 该销售 channel_id + domain 范围内分页+搜索（Req 16.1, 16.2）
func (h *SalesHandler) CustomerList(c *gin.Context) {
	scope := salesScope(c)
	page, pageSize := parsePagination(c)
	search := c.Query("search")

	customers, total, err := h.DataService.GetCustomers(scope, search, page, pageSize)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "sales/customers.html", gin.H{
			"role":  "sales",
			"error": "查询客户失败",
		})
		return
	}

	c.HTML(http.StatusOK, "sales/customers.html", gin.H{
		"role":      "sales",
		"customers": customers,
		"total":     total,
		"page":      page,
		"pageSize":  pageSize,
		"search":    search,
	})
}

// CustomerDetail 客户详情（GET /sales/customers/:id）
// 展示客户余额、充值记录、消费记录和使用明细（Req 16.3, 16.1.1）
func (h *SalesHandler) CustomerDetail(c *gin.Context) {
	scope := salesScope(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.HTML(http.StatusBadRequest, "sales/customer_detail.html", gin.H{
			"role":  "sales",
			"error": "无效的客户ID",
		})
		return
	}
	customerID := uint(id)

	detail, err := h.DataService.GetCustomerDetail(scope, customerID)
	if err != nil {
		c.HTML(http.StatusNotFound, "sales/customer_detail.html", gin.H{
			"role":  "sales",
			"error": "客户不存在",
		})
		return
	}

	topUps, topUpTotal, _ := h.DataService.GetCustomerTopUps(scope, customerID, 1, 20)
	quotaData, quotaTotal, _ := h.DataService.GetCustomerQuotaData(scope, customerID, 1, 20)
	logs, logTotal, _ := h.DataService.GetCustomerLogs(scope, customerID, 1, 20)

	c.HTML(http.StatusOK, "sales/customer_detail.html", gin.H{
		"role":       "sales",
		"customer":   detail.Customer,
		"topUps":     topUps,
		"topUpTotal": topUpTotal,
		"quotaData":  quotaData,
		"quotaTotal": quotaTotal,
		"logs":       logs,
		"logTotal":   logTotal,
	})
}

// CustomerLogs 客户使用明细分页（GET /sales/customers/:id/logs）
// 返回 JSON 格式的分页使用明细数据（Req 16.1.1, 16.1.2）
func (h *SalesHandler) CustomerLogs(c *gin.Context) {
	scope := salesScope(c)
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
