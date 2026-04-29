# 技术设计文档：代理商业绩管理平台

## 概述

本设计文档描述代理商业绩管理平台的技术架构和实现方案。该平台是一个基于 Go + Gin 的 Web 应用，采用服务端渲染（Go HTML 模板）+ ECharts 前端图表的技术方案，支持多角色（Platform_Admin、Agent_Admin、Sales）的数据隔离和业绩管理。

平台自身维护代理商和用户账户数据（agent_ 前缀表），同时只读查询外部系统的客户、充值、消费和使用明细数据（users、top_ups、quota_data、logs 表）。

### 技术选型

| 组件 | 技术方案 | 说明 |
|------|---------|------|
| Web 框架 | Gin v1.x | 高性能 Go HTTP 框架 |
| ORM | GORM v2 | Go ORM，支持 MySQL |
| 数据库 | MySQL | 平台表 + 外部只读表共享同一数据库 |
| 前端渲染 | Go html/template | 服务端模板渲染，轻量无需构建工具 |
| 图表 | ECharts (CDN) | 仪表盘趋势图渲染 |
| 验证码 | dchest/captcha | Go 图片验证码生成与校验 |
| 会话管理 | gin-contrib/sessions + cookie store | 基于 Cookie 的 Session 管理 |
| 密码哈希 | golang.org/x/crypto/bcrypt | 安全密码存储 |
| CSV 导出 | encoding/csv (标准库) | UTF-8 BOM 编码 CSV 生成 |
| 配置管理 | encoding/json (标准库) | 读取 config.json |

### 关键设计决策

1. **服务端渲染 vs SPA**：选择 Go 模板渲染，避免引入前端构建工具链，降低部署复杂度。ECharts 通过 CDN 引入，仅在仪表盘页面使用。
2. **单数据库连接**：平台表和外部只读表在同一 MySQL 实例中，使用同一个 GORM 连接。通过代码约束确保外部表只执行 SELECT。
3. **Session 认证**：使用 Cookie-based Session 而非 JWT，适合服务端渲染的传统 Web 应用场景。
4. **金额换算在服务层**：所有 quota 到金额的换算（÷500,000）在 Go 服务层完成，前端直接展示换算后的值。

## 架构

### 整体架构

```
┌─────────────────────────────────────────────────┐
│                   浏览器 (Browser)                │
│  ┌──────────┐  ┌──────────┐  ┌───────────────┐  │
│  │ HTML 页面 │  │ ECharts  │  │ CSS/JS 静态资源│  │
│  └──────────┘  └──────────┘  └───────────────┘  │
└─────────────────────┬───────────────────────────┘
                      │ HTTP (Port 3500)
┌─────────────────────▼───────────────────────────┐
│                 Gin Web Server                    │
│  ┌──────────────────────────────────────────┐    │
│  │              中间件层 (Middleware)         │    │
│  │  Session │ Auth │ RoleCheck │ Recovery    │    │
│  └──────────────────────────────────────────┘    │
│  ┌──────────────────────────────────────────┐    │
│  │              路由层 (Router)               │    │
│  │  /login │ /admin/* │ /agent/* │ /sales/* │    │
│  └──────────────────────────────────────────┘    │
│  ┌──────────────────────────────────────────┐    │
│  │             控制器层 (Handler)             │    │
│  │  AuthHandler │ AdminHandler │ ...         │    │
│  └──────────────────────────────────────────┘    │
│  ┌──────────────────────────────────────────┐    │
│  │              服务层 (Service)              │    │
│  │  AuthService │ DataService │ ExportService│    │
│  └──────────────────────────────────────────┘    │
│  ┌──────────────────────────────────────────┐    │
│  │              数据层 (Repository)           │    │
│  │         GORM Models & Queries             │    │
│  └──────────────────────────────────────────┘    │
└─────────────────────┬───────────────────────────┘
                      │
┌─────────────────────▼───────────────────────────┐
│                   MySQL                          │
│  ┌─────────────────┐  ┌──────────────────────┐  │
│  │ 平台表 (读写)    │  │ 外部表 (只读)         │  │
│  │ agent_agents    │  │ users                │  │
│  │ agent_users     │  │ top_ups              │  │
│  │                 │  │ quota_data           │  │
│  │                 │  │ logs                 │  │
│  └─────────────────┘  └──────────────────────┘  │
└─────────────────────────────────────────────────┘
```

### 请求处理流程

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant M as 中间件
    participant H as Handler
    participant S as Service
    participant DB as MySQL

    B->>M: HTTP 请求
    M->>M: Session 校验
    M->>M: 角色权限校验
    alt 未认证或无权限
        M-->>B: 302 重定向登录 / 403
    else 通过校验
        M->>H: 转发请求
        H->>S: 调用服务方法
        S->>DB: 执行查询
        DB-->>S: 返回数据
        S->>S: 金额换算/数据处理
        S-->>H: 返回处理结果
        H-->>B: 渲染模板/返回 JSON
    end
```

## 组件与接口

### 项目目录结构

```
agent_web/
├── main.go                  # 入口：加载配置、初始化DB、启动服务器
├── config.json              # 数据库连接配置
├── config/
│   └── config.go            # 配置结构体与加载逻辑
├── models/
│   ├── platform.go          # 平台表模型：Agent, AgentUser
│   └── external.go          # 外部只读表模型：User, TopUp, QuotaData, Log
├── middleware/
│   ├── auth.go              # Session 认证中间件
│   └── role.go              # 角色权限校验中间件
├── handlers/
│   ├── auth.go              # 登录、登出、修改密码
│   ├── admin.go             # 平台管理员：代理商管理、用户管理、仪表盘、客户查询
│   ├── agent.go             # 代理商管理员：销售管理、仪表盘、客户查询、业绩汇总
│   ├── sales.go             # 销售：仪表盘、客户列表
│   └── export.go            # CSV 导出
├── services/
│   ├── auth_service.go      # 认证服务：登录、验证码、密码管理
│   ├── data_service.go      # 数据服务：客户查询、统计、仪表盘数据
│   └── export_service.go    # 导出服务：CSV 生成
├── templates/
│   ├── layout.html          # 基础布局（菜单栏 + 内容区）
│   ├── login.html           # 登录页
│   ├── change_password.html # 修改密码页
│   ├── admin/               # 平台管理员页面模板
│   ├── agent/               # 代理商管理员页面模板
│   └── sales/               # 销售页面模板
└── static/
    ├── css/
    │   └── style.css         # 全局样式
    └── js/
        └── app.js            # 通用 JS（表单提交、图表初始化等）
```

### 核心接口定义

#### 配置文件 (config.json)

```json
{
  "db_host": "127.0.0.1",
  "db_port": 3306,
  "db_user": "root",
  "db_password": "",
  "db_name": "mydb",
  "session_secret": "change-me-in-production"
}
```

#### HTTP 路由

| 方法 | 路径 | Handler | 角色 | 说明 |
|------|------|---------|------|------|
| GET | /login | AuthHandler.LoginPage | 公开 | 登录页面 |
| POST | /login | AuthHandler.Login | 公开 | 登录提交 |
| GET | /captcha/:id | AuthHandler.ServeCaptcha | 公开 | 验证码图片 |
| GET | /logout | AuthHandler.Logout | 已登录 | 登出 |
| GET/POST | /change-password | AuthHandler.ChangePassword | 已登录 | 修改密码 |
| GET | /admin/dashboard | AdminHandler.Dashboard | Platform_Admin | 平台仪表盘 |
| GET | /admin/dashboard/data | AdminHandler.DashboardData | Platform_Admin | 仪表盘数据 API |
| GET | /admin/agents | AdminHandler.AgentList | Platform_Admin | 代理商列表 |
| POST | /admin/agents | AdminHandler.CreateAgent | Platform_Admin | 创建代理商 |
| POST | /admin/agents/:id/toggle | AdminHandler.ToggleAgent | Platform_Admin | 启用/禁用代理商 |
| GET | /admin/users | AdminHandler.UserList | Platform_Admin | 用户列表 |
| POST | /admin/users | AdminHandler.CreateUser | Platform_Admin | 创建用户 |
| POST | /admin/users/:id/toggle | AdminHandler.ToggleUser | Platform_Admin | 启用/禁用用户 |
| GET | /admin/customers | AdminHandler.CustomerList | Platform_Admin | 客户列表 |
| GET | /admin/customers/:id | AdminHandler.CustomerDetail | Platform_Admin | 客户详情 |
| GET | /admin/customers/:id/logs | AdminHandler.CustomerLogs | Platform_Admin | 客户使用明细 |
| GET | /admin/export/:type | AdminHandler.Export | Platform_Admin | 数据导出 |
| GET | /agent/dashboard | AgentHandler.Dashboard | Agent_Admin | 代理商仪表盘 |
| GET | /agent/dashboard/data | AgentHandler.DashboardData | Agent_Admin | 仪表盘数据 API |
| GET | /agent/sales | AgentHandler.SalesList | Agent_Admin | 销售列表 |
| POST | /agent/sales | AgentHandler.CreateSales | Agent_Admin | 创建销售 |
| POST | /agent/sales/:id/toggle | AgentHandler.ToggleSales | Agent_Admin | 启用/禁用销售 |
| GET | /agent/performance | AgentHandler.Performance | Agent_Admin | 销售业绩汇总 |
| GET | /agent/customers | AgentHandler.CustomerList | Agent_Admin | 客户列表 |
| GET | /agent/customers/:id | AgentHandler.CustomerDetail | Agent_Admin | 客户详情 |
| GET | /agent/customers/:id/logs | AgentHandler.CustomerLogs | Agent_Admin | 客户使用明细 |
| GET | /agent/export/:type | AgentHandler.Export | Agent_Admin | 数据导出 |
| GET | /sales/dashboard | SalesHandler.Dashboard | Sales | 销售仪表盘 |
| GET | /sales/dashboard/data | SalesHandler.DashboardData | Sales | 仪表盘数据 API |
| GET | /sales/customers | SalesHandler.CustomerList | Sales | 客户列表 |
| GET | /sales/customers/:id | SalesHandler.CustomerDetail | Sales | 客户详情 |
| GET | /sales/customers/:id/logs | SalesHandler.CustomerLogs | Sales | 客户使用明细 |

#### 服务层接口

```go
// AuthService 认证服务
type AuthService struct {
    db *gorm.DB
}

func (s *AuthService) GenerateCaptcha() (captchaID string)
func (s *AuthService) VerifyCaptcha(captchaID, answer string) bool
func (s *AuthService) Login(username, password, captchaID, captchaAnswer string) (*AgentUser, error)
func (s *AuthService) ChangePassword(userID uint, oldPassword, newPassword string) error
func (s *AuthService) EnsureDefaultAdmin() error

// DataService 数据服务
type DataService struct {
    db *gorm.DB
}

// 数据隔离查询参数
type DataScope struct {
    Role      string // platform_admin / agent_admin / sales
    AgentID   uint   // 代理商 ID（agent_admin/sales 使用）
    Domain    string // 代理商域名
    ChannelID string // 渠道 ID（sales 使用）
}

func (s *DataService) GetCustomers(scope DataScope, search string, page, pageSize int) ([]CustomerVO, int64, error)
func (s *DataService) GetCustomerDetail(scope DataScope, customerID uint) (*CustomerDetailVO, error)
func (s *DataService) GetCustomerTopUps(scope DataScope, customerID uint, page, pageSize int) ([]TopUpVO, int64, error)
func (s *DataService) GetCustomerQuotaData(scope DataScope, customerID uint, page, pageSize int) ([]QuotaDataVO, int64, error)
func (s *DataService) GetCustomerLogs(scope DataScope, customerID uint, page, pageSize int) ([]LogVO, int64, error)
func (s *DataService) GetDashboardStats(scope DataScope, startTime, endTime *time.Time) (*DashboardStatsVO, error)
func (s *DataService) GetTrendData(scope DataScope, startTime, endTime *time.Time) (*TrendDataVO, error)
func (s *DataService) GetSalesPerformance(scope DataScope, startTime, endTime *time.Time) ([]SalesPerformanceVO, error)
func (s *DataService) GetNewCustomerTime(userID uint) (*time.Time, error)

// ExportService 导出服务
type ExportService struct {
    dataService *DataService
}

func (s *ExportService) ExportCustomers(w io.Writer, scope DataScope, search string) error
func (s *ExportService) ExportTopUps(w io.Writer, scope DataScope, customerID uint) error
func (s *ExportService) ExportQuotaData(w io.Writer, scope DataScope, customerID uint) error
func (s *ExportService) ExportLogs(w io.Writer, scope DataScope, customerID uint) error
func (s *ExportService) ExportSalesPerformance(w io.Writer, scope DataScope, startTime, endTime *time.Time) error
```

#### 中间件

```go
// AuthRequired 验证用户已登录
func AuthRequired() gin.HandlerFunc

// RoleRequired 验证用户角色
func RoleRequired(roles ...string) gin.HandlerFunc
```

`AuthRequired` 从 Session 中读取 `user_id`，查询数据库获取用户信息并注入到 `gin.Context` 中。`RoleRequired` 检查当前用户的 `role` 是否在允许列表中，不匹配则返回 403。

## 数据模型

### 平台表（读写，agent_ 前缀）

#### agent_agents 表

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | BIGINT UNSIGNED | PK, AUTO_INCREMENT | 主键 |
| name | VARCHAR(100) | NOT NULL | 代理商名称 |
| domain | VARCHAR(100) | UNIQUE, NOT NULL | 绑定域名 |
| status | TINYINT | NOT NULL, DEFAULT 1 | 状态：1=启用, 0=禁用 |
| created_at | DATETIME | NOT NULL | 创建时间 |
| updated_at | DATETIME | NOT NULL | 更新时间 |

#### agent_users 表

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| id | BIGINT UNSIGNED | PK, AUTO_INCREMENT | 主键 |
| agent_id | BIGINT UNSIGNED | NULLABLE, FK→agent_agents.id | 关联代理商（platform_admin 可为空） |
| username | VARCHAR(50) | UNIQUE, NOT NULL | 用户名 |
| password_hash | VARCHAR(255) | NOT NULL | bcrypt 密码哈希 |
| role | VARCHAR(20) | NOT NULL | 角色：platform_admin/agent_admin/sales |
| channel_id | VARCHAR(50) | NULLABLE | 渠道 ID（仅 sales 必填） |
| status | TINYINT | NOT NULL, DEFAULT 1 | 状态：1=启用, 0=禁用 |
| must_change_pwd | TINYINT | NOT NULL, DEFAULT 0 | 是否需要强制修改密码 |
| created_at | DATETIME | NOT NULL | 创建时间 |
| updated_at | DATETIME | NOT NULL | 更新时间 |

### 外部表（只读）

#### users 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | BIGINT | 主键 |
| username | VARCHAR | 用户名 |
| display_name | VARCHAR | 显示名称 |
| domain | VARCHAR | 域名（关联代理商） |
| channel | VARCHAR | 渠道（关联销售） |
| quota | BIGINT | 总额度（÷500,000=真实金额） |
| used_quota | BIGINT | 已用额度（÷500,000=真实金额） |
| deleted_at | DATETIME | 软删除时间，NULL 表示有效 |

#### top_ups 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | BIGINT | 主键 |
| user_id | BIGINT | 关联用户 |
| amount | DECIMAL | 充值金额（直接使用，不换算） |
| complete_time | DATETIME | 完成时间（时间筛选字段） |

#### quota_data 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | BIGINT | 主键 |
| user_id | BIGINT | 关联用户 |
| quota | BIGINT | 消费额度（÷500,000=真实金额） |
| created_at | DATETIME | 创建时间（时间筛选字段） |

#### logs 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | BIGINT | 主键 |
| user_id | BIGINT | 关联用户 |
| created_at | DATETIME | 创建时间 |
| type | INT | 类型 |
| content | TEXT | 内容 |
| username | VARCHAR | 用户名 |
| token_name | VARCHAR | Token 名称 |
| model_name | VARCHAR | 模型名称 |
| quota | BIGINT | 额度消耗（÷500,000=真实金额） |
| prompt_tokens | INT | 提示 Token 数 |
| completion_tokens | INT | 完成 Token 数 |
| use_time | INT | 使用时长（秒） |
| is_stream | TINYINT | 是否流式 |
| channel_id | INT | 渠道 ID |
| channel_name | VARCHAR | 渠道名称 |
| token_id | INT | Token ID |
| group | VARCHAR | 分组 |
| ip | VARCHAR | IP 地址 |
| request_id | VARCHAR | 请求 ID |
| other | TEXT | 其他信息 |

### GORM 模型定义

```go
// 平台表模型
type Agent struct {
    ID        uint      `gorm:"primaryKey" json:"id"`
    Name      string    `gorm:"size:100;not null" json:"name"`
    Domain    string    `gorm:"size:100;uniqueIndex;not null" json:"domain"`
    Status    int8      `gorm:"not null;default:1" json:"status"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}

func (Agent) TableName() string { return "agent_agents" }

type AgentUser struct {
    ID            uint      `gorm:"primaryKey" json:"id"`
    AgentID       *uint     `json:"agent_id"`
    Username      string    `gorm:"size:50;uniqueIndex;not null" json:"username"`
    PasswordHash  string    `gorm:"size:255;not null" json:"-"`
    Role          string    `gorm:"size:20;not null" json:"role"`
    ChannelID     *string   `gorm:"size:50" json:"channel_id"`
    Status        int8      `gorm:"not null;default:1" json:"status"`
    MustChangePwd int8      `gorm:"not null;default:0" json:"must_change_pwd"`
    CreatedAt     time.Time `json:"created_at"`
    UpdatedAt     time.Time `json:"updated_at"`
    Agent         *Agent    `gorm:"foreignKey:AgentID" json:"agent,omitempty"`
}

func (AgentUser) TableName() string { return "agent_users" }

// 外部只读表模型（不执行 AutoMigrate）
type User struct {
    ID          uint       `gorm:"primaryKey" json:"id"`
    Username    string     `json:"username"`
    DisplayName string     `json:"display_name"`
    Domain      string     `json:"domain"`
    Channel     string     `json:"channel"`
    Quota       int64      `json:"quota"`
    UsedQuota   int64      `json:"used_quota"`
    DeletedAt   *time.Time `json:"deleted_at"`
}

func (User) TableName() string { return "users" }
```

### 数据关联关系

```mermaid
erDiagram
    agent_agents ||--o{ agent_users : "has"
    agent_agents ||--o{ users : "domain = domain"
    agent_users ||--o{ users : "channel_id = channel (sales)"
    users ||--o{ top_ups : "id = user_id"
    users ||--o{ quota_data : "id = user_id"
    users ||--o{ logs : "id = user_id"

    agent_agents {
        uint id PK
        string name
        string domain UK
        int8 status
    }
    agent_users {
        uint id PK
        uint agent_id FK
        string username UK
        string password_hash
        string role
        string channel_id
        int8 status
    }
    users {
        uint id PK
        string username
        string display_name
        string domain
        string channel
        int64 quota
        int64 used_quota
    }
    top_ups {
        uint id PK
        uint user_id FK
        decimal amount
        datetime complete_time
    }
    quota_data {
        uint id PK
        uint user_id FK
        int64 quota
        datetime created_at
    }
    logs {
        uint id PK
        uint user_id FK
        string model_name
        int64 quota
        int prompt_tokens
        int completion_tokens
    }
```

### 视图对象 (VO)

```go
// 金额换算常量
const QuotaDivisor = 500000

// ConvertQuota 将额度转换为真实金额
func ConvertQuota(quota int64) float64 {
    return float64(quota) / float64(QuotaDivisor)
}

type CustomerVO struct {
    ID          uint    `json:"id"`
    Username    string  `json:"username"`
    DisplayName string  `json:"display_name"`
    Domain      string  `json:"domain"`
    Channel     string  `json:"channel"`
    Balance     float64 `json:"balance"`      // (quota - used_quota) / 500000
    NewCustomerTime *time.Time `json:"new_customer_time"` // 首次充值时间
}

type DashboardStatsVO struct {
    AgentCount    int64   `json:"agent_count"`    // 仅 platform_admin
    SalesCount    int64   `json:"sales_count"`
    CustomerCount int64   `json:"customer_count"`
    TotalTopUp    float64 `json:"total_top_up"`   // 充值总额（原始值）
    TotalConsume  float64 `json:"total_consume"`  // 消费总额（换算后）
}

type TrendDataVO struct {
    Dates       []string  `json:"dates"`
    TopUps      []float64 `json:"top_ups"`
    Consumes    []float64 `json:"consumes"`
    NewCustomers []int64  `json:"new_customers"`
}

type SalesPerformanceVO struct {
    SalesID       uint    `json:"sales_id"`
    SalesName     string  `json:"sales_name"`
    ChannelID     string  `json:"channel_id"`
    CustomerCount int64   `json:"customer_count"`
    TotalTopUp    float64 `json:"total_top_up"`
    TotalConsume  float64 `json:"total_consume"`
}
```


## 正确性属性 (Correctness Properties)

*属性是在系统所有有效执行中都应成立的特征或行为——本质上是对系统应做什么的形式化陈述。属性是人类可读规格说明与机器可验证正确性保证之间的桥梁。*

### Property 1: 密码哈希 Round-Trip

*For any* 非空密码字符串，使用 bcrypt 哈希后，再用 bcrypt.CompareHashAndPassword 验证原始密码，应该始终返回成功（nil error）。

**Validates: Requirements 3.3**

### Property 2: 额度换算数学不变量

*For any* int64 类型的额度值 q，ConvertQuota(q) 应该等于 float64(q) / 500000.0，且对于 quota 和 used_quota 的差值，ConvertQuota(quota - used_quota) 应该等于 ConvertQuota(quota) - ConvertQuota(used_quota)（线性性）。

**Validates: Requirements 8.1, 8.2**

### Property 3: Sales 数据隔离

*For any* Sales 用户（具有特定 channel_id 和所属代理商 domain）和任意客户数据集，通过 DataService 查询返回的所有客户记录，其 domain 字段应等于该 Sales 所属代理商的 domain，且 channel 字段应等于该 Sales 的 channel_id。

**Validates: Requirements 4.2, 16.1**

### Property 4: Agent_Admin 数据隔离

*For any* Agent_Admin 用户（具有特定所属代理商 domain）和任意客户数据集，通过 DataService 查询返回的所有客户记录，其 domain 字段应等于该 Agent_Admin 所属代理商的 domain。

**Validates: Requirements 4.3, 14.1**

### Property 5: 分页结果不变量

*For any* 数据集和分页参数（page, pageSize），分页查询返回的结果应满足：(a) 结果数量不超过 pageSize，(b) 结果按时间倒序排列（即每条记录的时间戳 ≥ 下一条记录的时间戳），(c) 返回的总数等于满足筛选条件的记录总数。

**Validates: Requirements 5.3, 6.5, 9.4, 11.1.2, 14.1.2, 16.1.2**

### Property 6: 模糊搜索结果包含关键词

*For any* 非空搜索关键词和数据集，模糊搜索返回的每条记录，其名称或域名（代理商搜索）/ 用户名或显示名称（客户搜索）中至少有一个字段包含该关键词（不区分大小写）。

**Validates: Requirements 5.4, 11.1, 16.2**

### Property 7: 软删除过滤

*For any* 包含已删除（deleted_at 非 NULL）和未删除客户的数据集，通过 DataService 查询客户返回的结果中，不应包含任何 deleted_at 非 NULL 的记录。

**Validates: Requirements 9.5**

### Property 8: 新增客户时间为最早充值时间

*For any* 客户及其非空充值记录集合，GetNewCustomerTime 返回的时间应等于该客户所有充值记录中 complete_time 的最小值。

**Validates: Requirements 9.3**

### Property 9: CSV 导出 BOM 头不变量

*For any* 数据集（包括空数据集），ExportService 生成的 CSV 文件的前三个字节应始终为 0xEF、0xBB、0xBF（UTF-8 BOM）。

**Validates: Requirements 17.1**

### Property 10: 导出数据与查询数据一致性

*For any* 筛选条件和数据范围，ExportService 导出的数据行数和内容应与 DataService 在相同条件下查询返回的数据一致，且金额字段应遵循相同的换算规则（消费额度÷500,000，充值金额不换算）。

**Validates: Requirements 17.3, 17.4**

### Property 11: 角色菜单生成正确性

*For any* 用户角色（platform_admin、agent_admin、sales），生成的菜单项集合应是该角色允许菜单项的子集，且不应包含其他角色独有的菜单项。

**Validates: Requirements 18.2**

## 错误处理

### 错误分类与处理策略

| 错误类型 | HTTP 状态码 | 处理方式 |
|---------|------------|---------|
| 未认证 | 302 | 重定向到 /login |
| 无权限 | 403 | 返回"无权访问"页面 |
| 验证码错误 | 200 | 页面内提示"验证码错误"，刷新验证码 |
| 登录失败 | 200 | 页面内提示"用户名或密码错误" |
| 账户禁用 | 200 | 页面内提示"账户已被禁用" |
| 参数校验失败 | 400 | 返回具体错误信息 |
| 唯一性冲突 | 200 | 页面内提示"域名已被使用"/"用户名已存在" |
| 数据库错误 | 500 | 记录日志，返回"系统错误"页面 |
| 配置文件缺失 | - | 启动时 panic，输出错误信息到 stderr |

### 错误处理原则

1. **用户友好**：所有面向用户的错误使用中文提示，不暴露技术细节
2. **日志记录**：所有 500 错误记录完整堆栈到日志
3. **Gin Recovery**：使用 gin.Recovery() 中间件捕获 panic，防止服务崩溃
4. **数据库连接**：启动时验证数据库连接，失败则终止启动
5. **外部表保护**：通过代码层面确保外部表模型不注册到 AutoMigrate，不提供写入方法

## 测试策略

### 测试分层

#### 1. 属性测试 (Property-Based Tests)

使用 Go 的 `testing/quick` 标准库或 `pgregory.net/rapid` 库进行属性测试。每个属性测试至少运行 100 次迭代。

适用范围：
- 额度换算函数 (ConvertQuota)
- 数据隔离过滤逻辑 (DataScope 过滤)
- 分页排序逻辑
- 模糊搜索过滤逻辑
- 软删除过滤
- 新增客户时间计算
- CSV BOM 头生成
- 角色菜单生成

推荐库：`pgregory.net/rapid`（比标准库 `testing/quick` 功能更强，支持自定义生成器）

每个属性测试必须包含注释引用设计文档中的属性编号：
```go
// Feature: agent-performance-platform, Property 2: 额度换算数学不变量
func TestConvertQuotaProperty(t *testing.T) {
    rapid.Check(t, func(t *rapid.T) {
        q := rapid.Int64().Draw(t, "quota")
        result := ConvertQuota(q)
        expected := float64(q) / 500000.0
        if result != expected {
            t.Fatalf("ConvertQuota(%d) = %f, want %f", q, result, expected)
        }
    })
}
```

#### 2. 单元测试 (Unit Tests)

适用范围：
- 配置文件解析
- 密码哈希与验证
- 登录流程各分支（验证码错误、密码错误、账户禁用、首次登录）
- 创建代理商/用户的参数校验
- 唯一性冲突处理

#### 3. 集成测试 (Integration Tests)

适用范围：
- 数据库表结构验证（AutoMigrate）
- 完整的登录→Session→权限校验流程
- 时间范围筛选查询
- 仪表盘统计数据准确性
- CSV 导出完整流程
- 外部表只读约束验证

### 测试配置

- 属性测试：每个属性最少 100 次迭代
- 单元测试：使用 mock 数据库（sqlmock 或内存 SQLite）
- 集成测试：使用 Docker MySQL 容器或测试数据库
- 所有测试通过 `go test ./...` 运行
