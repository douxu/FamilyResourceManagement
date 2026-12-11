# Proposal

## Why

`create_item` 目前只返回 `501 Not Implemented`，家庭无法登记新物品；后续的查询、过期提醒、位置调整和库存调整都缺少数据来源。本变更先打通物品创建的完整闭环，让 MCP 工具和 HTTP API 能够真实校验并写入 SQLite。

## What Changes

- 实现 `POST /api/v1/items`（MCP `create_item`）的完整用例：校验请求 → 生成 ID 与时间戳 → 写入 SQLite → 返回 `201` 和物品详情。
- 补充领域层创建时的不变量：名称、数量、单位，以及同时提供保质期和购买日期时的日期关系。
- 实现 SQLite `ItemRepository.Create`，复用现有 `items` 表和 `001_init.sql`，不新增数据库迁移。
- 为应用服务注入 ID 生成器与时钟，保证创建逻辑可测试、时间可控。
- 更新 OpenAPI、MCP 工具契约和 README 中 `create_item` 的状态说明。
- 增加领域、应用、仓储和 HTTP 层测试；其余 5 个物品接口继续保持 `501`。

## Capabilities

### New Capabilities

- `item-management`: 家庭物品的登记、校验与持久化行为。

### Modified Capabilities

<!-- 无：当前项目尚未建立既有 capability。 -->

## Impact

- **代码**：`internal/domain/item`、`internal/application/item`、`internal/infrastructure/persistence/sqlite`、`internal/interfaces/http`、`cmd/server`（依赖注入）、`api/`、`README.md`。
- **API**：`POST /api/v1/items` 从 `501` 变为 `201`；请求/响应字段保持向后兼容。
- **数据库**：复用现有 `items` 表、索引和 `schema_migrations`，无 schema 变更。
- **依赖**：不新增第三方依赖；沿用 `pkg/idgen`、`modernc.org/sqlite` 和现有 WAL 配置。
- **不在本次范围**：批量导入、重复物品合并、认证/多租户、图片与标签、MCP Server 传输层实现。
- **关键假设**：允许同名物品共存，每件物品生成独立 ID；数量省略时默认为 0，数量大于 0 时必须提供单位；分类和位置为自由文本，可暂不填写。
