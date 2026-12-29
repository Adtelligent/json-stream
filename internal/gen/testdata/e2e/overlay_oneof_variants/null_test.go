package fixture

import (
	"reflect"
	"testing"
)

// A member given as null is a member that is not there: it does not fill the oneof, and
// it does not take the place of the member the oneof holds.
func TestParsingANullMemberOfAOneof(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		want isHolder_Kind
	}{
		{"a message alone", `{"name":"n","ref":null}`, nil},
		{"a number alone", `{"name":"n","num":null}`, nil},
		{"a message after a number", `{"num":7,"ref":null,"name":"n"}`, &Holder_Num{Num: 7}},
		{"a message before a number", `{"ref":null,"num":7,"name":"n"}`, &Holder_Num{Num: 7}},
		{"a number after a message", `{"ref":{"id":"r"},"num":null,"name":"n"}`, &Holder_Ref{Ref: &Ref{Id: "r"}}},
		{"a number before a message", `{"num":null,"ref":{"id":"r"},"name":"n"}`, &Holder_Ref{Ref: &Ref{Id: "r"}}},
		{"both null", `{"num":null,"ref":null,"name":"n"}`, nil},
		// As for any other field, a later null of the same member takes the value back.
		{"the member itself, null later", `{"ref":{"id":"r"},"ref":null,"name":"n"}`, nil},
		{"the member itself, null earlier", `{"ref":null,"ref":{"id":"r"},"name":"n"}`, &Holder_Ref{Ref: &Ref{Id: "r"}}},
		{"an empty message is a message", `{"name":"n","ref":{}}`, &Holder_Ref{Ref: &Ref{}}},
		{"a zero is a number", `{"name":"n","num":0}`, &Holder_Num{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got Holder
			if err := UnmarshalJson([]byte(tc.json), &got); err != nil {
				t.Fatal(err)
			}
			if want := (Holder{Name: "n", Kind: tc.want}); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v with %+v, want %+v", got, got.Kind, want.Kind)
			}
		})
	}

	t.Run("a null does not take the place of a member read earlier into the same value", func(t *testing.T) {
		got := Holder{Kind: &Holder_Num{Num: 7}}
		if err := UnmarshalJson([]byte(`{"ref":null}`), &got); err != nil {
			t.Fatal(err)
		}
		if want := (Holder{Kind: &Holder_Num{Num: 7}}); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got.Kind, want.Kind)
		}
	})
}
