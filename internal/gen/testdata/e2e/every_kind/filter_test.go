package fixture

import (
	"reflect"
	"testing"
)

type keepNothing struct{}

func (keepNothing) Keep(path, field []byte) bool { return false }

type keepAll struct{}

func (keepAll) Keep(path, field []byte) bool { return true }

func filledHolder() *Holder {
	name := "name"
	counts := map[string]int32{"a": 1, "b": 2}
	return &Holder{
		Int:       -1,
		Int8:      -2,
		Int16:     -3,
		Int32:     -4,
		Int64:     -5,
		Uint:      6,
		Uint8:     7,
		Uint16:    8,
		Uint32:    9,
		Uint64:    10,
		Float32:   1.5,
		Float64:   2.5,
		Status:    3,
		Text:      "text",
		Flag:      true,
		Raw:       []byte("raw"),
		Tags:      []string{"a", "b"},
		Labels:    map[string]string{"k": "v"},
		Name:      &name,
		Child:     &Child{Id: "child"},
		Inline:    Child{Id: "inline"},
		KindOneof: &Holder_Note{Note: "note"},
		Counts:    &counts,
	}
}

func fieldsWhere(h *Holder, isZero bool) []string {
	v := reflect.ValueOf(h).Elem()
	var names []string
	for i := range v.NumField() {
		if v.Field(i).IsZero() == isZero {
			names = append(names, v.Type().Field(i).Name)
		}
	}
	return names
}

func TestFilledHolderSetsEveryField(t *testing.T) {
	if unset := fieldsWhere(filledHolder(), true); len(unset) != 0 {
		t.Fatalf("filledHolder leaves %v zero, so no test sees what Filter does to them", unset)
	}
}

func TestZeroValueZeroesAFieldOfEveryKind(t *testing.T) {
	h := filledHolder()
	v := reflect.ValueOf(h).Elem()
	for i := range v.NumField() {
		ZeroValue(v.Field(i).Addr().UnsafePointer(), v.Type().Field(i).Type)
	}

	if set := fieldsWhere(h, false); len(set) != 0 {
		t.Errorf("ZeroValue left %v set", set)
	}
}

func TestFilterThatKeepsNothingZeroesEveryFieldButTheOneof(t *testing.T) {
	h := filledHolder()
	h.Filter(keepNothing{})

	for _, name := range fieldsWhere(h, false) {
		if name == "KindOneof" {
			continue
		}
		t.Errorf("%s = %v after a Filter that keeps nothing; want its zero value", name, reflect.ValueOf(*h).FieldByName(name))
	}
	if len(h.Tags) != 0 || len(h.Raw) != 0 {
		t.Errorf("a zeroed slice reports a length: Tags %d, Raw %d", len(h.Tags), len(h.Raw))
	}
}

func TestFilterThatKeepsNothingEmptiesTheOneof(t *testing.T) {
	h := filledHolder()
	h.Filter(keepNothing{})

	if h.KindOneof != nil {
		t.Errorf("KindOneof = %#v after a Filter that keeps nothing; want nil", h.KindOneof)
	}
}

func TestFilterThatKeepsAllChangesNothing(t *testing.T) {
	h := filledHolder()
	h.Filter(keepAll{})

	if want := filledHolder(); !reflect.DeepEqual(h, want) {
		t.Errorf("a Filter that keeps every field changed the value:\n got %+v\nwant %+v", h, want)
	}
}
