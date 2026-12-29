package openapitest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/server/api/routes/routetable"
)

const tenant = "00000000-0000-4000-0000-000000000000"

var callers = []identity.Identity{
	{ID: "user", TenantID: tenant, Role: authorizer.RoleOwner},
	{Admin: true, AdminID: "admin"},
	{DeviceUID: "device", TenantID: tenant},
	{APIKey: "key", APIKeyID: "key-id", TenantID: tenant, Role: authorizer.RoleOwner},
	{ID: "user", TenantID: tenant, Role: authorizer.RoleOwner, MCPGrantID: "grant"},
	{},
}

var errRecorded = errors.New("the request type is recorded, so nothing is bound")

type recorder struct {
	bound []reflect.Type
}

func (r *recorder) Bind(_ *echo.Context, target any) error {
	r.bound = append(r.bound, indirect(reflect.TypeOf(target)))

	return errRecorded
}

func boundTypes(ctx context.Context, router *echo.Echo, route echo.RouteInfo) []reflect.Type {
	binder := router.Binder

	defer func() { router.Binder = binder }()

	record := &recorder{}
	router.Binder = record

	for _, caller := range callers {
		serve(router, identitytest.As(requestFor(ctx, route), caller))

		if len(record.bound) > 0 {
			break
		}
	}

	return record.bound
}

func requestFor(ctx context.Context, route echo.RouteInfo) *http.Request {
	segments := strings.Split(route.Path, "/")
	for i, segment := range segments {
		switch {
		case segment == ":"+routetable.TenantParam:
			segments[i] = tenant
		case strings.HasPrefix(segment, ":"):
			segments[i] = "1"
		}
	}

	req := httptest.NewRequestWithContext(ctx, route.Method, strings.Join(segments, "/"), strings.NewReader("{}"))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)

	return req
}

func serve(router *echo.Echo, req *http.Request) {
	defer func() { _ = recover() }()

	router.ServeHTTP(httptest.NewRecorder(), req)
}
