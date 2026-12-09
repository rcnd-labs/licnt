-- M11: 상세 보관 기간과 번호 저장.
--  - 사이트에 내부 번호(site_no)와 정리 진행(cleaned_day, detail_from)을 둔다.
--  - 경로와 항목 값은 사전 테이블(path_dic, dim_value_dic)에 한 번만 두고 집계에는 번호를 저장한다.
--  - 조회에 도움이 되지 않으면서 크기만 차지하는 색인(page_stat_site_hour, dim_stat_site_day)은 만들지 않는다.
ALTER TABLE site ADD COLUMN site_no INTEGER NOT NULL DEFAULT 0;
UPDATE site SET site_no = rowid;
CREATE UNIQUE INDEX site_site_no ON site (site_no);
ALTER TABLE site ADD COLUMN cleaned_day TEXT NOT NULL DEFAULT '';
ALTER TABLE site ADD COLUMN detail_from TEXT NOT NULL DEFAULT '';

CREATE TABLE path_dic (
    path_id INTEGER PRIMARY KEY,
    site_no INTEGER NOT NULL,
    path    TEXT NOT NULL,
    UNIQUE (site_no, path)
);

CREATE TABLE dim_value_dic (
    value_id INTEGER PRIMARY KEY,
    value    TEXT NOT NULL UNIQUE
);

INSERT INTO path_dic (site_no, path)
SELECT DISTINCT s.site_no, x.path
FROM (SELECT site_id, path FROM page_stat UNION SELECT site_id, path FROM dim_stat UNION SELECT site_id, path FROM total_counter) x
JOIN site s ON s.site_id = x.site_id
WHERE x.path <> ''
ORDER BY 1, 2;

INSERT INTO dim_value_dic (value) SELECT DISTINCT value FROM dim_stat ORDER BY 1;

-- 사이트 전체의 행은 path_id 가 0 이다.
CREATE TABLE page_stat_new (
    site_no  INTEGER NOT NULL,
    path_id  INTEGER NOT NULL,
    is_event INTEGER NOT NULL,
    hour     INTEGER NOT NULL,
    views    INTEGER NOT NULL,
    visits   INTEGER NOT NULL,
    PRIMARY KEY (site_no, path_id, is_event, hour)
) WITHOUT ROWID;
INSERT INTO page_stat_new
SELECT s.site_no, coalesce(p.path_id, 0), g.is_event, g.hour, g.views, g.visits
FROM page_stat g
JOIN site s ON s.site_id = g.site_id
LEFT JOIN path_dic p ON p.site_no = s.site_no AND p.path = g.path AND g.path <> ''
ORDER BY 1, 2, 3, 4;
DROP TABLE page_stat;
ALTER TABLE page_stat_new RENAME TO page_stat;

-- kind: 1 referrer, 2 campaign, 3 browser, 4 os, 5 size, 6 language. day: 1970-01-01 부터의 일 수.
CREATE TABLE dim_stat_new (
    site_no  INTEGER NOT NULL,
    kind     INTEGER NOT NULL,
    path_id  INTEGER NOT NULL,
    day      INTEGER NOT NULL,
    value_id INTEGER NOT NULL,
    views    INTEGER NOT NULL,
    visits   INTEGER NOT NULL,
    PRIMARY KEY (site_no, kind, path_id, day, value_id)
) WITHOUT ROWID;
INSERT INTO dim_stat_new
SELECT s.site_no,
       CASE d.kind WHEN 'referrer' THEN 1 WHEN 'campaign' THEN 2 WHEN 'browser' THEN 3 WHEN 'os' THEN 4 WHEN 'size' THEN 5 ELSE 6 END,
       coalesce(p.path_id, 0), CAST(julianday(d.day) - 2440587.5 AS INTEGER), v.value_id, d.views, d.visits
FROM dim_stat d
JOIN site s ON s.site_id = d.site_id
JOIN dim_value_dic v ON v.value = d.value
LEFT JOIN path_dic p ON p.site_no = s.site_no AND p.path = d.path AND d.path <> ''
ORDER BY 1, 2, 3, 4, 5;
DROP TABLE dim_stat;
ALTER TABLE dim_stat_new RENAME TO dim_stat;

CREATE TABLE total_counter_new (
    site_no INTEGER NOT NULL,
    path_id INTEGER NOT NULL,
    views   INTEGER NOT NULL,
    visits  INTEGER NOT NULL,
    PRIMARY KEY (site_no, path_id)
) WITHOUT ROWID;
INSERT INTO total_counter_new
SELECT s.site_no, coalesce(p.path_id, 0), t.views, t.visits
FROM total_counter t
JOIN site s ON s.site_id = t.site_id
LEFT JOIN path_dic p ON p.site_no = s.site_no AND p.path = t.path AND t.path <> ''
ORDER BY 1, 2;
DROP TABLE total_counter;
ALTER TABLE total_counter_new RENAME TO total_counter;

-- 사람이 sqlite3 로 열어 볼 때 문자열로 풀어 보여 주는 보기. 코드는 쓰지 않는다.
CREATE VIEW page_stat_v AS
SELECT s.site_id, coalesce(p.path, '') AS path, g.is_event, g.hour, datetime(g.hour, 'unixepoch') AS hour_utc, g.views, g.visits
FROM page_stat g
JOIN site s ON s.site_no = g.site_no
LEFT JOIN path_dic p ON p.path_id = g.path_id;

CREATE VIEW dim_stat_v AS
SELECT s.site_id,
       CASE d.kind WHEN 1 THEN 'referrer' WHEN 2 THEN 'campaign' WHEN 3 THEN 'browser' WHEN 4 THEN 'os' WHEN 5 THEN 'size' ELSE 'language' END AS kind,
       coalesce(p.path, '') AS path, date(d.day * 86400, 'unixepoch') AS day, v.value, d.views, d.visits
FROM dim_stat d
JOIN site s ON s.site_no = d.site_no
JOIN dim_value_dic v ON v.value_id = d.value_id
LEFT JOIN path_dic p ON p.path_id = d.path_id;
