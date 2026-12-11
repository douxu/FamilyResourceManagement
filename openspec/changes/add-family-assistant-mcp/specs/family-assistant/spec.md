# Spec Delta

## Purpose

通过 MCP 向 OpenCode 提供家庭助手入口，让用户用自然语言查询当前家庭的物品和临期物品，并在多轮对话中保持一致、可隔离且不编造结果的会话体验。

## ADDED Requirements

### Requirement: 提供 family_assistant MCP 服务与 management 工具

系统 SHALL 运行名为 `family_assistant` 的 MCP server，并暴露 `management` 工具；该组合在 OpenCode 中显示为 `family_assistant_management`。工具接收 `message` 和可选的 `session_id`，返回自然语言 `answer` 以及本次使用的 `session_id`；OpenCode 是第一阶段的唯一客户端。

#### Scenario: OpenCode 发起查询

- **WHEN** OpenCode 调用 `family_assistant_management` 并传入“备用电池在哪里？”
- **THEN** 助手调用物品查询工具并返回包含真实位置和数量的回答，同时返回 `session_id`

#### Scenario: 多轮追问

- **WHEN** 用户在同一 `session_id` 下继续追问“那还剩多少？”
- **THEN** 助手使用该会话的上下文和真实查询结果回答，不要求 OpenCode 重新提供完整历史

#### Scenario: 未提供 session_id

- **WHEN** 调用方没有提供 `session_id`
- **THEN** 服务创建新会话，并在响应中返回新的 `session_id` 供后续调用使用

### Requirement: 只读查询范围

第一阶段助手 SHALL 只执行物品查询和临期查询，不得创建、移动、调整或删除物品；当用户要求写操作时，助手必须明确说明当前仅支持查询。

#### Scenario: 请求登记物品

- **WHEN** 用户说“帮我登记两盒牛奶，放在冰箱”
- **THEN** 助手明确回复当前版本只支持查询，不调用任何写接口，也不生成虚假的登记结果

#### Scenario: 请求移动或调整库存

- **WHEN** 用户要求修改物品位置或数量
- **THEN** 助手说明该操作尚未开放，不执行写操作

### Requirement: 回答必须基于真实查询结果

助手 SHALL 只根据业务 API 返回的数据回答事实性问题；查询失败、鉴权失败或超时时必须明确告知用户无法查询，不得编造物品、位置、数量或过期日期。

#### Scenario: 查询成功

- **WHEN** 查询工具返回物品列表
- **THEN** 助手逐项总结真实结果，不添加结果中不存在的物品或属性

#### Scenario: 查询无结果

- **WHEN** 查询工具返回空列表
- **THEN** 助手明确告知没有找到匹配物品，不猜测或补充虚构结果

#### Scenario: 业务 API 失败

- **WHEN** 业务 API 返回 `401`、`500` 或网络超时
- **THEN** 助手告知用户查询失败及可安全展示的原因，不输出任何物品数据

### Requirement: 家庭身份从 Token 传递

助手 SHALL 使用 MCP 请求携带的 `Authorization` Token 调用业务 API；不得从用户消息、模型输出或工具参数中接受 `family_id`，也不得在日志中记录 Token 明文。

#### Scenario: Token 有效

- **WHEN** OpenCode 以家庭 A 的 Token 调用助手并查询物品
- **THEN** 助手转发该 Token，业务 API 只返回家庭 A 的数据

#### Scenario: Token 无效

- **WHEN** MCP 请求缺少 Token，或 Token 无效
- **THEN** 助手不调用业务查询工具，明确提示认证失败，不泄露任何家庭数据

### Requirement: 会话按家庭隔离

助手 SHALL 将会话历史绑定到认证 Token 对应的家庭作用域；不同家庭即使使用相同 `session_id`，也不得读取或续写彼此的对话历史。

#### Scenario: 相同 session_id 跨家庭

- **WHEN** 家庭 B 使用家庭 A 曾使用的 `session_id` 发起请求
- **THEN** 助手拒绝复用该会话或创建家庭 B 的新会话，不返回家庭 A 的历史内容

#### Scenario: 同一家庭续用会话

- **WHEN** 同一家庭使用相同 `session_id` 连续请求
- **THEN** 助手可以读取该会话历史并保持上下文

### Requirement: 内部查询工具复用业务 API

助手 SHALL 通过内部工具调用 Go 服务的 `search_items` 和 `list_expiring_items` HTTP API，并将名称、分类、位置、天数和分页参数原样映射到 API 请求。

#### Scenario: 名称查询映射

- **WHEN** 用户询问某个名称的物品
- **THEN** 助手调用 `GET /api/v1/items`，传递名称关键字并携带认证 Token

#### Scenario: 临期查询映射

- **WHEN** 用户询问未来若干天内到期的物品
- **THEN** 助手调用 `GET /api/v1/items/expiring`，传递 `within_days` 和可选分类，并携带认证 Token
