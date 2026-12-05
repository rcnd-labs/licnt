// Cloud Run 이미지와 같은 조건(cgo 없음, linux/amd64)으로 빌드되는지 확인한다.
package main

import (
	"fmt"

	"github.com/benbjohnson/litestream"
	"github.com/benbjohnson/litestream/gs"
	_ "modernc.org/sqlite"
)

func main() {
	fmt.Println(litestream.NewDB("x.db").Path(), gs.NewReplicaClient().Type())
}
