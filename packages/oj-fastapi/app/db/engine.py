"""MySQL 连接池；使用同步 SQLAlchemy + PyMySQL，端点在线程池中执行。"""

from sqlalchemy import create_engine
from sqlalchemy.engine import Engine, URL

from app.config import Config


def create_db_engine(cfg: Config) -> Engine:
    url = URL.create(
        "mysql+pymysql",
        username=cfg.db_user,
        password=cfg.db_password,
        host=cfg.db_host,
        port=int(cfg.db_port),
        database=cfg.db_name,
        query={"charset": "utf8mb4"},
    )
    return create_engine(
        url,
        pool_size=cfg.db_max_open,
        max_overflow=0,
        pool_pre_ping=True,
        pool_recycle=1800,
    )
