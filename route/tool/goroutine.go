package tool

import (
	"log"
	"runtime/debug"
)

func Run_safe_goroutine(name string, fn func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("[PANIC] goroutine %s recovered: %v\n%s", name, recovered, debug.Stack())
		}
	}()
	fn()
}
