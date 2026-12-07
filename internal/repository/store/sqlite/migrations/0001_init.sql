-- M2: 사이트, 시간 단위 집계, 누적 카운터. 방문자·솔트·토큰·항목 집계는 쓰는 마일스톤에서 추가한다.
CREATE TABLE site (
    site_id           TEXT PRIMARY KEY,
    site_code         TEXT NOT NULL UNIQUE,
    name              TEXT NOT NULL,
    domain            TEXT NOT NULL,
    timezone          TEXT NOT NULL,
    retention_days    INTEGER NOT NULL,
    counter_enabled   INTEGER NOT NULL,
    restrict_domain   INTEGER NOT NULL,
    exclude_localhost INTEGER NOT NULL,
    excluded_ips      TEXT NOT NULL,
    created_at        INTEGER NOT NULL
);

CREATE TABLE page_stat (
    site_id  TEXT NOT NULL,
    path     TEXT NOT NULL,
    is_event INTEGER NOT NULL,
    hour     INTEGER NOT NULL,
    views    INTEGER NOT NULL,
    visits   INTEGER NOT NULL,
    PRIMARY KEY (site_id, path, is_event, hour)
) WITHOUT ROWID;

CREATE INDEX page_stat_site_hour ON page_stat (site_id, hour);

CREATE TABLE total_counter (
    site_id TEXT NOT NULL,
    path    TEXT NOT NULL,
    views   INTEGER NOT NULL,
    visits  INTEGER NOT NULL,
    PRIMARY KEY (site_id, path)
) WITHOUT ROWID;
