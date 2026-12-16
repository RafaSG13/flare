package main

import (
	"fmt"
	"os"

	"example.com/mini/util"
)

func main() {
	name := "world"
	if len(os.Args) > 1 {
		name = os.Args[1]
	}
	fmt.Println(util.Shout("hello, " + name))
}
