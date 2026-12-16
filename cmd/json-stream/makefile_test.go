package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestMakefileRunsThePackageNotAFileList(t *testing.T) {
	src, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}

	for _, problem := range makefileGoRunProblems(src) {
		t.Error(problem)
	}
}

const shellPunctuation = ");'\"`"

type makefileLine struct {
	number int
	text   string
}

func makefileGoRunProblems(src []byte) []string {
	var problems []string
	target := ""
	invocations := 0
	for _, line := range makefileLines(src) {
		if name, ok := makefileTarget(line.text); ok {
			target = name
		}
		if strings.HasPrefix(strings.TrimSpace(line.text), "#") {
			continue
		}
		for _, arg := range goRunTargets(line.text) {
			invocations++
			if !strings.HasSuffix(arg, ".go") {
				continue
			}
			scope := "the makefile"
			if target != "" {
				scope = "target " + target
			}
			problems = append(problems, fmt.Sprintf(
				"Makefile:%d: %s runs %s instead of the whole package; a second non-test file in package main breaks it",
				line.number, scope, arg))
		}
	}

	if invocations == 0 {
		problems = append(problems, "Makefile invokes go run nowhere; the check would pass vacuously")
	}
	return problems
}

func makefileLines(src []byte) []makefileLine {
	split := strings.Split(string(src), "\n")
	lines := make([]makefileLine, 0, len(split))
	for i, text := range split {
		if last := len(lines) - 1; last >= 0 && strings.HasSuffix(lines[last].text, `\`) {
			lines[last].text = strings.TrimSuffix(lines[last].text, `\`) + " " + strings.TrimSpace(text)
			continue
		}
		lines = append(lines, makefileLine{number: i + 1, text: text})
	}
	return lines
}

func makefileTarget(line string) (string, bool) {
	if strings.HasPrefix(line, "\t") || strings.HasPrefix(strings.TrimSpace(line), "#") {
		return "", false
	}
	name, rest, ok := strings.Cut(line, ":")
	if !ok || strings.HasPrefix(rest, "=") {
		return "", false
	}
	name = strings.TrimSpace(name)
	return name, name != ""
}

func goRunTargets(line string) []string {
	var targets []string
	fields := strings.Fields(line)
	for i := 0; i+1 < len(fields); i++ {
		if !isGoTool(fields[i]) || fields[i+1] != "run" {
			continue
		}
		if arg, ok := firstNonFlag(fields[i+2:]); ok {
			targets = append(targets, arg)
		}
	}
	return targets
}

func isGoTool(field string) bool {
	tool := strings.TrimLeft(field, "@-+")
	return tool == "go" || strings.HasSuffix(tool, "/go")
}

func firstNonFlag(args []string) (string, bool) {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return strings.TrimRight(arg, shellPunctuation), true
	}
	return "", false
}

func TestMakefileGoRunCheckNamesTheOffendingRecipe(t *testing.T) {
	const fileList = "runs main.go instead of the whole package; a second non-test file in package main breaks it"

	cases := []struct {
		name     string
		makefile string
		want     []string
	}{
		{
			name:     "file list is reported with its line and target",
			makefile: "run: clear\n\tgo run main.go -- $(SRC) $(DST)\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "package form is accepted",
			makefile: "run: clear\n\tgo run . -- $(SRC) $(DST)\n",
		},
		{
			name:     "package path is accepted",
			makefile: "run:\n\tgo run ./cmd/generate -- $(SRC)\n",
		},
		{
			name:     "tool flags do not hide the file list",
			makefile: "run:\n\tgo run -ldflags=-s main.go -- $(SRC)\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "a silenced recipe does not hide the file list",
			makefile: "run:\n\t@go run main.go -- $(SRC)\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "a continued line does not hide the file list",
			makefile: "run:\n\tgo run \\\n\t\tmain.go -- $(SRC)\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "the go tool taken by path is recognized",
			makefile: "run:\n\t$(GOROOT)/bin/go run main.go\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "a recipe on the target line is a recipe",
			makefile: "run: clear; go run main.go\n",
			want:     []string{"Makefile:1: target run " + fileList},
		},
		{
			name:     "a shell call outside any target is scanned and not scoped to an assignment",
			makefile: "SRC := /tmp/input.go\nVERSION = $(shell go run main.go)\nrun:\n\tgo run .\n",
			want:     []string{"Makefile:2: the makefile " + fileList},
		},
		{
			name:     "every invocation in the line is checked",
			makefile: "run:\n\tgo run . -- a && go run main.go -- b\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "the first file of a list is enough to report it",
			makefile: "run:\n\tgo run main.go other.go -- $(SRC)\n",
			want:     []string{"Makefile:2: target run " + fileList},
		},
		{
			name:     "program arguments are not the tool's",
			makefile: "run:\n\tgo run . input.go out/\n",
		},
		{
			name:     "make recursion is not a go run",
			makefile: "all:\n\t$(MAKE) run\nrun:\n\tgo run . -- $(SRC)\n",
		},
		{
			name:     "commented recipe is not a recipe",
			makefile: "run:\n\t# go run main.go\n\tgo run . -- $(SRC)\n",
		},
		{
			name:     "a makefile without go run fails instead of passing vacuously",
			makefile: "clear:\n\trm -f $(DST)*.gen.go\n",
			want:     []string{"Makefile invokes go run nowhere; the check would pass vacuously"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := makefileGoRunProblems([]byte(c.makefile))
			if !slices.Equal(got, c.want) {
				t.Errorf("problems = %q, want %q", got, c.want)
			}
		})
	}
}
