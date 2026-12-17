package rest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

// upstreamCompile is disgo v0.20.0's Endpoint.Compile, kept to check the
// fork's against.
func upstreamCompile(e *Endpoint, values discord.QueryValues, params ...any) *CompiledEndpoint {
	var majorParams []string
	path := e.Route
	for _, param := range params {
		start := strings.Index(path, "{")
		end := strings.Index(path, "}")
		if start == -1 || end == -1 {
			break
		}
		paramName := path[start+1 : end]
		paramValue := fmt.Sprint(param)
		if strings.Contains(MajorParameters, paramName) {
			majorParams = append(majorParams, paramName+"="+paramValue)
		}
		path = path[:start] + paramValue + path[end+1:]
	}
	query := values.Encode()
	if query != "" {
		query = "?" + query
	}
	return &CompiledEndpoint{Endpoint: e, URL: path + query, MajorParams: strings.Join(majorParams, ":")}
}

func TestCompileMatchesUpstream(t *testing.T) {
	type myString string
	cases := []struct {
		e      *Endpoint
		values discord.QueryValues
		params []any
	}{
		{CreateMessage, nil, []any{snowflake.ID(123)}},
		{GetMessages, discord.QueryValues{"limit": 50, "before": snowflake.ID(9)}, []any{snowflake.ID(4)}},
		{AddMemberRole, nil, []any{snowflake.ID(1), snowflake.ID(2), snowflake.ID(3)}},
		{CreateInteractionResponse, discord.QueryValues{"with_response": true}, []any{snowflake.ID(77), "tok-en"}},
		{UpdateInteractionResponse, nil, []any{snowflake.ID(5), "token", myString("x")}},
		{GetGateway, nil, nil},
		{AddMemberRole, nil, []any{1, int64(2), uint64(3)}},
		{AddMemberRole, nil, []any{snowflake.ID(1)}}, // fewer params than placeholders
		{GetGateway, nil, []any{snowflake.ID(1)}},    // more
	}
	for _, c := range cases {
		got, want := c.e.Compile(c.values, c.params...), upstreamCompile(c.e, c.values, c.params...)
		if got.URL != want.URL || got.MajorParams != want.MajorParams || got.Endpoint != want.Endpoint {
			t.Errorf("%s %s: got %q %q, want %q %q", c.e.Method, c.e.Route, got.URL, got.MajorParams, want.URL, want.MajorParams)
		}
		l := &rateLimiterImpl{}
		hand := *want // as if built by hand: no cached key
		if l.getRouteHash(got) != l.getRouteHash(&hand) {
			t.Errorf("%s: route key %q, want %q", c.e.Route, l.getRouteHash(got), l.getRouteHash(&hand))
		}
	}
}

func BenchmarkCompile(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = CreateMessage.Compile(nil, snowflake.ID(1234567890123456789))
	}
}

func BenchmarkCompileUpstream(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = upstreamCompile(CreateMessage, nil, snowflake.ID(1234567890123456789))
	}
}
