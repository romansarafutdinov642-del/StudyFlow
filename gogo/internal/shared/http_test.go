package shared

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestErrorCodes(t *testing.T) {
	for _, test := range []struct {
		err  error
		http int
		grpc codes.Code
	}{
		{ErrInvalid, 400, codes.InvalidArgument},
		{ErrNotFound, 404, codes.NotFound},
		{ErrConflict, 409, codes.FailedPrecondition},
		{ErrUnavailable, 503, codes.Unavailable},
		{context.DeadlineExceeded, 503, codes.DeadlineExceeded},
		{errors.New("private database data"), 500, codes.Internal},
	} {
		w := httptest.NewRecorder()
		HTTPError(w, test.err)
		if w.Code != test.http || strings.Contains(w.Body.String(), "private database data") {
			t.Fatalf("%v: HTTP %d %s", test.err, w.Code, w.Body)
		}
		converted := GRPCError(test.err)
		if status.Code(converted) != test.grpc {
			t.Fatalf("%v: gRPC %v", test.err, converted)
		}
		if test.http < 500 && !errors.Is(FromGRPC(converted), test.err) {
			t.Fatalf("%v: получена другая ошибка gRPC", test.err)
		}
	}
}

func TestReadJSON(t *testing.T) {
	for _, test := range []struct {
		input string
		valid bool
	}{
		{`{"title":"Test"}`, true},
		{`{"unknown":5}`, false},
		{`{"title":"Test"}{}`, false},
		{`{"title":`, false},
		{`{"title":"` + strings.Repeat("x", 17*1024) + `"}`, false},
	} {
		var body struct{ Title string }
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.input))
		err := ReadJSON(httptest.NewRecorder(), request, &body)
		if (err == nil) != test.valid {
			t.Fatalf("JSON длиной %d: %v", len(test.input), err)
		}
	}
}

func TestSwaggerPreflight(t *testing.T) {
	origin := "http://localhost:8082"
	handler := AllowSwagger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), origin)
	for _, test := range []struct {
		method, origin, allowed string
		code                    int
	}{
		{http.MethodOptions, origin, origin, 204},
		{http.MethodGet, origin, origin, 200},
		{http.MethodGet, "http://elsewhere", "", 200},
	} {
		request := httptest.NewRequest(test.method, "/", nil)
		request.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request)
		if w.Code != test.code || w.Header().Get("Access-Control-Allow-Origin") != test.allowed {
			t.Fatalf("%s %s: %d %v", test.method, test.origin, w.Code, w.Header())
		}
	}
}
