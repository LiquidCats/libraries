package logger_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/rs/zerolog"

	"github.com/LiquidCats/libraries/logger"
)

// build returns the adapter as the port. noinline: otherwise the compiler
// devirtualizes the calls and hides the variadic-slice escape real callers pay.
//
//go:noinline
func build[L logger.Logger](newL constructor[L], opts ...logger.Opt) logger.Logger {
	return newL(io.Discard, opts...)
}

func benchInfo[L logger.Logger](b *testing.B, newL constructor[L], opts ...logger.Opt) {
	l := build(newL, opts...)
	b.ReportAllocs()
	for b.Loop() {
		l.Info("msg",
			logger.Str("s", "value"), logger.Int("i", 42), logger.Float64("f", 3.14),
			logger.Bool("b", true), logger.Dur("d", time.Second))
	}
}

func benchDisabled[L logger.Logger](b *testing.B, newL constructor[L]) {
	l := build(newL)
	b.ReportAllocs()
	for b.Loop() {
		l.Debug("msg", logger.Str("s", "value"), logger.Int("i", 42))
	}
}

func benchError[L logger.Logger](b *testing.B, newL constructor[L]) {
	l := build(newL)
	err := eris.Wrap(eris.New("boom"), "wrapped")
	b.ReportAllocs()
	for b.Loop() {
		l.Error("msg", logger.Err(err))
	}
}

func benchWith[L logger.Logger](b *testing.B, newL constructor[L]) {
	l := build(newL)
	b.ReportAllocs()
	for b.Loop() {
		_ = l.With(logger.Str("mod", "x"), logger.Int("n", 1))
	}
}

func benchParallel[L logger.Logger](b *testing.B, newL constructor[L]) {
	l := build(newL)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			l.Info("msg", logger.Str("s", "value"), logger.Int("i", 42), logger.Bool("b", true))
		}
	})
}

func BenchmarkInfo(b *testing.B) {
	b.Run("zerolog", func(b *testing.B) { benchInfo(b, logger.NewZerologAdapter, logger.WithTimestamp()) })
	b.Run("slog", func(b *testing.B) { benchInfo(b, logger.NewSlogAdapter, logger.WithTimestamp()) })
	b.Run("zerolog-caller", func(b *testing.B) { benchInfo(b, logger.NewZerologAdapter, logger.WithCaller()) })
	b.Run("slog-caller", func(b *testing.B) { benchInfo(b, logger.NewSlogAdapter, logger.WithCaller()) })
	b.Run("raw-zerolog", func(b *testing.B) {
		l := zerolog.New(io.Discard).With().Timestamp().Logger()
		b.ReportAllocs()
		for b.Loop() {
			l.Info().Str("s", "value").Int("i", 42).Float64("f", 3.14).Bool("b", true).Dur("d", time.Second).Msg("msg")
		}
	})
	b.Run("raw-slog", func(b *testing.B) {
		l := slog.New(slog.NewJSONHandler(io.Discard, nil)) //nolint:sloglint
		b.ReportAllocs()
		for b.Loop() {
			l.LogAttrs(b.Context(), slog.LevelInfo, "msg",
				slog.String("s", "value"), slog.Int("i", 42), slog.Float64("f", 3.14),
				slog.Bool("b", true), slog.Duration("d", time.Second))
		}
	})
}

func BenchmarkDisabled(b *testing.B) {
	b.Run("zerolog", func(b *testing.B) { benchDisabled(b, logger.NewZerologAdapter) })
	b.Run("slog", func(b *testing.B) { benchDisabled(b, logger.NewSlogAdapter) })
}

func BenchmarkError(b *testing.B) {
	b.Run("zerolog", func(b *testing.B) { benchError(b, logger.NewZerologAdapter) })
	b.Run("slog", func(b *testing.B) { benchError(b, logger.NewSlogAdapter) })
}

func BenchmarkWith(b *testing.B) {
	b.Run("zerolog", func(b *testing.B) { benchWith(b, logger.NewZerologAdapter) })
	b.Run("slog", func(b *testing.B) { benchWith(b, logger.NewSlogAdapter) })
}

func BenchmarkParallel(b *testing.B) {
	b.Run("zerolog", func(b *testing.B) { benchParallel(b, logger.NewZerologAdapter) })
	b.Run("slog", func(b *testing.B) { benchParallel(b, logger.NewSlogAdapter) })
}
