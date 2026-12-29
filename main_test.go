package main

import (
	"fmt"
	"os"
	"time"
)

// The test program is also the program that the tests run as a task (TASKFRAME_TEST_HELPER says what it does).
func init() {
	switch os.Getenv("TASKFRAME_TEST_HELPER") {
	case "":
		return
	case "echo":
		fmt.Println("line one")
		fmt.Fprintln(os.Stderr, "line two (error output)")
		fmt.Printf("project=%t task=%s\n", os.Getenv("TASKFRAME_PROJECT") != "", os.Getenv("TASKFRAME_TASK"))
		if len(os.Args) > 1 {
			fmt.Println("args:", os.Args[1:])
		}
		os.Exit(3)
	case "oem":
		os.Stdout.Write([]byte{'g', 0x84, 'n', 'g', 0x81, 0xe1, '\n'}) // "gäng" + ü + ß in code page 850
		os.Exit(0)
	case "sleep":
		fmt.Println("started")
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
}
