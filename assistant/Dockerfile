FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy

WORKDIR /app

COPY --from=ghcr.io/astral-sh/uv:0.13.13 /uv /uvx /bin/

COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev --no-install-project

COPY src ./src
RUN uv sync --frozen --no-dev

RUN groupadd --gid 10001 assistant \
    && useradd --uid 10001 --gid assistant --no-create-home --shell /usr/sbin/nologin assistant \
    && mkdir -p /data \
    && chown -R 10001:10001 /data /app

USER 10001:10001

ENV MCP_HOST=0.0.0.0 \
    MCP_PORT=8090 \
    ASSISTANT_DB_PATH=/data/assistant.db

EXPOSE 8090

CMD ["/app/.venv/bin/python", "-m", "family_assistant.mcp_server"]
