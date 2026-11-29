//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

type con struct{}

func (con) Status(s string) { fmt.Println(s) }
func (con) Progress(f float64, d string) {
	if d != "" {
		fmt.Printf("  %3.0f%% %s\n", f*100, d)
	}
}
func (con) Done()          {}
func (con) Fail(err error) { fmt.Println(T.err+":", err); os.Exit(1) }

func hide(c *exec.Cmd) {}

func main() {
	setLang(0x19)
	install(con{})
}
