# Spec Delta

## Purpose

为家庭助手和后续界面提供可用的物品查询能力，使已认证家庭能够按名称、分类、位置检索物品，并查询指定天数内即将到期的物品。

## ADDED Requirements

### Requirement: 按条件查询物品

系统 SHALL 提供 `GET /api/v1/items`，在 Token 所属家庭范围内按名称模糊匹配、分类精确匹配、位置精确匹配查询物品；多个条件为 AND 关系，结果分页返回并包含总数。

#### Scenario: 按名称模糊查询

- **WHEN** 家庭用户请求 `name=电池`
- **THEN** 系统返回该家庭中名称包含“电池”的物品，并包含每件物品的位置、数量和日期等详情

#### Scenario: 组合分类与位置

- **WHEN** 用户同时传入 `category=食品` 和 `location=冰箱`
- **THEN** 系统只返回同时满足两个条件的当前家庭物品

#### Scenario: 分页

- **WHEN** 用户传入 `page=2&page_size=10`
- **THEN** 系统返回第二页最多 10 条记录，并在响应中给出 `page`、`page_size` 和 `total`

#### Scenario: 无匹配结果

- **WHEN** 查询条件没有匹配物品
- **THEN** 系统返回 `200`、空 `items` 数组和 `total=0`，不返回错误

#### Scenario: 不能跨家庭查询

- **WHEN** 家庭 A 的用户按名称查询一个只存在于家庭 B 的物品
- **THEN** 返回空结果，不暴露家庭 B 的物品信息

### Requirement: 查询即将过期的物品

系统 SHALL 提供 `GET /api/v1/items/expiring`，在 Token 所属家庭范围内返回设置了保质期且到期日不晚于“当前时间 + `within_days` 天”的物品；`within_days` 默认 30，可按分类过滤。

#### Scenario: 默认 30 天窗口

- **WHEN** 用户未传 `within_days` 请求临期物品
- **THEN** 系统使用 30 天窗口，返回当前家庭中在该窗口内到期的物品

#### Scenario: 自定义窗口

- **WHEN** 用户传入 `within_days=7`
- **THEN** 系统只返回 7 天内到期或已经过期的当前家庭物品

#### Scenario: 排除无保质期物品

- **WHEN** 当前家庭中存在没有填写保质期的物品
- **THEN** 该物品不出现在临期结果中

#### Scenario: 按分类过滤临期物品

- **WHEN** 用户传入 `category=食品`
- **THEN** 只返回当前家庭中分类为食品且在窗口内到期的物品

#### Scenario: 不能跨家庭查询临期物品

- **WHEN** 家庭 A 查询临期物品，而家庭 B 有符合条件的物品
- **THEN** 结果只包含家庭 A 的物品
