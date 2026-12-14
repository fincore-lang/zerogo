package main

import (
	"fmt"

	"type_identity/a"
	"type_identity/b"
)

// state implements a.Message through b.Methods: both alias the same unnamed
// struct, declared before the aliases it uses, with an anonymous interface field.
type state struct{ m b.Methods }

func (s *state) ProtoMethods() *b.Methods { return &s.m }

var _ a.Message = (*state)(nil)

// boolFlag embeds Value, which is declared later in the file.
type boolFlag interface {
	Value
	IsBoolFlag() bool
}

type bv struct{ b bool }

func (v *bv) String() string     { return fmt.Sprint(v.b) }
func (v *bv) Set(s string) error { v.b = s == "true"; return nil }
func (v *bv) IsBoolFlag() bool   { return true }

type Value interface {
	String() string
	Set(string) error
}

// upperBound uses len of a package-level array declared after it.
const upperBound = len(widths) - 1

var widths = [3]int{0: 1, 1: 0, 2: 2}

// pad uses a field of a struct type declared after it.
type pad struct {
	Pad [len(wide{}.F) - 8]byte
}

type wide struct{ F [24]byte }

func main() {
	s := &state{}
	s.m.Flags = 7
	var m a.Message = s
	fmt.Println(m.ProtoMethods().Flags)

	var val Value = &bv{}
	if fv, ok := val.(boolFlag); ok && fv.IsBoolFlag() {
		_ = fv.Set("true")
	}
	fmt.Println(val.String(), upperBound, widths[upperBound], len(pad{}.Pad))
}
