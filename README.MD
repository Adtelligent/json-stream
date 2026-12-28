# json-stream

A code generator that turns protobuf-generated Go structs into JSON marshalling,
unmarshalling and copying code with no reflection on the request path.

## What it is

`json-stream` is a **command-line tool**, not a library you call at run time. You
point it at a `.pb.go` file and it writes out Go source specialised to those exact
structs. Your service then imports the generated code; `json-stream` itself is not a
dependency of your binary.

## Why it exists

A service that receives a large JSON message, changes part of it and sends it on
spends a surprising share of its CPU inside `encoding/json`. Reflection-based codecs
walk the type graph on every single message, and for a schema the size of OpenRTB —
hundreds of fields, deeply nested — that walk dominates. Generated code does the walk
once, at build time.

Two OpenRTB-specific shapes push this past "an optimisation" into "necessary":

- **Booleans arrive as `0` and `1`.** `encoding/json` rejects
  `{"secure":1}` for a `bool` field outright.
- **`oneof` becomes a Go interface field.** `site` and `app` are members of one
  oneof, and the standard library cannot map a JSON key onto an interface field at
  all — it silently leaves it nil.

So the generated decoder is not a faster path to the same result; it is the only path
that produces the right result.

Beyond serialisation, the generator emits a **copy with hooks**: a copy that consults
a caller-supplied `FieldRedefiner` for every field, which can replace it, drop it, or
leave it alone. That is what lets a service apply per-partner rewrite rules to a bid
request without hand-writing a visitor for several hundred fields.

## What it generates

From `model.pb.go` it writes three files:

| File | Contents |
|---|---|
| `model.pb.go.gen.go` | Copy, filter and field-addressing code; the field type map; `OneofVariants` |
| `unmarshalling.gen.go` | A jsoniter extension that decodes oneofs and numeric booleans |
| `model.pb.go.gen.qtpl` | A quicktemplate template for marshalling, which `qtc` compiles to `.gen.qtpl.go` |

Output is **deterministic and gofmt-formatted**: the same input always produces the
same bytes, so regenerating shows only real changes in the diff.

### Generated API

For every message:

```go
// Serialisation. MarshalJSON implements encoding/json.Marshaler, so json.Marshal and
// anything embedding the message call it; it emits every field and cannot take a
// mask. The other two take one — pass FieldsMasksZero to emit everything.
func (dst *Msg) MarshalJSON() ([]byte, error)
func (dst *Msg) MarshalJSONWithMask(mask FieldsMask) ([]byte, error)
func (dst *Msg) WriteJSONTo(w io.Writer, mask FieldsMask)   // no intermediate buffer

// Serialisation with changes, for the messages named by -overlay only.
func (dst *Msg) WriteJSONWithOverlay(w io.Writer, overlay Overlay)

// Copying. Copy uses the no-op redefiner; CopyWithRedefiner consults yours.
func (src *Msg) Copy() *Msg
func (src *Msg) CopyWithRedefiner(redefiner FieldRedefiner) *Msg
func (dst *Msg) CopyFrom(src *Msg)

// In-place filtering, and addressing a field by path.
func (obj *Msg) Filter(modifier FieldModifier)
func (obj *Msg) GetValueUnsafePointer(pathToField []byte) (unsafe.Pointer, reflect.Type, error)
```

Package level:

```go
func UnmarshalJson(data []byte, v interface{}) error
func GetType(fieldKey string) reflect.Type   // "Msg.Field" -> the field's reflect.Type
var OneofVariants map[string][]func() any    // the concrete wrappers each oneof can hold
func SetSliceBytePoolCapacity(capacity uint) // initial size of the pooled path buffers
```

## Getting started

### 1. Install

```bash
go install github.com/Adtelligent/json-stream/cmd/json-stream@latest
go install github.com/valyala/quicktemplate/qtc@latest
```

### 2. Generate

```bash
json-stream \
  -boolToInt \
  -copyFunctionsFeature \
  -requiredFields=path/to/required_fields.json \
  -rawStringFields=path/to/raw_string_fields.json \
  path/to/your_struct_file.go \
  path/to/output/dir/
```

### 3. Compile the template

```bash
qtc -dir=path/to/output/dir/
```

This produces the `*.gen.qtpl.go` your project actually compiles.

## Flags

| Flag | Effect |
|---|---|
| `-boolToInt` | Marshal booleans as `1`/`0`, and accept both forms when unmarshalling |
| `-copyFunctionsFeature` | Generate `Copy`, `CopyFrom`, `Filter` and `GetValueUnsafePointer` |
| `-requiredFields=FILE` | Fields always emitted, even when unset |
| `-rawStringFields=FILE` | String fields written **without escaping**. See the warning below |
| `-bytesStringFields` | Treat every `[]byte` field as a JSON string rather than base64 |
| `-bytesStringFieldsConfig=FILE` | The same, for named fields only |
| `-overlay=FILE` | Generate `WriteJSONWithOverlay` for the named messages. The fields listed are their repeated messages whose elements the overlay addresses by index |

Config files are `{"MessageName": ["Field1", "Field2"]}`.

> **`-rawStringFields` writes the value into the JSON with no escaping at all.** Use
> it only where you can guarantee the value is already a valid JSON string body. A
> field that merely *usually* holds JSON — an ad markup, say — will produce invalid
> output the first time it contains a quote, and lets whoever supplied that value
> inject arbitrary fields into your message.

## Customising the copy

`CopyWithRedefiner` calls your `FieldRedefiner` once per field. The result tells the
copy what you did:

```go
type RedefineResult uint8

const (
    RedefineKeep RedefineResult = iota // you did not touch dst; copy the field as usual
    RedefineSet                        // you wrote a replacement into dst
    RedefineDrop                       // leave the field at its zero value
)

type FieldRedefiner interface {
    // typ   is the message-qualified field key, e.g. "BidRequest_Device.Ip" — the key
    //       GetType is indexed by.
    // path  is the path walked so far, e.g. "BidRequest.Device", and field is the
    //       field name; together they address this field within the tree.
    // src   points at the source value, dst at the destination.
    Redefine(typ string, path, field []byte, src, dst unsafe.Pointer) RedefineResult
}
```

Write to `dst` only when returning `RedefineSet`.

**`path` and `field` are read-only and must not be retained past the call.** `field`
is a slice created once at package initialisation and shared by every call, so
writing through it corrupts every later call in the process; `path` is a slice of a
pooled buffer the copy overwrites as it descends. Copy either one if you need it to
outlive the call — using it as a map key inside the call is fine.

Three results rather than a bool because for a member of a oneof, "I replaced it" and
"leave it out" are different outcomes: the first has to wrap the new value back into
the oneof, the second has to leave the oneof empty. A bool cannot say which.

Note that `typ` names the *message type*, so two paths through the same message share
it — `BidRequest_Geo.Country` is both the device's and the user's country. When a
redefiner has to tell them apart, key on `path`+`field`, not on `typ`.

## Changing a message while it is serialised

When a changed copy would only be serialised and thrown away, `WriteJSONWithOverlay` writes
the original with the changes instead. The generated code asks your `Overlay` about every
field before it checks whether the field is set, so a replacement can fill one that is not:

```go
type Overlay interface {
    // Whether anything at or below path may change; if not, it is written without
    // further questions.
    Touched(index int, path []byte) bool
    // OverlayKeep, OverlayDrop, or OverlaySet with a pointer to a value of the field's type.
    Lookup(index int, path []byte) (OverlayAction, unsafe.Pointer)
}
```

`path` is the full path, e.g. `BidRequest.Device.Geo.Country`, and is only valid during the
call. With `{"BidRequest": ["Imp"]}` as the `-overlay` config, the elements of
`BidRequest.Imp` are told apart: inside them `index` is the position of the element and the
path starts from its type, e.g. `BidRequest_Imp.Bidfloor`, as in a copy of the element
alone. Everywhere else `index` is -1.

The overlay writers are a second set of functions, so the plain ones are not affected, and
they are only generated for the messages the named ones can reach.

## Oneof support

A protobuf oneof becomes an interface field, which needs help in three places, all of
which the generator emits:

- Its members get their own entries in the field type map, under the type of the
  wrapper's inner field, so a redefiner can address `BidRequest.Site` directly.
- The copy hands the redefiner the inner field of a fresh wrapper, not the interface,
  so writing to `dst` is type-safe.
- `OneofVariants` lists the concrete wrappers each oneof can hold, because the
  implementors of an unexported interface cannot be enumerated at run time. Anything
  walking the schema — building a field dictionary, indexing paths — needs it, or it
  stops at the oneof and never sees what is behind it.

## Supported field types

Integers (`int` through `uint64`), strings, booleans, `float32`/`float64`, slices,
maps, structs, pointers, and `structpb.Struct`. A map key is a `string`, a `bool` or
a predeclared integer type, as in protobuf; a float or a named type as the key is a
generation error.

## Development

```bash
go test ./...                     # run the golden tests
go test ./internal/gen -update    # regenerate the golden files after an intended change
```

`internal/gen/testdata/fixture.src.go` and `internal/gen/testdata/order.src.go` are
small fixtures covering every field shape the generator treats differently. Each
golden case in `internal/gen/golden_test.go` runs one fixture with one set of options;
its expected output is in `internal/gen/testdata/golden/<case>/`. After changing a
template, run with `-update` and **read the diff** — that diff is the review.

## Benchmarks

Measured against a struct from the
[OpenRTB protocol](https://developers.google.com/authorized-buyers/rtb/downloads/openrtb-proto).

![benchmark.png](benchmarks/benchmark.png)

## Contributing

Issues and pull requests welcome.
