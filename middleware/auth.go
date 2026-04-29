package middleware

import (
	"net/http"

	"agent_web/models"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AuthRequired 验证用户已登录，从 Session 读取 user_id，查询数据库获取用户信息并注入 gin.Context
func AuthRequired(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := sessions.Default(c)

		// 从 Session 读取 user_id
		userIDVal := session.Get("user_id")
		if userIDVal == nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		userID, ok := userIDVal.(uint)
		if !ok || userID == 0 {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		// 查询数据库获取用户信息
		var user models.AgentUser
		if err := db.First(&user, userID).Error; err != nil {
			// 用户不存在或查询出错，清除 Session 并重定向
			session.Clear()
			_ = session.Save()
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		// 注入用户信息到 gin.Context
		c.Set("user", &user)
		c.Set("user_id", user.ID)
		c.Set("user_role", user.Role)

		// 如果用户关联了代理商，加载 Agent 并设置 domain
		if user.AgentID != nil && *user.AgentID != 0 {
			var agent models.Agent
			if err := db.First(&agent, *user.AgentID).Error; err == nil {
				c.Set("domain", agent.Domain)
			}
		}

		c.Next()
	}
}
