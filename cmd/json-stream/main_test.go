package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWriteGoFileFormatsTheSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.gen.go")
	if err := writeGoFile(path, []byte("package x\nvar   a  =   1\n"), 0o644); err != nil {
		t.Fatalf("writeGoFile: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if want := "package x\n\nvar a = 1\n"; string(got) != want {
		t.Errorf("written file is %q; want %q", got, want)
	}
}

func TestWriteGoFileKeepsSourceThatDoesNotParse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.gen.go")
	broken := []byte("package x\nfunc (\n")

	err := writeGoFile(path, broken, 0o644)
	if err == nil || !strings.Contains(err.Error(), "does not parse") {
		t.Fatalf("writeGoFile returned %v; want an error saying the code does not parse", err)
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read %s: %v", path, readErr)
	}
	if string(got) != string(broken) {
		t.Errorf("written file is %q; want the unformatted source %q", got, broken)
	}
}

var cliBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "json-stream-cli")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create a directory for the binary: %v\n", err)
		os.Exit(1)
	}
	cliBinary = filepath.Join(dir, "json-stream")
	if out, err := exec.Command("go", "build", "-o", cliBinary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build json-stream: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const cliSource = "package openrtb\n\n" +
	"type BidRequest struct {\n" +
	"\tId   string   `protobuf:\"bytes,1,opt,name=id,json=id,proto3\" json:\"id,omitempty\"`\n" +
	"\tTags []string `protobuf:\"bytes,2,rep,name=tags,json=tags,proto3\" json:\"tags,omitempty\"`\n" +
	"\tTest bool     `protobuf:\"varint,3,opt,name=test,json=test,proto3\" json:\"test,omitempty\"`\n" +
	"}\n"

var generatedNames = []string{"openrtb.pb.go.gen.go", "openrtb.pb.go.gen.qtpl", "unmarshalling.gen.go"}

func TestCLIRunsTheOpenrtbNewMakefileInvocation(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliSource)
	writeFile(t, filepath.Join(dir, "gen", "required_fields.json"), `{"BidRequest": ["id"]}`)
	writeFile(t, filepath.Join(dir, "gen", "raw_string_fields.json"), `{"BidRequest": ["id"]}`)

	runCLI(t, dir, "-boolToInt", "-copyFunctionsFeature",
		"-requiredFields=gen/required_fields.json", "-rawStringFields=gen/raw_string_fields.json",
		"openrtb.pb.go", "./")

	wantEntries(t, dir, append([]string{"gen", "openrtb.pb.go"}, generatedNames...))
	wantGeneratedFiles(t, dir)
}

func TestCLIRunsTheMakefileForm(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliSource)
	mkdir(t, filepath.Join(dir, "out"))

	runCLI(t, dir, "-copyFunctionsFeature", "--", filepath.Join(dir, "openrtb.pb.go"), "out/")

	wantEntries(t, dir, []string{"openrtb.pb.go", "out"})
	wantEntries(t, filepath.Join(dir, "out"), generatedNames)
	wantGeneratedFiles(t, filepath.Join(dir, "out"))
}

func TestCLIWritesIntoADestinationWithoutTrailingSlash(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliSource)
	mkdir(t, filepath.Join(dir, "out"))

	runCLI(t, dir, "openrtb.pb.go", "out")

	wantEntries(t, dir, []string{"openrtb.pb.go", "out"})
	wantEntries(t, filepath.Join(dir, "out"), generatedNames)
	wantGeneratedFiles(t, filepath.Join(dir, "out"))
}

func TestCLIRerunIntoTheSourceDirectoryRepeatsTheFirstRun(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "openrtb")
	writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliSource)
	names := []string{"openrtb.gen.go", "openrtb.gen.qtpl", "unmarshalling.gen.go"}

	runCLI(t, parent, "-copyFunctionsFeature", "--", "openrtb", "openrtb")
	firstRun := readFiles(t, dir, names)
	runCLI(t, parent, "-copyFunctionsFeature", "--", "openrtb", "openrtb")

	for i, content := range readFiles(t, dir, names) {
		if content != firstRun[i] {
			t.Errorf("rerun changed %s\nfirst run:\n%s\nrerun:\n%s", names[i], firstRun[i], content)
		}
	}
}

const cliOneofSource = "package openrtb\n\n" +
	"type BidRequest struct {\n" +
	"\tId                       string                                `protobuf:\"bytes,1,opt,name=id\" json:\"id,omitempty\"`\n" +
	"\tDistributionchannelOneof isBidRequest_DistributionchannelOneof `protobuf_oneof:\"distributionchannel_oneof\"`\n" +
	"}\n\n" +
	"type isBidRequest_DistributionchannelOneof interface {\n\tisBidRequest_DistributionchannelOneof()\n}\n\n" +
	"type BidRequest_Site_ struct {\n" +
	"\tSite *BidRequest_Site `protobuf:\"bytes,3,opt,name=site,oneof\" json:\"site,omitempty\"`\n" +
	"}\n\n" +
	"type BidRequest_App_ struct {\n" +
	"\tApp *BidRequest_App `protobuf:\"bytes,4,opt,name=app,oneof\" json:\"app,omitempty\"`\n" +
	"}\n\n" +
	"func (*BidRequest_Site_) isBidRequest_DistributionchannelOneof() {}\n" +
	"func (*BidRequest_App_) isBidRequest_DistributionchannelOneof()  {}\n\n" +
	"type BidRequest_Site struct {\n\tId string `protobuf:\"bytes,1,opt,name=id\" json:\"id,omitempty\"`\n}\n\n" +
	"type BidRequest_App struct {\n\tId string `protobuf:\"bytes,1,opt,name=id\" json:\"id,omitempty\"`\n}\n"

func TestCLIMakesTheOneofsOfTheStrictOneofsConfigStrict(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliOneofSource)
	writeFile(t, filepath.Join(dir, "gen", "strict_oneofs.json"), `{"BidRequest": ["DistributionchannelOneof"]}`)

	runCLI(t, dir, "-copyFunctionsFeature", "openrtb.pb.go", "./")
	lenient := readFiles(t, dir, []string{"unmarshalling.gen.go"})[0]
	runCLI(t, dir, "-copyFunctionsFeature", "-strictOneofs=gen/strict_oneofs.json", "openrtb.pb.go", "./")
	strict := readFiles(t, dir, []string{"unmarshalling.gen.go"})[0]

	const want = `both \"site\" and \"app\" are given, only one of them is allowed`
	if strings.Contains(lenient, want) {
		t.Errorf("without the flag the parser rejects a second member:\n%s", lenient)
	}
	if !strings.Contains(strict, want) {
		t.Errorf("with the flag the parser does not reject a second member; want it to contain %q\n%s", want, strict)
	}
}

func TestCLIRejectsAStrictOneofsConfigItCannotUse(t *testing.T) {
	cases := []struct {
		name   string
		config string
		want   string
	}{
		{"a field that is not a oneof", `{"BidRequest": ["Id"]}`, "strict oneofs config names BidRequest.Id, which is not a oneof"},
		{"not the config format", `["BidRequest"]`, "-strictOneofs=gen/strict_oneofs.json: failed to parse config"},
		{"no file", "", "-strictOneofs=gen/strict_oneofs.json: failed to read config"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliOneofSource)
			if c.config != "" {
				writeFile(t, filepath.Join(dir, "gen", "strict_oneofs.json"), c.config)
			}

			out := runFailingCLI(t, dir, "-strictOneofs=gen/strict_oneofs.json", "openrtb.pb.go", "./")

			if !strings.Contains(out, c.want) {
				t.Errorf("output does not say %q:\n%s", c.want, out)
			}
			for _, name := range generatedNames {
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					t.Errorf("%s is written although the config is rejected", name)
				}
			}
		})
	}
}

func TestCLIRejectsAnythingButTwoPositionalArguments(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"none", nil, "got 0"},
		{"only the source", []string{"openrtb.pb.go"}, "got 1"},
		{"a flag and only the source", []string{"-boolToInt", "openrtb.pb.go"}, "got 1"},
		{"three", []string{"openrtb.pb.go", "./", "extra"}, "got 3"},
		{"a flag after the positional arguments", []string{"openrtb.pb.go", "./", "-boolToInt"}, "got 3"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "openrtb.pb.go"), cliSource)

			out := runFailingCLI(t, dir, c.args...)

			for _, want := range []string{"usage: json-stream [flags] <source_path> <destination_path>", c.want} {
				if !strings.Contains(out, want) {
					t.Errorf("output does not say %q:\n%s", want, out)
				}
			}
			wantEntries(t, dir, []string{"openrtb.pb.go"})
		})
	}
}

func runCLI(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(cliBinary, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("json-stream %q: %v\n%s", args, err, out)
	}
}

func runFailingCLI(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(cliBinary, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("json-stream %q succeeded, want an error\n%s", args, out)
	}
	return string(out)
}

func wantEntries(t *testing.T, dir string, want []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s holds %q, want %q", dir, got, want)
	}
}

func wantGeneratedFiles(t *testing.T, dir string) {
	t.Helper()
	for _, name := range generatedNames {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("generated file: %v", err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("%s is empty", path)
		}
		if perm := info.Mode().Perm(); perm&^0o644 != 0 || perm&0o600 != 0o600 {
			t.Errorf("%s has mode %v, want -rw-r--r-- (0644 under the umask)", path, perm)
		}
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func readFiles(t *testing.T, dir string, names []string) []string {
	t.Helper()
	contents := make([]string, 0, len(names))
	for _, name := range names {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read generated file: %v", err)
		}
		contents = append(contents, string(content))
	}
	return contents
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
