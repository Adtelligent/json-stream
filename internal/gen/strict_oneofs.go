package gen

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// strictOneofs returns the interface types of the oneofs Options.StrictOneofs names.
func strictOneofs(reg *registry, config map[string][]string) (map[string]struct{}, error) {
	strict := make(map[string]struct{}, len(config))
	for _, message := range slices.Sorted(maps.Keys(config)) {
		si := reg.structByName(message)
		if si == nil || reg.isVariant(message) {
			return nil, fmt.Errorf("strict oneofs config names %s, which is not a message of the source", message)
		}
		for _, name := range config[message] {
			i := slices.IndexFunc(si.fields, func(fi fieldInfo) bool { return fi.name == name })
			if i < 0 {
				return nil, fmt.Errorf("strict oneofs config names %s.%s, which is not a field of the message", message, name)
			}
			if si.fields[i].shape.kind != shapeOneof {
				return nil, fmt.Errorf("strict oneofs config names %s.%s, which is not a oneof", message, name)
			}
			strict[si.fields[i].shape.typeName] = struct{}{}
		}
	}
	return strict, nil
}

// strictCheck is what the decoder of a member of a strict oneof does before it reads the
// value: it refuses the member when the oneof holds another one, and names both the way
// the document does.
func strictCheck(oneof oneofInfo, member oneofVariant) string {
	var others strings.Builder
	for _, other := range oneof.variantsInOrder() {
		if other.wrapper == member.wrapper || !other.hasValue || other.jsonName == "" {
			continue
		}
		message := fmt.Sprintf("both %q and %q are given, only one of them is allowed", other.jsonName, member.jsonName)
		others.WriteString(strings.NewReplacer("{impl}", other.wrapper, "{message}", strconv.Quote(message)).Replace(strictOtherMemberTemplate))
	}
	message := fmt.Sprintf("%q is given, but the oneof already holds another member", member.jsonName)
	return strings.NewReplacer("{impl}", member.wrapper, "{otherMembers}", others.String(), "{message}", strconv.Quote(message)).Replace(strictCheckTemplate)
}

var strictCheckTemplate = `	switch (*oneof).(type) {
	case nil, *{impl}:
{otherMembers}	default:
		iter.ReportError("oneof", {message})
		return
	}
`

var strictOtherMemberTemplate = `	case *{impl}:
		iter.ReportError("oneof", {message})
		return
`
