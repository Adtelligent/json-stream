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
| `-strictOneofs=FILE` | Make the named oneofs fail to parse when the JSON gives two of their members. The fields listed are the oneof fields of the message. Every other oneof keeps the member given last |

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
    RedefineCreate                     // RedefineKeep, but a message src lacks is created empty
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

**`RedefineCreate` sets a field inside a message the source does not have.** The copy
never descends into a missing message, so a redefiner is not asked about
`BidRequest.Site.Publisher.Id` when the site has no publisher. Answer `RedefineCreate`
for `Publisher` itself and the copy starts from an empty publisher and asks about each
of its fields as usual, so `RedefineSet` can fill them:

```go
func (r rules) Redefine(typ string, path, field []byte, src, dst unsafe.Pointer) RedefineResult {
    switch string(path) + "." + string(field) {
    case "BidRequest.Site.Publisher":
        return RedefineCreate
    case "BidRequest.Site.Publisher.Id":
        *(**string)(dst) = &r.publisherID
        return RedefineSet
    }
    return RedefineKeep
}
```

A publisher that is there is copied as usual and keeps its other fields. Return it for a
field that holds a single message only: a list or a map is left empty, as with
`RedefineDrop`. A message created with nothing set in it is an empty message, not
a missing one, so answer `RedefineCreate` only when something below will be set.

**`OneofFiller` fills a oneof the source left empty.** A oneof holds one member at
most, so it cannot be filled member by member the way a message is filled field by
field: which member it gets has to be decided first. A redefiner that also implements

```go
type OneofFiller interface {
    FillOneof(path, member []byte) bool
}
```

is asked about each member of an empty oneof, e.g.
`path` `BidRequest` and `member` `Site`. The first member it returns true for is copied
as if the oneof held it with its zero value, an empty message for a message: `Redefine`
is asked about it and about each of its fields, so `RedefineSet` can fill them and
`RedefineDrop` still leaves the oneof empty. The other members are not asked about, and
a oneof that holds a member is never asked about here at all, so one member cannot
replace another. Without `OneofFiller` an empty oneof stays empty, as before.

A oneof is empty when it is nil, and when the member it holds is a message that is not
set, a `Site` member with no site in it: nothing is written for it, so it is filled like
a oneof that is nil. Parsing does not leave a oneof that way: a member given as `null`
is one the message does not have, so `{"site":null}` is read as an empty oneof, and
`{"site":{...},"app":null}` as a request with a site.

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
    // OverlayKeep, OverlayDrop, OverlayCreate, or OverlaySet with a pointer to a value of
    // the field's type.
    Lookup(index int, path []byte) (OverlayAction, unsafe.Pointer)
}
```

Nothing is asked about the fields of a message that is not set, so `OverlaySet` cannot
reach into one. `OverlayCreate` is the counterpart of `RedefineCreate`: answered for a
field that holds a message, it writes a message that is not set as an empty one and asks
about its fields, and leaves one that is set as it is. `Touched` has to be true for it.

An empty oneof is filled the same way as in a copy, by an overlay that also implements
`OverlayOneofFiller`:

```go
type OverlayOneofFiller interface {
    FillOneof(index int, path []byte) bool // path is that of the member, e.g. BidRequest.Site
}
```

The first member it returns true for is written as if the oneof held it with its zero
value, after `Lookup` was asked about it. A member that is a message that is not set
counts as an empty oneof here as well. Neither creating a message nor filling a oneof
allocates: both start from empty values the package declares once and only reads.

`path` is the full path, e.g. `BidRequest.Device.Geo.Country`, and is only valid during the
call. With `{"BidRequest": ["Imp"]}` as the `-overlay` config, the elements of
`BidRequest.Imp` are told apart: inside them `index` is the position of the element and the
path starts from its type, e.g. `BidRequest_Imp.Bidfloor`, as in a copy of the element
alone. Everywhere else `index` is -1.

The overlay writers are a second set of functions, so the plain ones are not affected, and
they are only generated for the messages the named ones can reach.

## Oneof support

A protobuf oneof becomes an interface field, which needs help in six places, all of
which the generator emits:

- Parsing maps the JSON key of each member onto the one interface field. A member given
  as `null` is a member the message does not have: it takes back that member if the oneof
  holds it, as a `null` does for any field, and leaves another member alone. So
  `{"site":{...},"app":null}` is a request with a site, in either order of the keys.
- A JSON that gives two members of one oneof is read with the last of them, unless the
  `-strictOneofs` config names the oneof. A strict oneof takes one member, and a second one
  is a parse error that names both in the order they come:
  `both "site" and "app" are given, only one of them is allowed`. A member given as
  `null` is still not a member, so `{"site":{...},"app":null}` is read as above, and the
  same member given twice keeps the last. The check is on what the oneof holds when a
  member arrives, so it also refuses a member read into a value that already holds
  another one. With `{"BidRequest": ["DistributionchannelOneof"]}` as the config, only
  `site` and `app` are checked.
- Its members get their own entries in the field type map, under the type of the
  wrapper's inner field, so a redefiner can address `BidRequest.Site` directly.
- The copy hands the redefiner the inner field of a fresh wrapper, not the interface,
  so writing to `dst` is type-safe.
- A oneof that holds nothing has no member to ask about, so a redefiner or an overlay
  has to pick one before it can set anything in it: see `OneofFiller` and
  `OverlayOneofFiller` above.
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
