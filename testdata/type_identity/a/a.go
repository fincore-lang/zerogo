package a

import "type_identity/pragma"

type (
	methods = struct {
		pragma.NoUnkeyedLiterals
		Flags supportFlags
		Size  func(sizeInput) sizeOutput
	}
	supportFlags = uint64
	sizeInput    = struct {
		pragma.NoUnkeyedLiterals
		Message  Message
		Flags    uint8
		Resolver interface {
			FindByName(name string) (int, error)
		}
	}
	sizeOutput = struct {
		pragma.NoUnkeyedLiterals
		Size int
	}
)

type Message interface {
	ProtoMethods() *methods
}
