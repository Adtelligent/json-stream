package gen

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	qtc "github.com/valyala/quicktemplate/parser"
)

const (
	e2eFixtureFile   = "fixture.go"
	e2eStructureFile = "structure.gen.go"
	e2eUnmarshalFile = "unmarshalling.gen.go"
	e2eQTPLFile      = "marshalling.gen.qtpl"
	e2eTestsDir      = "testdata/e2e"
)

type e2eCase struct {
	name    string
	fixture string
	out     Output
}

func writeE2EModule(dir string, cases []e2eCase) error {
	goMod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		return err
	}
	module, rest, found := strings.Cut(string(goMod), "\n")
	if !found || !strings.HasPrefix(module, "module ") {
		return fmt.Errorf("go.mod does not start with a module directive: %q", module)
	}
	goSum, err := os.ReadFile(filepath.Join("..", "..", "go.sum"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module e2e\n"+rest), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), goSum, 0o644); err != nil {
		return err
	}

	errs := make([]error, 0, len(cases))
	caseDirs := make(map[string]string, len(cases))
	for _, c := range cases {
		caseDir := strings.ReplaceAll(c.name, " ", "_")
		if other, ok := caseDirs[caseDir]; ok {
			return fmt.Errorf("cases %q and %q share the directory %s", other, c.name, caseDir)
		}
		caseDirs[caseDir] = c.name
		if err := writeE2ECase(filepath.Join(dir, caseDir), c); err != nil {
			errs = append(errs, fmt.Errorf("case %s: %w", c.name, err))
		}
	}
	return errors.Join(errs...)
}

func writeE2ECase(dir string, c e2eCase) error {
	src, err := os.ReadFile(filepath.Join("testdata", c.fixture))
	if err != nil {
		return err
	}
	file, err := parser.ParseFile(token.NewFileSet(), c.fixture, src, parser.PackageClauseOnly)
	if err != nil {
		return err
	}
	compiled, err := compileQTPL(c.out.QTPL, file.Name.Name)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Join(filepath.Base(dir), e2eQTPLFile), err)
	}

	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name    string
		content []byte
	}{
		{e2eFixtureFile, src},
		{e2eStructureFile, c.out.Structure},
		{e2eUnmarshalFile, c.out.Unmarshal},
		{e2eQTPLFile, c.out.QTPL},
		{e2eQTPLFile + ".go", compiled},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.content, 0o644); err != nil {
			return err
		}
	}

	tests, err := filepath.Glob(filepath.Join(e2eTestsDir, filepath.Base(dir), "*_test.go"))
	if err != nil {
		return err
	}
	for _, test := range tests {
		content, err := os.ReadFile(test)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(test)), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func compileQTPL(qtpl []byte, pkg string) ([]byte, error) {
	var compiled bytes.Buffer
	if err := qtc.Parse(&compiled, bytes.NewReader(qtpl), e2eQTPLFile, pkg); err != nil {
		return nil, fmt.Errorf("qtc: %w", err)
	}
	formatted, err := format.Source(compiled.Bytes())
	if err != nil {
		return nil, fmt.Errorf("qtc output does not parse: %w", err)
	}
	return formatted, nil
}

func goInModule(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "GOTOOLCHAIN=local")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("go %s in the generated module: %w\n%s", strings.Join(args, " "), err, out)
	}
	return out, nil
}

func TestGeneratedCodeCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the generated code with the go command")
	}
	cases := make([]e2eCase, 0, len(goldenCases)+len(preambleCases)+len(bytesStringShapes))
	for _, c := range goldenCases {
		fixture := c.fixture
		if fixture == "" {
			fixture = goldenFixture
		}
		cases = append(cases, generateE2ECase(t, c.name, fixture, c.options(t)))
	}
	for _, c := range preambleCases {
		cases = append(cases, generateE2ECase(t, c.name, c.fixture, c.opts))
	}
	for _, s := range bytesStringShapes {
		cases = append(cases, generateE2ECase(t, s.name, s.fixture, s.options()))
	}

	dir := t.TempDir()
	if err := writeE2EModule(dir, cases); err != nil {
		t.Fatal(err)
	}
	if _, err := goInModule(dir, "vet", "./..."); err != nil {
		t.Fatal(err)
	}
	out, err := goInModule(dir, "test", "./...")
	if err != nil {
		t.Fatal(err)
	}

	testDirs, err := os.ReadDir(e2eTestsDir)
	if err != nil {
		t.Fatal(err)
	}
	var idle []string
	for _, testDir := range testDirs {
		if !bytes.Contains(out, []byte("ok  \te2e/"+testDir.Name()+"\t")) {
			idle = append(idle, testDir.Name())
		}
	}
	if len(idle) > 0 {
		t.Errorf("the tests in %s/%v did not run: no case has that name, or they were not copied\n%s", e2eTestsDir, idle, out)
	}
}

func generateE2ECase(t *testing.T, name, fixture string, opts Options) e2eCase {
	t.Helper()
	out, err := Generate(loadFixture(t, fixture), opts)
	if err != nil {
		t.Fatalf("case %s: Generate: %v", name, err)
	}
	return e2eCase{name: name, fixture: fixture, out: out}
}

func TestE2EHarnessNamesTheCaseAndFileOfBrokenOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the generated code with the go command")
	}
	good, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	cases := []struct {
		name      string
		breakCase func(out Output) Output
		wantFile  string
		wantError string
	}{
		{
			name: "unused_import_in_structure",
			breakCase: func(out Output) Output {
				out.Structure = []byte(strings.Replace(string(out.Structure), "import (", "import (\n\t\"os\"", 1))
				return out
			},
			wantFile:  e2eStructureFile,
			wantError: `"os" imported and not used`,
		},
		{
			name: "unused_import_in_qtpl",
			breakCase: func(out Output) Output {
				out.QTPL = []byte(strings.Replace(string(out.QTPL), "{% import (", "{% import (\n\"os\"", 1))
				return out
			},
			wantFile:  e2eQTPLFile,
			wantError: `"os" imported and not used`,
		},
		{
			name: "qtpl_calls_a_type",
			breakCase: func(out Output) Output {
				out.QTPL = []byte(string(out.QTPL) + "{% func brokenJSON(d []int) %}{%= []int(d) %}{% endfunc %}\n")
				return out
			},
			wantFile:  e2eQTPLFile,
			wantError: "unexpected function name",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			err := writeE2EModule(dir, []e2eCase{{name: c.name, fixture: goldenFixture, out: c.breakCase(good)}})
			if err == nil {
				_, err = goInModule(dir, "vet", "./...")
			}
			if err == nil {
				t.Fatal("the harness accepts broken output")
			}
			for _, want := range []string{c.name + "/" + c.wantFile, c.wantError} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the harness error does not mention %q:\n%v", want, err)
				}
			}
		})
	}
}
