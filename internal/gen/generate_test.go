package gen

import (
	"path/filepath"
	"testing"
)

var isolationOrder = []string{
	"default",
	"copy_functions_off",
	"bool_to_int",
	"bytes_string_all",
	"required_fields",
	"default",
}

func TestGenerateHonoursOptionsInOneProcess(t *testing.T) {
	if *updateGolden {
		t.Skip("goldens are being rewritten in this run; comparing against them proves nothing until they settle")
	}

	for _, name := range isolationOrder {
		c := goldenCaseByName(t, name)
		got, err := Generate(c.source(t), c.options(t))
		if err != nil {
			t.Fatalf("Generate for case %s: %v", name, err)
		}
		assertMatchesGolden(t, name, got)
	}
}

func assertMatchesGolden(t *testing.T, caseName string, got Output) {
	t.Helper()
	for _, file := range goldenFiles(got) {
		path := filepath.Join(goldenDir, caseName, file.name)
		want := readGoldenFile(t, path)
		if want == string(file.content) {
			continue
		}
		t.Errorf("case %s: %s differs from golden\n%s", caseName, file.name, firstDiff(want, string(file.content)))
	}
}
