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

func setupAdminTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	if err := db.AutoMigrate(&models.Agent{}, &models.AgentUser{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func adminTestTemplates() *template.Template {
	tmpl := template.New("")
	template.Must(tmpl.New("admin/agents.html").Parse(`{{.error}}{{range .agents}}{{.Name}}|{{end}}`))
	template.Must(tmpl.New("admin/users.html").Parse(`{{.error}}{{range .users}}{{.Username}}|{{end}}`))
	template.Must(tmpl.New("admin/dashboard.html").Parse(`dashboard`))
	template.Must(tmpl.New("admin/customers.html").Parse(`{{.error}}{{range .customers}}{{.Username}}|{{end}}`))
	template.Must(tmpl.New("admin/customer_detail.html").Parse(`{{.error}}{{.customer.Username}}`))
	return tmpl
}

func setupAdminRouter(db *gorm.DB) (*gin.Engine, *AdminHandler) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte("test-secret"))
	r.Use(sessions.Sessions("session", store))
	r.SetHTMLTemplate(adminTestTemplates())

	dataService := &services.DataService{DB: db}
	exportService := &services.ExportService{DataService: dataService}
	handler := &AdminHandler{
		DB:            db,
		DataService:   dataService,
		ExportService: exportService,
	}

	r.GET("/admin/agents", handler.AgentList)
	r.POST("/admin/agents", handler.CreateAgent)
	r.POST("/admin/agents/:id/toggle", handler.ToggleAgent)
	r.GET("/admin/users", handler.UserList)
	r.POST("/admin/users", handler.CreateUser)
	r.POST("/admin/users/:id/toggle", handler.ToggleUser)
	r.GET("/admin/dashboard", handler.Dashboard)
	r.GET("/admin/dashboard/data", handler.DashboardData)
	r.GET("/admin/customers", handler.CustomerList)
	r.GET("/admin/customers/:id", handler.CustomerDetail)
	r.GET("/admin/customers/:id/logs", handler.CustomerLogs)
	r.GET("/admin/export/:type", handler.Export)

	return r, handler
}

// ==================== 代理商管理测试 ====================

func TestAgentList_Empty(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/admin/agents", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestCreateAgent_Success(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	form := url.Values{"name": {"测试代理商"}, "domain": {"test.com"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/agents", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302 redirect, got %d", w.Code)
	}

	var count int64
	db.Model(&models.Agent{}).Count(&count)
	if count != 1 {
		t.Errorf("expected 1 agent, got %d", count)
	}
}

func TestCreateAgent_DuplicateDomain(t *testing.T) {
	db := setupAdminTestDB(t)
	db.Create(&models.Agent{Name: "existing", Domain: "dup.com", Status: 1})
	r, _ := setupAdminRouter(db)

	form := url.Values{"name": {"new"}, "domain": {"dup.com"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/agents", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "域名已被使用") {
		t.Error("expected domain duplicate error")
	}
}

func TestCreateAgent_EmptyFields(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	form := url.Values{"name": {""}, "domain": {""}}
	req := httptest.NewRequest(http.MethodPost, "/admin/agents", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestToggleAgent(t *testing.T) {
	db := setupAdminTestDB(t)
	db.Create(&models.Agent{Name: "a", Domain: "a.com", Status: 1})
	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodPost, "/admin/agents/1/toggle", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", w.Code)
	}

	var agent models.Agent
	db.First(&agent, 1)
	if agent.Status != 0 {
		t.Errorf("expected status 0 after toggle, got %d", agent.Status)
	}
}

func TestAgentList_WithSearch(t *testing.T) {
	db := setupAdminTestDB(t)
	db.Create(&models.Agent{Name: "Alpha代理", Domain: "alpha.com", Status: 1})
	db.Create(&models.Agent{Name: "Beta代理", Domain: "beta.com", Status: 1})
	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/admin/agents?search=Alpha", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Alpha代理") {
		t.Error("expected Alpha agent in results")
	}
}

// ==================== 用户管理测试 ====================

func TestUserList_Empty(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestCreateUser_PlatformAdmin(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	form := url.Values{
		"username": {"newadmin"},
		"password": {"pass1234"},
		"role":     {"platform_admin"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", w.Code)
	}

	var count int64
	db.Model(&models.AgentUser{}).Where("username = ?", "newadmin").Count(&count)
	if count != 1 {
		t.Errorf("expected 1 user, got %d", count)
	}
}

func TestCreateUser_SalesRequiresAgentAndChannel(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	// Missing agent_id
	form := url.Values{
		"username":   {"sales1"},
		"password":   {"pass1234"},
		"role":       {"sales"},
		"channel_id": {"ch1"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing agent_id, got %d", w.Code)
	}
}

func TestCreateUser_DuplicateUsername(t *testing.T) {
	db := setupAdminTestDB(t)
	db.Create(&models.AgentUser{Username: "existing", PasswordHash: "x", Role: "platform_admin", Status: 1})
	r, _ := setupAdminRouter(db)

	form := url.Values{
		"username": {"existing"},
		"password": {"pass1234"},
		"role":     {"platform_admin"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if !strings.Contains(w.Body.String(), "用户名已存在") {
		t.Error("expected username duplicate error")
	}
}

func TestCreateUser_InvalidRole(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	form := url.Values{
		"username": {"user1"},
		"password": {"pass1234"},
		"role":     {"invalid_role"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestToggleUser(t *testing.T) {
	db := setupAdminTestDB(t)
	db.Create(&models.AgentUser{Username: "u1", PasswordHash: "x", Role: "platform_admin", Status: 1})
	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodPost, "/admin/users/1/toggle", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", w.Code)
	}

	var user models.AgentUser
	db.First(&user, 1)
	if user.Status != 0 {
		t.Errorf("expected status 0, got %d", user.Status)
	}
}

// ==================== 仪表盘测试 ====================

func TestDashboard_Renders(t *testing.T) {
	db := setupAdminTestDB(t)
	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "dashboard") {
		t.Error("expected dashboard content")
	}
}

func TestDashboardData_ReturnsJSON(t *testing.T) {
	db := setupAdminTestDB(t)
	// Also create external tables for the data service queries
	db.Exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, username TEXT, display_name TEXT, domain TEXT, channel TEXT, quota INTEGER, used_quota INTEGER, deleted_at DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS top_ups (id INTEGER PRIMARY KEY, user_id INTEGER, amount REAL, complete_time DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS quota_data (id INTEGER PRIMARY KEY, user_id INTEGER, quota INTEGER, created_at DATETIME)")
	db.Exec("CREATE TABLE IF NOT EXISTS logs (id INTEGER PRIMARY KEY, user_id INTEGER, created_at DATETIME, type INTEGER, content TEXT, username TEXT, token_name TEXT, model_name TEXT, quota INTEGER, prompt_tokens INTEGER, completion_tokens INTEGER, use_time INTEGER, is_stream INTEGER, channel_id INTEGER, channel_name TEXT, token_id INTEGER, `group` TEXT, ip TEXT, request_id TEXT, other TEXT)")

	r, _ := setupAdminRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard/data", nil)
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

// ==================== 辅助函数测试 ====================

func TestParsePagination_Defaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	page, pageSize := parsePagination(c)
	if page != 1 {
		t.Errorf("expected page 1, got %d", page)
	}
	if pageSize != 20 {
		t.Errorf("expected pageSize 20, got %d", pageSize)
	}
}

func TestParsePagination_CustomValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/?page=3&page_size=50", nil)

	page, pageSize := parsePagination(c)
	if page != 3 {
		t.Errorf("expected page 3, got %d", page)
	}
	if pageSize != 50 {
		t.Errorf("expected pageSize 50, got %d", pageSize)
	}
}

func TestParsePagination_InvalidValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/?page=-1&page_size=0", nil)

	page, pageSize := parsePagination(c)
	if page != 1 {
		t.Errorf("expected page 1 for negative input, got %d", page)
	}
	if pageSize != 20 {
		t.Errorf("expected pageSize 20 for zero input, got %d", pageSize)
	}
}

func TestParseTimeRange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/?start_time=2024-01-01&end_time=2024-01-31", nil)

	start, end := parseTimeRange(c)
	if start == nil {
		t.Fatal("expected non-nil start time")
	}
	if end == nil {
		t.Fatal("expected non-nil end time")
	}
	if start.Format("2006-01-02") != "2024-01-01" {
		t.Errorf("expected start 2024-01-01, got %s", start.Format("2006-01-02"))
	}
	// end should be 2024-01-31 23:59:59
	if end.Format("2006-01-02") != "2024-01-31" {
		t.Errorf("expected end date 2024-01-31, got %s", end.Format("2006-01-02"))
	}
}

func TestParseTimeRange_Empty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	start, end := parseTimeRange(c)
	if start != nil {
		t.Error("expected nil start time")
	}
	if end != nil {
		t.Error("expected nil end time")
	}
}

func TestPlatformAdminScope_Default(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	scope := platformAdminScope(c)
	if scope.Role != "platform_admin" {
		t.Errorf("expected role platform_admin, got %s", scope.Role)
	}
	if scope.Domain != "" {
		t.Errorf("expected empty domain, got %s", scope.Domain)
	}
}

func TestPlatformAdminScope_WithDomain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/?domain=test.com", nil)

	scope := platformAdminScope(c)
	if scope.Domain != "test.com" {
		t.Errorf("expected domain test.com, got %s", scope.Domain)
	}
}
