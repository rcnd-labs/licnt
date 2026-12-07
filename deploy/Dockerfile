# 로컬에서 만든 정적 바이너리(bin/dist/licnt)를 복사만 한다. (make image)
# 셸이 없는 기반 이미지이다. 시간대 데이터는 바이너리에 포함되어 있다.
FROM gcr.io/distroless/static-debian12
COPY licnt /licnt
ENTRYPOINT ["/licnt"]
