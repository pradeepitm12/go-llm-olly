package observability

import (
	"context"
	"fmt"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// multiExporter forwards spans to multiple exporters simultaneously
// This allows sending traces to both SigNoz and Langfuse via OpenTelemetry
type multiExporter struct {
	exporters []sdktrace.SpanExporter
}

// newMultiExporter creates a new multi-exporter that forwards spans to all provided exporters
func newMultiExporter(exporters ...sdktrace.SpanExporter) sdktrace.SpanExporter {
	// Filter out nil exporters
	var validExporters []sdktrace.SpanExporter
	for _, exp := range exporters {
		if exp != nil {
			validExporters = append(validExporters, exp)
		}
	}
	return &multiExporter{exporters: validExporters}
}

// ExportSpans exports spans to all configured exporters
func (m *multiExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	if len(m.exporters) == 0 {
		return nil
	}

	var errs []error
	for i, exporter := range m.exporters {
		if err := exporter.ExportSpans(ctx, spans); err != nil {
			// Log error but continue with other exporters
			errs = append(errs, fmt.Errorf("exporter[%d] error: %w", i, err))
		}
	}

	// Return error only if all exporters failed
	if len(errs) == len(m.exporters) {
		return fmt.Errorf("all exporters failed: %v", errs)
	}

	// Log warnings for partial failures
	if len(errs) > 0 {
		fmt.Printf("[WARNING] Some exporters failed: %v\n", errs)
	}

	return nil
}

// Shutdown shuts down all exporters
func (m *multiExporter) Shutdown(ctx context.Context) error {
	var errs []error
	for i, exporter := range m.exporters {
		if err := exporter.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("exporter[%d] shutdown error: %w", i, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("multi-exporter shutdown errors: %v", errs)
	}

	return nil
}

