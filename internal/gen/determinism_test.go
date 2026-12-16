package gen

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

const generationRuns = 5

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestGenerationIsByteIdenticalAcrossRuns(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			src := c.source(t)
			opts := c.options(t)

			first, err := Generate(src, opts)
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}

			for run := 2; run <= generationRuns; run++ {
				got, err := Generate(src, opts)
				if err != nil {
					t.Fatalf("run %d: Generate: %v", run, err)
				}
				assertSame(t, run, "structure", first.Structure, got.Structure)
				assertSame(t, run, "unmarshal", first.Unmarshal, got.Unmarshal)
				assertSame(t, run, "qtpl", first.QTPL, got.QTPL)
			}
		})
	}
}

func assertSame(t *testing.T, run int, file string, want, got []byte) {
	t.Helper()
	if string(want) == string(got) {
		return
	}
	t.Errorf("run %d: %s file differs from run 1\n%s", run, file, firstDiff(string(want), string(got)))
}

func firstDiff(want, got string) string {
	limit := min(len(want), len(got))
	i := 0
	for i < limit && want[i] == got[i] {
		i++
	}
	line := 1 + strings.Count(want[:i], "\n")
	return fmt.Sprintf("first difference at line %d\nwant: %s\ngot:  %s", line, excerpt(want, i), excerpt(got, i))
}

func excerpt(s string, at int) string {
	const window = 80
	return s[at:min(at+window, len(s))]
}
