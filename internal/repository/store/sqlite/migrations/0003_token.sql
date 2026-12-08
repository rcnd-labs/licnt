-- M8: 통계 조회용 API 토큰. 원문은 저장하지 않는다.
CREATE TABLE api_token (
    token_id   TEXT PRIMARY KEY,
    token_hash BLOB NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    site_id    TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    revoked_at INTEGER NOT NULL -- 0 이면 사용 중
);
