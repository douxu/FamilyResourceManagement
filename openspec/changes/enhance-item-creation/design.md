# Design

## Context

参见 `proposal.md` 的变更动机。当前状态与约束：

- 6 个应用用例都返回 `ErrNotImplemented`；`create_item` 已能绑定和校验 HTTP 请求，但进入应用层后固定返回 `501`。
- `ItemRepository` 的所有方法仍是占位实现；`items` 表、索引和 `schema_migrations` 已由 `001_init.sql` 创建，数据库无需变更。
- 领域层已经有 `Item` 聚合、`Quantity` 值对象和基础校验；ID 生成器位于 `pkg/idgen`，SQLite 使用 `modernc.org/sqlite`、WAL 和单连接。
- 现有 HTTP 测试断言 6 个接口全部返回 `501`，实现创建后需要调整这些断言。
- 架构保持 DDD 依赖方向：`interfaces → application → domain`，`infrastructure` 实现 `domain.Repository`。

## Goals / Non-Goals

**Goals:**

- 打通 `POST /api/v1/items` 的完整链路：HTTP 校验 → 应用编排 → 领域不变量 → SQLite 写入 → `201` 响应。
- 让创建逻辑可测试：ID 与当前时间可注入，领域和仓储可独立验证。
- 保持现有 API 字段和错误包络兼容，仅把创建接口从 `501` 变为可用。
- 更新 OpenAPI、MCP 工具说明、README 和测试，使契约与实现一致。

**Non-Goals:**

- 不实现其余 5 个用例，不实现 MCP Server 传输层。
- 不新增数据库表、列或迁移；不引入唯一约束、标签、图片、批量导入或重复合并。
- 不引入认证、多租户或家庭隔离。
- 不改变现有搜索、位置调整、库存调整接口的行为。

## Decisions

### 1. 由应用层生成 ID 和时间，领域层只负责校验

`service` 增加 `newID func() string` 字段，默认使用 `pkg/idgen.New`；保留现有 `now func() time.Time` 并在构造时默认 `time.Now`。`Create` 生成 ID、调用 `domainitem.New`，再调用仓储。

理由：ID 和时间属于应用编排，不应让 HTTP 处理器或 SQLite 适配器承担；同时便于测试固定时间和 ID。备选方案是在处理器生成 ID（拒绝：传输层耦合）或仓储生成 ID（拒绝：领域对象在写入前需要 ID 才能完成校验和返回）。

### 2. 领域层补充“保质期不得早于购买日期”的不变量

在 `internal/domain/item` 增加 `ErrExpiryBeforePurchase`，在 `New` 中当两个日期都非空且 `ExpiryDate.Before(PurchasedAt)` 时返回该错误。应用层原样返回，HTTP 层把它加入 `isValidationError` 映射为 `400`。

理由：这是与物品语义直接相关的约束，放在领域层可被未来其他入口复用；仅靠 HTTP 校验无法覆盖应用层调用。备选方案是只做 HTTP 校验（拒绝：领域不变量不完整）。

### 3. 校验职责分层

- HTTP/DTO：JSON 结构、必填、长度上限、`YYYY-MM-DD` 日期格式。
- 领域：名称非空白、数量非负、正数量必须有单位、日期先后关系、字段 trim。
- 应用：ID/时间生成、调用领域、持久化。

理由：避免把业务不变量复制到多个入口，同时保留 HTTP 层对恶意/错误载荷的快速拒绝。错误统一通过现有 `writeError` 映射：领域校验错误 → `400 INVALID_ARGUMENT`，未预期错误 → `500 INTERNAL_ERROR`。

### 4. SQLite 使用单条 INSERT，日期统一存 RFC3339 文本

`ItemRepository.Create` 执行显式列名的 `INSERT INTO items (...)`，使用 `?` 占位符；`expiry_date`、`purchased_at` 用 `sql.NullString` 处理可空值，`created_at`、`updated_at` 写 UTC RFC3339。读取时（后续 `GetByID`）按 RFC3339 解析。

理由：单条 INSERT 天然原子，无需显式事务；与现有 schema 注释“日期以 RFC3339 文本存储”一致；显式列名避免 schema 演进时 INSERT 错位。备选方案是把日期存成 date-only（对人工查看更友好，但与现有文档和未来读取逻辑不一致），或使用 SQLite `DATE` 类型（SQLite 动态类型，收益有限）。

### 5. 允许同名物品，不增加唯一约束

创建时不做名称去重，每条请求生成独立 ID；数据库中同名记录可以共存。

理由：家庭中同名物品（如多包咖啡豆、同型号电池）很常见，名称不是业务主键；没有需求要求合并。备选方案是 `UNIQUE(name, category, location)`（拒绝：会误伤合法重复，且需要迁移和冲突错误契约）。

### 6. 响应保持现有包络，不新增 `Location` 头

成功返回 `201`，body 为 `{"data": {...}, "request_id": "..."}`，字段沿用现有 `ItemResponse`。暂不增加 `Location` 响应头。

理由：保持已冻结的 API 契约最小变更，避免额外兼容性面；客户端可直接从 `data.id` 获取 ID。若后续需要严格 REST 语义，可单独新增。

### 7. 测试策略

- 领域：表驱动测试覆盖 trim、数量/单位、日期先后、同名不同 ID（通过应用层）。
- 应用：使用内存 fake repository + 固定 clock/ID，验证生成字段、仓储调用、错误透传。
- 仓储：临时 SQLite 文件/内存库，验证 INSERT 后字段可读、NULL 日期、约束失败。
- HTTP：创建成功返回 `201` 且 body 包含 ID；空白名称、负数量、缺单位、日期倒置返回 `400`；其余 5 个接口仍为 `501`；未知路由/健康检查回归。

## Risks / Trade-offs

- **[日期格式不一致]** 未来读取若按 date-only 解析会失败 → 在仓储层集中提供 time/null 转换 helper，并用集成测试固定 RFC3339 格式。
- **[新领域错误漏映射]** 未加入 `isValidationError` 会变成 `500` → 在 HTTP 测试中覆盖日期倒置场景。
- **[现有测试误判]** 当前测试断言所有接口 `501`，实现后必然失败 → 明确把 `create_item` 从 `501` 用例中移出并新增 `201` 用例。
- **[SQLite 写入失败]** 单条 INSERT 原子，但 ID 主键冲突等仍可能失败 → 返回 `500`，不重试；ID 为 128 位随机值，冲突概率可忽略。
- **[时区语义]** 日期按 UTC 零点解析，家庭用户在东八区看到的仍是同一日历日期 → 日期字段只输出 `YYYY-MM-DD`，不输出时间，避免时区偏移。
- **[无认证]** 任何能访问 API 的客户端都能创建物品 → 本迭代明确不处理，留给后续认证/家庭隔离变更。

## Migration Plan

1. 部署新二进制或重建镜像；应用启动时仍执行既有 `001_init.sql`，已应用的数据库不会重复迁移。
2. 数据库无 schema 变更，现有 `items` 数据保持可读；创建接口从 `501` 变为 `201`。
3. 回滚时旧二进制仍可打开同一数据库；旧版本只是继续返回 `501`，已创建的数据不会丢失。
4. 建议部署前备份 `frm-data/family.db`，尤其是首次上线生产数据时。

## Open Questions

无。重复物品合并、认证与批量导入均属于后续独立变更，不影响本次实现。
