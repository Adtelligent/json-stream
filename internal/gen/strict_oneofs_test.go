package gen

import (
	"strings"
	"testing"
)

const strictOneofsFixture = "strict_oneofs.src.go"

func TestStrictOneofsConfigErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config map[string][]string
		want   string
	}{
		{"unknown message", map[string][]string{"Nope": {"Channel"}}, "strict oneofs config names Nope, which is not a message of the source"},
		{"oneof wrapper", map[string][]string{"Request_Site": {"Site"}}, "strict oneofs config names Request_Site, which is not a message of the source"},
		{"unknown field", map[string][]string{"Request": {"Nope"}}, "strict oneofs config names Request.Nope, which is not a field of the message"},
		{"a member of the oneof", map[string][]string{"Request": {"Site"}}, "strict oneofs config names Request.Site, which is not a field of the message"},
		{"not a oneof", map[string][]string{"Request": {"Bid"}}, "strict oneofs config names Request.Bid, which is not a oneof"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Generate(loadFixture(t, strictOneofsFixture), Options{StrictOneofs: tc.config})
			if err == nil || err.Error() != tc.want {
				t.Errorf("Generate error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestStrictOneofsChangeOnlyTheDecodersOfTheOneofsNamed(t *testing.T) {
	src := loadFixture(t, strictOneofsFixture)
	plain, err := Generate(src, Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatal(err)
	}
	strict, err := Generate(src, Options{HasCopyFunctions: true, StrictOneofs: map[string][]string{"Request": {"Channel"}}})
	if err != nil {
		t.Fatal(err)
	}

	if string(strict.Structure) != string(plain.Structure) {
		t.Errorf("the structure file changes:\n%s", firstDiff(string(plain.Structure), string(strict.Structure)))
	}
	if string(strict.QTPL) != string(plain.QTPL) {
		t.Errorf("the qtpl file changes:\n%s", firstDiff(string(plain.QTPL), string(strict.QTPL)))
	}

	lenient := string(strict.Unmarshal)
	for wrapper, message := range map[string]string{
		"Request_Site": `both \"app\" and \"site\" are given, only one of them is allowed`,
		"Request_App":  `both \"site\" and \"app\" are given, only one of them is allowed`,
	} {
		decoder := decodeMethod(t, strict.Unmarshal, wrapper)
		assertContains(t, decoder, message, "error for a second member in the decoder of "+wrapper)
		lenient = strings.Replace(lenient, decoder, decodeMethod(t, plain.Unmarshal, wrapper), 1)
	}
	if lenient != string(plain.Unmarshal) {
		t.Errorf("the unmarshal file changes outside the decoders of Request.Channel:\n%s", firstDiff(string(plain.Unmarshal), lenient))
	}
	assertNotContains(t, string(plain.Unmarshal), "are given", "no oneof is strict without the config")
}

func decodeMethod(t *testing.T, unmarshal []byte, wrapper string) string {
	t.Helper()
	_, rest, found := strings.Cut(string(unmarshal), "func (d "+variantDecoderName(oneofVariant{wrapper: wrapper})+") Decode(")
	if !found {
		t.Fatalf("the unmarshal file has no decoder for %s", wrapper)
	}
	body, _, found := strings.Cut(rest, "\n}\n")
	if !found {
		t.Fatalf("the decoder for %s does not end", wrapper)
	}
	return body
}
