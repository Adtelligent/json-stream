package fixture

import (
	"strings"
	"testing"
)

// The resolver keeps 16 segments on the stack, a deeper path has to work as well.
func TestGetValueFindsAFieldAtAnyDepth(t *testing.T) {
	for depth := range 40 {
		id := "leaf"
		root := &Node{Id: &id}
		for range depth {
			root = &Node{Child: root}
		}
		path := "Node." + strings.Repeat("Child.", depth) + "Id"

		ptr, _, err := root.GetValueUnsafePointer([]byte(path))
		if err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
		if got := *(**string)(ptr); got != &id {
			t.Fatalf("depth %d: got %p, want %p", depth, got, &id)
		}
	}
}
