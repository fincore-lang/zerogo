package main

type celsius int16

func (c celsius) warm() bool { return c > 20 }

type vec struct{ x, y int32 }

func (v vec) dot(w vec) int32           { return v.x*w.x + v.y*w.y }
func (v vec) turn() (vec, bool)         { return vec{-v.y, v.x}, v.x > 0 }
func (vec) zero() vec                   { return vec{} }
func (v vec) scaled(k int32) vec        { v.x *= k; v.y *= k; return v }
func (v vec) pow(n int) (r vec)         { r = v; for ; n > 1; n-- { r = r.scaled(v.x) }; return }

type car struct {
	vec
	speed celsius
}

func main() {
	v := vec{3, -4}
	w, ok := v.turn()
	println(v.dot(w), w.dot(w), ok, v.zero() == vec{}, celsius(21).warm(), celsius(-5).warm())
	println(v.scaled(5).y, v.y, v.pow(4).x)
	c := car{v, 30}
	println(c.dot(vec{1, 1}), c.speed.warm(), c.vec.scaled(2).x)
}
