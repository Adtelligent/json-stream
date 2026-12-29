package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"path/filepath"

	"github.com/Adtelligent/json-stream/internal/gen"
	"github.com/Adtelligent/json-stream/internal/source"
)

var (
	boolToInt             = flag.Bool("boolToInt", false, "bool to int generation")
	copyFunctionsFeature  = flag.Bool("copyFunctionsFeature", true, "Add copy function to structures")
	requiredFieldsConfig  = flag.String("requiredFields", "", "path to JSON config with required fields (used during code generation)")
	rawStringFieldsConfig = flag.String("rawStringFields", "", "path to JSON config with raw string fields (no escaping, only quotes)")
	bytesStringFields     = flag.Bool("bytesStringFields", false, "treat all []byte fields as JSON strings in all structs")
	overlayConfig         = flag.String("overlay", "", "path to JSON config with the messages to generate WriteJSONWithOverlay for, each with its repeated fields whose elements are addressed by index")
	bytesStringFieldsConf = flag.String("bytesStringFieldsConfig", "", "path to JSON config with []byte fields treated as JSON strings")
	strictOneofsConfig    = flag.String("strictOneofs", "", "path to JSON config with the oneof fields, by message, that fail to parse when a document gives two of their members; every other oneof keeps the member given last")
)

func main() {
	flag.Parse()
	if flag.NArg() != 2 {
		log.Fatalf("usage: json-stream [flags] <source_path> <destination_path>: want 2 positional arguments after the flags, got %d %q", flag.NArg(), flag.Args())
	}
	sourcePath, dstPath := flag.Arg(0), flag.Arg(1)

	policy, err := readFieldPolicy()
	if err != nil {
		log.Fatal(err)
	}

	overlay, err := readConfig("overlay", *overlayConfig)
	if err != nil {
		log.Fatal(err)
	}

	strictOneofs, err := readConfig("strictOneofs", *strictOneofsConfig)
	if err != nil {
		log.Fatal(err)
	}

	content, name, err := source.Read(sourcePath)
	if err != nil {
		log.Fatalf("failed to read source content: %s", err)
	}

	out, err := gen.Generate(content, gen.Options{
		IsBoolAsInt:      *boolToInt,
		HasCopyFunctions: *copyFunctionsFeature,
		Policy:           policy,
		Overlay:          overlay,
		StrictOneofs:     strictOneofs,
	})
	if err != nil {
		log.Fatalf("failed to generate: %s", err)
	}

	generated := []struct {
		path    string
		content []byte
		isGo    bool
	}{
		{filepath.Join(dstPath, name+".gen.go"), out.Structure, true},
		{filepath.Join(dstPath, "unmarshalling.gen.go"), out.Unmarshal, true},
		{filepath.Join(dstPath, name+".gen.qtpl"), out.QTPL, false},
	}
	for _, file := range generated {
		write := os.WriteFile
		if file.isGo {
			write = writeGoFile
		}
		if err := write(file.path, file.content, 0o644); err != nil {
			log.Fatalf("failed to write %s: %s", file.path, err)
		}
	}
}

// writeGoFile formats the generated source before writing it.
//
// Templates cannot be relied on to produce tidy output, and unformatted generated
// code is more than an aesthetic problem: it shows up as noise in every review, and
// any tooling that patches the output has to match against whatever spacing the
// templates happened to emit. Running the result through go/format also catches a
// template that produces code which does not parse, at generation time rather than
// at build time.
func writeGoFile(path string, content []byte, perm os.FileMode) error {
	formatted, err := format.Source(content)
	if err != nil {
		// Write the unformatted source anyway: the compiler error on the raw file is
		// far easier to act on than a parse error with no file to look at.
		if writeErr := os.WriteFile(path, content, perm); writeErr != nil {
			return fmt.Errorf("generated code does not parse (%w) and writing it failed: %w", err, writeErr)
		}
		return fmt.Errorf("generated code does not parse, wrote it unformatted to %s: %w", path, err)
	}
	return os.WriteFile(path, formatted, perm)
}

func readFieldPolicy() (gen.FieldPolicy, error) {
	settings := gen.FieldSettings{IsAllBytesAsStrings: *bytesStringFields}

	configs := []struct {
		flag string
		path string
		dst  *map[string][]string
	}{
		{"requiredFields", *requiredFieldsConfig, &settings.Required},
		{"rawStringFields", *rawStringFieldsConfig, &settings.RawStrings},
		{"bytesStringFieldsConfig", *bytesStringFieldsConf, &settings.BytesAsStrings},
	}
	for _, config := range configs {
		if config.path == "" {
			continue
		}
		parsed, err := readFieldsConfig(config.path)
		if err != nil {
			return nil, fmt.Errorf("-%s=%s: %w", config.flag, config.path, err)
		}
		*config.dst = parsed
	}

	return gen.NewFieldPolicy(settings), nil
}

func readConfig(flagName, path string) (map[string][]string, error) {
	if path == "" {
		return nil, nil
	}
	config, err := readFieldsConfig(path)
	if err != nil {
		return nil, fmt.Errorf("-%s=%s: %w", flagName, path, err)
	}
	return config, nil
}

func readFieldsConfig(path string) (map[string][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}

	var config map[string][]string
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	return config, nil
}
