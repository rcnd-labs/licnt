-- M13: 월별 보관. 보관 파일로 저장을 마친 달을 기록한다. (month: YYYY-MM)
-- 보관한 달만 상세 집계를 합치고 지운다. 같은 달을 두 번 보관하지 않게 하는 기록이기도 하다.
CREATE TABLE archive (
    month       TEXT PRIMARY KEY,
    archived_at INTEGER NOT NULL
) WITHOUT ROWID;
