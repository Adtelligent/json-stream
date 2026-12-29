package fixture

import (
	"bytes"
	"reflect"
	"testing"
	"unsafe"
)

// memberFiller fills an empty oneof with member, and answers Redefine and Lookup from
// redefine and lookup.
type memberFiller struct {
	member   string
	redefine func(key string, dst unsafe.Pointer) RedefineResult
	lookup   func(path string) (OverlayAction, unsafe.Pointer)
	asked    *[]string
}

func (f memberFiller) Redefine(_ string, path, field []byte, _ unsafe.Pointer, dst unsafe.Pointer) RedefineResult {
	if f.redefine == nil {
		return RedefineKeep
	}
	return f.redefine(string(path)+"."+string(field), dst)
}

func (f memberFiller) FillOneof(path, member []byte) bool {
	key := string(path) + "." + string(member)
	if f.asked != nil {
		*f.asked = append(*f.asked, key)
	}
	return key == f.member
}

// memberOverlay is memberFiller as an Overlay: the two take the member in different ways.
type memberOverlay struct{ memberFiller }

func (memberOverlay) Touched(int, []byte) bool { return true }

func (o memberOverlay) Lookup(_ int, path []byte) (OverlayAction, unsafe.Pointer) {
	if o.lookup == nil {
		return OverlayKeep, nil
	}
	return o.lookup(string(path))
}

func (o memberOverlay) FillOneof(_ int, path []byte) bool {
	if o.asked != nil {
		*o.asked = append(*o.asked, string(path))
	}
	return string(path) == o.member
}

func TestCopyFillsAnEmptyOneofWithAMemberOfAnyKind(t *testing.T) {
	setNum := func(key string, dst unsafe.Pointer) RedefineResult {
		switch key {
		case "Holder.Num":
			*(*int32)(dst) = 7
			return RedefineSet
		case "Holder.Ref.Id":
			*(*string)(dst) = "new"
			return RedefineSet
		}
		return RedefineKeep
	}
	drop := func(key string, _ unsafe.Pointer) RedefineResult {
		if key == "Holder.Num" || key == "Holder.Ref" {
			return RedefineDrop
		}
		return RedefineKeep
	}

	for _, tc := range []struct {
		name   string
		filler memberFiller
		want   isHolder_Kind
	}{
		{"a number at its zero value", memberFiller{member: "Holder.Num"}, &Holder_Num{}},
		{"a number the redefiner sets", memberFiller{member: "Holder.Num", redefine: setNum}, &Holder_Num{Num: 7}},
		{"a number the redefiner drops", memberFiller{member: "Holder.Num", redefine: drop}, nil},
		{"a string with no json name", memberFiller{member: "Holder.Raw"}, &Holder_Raw{}},
		{"an empty message", memberFiller{member: "Holder.Ref"}, &Holder_Ref{Ref: &Ref{}}},
		{"a message the redefiner sets a field in", memberFiller{member: "Holder.Ref", redefine: setNum}, &Holder_Ref{Ref: &Ref{Id: "new"}}},
		{"a message the redefiner drops", memberFiller{member: "Holder.Ref", redefine: drop}, nil},
		{"no member", memberFiller{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orig := &Holder{Name: "n", Tail: 1}
			got := orig.CopyWithRedefiner(tc.filler)
			if want := (&Holder{Name: "n", Kind: tc.want, Tail: 1}); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v with %+v, want %+v", got, got.Kind, want.Kind)
			}
			if orig.Kind != nil {
				t.Errorf("the original was filled with %+v", orig.Kind)
			}
		})
	}
}

func TestCopyAsksOnlyAboutMembersWithAValueUntilOneIsPicked(t *testing.T) {
	var asked []string
	(&Holder{}).CopyWithRedefiner(memberFiller{asked: &asked})
	if want := []string{"Holder.Num", "Holder.Raw", "Holder.Ref"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked about %v, want %v", asked, want)
	}

	asked = nil
	(&Holder{}).CopyWithRedefiner(memberFiller{member: "Holder.Raw", asked: &asked})
	if want := []string{"Holder.Num", "Holder.Raw"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked about %v, want %v", asked, want)
	}

	asked = nil
	(&Holder{Kind: &Holder_Empty{}}).CopyWithRedefiner(memberFiller{member: "Holder.Num", asked: &asked})
	(&Holder{Kind: &Holder_Num{Num: 1}}).CopyWithRedefiner(memberFiller{member: "Holder.Ref", asked: &asked})
	if len(asked) != 0 {
		t.Errorf("asked about %v although the oneof holds a member", asked)
	}
}

func TestOverlayFillsAnEmptyOneofWithAMemberOfAnyKind(t *testing.T) {
	num, id := int32(7), "new"
	set := func(path string) (OverlayAction, unsafe.Pointer) {
		switch path {
		case "Holder.Num":
			return OverlaySet, unsafe.Pointer(&num)
		case "Holder.Ref.Id":
			return OverlaySet, unsafe.Pointer(&id)
		}
		return OverlayKeep, nil
	}
	drop := func(path string) (OverlayAction, unsafe.Pointer) {
		if path == "Holder.Num" || path == "Holder.Ref" {
			return OverlayDrop, nil
		}
		return OverlayKeep, nil
	}

	for _, tc := range []struct {
		name    string
		overlay memberOverlay
		want    isHolder_Kind
	}{
		{"a number at its zero value", memberOverlay{memberFiller{member: "Holder.Num"}}, &Holder_Num{}},
		{"a number the overlay sets", memberOverlay{memberFiller{member: "Holder.Num", lookup: set}}, &Holder_Num{Num: 7}},
		{"a number the overlay drops", memberOverlay{memberFiller{member: "Holder.Num", lookup: drop}}, nil},
		{"an empty message", memberOverlay{memberFiller{member: "Holder.Ref"}}, &Holder_Ref{Ref: &Ref{}}},
		{"a message the overlay sets a field in", memberOverlay{memberFiller{member: "Holder.Ref", lookup: set}}, &Holder_Ref{Ref: &Ref{Id: "new"}}},
		{"a message the overlay drops", memberOverlay{memberFiller{member: "Holder.Ref", lookup: drop}}, nil},
		{"a member that is never written", memberOverlay{memberFiller{member: "Holder.Raw"}}, nil},
		{"no member", memberOverlay{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := (&Holder{Name: "n", Kind: tc.want, Tail: 1}).MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			orig := &Holder{Name: "n", Tail: 1}
			var got bytes.Buffer
			orig.WriteJSONWithOverlay(&got, tc.overlay)
			if got.String() != string(want) {
				t.Errorf("got %s, want %s", &got, want)
			}
			if orig.Kind != nil {
				t.Errorf("the original was filled with %+v", orig.Kind)
			}
		})
	}
}

func TestOverlayAsksOnlyAboutMembersItWritesUntilOneIsPicked(t *testing.T) {
	var (
		asked []string
		out   bytes.Buffer
	)
	(&Holder{}).WriteJSONWithOverlay(&out, memberOverlay{memberFiller{asked: &asked}})
	if want := []string{"Holder.Num", "Holder.Ref"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked about %v, want %v", asked, want)
	}

	asked = nil
	(&Holder{}).WriteJSONWithOverlay(&out, memberOverlay{memberFiller{member: "Holder.Num", asked: &asked}})
	if want := []string{"Holder.Num"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked about %v, want %v", asked, want)
	}

	asked = nil
	(&Holder{Kind: &Holder_Empty{}}).WriteJSONWithOverlay(&out, memberOverlay{memberFiller{member: "Holder.Num", asked: &asked}})
	(&Holder{Kind: &Holder_Num{Num: 1}}).WriteJSONWithOverlay(&out, memberOverlay{memberFiller{member: "Holder.Ref", asked: &asked}})
	if len(asked) != 0 {
		t.Errorf("asked about %v although the oneof holds a member", asked)
	}
}

// A oneof that holds the wrapper of a message that is not set holds nothing: it is filled
// as a oneof that is nil.
func TestAMessageMemberThatIsNotSetIsFilledAsAnEmptyOneof(t *testing.T) {
	for _, tc := range []struct {
		member string
		want   isHolder_Kind
		asked  []string
	}{
		{"Holder.Ref", &Holder_Ref{Ref: &Ref{}}, []string{"Holder.Num", "Holder.Raw", "Holder.Ref"}},
		{"Holder.Num", &Holder_Num{}, []string{"Holder.Num"}},
		{"", nil, []string{"Holder.Num", "Holder.Raw", "Holder.Ref"}},
	} {
		t.Run("copy filled with "+tc.member, func(t *testing.T) {
			var asked []string
			orig := &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}
			got := orig.CopyWithRedefiner(memberFiller{member: tc.member, asked: &asked})
			if want := (&Holder{Name: "n", Kind: tc.want, Tail: 1}); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v with %+v, want %+v", got, got.Kind, want.Kind)
			}
			if !reflect.DeepEqual(asked, tc.asked) {
				t.Errorf("asked about %v, want %v", asked, tc.asked)
			}
			if ref, ok := orig.Kind.(*Holder_Ref); !ok || ref.Ref != nil {
				t.Errorf("the original was changed to %+v", orig.Kind)
			}
		})

		t.Run("overlay filled with "+tc.member, func(t *testing.T) {
			want, err := (&Holder{Name: "n", Kind: tc.want, Tail: 1}).MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			var (
				asked []string
				got   bytes.Buffer
			)
			orig := &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}
			orig.WriteJSONWithOverlay(&got, memberOverlay{memberFiller{member: tc.member, asked: &asked}})
			if got.String() != string(want) {
				t.Errorf("got %s, want %s", &got, want)
			}
			// The overlay is not asked about Raw, which is never written.
			wantAsked := tc.asked
			if len(wantAsked) == 3 {
				wantAsked = []string{"Holder.Num", "Holder.Ref"}
			}
			if !reflect.DeepEqual(asked, wantAsked) {
				t.Errorf("asked about %v, want %v", asked, wantAsked)
			}
			if ref, ok := orig.Kind.(*Holder_Ref); !ok || ref.Ref != nil {
				t.Errorf("the original was changed to %+v", orig.Kind)
			}
		})
	}

	t.Run("an overlay that fills no oneofs writes what a plain write does", func(t *testing.T) {
		orig := &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}
		want, err := orig.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		orig.WriteJSONWithOverlay(&got, plainOverlay{})
		if got.String() != string(want) {
			t.Errorf("got %s, want %s", &got, want)
		}
	})
}

// plainOverlay changes nothing and is not an OverlayOneofFiller.
type plainOverlay struct{}

func (plainOverlay) Touched(int, []byte) bool                           { return true }
func (plainOverlay) Lookup(int, []byte) (OverlayAction, unsafe.Pointer) { return OverlayKeep, nil }

func TestFillingAnEmptyOneofWithAnOverlayDoesNotAllocate(t *testing.T) {
	holder := &Holder{Name: "n", Tail: 1}
	for _, member := range []string{"Holder.Num", "Holder.Ref"} {
		// A pointer, as putting the struct itself into the interface allocates.
		overlay := &memberOverlay{memberFiller{member: member}}
		var out bytes.Buffer
		out.Grow(256)
		if n := testing.AllocsPerRun(200, func() {
			out.Reset()
			holder.WriteJSONWithOverlay(&out, overlay)
		}); n != 0 {
			t.Errorf("%s: %v allocations, want none", member, n)
		}
	}
}
