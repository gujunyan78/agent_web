package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// RoleRequired 验证用户角色是否在允许列表中
// 需要在 AuthRequired 中间件之后使用，依赖 gin.Context 中的 "user_role" 值
func RoleRequired(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("user_role")
		if !exists {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "无权访问"})
			return
		}

		role, ok := userRole.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "无权访问"})
			return
		}

		for _, allowed := range roles {
			if role == allowed {
				c.Next()
				return
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "无权访问"})
	}
}
