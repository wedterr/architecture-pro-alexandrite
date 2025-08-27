package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"

	"github.com/labstack/echo/v4"

	"go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
	oteltrace "go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("price-server")

func main() {
	tp, err := initTracer()
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()
	r := echo.New()
	r.Use(otelecho.Middleware("price"))

	r.GET("/price", func(c echo.Context) error {
		id := c.QueryParam("order_id")
		price := getPrice(c.Request().Context(), id)
		span := trace.SpanFromContext(c.Request().Context())
		defer span.End()

		span.AddEvent("Responding to api call")
		return c.JSON(http.StatusOK, struct {
			ID    string
			Price string
		}{
			ID:    id,
			Price: price,
		})
	})
	r.Logger.Fatal(r.Start(":8080"))
}

func initTracer() (*sdktrace.TracerProvider, error) {
	ctx := context.Background()
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpoint("simplest-collector:4318"), otlptracehttp.WithInsecure()) // Adjust endpoint as needed
	if err != nil {
		return nil, err
	}

	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName("price"),
			semconv.ServiceVersion("v0.0.1"),
		),
	)

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	tc := propagation.TraceContext{}
	otel.SetTextMapPropagator(tc)
	return tp, nil
}

func getPrice(ctx context.Context, id string) string {
	_, span := tracer.Start(ctx, "price", oteltrace.WithAttributes(attribute.String("order_id", id)))
	defer span.End()

	return fmt.Sprintf("%d", rand.Int63n(999999))
}
