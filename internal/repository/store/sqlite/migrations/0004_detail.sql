-- M11: 상세 보관 기간. 정리 진행을 사이트에 기록하고, 조회에 쓰지 않는 항목 집계의 날짜 색인을 지운다.
ALTER TABLE site ADD COLUMN cleaned_day TEXT NOT NULL DEFAULT '';
ALTER TABLE site ADD COLUMN detail_from TEXT NOT NULL DEFAULT '';
DROP INDEX dim_stat_site_day;
