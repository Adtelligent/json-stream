package gen

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	goldenFixture   = "fixture.src.go"
	orderFixture    = "order.src.go"
	goldenDir       = "testdata/golden"
	structureGolden = "structure.gen.go.golden"
	unmarshalGolden = "unmarshalling.gen.go.golden"
	qtplGolden      = "marshalling.gen.qtpl.golden"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files in testdata instead of comparing against them")

type goldenCase struct {
	name                string
	fixture             string
	isBoolAsInt         bool
	hasCopyFunctions    bool
	isAllBytesAsStrings bool
	required            string
	rawStrings          string
	bytesStrings        string
	overlay             string
	strictOneofs        string
}

var goldenCases = []goldenCase{
	{name: "default", hasCopyFunctions: true},
	{name: "copy_functions_off"},
	{name: "bool_to_int", hasCopyFunctions: true, isBoolAsInt: true},
	{name: "required_fields", hasCopyFunctions: true, required: "testdata/required_fields.json"},
	{name: "raw_string_fields", hasCopyFunctions: true, rawStrings: "testdata/raw_string_fields.json"},
	{name: "bytes_string_all", hasCopyFunctions: true, isAllBytesAsStrings: true},
	{name: "bytes_string_selective", hasCopyFunctions: true, bytesStrings: "testdata/bytes_string_fields.json"},
	{name: "bytes_string_all_and_selective", hasCopyFunctions: true, isAllBytesAsStrings: true, bytesStrings: "testdata/bytes_string_fields.json"},
	{name: "order_bool_to_int", fixture: orderFixture, hasCopyFunctions: true, isBoolAsInt: true},
	{name: "overlay", hasCopyFunctions: true, required: "testdata/required_fields.json", overlay: "testdata/overlay.json"},
	{name: "overlay_required_list", hasCopyFunctions: true, required: "testdata/overlay_required_fields.json", overlay: "testdata/overlay.json"},
	{name: "overlay_collections", fixture: "collections.src.go", hasCopyFunctions: true, overlay: "testdata/overlay_collections.json"},
	{name: "overlay_oneof_variants", fixture: "oneof_variants.src.go", hasCopyFunctions: true, overlay: "testdata/overlay_collections.json"},
	{name: "strict_oneofs", fixture: strictOneofsFixture, hasCopyFunctions: true, strictOneofs: "testdata/strict_oneofs.json"},
}

func (c goldenCase) source(t *testing.T) []byte {
	t.Helper()
	if c.fixture == "" {
		return loadFixture(t, goldenFixture)
	}
	return loadFixture(t, c.fixture)
}

func (c goldenCase) options(t *testing.T) Options {
	t.Helper()

	settings := FieldSettings{IsAllBytesAsStrings: c.isAllBytesAsStrings}
	configs := []struct {
		path string
		dst  *map[string][]string
	}{
		{c.required, &settings.Required},
		{c.rawStrings, &settings.RawStrings},
		{c.bytesStrings, &settings.BytesAsStrings},
	}
	for _, config := range configs {
		if config.path == "" {
			continue
		}
		*config.dst = readFieldsConfig(t, config.path)
	}

	var overlay map[string][]string
	if c.overlay != "" {
		overlay = readFieldsConfig(t, c.overlay)
	}
	var strictOneofs map[string][]string
	if c.strictOneofs != "" {
		strictOneofs = readFieldsConfig(t, c.strictOneofs)
	}

	return Options{
		Overlay:          overlay,
		StrictOneofs:     strictOneofs,
		IsBoolAsInt:      c.isBoolAsInt,
		HasCopyFunctions: c.hasCopyFunctions,
		Policy:           NewFieldPolicy(settings),
	}
}

func readFieldsConfig(t *testing.T, path string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config %s: %v", path, err)
	}
	var config map[string][]string
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatalf("parse config %s: %v", path, err)
	}
	return config
}

func goldenCaseByName(t *testing.T, name string) goldenCase {
	t.Helper()
	for _, c := range goldenCases {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no golden case named %s", name)
	return goldenCase{}
}

func TestGoldenBaseline(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Generate(c.source(t), c.options(t))
			if err != nil {
				t.Fatalf("case %s: Generate: %v", c.name, err)
			}

			for _, file := range goldenFiles(got) {
				path := filepath.Join(goldenDir, c.name, file.name)
				if *updateGolden {
					writeGoldenFile(t, path, file.content)
					continue
				}
				want := readGoldenFile(t, path)
				if want == string(file.content) {
					continue
				}
				t.Errorf("case %s: %s differs from golden\n%s\nrun `go test ./internal/gen -update` to accept the new output",
					c.name, file.name, firstDiff(want, string(file.content)))
			}
		})
	}
}

type goldenFile struct {
	name    string
	content []byte
}

func goldenFiles(out Output) []goldenFile {
	return []goldenFile{
		{structureGolden, out.Structure},
		{unmarshalGolden, out.Unmarshal},
		{qtplGolden, out.QTPL},
	}
}

func readGoldenFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v\nrun `go test ./internal/gen -update` to create it", path, err)
	}
	return string(b)
}

func writeGoldenFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create golden dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write golden %s: %v", path, err)
	}
}

func TestGoldenCorpusMatchesTheCases(t *testing.T) {
	problems, err := goldenCorpusProblems(goldenDir, goldenCaseNames())
	if err != nil {
		t.Fatalf("%v", err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

func goldenCaseNames() []string {
	names := make([]string, 0, len(goldenCases))
	for _, c := range goldenCases {
		names = append(names, c.name)
	}
	return names
}

func goldenCorpusProblems(root string, caseNames []string) ([]string, error) {
	cases := make(map[string]struct{}, len(caseNames))
	for _, name := range caseNames {
		cases[name] = struct{}{}
	}
	files := map[string]struct{}{structureGolden: {}, unmarshalGolden: {}, qtplGolden: {}}

	dirs, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", root, err)
	}

	var problems []string
	found := make(map[string]struct{}, len(caseNames))
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		if _, ok := cases[dir.Name()]; !ok {
			problems = append(problems, fmt.Sprintf("%s: no golden case is named %s; delete the directory or add the case back", root, dir.Name()))
			continue
		}
		found[dir.Name()] = struct{}{}
		entries, err := os.ReadDir(filepath.Join(root, dir.Name()))
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", filepath.Join(root, dir.Name()), err)
		}
		for _, entry := range entries {
			if _, ok := files[entry.Name()]; !ok {
				problems = append(problems, fmt.Sprintf("%s/%s: %s is not one of the three generated files; delete it", root, dir.Name(), entry.Name()))
			}
		}
	}

	for _, name := range caseNames {
		if _, ok := found[name]; !ok {
			problems = append(problems, fmt.Sprintf("%s: case %s has no golden directory; run `go test ./internal/gen -update` to create it", root, name))
		}
	}
	return problems, nil
}

func writeGoldenCorpus(t *testing.T, caseNames []string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range caseNames {
		for _, file := range []string{structureGolden, unmarshalGolden, qtplGolden} {
			writeGoldenFile(t, filepath.Join(root, name, file), nil)
		}
	}
	return root
}

func TestGoldenCorpusIgnoresEntriesThatAreNotCaseDirectories(t *testing.T) {
	names := goldenCaseNames()
	root := writeGoldenCorpus(t, names)
	writeGoldenFile(t, filepath.Join(root, ".DS_Store"), nil)

	problems, err := goldenCorpusProblems(root, names)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if len(problems) != 0 {
		t.Errorf("a file next to the case directories is reported as desync:\n%s", strings.Join(problems, "\n"))
	}
}

func TestGoldenCorpusReportsRealDesync(t *testing.T) {
	names := goldenCaseNames()

	t.Run("directory of no case", func(t *testing.T) {
		root := writeGoldenCorpus(t, names)
		writeGoldenFile(t, filepath.Join(root, "renamed_case", structureGolden), nil)
		requireProblemAbout(t, root, names, "renamed_case")
	})

	t.Run("file of no golden", func(t *testing.T) {
		root := writeGoldenCorpus(t, names)
		writeGoldenFile(t, filepath.Join(root, names[0], "renamed.gen.go.golden"), nil)
		requireProblemAbout(t, root, names, "renamed.gen.go.golden")
	})

	t.Run("case of no directory", func(t *testing.T) {
		root := writeGoldenCorpus(t, names[1:])
		requireProblemAbout(t, root, names, names[0])
	})
}

func requireProblemAbout(t *testing.T, root string, caseNames []string, want string) {
	t.Helper()
	problems, err := goldenCorpusProblems(root, caseNames)
	if err != nil {
		t.Fatalf("%v", err)
	}
	for _, problem := range problems {
		if strings.Contains(problem, want) {
			return
		}
	}
	t.Errorf("no problem mentions %s; got:\n%s", want, strings.Join(problems, "\n"))
}
