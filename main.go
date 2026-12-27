package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: delos <command>")
		return
	} else if os.Args[1] == "version" {
		fmt.Println("delos 0.1.0")
		return
	} else if os.Args[1] == "run" {
		if len(os.Args) < 3 {
			fmt.Println("Usage: delos run <program>")
			return
		}
		fmt.Println("Running:", os.Args[2])

		cmd := exec.Command(os.Args[2], os.Args[3:]...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		err := cmd.Run()
		if err != nil {
			fmt.Println("Problem:", err)
			return
		}
	} else {
		fmt.Println("Unknown command:", os.Args[1])
		return
	}
}
