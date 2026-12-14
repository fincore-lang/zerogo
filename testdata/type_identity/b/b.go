package b

import (
	"type_identity/a"
	"type_identity/pragma"
)

type Methods = struct {
	pragma.NoUnkeyedLiterals

	// Flags indicate support for optional features.
	Flags SupportFlags

	Size func(SizeInput) SizeOutput
}

type SupportFlags = uint64

type SizeInput = struct {
	pragma.NoUnkeyedLiterals
	Message  a.Message
	Flags    uint8
	Resolver interface {
		FindByName(name string) (int, error)
	}
}

type SizeOutput = struct {
	pragma.NoUnkeyedLiterals
	Size int
}
