package handlers

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"
)

// csvText 는 표 계산 도구가 수식으로 읽을 수 있는 값 앞에 작은따옴표를 붙인다.
func csvText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r\n＝＋－＠", []rune(s)[0]) {
		return "'" + s
	}
	return s
}

// ExportStats 는 집계를 CSV 로 내려준다. 앞의 BOM 은 표 계산 도구가 UTF-8 로 읽게 한다.
func (h *Stats) ExportStats(c *echo.Context) error {
	out, err := h.stats.Export(c.Request().Context(), h.query(c))
	if err != nil {
		return WriteError(c, err)
	}
	buf := bytes.NewBufferString("\ufeff")
	w := csv.NewWriter(buf)
	_ = w.Write([]string{"date", "path", "event", "views", "visits"}) // 메모리에 쓰므로 실패하지 않는다
	for _, r := range out.Rows {
		_ = w.Write([]string{r.Date, csvText(r.Path), strconv.FormatBool(r.IsEvent),
			strconv.FormatInt(r.Views, 10), strconv.FormatInt(r.Visits, 10)})
	}
	w.Flush()
	c.Response().Header().Set("Content-Disposition", `attachment; filename="licnt_`+out.From+`_`+out.To+`.csv"`)
	return c.Blob(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}
