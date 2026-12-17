package main

type Shape interface {
	Area() int
	Name() string
}

type Sized interface{ Size() int }

type Rect struct{ w, h int }
type Sq struct{ s int }
type Named struct {
	Shape
	tag string
}
type MyErr struct{ code int }

func (r Rect) Area() int    { return r.w * r.h }
func (r Rect) Name() string { return "rect" }
func (s *Sq) Area() int     { return s.s * s.s }
func (s *Sq) Name() string  { return "sq" }
func (s *Sq) Size() int     { return s.s }
func (n Named) Name() string { return n.tag }
func (e *MyErr) Error() string { return "myerr" }

func total(xs [4]Shape) (t int) {
	for _, x := range xs {
		if x != nil {
			t += x.Area()
		}
	}
	return
}

func kind(v any) string {
	switch t := v.(type) {
	case nil:
		return "nil"
	case int:
		if t > 5 {
			return "bigint"
		}
		return "int"
	case string:
		return "string:" + t
	case Sized:
		return "sized"
	case Shape:
		return "shape:" + t.Name()
	case error:
		return "error:" + t.Error()
	}
	return "other"
}

func find(code int) error {
	var e *MyErr
	if code > 0 {
		e = &MyErr{code}
	}
	return e
}

func plain(code int) error {
	if code > 0 {
		return &MyErr{code}
	}
	return nil
}

func main() {
	sq := &Sq{3}
	xs := [4]Shape{Rect{2, 5}, sq, nil, Named{Rect{1, 1}, "wrapped"}}
	println(total(xs), xs[3].Name(), xs[3].Area())
	println(kind(nil), kind(3), kind(9), kind("x"), kind(sq), kind(Rect{1, 2}), kind(find(1)), kind(2.5))
	println(find(0) == nil, plain(0) == nil, find(1) != nil)
	var a, b any = Rect{1, 2}, Rect{1, 2}
	var c any = sq
	var d Shape = sq
	println(a == b, c == d, a == c, xs[0] == Shape(Rect{2, 5}), any(int8(1)) == any(1))
	s, ok := xs[0].(Sized)
	r, ok2 := xs[0].(Rect)
	println(s == nil, ok, r.w, ok2)
	_, ok3 := a.(interface{ Missing() })
	println(ok3)
	var e error
	println(e == nil)
	z := xs[2].(Sized)
	println(z.Size())
}
