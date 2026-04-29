package handlers

import (
	"net/http"
	"strings"

	"agent_web/services"

	"github.com/dchest/captcha"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// AuthHandler 认证控制器，处理登录、登出、验证码、修改密码
type AuthHandler struct {
	AuthService *services.AuthService
}

// LoginPage 渲染登录页面（GET /login）
func (h *AuthHandler) LoginPage(c *gin.Context) {
	captchaID := h.AuthService.GenerateCaptcha()
	c.HTML(http.StatusOK, "login.html", gin.H{
		"captchaID": captchaID,
	})
}

// Login 处理登录提交（POST /login）
func (h *AuthHandler) Login(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	captchaID := c.PostForm("captcha_id")
	captchaAnswer := c.PostForm("captcha_answer")

	user, err := h.AuthService.Login(username, password, captchaID, captchaAnswer)
	if err != nil {
		// 登录失败：重新生成验证码并渲染登录页
		newCaptchaID := h.AuthService.GenerateCaptcha()
		c.HTML(http.StatusOK, "login.html", gin.H{
			"error":     err.Error(),
			"captchaID": newCaptchaID,
			"username":  username,
		})
		return
	}

	// 登录成功：创建 Session
	session := sessions.Default(c)
	session.Set("user_id", user.ID)
	_ = session.Save()

	// 首次登录强制修改密码
	if user.MustChangePwd == 1 {
		c.Redirect(http.StatusFound, "/change-password")
		return
	}

	// 根据角色跳转到对应首页
	c.Redirect(http.StatusFound, dashboardPath(user.Role))
}

// ServeCaptcha 返回验证码图片（GET /captcha/:id）
func (h *AuthHandler) ServeCaptcha(c *gin.Context) {
	id := c.Param("id")
	// 去除 .png 后缀（模板中请求 /captcha/xxx.png）
	id = strings.TrimSuffix(id, ".png")
	c.Header("Content-Type", "image/png")
	if err := captcha.WriteImage(c.Writer, id, captcha.StdWidth, captcha.StdHeight); err != nil {
		c.Status(http.StatusNotFound)
	}
}

// NewCaptcha 生成新的验证码并返回验证码ID（GET /captcha/new）
func (h *AuthHandler) NewCaptcha(c *gin.Context) {
	captchaID := h.AuthService.GenerateCaptcha()
	c.String(http.StatusOK, captchaID)
}

// Logout 清除 Session 并重定向到登录页（GET /logout）
func (h *AuthHandler) Logout(c *gin.Context) {
	session := sessions.Default(c)
	session.Clear()
	_ = session.Save()
	c.Redirect(http.StatusFound, "/login")
}

// ChangePassword 修改密码（GET 渲染页面，POST 处理修改）
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	// 从 context 获取当前用户角色（AuthRequired 中间件已注入）
	role, _ := c.Get("user_role")
	roleStr, _ := role.(string)

	if c.Request.Method == http.MethodGet {
		c.HTML(http.StatusOK, "change_password.html", gin.H{
			"role": roleStr,
		})
		return
	}

	// POST: 处理密码修改
	oldPassword := c.PostForm("old_password")
	newPassword := c.PostForm("new_password")

	userID, _ := c.Get("user_id")
	uid, ok := userID.(uint)
	if !ok || uid == 0 {
		c.Redirect(http.StatusFound, "/login")
		return
	}

	if err := h.AuthService.ChangePassword(uid, oldPassword, newPassword); err != nil {
		c.HTML(http.StatusOK, "change_password.html", gin.H{
			"role":  roleStr,
			"error": err.Error(),
		})
		return
	}

	c.Redirect(http.StatusFound, dashboardPath(roleStr))
}

// dashboardPath 根据角色返回对应的仪表盘路径
func dashboardPath(role string) string {
	switch role {
	case "platform_admin":
		return "/admin/dashboard"
	case "agent_admin":
		return "/agent/dashboard"
	case "sales":
		return "/sales/dashboard"
	default:
		return "/login"
	}
}
