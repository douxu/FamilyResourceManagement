# 家庭资源管理系统（Family Resource Management）

基于 **Go + Gin + SQLite + DDD** 的家庭物品/库存管理后端，并配套一个
**Python + LangChain + MCP** 的家庭助手。

当前状态：

- `create_item`、`search_items`、`list_expiring_items` 已实现。
- 所有物品 API 都需要家庭 Bearer Token，并按 `family_id` 隔离数据。
- `get_item`、`move_item`、`adjust_quantity` 仍返回 `501`。
- Python 助手通过 MCP 暴露 `family_assistant_management`，只做只读查询。

## 技术栈

| 组件 | 选择 | 说明 |
| --- | --- | --- |
| 后端 | Go 1.27 + Gin 1.12 | DDD 四层，标准库 `log/slog` |
| 业务数据库 | SQLite 3 | `modernc.org/sqlite` 纯 Go 驱动，不依赖 CGO |
| 助手 | Python 3.12 + LangChain | `create_agent` + DeepSeek |
| MCP | Python `mcp` SDK / FastMCP | Streamable HTTP，端口 8090 |
| 部署 | Docker Compose | `frm` + `assistant` 两个服务 |

## 快速开始（Go 后端）

```bash
# 1. 编译
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
  -o bin/family-resource-management ./cmd/server
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
  -o bin/frmctl ./cmd/frmctl

# 2. 初始化家庭、用户和 Token（Token 只显示一次）
./bin/frmctl bootstrap \
  --db ./frm-data/family.db \
  --family "我的家" \
  --user "zhuzhu" \
  --claim-legacy

# 3. 启动
SQLITE_PATH=./frm-data/family.db HTTP_ADDR=:8080 \
  APP_ENV=production ./bin/family-resource-management
```

保存 `frmctl` 输出的 `Token: frm_...`，后续请求需要它：

```bash
TOKEN='frm_...'

curl -s -X POST http://localhost:8080/api/v1/items \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"咖啡豆","category":"食品","location":"厨房","quantity":{"amount":2,"unit":"包"}}'
# 201

curl -s "http://localhost:8080/api/v1/items?name=电池" \
  -H "Authorization: Bearer $TOKEN"
# 200，只返回当前家庭的物品

curl -s "http://localhost:8080/api/v1/items/expiring?within_days=30" \
  -H "Authorization: Bearer $TOKEN"
# 200
```

如果没有 Token，物品 API 返回 `401 UNAUTHORIZED`；`/healthz`、`/readyz` 仍然公开。

## 认证与家庭隔离

- Token 明文只在 `frmctl bootstrap` 输出一次，数据库只保存 SHA-256 哈希。
- 所有 `/api/v1/items` 请求必须携带 `Authorization: Bearer <token>`。
- 服务从 Token 解析 `family_id`，忽略请求里的任何 `family_id` 字段。
- 已有物品在迁移时归入 `legacy` 家庭；使用 `--claim-legacy` 可归入新家庭。
- 撤销 Token：`./bin/frmctl token revoke --db ./frm-data/family.db --id <token-id>`。

详见 [`docs/auth.md`](docs/auth.md)。

## 家庭助手

Python 服务在同一个容器中同时运行：

- MCP Server：`family_assistant`，工具 `management`；
- LangChain 单 Agent：两个只读工具 `search_items`、`list_expiring_items`；
- SQLite 会话历史：按 Token 哈希隔离。

在 OpenCode 中，工具名由 `<server>_<tool>` 组合而成：

```text
family_assistant + management = family_assistant_management
```

### Docker Compose

```bash
# .env 中至少设置 DeepSeek Key
echo 'DEEPSEEK_API_KEY=sk-...' >> .env

# 构建并启动 Go + 助手
sudo docker compose up -d --build

# 初始化并保存 Token
sudo docker compose exec frm /app/frmctl bootstrap \
  --db /data/family.db --family "我的家" --user "zhuzhu" --claim-legacy
```

## OpenCode 配置

复制 [`opencode.example.jsonc`](opencode.example.jsonc) 的 MCP 配置，并在
OpenCode 进程环境中设置 `FRM_API_TOKEN`：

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

```bash
export FRM_API_TOKEN='frm_...'
opencode mcp list
```

然后可以直接问：

```text
备用电池在哪里？
下个月有哪些食品要过期？
```

本阶段只提供 MCP，不提供 HTTP `/chat`；OpenCode 是唯一对话入口。

详见 [`docs/assistant.md`](docs/assistant.md)。

## 配置

### Go 服务

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `APP_ENV` | `development` | `production` 时关闭 Gin debug |
| `HTTP_ADDR` | `:8080` | HTTP 监听地址 |
| `SQLITE_PATH` | `./data/family.db` | 业务 SQLite 路径 |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |

### Python 助手

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DEEPSEEK_API_KEY` | — | 必填 |
| `DEEPSEEK_MODEL` | `deepseek-chat` | DeepSeek 模型 |
| `FRM_BASE_URL` | `http://127.0.0.1:8080` | Go 服务地址 |
| `MCP_HOST` | `0.0.0.0` | MCP 监听地址 |
| `MCP_PORT` | `8090` | MCP 端口 |
| `ASSISTANT_DB_PATH` | `./data/assistant.db` | 会话 SQLite 路径 |
| `SESSION_TTL_MINUTES` | `60` | 会话清理窗口 |

`FRM_API_TOKEN` 只放在 OpenCode 进程环境，不放进 assistant 容器。

## 密钥与本地 YAML 覆盖

以下文件可能包含 DeepSeek Key，已加入 `.gitignore`，不会提交：

```text
.env
docker-compose.override.yml
docker-compose.override.yaml
config.yaml
config.local.yaml
assistant/config.yaml
assistant/config.local.yaml
```

不要使用 `*.yaml` 全忽略：`api/openapi.yaml`、`docker-compose.yml`、
`openspec/config.yaml` 都是必须提交的项目文件。

推荐把 Key 放在 `.env`（已被忽略）：

```bash
cp .env.example .env
# 编辑 .env，填入 DEEPSEEK_API_KEY
```

也可以使用 Compose override：

```bash
cp docker-compose.override.example.yml docker-compose.override.yml
# 编辑 docker-compose.override.yml，替换其中的占位 Key
sudo docker compose up -d --build
```

`docker-compose.override.example.yml` 只包含占位符，可以提交；
真正的 `docker-compose.override.yml` 已被忽略。

提交前建议检查：

```bash
git status --ignored
git diff --cached | grep -E 'sk-[A-Za-z0-9]{20,}'
```

## 上传到 GitHub

目标仓库：

```text
git@github.com:douxu/FamilyResourceManagement.git
```

在 NAS 上进入项目目录后执行：

```bash
cd /volume1/Workspace/FamilyResourceManagement

# 如果还没有初始化仓库
git init
git remote add origin git@github.com:douxu/FamilyResourceManagement.git

# 确认 SSH 可用
ssh -T git@github.com

# 检查待提交文件和忽略项
git add .
git status
git status --ignored

# 首次提交
git commit -m "feat: add family resource management and MCP assistant"
git branch -M main

# 如果远端已有内容，先同步
# git fetch origin
# git pull --rebase origin main

git push -u origin main
```

如果当前 OpenCode 容器没有 Git 或 GitHub SSH 权限，需要在 NAS shell（或已配置
SSH Key 的环境）执行上述命令；不要把私钥或 DeepSeek Key 复制进项目目录。

## API 契约

完整定义见 [`api/openapi.yaml`](api/openapi.yaml)，内部工具到 HTTP 的映射见
[`api/mcp-tools.json`](api/mcp-tools.json)。

| 内部工具 | 方法 | 路径 | 状态 |
| --- | --- | --- | --- |
| `search_items` | `GET` | `/api/v1/items` | `200` 已实现 |
| `get_item` | `GET` | `/api/v1/items/{id}` | `501` |
| `list_expiring_items` | `GET` | `/api/v1/items/expiring` | `200` 已实现 |
| `create_item` | `POST` | `/api/v1/items` | `201` 已实现 |
| `move_item` | `PATCH` | `/api/v1/items/{id}/location` | `501` |
| `adjust_quantity` | `POST` | `/api/v1/items/{id}/quantity-adjustments` | `501` |

所有物品接口都需要 Bearer Token。错误码：

`INVALID_ARGUMENT`、`UNAUTHORIZED`、`ITEM_NOT_FOUND`、`NOT_IMPLEMENTED`、
`INTERNAL_ERROR`、`NOT_FOUND`、`METHOD_NOT_ALLOWED`、`NOT_READY`。

## 目录结构

```text
.
├── api/
│   ├── openapi.yaml                  # HTTP API 契约（Bearer Auth）
│   └── mcp-tools.json                # 内部工具到 HTTP 的映射
├── assistant/                        # Python MCP Server + LangChain Agent
│   ├── pyproject.toml
│   ├── uv.lock
│   ├── Dockerfile
│   ├── src/family_assistant/
│   └── tests/
├── cmd/
│   ├── server/                       # Go HTTP 服务
│   └── frmctl/                       # 家庭/用户/Token 管理
├── internal/
│   ├── domain/
│   │   ├── item/                     # Item 聚合、FamilyID、仓储端口
│   │   └── access/                   # Principal、家庭/用户/Token 端口
│   ├── application/item/             # 创建、查询、临期查询用例
│   ├── infrastructure/
│   │   ├── config/
│   │   └── persistence/sqlite/       # DB、迁移、Item/Auth 仓储
│   └── interfaces/http/              # Gin、认证中间件、Handler、DTO
├── pkg/
│   ├── apitoken/                     # Token 生成与 SHA-256 哈希
│   └── idgen/
├── docs/
│   ├── architecture.md
│   ├── auth.md
│   └── assistant.md
├── opencode.example.jsonc
├── docker-compose.yml
├── docker-compose.override.example.yml
├── .env.example
├── Dockerfile
└── go.mod
```

## 测试

```bash
# Go
go test ./...
go vet ./...

# Python（在 assistant/ 内）
uv sync --python 3.12
uv run pytest
```

覆盖范围：

- Go：Token 认证/撤销、家庭隔离、搜索/临期查询、分页、创建归属、迁移回填。
- Python：Go API 客户端错误映射、会话隔离、工具参数、Agent 调用、MCP 工具。
- 集成：两个家庭 Token 通过 MCP 查询，各自只看到本家庭物品；无效 Token 返回明确失败提示。

## LangChain 与 LangGraph

第一阶段使用 LangChain `create_agent`：

- 单 Agent、两个只读工具、简单会话历史；
- 不直接编写 LangGraph 图，也不使用 graph checkpointer。

LangChain 1.x 的 `create_agent` 运行时内部依赖 LangGraph，因此它会作为传递依赖出现；
本服务只把它当作 Agent 运行时实现细节。

后续需要以下能力时再显式引入 LangGraph：

- 创建物品的“草稿 → 确认 → 提交”审批流；
- human-in-the-loop 中断与恢复；
- 草稿版本、确认幂等、持久化 checkpoint；
- 多 Agent、复杂路由、重试和并行工具。

## 后续迭代

1. 实现 `get_item`、`move_item`、`adjust_quantity`。
2. 增加创建/草稿/确认流程，并评估 LangGraph。
3. 增加 Web `/chat` 或前端聊天页面（当前仅 MCP）。
4. 补充调整流水、分类字典、图片、导入导出。
