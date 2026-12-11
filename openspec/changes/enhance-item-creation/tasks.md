# Tasks

## 1. 领域层：创建校验

- [x] 1.1 在 `internal/domain/item/item.go` 增加 `ErrExpiryBeforePurchase`，并在 `New` 中当保质期早于购买日期时拒绝创建；运行 `go test ./internal/domain/item` 确认既有测试通过。
- [x] 1.2 在 `internal/domain/item/item_test.go` 增加日期倒置、首尾空白规范化、正数量缺单位等用例；运行 `go test ./internal/domain/item` 确认全部通过。

## 2. 应用层：创建用例

- [x] 2.1 为 `service` 增加 `newID func() string`（默认 `pkg/idgen.New`），实现 `Create`：生成 ID 与时间、调用 `domainitem.New`、调用 `repo.Create` 并返回 `ItemView`；运行 `go test ./internal/application/item` 确认包可编译（新增测试前允许无测试文件）。
- [x] 2.2 增加 fake `Repository` 与固定 clock/ID 的应用层测试，覆盖字段透传、ID/时间生成、领域错误透传、仓储错误透传；运行 `go test ./internal/application/item` 确认通过。

## 3. 基础设施：SQLite 写入

- [x] 3.1 实现 `ItemRepository.Create`，使用显式列名 INSERT、UTC RFC3339 日期和 `sql.NullString` 处理可空日期；运行 `go test ./internal/infrastructure/persistence/sqlite` 确认迁移测试仍通过。
- [x] 3.2 增加仓储测试：插入完整物品和最小物品后查询并断言字段、NULL 日期、`created_at`/`updated_at`；运行同一包测试确认通过。

## 4. HTTP、契约与文档

- [x] 4.1 将 `ErrExpiryBeforePurchase` 加入 `isValidationError`，并增加日期倒置返回 `400` 的 HTTP 测试；运行 `go test ./internal/interfaces/http` 确认通过。
- [x] 4.2 更新 `router_test.go`：`create_item` 成功断言 `201`、响应 ID 与字段，非法输入断言 `400`，其余 5 个接口仍断言 `501`；运行 `go test ./internal/interfaces/http` 确认通过。
- [x] 4.3 更新 OpenAPI 的 create 操作（移除 `501`、补充 `201` 与示例）和 MCP 工具描述；扩展 `api/contract_test.go` 断言 `create_item` 为 `POST` 且声明 `201`；运行 `go test ./api/...` 确认通过。
- [x] 4.4 更新 `README.md` 与 `docs/architecture.md` 中 `create_item` 的状态、测试覆盖和后续计划，确认不再声称创建接口返回 `501`；用 `grep -n "create_item" README.md docs/architecture.md` 核对。

## 5. 集成验证

- [x] 5.1 运行 `go test ./...`、`go vet ./...` 和 `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/family-resource-management ./cmd/server`，确认全部通过。
- [x] 5.2 使用临时 SQLite 启动服务，`POST /api/v1/items` 断言 `201`、`/readyz` 断言 `200`、数据库中能查到新记录，其余 5 个接口仍返回 `501`；记录实际命令与结果。

## Workflow follow-up

- 实现完成并通过评审后，运行 `/opsx-verify` 验证，再归档该 change。
