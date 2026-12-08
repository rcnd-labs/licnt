// Package frontend 는 빌드한 화면과 추적 스크립트를 바이너리에 담는다. 빌드 결과(dist)는 커밋하지 않는다. (make web)
package frontend

import (
	"embed"
	"io/fs"
)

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

// Web 은 빌드한 관리자 화면(index.html, assets/)이다. 빌드하지 않았으면 index.html 이 없다.
func Web() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}
	return sub
}
