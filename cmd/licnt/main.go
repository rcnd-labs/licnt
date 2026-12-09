// Command licnt 는 licnt 서버를 실행한다.
package main

import (
	"fmt"
	"os"

	"github.com/rcnd-labs/rcnd-common/apps"

	"github.com/gtcheols/rcnd-licnt/internal/runner"
)

// version, build 는 빌드할 때 -ldflags 로 바꾼다.
var (
	version = "0.1.0-dev"
	build   = "local"
)

func main() {
	r := runner.New()
	opts := append(runner.Options(),
		apps.WithVersion(version, build),
		apps.WithPreparer(r.Prepare),
		apps.WithFinalizer(r.Finalize),
	)

	exitCode, err := apps.CreateAndRun("licnt", r.Run, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "licnt: %v\n", err)
	}
	os.Exit(exitCode)
}
