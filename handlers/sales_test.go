package handlers

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent_web/models"
	"agent_web/services"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupSalesTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	if err := db.AutoMigrate(&models.Agent{}, &models.AgentUser{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	db.Exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, username TEXT, display_name TEXT, domain TEXT, channel TEXT, quota INTEGER, used_quota INTEGER, deleted_at DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS top_ups (id INTEGER PRIMARY KEY, user_id INTEGER, amount REAL, complete_time DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS quota_data (id INTEGER PRIMARY KEY, user_id INTEGER, quota INTEGER, created_at DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS logs (id INTEGER PRIMARY KEY, user_id INTEGER, created_at DATETIME, type INTEGER, content TEXT, username TEXT, token_name TEXT, model_name TEXT, quota INTEGER, prompt_tokens INTEGER, completion_tokens INTEGER, use_time INTEGER, is_stream INTEGER, channel_id INTEGER, channel_name TEXT, token_id INTEGER, `group` TEXT, ip TEXT, request_id TEXT, other TEXT)")
	return db
}

func salesTestTemplates() *template.Template {
	tmpl := template.New("")
	template.Must(tmpl.New("sales/dashboard.html").Parse(`dashboard`))
	template.Must(tmpl.New("sales/customers.html").Parse(`{{.error}}{{range .customers}}{{.Username}}|{{end}}`))
	template.Must(tmpl.New("sales/customer_detail.html").Parse(`{{.error}}{{.customer.Username}}`))
	return tmpl
}

// injectSalesUser injects a fake sales user into the context
func injectSalesUser(agentID uint, domain, channelID string) gin.HandlerFunc {
	return func(c *gin.Context) {
		aid := agentID
		ch := channelID
		user := &models.AgentUser{
			Role:      "sales",
			AgentID:   &aid,
			ChannelID: &ch,
		}
		user.ID = 1
		c.Set("user", user)
		c.Set("domain", domain)
		c.Next()
	}
}

func setupSalesRouter(db *gorm.DB, agentID uint, domain, channelID string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte("test-secret"))
	r.Use(sessions.Sessions("session", store))
	r.Use(injectSalesUser(agentID, domain, channelID))
	r.SetHTMLTemplate(salesTestTemplates())

	dataService := &services.DataService{DB: db}
	handler := &SalesHandler{DataService: dataService}

	r.GET("/sales/dashboard", handler.Dashboard)
	r.GET("/sales/dashboard/data", handler.DashboardData)
	r.GET("/sales/customers", handler.CustomerList)
	r.GET("/sales/customers/:id", handler.CustomerDetail)
	r.GET("/sales/customers/:id/logs", handler.CustomerLogs)

	return r
}

// ==================== salesScope 测试 ====================

func TestSalesScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	aid := uint(10)
	ch := "ch42"
	user := &models.AgentUser{Role: "sales", AgentID: &aid, ChannelID: &ch}
	c.Set("user", user)
	c.Set("domain", "sales.com")

	scope := salesScope(c)
	if scope.Role != "sales" {
		t.Errorf("expected role sales, got %s", scope.Role)
	}
	if scope.AgentID != 10 {
		t.Errorf("expected agent_id 10, got %d", scope.AgentID)
	}
	if scope.Domain != "sales.com" {
		t.Errorf("expected domain sales.com, got %s", scope.Domain)
	}
	if scope.ChannelID != "ch42" {
		t.Errorf("expected channel_id ch42, got %s", scope.ChannelID)
	}
}

// ==================== 仪表盘测试 ====================

func TestSalesDashboard_Renders(t *testing.T) {
	db := setupSalesTestDB(t)
	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/dashboard", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestSalesDashboardData_ReturnsJSON(t *testing.T) {
	db := setupSalesTestDB(t)
	db.Create(&models.Agent{Name: "TestAgent", Domain: "test.com", Status: 1})
	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/dashboard/data?start_time=2024-01-01&end_time=2024-12-31", nil)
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

// ==================== 客户列表测试 ====================

func TestSalesCustomerList_Empty(t *testing.T) {
	db := setupSalesTestDB(t)
	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestSalesCustomerList_ScopedByDomainAndChannel(t *testing.T) {
	db := setupSalesTestDB(t)
	// Matching: domain=test.com, channel=ch1
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'mine', 'MyCust', 'test.com', 'ch1', 1000000, 0)")
	// Different channel
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (2, 'other_ch', 'OtherCh', 'test.com', 'ch2', 1000000, 0)")
	// Different domain
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (3, 'other_dom', 'OtherDom', 'other.com', 'ch1', 1000000, 0)")

	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	if body == "" {
		t.Fatal("empty response body")
	}
	if !containsStr(body, "mine") {
		t.Error("expected 'mine' in results")
	}
	if containsStr(body, "other_ch") {
		t.Error("should not contain customer from different channel")
	}
	if containsStr(body, "other_dom") {
		t.Error("should not contain customer from different domain")
	}
}

func TestSalesCustomerList_Search(t *testing.T) {
	db := setupSalesTestDB(t)
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'alice', 'Alice', 'test.com', 'ch1', 1000000, 0)")
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (2, 'bob', 'Bob', 'test.com', 'ch1', 1000000, 0)")

	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers?search=alice", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := w.Body.String()
	if !containsStr(body, "alice") {
		t.Error("expected alice in search results")
	}
	if containsStr(body, "bob") {
		t.Error("should not contain bob when searching for alice")
	}
}

// ==================== 客户详情测试 ====================

func TestSalesCustomerDetail_Success(t *testing.T) {
	db := setupSalesTestDB(t)
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'test.com', 'ch1', 1000000, 500000)")

	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !containsStr(w.Body.String(), "cust1") {
		t.Error("expected customer username in detail")
	}
}

func TestSalesCustomerDetail_NotInScope(t *testing.T) {
	db := setupSalesTestDB(t)
	// Customer in different channel
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'test.com', 'ch2', 1000000, 0)")

	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for out-of-scope customer, got %d", w.Code)
	}
}

func TestSalesCustomerDetail_InvalidID(t *testing.T) {
	db := setupSalesTestDB(t)
	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers/abc", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// ==================== 客户使用明细测试 ====================

func TestSalesCustomerLogs_ReturnsJSON(t *testing.T) {
	db := setupSalesTestDB(t)
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'test.com', 'ch1', 1000000, 0)")

	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers/1/logs", nil)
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

func TestSalesCustomerLogs_InvalidID(t *testing.T) {
	db := setupSalesTestDB(t)
	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers/xyz/logs", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestSalesCustomerLogs_NotInScope(t *testing.T) {
	db := setupSalesTestDB(t)
	db.Exec("INSERT INTO users (id, username, display_name, domain, channel, quota, used_quota) VALUES (1, 'cust1', 'Customer1', 'other.com', 'ch1', 1000000, 0)")

	r := setupSalesRouter(db, 1, "test.com", "ch1")

	req := httptest.NewRequest(http.MethodGet, "/sales/customers/1/logs", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 for out-of-scope customer logs, got %d", w.Code)
	}
}

// containsStr is a helper to check substring presence
func containsStr(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || findSubstr(s, substr))
}

func findSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
