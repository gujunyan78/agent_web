# 实施计划：代理商业绩管理平台

## 概述

基于 Go + Gin + GORM + Go HTML 模板 + ECharts 的代理商业绩管理平台实施计划。按照配置→模型→认证→中间件→服务层→控制器→模板→静态资源的顺序逐步构建，每一步都在前一步基础上递增。使用 `pgregory.net/rapid` 进行属性测试。

## Tasks

- [x] 1. 项目初始化与配置模块
  - [x] 1.1 初始化 Go 模块依赖并创建配置模块
    - 执行 `go get` 安装 gin、gorm、mysql driver、sessions、captcha、bcrypt、rapid 等依赖
    - 创建 `config/config.go`，定义 `Config` 结构体（db_host, db_port, db_user, db_password, db_name, session_secret）
    - 实现 `LoadConfig(path string) (*Config, error)` 从 config.json 读取配置
    - 创建示例 `config.json` 文件
    - _Requirements: 1.1_

  - [x] 1.2 创建 main.go 入口框架
    - 加载配置、初始化 GORM 数据库连接
    - 仅对平台表（agent_ 前缀）执行 AutoMigrate，外部只读表不执行
    - 配置 Gin 引擎、Session 中间件、Recovery 中间件
    - 监听端口 3500
    - _Requirements: 1.1, 1.3, 1.4, 1.5_

- [x] 2. 数据模型定义
  - [x] 2.1 创建平台表模型 `models/platform.go`
    - 定义 `Agent` 结构体（agent_agents 表），包含 id, name, domain(unique), status, created_at, updated_at
    - 定义 `AgentUser` 结构体（agent_users 表），包含 id, agent_id, username(unique), password_hash, role, channel_id, status, must_change_pwd, created_at, updated_at
    - 实现 `TableName()` 方法返回 agent_ 前缀表名
    - _Requirements: 19.1, 19.2, 1.4_

  - [x] 2.2 创建外部只读表模型 `models/external.go`
    - 定义 `User` 结构体（users 表），包含 id, username, display_name, domain, channel, quota, used_quota, deleted_at
    - 定义 `TopUp` 结构体（top_ups 表），包含 id, user_id, amount, complete_time
    - 定义 `QuotaData` 结构体（quota_data 表），包含 id, user_id, quota, created_at
    - 定义 `Log` 结构体（logs 表），包含所有字段（id, user_id, created_at, type, content, username, token_name, model_name, quota, prompt_tokens, completion_tokens, use_time, is_stream, channel_id, channel_name, token_id, group, ip, request_id, other）
    - _Requirements: 19.3, 19.4, 19.5, 19.6, 19.7_

  - [x] 2.3 创建视图对象与额度换算函数 `models/vo.go`
    - 定义 `QuotaDivisor` 常量 = 500000
    - 实现 `ConvertQuota(quota int64) float64` 函数
    - 定义 `CustomerVO`, `DashboardStatsVO`, `TrendDataVO`, `SalesPerformanceVO`, `CustomerDetailVO`, `TopUpVO`, `QuotaDataVO`, `LogVO` 等视图对象
    - 定义 `DataScope` 结构体（Role, AgentID, Domain, ChannelID）
    - _Requirements: 8.1, 8.2, 8.3_

  - [ ]* 2.4 属性测试：额度换算数学不变量
    - **Property 2: 额度换算数学不变量**
    - 验证 ConvertQuota(q) == float64(q) / 500000.0
    - 验证线性性：ConvertQuota(a - b) == ConvertQuota(a) - ConvertQuota(b)
    - **Validates: Requirements 8.1, 8.2**

  - [ ]* 2.5 属性测试：密码哈希 Round-Trip
    - **Property 1: 密码哈希 Round-Trip**
    - 验证任意非空密码经 bcrypt 哈希后，CompareHashAndPassword 返回 nil
    - **Validates: Requirements 3.3**

- [x] 3. 认证服务
  - [x] 3.1 实现认证服务 `services/auth_service.go`
    - 实现 `AuthService` 结构体，持有 `*gorm.DB`
    - 实现 `GenerateCaptcha() string` 生成验证码 ID
    - 实现 `VerifyCaptcha(captchaID, answer string) bool` 校验验证码
    - 实现 `Login(username, password, captchaID, captchaAnswer string) (*AgentUser, error)` 登录逻辑：先校验验证码→再校验用户名密码→检查账户状态
    - 实现 `ChangePassword(userID uint, oldPassword, newPassword string) error` 修改密码
    - 实现 `EnsureDefaultAdmin()` 检查并创建默认 admin 账户（密码 88888888）
    - _Requirements: 1.2, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 2.7, 3.1, 3.2, 3.3_

  - [ ]* 3.2 单元测试：认证服务
    - 测试验证码生成与校验
    - 测试登录各分支：验证码错误、密码错误、账户禁用、成功登录、首次登录强制改密
    - 测试修改密码：旧密码错误、成功修改
    - _Requirements: 2.1-2.7, 3.1-3.3_

- [x] 4. 中间件
  - [x] 4.1 实现认证中间件 `middleware/auth.go`
    - 实现 `AuthRequired()` 中间件：从 Session 读取 user_id，查询数据库获取用户信息，注入 gin.Context
    - 未认证用户重定向到 /login
    - _Requirements: 4.1_

  - [x] 4.2 实现角色权限中间件 `middleware/role.go`
    - 实现 `RoleRequired(roles ...string)` 中间件：检查当前用户 role 是否在允许列表中
    - 不匹配返回 403 "无权访问"
    - _Requirements: 4.1, 4.5_

- [x] 5. Checkpoint - 确保基础模块正常
  - 确保所有测试通过，ask the user if questions arise.

- [x] 6. 数据服务
  - [x] 6.1 实现数据服务核心 `services/data_service.go`
    - 实现 `DataService` 结构体，持有 `*gorm.DB`
    - 实现 `applyDataScope(query *gorm.DB, scope DataScope) *gorm.DB` 内部方法，根据角色应用数据隔离过滤（platform_admin 不过滤，agent_admin 按 domain 过滤，sales 按 domain + channel 过滤）
    - 所有客户查询过滤 deleted_at IS NULL
    - _Requirements: 4.2, 4.3, 4.4, 9.5_

  - [ ]* 6.2 属性测试：Sales 数据隔离
    - **Property 3: Sales 数据隔离**
    - 验证 Sales 查询返回的所有客户 domain 等于所属代理商 domain，channel 等于 Sales 的 channel_id
    - **Validates: Requirements 4.2, 16.1**

  - [ ]* 6.3 属性测试：Agent_Admin 数据隔离
    - **Property 4: Agent_Admin 数据隔离**
    - 验证 Agent_Admin 查询返回的所有客户 domain 等于所属代理商 domain
    - **Validates: Requirements 4.3, 14.1**

  - [ ]* 6.4 属性测试：软删除过滤
    - **Property 7: 软删除过滤**
    - 验证查询结果中不包含 deleted_at 非 NULL 的记录
    - **Validates: Requirements 9.5**

  - [x] 6.5 实现客户查询方法
    - 实现 `GetCustomers(scope DataScope, search string, page, pageSize int) ([]CustomerVO, int64, error)`
    - 支持按用户名或显示名称模糊搜索
    - 分页查询，默认每页 20 条，按时间倒序
    - _Requirements: 9.4, 11.1, 14.1, 16.1, 16.2_

  - [ ]* 6.6 属性测试：分页结果不变量
    - **Property 5: 分页结果不变量**
    - 验证结果数量 ≤ pageSize，结果按时间倒序，总数等于满足条件的记录总数
    - **Validates: Requirements 5.3, 6.5, 9.4, 11.1.2, 14.1.2, 16.1.2**

  - [ ]* 6.7 属性测试：模糊搜索结果包含关键词
    - **Property 6: 模糊搜索结果包含关键词**
    - 验证搜索返回的每条记录的用户名或显示名称包含搜索关键词（不区分大小写）
    - **Validates: Requirements 5.4, 11.1, 16.2**

  - [x] 6.8 实现客户详情与关联数据查询
    - 实现 `GetCustomerDetail(scope, customerID)` 获取客户详情（含余额换算）
    - 实现 `GetCustomerTopUps(scope, customerID, page, pageSize)` 获取充值记录（分页）
    - 实现 `GetCustomerQuotaData(scope, customerID, page, pageSize)` 获取消费记录（分页，金额换算）
    - 实现 `GetCustomerLogs(scope, customerID, page, pageSize)` 获取使用明细（分页，金额换算）
    - _Requirements: 11.2, 11.1.1, 11.1.2, 14.2, 14.1.1, 14.1.2, 16.3, 16.1.1, 16.1.2, 19.5, 19.6, 19.7_

  - [x] 6.9 实现仪表盘统计与趋势数据
    - 实现 `GetDashboardStats(scope, startTime, endTime)` 获取指标卡片数据（代理商数、销售数、客户数、充值总额、消费总额）
    - 实现 `GetTrendData(scope, startTime, endTime)` 获取趋势数据（按日聚合充值、消费、新增客户）
    - 时间过滤：充值用 complete_time，消费用 created_at，新增客户用首次充值时间
    - _Requirements: 9.1, 9.2, 9.3, 10.1, 10.2, 10.3, 10.4, 12.1, 12.2, 12.3, 15.1, 15.2, 15.3_

  - [x] 6.10 实现新增客户时间与销售业绩查询
    - 实现 `GetNewCustomerTime(userID uint) (*time.Time, error)` 获取客户首次充值时间
    - 实现 `GetSalesPerformance(scope, startTime, endTime)` 获取销售业绩汇总
    - _Requirements: 9.3, 13.1, 13.2_

  - [ ]* 6.11 属性测试：新增客户时间为最早充值时间
    - **Property 8: 新增客户时间为最早充值时间**
    - 验证 GetNewCustomerTime 返回的时间等于该客户所有充值记录中 complete_time 的最小值
    - **Validates: Requirements 9.3**

- [x] 7. 导出服务
  - [x] 7.1 实现导出服务 `services/export_service.go`
    - 实现 `ExportService` 结构体，持有 `*DataService`
    - 所有导出方法先写入 UTF-8 BOM（0xEF, 0xBB, 0xBF）
    - 实现 `ExportCustomers(w, scope, search)` 导出客户列表
    - 实现 `ExportTopUps(w, scope, customerID)` 导出充值记录
    - 实现 `ExportQuotaData(w, scope, customerID)` 导出消费记录（金额换算）
    - 实现 `ExportLogs(w, scope, customerID)` 导出使用明细（金额换算）
    - 实现 `ExportSalesPerformance(w, scope, startTime, endTime)` 导出销售业绩
    - _Requirements: 17.1, 17.2, 17.3, 17.4_

  - [ ]* 7.2 属性测试：CSV 导出 BOM 头不变量
    - **Property 9: CSV 导出 BOM 头不变量**
    - 验证任意数据集（含空集）导出的 CSV 前三字节为 0xEF, 0xBB, 0xBF
    - **Validates: Requirements 17.1**

  - [ ]* 7.3 属性测试：导出数据与查询数据一致性
    - **Property 10: 导出数据与查询数据一致性**
    - 验证导出的数据行数和内容与 DataService 查询结果一致，金额换算规则一致
    - **Validates: Requirements 17.3, 17.4**

- [x] 8. Checkpoint - 确保服务层正常
  - 确保所有测试通过，ask the user if questions arise.

- [x] 9. 认证控制器与路由
  - [x] 9.1 实现认证控制器 `handlers/auth.go`
    - 实现 `AuthHandler` 结构体，持有 `*AuthService`
    - 实现 `LoginPage(c *gin.Context)` 渲染登录页面
    - 实现 `Login(c *gin.Context)` 处理登录提交：校验验证码→校验凭证→创建 Session→根据角色跳转
    - 实现 `ServeCaptcha(c *gin.Context)` 返回验证码图片
    - 实现 `Logout(c *gin.Context)` 清除 Session 并重定向到登录页
    - 实现 `ChangePassword(c *gin.Context)` GET 渲染修改密码页面，POST 处理密码修改
    - _Requirements: 2.1-2.7, 3.1-3.3, 20.1-20.3_

  - [x] 9.2 注册认证相关路由
    - 在 main.go 中注册 GET/POST /login, GET /captcha/:id, GET /logout, GET/POST /change-password 路由
    - /logout 和 /change-password 需要 AuthRequired 中间件
    - _Requirements: 2.1, 2.7_

- [x] 10. 平台管理员控制器与路由
  - [x] 10.1 实现平台管理员控制器 `handlers/admin.go`
    - 实现 `AdminHandler` 结构体，持有 `*DataService`, `*ExportService`
    - 实现代理商管理：AgentList（分页+搜索）、CreateAgent（创建+唯一性校验）、ToggleAgent（启用/禁用）
    - 实现用户管理：UserList（分页）、CreateUser（创建+角色校验+唯一性校验）、ToggleUser（启用/禁用）
    - 实现仪表盘：Dashboard（渲染页面）、DashboardData（返回 JSON 统计+趋势数据）
    - 实现客户查询：CustomerList（分页+搜索）、CustomerDetail（详情+充值+消费+使用明细）、CustomerLogs（使用明细分页）
    - 实现导出：Export（根据 type 参数调用对应导出方法）
    - _Requirements: 5.1-5.5, 6.1-6.6, 10.1-10.4, 11.1-11.3, 11.1.1-11.1.3_

  - [x] 10.2 注册平台管理员路由组
    - 在 main.go 中注册 /admin/* 路由组，应用 AuthRequired + RoleRequired("platform_admin") 中间件
    - _Requirements: 4.1_

- [x] 11. 代理商管理员控制器与路由
  - [x] 11.1 实现代理商管理员控制器 `handlers/agent.go`
    - 实现 `AgentHandler` 结构体，持有 `*DataService`, `*ExportService`
    - 实现销售管理：SalesList（分页，仅同 agent_id）、CreateSales（创建+唯一性校验+自动关联 agent_id）、ToggleSales（启用/禁用，仅同 agent_id）
    - 实现仪表盘：Dashboard（渲染页面）、DashboardData（返回 JSON，本代理商范围）
    - 实现销售业绩汇总：Performance（按销售维度汇总+时间筛选）
    - 实现客户查询：CustomerList（分页+搜索，本代理商范围）、CustomerDetail、CustomerLogs
    - 实现导出：Export（根据 type 参数调用对应导出方法）
    - _Requirements: 7.1-7.5, 12.1-12.3, 13.1-13.3, 14.1-14.3, 14.1.1-14.1.3_

  - [x] 11.2 注册代理商管理员路由组
    - 在 main.go 中注册 /agent/* 路由组，应用 AuthRequired + RoleRequired("agent_admin") 中间件
    - _Requirements: 4.1_

- [x] 12. 销售控制器与路由
  - [x] 12.1 实现销售控制器 `handlers/sales.go`
    - 实现 `SalesHandler` 结构体，持有 `*DataService`
    - 实现仪表盘：Dashboard（渲染页面）、DashboardData（返回 JSON，该销售名下范围）
    - 实现客户列表：CustomerList（分页+搜索，该销售 channel_id + domain 范围）、CustomerDetail、CustomerLogs
    - _Requirements: 15.1-15.3, 16.1-16.3, 16.1.1-16.1.2_

  - [x] 12.2 注册销售路由组
    - 在 main.go 中注册 /sales/* 路由组，应用 AuthRequired + RoleRequired("sales") 中间件
    - _Requirements: 4.1_

- [x] 13. Checkpoint - 确保控制器与路由正常
  - 确保所有测试通过，ask the user if questions arise.

- [x] 14. 前端模板
  - [x] 14.1 创建基础布局模板 `templates/layout.html`
    - 左侧可折叠菜单栏 + 右侧内容区布局
    - 根据用户 role 动态生成菜单项
    - 响应式设计：屏幕宽度 < 768px 时菜单转为抽屉式
    - 引入 ECharts CDN
    - _Requirements: 18.1, 18.2, 18.3, 18.4, 18.5_

  - [ ]* 14.2 属性测试：角色菜单生成正确性
    - **Property 11: 角色菜单生成正确性**
    - 验证每个角色生成的菜单项是该角色允许菜单项的子集，不包含其他角色独有菜单项
    - **Validates: Requirements 18.2**

  - [x] 14.3 创建登录与密码修改页面模板
    - 创建 `templates/login.html`：居中卡片式布局，用户名/密码/验证码输入框，点击验证码图片刷新
    - 创建 `templates/change_password.html`：当前密码 + 新密码表单
    - _Requirements: 20.1, 20.2, 20.3_

  - [x] 14.4 创建平台管理员页面模板
    - 创建 `templates/admin/dashboard.html`：指标卡片 + 时间筛选 + 代理商筛选 + ECharts 趋势图
    - 创建 `templates/admin/agents.html`：代理商列表 + 搜索 + 创建表单 + 启用/禁用操作
    - 创建 `templates/admin/users.html`：用户列表 + 创建表单（角色选择、代理商关联、channel_id）+ 启用/禁用操作
    - 创建 `templates/admin/customers.html`：客户列表 + 搜索 + 导出按钮
    - 创建 `templates/admin/customer_detail.html`：客户详情 + 充值/消费/使用明细 Tab 切换 + 分页 + 导出
    - _Requirements: 5.1-5.5, 6.1-6.6, 10.1-10.4, 11.1-11.3, 11.1.1-11.1.3_

  - [x] 14.5 创建代理商管理员页面模板
    - 创建 `templates/agent/dashboard.html`：指标卡片 + 时间筛选 + ECharts 趋势图
    - 创建 `templates/agent/sales.html`：销售列表 + 创建表单 + 启用/禁用操作
    - 创建 `templates/agent/performance.html`：销售业绩汇总表格 + 时间筛选 + 导出按钮
    - 创建 `templates/agent/customers.html`：客户列表 + 搜索 + 导出按钮
    - 创建 `templates/agent/customer_detail.html`：客户详情 + 充值/消费/使用明细 Tab 切换 + 分页 + 导出
    - _Requirements: 7.1-7.5, 12.1-12.3, 13.1-13.3, 14.1-14.3, 14.1.1-14.1.3_

  - [x] 14.6 创建销售页面模板
    - 创建 `templates/sales/dashboard.html`：指标卡片 + 时间筛选 + ECharts 趋势图
    - 创建 `templates/sales/customers.html`：客户列表 + 搜索
    - 创建 `templates/sales/customer_detail.html`：客户详情 + 充值/消费/使用明细 Tab 切换 + 分页
    - _Requirements: 15.1-15.3, 16.1-16.3, 16.1.1-16.1.2_

- [x] 15. 静态资源
  - [x] 15.1 创建全局样式 `static/css/style.css`
    - 蓝色 + 灰色主色调的简洁商务风格
    - 左侧菜单栏样式（可折叠、抽屉式响应式）
    - 卡片、表格、表单、分页、按钮等通用组件样式
    - _Requirements: 18.1, 18.3, 18.4_

  - [x] 15.2 创建通用 JavaScript `static/js/app.js`
    - 菜单折叠/展开逻辑
    - 响应式抽屉菜单逻辑
    - 验证码图片点击刷新
    - 表单提交处理
    - ECharts 图表初始化与数据加载（通过 AJAX 请求 dashboard/data 接口）
    - 时间范围筛选交互
    - 分页交互
    - _Requirements: 18.1, 18.3, 18.5, 20.3_

- [x] 16. 整合与连接
  - [x] 16.1 在 main.go 中完成所有组件连接
    - 初始化所有 Service（AuthService, DataService, ExportService）
    - 初始化所有 Handler（AuthHandler, AdminHandler, AgentHandler, SalesHandler）
    - 调用 EnsureDefaultAdmin() 创建默认管理员
    - 加载模板文件、注册静态资源路由
    - 注册所有路由组及中间件
    - 确保根路径 / 重定向到 /login
    - _Requirements: 1.1-1.5, 2.7_

  - [ ]* 16.2 集成测试
    - 测试完整登录→Session→权限校验流程
    - 测试各角色访问对应路由的权限控制
    - 测试数据隔离在 HTTP 层面的正确性
    - _Requirements: 2.1-2.7, 4.1-4.5_

- [x] 17. Final Checkpoint - 确保所有测试通过
  - 确保所有测试通过，ask the user if questions arise.

## Notes

- 标记 `*` 的子任务为可选任务，可跳过以加速 MVP 交付
- 每个任务引用了具体的需求编号以确保可追溯性
- Checkpoint 任务用于阶段性验证，确保增量开发的正确性
- 属性测试使用 `pgregory.net/rapid` 库，验证设计文档中定义的正确性属性
- 单元测试和集成测试作为属性测试的补充，覆盖具体场景和边界条件
- 外部只读表（users, top_ups, quota_data, logs）不执行 AutoMigrate，仅用于 SELECT 查询
