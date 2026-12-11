# Design

## Context

参见 `proposal.md` 的动机。当前代码与约束：

- Go 服务使用 Gin、SQLite、DDD 四层；已有 `create_item`，但 `search_items`、`get_item`、`list_expiring_items` 仍是 `501`，仓储查询也是占位实现。
- 项目没有用户、家庭、Token、认证中间件或 `family_id`；现有 API 全部匿名可访问。
- 没有 Python、LangChain、MCP Server；`api/mcp-tools.json` 只是 HTTP 契约清单，不是可运行的 MCP 服务。
- 没有 Web 前端。按本次选择，第一阶段只提供 MCP，OpenCode 是唯一对话入口。
- 用户已确认：多家庭共用一套 Go 服务；第一阶段只读查询，不做创建/草稿/确认。

## Goals / Non-Goals

**Goals:**

- 建立最小但真实的多家庭鉴权与数据隔离，Token 不暴露给模型。
- 让家庭助手能通过真实 Go API 返回物品和临期物品结果。
- 在同一个 Python 容器中提供 MCP Server 和 LangChain Agent。
- 用 OpenCode 的远程 MCP + Authorization 头完成端到端接入。
- 对查询失败、空结果、鉴权失败给出明确且不编造的响应。
- 通过测试固定权限隔离、工具参数映射、失败路径和会话隔离。

**Non-Goals:**

- 不实现创建/草稿/确认、`get_item`、移动位置、库存调整。
- 不新增 HTTP `/chat` 或 Web 聊天页面。
- 不直接编写 LangGraph 图或 checkpointer，不做多 Agent、OAuth、细粒度角色权限。
- 不在本阶段实现 Token 轮换 UI、审计日志或限流。

## Decisions

### 1. 使用不透明 API Token，而不是 JWT

新增：

```text
families(id, name, created_at)
users(id, family_id, name, created_at)
api_tokens(id, family_id, user_id, token_hash, token_prefix, created_at, last_used_at, revoked_at)
items.family_id
```

Token 格式为 `frm_<random>`，数据库只保存 SHA-256 哈希和前缀。Go 认证中间件读取 `Authorization: Bearer`，哈希后查询未撤销 Token，解析出 `user_id`/`family_id` 并写入请求上下文。

理由：不透明 Token 可立即撤销，不需要密钥轮换或 JWT claim 设计；适合当前单服务、多家庭、无外部 IdP 的规模。JWT 作为备选被拒绝：会引入签名密钥管理、过期刷新和撤销列表，第一阶段没有收益。

### 2. 认证覆盖所有物品 API，家庭 ID 只从 Token 派生

`/api/v1/items` 路由组统一挂认证中间件；`/healthz`、`/readyz` 保持公开。Handler 不从 query/body 读取 `family_id`；即使客户端传入也忽略。`SearchFilter`、`ExpiringFilter` 和 `CreateCommand` 增加 `FamilyID`，由 Handler 从认证上下文填入。

**BREAKING**：现有匿名客户端会收到 `401 UNAUTHORIZED`。这是满足家庭隔离的必要代价。

### 3. 迁移采用“legacy 家庭 + 默认 family_id”

新增 `002_family_access_control.sql`：

1. 创建 `families`、`users`、`api_tokens` 及索引。
2. 插入固定 `legacy` 家庭。
3. `ALTER TABLE items ADD COLUMN family_id TEXT NOT NULL DEFAULT 'legacy'`。
4. 创建 `(family_id, name)`、`(family_id, expiry_date)` 索引。

理由：SQLite 对已有表添加带常量默认值的列成本低，并且能保留现有物品；不做表重建，避免复制/重命名期间的数据风险。代价是 `family_id` 的外键约束由应用保证，后续可单独做一次表重建迁移补上 FK。

`frmctl bootstrap --family ... --user ... [--claim-legacy]` 创建家庭/用户/Token；`--claim-legacy` 将 `family_id='legacy'` 的现有物品归入新家庭。Token 明文只在命令输出中出现一次。`frmctl token revoke <id>` 撤销 Token。

### 4. 查询 API 在仓储层强制家庭过滤

`Search` 和 `ListExpiring` 的 SQL 都包含 `WHERE family_id = ?`，并在应用层/仓储层强制执行：

- 搜索：`name LIKE ? ESCAPE '\'`（转义 `%`/`_`）、`category = ?`、`location = ?`，条件用 AND 组合；`ORDER BY created_at DESC, id DESC`；分页使用 `LIMIT/OFFSET`，同时执行 `COUNT(*)` 返回 `total`。
- 临期：`expiry_date IS NOT NULL AND expiry_date <= ?`；`within_days` 默认 30，截止时间取 `now.UTC().AddDate(0, 0, days)`；`ORDER BY expiry_date ASC, id ASC`；分类可选。
- 读取时把 RFC3339 文本转回 `*time.Time`，复用统一的 `scanItem` helper。

`get_item` 不在本次实现；但 `/api/v1/items/{id}` 仍受认证保护，继续返回 `501`。

### 5. Python 服务：FastMCP + LangChain 同一容器

新增 `assistant/` 服务：

```text
assistant/
├── pyproject.toml
├── Dockerfile
├── src/family_assistant/
│   ├── config.py        # 环境变量
│   ├── api_client.py    # Go API + Bearer Token
│   ├── tools.py         # search_items / list_expiring_items
│   ├── sessions.py      # SQLite 会话历史
│   ├── agent.py         # create_agent + DeepSeek
│   ├── prompts.py       # 只基于工具结果回答
│   └── mcp_server.py    # FastMCP + streamable HTTP
└── tests/
```

MCP Server 使用官方 `mcp` Python SDK 的 FastMCP，监听 `0.0.0.0:8090/mcp`。server 名为 `family_assistant`，只暴露一个工具 `management`；OpenCode 按 `<server>_<tool>` 规则将其显示为 `family_assistant_management`。不提供 HTTP `/chat`；OpenCode 是唯一客户端。

### 6. Token 通过 MCP HTTP 头透传，不进入模型上下文

OpenCode V2 的远程 MCP 配置：

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "family_assistant": {
        "type": "remote",
        "url": "http://127.0.0.1:8090/mcp",
        "oauth": false,
        "codemode": false,
        "headers": {
          "Authorization": "Bearer {env:FRM_API_TOKEN}"
        }
      }
    }
  }
}
```

Python 从 MCP 请求头读取 `Authorization`，原样转发给 Go API。`management` 工具的模型可见参数只有 `message` 和可选 `session_id`，没有 Token 或 `family_id`。`codemode: false` 使 OpenCode 以扁平名称 `family_assistant_management` 暴露工具；默认 Code Mode 下路径会是 `tools.family_assistant.management`。本地 stdio 调试时允许用 `FRM_API_TOKEN` 环境变量作为回退；生产 Compose 使用远程 MCP，不把家庭 Token 写进 assistant 容器。

OpenCode 会发送 `_meta["ai.opencode/sessionID"]`；Python 优先使用工具参数 `session_id`，其次使用该元数据，最后才生成新的 UUID。

### 7. 会话历史使用独立 SQLite，按 Token 哈希隔离

`assistant.db` 使用 `aiosqlite`，表：

```text
assistant_sessions(id, owner_hash, created_at, updated_at)
assistant_messages(id, session_id, role, content, created_at)
```

`owner_hash = SHA-256(Token)`；查询会话时必须同时匹配 `id` 和 `owner_hash`。相同 `session_id` 在另一个家庭下不会命中已有会话，服务会创建新会话或拒绝复用。历史只保留最近 20 条消息，`SESSION_TTL_MINUTES` 控制清理窗口。

理由：OpenCode 的会话元数据是关联值，不是认证；真正的隔离边界仍是 Token 哈希。用 SQLite 而不是内存，保证容器重启后同一会话仍可继续。

### 8. LangChain `create_agent` 负责单 Agent 与工具选择

使用 `langchain.agents.create_agent`，模型为 `ChatDeepSeek`（`DEEPSEEK_API_KEY`，模型默认 `deepseek-chat`）。内部工具：

- `search_items(name?, category?, location?, page?, page_size?)` → `GET /api/v1/items`
- `list_expiring_items(within_days=30, category?, page?, page_size?)` → `GET /api/v1/items/expiring`

工具闭包绑定当前请求的 Token 和 `httpx.AsyncClient`，避免全局变量泄漏其他家庭 Token。工具返回结构化结果（items/total/error），Agent 的系统提示要求：

- 只根据工具结果回答，禁止编造；
- 空结果明确说“没有找到”；
- `401`/`500`/超时明确说查询失败，不复述内部错误堆栈；
- 当前只支持查询，拒绝写操作请求。

### 9. LangChain 与 LangGraph 的边界

| 阶段 | 使用 | 原因 |
| --- | --- | --- |
| 第一阶段（本变更） | LangChain `create_agent` | 单 Agent、两个只读工具、简单会话历史、无长流程状态 |
| 后续创建/草稿/确认 | LangGraph | 需要 human-in-the-loop、持久化 checkpoint、草稿版本、幂等确认和中断恢复 |
| 后续多 Agent/复杂路由 | LangGraph | 条件路由、重试、并行工具、跨步骤状态 |
| 后续生产级会话恢复 | LangGraph checkpointer（可选） | 替代手写 SQLite 会话存储，支持断点恢复 |

因此本阶段不直接编写 LangGraph 图或使用 graph checkpointer；手写会话存储足够，且更容易测试。LangChain 1.x 的 `create_agent` 运行时内部依赖 LangGraph，但本服务只将其作为 LangChain Agent 的实现细节使用。

### 10. Docker Compose 增加 assistant 服务

```yaml
assistant:
  build: ./assistant
  container_name: frm-assistant
  restart: unless-stopped
  depends_on:
    - frm
  ports:
    - "8090:8090"
  environment:
    DEEPSEEK_API_KEY: ${DEEPSEEK_API_KEY}
    DEEPSEEK_MODEL: ${DEEPSEEK_MODEL:-deepseek-chat}
    FRM_BASE_URL: http://frm:8080
    MCP_PORT: "8090"
    ASSISTANT_DB_PATH: /data/assistant.db
    SESSION_TTL_MINUTES: "60"
  volumes:
    - assistant-data:/data
```

- `frm` 保持现状；assistant 通过 Compose 内部网络访问 `http://frm:8080`。
- OpenCode 在宿主机通过 `http://127.0.0.1:8090/mcp` 连接；Token 由 OpenCode 的 `{env:FRM_API_TOKEN}` 提供。
- Python 镜像使用非 root 用户；`assistant-data` 卷只存会话数据库，不存业务物品数据。
- `DEEPSEEK_API_KEY` 只从 `.env`/环境注入，不写入镜像。

### 11. 测试策略

**Go**

- 认证：缺失/无效/撤销 Token → `401`；健康检查仍公开。
- 家庭隔离：家庭 A/B 各自建物品，A 的搜索和临期查询均看不到 B；伪造 `family_id` 无效。
- 查询：名称模糊、分类/位置组合、分页 total、空结果、临期窗口边界、无保质期排除、分类过滤。
- 迁移：legacy 家庭回填、索引、重复启动幂等。
- 原有创建测试改为携带 Token；测试 token 由测试 fixture 创建。

**Python**

- API client：断言 Authorization、query 参数、超时/401/500 映射。
- tools：空结果、错误结果不抛未处理异常；工具返回结构可被 Agent 使用。
- session：同一 Token 同 session 可续写；不同 Token 同 session 不能读取历史。
- agent：用 fake chat model 验证工具调用；工具失败时最终回答不包含虚构物品。
- MCP：用 FastMCP 测试客户端调用 `management`（OpenCode 中为 `family_assistant_management`），断言返回 `answer` 和 `session_id`。

**集成**

- Docker Compose 启动 Go + assistant；用两个家庭 Token 分别调用 MCP 工具，确认只返回各自数据。
- OpenCode `mcp list` 显示 connected，调用 `family_assistant_management` 返回真实结果。
- 查询失败场景（关闭 Go 服务或使用无效 Token）返回明确提示，不返回编造数据。

## Risks / Trade-offs

- **[BREAKING 认证]** 现有匿名客户端全部失败 → 发布说明中明确要求先签发 Token；迁移后保留 `legacy` 家庭并提供 `--claim-legacy`。
- **[Token 泄漏]** Token 进入模型上下文或日志会破坏隔离 → 只通过 HTTP 头传递，工具参数不含 Token；日志脱敏。
- **[OpenCode session 元数据不可用]** 某些客户端不发 `_meta` → 允许显式 `session_id`，否则生成新会话并返回。
- **[DeepSeek 编造]** 模型忽略工具结果 → 系统提示硬性约束、工具结果结构化、失败测试；不把工具错误伪装成空结果。
- **[Python 与 Go 版本/依赖漂移]** → 锁定 `pyproject.toml`/lock 文件，Docker 构建可复现。
- **[SQLite 并发]** assistant 会话库与 Go 业务库分离，减少锁竞争；会话库使用 WAL/单写连接。
- **[MCP header 透传]** FastMCP 的请求头访问方式可能随 SDK 版本变化 → 固定 SDK 版本，集成测试覆盖 Authorization 透传。
- **[共享服务多家庭]** 一个 assistant 实例处理多家庭请求 → 不持有全局 Token，按请求绑定 Token，会话按 Token 哈希隔离。

## Migration Plan

1. 备份 `frm-data/family.db`。
2. 部署带迁移 002 的 Go 二进制；启动时自动创建 `legacy` 家庭并回填现有物品。
3. 运行 `frmctl bootstrap --family "<家庭名>" --user "<用户名>" --claim-legacy`，保存输出的 Token。
4. 用新 Token 验证 Go 查询 API；旧匿名客户端在此阶段开始收到 `401`。
5. 构建并启动 assistant；配置 OpenCode 的 `FRM_API_TOKEN` 和 MCP server。
6. 用两个家庭 Token 做隔离验收，再开放使用。
7. 回滚：停止 assistant；Go 旧版本会忽略 `family_id` 且不再强制认证，只建议在开发环境回滚。数据库迁移为增量，旧数据保留。

## Open Questions

无。Web `/chat`、创建/草稿/确认和显式 LangGraph 编排都属于后续独立变更；本阶段按已确认的 MCP-only 范围执行。
