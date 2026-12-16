package fixture

import "testing"

type keepNothing struct{}

func (keepNothing) Keep(path, field []byte) bool { return false }

type keepAll struct{}

func (keepAll) Keep(path, field []byte) bool { return true }

type dropField struct {
	path, field string
}

func (d dropField) Keep(path, field []byte) bool {
	return string(path) != d.path || string(field) != d.field
}

func TestFilterThatKeepsNothingZeroesEveryField(t *testing.T) {
	h := filledHolder()
	h.Filter(keepNothing{})

	if set := fieldsWhere(h, false); len(set) != 0 {
		t.Errorf("%v are set after a Filter that keeps nothing; want their zero values", set)
	}
}

func TestFilterThatKeepsAllChangesNothing(t *testing.T) {
	h := filledHolder()
	h.Filter(keepAll{})

	requireSameHolder(t, h, filledHolder())
}

func TestFilterReachesEveryStructOfAStructpbSlice(t *testing.T) {
	h := filledHolder()
	h.Filter(dropField{path: "Holder.Structs", field: "secret"})

	for i, s := range h.Structs {
		if _, ok := s.Fields["secret"]; ok {
			t.Errorf("Structs[%d] keeps secret after a Filter that drops Holder.Structs.secret", i)
		}
		if _, ok := s.Fields["public"]; !ok {
			t.Errorf("Structs[%d] lost public, which the Filter keeps", i)
		}
	}
}

func TestFilterReachesEveryStructOfAStructpbMap(t *testing.T) {
	h := filledHolder()
	h.Filter(dropField{path: "Holder.StructByName", field: "secret"})

	for k, s := range h.StructByName {
		if _, ok := s.Fields["secret"]; ok {
			t.Errorf("StructByName[%q] keeps secret after a Filter that drops Holder.StructByName.secret", k)
		}
		if _, ok := s.Fields["public"]; !ok {
			t.Errorf("StructByName[%q] lost public, which the Filter keeps", k)
		}
	}
}

func TestFilterReachesTheMessagesOfAnUnsignedKeyMap(t *testing.T) {
	h := filledHolder()
	h.Filter(dropField{path: "Holder.ItemByUint32", field: "Id"})

	for k, item := range h.ItemByUint32 {
		if item.Id != "" {
			t.Errorf("ItemByUint32[%d].Id = %q after a Filter that drops Holder.ItemByUint32.Id; want empty", k, item.Id)
		}
	}
}

func TestFilterReachesTheMessagesOfABoolKeyMap(t *testing.T) {
	h := filledHolder()
	h.Filter(dropField{path: "Holder.ItemByFlag", field: "Id"})

	for k, item := range h.ItemByFlag {
		if item.Id != "" {
			t.Errorf("ItemByFlag[%t].Id = %q after a Filter that drops Holder.ItemByFlag.Id; want empty", k, item.Id)
		}
	}
}
