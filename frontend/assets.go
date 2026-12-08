// Package frontend 는 빌드한 화면과 추적 스크립트를 바이너리에 담는다. 빌드 결과(dist)는 커밋하지 않는다. (make web)
package frontend

import "embed"

//go:embed all:dist
var dist embed.FS

// CountScript 는 빌드한 count.js 이다. 빌드하지 않았으면 nil 이다.
func CountScript() []byte {
	b, err := dist.ReadFile("dist/count.js")
	if err != nil {
		return nil
	}
	return b
}
