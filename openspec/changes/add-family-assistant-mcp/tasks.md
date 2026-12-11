# Tasks

## 1. Go 权限模型与迁移

- [x] 1.1 新增 `002_family_access_control.sql`：创建 `families`、`users`、`api_tokens`，插入 `legacy` 家庭，为 `items` 增加 `family_id` 和家庭索引；验证 `go test ./internal/infrastructure/persistence/sqlite` 覆盖新库迁移和已有物品回填。
- [x] 1.2 为 `Item`、`NewParams`、`CreateCommand`、`SearchFilter`、`ExpiringFilter` 增加 `FamilyID` 字段并更新现有调用；验证 `go test ./internal/domain/item ./internal/application/item` 通过。
- [x] 1.3 实现 Token 生成/哈希工具和 SQLite 认证仓储（认证、创建家庭/用户/Token、撤销 Token）；验证仓储测试覆盖有效、无效、撤销 Token 和哈希存储。
- [x] 1.4 新增 `cmd/frmctl`，支持 `bootstrap`（创建家庭/用户/Token，可选 `--claim-legacy`）和 `token revoke`；用临时数据库执行命令，验证输出 Token 只出现一次且数据库不保存明文。
- [x] 1.5 更新 Go 镜像构建以包含 `frmctl`，并编写 `docs/auth.md` 说明 Token 模型、bootstrap、撤销和 legacy 数据归属；验证文档中的命令可执行。

## 2. Go 认证中间件与 API 契约

- [x] 2.1 新增 Bearer Token 认证中间件，解析 Token、查询家庭/用户并写入请求上下文，只挂载到 `/api/v1/items` 路由组；验证缺失/无效/撤销 Token 返回 `401`，健康检查保持公开。
- [x] 2.2 更新创建物品 Handler，从认证上下文取得 `FamilyID` 并写入命令，禁止从 JSON 读取 `family_id`；验证创建测试携带 Token 且新物品归属正确家庭。
- [x] 2.3 更新 OpenAPI：增加 `bearerAuth` security scheme、物品 API 的 `401` 响应和 `family_id` 不出现在请求/响应中的约束；验证 `go test ./api/...` 契约测试通过。
- [x] 2.4 增加跨家庭 HTTP 测试：家庭 A/B 各自创建物品，A 的查询和临期请求不返回 B 的数据，伪造 `family_id` 不生效；验证 `go test ./internal/interfaces/http` 通过。

## 3. Go 查询 API

- [x] 3.1 实现应用层和 SQLite 的 `Search`：名称模糊、分类/位置精确、家庭过滤、分页和总数；验证仓储/应用测试覆盖组合条件、空结果和分页边界。
- [x] 3.2 实现应用层和 SQLite 的 `ListExpiring`：`within_days` 默认 30、家庭过滤、分类过滤、排除无保质期物品和到期日排序；验证测试覆盖窗口边界和空结果。
- [x] 3.3 更新 HTTP 查询 Handler 断言认证上下文并返回统一分页结果；验证 `GET /api/v1/items` 和 `/expiring` 在有效 Token 下返回 `200`，无效 Token 返回 `401`。
- [x] 3.4 更新 OpenAPI 和 `api/mcp-tools.json` 中 `search_items`、`list_expiring_items` 的状态与认证说明，保留 `get_item` 的 `501`；验证 `go test ./api/...` 通过。

## 4. Python 助手基础能力

- [x] 4.1 创建 `assistant/` Python 包、`pyproject.toml`、Dockerfile 和配置模块（`DEEPSEEK_API_KEY`、`FRM_BASE_URL`、`MCP_PORT`、`ASSISTANT_DB_PATH`、`SESSION_TTL_MINUTES`）；验证依赖安装、模块导入和 `python -m compileall`。
- [x] 4.2 实现 Go API 客户端：从当前请求绑定 Bearer Token，调用搜索/临期接口，映射 `401`、`5xx` 和超时；用 `httpx.MockTransport` 验证请求头、查询参数和错误转换。
- [x] 4.3 实现 SQLite 会话存储：按 `owner_hash` 隔离会话、保存最近消息、执行 TTL 清理；验证同一 Token 可续会话、不同 Token 不能读取同一 `session_id`。
- [x] 4.4 实现 LangChain 内部工具 `search_items`、`list_expiring_items`，将 Agent 参数映射到 Go API；验证工具测试覆盖名称、分类、位置、天数和分页参数。
- [x] 4.5 使用 `create_agent` + `ChatDeepSeek` 和只读系统提示实现单 Agent；用 fake chat model 验证工具调用、空结果、查询失败和“不编造结果”的最终回答。
- [x] 4.6 使用 FastMCP 实现 server `family_assistant` 和工具 `management`（OpenCode 显示为 `family_assistant_management`）以及 `/mcp` streamable HTTP 端点，读取 `Authorization` 与 `_meta["ai.opencode/sessionID"]`，返回 `answer`/`session_id`；验证 MCP 测试客户端可调用并覆盖缺失/无效 Token。
- [x] 4.7 新增 OpenCode V2 `mcp.servers.family_assistant` 配置示例（`codemode: false`）和 `docs/assistant.md`，说明 `FRM_API_TOKEN`、工具名 `family_assistant_management` 和仅 MCP 的边界；验证配置 JSON 可解析并记录 `opencode mcp list` 的连接步骤。

## 5. Docker Compose 与集成

- [x] 5.1 在 `docker-compose.yml` 增加 `assistant` 服务、端口 8090、内部 `FRM_BASE_URL`、DeepSeek 环境变量、`assistant-data` 卷和健康检查；验证 `docker compose config` 解析通过。
- [x] 5.2 构建并启动 Go + assistant，使用两个家庭 Token 通过 MCP 查询，验证各自只能看到本家庭物品；关闭 Go 或使用无效 Token，验证返回明确失败提示且不编造结果。
- [x] 5.3 更新 `README.md`、`docs/architecture.md` 和部署说明，写清迁移、Token、Compose、OpenCode 配置、LangChain/LangGraph 边界；验证文档中的命令和链接可执行。

## Workflow follow-up

- 实现完成并通过评审后，运行 `/opsx-verify`，再归档该 change。
