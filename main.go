package main

import (
	"fmt"
	"os"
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
		return
	} else {
		fmt.Println("Unknown command:", os.Args[1])
		return
	}
}
