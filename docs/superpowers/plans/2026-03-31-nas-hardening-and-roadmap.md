# NAS 安全加固与后续演进实现计划

> **面向 AI 代理的工作提示：** 建议使用 `superpowers:subagent-driven-development` 或 `superpowers:executing-plans` 执行本计划。所有步骤使用 Markdown 复选框跟踪进度，并在每个任务完成后运行文中列出的验证命令。

**目标：** 将当前小型 NAS 项目从“可用的 MVP”提升到“具备基础安全性、可维护性和可持续演进能力”的工程化版本。

**架构：** 现有架构为 Go 单体后端 + Vue 3 单页前端 + 本地文件系统存储 + SQLite 元数据。后续演进优先围绕三条主线推进：安全基线收口、文件系统与元数据一致性增强、代码与测试结构整理；在此基础上再补充 NAS 场景的核心体验能力。

**技术栈：** Go 1.24、标准库 `net/http`、SQLite（`modernc.org/sqlite`）、JWT、bcrypt、Vue 3、Vite。

---

## 范围与里程碑

### 里程碑 1：安全基线收口
- 强制要求生产环境 JWT 密钥。
- 接入严格 CORS、Origin / Referer 校验。
- 接入登录限流。
- 为 HTTP 服务增加超时与优雅关闭。
- 为上传增加明确的请求体大小控制。

### 里程碑 2：一致性与测试补强
- 解决物理文件与 SQLite 元数据更新不一致的问题。
- 为关键 HTTP handler 补充集成测试。
- 增加异常路径测试，而不只覆盖 happy path。

### 里程碑 3：可维护性重构
- 拆分 `main.go`。
- 拆分 `frontend/src/App.vue`。
- 补齐 README、部署说明和环境变量说明。

### 里程碑 4：NAS 核心体验增强
- 批量操作。
- 文件夹打包下载。
- 回收站。
- 配额与空间统计。
- 审计日志页面。

---

## 目标文件与职责

### 后端现有文件
- `main.go`：当前后端入口、路由注册、文件 handler 实现；后续需要拆分。
- `users/auth.go`：JWT、密码散列、认证逻辑。
- `users/handlers.go`：认证相关 HTTP handler。
- `users/session.go`：Cookie 会话封装。
- `users/security.go`：严格 CORS、安全头、Origin 校验；当前已存在但未完整接入。
- `users/ratelimit.go`：认证限流；当前已存在但未完整接入。
- `users/sandbox.go`：路径清洗与路径边界校验。
- `metadata/store.go`：SQLite 元数据层。
- `filestore/localfs.go`：本地文件系统适配器。

### 前端现有文件
- `frontend/src/App.vue`：当前单文件承载主要 UI、状态与 API 调用逻辑，需要拆分。
- `frontend/src/main.js`：前端入口。
- `frontend/src/style.css`：样式入口。

### 建议新增文件
- `server/router.go`：集中路由注册。
- `server/http_server.go`：`http.Server` 初始化、超时和优雅关闭。
- `server/file_handlers.go`：文件相关 handler。
- `server/middleware.go`：通用中间件、统一错误响应入口。
- `server/file_handlers_test.go`：文件接口 HTTP 级测试。
- `server/auth_handlers_test.go`：认证接口 HTTP 级测试。
- `frontend/src/api/client.js`：前端 API 调用封装。
- `frontend/src/composables/useAuth.js`：认证状态管理。
- `frontend/src/composables/useFiles.js`：文件列表与操作状态管理。
- `frontend/src/components/*`：文件列表、工具栏、预览、登录弹窗、上传弹窗等组件。
- `README.md`：项目总览、启动方式、环境变量、部署说明。
- `docs/deployment.md`：部署与配置说明。
- `docs/api.md`：主要接口说明。

---

## 任务 1：接入安全基线并封堵已知风险

**文件：**
- 修改：`main.go`
- 修改：`users/handlers.go`
- 修改：`users/security.go`
- 修改：`users/ratelimit.go`
- 测试：`users/session_test.go`
- 新增：`server/auth_handlers_test.go`
- 文档：`README.md`

- [ ] **步骤 1：先补失败测试，覆盖未接入的安全行为**
  - 为以下场景编写 HTTP 级测试：
    - 未配置 `NAS_JWT_SECRET` 时服务启动失败。
    - 不在白名单内的 `Origin` 访问登录接口被拒绝。
    - 短时间内连续多次错误登录触发限流并返回 `429`。
  - 建议命令：`go test ./users ./server -run 'Test(Auth|Security|RateLimit)' -v`
  - 预期：新增测试先失败，暴露当前未接入问题。

- [ ] **步骤 2：把 `ValidateSecurityConfig()` 接入服务启动流程**
  - 在服务启动前校验 `NAS_JWT_SECRET`。
  - 缺失或仍为默认值时直接终止启动。

- [ ] **步骤 3：替换宽松 CORS 为严格 CORS**
  - 停止使用 `main.go` 和 `users/handlers.go` 中各自复制的 `addCorsHeaders`。
  - 统一改为 `users.AddCORSHeaders()`。
  - 对所有有副作用的请求接入 `users.EnsureAllowedOrigin()`。

- [ ] **步骤 4：接入登录限流**
  - 在注册、登录、改密等敏感认证入口接入限流判定。
  - 记录 `Retry-After`。
  - 修正 `ratelimit.go` 中未覆盖的异常路径。

- [ ] **步骤 5：更新项目文档中的安全配置项**
  - 在 `README.md` 写清楚：
    - `NAS_JWT_SECRET`
    - `NAS_ALLOWED_ORIGINS`
    - `NAS_COOKIE_SECURE`
    - `NAS_SESSION_TTL_SECONDS`
    - `NAS_REMEMBER_ME_TTL_SECONDS`

- [ ] **步骤 6：运行验证并提交**
  - 运行：`go test ./...`
  - 运行：`cmd /c npm run build`（若前端接口常量有改动）
  - Commit：`fix(security): 接入 JWT 配置校验与严格跨域控制`

---

## 任务 2：为 HTTP 服务补充超时、上传限制与优雅关闭

**文件：**
- 修改：`main.go`
- 新增：`server/http_server.go`
- 新增：`server/file_handlers_test.go`
- 文档：`README.md`

- [ ] **步骤 1：补测试覆盖 server timeout / upload limit 的行为约束**
  - 为上传接口增加超大请求测试。
  - 为服务构造增加配置测试，确保 timeout 不为空值。

- [ ] **步骤 2：引入 `http.Server` 显式配置**
  - 增加：`ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout`。
  - 实现基于信号的优雅关闭。

- [ ] **步骤 3：为上传请求增加明确的大小限制**
  - 在 `ParseMultipartForm` 之外，使用 `http.MaxBytesReader` 或等效机制限制请求体。
  - 将限制做成环境变量，例如 `NAS_MAX_UPLOAD_BYTES`。

- [ ] **步骤 4：补文档**
  - 写明默认上传限制与可调参数。
  - 写明 timeout 配置的默认值。

- [ ] **步骤 5：运行验证并提交**
  - 运行：`go test ./...`
  - Commit：`feat(server): 增加超时控制与上传大小限制`

---

## 任务 3：修复文件系统与元数据更新的一致性问题

**文件：**
- 修改：`main.go`
- 修改：`metadata/store.go`
- 测试：`metadata/store_test.go`
- 新增：`server/file_handlers_test.go`

- [ ] **步骤 1：先写失败测试，复现文件操作成功但元数据失败的场景**
  - 覆盖上传、建目录、删除、重命名四类操作。
  - 断言不能再出现“物理状态成功、元数据静默失败”的不可控状态。

- [ ] **步骤 2：选定一致性策略并固化实现**
  - 推荐优先实现“最终一致 + 明确修复机制”：
    - 文件操作成功但元数据失败时，返回错误并记录可恢复任务；或
    - 立即触发针对目标目录的元数据重建。
  - 如果你倾向于强一致，也可以改为物理操作失败回滚，但本地文件系统回滚复杂度更高。

- [ ] **步骤 3：为目录级重建提供明确入口**
  - 提供内部函数：按用户、按目录重新扫描并修复 metadata。
  - 复用 `ImportUserTreeFromAdapter` / `SyncDirectorySnapshot`，避免写第二套同步逻辑。

- [ ] **步骤 4：把静默日志升级为可观测错误**
  - 不能只写日志。
  - 必须有返回状态、修复动作或重试记录。

- [ ] **步骤 5：运行验证并提交**
  - 运行：`go test ./...`
  - Commit：`fix(metadata): 修复文件操作与元数据不一致问题`

---

## 任务 4：补齐关键 HTTP handler 测试

**文件：**
- 新增：`server/auth_handlers_test.go`
- 新增：`server/file_handlers_test.go`
- 修改：必要时增加测试辅助文件

- [ ] **步骤 1：建立可复用的测试基座**
  - 使用临时目录创建隔离的存储根目录。
  - 使用临时 SQLite 文件创建隔离的元数据存储。
  - 使用 `httptest` 构建完整请求。

- [ ] **步骤 2：覆盖认证接口**
  - 注册成功 / 重复用户名。
  - 登录成功 / 错误密码 / 限流。
  - Cookie 恢复会话。
  - 修改密码成功 / 旧密码错误。

- [ ] **步骤 3：覆盖文件接口**
  - 列表、分页、搜索、排序。
  - 上传、下载、删除、重命名。
  - 越权路径被拒绝。
  - 不支持的预览类型被拒绝。

- [ ] **步骤 4：覆盖异常路径**
  - 缺失参数。
  - 非法文件名。
  - 目录下载。
  - 元数据异常。

- [ ] **步骤 5：运行验证并提交**
  - 运行：`go test ./... -run 'Test(Auth|File|Handler)' -v`
  - 运行：`go test ./...`
  - Commit：`test(server): 补充认证与文件接口集成测试`

---

## 任务 5：拆分后端入口，降低 `main.go` 复杂度

**文件：**
- 修改：`main.go`
- 新增：`server/router.go`
- 新增：`server/file_handlers.go`
- 新增：`server/startup.go`
- 新增：`server/response.go`

- [ ] **步骤 1：先移动不改行为的代码**
  - 把路由注册从 `main.go` 抽到 `server/router.go`。
  - 把启动配置日志抽到 `server/startup.go`。
  - 保持外部行为不变。

- [ ] **步骤 2：抽离文件 handler**
  - 将 `handleFiles / handleUpload / handleDownload / handleMkdir / handleDelete / handleRename / handlePreview` 移到独立文件。
  - 避免在第一轮重构里修改业务逻辑。

- [ ] **步骤 3：统一响应和公共辅助逻辑**
  - 统一 JSON 响应。
  - 统一路径归一化与分页参数解析。
  - 避免在多个文件里保留重复 `addCorsHeaders`。

- [ ] **步骤 4：运行验证并提交**
  - 运行：`go test ./...`
  - Commit：`refactor(server): 拆分入口与文件处理逻辑`

---

## 任务 6：拆分前端 `App.vue`

**文件：**
- 修改：`frontend/src/App.vue`
- 新增：`frontend/src/api/client.js`
- 新增：`frontend/src/composables/useAuth.js`
- 新增：`frontend/src/composables/useFiles.js`
- 新增：`frontend/src/components/*.vue`

- [ ] **步骤 1：先抽 API 调用层**
  - 把 `fetch` 调用集中到 `frontend/src/api/client.js`。
  - 统一错误处理、`credentials: 'include'`、JSON 解析。

- [ ] **步骤 2：抽状态逻辑**
  - 将认证逻辑抽为 `useAuth`。
  - 将文件列表与文件操作抽为 `useFiles`。

- [ ] **步骤 3：拆 UI 组件**
  - 文件工具栏。
  - 文件列表 / 卡片视图。
  - 登录弹窗 / 注册弹窗。
  - 上传、预览、重命名、删除确认弹窗。

- [ ] **步骤 4：保持功能等价后再做小优化**
  - 拆分阶段不引入新功能。
  - 仅修正因拆分引发的 UI 问题。

- [ ] **步骤 5：运行验证并提交**
  - 运行：`cmd /c npm run build`
  - Commit：`refactor(frontend): 拆分 App.vue 为 composable 与组件`

---

## 任务 7：补齐项目文档

**文件：**
- 新增：`README.md`
- 新增：`docs/deployment.md`
- 新增：`docs/api.md`

- [ ] **步骤 1：编写 README**
  - 写清楚项目定位、现有能力、启动方法、目录结构。

- [ ] **步骤 2：编写部署文档**
  - 写清楚后端启动、前端构建、静态资源目录、环境变量与生产部署建议。

- [ ] **步骤 3：编写 API 文档**
  - 覆盖认证与文件管理接口。
  - 标明认证方式、请求字段、错误码与示例。

- [ ] **步骤 4：运行验证并提交**
  - 自检文档命令与路径是否可用。
  - Commit：`docs: 补充项目说明、部署与接口文档`

---

## 任务 8：补齐 NAS 体验型能力（第二阶段）

**文件：**
- 修改：`metadata/store.go`
- 修改：后端文件 handler 与前端文件列表组件
- 新增：相关测试与页面组件

- [ ] **步骤 1：实现批量操作**
  - 批量删除。
  - 批量下载（可先做 zip 打包）。
  - 批量移动 / 重命名可后置。

- [ ] **步骤 2：实现回收站**
  - 优先使用 metadata 的软删除能力，而非直接物理删除。
  - 增加恢复与彻底删除。

- [ ] **步骤 3：实现空间统计与配额**
  - 用 `users` 表中的 `quota_bytes`、`used_bytes` 字段。
  - 上传前做配额校验。

- [ ] **步骤 4：实现审计日志**
  - 把登录、上传、下载、删除、重命名写入 `audit_logs`。
  - 前端增加只读审计视图。

- [ ] **步骤 5：运行验证并提交**
  - 运行：`go test ./...`
  - 运行：`cmd /c npm run build`
  - Commit：按功能拆分提交，避免一次性大提交。

---

## 执行顺序建议

### 推荐顺序
1. 任务 1：安全基线
2. 任务 2：HTTP 服务治理
3. 任务 3：一致性修复
4. 任务 4：测试补强
5. 任务 5：后端拆分
6. 任务 6：前端拆分
7. 任务 7：文档补齐
8. 任务 8：体验增强

### 不建议的顺序
- 不要在安全和一致性问题未解决前，先做分享链接、WebDAV、分片上传这类扩展功能。
- 不要在没有 HTTP 级测试护栏时大规模重构。

---

## 验证基线

每完成一个任务，至少执行以下验证：

```powershell
go test ./...
```

前端改动后额外执行：

```powershell
cmd /c npm run build
```

如果涉及认证、安全、上传、元数据同步逻辑，必须补充对应的 HTTP / 集成测试后再合并。

---

## 风险与取舍说明

- **最高优先级风险**：默认 JWT 密钥、宽松 CORS、元数据静默失败。
- **当前最大工程风险**：`main.go` 与 `App.vue` 体积继续膨胀，后续功能会越来越难加。
- **当前最大产品风险**：虽然功能齐全，但上传限制、配额、审计、回收站等能力缺失，作为 NAS 长期运行会很快碰到上限。

---

## 完成标准

当满足以下条件时，可认为本轮工程治理完成：

- 生产环境必须显式配置 `NAS_JWT_SECRET`。
- 认证和有副作用的接口具备基础防滥用保护。
- 文件操作与 metadata 不再静默失配。
- 关键 handler 具备 HTTP 级自动化测试。
- `main.go` 与 `App.vue` 完成第一轮职责拆分。
- README、部署说明、API 文档可供第三方独立启动项目。

---

## 交接说明

本计划面向“先收口工程风险，再扩展功能”的路线。若下一步直接执行，建议先从 **任务 1 + 任务 2** 开始，避免继续在不安全的基线上叠加新功能。
