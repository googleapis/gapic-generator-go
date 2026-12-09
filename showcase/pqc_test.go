// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package showcase

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	showcase "github.com/googleapis/gapic-showcase/client"
	showcasepb "github.com/googleapis/gapic-showcase/server/genproto"
	gax "github.com/googleapis/gax-go/v2"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	htransport "google.golang.org/api/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
)

const (
	envShowcaseTLSEndpoint       = "SHOWCASE_TLS_ENDPOINT"
	envShowcaseTLSCACert         = "SHOWCASE_TLS_CA_CERT"
	envShowcaseMLKEM1024Endpoint = "SHOWCASE_TLS_MLKEM1024_ENDPOINT"
	envShowcaseMLKEM1024CACert   = "SHOWCASE_TLS_MLKEM1024_CA_CERT"
)

type headerCapturingRoundTripper struct {
	base http.RoundTripper

	mu      sync.Mutex
	headers http.Header
}

func (rt *headerCapturingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.base.RoundTrip(req)
	if err == nil && resp != nil {
		rt.mu.Lock()
		rt.headers = resp.Header.Clone()
		rt.mu.Unlock()
	}
	return resp, err
}

func (rt *headerCapturingRoundTripper) lastHeaders() http.Header {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.headers.Clone()
}

func containsGroup(csv, target string) bool {
	for _, g := range strings.Split(csv, ",") {
		if strings.TrimSpace(g) == target {
			return true
		}
	}
	return false
}

func loadShowcaseTLSConfig(t *testing.T, endpointEnv, caCertEnv string) (string, *x509.CertPool) {
	t.Helper()

	endpoint := os.Getenv(endpointEnv)
	caCertPath := os.Getenv(caCertEnv)
	if endpoint == "" && caCertPath == "" {
		t.Skipf("skipping TLS PQC test: %s and %s are not set", endpointEnv, caCertEnv)
	}
	if endpoint == "" || caCertPath == "" {
		t.Fatalf("incomplete TLS PQC test config: both %s (%q) and %s (%q) must be set", endpointEnv, endpoint, caCertEnv, caCertPath)
	}

	caPEM, err := os.ReadFile(caCertPath)
	if err != nil {
		t.Fatalf("failed to read CA cert %q: %v", caCertPath, err)
	}
	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(caPEM) {
		t.Fatalf("failed to parse CA cert PEM from %q", caCertPath)
	}
	return endpoint, certPool
}

func newShowcaseGRPCClient(t *testing.T, ctx context.Context, endpoint string, tlsCfg *tls.Config) *showcase.EchoClient {
	t.Helper()

	client, err := showcase.NewEchoClient(ctx,
		option.WithEndpoint(endpoint),
		option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "dummy-token"})),
		option.WithGRPCDialOption(grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg.Clone()))),
	)
	if err != nil {
		t.Fatalf("NewEchoClient() error = %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// newShowcaseRESTClient creates an authenticated HTTP/1.1-over-TLS REST client
// for gapic-showcase. Disabling HTTP/2 ALPN is required only for gapic-showcase's
// single-port cmux listener, which routes h2 traffic to the gRPC server.
func newShowcaseRESTClient(t *testing.T, ctx context.Context, endpoint string, tlsCfg *tls.Config) (*showcase.EchoClient, *headerCapturingRoundTripper) {
	t.Helper()

	base := &http.Transport{
		TLSClientConfig: tlsCfg.Clone(),
		// Force HTTP/1.1 over TLS so gapic-showcase's cmux routes to REST.
		TLSNextProto: make(map[string]func(authority string, c *tls.Conn) http.RoundTripper),
	}
	capturer := &headerCapturingRoundTripper{base: base}
	authedRT, err := htransport.NewTransport(ctx, capturer,
		option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "dummy-token"})),
	)
	if err != nil {
		base.CloseIdleConnections()
		t.Fatalf("htransport.NewTransport() error = %v", err)
	}
	t.Cleanup(base.CloseIdleConnections)

	client, err := showcase.NewEchoRESTClient(ctx,
		option.WithEndpoint("https://"+endpoint),
		option.WithHTTPClient(&http.Client{Transport: authedRT}),
	)
	if err != nil {
		t.Fatalf("NewEchoRESTClient() error = %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client, capturer
}

func assertPQCEcho(t *testing.T, endpoint string, tlsCfg *tls.Config, wantGroup, forbidGroup string) {
	t.Helper()

	t.Run("gRPC", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		client := newShowcaseGRPCClient(t, ctx, endpoint, tlsCfg)
		content := "pqc " + strings.ToLower(wantGroup) + " grpc"
		var header metadata.MD
		resp, err := client.Echo(ctx, &showcasepb.EchoRequest{
			Response: &showcasepb.EchoRequest_Content{Content: content},
		}, gax.WithGRPCOptions(grpc.Header(&header)))
		if err != nil {
			t.Fatalf("Echo() error = %v", err)
		}
		if got := resp.GetContent(); got != content {
			t.Errorf("Echo() content = %q, want %q", got, content)
		}

		groups := header.Get("x-showcase-tls-group")
		if len(groups) == 0 || groups[0] != wantGroup {
			t.Errorf("x-showcase-tls-group = %v, want [%s]", groups, wantGroup)
		}
		offered := header.Get("x-showcase-tls-client-supported-groups")
		if len(offered) == 0 || !containsGroup(offered[0], wantGroup) {
			t.Errorf("x-showcase-tls-client-supported-groups = %v, want group %s", offered, wantGroup)
		}
		if forbidGroup != "" && len(offered) > 0 && containsGroup(offered[0], forbidGroup) {
			t.Errorf("gRPC client unexpectedly offered %s: %v", forbidGroup, offered)
		}
	})

	t.Run("REST", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		client, capturer := newShowcaseRESTClient(t, ctx, endpoint, tlsCfg)
		content := "pqc " + strings.ToLower(wantGroup) + " rest"
		resp, err := client.Echo(ctx, &showcasepb.EchoRequest{
			Response: &showcasepb.EchoRequest_Content{Content: content},
		})
		if err != nil {
			t.Fatalf("Echo() error = %v", err)
		}
		if got := resp.GetContent(); got != content {
			t.Errorf("Echo() content = %q, want %q", got, content)
		}

		headers := capturer.lastHeaders()
		if got := headers.Get("x-showcase-tls-group"); got != wantGroup {
			t.Errorf("x-showcase-tls-group = %q, want %q", got, wantGroup)
		}
		offered := headers.Get("x-showcase-tls-client-supported-groups")
		if !containsGroup(offered, wantGroup) {
			t.Errorf("x-showcase-tls-client-supported-groups = %q, want group %s", offered, wantGroup)
		}
		if forbidGroup != "" && containsGroup(offered, forbidGroup) {
			t.Errorf("REST client unexpectedly offered %s: %q", forbidGroup, offered)
		}
	})
}

func TestPQC_DefaultX25519MLKEM768(t *testing.T) {
	endpoint, certPool := loadShowcaseTLSConfig(t, envShowcaseTLSEndpoint, envShowcaseTLSCACert)
	defer check(t)

	// Leave CurvePreferences nil to verify default Go TLS stack inheritance (X25519MLKEM768).
	defaultTLSCfg := &tls.Config{
		RootCAs: certPool,
	}
	assertPQCEcho(t, endpoint, defaultTLSCfg, "X25519MLKEM768", "MLKEM1024")
}

func TestPQC_OptInMLKEM1024(t *testing.T) {
	endpoint, certPool := loadShowcaseTLSConfig(t, envShowcaseMLKEM1024Endpoint, envShowcaseMLKEM1024CACert)
	defer check(t)

	// Go 1.27 crypto/tls keeps pure ML-KEM-1024 (0x0202) disabled by default
	// when CurvePreferences is nil, so applications must explicitly opt in via
	// tls.Config.CurvePreferences.
	mlkem1024TLSCfg := &tls.Config{
		RootCAs:          certPool,
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.MLKEM1024},
	}
	assertPQCEcho(t, endpoint, mlkem1024TLSCfg, "MLKEM1024", "")
}

func TestPQC_DefaultClientRejectedByMLKEM1024OnlyServer(t *testing.T) {
	endpoint, certPool := loadShowcaseTLSConfig(t, envShowcaseMLKEM1024Endpoint, envShowcaseMLKEM1024CACert)
	defer check(t)

	// Unconfigured default client does not offer ML-KEM-1024 (0x0202) and must
	// fail the TLS handshake against a server requiring --tls-groups 0x0202.
	defaultTLSCfg := &tls.Config{
		RootCAs: certPool,
	}

	t.Run("gRPC", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		client := newShowcaseGRPCClient(t, ctx, endpoint, defaultTLSCfg)
		_, err := client.Echo(ctx, &showcasepb.EchoRequest{
			Response: &showcasepb.EchoRequest_Content{Content: "should fail"},
		}, gax.WithRetry(nil))
		if err == nil {
			t.Fatal("Echo() unexpectedly succeeded with default client against ML-KEM-1024-only server")
		}
		if !strings.Contains(err.Error(), "tls: handshake failure") {
			t.Errorf("Echo() error = %v, want TLS handshake failure", err)
		}
		t.Logf("expected gRPC handshake failure: %v", err)
	})

	t.Run("REST", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		client, _ := newShowcaseRESTClient(t, ctx, endpoint, defaultTLSCfg)
		_, err := client.Echo(ctx, &showcasepb.EchoRequest{
			Response: &showcasepb.EchoRequest_Content{Content: "should fail"},
		}, gax.WithRetry(nil))
		if err == nil {
			t.Fatal("Echo() unexpectedly succeeded with default REST client against ML-KEM-1024-only server")
		}
		if !strings.Contains(err.Error(), "tls: handshake failure") {
			t.Errorf("Echo() error = %v, want TLS handshake failure", err)
		}
		t.Logf("expected REST handshake failure: %v", err)
	})
}
