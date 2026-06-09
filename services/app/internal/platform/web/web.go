// Package web is the JSON boundary for REST handlers: request decoding with
// validation, response writing, and the single place application errors are
// translated into HTTP statuses and fingerprint-logged.
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/developernajib/lynk-rest/services/app/internal/platform/apperror"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/logger"
)

// validate is built once; struct tags compile lazily and cache.
var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Error keys use the json field name, not the Go field name.
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return field.Name
		}
		return name
	})
	return v
}

// ValidationError carries per-field messages, rendered as the Laravel-style
// 422 envelope so frontend form handling stays familiar.
type ValidationError struct {
	Fields map[string][]string
}

// Error implements the error interface.
func (e *ValidationError) Error() string { return "validation failed" }

// Decode reads the JSON body into T and validates its struct tags. The body
// size is already bounded by the edge middleware.
func Decode[T any](r *http.Request) (T, error) {
	var payload T

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		return payload, apperror.Wrap(err, apperror.KindInvalidInput, "invalid_json", "request body is not valid JSON")
	}

	if err := validate.Struct(payload); err != nil {
		var fieldErrors validator.ValidationErrors
		if errors.As(err, &fieldErrors) {
			fields := make(map[string][]string, len(fieldErrors))
			for _, fe := range fieldErrors {
				fields[fe.Field()] = append(fields[fe.Field()], ruleMessage(fe))
			}
			return payload, &ValidationError{Fields: fields}
		}
		return payload, apperror.Wrap(err, apperror.KindInvalidInput, "invalid_input", "request validation failed")
	}
	return payload, nil
}

// ruleMessage renders one human-readable message per failed rule.
func ruleMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "this field is required"
	case "email":
		return "must be a valid email address"
	case "min":
		return fmt.Sprintf("must be at least %s characters", fe.Param())
	case "max":
		return fmt.Sprintf("must be at most %s characters", fe.Param())
	case "gte":
		return fmt.Sprintf("must be at least %s", fe.Param())
	case "lte":
		return fmt.Sprintf("must be at most %s", fe.Param())
	case "len":
		return fmt.Sprintf("must be exactly %s characters", fe.Param())
	case "oneof":
		return fmt.Sprintf("must be one of: %s", fe.Param())
	default:
		return "is invalid"
	}
}

// Respond writes a JSON response.
func Respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// RespondError maps an error onto the wire: 422 with a field map for
// validation, the apperror kind's status with a safe envelope for
// application errors (fingerprint-logged once, here), and a generic 500 for
// anything unclassified.
func RespondError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *ValidationError
	if errors.As(err, &ve) {
		Respond(w, http.StatusUnprocessableEntity, map[string]any{
			"message": "validation failed",
			"errors":  ve.Fields,
		})
		return
	}

	if appErr, ok := apperror.As(err); ok {
		// Same error class, same fingerprint: log-store grouping without an
		// external error tracker.
		reqLogger := logger.FromContext(r.Context())
		reqLogger.Error().
			Err(err).
			Str("error.kind", appErr.Kind.String()).
			Str("error.code", appErr.Code).
			Str("error.fingerprint", appErr.Fingerprint()).
			Msg("application error")

		Respond(w, statusFor(appErr.Kind), map[string]any{
			"error": map[string]string{"code": appErr.Code, "message": appErr.Message},
		})
		return
	}

	reqLogger := logger.FromContext(r.Context())
	reqLogger.Error().Err(err).Msg("unexpected error")
	Respond(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]string{"code": "internal", "message": "internal server error"},
	})
}

func statusFor(kind apperror.Kind) int {
	switch kind {
	case apperror.KindInvalidInput:
		return http.StatusBadRequest
	case apperror.KindNotFound:
		return http.StatusNotFound
	case apperror.KindAlreadyExists, apperror.KindConflict:
		return http.StatusConflict
	case apperror.KindUnauthenticated:
		return http.StatusUnauthorized
	case apperror.KindPermissionDenied:
		return http.StatusForbidden
	case apperror.KindRateLimited:
		return http.StatusTooManyRequests
	case apperror.KindUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// PathID parses a {name} path value as a positive integer id.
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.New(apperror.KindInvalidInput, "invalid_id", "invalid "+name)
	}
	return id, nil
}
