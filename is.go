package is

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// A asserts against a testing.TB.
type A struct {
	tb      testing.TB
	relaxed bool
}

// New returns an A that fails the test fatally on the first failure.
func New(tb testing.TB) *A {
	tb.Helper()
	return &A{tb: tb}
}

// NewRelaxed returns an A that records failures and keeps going.
func NewRelaxed(tb testing.TB) *A {
	tb.Helper()
	return &A{tb: tb, relaxed: true}
}

// Eq fails when got and want are unequal.
func (a *A) Eq(got, want any) {
	a.tb.Helper()
	if equal(got, want) {
		return
	}
	g, w := describe(got, want)
	a.fail(label(2, "Eq", 0), g, "want "+w)
}

// NotEq fails when got and want are equal. It also fails when one of
// them has the default type of an untyped constant, the other has a
// different type, and the two hold the same value. NotEq(id, 0) with an
// int64 id is such a call. To compare the types too, type the constant.
//
// NotEq also fails when a non-nil func is the only difference, because
// Go cannot compare two funcs.
func (a *A) NotEq(got, want any) {
	a.tb.Helper()
	if equal(got, want) {
		a.fail(label(2, "NotEq", 0), fmt.Sprintf("%v", got), "want anything else")
		return
	}
	if isConstantOf(want, got) || isConstantOf(got, want) {
		g := fmt.Sprintf("%v (%T)", got, got)
		w := fmt.Sprintf("want anything but %v (%T)", want, want)
		a.fail(label(2, "NotEq", 0), g, w)
		return
	}
	if onlyFuncsDiffer(got, want) {
		w := "want anything else: Go cannot compare a non-nil func"
		a.fail(label(2, "NotEq", 0), fmt.Sprintf("%v", got), w)
	}
}

// NoErr fails when err is non-nil.
func (a *A) NoErr(err error) {
	a.tb.Helper()
	if err == nil {
		return
	}
	a.fail(label(2, "NoErr", 0), fmt.Sprintf("%v", err), "want no error")
}

// HasErr fails when err is nil. A nil pointer, slice, map, func or chan
// that has an Error method is also nil here, as it is for NotNil.
func (a *A) HasErr(err error) {
	a.tb.Helper()
	if !isNil(err) {
		return
	}
	a.fail(label(2, "HasErr", 0), "nil", "want an error")
}

// Nil fails when v is non-nil. Eq(v, nil) agrees, because equal routes
// a nil operand through isNil too. Nil says what the check is.
func (a *A) Nil(v any) {
	a.tb.Helper()
	if isNil(v) {
		return
	}
	a.fail(label(2, "Nil", 0), fmt.Sprintf("%v", v), "want nil")
}

// NotNil fails when v is nil.
func (a *A) NotNil(v any) {
	a.tb.Helper()
	if !isNil(v) {
		return
	}
	a.fail(label(2, "NotNil", 0), "nil", "want non-nil")
}

// True fails when cond is false. Use it only where there is no want to
// name; prefer Eq for a comparison.
func (a *A) True(cond bool) {
	a.tb.Helper()
	if cond {
		return
	}
	src := label(2, "True", 0)
	if src == "" {
		a.report("assertion failed")
		return
	}
	a.report(src + " = false")
}

// fail reports "<label> = <got>, <want>", degrading to "got <got>,
// <want>" when the label could not be read. The values always print;
// only the label depends on the source.
func (a *A) fail(label, got, want string) {
	a.tb.Helper()
	if label == "" {
		a.report("got " + got + ", " + want)
		return
	}
	a.report(label + " = " + got + ", " + want)
}

func (a *A) report(msg string) {
	a.tb.Helper()
	if a.relaxed {
		a.tb.Error(msg)
		return
	}
	a.tb.Fatal(msg)
}

// equal keeps =='s pointer identity where both values are comparable and
// falls back to reflect.DeepEqual where == is undefined, so slices and
// maps compare by contents. A nil operand takes neither path: both sides
// go through isNil, so a typed nil boxed into any compares equal to nil
// rather than to the non-nil interface holding it.
//
// Two values of different types are unequal on both paths, so equal
// reports false before it reads either value. A plain type gives the
// same verdict through == as through reflect.Value.Equal, and == does
// not allocate.
func equal(got, want any) bool {
	if got == nil || want == nil {
		return isNil(got) && isNil(want)
	}
	t := reflect.TypeOf(got)
	if t != reflect.TypeOf(want) {
		return false
	}
	if plain(t) {
		return got == want
	}
	gv, wv := reflect.ValueOf(got), reflect.ValueOf(want)
	if canEqual(gv) && canEqual(wv) {
		return gv.Equal(wv)
	}
	return reflect.DeepEqual(got, want)
}

// canEqual reports true when reflect.Value.Equal can compare v without
// a panic. reflect.Value.Comparable is not sufficient: it reads no
// element of a zero-length array, so it never sees the element type.
// canEqual checks the type at each level, and the dynamic type in each
// interface.
func canEqual(v reflect.Value) bool {
	t := v.Type()
	if plain(t) {
		return true
	}
	if !t.Comparable() {
		return false
	}
	switch v.Kind() {
	case reflect.Interface:
		return v.IsNil() || canEqual(v.Elem())
	case reflect.Array:
		for i := range v.Len() {
			if !canEqual(v.Index(i)) {
				return false
			}
		}
	case reflect.Struct:
		for _, f := range v.Fields() {
			if !canEqual(f) {
				return false
			}
		}
	}
	return true
}

var plainTypes sync.Map // reflect.Type -> bool

// plain reports true for a comparable type that holds no interface. For
// such a type reflect.Value.Comparable is always true, and == cannot
// panic. An interface field can hold a slice, which makes the value
// incomparable, so a type with one takes the reflect path. A struct
// with a blank field also takes it, because == skips a blank field and
// reflect.Value.Equal compares it.
func plain(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Interface:
		return false
	case reflect.Array, reflect.Struct:
	default:
		return t.Comparable()
	}
	if v, ok := plainTypes.Load(t); ok {
		return v.(bool)
	}
	ok := t.Comparable()
	if ok && t.Kind() == reflect.Array {
		ok = plain(t.Elem())
	}
	for i := 0; ok && t.Kind() == reflect.Struct && i < t.NumField(); i++ {
		f := t.Field(i)
		ok = f.Name != "_" && plain(f.Type)
	}
	plainTypes.Store(t, ok)
	return ok
}

// isNil reports true for each value that the caller's own v == nil
// reports true for. The case lists every kind that reflect.Value.IsNil
// accepts. A missing kind falls to default, and a nil of that kind
// passes NotNil.
func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return rv.IsNil()
	default:
		return false
	}
}

// onlyFuncsDiffer reports true when equal reports false for no reason
// other than a pair of non-nil funcs.
func onlyFuncsDiffer(got, want any) bool {
	if got == nil || want == nil {
		return false
	}
	gv, wv := reflect.ValueOf(got), reflect.ValueOf(want)
	// equal uses reflect.DeepEqual only when this is false. The other
	// path compares pointers by identity, and no value on it has a func.
	if gv.Type() != wv.Type() || canEqual(gv) && canEqual(wv) {
		return false
	}
	return sameButFuncs(gv, wv, map[visit]bool{})
}

// visit is a pair of references that sameButFuncs has started to
// compare. It stops the walk of a cycle.
type visit struct {
	x, y uintptr
	len  int
	t    reflect.Type
}

// sameButFuncs applies the rules of reflect.DeepEqual to two values of
// one type, with one change: two non-nil funcs match.
func sameButFuncs(x, y reflect.Value, seen map[visit]bool) bool {
	switch x.Kind() {
	case reflect.Map, reflect.Pointer, reflect.Slice:
		if x.IsNil() || y.IsNil() {
			return x.IsNil() && y.IsNil()
		}
		n := 0
		if x.Kind() != reflect.Pointer {
			n = x.Len()
			if n != y.Len() {
				return false
			}
		}
		v := visit{x.Pointer(), y.Pointer(), n, x.Type()}
		if v.x == v.y || seen[v] {
			return true
		}
		seen[v] = true
	}
	switch x.Kind() {
	case reflect.Func:
		return x.IsNil() == y.IsNil()
	case reflect.Pointer:
		return sameButFuncs(x.Elem(), y.Elem(), seen)
	case reflect.Interface:
		if x.IsNil() || y.IsNil() {
			return x.IsNil() && y.IsNil()
		}
		xe, ye := x.Elem(), y.Elem()
		return xe.Type() == ye.Type() && sameButFuncs(xe, ye, seen)
	case reflect.Array, reflect.Slice:
		for i := range x.Len() {
			if !sameButFuncs(x.Index(i), y.Index(i), seen) {
				return false
			}
		}
		return true
	case reflect.Struct:
		for i := range x.NumField() {
			if !sameButFuncs(x.Field(i), y.Field(i), seen) {
				return false
			}
		}
		return true
	case reflect.Map:
		for _, k := range x.MapKeys() {
			// A NaN key finds no entry, as in reflect.DeepEqual.
			xv, yv := x.MapIndex(k), y.MapIndex(k)
			if !xv.IsValid() || !yv.IsValid() || !sameButFuncs(xv, yv, seen) {
				return false
			}
		}
		return true
	default:
		return x.Equal(y)
	}
}

// isConstantOf reports true when c has the default type of an untyped
// constant, v has a different type, and v holds the value of c. The any
// parameter gives a constant that type, not the type of the other
// operand.
func isConstantOf(c, v any) bool {
	switch c.(type) {
	case bool, string, int, rune, float64, complex128:
	default:
		return false
	}
	cv, vv := reflect.ValueOf(c), reflect.ValueOf(v)
	if v == nil || cv.Type() == vv.Type() {
		return false
	}
	switch cv.Kind() {
	case reflect.Bool:
		return vv.Kind() == reflect.Bool && vv.Bool() == cv.Bool()
	case reflect.String:
		return vv.Kind() == reflect.String && vv.String() == cv.String()
	}
	// Compare integers as integers, so that no precision is lost and a
	// negative constant never matches an unsigned value.
	if cv.CanInt() && vv.CanInt() {
		return vv.Int() == cv.Int()
	}
	if cv.CanInt() && vv.CanUint() {
		return cv.Int() >= 0 && vv.Uint() == uint64(cv.Int())
	}
	x, _ := number(cv)
	y, ok := number(vv)
	// Go rounds a constant to the precision of the other operand.
	if vv.Kind() == reflect.Float32 || vv.Kind() == reflect.Complex64 {
		x = complex128(complex64(x))
	}
	return ok && x == y
}

// number returns the value of a numeric v.
func number(v reflect.Value) (complex128, bool) {
	switch {
	case v.CanInt():
		return complex(float64(v.Int()), 0), true
	case v.CanUint():
		return complex(float64(v.Uint()), 0), true
	case v.CanFloat():
		return complex(v.Float(), 0), true
	case v.CanComplex():
		return v.Complex(), true
	}
	return 0, false
}

// describe formats both values, adding types when the values print the
// same. Eq takes any, so Eq(int, int64) builds and then fails with two
// values that read identically.
func describe(got, want any) (string, string) {
	g, w := fmt.Sprintf("%v", got), fmt.Sprintf("%v", want)
	if g != w {
		return g, w
	}
	return fmt.Sprintf("%v (%T)", got, got), fmt.Sprintf("%v (%T)", want, want)
}
