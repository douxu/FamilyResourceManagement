# Proposal

## Why

家庭资源管理系统目前只有 `create_item` 可用，物品查询接口仍是 `501`，也没有认证、家庭隔离、MCP Server 或自然语言入口。为了让家庭成员在 OpenCode 中直接用自然语言查询“电池在哪里”“下个月哪些食品要过期”，需要同时补齐可用的查询业务 API、最小多家庭权限模型，以及一个只读的家庭助手 MCP 服务。

## What Changes

- **BREAKING** 为物品 API 增加 Bearer Token 认证：新增家庭、用户、API Token 和 `items.family_id`，所有物品请求必须携带有效 Token；现有未认证客户端会收到 `401`。
- 实现 Go 查询 API：`search_items`（按名称模糊、分类/位置精确、分页）和 `list_expiring_items`（按天数窗口、分类），两者都强制按当前 Token 所属家庭过滤。
- 新增最小权限管理能力：家庭/用户/Token 的建表与初始化 CLI；Token 只保存哈希、只在创建时显示一次。
- 新增 Python 服务，同一个容器内同时提供：
  - 外层 MCP server `family_assistant` 的 `management` 工具（OpenCode 显示为 `family_assistant_management`，唯一入口）；
  - 基于 LangChain `create_agent` 的单 Agent；
  - 两个内部工具：查询物品、查询临期物品，封装 Go HTTP API；
  - 按 OpenCode session 隔离的对话历史。
- 助手只做第一阶段只读查询；`create_item`、移动位置、调整库存、草稿/确认流程不在本次范围。
- 新增 Docker Compose 的 `assistant` 服务、OpenCode V2 MCP 配置示例和环境变量说明。
- 增加 Go 侧认证/家庭隔离/查询测试，以及 Python 侧工具调用、权限隔离、查询失败和 MCP 工具测试。

## Capabilities

### New Capabilities

- `family-access-control`: API Token 认证、家庭归属解析，以及所有物品数据按家庭隔离的行为。
- `item-query`: 按名称/分类/位置查询物品，以及按天数窗口查询临期物品的行为。
- `family-assistant`: 通过 MCP server `family_assistant` 暴露 `management` 工具（OpenCode 显示为 `family_assistant_management`），由单 Agent 调用查询工具并以会话为单位返回真实结果的对话行为。

### Modified Capabilities

<!-- 无：当前 openspec/specs 为空，现有 change 尚未归档为主 spec。 -->

## Impact

- **Go 代码**：`internal/domain/item`（家庭过滤字段）、`internal/application/item`、`internal/infrastructure/persistence/sqlite`、`internal/interfaces/http`（认证中间件与查询 Handler）、`cmd/server`、新增 `cmd/frmctl`。
- **数据库**：新增迁移 `002_family_access_control.sql`，包含 `families`、`users`、`api_tokens`、`items.family_id` 及索引；已有物品归入 `legacy` 家庭。
- **API**：物品 API 增加 `401 UNAUTHORIZED`；`search_items` 和 `list_expiring_items` 从 `501` 变为 `200`；`get_item`/`move_item`/`adjust_quantity` 仍为 `501`，但同样受认证保护。
- **Python/依赖**：新增 `assistant/` 服务，依赖 `mcp`、`langchain`、`langchain-deepseek`、`httpx`、`aiosqlite`、`uvicorn`；环境变量 `DEEPSEEK_API_KEY`、`FRM_BASE_URL`、`MCP_PORT` 等。
- **部署**：`docker-compose.yml` 增加 `assistant` 服务；OpenCode 使用 `mcp.servers.family_assistant` 远程 MCP 配置，通过 `Authorization` 头传递用户 Token。
- **前端**：本阶段按选择只提供 MCP，不新增 HTTP `/chat`；OpenCode 是唯一对话入口，Web 前端接入留到后续。
- **不在范围**：创建/草稿/确认、`get_item`、移动位置、库存调整、Web 聊天页面、显式 LangGraph 编排/checkpointer、多 Agent、细粒度角色权限、OAuth。
