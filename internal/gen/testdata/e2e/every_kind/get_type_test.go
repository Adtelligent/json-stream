package fixture

import "testing"

func TestGetTypeOfAOneofFieldIsNil(t *testing.T) {
	if typ := GetType("Holder.KindOneof"); typ != nil {
		t.Errorf(`GetType("Holder.KindOneof") = %v; want nil, as in v1.0.4: consumers read nil as "no rule can apply to this key"`, typ)
	}
}
