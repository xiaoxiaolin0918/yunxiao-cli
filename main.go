package main

import (
	_ "time/tzdata" // #432: embed the zone database so Asia/Shanghai resolves on Windows without GOROOT zoneinfo

	"github.com/yunxiao-cli/yunxiao/cmd"
)

func main() {
	cmd.Execute()
}
