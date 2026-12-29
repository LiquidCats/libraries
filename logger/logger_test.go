package logger_test

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/rs/zerolog"

	"github.com/LiquidCats/libraries/logger"
)

// constructor is satisfied by every adapter, which is what makes them swappable.
type constructor[L logger.Logger] func(io.Writer, ...logger.Opt) L

func assertContains(t *testing.T, out string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
}

// conformance runs the same behaviour checks against any adapter. durNanos is
// how that backend renders one second (zerolog: ms, slog: ns).
func conformance[L logger.Logger](t *testing.T, newL constructor[L], durNanos string) {
	t.Helper()

	t.Run("level, with, caller", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf, logger.WithCaller(), logger.WithLevel(zerolog.InfoLevel))

		l.Debug("hidden", logger.Any("a", 1))
		if buf.Len() != 0 {
			t.Fatalf("debug leaked: %s", buf.String())
		}

		l.With(logger.Str("mod", "x")).Info("hi", logger.Any("n", 1), logger.Err(eris.New("boom")))
		assertContains(t, buf.String(), `"mod":"x"`, `"n":1`, `"err":"boom"`, `logger_test.go`)
	})

	t.Run("with many fields", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf)

		l.With(logger.Str("a", "1"), logger.Int("b", 2)).With().Info("m", logger.Bool("c", true))
		assertContains(t, buf.String(), `"a":"1"`, `"b":2`, `"c":true`)
	})

	t.Run("typed fields", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf)

		l.Info("typed",
			logger.Str("s", "v"), logger.Int("i", -5), logger.Int64("i64", 1<<40),
			logger.Uint64("u", 7), logger.Float64("f", 1.5), logger.Bool("t", true),
			logger.Bool("f2", false), logger.Dur("d", time.Second))
		assertContains(t, buf.String(),
			`"s":"v"`, `"i":-5`, `"i64":1099511627776`, `"u":7`, `"f":1.5`, `"t":true`, `"f2":false`, `"d":`+durNanos)
	})

	t.Run("stringer and bytes", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf)

		l.Info("m", logger.Stringer("st", time.Second), logger.Bytes("by", []byte("raw")))
		assertContains(t, buf.String(), `"st":"1s"`, `"by":"raw"`)
	})

	t.Run("of", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf)

		l.Info("of",
			logger.Of("s", "v"), logger.Of("i", -5), logger.Of("i64", int64(9)), logger.Of("u", uint64(7)),
			logger.Of("f", 1.5), logger.Of("t", true), logger.Of("d", time.Second))
		assertContains(t, buf.String(), `"s":"v"`, `"i":-5`, `"i64":9`, `"u":7`, `"f":1.5`, `"t":true`, `"d":`+durNanos)
	})

	t.Run("stack keeps eris trace", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf, logger.WithStack())

		l.Error("e", logger.Err(eris.New("boom")))
		assertContains(t, buf.String(), `"err":{`, `"stack"`)
	})

	t.Run("timestamp is opt-in", func(t *testing.T) {
		var off, on bytes.Buffer
		var l logger.Logger = newL(&off)
		l.Info("m")
		l = newL(&on, logger.WithTimestamp())
		l.Info("m")

		if strings.Contains(off.String(), `"time"`) || !strings.Contains(on.String(), `"time"`) {
			t.Errorf("off=%s on=%s", off.String(), on.String())
		}
	})

	t.Run("panic logs then panics with msg", func(t *testing.T) {
		var buf bytes.Buffer
		var l logger.Logger = newL(&buf)

		defer func() {
			if r := recover(); r != "die" {
				t.Errorf("recovered %v", r)
			}
			assertContains(t, buf.String(), `"die"`)
		}()
		l.Panic("die")
	})
}

func TestConformance(t *testing.T) {
	t.Run("zerolog", func(t *testing.T) { conformance(t, logger.NewZerologAdapter, "1000") })
	t.Run("slog", func(t *testing.T) { conformance(t, logger.NewSlogAdapter, "1000000000") })
}
