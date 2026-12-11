# 架构设计

## 1. 目标与现状

系统由两个可独立部署的服务组成：

```text
OpenCode
  -> Python assistant（MCP Server + LangChain Agent + 会话库）
  -> Go frm（认证、业务规则、查询、SQLite）
```

当前已实现：

- Bearer Token 认证与多家庭隔离；
- `create_item`、`search_items`、`list_expiring_items`；
- MCP 工具 `family_assistant_management`，通过 DeepSeek 单 Agent 查询真实数据；
- Docker Compose 的 `frm` + `assistant` 服务。

`get_item`、`move_item`、`adjust_quantity` 仍返回 `501`；第一阶段不包含创建/草稿/确认
和 Web 聊天页面。

## 2. 技术选型

| 决策 | 选择 | 理由 |
| --- | --- | --- |
| Go Web 框架 | Gin | 路由/中间件简单，无需 protoc/wire |
| 业务数据库 | SQLite + `modernc.org/sqlite` | 纯 Go，无 CGO，单机部署简单 |
| Go 日志 | `log/slog` | 结构化、零额外依赖 |
| 助手 | Python 3.12 + LangChain `create_agent` | 单 Agent + 工具调用足够第一阶段 |
| 模型 | DeepSeek `deepseek-chat` | 通过 `DEEPSEEK_API_KEY` 配置 |
| MCP | Python `mcp` SDK / FastMCP | Streamable HTTP，OpenCode 原生支持 |
| 部署 | Docker Compose | Go 与 Python 分别构建、独立重启 |

## 3. 服务边界

| 服务 | 负责 | 不负责 |
| --- | --- | --- |
| OpenCode | 用户对话、调用 MCP、展示结果 | 不直接访问 Go API |
| Python assistant | MCP 协议、Agent、工具编排、会话历史 | 不直接访问业务 SQLite，不判断家庭权限 |
| Go `frm` | Token 认证、家庭过滤、业务规则、SQLite | 不实现 Agent/MCP |

Python 只通过 Go HTTP API 取数，Go 是业务数据的唯一事实来源。

## 4. Go 分层与依赖方向

```text
interfaces/http  →  application  →  domain
       │                  │            ▲
       └────────── infrastructure ─────┘
```

- `internal/domain/item`：Item 聚合、FamilyID、值对象、仓储端口。
- `internal/domain/access`：Principal、家庭/用户/Token 实体和认证端口。
- `internal/application/item`：创建、搜索、临期查询用例。
- `internal/infrastructure/persistence/sqlite`：Item/Auth 仓储、迁移。
- `internal/interfaces/http`：Gin Handler、DTO、认证中间件、响应包络。
- `cmd/server`：组装根；`cmd/frmctl`：家庭/Token 管理命令。

## 5. 领域模型

`Item` 聚合：

| 字段 | 说明 |
| --- | --- |
| `ID` | 物品唯一标识 |
| `FamilyID` | 所属家庭，从认证 Token 派生 |
| `Name` / `Category` / `Location` | 名称、分类、位置 |
| `Quantity` | 数量 + 单位值对象 |
| `ExpiryDate` / `PurchasedAt` | 可空日期 |
| `Notes` | 备注 |
| `CreatedAt` / `UpdatedAt` | 审计时间 |

不变量：

- 名称、`FamilyID` 必填；
- 数量非负；数量大于 0 时单位必填；
- 保质期不得早于购买日期；
- 字段去除首尾空白。

`access.Principal` 由 Token 解析得到，包含 `TokenID`、`UserID`、`FamilyID`。

## 6. 认证与家庭隔离

流程：

```text
Authorization: Bearer frm_...
  -> SHA-256(token)
  -> api_tokens JOIN users JOIN families
  -> Principal{TokenID, UserID, FamilyID}
  -> Handler 使用 Principal.FamilyID
```

- 只有 `/healthz`、`/readyz` 公开；`/api/v1/items` 全部要求 Token。
- 请求中的 `family_id` 被忽略，不能覆盖 Token 家庭。
- Token 只保存哈希；`frmctl bootstrap` 只显示一次明文。
- `frmctl token revoke` 撤销后立即返回 `401`。
- 现有物品在迁移时进入 `legacy` 家庭，可用 `--claim-legacy` 重新归属。

## 7. 用例与 API 状态

| 工具 | 应用方法 | HTTP | 状态 |
| --- | --- | --- | --- |
| `search_items` | `Service.Search` | `GET /api/v1/items` | `200` |
| `get_item` | `Service.Get` | `GET /api/v1/items/{id}` | `501` |
| `list_expiring_items` | `Service.ListExpiring` | `GET /api/v1/items/expiring` | `200` |
| `create_item` | `Service.Create` | `POST /api/v1/items` | `201` |
| `move_item` | `Service.Move` | `PATCH .../location` | `501` |
| `adjust_quantity` | `Service.AdjustQuantity` | `POST .../quantity-adjustments` | `501` |

搜索语义：

- `name` 模糊匹配，`category`/`location` 精确匹配，条件 AND；
- 分页 `page`/`page_size`，返回 `total`；
- 所有 SQL 都带 `family_id = ?`。

临期语义：

- `within_days` 默认 30；
- 只返回有 `expiry_date` 且 `expiry_date <= now + within_days` 的物品；
- 可按分类过滤，按到期日升序。

## 8. 请求流程

```text
GET /api/v1/items?name=电池
  -> RequestID / Recovery / AccessLog
  -> Auth middleware: token -> Principal
  -> ItemHandler.Search: query.FamilyID = Principal.FamilyID
  -> ItemService.Search
  -> ItemRepository.Search: family_id + filters + LIMIT/OFFSET
  <- ListResult
  <- 200 {"data": {...}, "request_id": "..."}
```

创建流程：

```text
POST /api/v1/items
  -> Auth middleware
  -> Handler: command.FamilyID = Principal.FamilyID
  -> Service.Create: ID/time + domain.New
  -> Repository.Create: single INSERT
  <- 201
```

## 9. 数据模型

### items

`002_family_access_control.sql` 在 `001_init.sql` 基础上增加 `family_id`：

```sql
ALTER TABLE items ADD COLUMN family_id TEXT NOT NULL DEFAULT 'legacy';
CREATE INDEX idx_items_family_name ON items (family_id, name);
CREATE INDEX idx_items_family_expiry ON items (family_id, expiry_date);
```

日期使用 RFC3339 文本；数量 CHECK 非负；WAL、`busy_timeout`、单连接。

### families / users / api_tokens

```text
families(id, name, created_at)
users(id, family_id, name, created_at)
api_tokens(id, family_id, user_id, token_hash, token_prefix,
           created_at, last_used_at, revoked_at)
```

- `api_tokens.token_hash` 唯一；
- `legacy` 家庭由迁移创建；
- Token 明文不落库。

## 10. Python assistant

目录：

```text
assistant/
├── pyproject.toml
├── uv.lock
├── Dockerfile
├── src/family_assistant/
│   ├── config.py
│   ├── api_client.py
│   ├── tools.py
│   ├── sessions.py
│   ├── agent.py
│   ├── prompts.py
│   └── mcp_server.py
└── tests/
```

### MCP

- server 名：`family_assistant`；
- tool 名：`management`；
- OpenCode 显示：`family_assistant_management`（`<server>_<tool>`）；
- 端点：`http://host:8090/mcp`；
- `Authorization: Bearer <family token>` 从 MCP 请求头读取，并转发给 Go；
- 工具参数只有 `message` 和可选 `session_id`，Token/家庭 ID 不进入模型。

### Agent

- `langchain.agents.create_agent` + `ChatDeepSeek`；
- 两个内部工具：`search_items`、`list_expiring_items`；
- 工具闭包绑定当前 Token，调用 Go API；
- 系统提示要求只使用工具结果，禁止编造，查询失败/空结果明确说明；
- 只读，遇到创建/移动/调整库存请求时说明暂不支持。

### 会话

- `assistant.db`（独立于业务 SQLite）；
- `assistant_sessions(id, owner_hash, ...)`，`owner_hash = SHA-256(token)`；
- 同一 `session_id` 在不同家庭下不会复用历史；
- 最多保留最近 20 条消息，按 TTL 清理；
- 会话标识优先使用工具参数，其次 OpenCode `_meta["ai.opencode/sessionID"]`，最后生成 UUID。

## 11. LangChain 与 LangGraph 边界

第一阶段使用 LangChain `create_agent`，不直接编写 LangGraph 图或使用 graph checkpointer。
LangChain 1.x 的 agent 运行时内部依赖 LangGraph，但它是实现细节。

后续需要以下能力时显式使用 LangGraph：

- 创建物品的草稿/确认/提交审批流；
- human-in-the-loop 中断与恢复；
- 草稿版本、确认幂等、持久化 checkpoint；
- 多 Agent、条件路由、重试、并行工具。

## 12. 错误模型

| HTTP | 错误码 | 场景 |
| --- | --- | --- |
| 400 | `INVALID_ARGUMENT` | 参数/领域校验失败 |
| 401 | `UNAUTHORIZED` | Token 缺失、无效、撤销 |
| 404 | `ITEM_NOT_FOUND` | 物品不存在 |
| 404 | `NOT_FOUND` | 路由不存在 |
| 405 | `METHOD_NOT_ALLOWED` | 方法不支持 |
| 501 | `NOT_IMPLEMENTED` | `get_item`/`move_item`/`adjust_quantity` |
| 503 | `NOT_READY` | 数据库不可用 |
| 500 | `INTERNAL_ERROR` | 未预期错误 |

Assistant 会把认证失败、超时、`5xx` 和空结果转换为明确回答，不返回编造数据。

## 13. 部署

`docker-compose.yml` 包含：

- `frm`：Go 服务，`/data/family.db`，需要 `frmctl bootstrap` 初始化 Token；
- `assistant`：Python 服务，端口 8090，`FRM_BASE_URL=http://frm:8080`，
  `DEEPSEEK_API_KEY`，`assistant-data:/data/assistant.db`；
- OpenCode 通过 `family_assistant` 远程 MCP 连接 8090，并在请求头传 Token。

SQLite 是嵌入式文件数据库；业务库与会话库分离，均不应放在 NFS 等网络文件系统上。

## 14. 后续迭代

1. 实现 `get_item`、`move_item`、`adjust_quantity`。
2. 增加创建/草稿/确认流程，并评估 LangGraph。
3. 增加 Web `/chat` 或前端聊天页面（当前仅 MCP）。
4. 补充调整流水、分类字典、图片、导入导出、可观测性。
