# Spec Delta

## Purpose

为家庭资源管理系统提供基于 API Token 的调用方身份识别和家庭数据隔离，确保任何物品请求都只能访问 Token 所属家庭的数据。

## ADDED Requirements

### Requirement: 物品 API 必须认证

系统 SHALL 要求所有 `/api/v1/items` 下的请求携带有效的 `Authorization: Bearer <token>`；健康检查接口保持公开。缺失、无效或已撤销的 Token 必须返回 `401 UNAUTHORIZED`，且不得读取或写入任何物品数据。

#### Scenario: 缺少 Token

- **WHEN** 客户端未携带 `Authorization` 请求头访问任意物品 API
- **THEN** 系统返回 `401 UNAUTHORIZED`，且不执行查询或写入

#### Scenario: Token 无效或已撤销

- **WHEN** 客户端携带不存在的 Token，或携带已撤销的 Token
- **THEN** 系统返回 `401 UNAUTHORIZED`，且不泄露家庭或物品信息

#### Scenario: 有效 Token

- **WHEN** 客户端携带有效的家庭 Token
- **THEN** 系统解析出对应的用户和家庭，并继续处理请求

### Requirement: 物品数据按家庭隔离

系统 SHALL 从有效 Token 解析唯一家庭，并将该家庭作为所有物品查询和写入的唯一作用域；请求参数或请求体中的 `family_id` 不得覆盖 Token 所属家庭。

#### Scenario: 家庭 A 查询不到家庭 B 的物品

- **WHEN** 家庭 A 的 Token 查询物品列表或临期物品
- **THEN** 结果只包含 `family_id` 为家庭 A 的物品，家庭 B 的物品不可见

#### Scenario: 请求伪造 family_id 无效

- **WHEN** 家庭 A 的客户端在查询参数或创建请求中传入家庭 B 的 `family_id`
- **THEN** 系统仍使用 Token 对应的家庭 A，忽略或拒绝该字段，不返回家庭 B 的数据

#### Scenario: 创建物品自动归属当前家庭

- **WHEN** 家庭 A 的有效 Token 创建物品
- **THEN** 新物品的 `family_id` 为家庭 A，家庭 B 后续无法查询到该物品

### Requirement: 家庭 Token 的签发与撤销

系统 SHALL 提供管理命令创建家庭、用户和 API Token；Token 明文只在创建时显示一次，数据库只保存不可逆哈希。管理员 SHALL 能够撤销 Token，撤销后立即无法通过认证。

#### Scenario: 签发 Token

- **WHEN** 管理员为家庭和用户签发新的 API Token
- **THEN** 命令输出一次 Token 明文，数据库只保存哈希和 Token 前缀

#### Scenario: 撤销 Token

- **WHEN** 管理员撤销某个 Token 后客户端再次使用它
- **THEN** 系统返回 `401 UNAUTHORIZED`，不执行业务操作
