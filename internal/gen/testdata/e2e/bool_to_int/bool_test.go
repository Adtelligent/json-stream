package fixture

import "testing"

func TestBoolIsWrittenAsOneOrZero(t *testing.T) {
	cases := []struct {
		isTest bool
		want   string
	}{
		{true, `{"id":"req-1","test":1}`},
		{false, `{"id":"req-1","test":0}`},
	}
	for _, c := range cases {
		got, err := (&Request{Id: "req-1", Test: c.isTest}).MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("Test=%v: got %s, want %s", c.isTest, got, c.want)
		}
	}
}
