package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func setupRoleRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return gin.New()
}

// setRole is a helper middleware that injects user_role into gin.Context
func setRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user_role", role)
		c.Next()
	}
}

func TestRoleRequired_AllowedRole(t *testing.T) {
	r := setupRoleRouter()
	r.GET("/admin", setRole("platform_admin"), RoleRequired("platform_admin"), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/admin", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestRoleRequired_MultipleAllowedRoles(t *testing.T) {
	r := setupRoleRouter()
	r.GET("/shared", setRole("agent_admin"), RoleRequired("platform_admin", "agent_admin"), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/shared", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestRoleRequired_DeniedRole(t *testing.T) {
	r := setupRoleRouter()
	r.GET("/admin", setRole("sales"), RoleRequired("platform_admin"), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/admin", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, w.Code)
	}

	var resp map[string]string
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["error"] != "无权访问" {
		t.Errorf("expected error '无权访问', got '%s'", resp["error"])
	}
}

func TestRoleRequired_NoRoleInContext(t *testing.T) {
	r := setupRoleRouter()
	// No setRole middleware — user_role is not set
	r.GET("/admin", RoleRequired("platform_admin"), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/admin", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, w.Code)
	}

	var resp map[string]string
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["error"] != "无权访问" {
		t.Errorf("expected error '无权访问', got '%s'", resp["error"])
	}
}

func TestRoleRequired_InvalidRoleType(t *testing.T) {
	r := setupRoleRouter()
	r.GET("/admin", func(c *gin.Context) {
		c.Set("user_role", 123) // wrong type
		c.Next()
	}, RoleRequired("platform_admin"), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/admin", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, w.Code)
	}
}
