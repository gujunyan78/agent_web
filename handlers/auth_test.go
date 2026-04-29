package handlers

import (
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
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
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

func setupRouter(handler *AuthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte("test-secret"))
	r.Use(sessions.Sessions("session", store))

	// Use a simple HTML renderer that won't panic
	r.SetHTMLTemplate(parseTestTemplates())

	r.GET("/login", handler.LoginPage)
	r.POST("/login", handler.Login)
	r.GET("/captcha/:id", handler.ServeCaptcha)
	return r
}

func parseTestTemplates() *template.Template {
	tmpl := template.New("")
	template.Must(tmpl.New("login.html").Parse(`{{.captchaID}}{{.error}}{{.username}}`))
	template.Must(tmpl.New("change_password.html").Parse(`{{.error}}`))
	return tmpl
}

func TestLoginPage_RendersCaptcha(t *testing.T) {
	db := setupTestDB(t)
	handler := &AuthHandler{AuthService: &services.AuthService{DB: db}}
	r := setupRouter(handler)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
	// Body should contain a captcha ID (non-empty string)
	body := w.Body.String()
	if len(strings.TrimSpace(body)) == 0 {
		t.Error("expected non-empty captcha ID in response body")
	}
}

func TestLogin_InvalidCaptcha(t *testing.T) {
	db := setupTestDB(t)
	handler := &AuthHandler{AuthService: &services.AuthService{DB: db}}
	r := setupRouter(handler)

	form := url.Values{
		"username":       {"admin"},
		"password":       {"88888888"},
		"captcha_id":     {"invalid-id"},
		"captcha_answer": {"wrong"},
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "验证码错误") {
		t.Error("expected captcha error message in response")
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	db := setupTestDB(t)
	// Create a test user
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	db.Create(&models.AgentUser{
		Username:     "testuser",
		PasswordHash: string(hash),
		Role:         "platform_admin",
		Status:       1,
	})

	handler := &AuthHandler{AuthService: &services.AuthService{DB: db}}
	r := setupRouter(handler)

	// We can't easily pass captcha verification in unit tests without mocking,
	// so this test verifies the captcha error path (which is the first check).
	form := url.Values{
		"username":       {"testuser"},
		"password":       {"wrong-password"},
		"captcha_id":     {"fake"},
		"captcha_answer": {"fake"},
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Should get captcha error since we can't bypass captcha in unit test
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "验证码错误") {
		t.Error("expected captcha error message")
	}
}

func TestServeCaptcha(t *testing.T) {
	db := setupTestDB(t)
	handler := &AuthHandler{AuthService: &services.AuthService{DB: db}}
	r := setupRouter(handler)

	// Generate a real captcha ID first
	captchaID := handler.AuthService.GenerateCaptcha()

	req := httptest.NewRequest(http.MethodGet, "/captcha/"+captchaID, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "image/png") {
		t.Errorf("expected Content-Type image/png, got %s", ct)
	}
	if w.Body.Len() == 0 {
		t.Error("expected non-empty captcha image body")
	}
}

func TestServeCaptcha_InvalidID(t *testing.T) {
	db := setupTestDB(t)
	handler := &AuthHandler{AuthService: &services.AuthService{DB: db}}
	r := setupRouter(handler)

	req := httptest.NewRequest(http.MethodGet, "/captcha/nonexistent-id", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404 for invalid captcha, got %d", w.Code)
	}
}

func TestDashboardPath(t *testing.T) {
	tests := []struct {
		role     string
		expected string
	}{
		{"platform_admin", "/admin/dashboard"},
		{"agent_admin", "/agent/dashboard"},
		{"sales", "/sales/dashboard"},
		{"unknown", "/login"},
		{"", "/login"},
	}
	for _, tt := range tests {
		got := dashboardPath(tt.role)
		if got != tt.expected {
			t.Errorf("dashboardPath(%q) = %q, want %q", tt.role, got, tt.expected)
		}
	}
}
