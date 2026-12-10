package openapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/sirupsen/logrus"
)

// ErrNoOperations is returned by NewOpenAPIValidator when the schema declares no operation.
var ErrNoOperations = errors.New("OpenAPI schema declares no operations")

// OpenAPIValidator validates HTTP responses against OpenAPI specification
type OpenAPIValidator struct {
	router       routers.Router
	enabledPaths map[string]bool
	mu           sync.RWMutex
	logger       *logrus.Entry
}

// ValidationOutcome is what checking one response against the schema concluded.
type ValidationOutcome string

const (
	// OutcomePassed means the response's status and declared headers matched its route, and its
	// body matched the schema the route declares, or was empty where the route declares none.
	OutcomePassed ValidationOutcome = "passed"
	// OutcomeFailed means the route does not declare the response's status or Content-Type, a
	// declared header failed validation, the body did not match the schema its route declares, or
	// the declared response is a reference the loader left unresolved.
	OutcomeFailed ValidationOutcome = "failed"
	// OutcomeUndeclared means no route in the schema matches the request.
	OutcomeUndeclared ValidationOutcome = "undeclared"
	// OutcomeSkipped means the response, or its body, was not checked: its path was outside the
	// configured EnabledPaths, kin-openapi does not check it (a HEAD request, a 301, 304, 307 or
	// 308, or an operation with no responses), or it has a body its route declares no schema for.
	// ValidationResult.Reason says which.
	OutcomeSkipped ValidationOutcome = "skipped"
)

// ValidationResult contains the result of response validation. Reason is set only when the
// outcome is OutcomeSkipped.
type ValidationResult struct {
	Outcome    ValidationOutcome
	Error      string
	Reason     string
	Path       string
	Method     string
	StatusCode int
}

// OpenAPIValidatorConfig holds configuration for the validator
type OpenAPIValidatorConfig struct {
	// SchemaPath is the URL the schema is loaded from. NewOpenAPIValidator fails when it is nil.
	SchemaPath *url.URL
	// EnabledPaths are the paths that should be validated (nil = all paths)
	EnabledPaths []string
	// Logger for validation messages
	Logger *logrus.Entry
}

// NewOpenAPIValidator loads the schema at config.SchemaPath and returns a validator over it. It
// returns an error when config.SchemaPath is nil (a nil config counts as one), or when the schema
// does not load, cannot be made strict, does not validate, or does not build a router. It returns
// ErrNoOperations when the schema validates but declares no operation.
func NewOpenAPIValidator(ctx context.Context, config *OpenAPIValidatorConfig) (*OpenAPIValidator, error) {
	if config == nil {
		config = &OpenAPIValidatorConfig{}
	}

	if config.Logger == nil {
		config.Logger = logrus.NewEntry(logrus.StandardLogger())
	}

	validator := &OpenAPIValidator{
		enabledPaths: make(map[string]bool),
		logger:       config.Logger,
	}

	if config.SchemaPath == nil {
		return nil, errors.New("OpenAPI schema path is not defined")
	}

	loader := &openapi3.Loader{
		Context:               ctx,
		IsExternalRefsAllowed: true,
	}

	doc, err := loader.LoadFromURI(config.SchemaPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load OpenAPI schema: %w", err)
	}

	if err := rejectUndeclaredProperties(doc); err != nil {
		return nil, fmt.Errorf("failed to make the OpenAPI schema strict: %w", err)
	}

	if err := doc.Validate(ctx); err != nil {
		return nil, fmt.Errorf("invalid OpenAPI schema: %w", err)
	}

	operations := countOperations(doc)
	if operations == 0 {
		return nil, ErrNoOperations
	}

	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("failed to create OpenAPI router: %w", err)
	}

	validator.router = router

	if len(config.EnabledPaths) > 0 {
		for _, path := range config.EnabledPaths {
			validator.enabledPaths[path] = true
		}
	}

	config.Logger.WithField("operations", operations).Info("OpenAPI response validator initialized successfully")

	return validator, nil
}

func countOperations(doc *openapi3.T) int {
	count := 0
	for _, item := range doc.Paths.Map() {
		count += len(item.Operations())
	}

	return count
}

func uncheckedReason(r *http.Request, status int, operation *openapi3.Operation) string {
	switch {
	case r.Method == http.MethodHead:
		return "kin-openapi does not check HEAD responses"
	case status == http.StatusMovedPermanently, status == http.StatusNotModified,
		status == http.StatusTemporaryRedirect, status == http.StatusPermanentRedirect:
		return fmt.Sprintf("kin-openapi does not check %d responses", status)
	case operation.Responses.Len() == 0:
		return "the operation declares no responses"
	default:
		return ""
	}
}

func rejectUndeclaredProperties(doc *openapi3.T) error {
	composed := make(map[*openapi3.Schema]struct{})

	if err := doc.WalkSchemas(func(_ string, ref *openapi3.SchemaRef) error {
		for _, members := range []openapi3.SchemaRefs{ref.Value.AllOf, ref.Value.OneOf, ref.Value.AnyOf} {
			if len(members) < 2 {
				continue
			}

			for _, member := range members {
				detached := *member.Value
				member.Value = &detached
				composed[member.Value] = struct{}{}
			}
		}

		return nil
	}); err != nil {
		return err
	}

	return doc.WalkSchemas(func(_ string, ref *openapi3.SchemaRef) error {
		if _, ok := composed[ref.Value]; ok || !closable(ref.Value) {
			return nil
		}

		ref.Value.WithoutAdditionalProperties()

		return nil
	})
}

func closable(schema *openapi3.Schema) bool {
	return len(schema.Properties) > 0 &&
		len(schema.AllOf) == 0 && len(schema.OneOf) == 0 && len(schema.AnyOf) == 0 &&
		schema.AdditionalProperties.Has == nil && schema.AdditionalProperties.Schema == nil
}

// ValidateResponse validates an HTTP response against the OpenAPI schema. The result is
// OutcomeSkipped for a path outside the enabled paths, OutcomeUndeclared when no operation matches
// the request, and OutcomeFailed when the operation does not declare the response's status or
// Content-Type, a declared header fails validation, the body does not match the schema, or the
// declared response is a reference the loader left unresolved. It is also OutcomeSkipped, with a
// Reason, for a HEAD request, a 301, 304, 307 or 308, and an operation that declares no responses,
// because kin-openapi validates none of them, and for a non-empty body whose status declares no
// content or whose media type declares no schema, because kin-openapi does not read that body. It
// is OutcomePassed only when the status, the declared headers and any body were checked.
func (v *OpenAPIValidator) ValidateResponse(r *http.Request, response *http.Response, responseBody []byte) *ValidationResult {
	result := &ValidationResult{
		Outcome:    OutcomePassed,
		Path:       r.URL.Path,
		Method:     r.Method,
		StatusCode: response.StatusCode,
	}

	v.mu.RLock()
	defer v.mu.RUnlock()

	if len(v.enabledPaths) > 0 && !v.enabledPaths[r.URL.Path] {
		result.Outcome = OutcomeSkipped
		result.Reason = "the path is outside the enabled paths"

		return result
	}

	route, pathParams, err := v.router.FindRoute(r)
	if err != nil {
		result.Outcome = OutcomeUndeclared
		result.Error = err.Error()

		return result
	}

	if reason := uncheckedReason(r, response.StatusCode, route.Operation); reason != "" {
		result.Outcome = OutcomeSkipped
		result.Reason = reason

		return result
	}

	requestValidationInput := &openapi3filter.RequestValidationInput{
		Request:    r,
		PathParams: pathParams,
		Route:      route,
	}

	responseValidationInput := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: requestValidationInput,
		Status:                 response.StatusCode,
		Header:                 response.Header,
		Body:                   io.NopCloser(bytes.NewReader(responseBody)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}

	ctx := context.Background()

	if err := openapi3filter.ValidateResponse(ctx, responseValidationInput); err != nil {
		result.Outcome = OutcomeFailed
		result.Error = err.Error()

		return result
	}

	if reason := uncheckedBodyReason(route.Operation, response, responseBody); reason != "" {
		result.Outcome = OutcomeSkipped
		result.Reason = reason
	}

	return result
}

func uncheckedBodyReason(operation *openapi3.Operation, response *http.Response, body []byte) string {
	if len(body) == 0 {
		return ""
	}

	declared := operation.Responses.Status(response.StatusCode)
	if declared == nil {
		declared = operation.Responses.Default()
	}

	if declared == nil || declared.Value == nil {
		return ""
	}

	if len(declared.Value.Content) == 0 {
		return fmt.Sprintf("the route declares no content for status %d", response.StatusCode)
	}

	mediaType := response.Header.Get("Content-Type")
	if media := declared.Value.Content.Get(mediaType); media != nil && media.Schema == nil {
		return fmt.Sprintf("the route declares no schema for %q", mediaType)
	}

	return ""
}
