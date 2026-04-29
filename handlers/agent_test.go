package handlers

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"agent_web/models"
	"agent_web/services"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupAgentTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	if err := db.AutoMigrate(&models.Agent{}, &models.AgentUser{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	// Create external tables for data service queries
	db.Exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, username TEXT, display_name TEXT, domain TEXT, channel TEXT, quota INTEGER, used_quota INTEGER, deleted_at DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS top_ups (id INTEGER PRIMARY KEY, user_id INTEGER, amount REAL, complete_time DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS quota_data (id INTEGER PRIMARY KEY, user_id INTEGER, quota INTEGER, created_at DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS logs (id INTEGER PRIMARY KEY, user_id INTEGER, created_at DATETIME, type INTEGER, content TEXT, username TEXT, token_name TEXT, model_name TEXT, quota INTEGER, prompt_tokens INTEGER, completion_tokens INTEGER, use_time INTEGER, is_stream INTEGER, channel_id INTEGER, channel_name TEXT, token_id INTEGER, `group` TEXT, ip TEXT, request_id TEXT, other TEXT)")
	return db
}

func agentTestTemplates() *template.Template {
	tmpl := template.New("")
	template.Must(tmpl.New("agent/sales.html").Parse(`{{.error}}{{range .sales}}{{.Username}}|{{end}}`))
	template.Must(tmpl.New("agent/dashboard.html").Parse(`dashboard`))
	template.Must(tmpl.New("agent/performance.html").Parse(`{{.error}}{{range .performances}}{{.SalesName}}|{{end}}`))
	template.Must(tmpl.New("agent/customers.html").Parse(`{{.error}}{{range .customers}}{{.Username}}|{{end}}`))
	template.Must(tmpl.New("agent/customer_detail.html").Parse(`{{.error}}{{.customer.Username}}`))
	return tmpl
}

// injectAgentAdmin is a middleware that injects a fake agent_admin user into the context
func injectAgentAdmin(agentID uint, domain string) gin.HandlerFunc {
	return func(c *gin.Context) {
		aid := agentID
		user := &models.AgentUser{
			Role:    "agent_admin",
			AgentID: &aid,
		}
		user.ID = 1
		c.Set("user", user)
		c.Set("domain", domain)
		c.Next()
	}
}

func setupAgentRouter(db *gorm.DB, agentID uint, domain string) (*gin.Engine, *AgentHandler) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte("test-secret"))
	r.Use(sessions.Sessions("session", store))
	r.Use(injectAgentAdmin(agentID, domain))
	r.SetHTMLTemplate(agentTestTemplates())

	dataService := &services.DataService{DB: db}
	exportService := &services.ExportService{DataService: dataService}
	handler := &AgentHandler{
		DB:            db,
		DataService:   dataService,
		ExportService: exportService,
	}

	r.GET("/agent/sales", handler.SalesList)
	r.POST("/agent/sales", handler.CreateSales)
	r.POST("/agent/sales/:id/toggle", handler.ToggleSales)
	r.GET("/agent/dashboard", handler.Dashboard)
	r.GET("/agent/dashboard/data", handler.DashboardData)
	r.GET("/agent/performance", handler.Performance)
	r.GET("/agent/customers", handler.CustomerList)
	r.GET("/agent/customers/:id", handler.CustomerDetail)
	r.GET("/agent/customers/:id/logs", handler.CustomerLogs)
	r.GET("/agent/export/:type", handler.Export)

	return r, handler
}

// ==================== 销售管理测试 ====================

func TestSalesList_Empty(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/sales", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestSalesList_OnlySameAgent(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "Agent1", Domain: "a1.com", Status: 1})
	db.Create(&models.Agent{Name: "Agent2", Domain: "a2.com", Status: 1})

	aid1 := uint(1)
	aid2 := uint(2)
	ch1 := "ch1"
	ch2 := "ch2"
	db.Create(&models.AgentUser{Username: "sales1", PasswordHash: "x", Role: "sales", AgentID: &aid1, ChannelID: &ch1, Status: 1})
	db.Create(&models.AgentUser{Username: "sales2", PasswordHash: "x", Role: "sales", AgentID: &aid2, ChannelID: &ch2, Status: 1})

	r, _ := setupAgentRouter(db, 1, "a1.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/sales", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	if !strings.Contains(body, "sales1") {
		t.Error("expected sales1 in results")
	}
	if strings.Contains(body, "sales2") {
		t.Error("should not contain sales2 from different agent")
	}
}

func TestCreateSales_Success(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	form := url.Values{
		"username":   {"newsales"},
		"password":   {"pass1234"},
		"channel_id": {"ch100"},
	}
	req := httptest.NewRequest(http.MethodPost, "/agent/sales", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", w.Code)
	}

	var user models.AgentUser
	db.Where("username = ?", "newsales").First(&user)
	if user.Role != "sales" {
		t.Errorf("expected role sales, got %s", user.Role)
	}
	if user.AgentID == nil || *user.AgentID != 1 {
		t.Error("expected agent_id to be auto-set to 1")
	}
	if user.ChannelID == nil || *user.ChannelID != "ch100" {
		t.Error("expected channel_id ch100")
	}
}

func TestCreateSales_DuplicateUsername(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	aid := uint(1)
	ch := "ch1"
	db.Create(&models.AgentUser{Username: "existing", PasswordHash: "x", Role: "sales", AgentID: &aid, ChannelID: &ch, Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	form := url.Values{
		"username":   {"existing"},
		"password":   {"pass1234"},
		"channel_id": {"ch2"},
	}
	req := httptest.NewRequest(http.MethodPost, "/agent/sales", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if !strings.Contains(w.Body.String(), "用户名已存在") {
		t.Error("expected username duplicate error")
	}
}

func TestCreateSales_MissingChannelID(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	form := url.Values{
		"username": {"sales1"},
		"password": {"pass1234"},
	}
	req := httptest.NewRequest(http.MethodPost, "/agent/sales", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestCreateSales_EmptyFields(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	form := url.Values{"username": {""}, "password": {""}, "channel_id": {"ch1"}}
	req := httptest.NewRequest(http.MethodPost, "/agent/sales", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestToggleSales_Success(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	aid := uint(1)
	ch := "ch1"
	db.Create(&models.AgentUser{Username: "s1", PasswordHash: "x", Role: "sales", AgentID: &aid, ChannelID: &ch, Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodPost, "/agent/sales/1/toggle", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", w.Code)
	}

	var user models.AgentUser
	db.First(&user, 1)
	if user.Status != 0 {
		t.Errorf("expected status 0 after toggle, got %d", user.Status)
	}
}

func TestToggleSales_DifferentAgent(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "Agent1", Domain: "a1.com", Status: 1})
	db.Create(&models.Agent{Name: "Agent2", Domain: "a2.com", Status: 1})
	aid2 := uint(2)
	ch := "ch1"
	db.Create(&models.AgentUser{Username: "s1", PasswordHash: "x", Role: "sales", AgentID: &aid2, ChannelID: &ch, Status: 1})

	// Current user is agent_id=1, trying to toggle sales from agent_id=2
	r, _ := setupAgentRouter(db, 1, "a1.com")

	req := httptest.NewRequest(http.MethodPost, "/agent/sales/1/toggle", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

// ==================== 仪表盘测试 ====================

func TestAgentDashboard_Renders(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/dashboard", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "dashboard") {
		t.Error("expected dashboard content")
	}
}

func TestAgentDashboardData_ReturnsJSON(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/dashboard/data", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := result["stats"]; !ok {
		t.Error("expected stats in response")
	}
	if _, ok := result["trend"]; !ok {
		t.Error("expected trend in response")
	}
}

// ==================== 销售业绩汇总测试 ====================

func TestPerformance_Renders(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/performance", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// ==================== 客户查询测试 ====================

func TestAgentCustomerList_Empty(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/customers", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestAgentCustomerList_ScopedByDomain(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	// Insert customers: one matching domain, one not
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'test.com', 'ch1', 1000000, 500000)")
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (2, 'cust2', 'Customer2', 'other.com', 'ch2', 2000000, 0)")

	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/customers", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	if !strings.Contains(body, "cust1") {
		t.Error("expected cust1 in results")
	}
	if strings.Contains(body, "cust2") {
		t.Error("should not contain cust2 from different domain")
	}
}

func TestAgentCustomerDetail_Success(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'test.com', 'ch1', 1000000, 500000)")

	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/customers/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "cust1") {
		t.Error("expected customer username in detail")
	}
}

func TestAgentCustomerDetail_NotInScope(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'other.com', 'ch1', 1000000, 0)")

	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/customers/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for out-of-scope customer, got %d", w.Code)
	}
}

func TestAgentCustomerLogs_ReturnsJSON(t *testing.T) {
	db := setupAgentTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'test.com', 'ch1', 1000000, 0)")

	r, _ := setupAgentRouter(db, 1, "test.com")

	req := httptest.NewRequest(http.MethodGet, "/agent/customers/1/logs", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := result["logs"]; !ok {
		t.Error("expected logs in response")
	}
	if _, ok := result["total"]; !ok {
		t.Error("expected total in response")
	}
}

// ==================== agentAdminScope 测试 ====================

func TestAgentAdminScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	aid := uint(42)
	user := &models.AgentUser{Role: "agent_admin", AgentID: &aid}
	c.Set("user", user)
	c.Set("domain", "myagent.com")

	scope := agentAdminScope(c)
	if scope.Role != "agent_admin" {
		t.Errorf("expected role agent_admin, got %s", scope.Role)
	}
	if scope.AgentID != 42 {
		t.Errorf("expected agent_id 42, got %d", scope.AgentID)
	}
	if scope.Domain != "myagent.com" {
		t.Errorf("expected domain myagent.com, got %s", scope.Domain)
	}
}

// ==================== formatTimeParam 测试 ====================

func TestFormatTimeParam_Nil(t *testing.T) {
	result := formatTimeParam(nil)
	if result != "" {
		t.Errorf("expected empty string for nil, got %s", result)
	}
}
