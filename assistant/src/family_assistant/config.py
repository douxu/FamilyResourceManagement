from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    """Runtime configuration loaded from environment variables."""

    deepseek_api_key: str = ""
    deepseek_model: str = "deepseek-chat"
    frm_base_url: str = "http://127.0.0.1:8080"
    mcp_host: str = "0.0.0.0"
    mcp_port: int = 8090
    assistant_db_path: str = "./data/assistant.db"
    session_ttl_minutes: int = 60
    session_history_limit: int = 20
    request_timeout_seconds: float = 15.0

    model_config = SettingsConfigDict(
        env_file=None,
        extra="ignore",
        case_sensitive=False,
    )


@lru_cache(maxsize=1)
def get_settings() -> Settings:
    return Settings()
