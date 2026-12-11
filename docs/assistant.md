# Family Assistant MCP

`assistant/` 是一个 Python 服务，在同一个容器中提供 MCP Server 和 LangChain
单 Agent。第一阶段只读查询，不创建、移动或调整物品。

## Responsibilities

| Component | Responsibility |
| --- | --- |
| OpenCode | 用户入口，调用 `family_assistant_management` |
| Python MCP Server | MCP Streamable HTTP、请求头读取、会话关联 |
| LangChain Agent | 理解问题、选择查询工具、组织回答 |
| Go `frm` | Token 认证、家庭过滤、业务查询、SQLite |

```text
OpenCode
  -> family_assistant_management (MCP)
  -> Python: family_assistant server / management tool
  -> LangChain agent
  -> GET /api/v1/items or /api/v1/items/expiring
  -> Go: token -> family_id -> SQLite
```

The Python service never reads the business SQLite file and never decides
family ownership by itself. Every query goes through the Go API with the
caller's Bearer token.

## Environment

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `DEEPSEEK_API_KEY` | yes | — | DeepSeek API key |
| `DEEPSEEK_MODEL` | no | `deepseek-chat` | Chat model |
| `FRM_BASE_URL` | no | `http://127.0.0.1:8080` | Go service URL |
| `MCP_HOST` | no | `0.0.0.0` | MCP bind host |
| `MCP_PORT` | no | `8090` | MCP port |
| `ASSISTANT_DB_PATH` | no | `./data/assistant.db` | Session SQLite |
| `SESSION_TTL_MINUTES` | no | `60` | Session cleanup window |
| `FRM_API_TOKEN` | stdio only | — | Token fallback for local stdio |

Remote MCP mode takes the token from the `Authorization` header. The token is
never a tool argument and is never sent to the model.

## OpenCode configuration

Copy `opencode.example.jsonc` into your OpenCode config, or merge:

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

OpenCode names tools as `<server>_<tool>`:

```text
family_assistant + management = family_assistant_management
```

`codemode: false` keeps that flat name. With the default Code Mode, the path
would be `tools.family_assistant.management`.

Set `FRM_API_TOKEN` in the OpenCode process environment. Check connection:

```bash
opencode mcp list
```

## Session behavior

- OpenCode sends `_meta["ai.opencode/sessionID"]` on tool calls.
- The tool also accepts an explicit optional `session_id`.
- Precedence: `session_id` argument, then OpenCode metadata, then a new UUID.
- History is stored in `assistant.db` and keyed by the SHA-256 hash of the
  caller's token. A different family cannot read the same `session_id`.
- The last 20 messages are kept; sessions older than the TTL are cleaned up.

## Failure behavior

- Missing token: the tool returns an authentication message without calling
  the Go API.
- Invalid/revoked token: Go returns `401`; the tool returns a safe auth error.
- `5xx`/timeout: the tool returns a clear query-failure message and no items.
- Empty result: the agent says no matching items were found.
- The system prompt forbids inventing items, locations, quantities or dates.

## LangChain vs LangGraph

Phase 1 uses LangChain `create_agent`:

- one agent;
- two read-only tools;
- simple message history in SQLite;
- no graph-level state machine.

LangChain 1.x's agent runtime is built on LangGraph internally, so `langgraph`
appears as a transitive dependency, but this service does not define custom
LangGraph graphs or use a graph checkpointer.

Use LangGraph explicitly in a later phase when adding:

- create-item draft -> confirm -> commit;
- human-in-the-loop interrupts and resumable approvals;
- durable checkpoints and draft-version idempotency;
- multi-agent routing, retries or parallel tool workflows.

## Local development

```bash
cd assistant
uv sync --python 3.12
uv run pytest
uv run python -m family_assistant.mcp_server
```

The MCP endpoint is `http://127.0.0.1:8090/mcp`; health is
`http://127.0.0.1:8090/healthz`.
