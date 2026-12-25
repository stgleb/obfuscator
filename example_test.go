package obfuscator_test

import (
	"fmt"
	"log"

	"github.com/stgleb/obfuscator"
)

func ExampleObfuscate() {
	script := `
var arr = [
    "Apple",
    "Banana",
    "Pear"
];

for (var v in arr) {
    console.log(arr[v])
}
`

	packed, err := obfuscator.Obfuscate([]byte(script))
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(packed)
	// Output:
	// for(s='v~ v,~r=["Apple","Banana","Pe~"];for(v in ~r)console.log(~r[v])~ar',i=0;j='~'[i++];)with(s.split(j))s=join(pop());eval(s)
}
