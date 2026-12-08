-- M4: 방문 판정(솔트, 방문자 해시)과 항목 집계.
CREATE TABLE salt (
    created_at INTEGER PRIMARY KEY,
    salt       BLOB NOT NULL
);

CREATE TABLE visitor (
    site_id      TEXT NOT NULL,
    path         TEXT NOT NULL,
    is_event     INTEGER NOT NULL,
    visitor_hash BLOB NOT NULL,
    expires_at   INTEGER NOT NULL,
    PRIMARY KEY (site_id, path, is_event, visitor_hash)
) WITHOUT ROWID;

CREATE INDEX visitor_expires ON visitor (expires_at);

CREATE TABLE dim_stat (
    site_id TEXT NOT NULL,
    kind    TEXT NOT NULL,
    path    TEXT NOT NULL,
    day     TEXT NOT NULL,
    value   TEXT NOT NULL,
    views   INTEGER NOT NULL,
    visits  INTEGER NOT NULL,
    PRIMARY KEY (site_id, kind, path, day, value)
) WITHOUT ROWID;

CREATE INDEX dim_stat_site_day ON dim_stat (site_id, day);
