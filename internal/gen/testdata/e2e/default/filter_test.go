package fixture

import "testing"

type keepAll struct{}

func (keepAll) Keep(path, field []byte) bool { return true }

func TestFilterThatKeepsAllChangesNothing(t *testing.T) {
	r := filledRequest()
	r.Filter(keepAll{})

	requireSameRequest(t, r, filledRequest())
}
