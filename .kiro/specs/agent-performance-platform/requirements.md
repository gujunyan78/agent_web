# 需求文档：代理商业绩管理平台

## 简介

构建一个基于 Web 的代理商业绩管理平台，支持多租户（代理商）管理，实现客户数据查看、业绩统计、权限隔离、趋势分析等功能。平台自行维护代理商、管理员、销售等账户信息；客户、充值、消费等数据来源于外部系统（共享 MySQL 数据库），本平台仅做只读查询。所有金额原始值为"额度"单位，需除以 500,000 后显示为真实货币金额。

## 术语表

- **Platform（平台）**：本代理商业绩管理平台系统整体
- **Platform_Admin（平台管理员）**：拥有全平台管理权限的超级管理员角色
- **Agent（代理商）**：在平台中注册的代理商实体，通过唯一域名标识
- **Agent_Admin（代理商管理员）**：管理所属代理商下销售账户及查看本代理商数据的角色
- **Sales（销售）**：仅查看自己名下客户数据的角色
- **Customer（客户）**：外部系统 users 表中的用户记录，通过 domain 关联到代理商
- **Channel_ID（渠道ID）**：销售的渠道标识，用于关联销售与客户
- **Quota（额度）**：外部系统中的金额原始单位，需除以 500,000 转换为真实货币金额
- **Auth_Service（认证服务）**：负责用户登录、验证码校验、密码管理的服务模块
- **Data_Service（数据服务）**：负责从外部只读表查询客户、充值、消费数据的服务模块
- **Export_Service（导出服务）**：负责将列表及汇总数据导出为 CSV 文件的服务模块
- **Dashboard（仪表盘）**：展示指标卡片和趋势图的概览页面
- **Config_File（配置文件）**：程序目录下的 config.json，存放数据库连接等配置信息
- **New_Customer_Time（新增客户时间）**：客户首次充值成功的时间，作为该客户的"新增时间"
- **Usage_Log（使用明细）**：外部系统 logs 表中的客户使用明细记录，包含模型调用、Token 消耗等详细信息

## 需求

### 需求 1：系统配置与初始化

**用户故事：** 作为平台运维人员，我希望系统启动时自动完成初始化配置，以便平台可以立即投入使用。

#### 验收标准

1. WHEN Platform 启动时，THE Platform SHALL 从程序目录下的 config.json 文件读取数据库连接配置
2. WHEN Platform 启动时，THE Platform SHALL 检查 agent_users 表中是否存在 username 为 "admin" 的 Platform_Admin 账户，若不存在则自动创建该账户，初始密码为 "88888888"
3. THE Platform SHALL 在端口 3500 上监听 HTTP 请求
4. WHEN Platform 创建本平台数据表时，THE Platform SHALL 为所有表名添加 "agent_" 前缀
5. THE Platform SHALL 对外部只读表（users、top_ups、quota_data、logs）仅执行 SELECT 查询，不执行任何写入操作

### 需求 2：用户认证与登录

**用户故事：** 作为平台用户，我希望通过安全的登录流程访问系统，以便保护我的账户和数据安全。

#### 验收标准

1. THE Auth_Service SHALL 在登录页面展示图片验证码
2. WHEN 用户提交登录请求时，THE Auth_Service SHALL 先校验图片验证码的正确性，再校验用户名和密码
3. IF 验证码校验失败，THEN THE Auth_Service SHALL 返回"验证码错误"提示并刷新验证码
4. IF 用户名或密码校验失败，THEN THE Auth_Service SHALL 返回"用户名或密码错误"提示
5. IF 用户账户状态为禁用，THEN THE Auth_Service SHALL 拒绝登录并返回"账户已被禁用"提示
6. WHEN Platform_Admin 初始账户首次登录成功时，THE Auth_Service SHALL 强制跳转到修改密码页面，要求设置新密码后方可进入系统
7. WHEN 用户登录成功后，THE Auth_Service SHALL 创建会话（Session）并根据用户 role 字段跳转到对应角色的首页

### 需求 3：密码管理

**用户故事：** 作为已登录用户，我希望能修改自己的密码，以便维护账户安全。

#### 验收标准

1. WHEN 已登录用户请求修改密码时，THE Auth_Service SHALL 要求输入当前密码和新密码
2. IF 当前密码校验失败，THEN THE Auth_Service SHALL 返回"当前密码错误"提示
3. WHEN 新密码通过校验后，THE Auth_Service SHALL 使用安全哈希算法存储新密码并返回修改成功提示


### 需求 4：权限控制与数据隔离

**用户故事：** 作为平台运营者，我希望系统严格隔离不同角色和代理商的数据访问范围，以便确保数据安全和隐私。

#### 验收标准

1. THE Platform SHALL 通过后端中间件对每个请求依据用户的 role、agent_id、channel_id 进行权限校验
2. WHILE 用户角色为 Sales 时，THE Data_Service SHALL 仅返回与该用户 channel_id 匹配且所属代理商 domain 匹配的客户数据
3. WHILE 用户角色为 Agent_Admin 时，THE Data_Service SHALL 仅返回与该用户所属代理商 domain 匹配的客户数据
4. WHILE 用户角色为 Platform_Admin 时，THE Data_Service SHALL 返回全平台所有代理商的客户数据，不受 domain 或 channel_id 限制
5. IF 用户请求访问超出其权限范围的数据，THEN THE Platform SHALL 返回 HTTP 403 状态码和"无权访问"提示

### 需求 5：代理商管理（平台管理员）

**用户故事：** 作为平台管理员，我希望管理所有代理商信息，以便维护平台的代理商体系。

#### 验收标准

1. WHEN Platform_Admin 请求创建代理商时，THE Platform SHALL 创建包含名称、唯一绑定域名和状态的代理商记录
2. IF 创建代理商时提供的域名已存在，THEN THE Platform SHALL 返回"域名已被使用"错误提示
3. WHEN Platform_Admin 请求代理商列表时，THE Platform SHALL 返回分页的代理商列表，默认每页 20 条，按创建时间倒序排列
4. WHEN Platform_Admin 输入搜索关键词时，THE Platform SHALL 按代理商名称或域名进行模糊搜索并返回匹配结果
5. WHEN Platform_Admin 请求启用或禁用代理商时，THE Platform SHALL 更新该代理商的 status 字段

### 需求 6：用户账户管理（平台管理员）

**用户故事：** 作为平台管理员，我希望管理所有用户账户，以便控制平台的访问权限。

#### 验收标准

1. WHEN Platform_Admin 请求创建用户账户时，THE Platform SHALL 支持创建 platform_admin、agent_admin、sales 三种角色的账户
2. WHEN 创建 Sales 角色账户时，THE Platform SHALL 要求填写 channel_id 字段
3. WHEN 创建 Agent_Admin 或 Sales 角色账户时，THE Platform SHALL 要求关联一个已存在的代理商（agent_id）
4. IF 创建账户时提供的 username 已存在，THEN THE Platform SHALL 返回"用户名已存在"错误提示
5. WHEN Platform_Admin 请求用户列表时，THE Platform SHALL 返回分页的用户列表，默认每页 20 条，按创建时间倒序排列
6. WHEN Platform_Admin 请求启用或禁用用户账户时，THE Platform SHALL 更新该用户的 status 字段

### 需求 7：销售账号管理（代理商管理员）

**用户故事：** 作为代理商管理员，我希望管理本代理商下的销售账号，以便组织销售团队。

#### 验收标准

1. WHEN Agent_Admin 请求创建销售账户时，THE Platform SHALL 创建 role 为 sales 的用户记录，自动关联该 Agent_Admin 所属的 agent_id
2. WHEN 创建销售账户时，THE Platform SHALL 要求填写 username、密码和 channel_id
3. IF 创建销售账户时提供的 username 已存在，THEN THE Platform SHALL 返回"用户名已存在"错误提示
4. WHEN Agent_Admin 请求销售列表时，THE Platform SHALL 仅返回与该 Agent_Admin 相同 agent_id 的销售账户列表，默认每页 20 条，按创建时间倒序排列
5. WHEN Agent_Admin 请求启用或禁用销售账户时，THE Platform SHALL 更新该销售用户的 status 字段，且仅允许操作相同 agent_id 的销售账户


### 需求 8：金额换算规则

**用户故事：** 作为平台用户，我希望看到真实的货币金额而非系统内部额度值，以便准确理解业务数据。

#### 验收标准

1. WHEN 展示客户余额数据时，THE Data_Service SHALL 将 users 表中的 quota 和 used_quota 字段值除以 500,000 转换为真实货币金额后再展示
2. WHEN 展示消费数据时，THE Data_Service SHALL 将 quota_data 表中的 quota 字段值除以 500,000 转换为真实货币金额后再展示
3. THE Data_Service SHALL 直接使用 top_ups 表中的金额字段值进行展示，不对充值金额进行额度换算

### 需求 9：统计查询通用规则

**用户故事：** 作为平台用户，我希望按时间范围筛选数据并获得一致的查询结果，以便进行准确的业务分析。

#### 验收标准

1. WHEN 按时间过滤充值数据时，THE Data_Service SHALL 使用 top_ups.complete_time 字段作为时间筛选条件
2. WHEN 按时间过滤消费数据时，THE Data_Service SHALL 使用 quota_data.created_at 字段作为时间筛选条件
3. WHEN 按时间过滤新增客户数据时，THE Data_Service SHALL 使用客户首次成功充值的时间（top_ups 中该 user_id 最早的 complete_time）作为时间筛选条件
4. THE Data_Service SHALL 对所有列表查询默认按时间倒序排列，每页返回 20 条记录
5. WHEN 查询客户数据时，THE Data_Service SHALL 仅返回 users.deleted_at 为 NULL 的有效客户记录

### 需求 10：平台运营总览仪表盘（平台管理员）

**用户故事：** 作为平台管理员，我希望在仪表盘上查看全平台运营概况和趋势，以便掌握整体业务状况。

#### 验收标准

1. WHEN Platform_Admin 访问仪表盘页面时，THE Dashboard SHALL 展示以下指标卡片：代理商总数、销售总数、客户总数、充值总额（换算后）、消费总额（换算后）
2. WHEN Platform_Admin 访问仪表盘页面时，THE Dashboard SHALL 展示充值趋势、消费趋势和新增客户趋势的折线图或柱状图
3. WHEN Platform_Admin 在仪表盘选择时间范围筛选时，THE Dashboard SHALL 根据所选时间范围更新所有指标卡片和趋势图数据
4. WHEN Platform_Admin 在仪表盘选择特定代理商筛选时，THE Dashboard SHALL 仅展示该代理商范围内的数据

### 需求 11：客户查询（平台管理员）

**用户故事：** 作为平台管理员，我希望搜索和查看全平台客户信息，以便进行客户管理和问题排查。

#### 验收标准

1. WHEN Platform_Admin 输入搜索关键词时，THE Data_Service SHALL 按客户用户名或显示名称进行模糊搜索并返回分页结果
2. WHEN Platform_Admin 查看客户详情时，THE Data_Service SHALL 展示客户余额（quota 减 used_quota 后除以 500,000）、充值记录列表、消费记录列表和使用明细列表
3. WHEN Platform_Admin 请求导出客户数据时，THE Export_Service SHALL 生成 UTF-8 BOM 编码的 CSV 文件并提供下载

### 需求 11.1：客户使用明细查询（平台管理员）

**用户故事：** 作为平台管理员，我希望查看客户的使用明细，以便了解客户的具体使用情况。

#### 验收标准

1. WHEN Platform_Admin 查看客户使用明细时，THE Data_Service SHALL 展示该客户的使用明细列表，包含：创建时间、模型名称、Token 名称、提示 Token 数、完成 Token 数、额度消耗（quota 除以 500,000）、使用时长和请求 ID
2. THE Data_Service SHALL 对使用明细列表默认按 created_at 倒序排列，每页返回 20 条记录
3. WHEN Platform_Admin 请求导出使用明细数据时，THE Export_Service SHALL 生成 UTF-8 BOM 编码的 CSV 文件并提供下载

### 需求 12：代理商管理员仪表盘

**用户故事：** 作为代理商管理员，我希望在仪表盘上查看本代理商的客户概况和趋势，以便掌握代理商业务状况。

#### 验收标准

1. WHEN Agent_Admin 访问仪表盘页面时，THE Dashboard SHALL 展示本代理商范围内的指标卡片：客户总数、销售总数、充值总额（换算后）、消费总额（换算后）
2. WHEN Agent_Admin 访问仪表盘页面时，THE Dashboard SHALL 展示本代理商范围内的充值趋势、消费趋势和新增客户趋势图
3. WHEN Agent_Admin 在仪表盘选择时间范围筛选时，THE Dashboard SHALL 根据所选时间范围更新本代理商范围内的所有指标和趋势图数据


### 需求 13：销售业绩汇总（代理商管理员）

**用户故事：** 作为代理商管理员，我希望查看各销售的业绩汇总数据，以便评估销售团队表现。

#### 验收标准

1. WHEN Agent_Admin 访问销售业绩汇总页面时，THE Data_Service SHALL 按销售维度展示每个销售的客户数、充值总额（换算后）和消费总额（换算后）
2. WHEN Agent_Admin 选择时间范围筛选时，THE Data_Service SHALL 根据所选时间范围计算各销售在该时段内的业绩数据
3. WHEN Agent_Admin 请求导出销售业绩数据时，THE Export_Service SHALL 生成 UTF-8 BOM 编码的 CSV 文件并提供下载

### 需求 14：代理商管理员客户查询

**用户故事：** 作为代理商管理员，我希望搜索和查看本代理商下的客户信息，以便进行客户管理。

#### 验收标准

1. WHEN Agent_Admin 输入搜索关键词时，THE Data_Service SHALL 在本代理商 domain 范围内按客户用户名或显示名称进行模糊搜索并返回分页结果
2. WHEN Agent_Admin 查看客户详情时，THE Data_Service SHALL 展示客户余额（quota 减 used_quota 后除以 500,000）、充值记录列表、消费记录列表和使用明细列表
3. WHEN Agent_Admin 请求导出客户数据时，THE Export_Service SHALL 生成 UTF-8 BOM 编码的 CSV 文件并提供下载

### 需求 14.1：客户使用明细查询（代理商管理员）

**用户故事：** 作为代理商管理员，我希望查看本代理商客户的使用明细，以便了解客户的具体使用情况。

#### 验收标准

1. WHEN Agent_Admin 查看客户使用明细时，THE Data_Service SHALL 在本代理商 domain 范围内展示该客户的使用明细列表，包含：创建时间、模型名称、Token 名称、提示 Token 数、完成 Token 数、额度消耗（quota 除以 500,000）、使用时长和请求 ID
2. THE Data_Service SHALL 对使用明细列表默认按 created_at 倒序排列，每页返回 20 条记录
3. WHEN Agent_Admin 请求导出使用明细数据时，THE Export_Service SHALL 生成 UTF-8 BOM 编码的 CSV 文件并提供下载

### 需求 15：销售仪表盘

**用户故事：** 作为销售人员，我希望在仪表盘上查看自己名下的客户概况和趋势，以便了解个人业绩状况。

#### 验收标准

1. WHEN Sales 访问仪表盘页面时，THE Dashboard SHALL 展示该销售名下（相同 channel_id 且同代理商 domain）的指标卡片：客户总数、充值总额（换算后）、消费总额（换算后）
2. WHEN Sales 访问仪表盘页面时，THE Dashboard SHALL 展示该销售名下的充值趋势、消费趋势和新增客户趋势图
3. WHEN Sales 在仪表盘选择时间范围筛选时，THE Dashboard SHALL 根据所选时间范围更新该销售名下的所有指标和趋势图数据

### 需求 16：销售客户列表与详情

**用户故事：** 作为销售人员，我希望查看自己名下的客户列表和详情，以便跟进客户情况。

#### 验收标准

1. WHEN Sales 访问客户列表页面时，THE Data_Service SHALL 仅返回与该销售 channel_id 匹配且所属代理商 domain 匹配的客户列表，默认每页 20 条，按时间倒序排列
2. WHEN Sales 输入搜索关键词时，THE Data_Service SHALL 在该销售名下客户范围内按客户用户名或显示名称进行模糊搜索
3. WHEN Sales 查看客户详情时，THE Data_Service SHALL 展示客户余额（quota 减 used_quota 后除以 500,000）、充值记录列表、消费记录列表和使用明细列表

### 需求 16.1：客户使用明细查询（销售）

**用户故事：** 作为销售人员，我希望查看自己名下客户的使用明细，以便了解客户的具体使用情况。

#### 验收标准

1. WHEN Sales 查看客户使用明细时，THE Data_Service SHALL 在该销售名下客户范围内展示该客户的使用明细列表，包含：创建时间、模型名称、Token 名称、提示 Token 数、完成 Token 数、额度消耗（quota 除以 500,000）、使用时长和请求 ID
2. THE Data_Service SHALL 对使用明细列表默认按 created_at 倒序排列，每页返回 20 条记录

### 需求 17：CSV 数据导出

**用户故事：** 作为平台用户，我希望将列表和汇总数据导出为 CSV 文件，以便在 Excel 等工具中进行进一步分析。

#### 验收标准

1. WHEN 用户请求导出数据时，THE Export_Service SHALL 生成 UTF-8 BOM 编码（文件头部包含 0xEF 0xBB 0xBF 字节）的 CSV 文件
2. THE Export_Service SHALL 支持导出客户列表、充值记录、消费记录、使用明细和销售业绩汇总数据
3. WHEN 导出数据时，THE Export_Service SHALL 应用与当前页面相同的筛选条件和数据隔离规则
4. WHEN 导出金额数据时，THE Export_Service SHALL 按照需求 8 的规则处理金额：客户余额和消费数据需除以 500,000 换算，充值数据直接使用原始值

### 需求 18：界面布局与响应式设计

**用户故事：** 作为平台用户，我希望在不同设备上获得良好的使用体验，以便随时随地访问平台。

#### 验收标准

1. THE Platform SHALL 采用左侧可折叠菜单栏、右侧内容区的布局结构
2. THE Platform SHALL 根据用户 role 动态生成对应角色的菜单项
3. WHEN 屏幕宽度小于 768px 时，THE Platform SHALL 将左侧菜单自动转换为抽屉式（Drawer）菜单
4. THE Platform SHALL 采用简洁商务风格，以蓝色和灰色为主色调
5. THE Platform SHALL 使用 ECharts 库渲染仪表盘中的折线图和柱状图

### 需求 19：数据模型与表结构

**用户故事：** 作为开发人员，我希望有清晰的数据模型定义，以便正确实现数据存储和查询逻辑。

#### 验收标准

1. THE Platform SHALL 创建 agent_agents 表，包含字段：id（主键）、name（代理商名称）、domain（唯一绑定域名）、status（状态）、created_at（创建时间）
2. THE Platform SHALL 创建 agent_users 表，包含字段：id（主键）、agent_id（关联代理商）、username（唯一用户名）、password_hash（密码哈希）、role（角色枚举：platform_admin/agent_admin/sales）、channel_id（渠道ID，仅销售必填）、status（状态）、created_at（创建时间）
3. WHEN 查询客户数据时，THE Data_Service SHALL 通过 agent_agents.domain = users.domain 关联代理商与客户，且仅查询 users.deleted_at 为 NULL 的记录
4. WHEN 查询销售名下客户时，THE Data_Service SHALL 通过 agent_users.channel_id = users.channel 且对应代理商的 domain = users.domain 进行关联
5. WHEN 查询客户充值记录时，THE Data_Service SHALL 通过 users.id = top_ups.user_id 进行关联
6. WHEN 查询客户消费记录时，THE Data_Service SHALL 通过 users.id = quota_data.user_id 进行关联
7. WHEN 查询客户使用明细时，THE Data_Service SHALL 通过 users.id = logs.user_id 进行关联，logs 表包含字段：id、user_id、created_at、type、content、username、token_name、model_name、quota、prompt_tokens、completion_tokens、use_time、is_stream、channel_id、channel_name、token_id、group、ip、request_id、other

### 需求 20：登录页面设计

**用户故事：** 作为平台用户，我希望登录页面简洁美观，以便获得良好的第一印象。

#### 验收标准

1. THE Platform SHALL 在登录页面采用居中卡片式布局
2. THE Platform SHALL 在登录表单中展示用户名输入框、密码输入框、图片验证码输入框和验证码图片
3. WHEN 用户点击验证码图片时，THE Platform SHALL 刷新并展示新的验证码图片
