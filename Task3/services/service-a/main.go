package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"

	"github.com/labstack/echo/v4"

	"go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	oteltrace "go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("order-server")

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
	r.Use(otelecho.Middleware("order"))
	r.GET("/order", func(c echo.Context) error {
		id := fmt.Sprintf("%d", rand.Int63n(9999))
		price := getPrice(c.Request().Context(), id)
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
			semconv.ServiceName("order"),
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
	ctx, span := tracer.Start(ctx, "order", oteltrace.WithAttributes(attribute.String("order_id", id)))
	defer span.End()
	span.AddEvent("Create order request")
	span.AddEvent("Requesting price from request-service")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://service-b:8080/price?order_id=%s", id), nil)
	if err != nil {
		return "unknown"
	}

	httpclient := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}
	resp, err := httpclient.Do(req)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "unknown"
	}

	span.AddEvent("Received price from request-service")
	return string(body)
}
