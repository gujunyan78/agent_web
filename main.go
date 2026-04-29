package main

import (
	"html/template"
	"log"
	"net/http"

	"agent_web/config"
	"agent_web/handlers"
	"agent_web/middleware"
	"agent_web/models"
	"agent_web/services"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	// 加载配置
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		log.Fatalf("无法加载配置文件: %v", err)
	}

	// 初始化 GORM 数据库连接
	db, err := gorm.Open(mysql.Open(cfg.DSN()), &gorm.Config{})
	if err != nil {
		log.Fatalf("无法连接数据库: %v", err)
	}

	// 仅对平台表（agent_ 前缀）执行 AutoMigrate，外部只读表不执行
	if err := db.AutoMigrate(&models.Agent{}, &models.AgentUser{}); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	// 初始化服务
	authService := &services.AuthService{DB: db}

	// 创建默认管理员账户（如不存在）
	if err := authService.EnsureDefaultAdmin(); err != nil {
		log.Fatalf("创建默认管理员失败: %v", err)
	}
	dataService := &services.DataService{DB: db}
	exportService := &services.ExportService{DataService: dataService}

	// 初始化控制器
	authHandler := &handlers.AuthHandler{AuthService: authService}
	adminHandler := &handlers.AdminHandler{DB: db, AuthService: authService, DataService: dataService, ExportService: exportService}
	agentHandler := &handlers.AgentHandler{DB: db, AuthService: authService, DataService: dataService, ExportService: exportService}

	// 配置 Gin 引擎（gin.Default 包含 Logger 和 Recovery 中间件）
	r := gin.Default()

	// 注册模板函数
	r.SetFuncMap(template.FuncMap{
		"minus": func(a, b int) int { return a - b },
		"plus":  func(a, b int) int { return a + b },
		"hasMore": func(total int64, page, pageSize int) bool {
			return int64(page*pageSize) < total
		},
		"deref": func(s *string) string {
			if s == nil {
				return ""
			}
			return *s
		},
	})

	// 加载模板文件（根目录 + 子目录）
	tmpl := template.Must(template.New("").Funcs(r.FuncMap).ParseGlob("templates/*.html"))
	template.Must(tmpl.ParseGlob("templates/admin/*.html"))
	template.Must(tmpl.ParseGlob("templates/agent/*.html"))
	template.Must(tmpl.ParseGlob("templates/sales/*.html"))
	r.SetHTMLTemplate(tmpl)

	// 静态资源
	r.Static("/static", "./static")

	// 配置 Session 中间件（基于 Cookie Store）
	store := cookie.NewStore([]byte(cfg.SessionSecret))
	r.Use(sessions.Sessions("session", store))

	// 根路径重定向到登录页
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/login")
	})

	// 公开路由（无需认证）
	r.GET("/login", authHandler.LoginPage)
	r.POST("/login", authHandler.Login)
	r.GET("/captcha/:id", authHandler.ServeCaptcha)
	r.GET("/captcha/new", authHandler.NewCaptcha)

	// 需要认证的路由
	auth := r.Group("/")
	auth.Use(middleware.AuthRequired(db))
	{
		auth.GET("/logout", authHandler.Logout)
		auth.GET("/change-password", authHandler.ChangePassword)
		auth.POST("/change-password", authHandler.ChangePassword)
	}

	// 平台管理员路由组（Platform_Admin）
	admin := r.Group("/admin")
	admin.Use(middleware.AuthRequired(db), middleware.RoleRequired("platform_admin"))
	{
		admin.GET("/dashboard", adminHandler.Dashboard)
		admin.GET("/dashboard/data", adminHandler.DashboardData)
		admin.GET("/agents", adminHandler.AgentList)
		admin.POST("/agents", adminHandler.CreateAgent)
		admin.POST("/agents/:id/toggle", adminHandler.ToggleAgent)
		admin.GET("/users", adminHandler.UserList)
		admin.POST("/users", adminHandler.CreateUser)
		admin.POST("/users/:id/toggle", adminHandler.ToggleUser)
		admin.POST("/users/:id/reset-password", adminHandler.ResetUserPassword)
		admin.GET("/customers", adminHandler.CustomerList)
		admin.GET("/customers/:id", adminHandler.CustomerDetail)
		admin.GET("/customers/:id/logs", adminHandler.CustomerLogs)
		admin.GET("/export/:type", adminHandler.Export)
	}

	// 代理商管理员路由组（Agent_Admin）
	agent := r.Group("/agent")
	agent.Use(middleware.AuthRequired(db), middleware.RoleRequired("agent_admin"))
	{
		agent.GET("/dashboard", agentHandler.Dashboard)
		agent.GET("/dashboard/data", agentHandler.DashboardData)
		agent.GET("/sales", agentHandler.SalesList)
		agent.POST("/sales", agentHandler.CreateSales)
		agent.POST("/sales/:id/toggle", agentHandler.ToggleSales)
		agent.POST("/sales/:id/reset-password", agentHandler.ResetSalesPassword)
		agent.GET("/performance", agentHandler.Performance)
		agent.GET("/customers", agentHandler.CustomerList)
		agent.GET("/customers/:id", agentHandler.CustomerDetail)
		agent.GET("/customers/:id/logs", agentHandler.CustomerLogs)
		agent.GET("/export/:type", agentHandler.Export)
	}

	// 销售路由组（Sales）
	salesHandler := &handlers.SalesHandler{DataService: dataService}
	sales := r.Group("/sales")
	sales.Use(middleware.AuthRequired(db), middleware.RoleRequired("sales"))
	{
		sales.GET("/dashboard", salesHandler.Dashboard)
		sales.GET("/dashboard/data", salesHandler.DashboardData)
		sales.GET("/customers", salesHandler.CustomerList)
		sales.GET("/customers/:id", salesHandler.CustomerDetail)
		sales.GET("/customers/:id/logs", salesHandler.CustomerLogs)
	}

	// 监听端口 3500
	if err := r.Run(":3500"); err != nil {
		log.Fatalf("服务器启动失败: %v", err)
	}
}
