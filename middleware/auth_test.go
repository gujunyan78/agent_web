package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"agent_web/models"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	db.AutoMigrate(&models.Agent{}, &models.AgentUser{})
	return db
}

func setupRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	store := cookie.NewStore([]byte("test-secret"))
	r.Use(sessions.Sessions("session", store))
	return r
}

func TestAuthRequired_NoSession(t *testing.T) {
	db := setupTestDB(t)
	r := setupRouter(db)

	r.GET("/protected", AuthRequired(db), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/protected", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/login" {
		t.Errorf("expected redirect to /login, got %s", loc)
	}
}

func TestAuthRequired_InvalidUserID(t *testing.T) {
	db := setupTestDB(t)
	r := setupRouter(db)

	// Set up a route that sets an invalid session value, then a protected route
	r.GET("/set-session", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("user_id", "not-a-uint")
		session.Save()
		c.String(http.StatusOK, "set")
	})
	r.GET("/protected", AuthRequired(db), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	// First set the session
	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest("GET", "/set-session", nil)
	r.ServeHTTP(w1, req1)

	// Then try to access protected route with the session cookie
	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("GET", "/protected", nil)
	for _, cookie := range w1.Result().Cookies() {
		req2.AddCookie(cookie)
	}
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, w2.Code)
	}
}

func TestAuthRequired_UserNotFound(t *testing.T) {
	db := setupTestDB(t)
	r := setupRouter(db)

	// Set session with a user_id that doesn't exist in DB
	r.GET("/set-session", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("user_id", uint(999))
		session.Save()
		c.String(http.StatusOK, "set")
	})
	r.GET("/protected", AuthRequired(db), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest("GET", "/set-session", nil)
	r.ServeHTTP(w1, req1)

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("GET", "/protected", nil)
	for _, cookie := range w1.Result().Cookies() {
		req2.AddCookie(cookie)
	}
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, w2.Code)
	}
}

func TestAuthRequired_ValidUser(t *testing.T) {
	db := setupTestDB(t)
	r := setupRouter(db)

	// Create a test user
	user := models.AgentUser{
		Username:     "testuser",
		PasswordHash: "hash",
		Role:         "platform_admin",
		Status:       1,
	}
	db.Create(&user)

	r.GET("/set-session", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("user_id", user.ID)
		session.Save()
		c.String(http.StatusOK, "set")
	})
	r.GET("/protected", AuthRequired(db), func(c *gin.Context) {
		u, _ := c.Get("user")
		uid, _ := c.Get("user_id")
		role, _ := c.Get("user_role")
		if u == nil || uid.(uint) != user.ID || role.(string) != "platform_admin" {
			t.Error("user info not properly set in context")
		}
		c.String(http.StatusOK, "ok")
	})

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest("GET", "/set-session", nil)
	r.ServeHTTP(w1, req1)

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("GET", "/protected", nil)
	for _, cookie := range w1.Result().Cookies() {
		req2.AddCookie(cookie)
	}
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w2.Code)
	}
}

func TestAuthRequired_UserWithAgent(t *testing.T) {
	db := setupTestDB(t)
	r := setupRouter(db)

	// Create agent and user
	agent := models.Agent{Name: "Test Agent", Domain: "test.com", Status: 1}
	db.Create(&agent)

	agentID := agent.ID
	user := models.AgentUser{
		AgentID:      &agentID,
		Username:     "agentuser",
		PasswordHash: "hash",
		Role:         "agent_admin",
		Status:       1,
	}
	db.Create(&user)

	r.GET("/set-session", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("user_id", user.ID)
		session.Save()
		c.String(http.StatusOK, "set")
	})
	r.GET("/protected", AuthRequired(db), func(c *gin.Context) {
		domain, exists := c.Get("domain")
		if !exists || domain.(string) != "test.com" {
			t.Errorf("expected domain 'test.com', got %v (exists=%v)", domain, exists)
		}
		c.String(http.StatusOK, "ok")
	})

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest("GET", "/set-session", nil)
	r.ServeHTTP(w1, req1)

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("GET", "/protected", nil)
	for _, cookie := range w1.Result().Cookies() {
		req2.AddCookie(cookie)
	}
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w2.Code)
	}
}
