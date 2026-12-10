// ZeroGo minimal zero-GC overlay for Go 1.27 `internal/reflectlite`.
// Keeps upstream `errors` and `sort` decoupled from Go's GC `runtime`.
package reflectlite

type Kind uint

const (
	Invalid Kind = iota
	Bool
	Int
	Int8
	Int16
	Int32
	Int64
	Uint
	Uint8
	Uint16
	Uint32
	Uint64
	Uintptr
	Float32
	Float64
	Complex64
	Complex128
	Array
	Chan
	Func
	Interface
	Map
	Pointer
	Slice
	String
	Struct
	UnsafePointer
)

const Ptr = Pointer

type Type interface {
	Name() string
	PkgPath() string
	Implements(u Type) bool
	AssignableTo(u Type) bool
	Comparable() bool
	Kind() Kind
	Elem() Type
}

type zeroType struct{}

func (zeroType) Name() string             { return "" }
func (zeroType) PkgPath() string          { return "" }
func (zeroType) Implements(u Type) bool   { return false }
func (zeroType) AssignableTo(u Type) bool { return false }
func (zeroType) Comparable() bool         { return true }
func (zeroType) Kind() Kind               { return Invalid }
func (zeroType) Elem() Type               { return zeroType{} }

type Value struct {
	v any
}

func TypeOf(i any) Type {
	return zeroType{}
}

func ValueOf(i any) Value {
	return Value{v: i}
}

func (v Value) IsValid() bool     { return v.v != nil }
func (v Value) IsNil() bool       { return v.v == nil }
func (v Value) Kind() Kind        { return Invalid }
func (v Value) Type() Type        { return zeroType{} }
func (v Value) Elem() Value       { return Value{} }
func (v Value) Len() int          { return 0 }
func (v Value) Set(x Value)       {}

func Swapper(slice any) func(i, j int) {
	return func(i, j int) {}
}
