// Package testhelper makes the test program of a package also usable as the program that a test runs as a task:
// importing it (for its init) turns the program into a helper when TASKFRAME_TEST_HELPER says what it does. Only tests
// import it.
package testhelper

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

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
	case "choices": // three branches, a blank line, one twice, and a line with a control character
		fmt.Print("main\n\n  dev  \nmain\nbad\x01line\nfeature/x\r\n")
		os.Exit(0)
	case "whoami": // what a program learns about where it runs
		fmt.Printf("project=%s task=%s dir=%s\n", os.Getenv("TASKFRAME_PROJECT"), os.Getenv("TASKFRAME_TASK"), os.Getenv("TASKFRAME_TASK_DIR"))
		os.Exit(0)
	case "env":
		fmt.Println("TF_TEST_VAR=" + os.Getenv("TF_TEST_VAR"))
		os.Exit(0)
	case "secret": // what a program learns of a secret field: the environment variable, and its own arguments
		fmt.Printf("TASKFRAME_SECRET_PASS=%s args=%v\n", os.Getenv("TASKFRAME_SECRET_PASS"), os.Args[1:])
		os.Exit(0)
	case "oem":
		os.Stdout.Write([]byte{'g', 0x84, 'n', 'g', 0x81, 0xe1, '\n'}) // "gäng" + ü + ß in code page 850
		os.Exit(0)
	case "step": // the first argument says what it does: a number (the exit code), "sleep" or "mkgit"
		switch os.Args[1] {
		case "sleep":
			fmt.Println("sleeping")
			time.Sleep(60 * time.Second)
		case "mkgit":
			os.MkdirAll(".git", 0o755)
			fmt.Println("made .git")
		default:
			code, _ := strconv.Atoi(os.Args[1])
			fmt.Println("step", os.Args[2:])
			os.Exit(code)
		}
		os.Exit(0)
	case "sleep":
		fmt.Println("started")
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
}
