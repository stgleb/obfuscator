package main

import (
	"fmt"
	"os"

	"github.com/stgleb/obfuscator"
)

var script = `
var arr = [
    "Apple",
    "Banana",
    "Pear"
];

for (var v in arr) {
    console.log(arr[v])
}
`

func main() {
	result, err := obfuscator.Obfuscate([]byte(script))

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println(result)
}
