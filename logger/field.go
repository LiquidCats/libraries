package logger

import (
	"fmt"
	"math"
	"time"
)

// Kind tells adapters which Field accessor holds the value.
type Kind uint8

const (
	KindAny Kind = iota
	KindStr
	KindInt
	KindUint
	KindFloat
	KindBool
	KindDur
	KindErr
	KindStringer
	KindBytes
)

// Field is a log key/value passed by value, so a call through [Logger] costs
// one variadic-slice allocation instead of one per field. Scalars live inline
// (num/str) and are never boxed into any.
//
// Signed integers and durations are stored in num as their two's-complement
// bit pattern; the Int/Uint/Dur accessors clamp instead of wrapping when the
// stored kind does not fit the requested type.
type Field struct {
	key  string
	kind Kind
	num  uint64
	str  string
	val  any
}

// Scalar are the types Of stores inline.
type Scalar interface {
	string | int | int64 | uint64 | float64 | bool | time.Duration
}

// Of builds a typed Field; the type switch is resolved per instantiation.
// Prefer it over Any for scalars.
func Of[T Scalar](key string, v T) Field {
	switch x := any(v).(type) {
	case string:
		return Str(key, x)
	case int:
		return Int(key, x)
	case int64:
		return Int64(key, x)
	case uint64:
		return Uint64(key, x)
	case float64:
		return Float64(key, x)
	case bool:
		return Bool(key, x)
	case time.Duration:
		return Dur(key, x)
	}

	panic("unreachable: Scalar is closed")
}

func Any(key string, v any) Field {
	return Field{key: key, kind: KindAny, val: v}
}

func Err(err error) Field {
	return Field{key: "err", kind: KindErr, val: err}
}

func Str(key, v string) Field {
	return Field{key: key, kind: KindStr, str: v}
}

func Stringer(key string, v fmt.Stringer) Field {
	if v == nil {
		return Str(key, "<nil>")
	}

	return Field{key: key, kind: KindStringer, str: v.String()}
}

func Int(key string, v int) Field {
	return Field{key: key, kind: KindInt, num: i2u(int64(v))}
}

func Int64(key string, v int64) Field {
	return Field{key: key, kind: KindInt, num: i2u(v)}
}

func Uint64(key string, v uint64) Field {
	return Field{key: key, kind: KindUint, num: v}
}

func Float64(key string, v float64) Field {
	return Field{key: key, kind: KindFloat, num: math.Float64bits(v)}
}

func Dur(key string, v time.Duration) Field {
	return Field{key: key, kind: KindDur, num: i2u(int64(v))}
}

func Bool(key string, v bool) Field {
	f := Field{key: key, kind: KindBool}
	if v {
		f.num = 1
	}

	return f
}

// Bytes copies v: a Field may outlive the call (e.g. slog's With retains it),
// so aliasing a caller-owned buffer would let later writes change the log.
func Bytes(key string, v []byte) Field {
	return Field{key: key, kind: KindBytes, str: string(v)}
}

// i2u and u2i reinterpret the 64-bit pattern; no value is lost, the only
// G115 "overflow" is the intended sign flip.
func i2u(v int64) uint64 { return uint64(v) } //nolint:gosec // lossless bit reinterpretation

func u2i(v uint64) int64 { return int64(v) } //nolint:gosec // lossless bit reinterpretation

func (f Field) Key() string    { return f.key }
func (f Field) Kind() Kind     { return f.kind }
func (f Field) Str() string    { return f.str }
func (f Field) Float() float64 { return math.Float64frombits(f.num) }
func (f Field) Bool() bool     { return f.num != 0 }

// Int returns the value for KindInt/KindDur. For KindUint it saturates at
// math.MaxInt64 rather than wrapping negative.
func (f Field) Int() int64 {
	if f.kind == KindUint && f.num > math.MaxInt64 {
		return math.MaxInt64
	}

	return u2i(f.num)
}

// Uint returns the value for KindUint. For KindInt/KindDur it clamps negatives
// to 0 rather than wrapping to a huge number.
func (f Field) Uint() uint64 {
	if (f.kind == KindInt || f.kind == KindDur) && u2i(f.num) < 0 {
		return 0
	}

	return f.num
}

// Dur returns the value for KindDur, with the same clamping as [Field.Int].
func (f Field) Dur() time.Duration {
	return time.Duration(f.Int())
}

// Value boxes the field's value; adapters should use the typed accessors.
func (f Field) Value() any {
	switch f.kind {
	case KindStr, KindStringer, KindBytes:
		return f.str
	case KindInt:
		return f.Int()
	case KindUint:
		return f.num
	case KindFloat:
		return f.Float()
	case KindBool:
		return f.Bool()
	case KindDur:
		return f.Dur()
	case KindAny, KindErr:
	}

	return f.val
}
