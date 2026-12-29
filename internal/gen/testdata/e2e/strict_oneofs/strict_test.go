package fixture

import (
	"reflect"
	"strings"
	"testing"
)

type foreignChannel struct{}

func (*foreignChannel) isRequest_Channel() {}

func written(t *testing.T, r *Request) string {
	t.Helper()
	out, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// A document that gives two members of a strict oneof is not read, because nothing says
// which of them it means. The error names both, in the order the document gives them.
func TestParsingTwoMembersOfAStrictOneofFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		want string
	}{
		{"site, then app", `{"id":"1","site":{"id":"s"},"app":{"id":"a"}}`, `both "site" and "app" are given, only one of them is allowed`},
		{"app, then site", `{"id":"1","app":{"id":"a"},"site":{"id":"s"}}`, `both "app" and "site" are given, only one of them is allowed`},
		{"another field between them", `{"site":{"id":"s"},"id":"1","app":{"id":"a"}}`, `both "site" and "app" are given`},
		{"an empty object first", `{"id":"1","site":{},"app":{"id":"a"}}`, `both "site" and "app" are given`},
		{"an empty object second", `{"id":"1","site":{"id":"s"},"app":{}}`, `both "site" and "app" are given`},
		{"a null of the second member before it", `{"id":"1","site":{"id":"s"},"app":null,"app":{"id":"a"}}`, `both "site" and "app" are given`},
		{"the first member twice", `{"id":"1","site":{"id":"s"},"site":{"id":"t"},"app":{"id":"a"}}`, `both "site" and "app" are given`},
		{"title, then num", `{"assets":[{"id":1,"title":{"len":9},"num":7}]}`, `both "title" and "num" are given, only one of them is allowed`},
		{"num, then title", `{"assets":[{"id":1,"num":7,"title":{"len":9}}]}`, `both "num" and "title" are given, only one of them is allowed`},
		{"title, then text", `{"assets":[{"id":1,"title":{"len":9},"text":"t"}]}`, `both "title" and "text" are given, only one of them is allowed`},
		{"text, then title", `{"assets":[{"id":1,"text":"t","title":{"len":9}}]}`, `both "text" and "title" are given, only one of them is allowed`},
		{"num, then text", `{"assets":[{"id":1,"num":7,"text":"t"}]}`, `both "num" and "text" are given, only one of them is allowed`},
		{"text, then num", `{"assets":[{"id":1,"text":"t","num":7}]}`, `both "text" and "num" are given, only one of them is allowed`},
		{"a zero and an empty string", `{"assets":[{"id":1,"num":0,"text":""}]}`, `both "num" and "text" are given`},
		{"three members", `{"assets":[{"id":1,"title":{"len":9},"num":7,"text":"t"}]}`, `both "title" and "num" are given`},
		{"in the second element of a list", `{"assets":[{"id":1,"title":{"len":9}},{"id":2,"text":"t","num":7}]}`, `both "text" and "num" are given`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got Request
			err := UnmarshalJson([]byte(tc.json), &got)
			if err == nil {
				t.Fatalf("%s is read as %s, want an error", tc.json, written(t, &got))
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s: the error does not say %q:\n%v", tc.json, tc.want, err)
			}
		})
	}
}

// One member is what a strict oneof is for, and a member given as null is one the message
// does not have, so neither of these is an error.
func TestParsingOneMemberOfAStrictOneof(t *testing.T) {
	site := &Request_Site{Site: &Site{Id: "s"}}
	app := &Request_App{App: &App{Id: "a"}}
	for _, tc := range []struct {
		name string
		json string
		want isRequest_Channel
	}{
		{"site alone", `{"id":"1","site":{"id":"s"}}`, site},
		{"app alone", `{"id":"1","app":{"id":"a"}}`, app},
		{"neither", `{"id":"1"}`, nil},
		{"site, then a null app", `{"id":"1","site":{"id":"s"},"app":null}`, site},
		{"a null app, then site", `{"id":"1","app":null,"site":{"id":"s"}}`, site},
		{"app, then a null site", `{"id":"1","app":{"id":"a"},"site":null}`, app},
		{"a null site, then app", `{"id":"1","site":null,"app":{"id":"a"}}`, app},
		{"both null", `{"id":"1","site":null,"app":null}`, nil},
		{"site twice keeps the last", `{"id":"1","site":{"id":"t"},"site":{"id":"s"}}`, site},
		{"site taken back by a null, then app", `{"id":"1","site":{"id":"s"},"site":null,"app":{"id":"a"}}`, app},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got Request
			if err := UnmarshalJson([]byte(tc.json), &got); err != nil {
				t.Fatal(err)
			}
			if want := (Request{Id: "1", Channel: tc.want}); !reflect.DeepEqual(got, want) {
				t.Errorf("%s is read as %s, want %s", tc.json, written(t, &got), written(t, &want))
			}
		})
	}
}

func TestEveryElementOfAListHasItsOwnStrictOneof(t *testing.T) {
	const doc = `{"assets":[{"id":1,"title":{"len":9}},{"id":2,"num":7},{"id":3,"text":"t"},{"id":4},{"id":5,"num":null,"text":"u","title":null}]}`
	want := Request{Assets: []*Asset{
		{Id: 1, Kind: &Asset_Title{Title: &Title{Len: 9}}},
		{Id: 2, Kind: &Asset_Num{Num: 7}},
		{Id: 3, Kind: &Asset_Text{Text: "t"}},
		{Id: 4},
		{Id: 5, Kind: &Asset_Text{Text: "u"}},
	}}

	var got Request
	if err := UnmarshalJson([]byte(doc), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s is read as %s, want %s", doc, written(t, &got), written(t, &want))
	}
}

// Only the oneofs the config names are strict. The markup of a bid is not one of them, so
// it keeps the member given last, as every oneof does without the config.
func TestAOneofTheConfigDoesNotNameKeepsTheLastMember(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		want isBid_Markup
	}{
		{"adm, then native", `{"bid":{"id":"b","adm":"<a/>","native":{"ver":"1"}}}`, &Bid_Native{Native: &Native{Ver: "1"}}},
		{"native, then adm", `{"bid":{"id":"b","native":{"ver":"1"},"adm":"<a/>"}}`, &Bid_Adm{Adm: "<a/>"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got Request
			if err := UnmarshalJson([]byte(tc.json), &got); err != nil {
				t.Fatal(err)
			}
			if want := (Request{Bid: &Bid{Id: "b", Markup: tc.want}}); !reflect.DeepEqual(got, want) {
				t.Errorf("%s is read as %s, want %s", tc.json, written(t, &got), written(t, &want))
			}
		})
	}
}

// The check is on what the oneof holds when a member arrives, so it also covers a
// document read into a value that already has a member.
func TestParsingIntoAValueThatHoldsAMember(t *testing.T) {
	held := func() Request { return Request{Channel: &Request_Site{Site: &Site{Id: "s"}}} }

	for _, tc := range []struct {
		name string
		json string
		want isRequest_Channel
	}{
		{"the same member is replaced", `{"site":{"id":"t"}}`, &Request_Site{Site: &Site{Id: "t"}}},
		{"a null of the same member takes it back", `{"site":null}`, nil},
		{"a null of the other member changes nothing", `{"app":null}`, &Request_Site{Site: &Site{Id: "s"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := held()
			if err := UnmarshalJson([]byte(tc.json), &got); err != nil {
				t.Fatal(err)
			}
			if want := (Request{Channel: tc.want}); !reflect.DeepEqual(got, want) {
				t.Errorf("%s is read as %s, want %s", tc.json, written(t, &got), written(t, &want))
			}
		})
	}

	for _, tc := range []struct {
		name string
		into Request
		want string
	}{
		{"the other member is an error", held(), `both "site" and "app" are given, only one of them is allowed`},
		{"a member the source does not declare is an error", Request{Channel: &foreignChannel{}}, `"app" is given, but the oneof already holds another member`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := UnmarshalJson([]byte(`{"app":{"id":"a"}}`), &tc.into)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("the error is %v, want one that says %q", err, tc.want)
			}
		})
	}
}
