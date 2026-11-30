// Package requestcommand formats evaluator requests for the clipboard.
package requestcommand

import (
	"encoding/json"
	"net/url"
	"strings"
)

const (
	GRPCURLTool = "grpcurl"
	CurlTool    = "curl"
	ToolField   = "copy_tool"
)

type Commands struct {
	GRPCURL string
	Curl    string
}

// GRPCURL formats a unary gRPC request as a shell-safe grpcurl command.
func GRPCURL(address, method string, payload any) string {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}

	return strings.Join([]string{
		GRPCURLTool,
		"  -insecure",
		"  -d " + quotePOSIXShellArg(string(encoded)),
		"  " + address,
		"  " + strings.TrimPrefix(method, "/"),
	}, " \\\n")
}

// CurlGet formats a GET to a Topaz HTTPS gateway.
func CurlGet(endpoint string, query url.Values) string {
	if encoded := query.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}

	return CurlTool + " --insecure --fail --path-as-is " + quotePOSIXShellArg(endpoint)
}

// CurlPost formats a JSON POST to a Topaz HTTPS gateway.
func CurlPost(endpoint string, payload any) string {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}

	return strings.Join([]string{
		CurlTool + " --insecure --fail",
		"  -H 'Content-Type: application/json'",
		"  --data " + quotePOSIXShellArg(string(encoded)),
		"  " + quotePOSIXShellArg(endpoint),
	}, " \\\n")
}

// Chain glues requests that must run in order.
func (c Commands) Chain(next Commands) Commands {
	const and = " && \\\n"

	return Commands{GRPCURL: c.GRPCURL + and + next.GRPCURL, Curl: c.Curl + and + next.Curl}
}

func quotePOSIXShellArg(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
