# myproject

一个基�?**Go + Vue 3 + Vite** 的轻�?NAS / 文件管理系统原型，支持：

- 用户注册 / 登录 / 登出
- 基于 JWT + HttpOnly Cookie 的认�?- 文件列表浏览
- 文件上传 / 下载
- 新建目录
- 删除 / 重命�?- 图片 / 文本预览
- SQLite 元数据索�?
## 目录结构

```text
.
├─main.go                # 后端入口
├─http_helpers.go        # HTTP/安全辅助方法
├─users/                 # 用户、认证、会话、安全、限�?├─metadata/              # SQLite 元数据层
├─filestore/             # 本地文件系统适配�?├─frontend/              # Vue 3 前端
├─storage/               # 默认用户文件存储目录
├─data/                  # SQLite 数据目录
└─docs/                  # 额外文档
```

## 运行环境

- Go 1.24+
- Node.js 20+
- npm 10+

## 后端启动

### 1. 配置环境变量

**必须配置�?*

```powershell
$env:NAS_JWT_SECRET="replace-with-a-long-random-secret"
```

如果 `NAS_JWT_SECRET` 为空或仍是默认值，服务会拒绝启动�?
### 2. 可选环境变�?
```powershell
$env:NAS_PORT="8888"
$env:NAS_STORAGE_ROOT="./storage"
$env:NAS_USERS_FILE="./users.json"
$env:NAS_DB_PATH="./data/nas.db"
$env:NAS_ALLOWED_ORIGINS="http://localhost:5173,http://127.0.0.1:5173"
$env:NAS_MAX_UPLOAD_BYTES="268435456"
$env:NAS_SESSION_COOKIE="nas_session"
$env:NAS_COOKIE_SECURE="false"
```

### 3. 启动后端

```powershell
go run .
```

或：

```powershell
go build -o nas.exe .
.\nas.exe
```

默认监听�?
- `http://localhost:8888`

## 前端启动

```powershell
cd frontend
npm install
npm run dev
```

默认开发地址通常是：

- `http://localhost:5173`

生产构建�?
```powershell
cd frontend
npm run build
```

## 测试

后端测试�?
```powershell
go test ./...
```

代码格式化：

```powershell
gofmt -w .
```

## 当前安全策略

当前版本已具备以下基础安全改进�?
- 启动时强制校�?`NAS_JWT_SECRET`
- Cookie 使用 `HttpOnly + SameSite=Strict`
- 基础安全响应头：
  - `X-Content-Type-Options: nosniff`
  - `X-Frame-Options: DENY`
  - `Referrer-Policy: same-origin`
- 更严格的 CORS 策略
- 对写操作进行 `Origin/Referer` 校验
- 认证接口基础限流
- 上传接口增加请求体大小限�?- 文件路径访问继续限制在用户主目录�?
## 部署注意事项

1. **不要使用默认密钥**
   - `NAS_JWT_SECRET` 必须设置为高强度随机值�?
2. **生产环境请启�?HTTPS**
   - 并将�?   ```powershell
   $env:NAS_COOKIE_SECURE="true"
   ```

3. **严格配置允许来源**
   - 生产环境必须设置�?   ```powershell
   $env:NAS_ALLOWED_ORIGINS="https://your-domain.example"
   ```

4. **按需调大上传限制**
   - 默认 `NAS_MAX_UPLOAD_BYTES` �?256 MiB�?   - 如果你要支持大文件上传，建议后续改为分片上传或断点续传�?
5. **不要�?storage/data/users.json 暴露�?Web 服务器静态目�?*

## 当前已知限制

- 仍以本地文件系统为主，未支持对象存储
- 还没有回收站
- 还没有批量操�?- 还没有分享链�?- 还没有管理员后台
- 大文件上传能力仍然偏基础
- 前端 `App.vue` 仍较大，后续建议拆组�?
## 后续建议优先�?
### P0
- 回收�?/ 软删�?- 更完善的登录审计
- 认证限流持久�?可配置化
- 更精细的错误码和统一日志

### P1
- 批量删除 / 批量下载
- 复制 / 移动
- PDF / 视频 / 音频预览
- 空间统计 / 用户配额

### P2
- 分享链接
- 管理员后�?- 操作审计页面
- 前端组件化重�?