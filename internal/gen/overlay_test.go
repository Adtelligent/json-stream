package gen

import (
	"strings"
	"testing"
)

func TestOverlayConfigErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config map[string][]string
		want   string
	}{
		{"unknown message", map[string][]string{"Nope": nil}, "Nope, which is not a message"},
		{"oneof wrapper", map[string][]string{"Request_Site": nil}, "Request_Site, which is not a message"},
		{"unknown field", map[string][]string{"Request": {"Nope"}}, "Request.Nope, which is not a field"},
		{"not a list of messages", map[string][]string{"Request": {"Cur"}}, "Request.Cur, which is not a slice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true, Overlay: tc.config})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Generate error = %v, want one about %q", err, tc.want)
			}
		})
	}
}

func TestOverlayIsWrittenOnlyForReachedMessages(t *testing.T) {
	out, err := Generate(loadFixture(t, goldenFixture), Options{Overlay: map[string][]string{"Device": nil}})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, string(out.QTPL), "func geoJSONWithOverlay(", "Geo is reached from Device")
	assertContains(t, string(out.QTPL), "func segmentJSONWithOverlay(", "Segment is reached through a map")
	assertNotContains(t, string(out.QTPL), "func impJSONWithOverlay(", "Imp is not reached from Device")
	assertContains(t, string(out.Structure), "func (dst *Device) WriteJSONWithOverlay(", "Device is a root")
	assertNotContains(t, string(out.Structure), "func (dst *Geo) WriteJSONWithOverlay(", "Geo is not a root")
}
