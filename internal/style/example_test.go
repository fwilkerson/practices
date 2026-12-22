package style_test

import (
	"fmt"

	"github.com/fwilkerson/practices/internal/style"
)

func ExampleCheck() {
	src := `package order

func pay() {
	err := charge()

	if err != nil {
		panic(err)
	}
	ship()
}
`
	fixed, problems, err := style.Check("order.go", []byte(src))
	if err != nil {
		panic(err)
	}

	for _, p := range problems {
		fmt.Printf("order.go:%d: %s\n", p.Line, p.Msg)
	}

	fmt.Printf("\n%s", fixed)
	// Output:
	// order.go:6: the line breaks this rule: an if sits directly under the statement it checks
	// order.go:9: the line breaks this rule: a blank line follows a closing brace
	//
	// package order
	//
	// func pay() {
	// 	err := charge()
	// 	if err != nil {
	// 		panic(err)
	// 	}
	//
	// 	ship()
	// }
}
