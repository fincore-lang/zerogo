package json

// Encoder is a local package that shares its name with encoding/json.
type Encoder struct{}

var Prefix = "local:"

func (Encoder) AppendInt(dst []byte, v int) []byte {
	return append(dst, Prefix...)
}
