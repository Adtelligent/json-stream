package fixture

import (
	"bytes"
	"reflect"
	"testing"
	"unsafe"
)

type getValue func(path []byte) (unsafe.Pointer, reflect.Type, error)

func requireNoAllocations(t *testing.T, get getValue, path string, want unsafe.Pointer, wantErr error) {
	t.Helper()
	var (
		ptr unsafe.Pointer
		err error
		key = []byte(path)
	)
	allocs := testing.AllocsPerRun(100, func() { ptr, _, err = get(key) })
	if ptr != want || err != wantErr {
		t.Errorf("%s: got %p and error %v, want %p and %v", path, ptr, err, want, wantErr)
	}
	if allocs != 0 {
		t.Errorf("%s: %v allocations, want none", path, allocs)
	}
}

func TestGetValueFindsAField(t *testing.T) {
	r := filledRequest()
	r.Imp = append(r.Imp, &Imp{Id: "imp-2"})
	for path, want := range map[string]unsafe.Pointer{
		"Request.Id":                 unsafe.Pointer(&r.Id),
		"Request.Imp":                unsafe.Pointer(&r.Imp),
		"Request.Imp.1":              unsafe.Pointer(&r.Imp[1]),
		"Request.Imp.1.Id":           unsafe.Pointer(&r.Imp[1].Id),
		"Request.Imp.Id":             unsafe.Pointer(&r.Imp[0].Id),
		"Request.Imp.0.Battr.1":      unsafe.Pointer(&r.Imp[0].Battr[1]),
		"Request.Cur.any":            unsafe.Pointer(&r.Cur[0]),
		"Request.Device":             unsafe.Pointer(&r.Device),
		"Request.Device.Geo.Country": unsafe.Pointer(&r.Device.Geo.Country),
	} {
		requireNoAllocations(t, r.GetValueUnsafePointer, path, want, nil)
	}

	oneof := r.DistributionchannelOneof.(*Request_Site)
	requireNoAllocations(t, oneof.GetValueUnsafePointer, "Request_Site.Site.Publisher.Id", unsafe.Pointer(&oneof.Site.Publisher.Id), nil)
}

func TestGetValueOfAFieldThatIsNotSet(t *testing.T) {
	r := &Request{Imp: []*Imp{nil}, Device: &Device{Segments: map[int32]*Segment{1: nil}}}
	for _, path := range []string{"Request.Device.Geo", "Request.Device.Geo.Country", "Request.Imp.0", "Request.Imp.0.Id", "Request.Imp.Id", "Request.Cur.any"} {
		requireNoAllocations(t, r.GetValueUnsafePointer, path, nil, errNotSet)
	}
	if _, _, err := r.GetValueUnsafePointer([]byte("Request.Device.Segments.1.Id")); err != errNotSet {
		t.Errorf("nil map value: got error %v, want %v", err, errNotSet)
	}
}

func TestGetValueRejectsAWrongPath(t *testing.T) {
	r := filledRequest()
	for path, want := range map[string]string{
		"":                      `path "" names no field`,
		"Request":               `path "Request" names no field`,
		"Request.":              "field not found: ",
		"Other.Id":              "incorrect path: Other",
		"Request.Nope":          "field not found: Nope",
		"Request..Id":           "field not found: ",
		"Request.Imp.9.Id":      "invalid index for slice Imp: 9",
		"Request.Imp.-1":        "invalid index for slice Imp: -1",
		"Request.Imp.0.Battr.7": "invalid index for slice Battr: 7",
	} {
		if _, _, err := r.GetValueUnsafePointer([]byte(path)); err == nil || err.Error() != want {
			t.Errorf("%q: got error %v, want %s", path, err, want)
		}
	}
}

func TestSplitPathReturnsWhatBytesSplitDoes(t *testing.T) {
	for _, path := range []string{"", ".", "a", "a.", ".a", "a..b", "a.b.c"} {
		got, want := splitPath(nil, []byte(path)), bytes.Split([]byte(path), []byte("."))
		if len(got) != len(want) || !bytes.Equal(bytes.Join(got, []byte("|")), bytes.Join(want, []byte("|"))) {
			t.Errorf("splitPath(%q) = %q, want %q", path, got, want)
		}
	}
}
