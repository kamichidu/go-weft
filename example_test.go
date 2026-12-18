package weft_test

import (
	"fmt"

	"github.com/kamichidu/go-weft"
)

func Example() {
	g, err := weft.NewGraph(
		[]weft.Node{
			{ID: "a"},
			{ID: "b"},
			{ID: "c"},
		},
		[]weft.Edge{
			{ID: "ab", From: "a", To: "b"},
			{ID: "bc", From: "b", To: "c"},
		},
	)
	if err != nil {
		panic(err)
	}

	for id := range weft.BreadthFirst(g, "a") {
		fmt.Println(id)
	}

	fmt.Println(weft.Reachable(g, "a", "c"))
	fmt.Println(weft.Reachable(weft.Reverse(g), "c", "a"))
	// Output:
	// a
	// b
	// c
	// true
	// true
}
