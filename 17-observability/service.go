package observability

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const requestIDKey int = 0
const RequestIDHeader = "X-Request-ID"

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func getRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey).(string); ok {
		return id
	}
	return ""
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type ObservableService struct {
	log           *slog.Logger // better to use generic interface, but here we keep it like this
	pool          *pgxpool.Pool
	reg           *prometheus.Registry
	requests      *prometheus.CounterVec
	duration      *prometheus.HistogramVec
	tracer        trace.Tracer
	traceProvider *trace.TracerProvider
}

func NewObservableService(log *slog.Logger, pool *pgxpool.Pool) *ObservableService {

	s := &ObservableService{
		log:  log,
		pool: pool,
		reg:  prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total HTTP requests",
		}, []string{"route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_request_duration_seconds",
			Help: "HTTP request duration.",
		}, []string{"route", "status"}),
		tracer: otel.Tracer("observability"),
	}

	s.reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		s.requests,
		s.duration,
	)

	return s
}

func (s *ObservableService) tablesHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestLog := s.log.With(slog.String("RequestID", getRequestID(r.Context())))
		w.Header().Set("Content-Type", "application/json")
		query := r.URL.Query()

		if query.Has("error") {
			writeError(w, http.StatusBadRequest, "error")
			return
		}

		ctx, span := s.tracer.Start(r.Context(), "selectTableName")
		defer span.End()

		rows, err := s.pool.Query(ctx,
			`SELECT tablename
			FROM pg_catalog.pg_tables
			WHERE schemaname NOT IN ('pg_catalog', 'information_schema')`)
		if err != nil {
			requestLog.Error("could not query table names", slog.Any("error", err))
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		defer rows.Close()

		var tables []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				requestLog.Error("could not scan table name", slog.Any("error", err))
				writeError(w, http.StatusInternalServerError, "internal server error")
				return
			}
			tables = append(tables, name)
		}

		if err := rows.Err(); err != nil {
			requestLog.Error("could not read table rows", slog.Any("error", err))
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		span.End()

		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(tables); err != nil {
			requestLog.Error("could not write tables response", slog.Any("error", err))
		}
	})
}

func (s *ObservableService) requestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID, err := uuid.NewV7()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}

		id := requestID.String()
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		r = r.WithContext(ctx)
		w.Header().Set(RequestIDHeader, id)

		requestLog := s.log.With(slog.String("RequestID", id))
		requestLog.Debug("Request",
			slog.String("Method", r.Method),
			slog.String("URL", r.URL.RequestURI()),
		)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}

		status := strconv.Itoa(rec.status)
		elapsed := time.Since(start)

		s.requests.WithLabelValues(route, status).Inc()
		s.duration.WithLabelValues(route, status).Observe(elapsed.Seconds())
		requestLog.Debug("Request completed",
			slog.String("Route", route),
			slog.Int("Status", rec.status),
			slog.Duration("Duration", elapsed),
		)
	})
}

func (s *ObservableService) Routes() http.Handler {
	mux := http.NewServeMux()

	tablesRoute := "GET /tables"
	mux.Handle(tablesRoute, otelhttp.NewHandler(s.tablesHandler(), tablesRoute))
	metricsRoute := "GET /metrics"
	metricsHandler := promhttp.HandlerFor(s.reg, promhttp.HandlerOpts{})
	mux.Handle(metricsRoute, otelhttp.NewHandler(metricsHandler, metricsRoute))

	return s.requestMiddleware(mux)
}

func (s *ObservableService) Run(ctx context.Context, ln net.Listener) error {
	exp, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint("localhost:4318"),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		s.log.Error("cannot create otlp trace provider", slog.Any("error", err))
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName("observable-service"),
		),
	)
	if err != nil {
		s.log.Error("cannot create otlp trace provider", slog.Any("error", err))
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)

	srv := &http.Server{Handler: s.Routes()}
	g, runCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	g.Go(func() error {
		<-runCtx.Done()

		time.Sleep(time.Second)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second*10)
		defer cancel()

		err := tp.Shutdown(shutdownCtx)
		if err != nil {
			s.log.Error("error shutting down trace provider", slog.Any("error", err))
		}

		return srv.Shutdown(shutdownCtx)
	})

	return g.Wait()
}
