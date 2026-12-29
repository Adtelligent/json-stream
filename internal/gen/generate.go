package gen

import "fmt"

type Options struct {
	IsBoolAsInt      bool
	HasCopyFunctions bool
	Policy           FieldPolicy
	Overlay          map[string][]string
	StrictOneofs     map[string][]string
}

type Output struct {
	Structure []byte
	Unmarshal []byte
	QTPL      []byte
}

func Generate(src []byte, opts Options) (Output, error) {
	f, err := newSrcFile(src, opts)
	if err != nil {
		return Output{}, err
	}

	structure, err := f.structureFile()
	if err != nil {
		return Output{}, fmt.Errorf("structure file: %w", err)
	}

	unmarshal, err := f.unmarshalFile()
	if err != nil {
		return Output{}, fmt.Errorf("unmarshal file: %w", err)
	}

	qtpl, err := f.qtplFile()
	if err != nil {
		return Output{}, fmt.Errorf("qtpl file: %w", err)
	}

	return Output{
		Structure: []byte(structure),
		Unmarshal: []byte(unmarshal),
		QTPL:      []byte(qtpl),
	}, nil
}
