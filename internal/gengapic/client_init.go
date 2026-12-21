// Copyright 2018 Google LLC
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

package gengapic

import (
	"fmt"
	"strings"

	"github.com/googleapis/gapic-generator-go/internal/pbinfo"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

const (
	googleDefaultUniverse     = "googleapis.com"
	universeDomainPlaceholder = "UNIVERSE_DOMAIN"
)

func (g *generator) clientHook(servName string) {
	p := g.printf

	p("var new%sClientHook clientHook", servName)
	p("")
}

func (g *generator) clientOptions(serv *descriptorpb.ServiceDescriptorProto, clientName, optsName string) error {
	p := g.printf

	// CallOptions struct
	{
		methods := g.getMethods(serv)

		p("// %[1]sCallOptions contains the retry settings for each method of %[1]sClient.", optsName)
		p("type %sCallOptions struct {", optsName)
		for _, m := range methods {
			p("%s []gax.CallOption", m.GetName())
		}
		p("}")
		p("")

		g.imports[pbinfo.ImportSpec{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}] = true
	}

	for _, v := range g.cfg.transports {
		switch v {
		case grpc:
			if err := g.grpcClientOptions(serv, clientName); err != nil {
				return err
			}
			g.grpcCallOptions(serv, optsName)
		case rest:
			g.restCallOptions(serv, optsName)
		default:
			return fmt.Errorf("unexpected transport variant (supported variants are %q, %q): %d",
				v, grpc, rest)
		}
	}

	return nil
}

func (g *generator) internalClientIntfInit(serv *descriptorpb.ServiceDescriptorProto, servName string) error {
	p := g.printf

	p("// internal%sClient is an interface that defines the methods available from %s.", servName, g.apiName)
	p("type internal%sClient interface {", servName)
	p("Close() error")
	p("setGoogleClientInfo(...string)")
	p("Connection() *grpc.ClientConn")
	g.imports[pbinfo.ImportSpec{Path: "google.golang.org/grpc"}] = true

	// The mixin methods are for manipulating LROs, IAM, and Location.
	methods := g.getMethods(serv)

	if len(methods) > 0 {
		g.imports[pbinfo.ImportSpec{Path: "context"}] = true
		g.imports[pbinfo.ImportSpec{Path: "google.golang.org/api/option"}] = true
	}
	for _, m := range methods {

		inType := g.descInfo.Type[m.GetInputType()]
		inSpec, err := g.descInfo.ImportSpec(inType)
		if err != nil {
			return err
		}
		g.imports[inSpec] = true
		if m.GetOutputType() == emptyType {
			p("%s(context.Context, *%s.%s, ...gax.CallOption) error",
				g.methodName(m),
				inSpec.Name,
				inType.GetName())
			continue
		}

		if pf, _, err := g.getPagingFields(m); err != nil {
			return err
		} else if pf != nil {
			iter, err := g.iterTypeOf(pf)
			if err != nil {
				return err
			}
			p("%s(context.Context, *%s.%s, ...gax.CallOption) *%s",
				g.methodName(m),
				inSpec.Name,
				inType.GetName(),
				iter.iterTypeName)
			continue
		}

		switch {
		case g.isLRO(m):
			// Unary call where the return type is a wrapper of
			// longrunning.Operation and more precise types
			lroType := lroTypeName(m)
			p("%s(context.Context, *%s.%s, ...gax.CallOption) (*%s, error)",
				g.methodName(m), inSpec.Name, inType.GetName(), lroType)
			builderName := lroType
			if g.isMethodInternal(m) {
				builderName = lowerFirst(lroType)
			}
			p("%[1]s(name string) *%[2]s", builderName, lroType)

		case m.GetClientStreaming():
			// Handles both client-streaming and bidi-streaming
			p("%s(context.Context, ...gax.CallOption) (%s.%s_%sClient, error)",
				g.methodName(m), inSpec.Name, serv.GetName(), m.GetName())
		case m.GetServerStreaming():
			// Handles _just_ server streaming
			p("%s(context.Context, *%s.%s, ...gax.CallOption) (%s.%s_%sClient, error)",
				g.methodName(m), inSpec.Name, inType.GetName(), inSpec.Name, serv.GetName(), m.GetName())
		default:
			retTyp, err := g.returnType(m)
			if err != nil {
				return err
			}
			if !g.isCustomOp(m, getHTTPInfo(m)) {
				if outSpec, err := g.descInfo.ImportSpec(g.descInfo.Type[m.GetOutputType()]); err == nil {
					g.imports[outSpec] = true
				}
			}

			p("%s(context.Context, *%s.%s, ...gax.CallOption) (%s, error)",
				g.methodName(m), inSpec.Name, inType.GetName(), retTyp)
		}
	}
	p("}")
	p("")

	return nil
}

// serviceDoc is a helper function similar to methodDoc that includes a deprecation notice for deprecated services.
func (g *generator) serviceDoc(serv *descriptorpb.ServiceDescriptorProto, includeAPIVersion bool) {
	com := g.comments[serv]

	// If there's no comment and the service is not deprecated, return.
	if com == "" && !serv.GetOptions().GetDeprecated() {
		return
	}

	servName := serv.GetName()
	if override := g.getServiceNameOverride(serv); override != "" {
		servName = override
	}

	// If the service is marked as deprecated and there is no comment, then add default deprecation comment.
	// If the service has a comment but it does not include a deprecation notice, then append a default deprecation notice.
	// If the service includes a deprecation notice at the beginning of the comment, prepend a comment stating the service is deprecated and use the included deprecation notice.
	if serv.GetOptions().GetDeprecated() {
		if com == "" {
			com = fmt.Sprintf("\n%s is deprecated.\n\nDeprecated: %[1]s may be removed in a future version.", servName)
		} else if strings.HasPrefix(com, "Deprecated:") {
			com = fmt.Sprintf("\n%s is deprecated.\n\n%s", servName, com)
		} else if !containsDeprecated(com) {
			com = fmt.Sprintf("%s\n\nDeprecated: %s may be removed in a future version.", com, servName)
		}
	}
	com = strings.TrimSpace(com)

	// Prepend new line break before existing service comments.
	g.printf("//")
	g.comment(com)

	apiVersion := proto.GetExtension(serv.Options, annotations.E_ApiVersion).(string)
	if apiVersion != "" && includeAPIVersion {
		g.printf("//")
		g.comment(fmt.Sprintf("This client uses %s version %s.", serv.GetName(), apiVersion))
	}
}

func (g *generator) clientInit(serv *descriptorpb.ServiceDescriptorProto, clientName, optsName string, hasRPCForLRO bool) {
	p := g.printf

	// client struct
	p("// %sClient is a client for interacting with %s.", clientName, g.apiName)
	p("// Methods, except Close, may be called concurrently. However, fields must not be modified concurrently with method calls.")
	g.serviceDoc(serv, true) // include API version docs
	p("type %sClient struct {", clientName)

	// Fields
	p("// The internal transport-dependent client.")
	p("internalClient internal%sClient", clientName)
	p("")
	p("// The call options for this service.")
	p("CallOptions *%sCallOptions", optsName)
	p("")

	// Need to keep for back compat
	if hasRPCForLRO {
		p("// LROClient is used internally to handle long-running operations.")
		p("// It is exposed so that its CallOptions can be modified if required.")
		p("// Users should not Close this client.")
		p("LROClient *lroauto.OperationsClient")
		p("")
		g.imports[pbinfo.ImportSpec{Name: "lroauto", Path: "cloud.google.com/go/longrunning/autogen"}] = true
	}

	p("}")
	p("")
	p("// Wrapper methods routed to the internal client.")
	p("")
	p("// Close closes the connection to the API service. **Always** call Close() when")
	p("// the client is no longer required.")
	p("func (c *%sClient) Close() error {", clientName)
	p("  return c.internalClient.Close()")
	p("}")
	p("")
	p("// setGoogleClientInfo sets the name and version of the application in")
	p("// the `x-goog-api-client` header passed on each request. Intended for")
	p("// use by Google-written clients.")
	p("func (c *%sClient) setGoogleClientInfo(keyval ...string) {", clientName)
	p("  c.internalClient.setGoogleClientInfo(keyval...)")
	p("}")
	if g.featureEnabled(ExportSetGoogleClientInfoFeature) {
		p("")
		p("// SetGoogleClientInfo sets the name and version of the application in")
		p("// the `x-goog-api-client` header passed on each request. Intended for")
		p("// use by Google-written clients.")
		p("//")
		p("// SetGoogleClientInfo is not concurrency-safe and should only be invoked")
		p("// sequentially before concurrent operations begin.")
		p("func (c *%sClient) SetGoogleClientInfo(keyval ...string) {", clientName)
		p("  c.setGoogleClientInfo(keyval...)")
		p("}")
	}
	p("")
	p("// Connection returns a connection to the API service.")
	p("//")
	p("// Deprecated: Connections are now pooled so this method does not always")
	p("// return the same resource.")
	p("func (c *%sClient) Connection() *grpc.ClientConn {", clientName)
	p("  return c.internalClient.Connection()")
	p("}")
	p("")
	methods := g.getMethods(serv)
	for _, m := range methods {
		g.genClientWrapperMethod(m, serv, clientName)
	}
}

func (g *generator) genClientWrapperMethod(m *descriptorpb.MethodDescriptorProto, serv *descriptorpb.ServiceDescriptorProto, servName string) error {
	methodName := g.methodName(m)
	p := g.printf

	// This cannot be servName since that is a shortened version and the
	// addSnippetsMetadataResult function expects the full service name.
	snippetServiceName := serv.GetName()
	if override := g.getServiceNameOverride(serv); override != "" {
		snippetServiceName = override
	}
	clientTypeName := fmt.Sprintf("%sClient", servName)
	inType := g.descInfo.Type[m.GetInputType()]
	inSpec, err := g.descInfo.ImportSpec(inType)
	if err != nil {
		return err
	}

	// Generate method documentation just before any method is generated.
	g.methodDoc(m, serv)

	if m.GetOutputType() == emptyType {
		reqTyp := fmt.Sprintf("%s.%s", inSpec.Name, inType.GetName())
		p("func (c *%s) %s(ctx context.Context, req *%s, opts ...gax.CallOption) error {",
			clientTypeName, methodName, reqTyp)
		p("    return c.internalClient.%s(ctx, req, opts...)", methodName)
		p("}")
		p("")

		g.addSnippetsMetadataParams(m, snippetServiceName, reqTyp)
		return nil
	}

	if g.isLRO(m) {
		reqTyp := fmt.Sprintf("%s.%s", inSpec.Name, inType.GetName())
		lroType := lroTypeName(m)
		p("func (c *%s) %s(ctx context.Context, req *%s, opts ...gax.CallOption) (*%s, error) {",
			clientTypeName, methodName, reqTyp, lroType)
		p("    return c.internalClient.%s(ctx, req, opts...)", methodName)
		p("}")
		p("")
		p("// %s returns a new %[1]s from a given name.", lroType)
		p("// The name must be that of a previously created %s, possibly from a different process.", lroType)
		builderName := lroType
		if g.isMethodInternal(m) {
			builderName = lowerFirst(lroType)
		}
		p("func (c *%s) %s(name string) *%s {", clientTypeName, builderName, lroType)
		p("  return c.internalClient.%s(name)", builderName)
		p("}")
		p("")

		g.addSnippetsMetadataParams(m, snippetServiceName, reqTyp)
		g.addSnippetsMetadataResult(m, snippetServiceName, lroType)
		return nil
	}

	if pf, _, err := g.getPagingFields(m); err != nil {
		return err
	} else if pf != nil {
		reqTyp := fmt.Sprintf("%s.%s", inSpec.Name, inType.GetName())
		iter, err := g.iterTypeOf(pf)
		if err != nil {
			return err
		}
		p("func (c *%s) %s(ctx context.Context, req *%s, opts ...gax.CallOption) *%s {",
			clientTypeName, methodName, reqTyp, iter.iterTypeName)
		p("    return c.internalClient.%s(ctx, req, opts...)", methodName)
		p("}")
		p("")

		g.addSnippetsMetadataParams(m, snippetServiceName, reqTyp)
		g.addSnippetsMetadataResult(m, snippetServiceName, iter.iterTypeName)
		return nil
	}

	switch {
	case m.GetClientStreaming():
		servSpec, err := g.descInfo.ImportSpec(serv)
		if err != nil {
			return err
		}

		retTyp := fmt.Sprintf("%s.%s_%sClient", servSpec.Name, serv.GetName(), m.GetName())
		p("func (c *%s) %s(ctx context.Context, opts ...gax.CallOption) (%s, error) {",
			clientTypeName, methodName, retTyp)
		p("    return c.internalClient.%s(ctx, opts...)", methodName)
		p("}")
		p("")

		g.addSnippetsMetadataParams(m, snippetServiceName, "")
		g.addSnippetsMetadataResult(m, snippetServiceName, retTyp)
		return nil
	case m.GetServerStreaming():
		servSpec, err := g.descInfo.ImportSpec(serv)
		if err != nil {
			return err
		}

		reqTyp := fmt.Sprintf("%s.%s", inSpec.Name, inType.GetName())
		retTyp := fmt.Sprintf("%s.%s_%sClient", servSpec.Name, serv.GetName(), m.GetName())
		p("func (c *%s) %s(ctx context.Context, req *%s, opts ...gax.CallOption) (%s, error) {",
			clientTypeName, methodName, reqTyp, retTyp)
		p("    return c.internalClient.%s(ctx, req, opts...)", methodName)
		p("}")
		p("")

		g.addSnippetsMetadataParams(m, snippetServiceName, reqTyp)
		g.addSnippetsMetadataResult(m, snippetServiceName, retTyp)
		return nil
	default:
		reqTyp := fmt.Sprintf("%s.%s", inSpec.Name, inType.GetName())
		retTyp, err := g.returnType(m)
		if err != nil {
			return err
		}

		p("func (c *%s) %s(ctx context.Context, req *%s, opts ...gax.CallOption) (%s, error) {",
			clientTypeName, methodName, reqTyp, retTyp)
		p("    return c.internalClient.%s(ctx, req, opts...)", methodName)
		p("}")
		p("")

		g.addSnippetsMetadataParams(m, snippetServiceName, reqTyp)
		g.addSnippetsMetadataResult(m, snippetServiceName, retTyp)
		return nil
	}

}

func (g *generator) makeClients(serv *descriptorpb.ServiceDescriptorProto, clientName, optsName string) error {
	var hasLRO bool
	for _, m := range g.getMethods(serv) {
		if g.isLRO(m) {
			hasLRO = true
			break
		}
	}

	imp, err := g.descInfo.ImportSpec(serv)
	if err != nil {
		return err
	}

	g.addMetadataServiceEntry(serv.GetName(), apiVersion(serv))

	err = g.internalClientIntfInit(serv, clientName)
	if err != nil {
		return err
	}
	g.clientInit(serv, clientName, optsName, hasLRO)

	for _, v := range g.cfg.transports {
		switch v {
		case grpc:
			g.grpcClientInit(serv, clientName, optsName, imp, hasLRO)
		case rest:
			g.restClientInit(serv, clientName, optsName, hasLRO)
		default:
			return fmt.Errorf("unexpected transport variant (supported variants are %q, %q): %d",
				v, grpc, rest)
		}
	}

	return nil
}

// generateDefaultEndpointTemplate returns the default endpoint with the
// Google Default Universe (googleapis.com) replaced with the placeholder
// UNIVERSE_DOMAIN for universe domain substitution.
//
// We need to apply the following type of transformation:
// 1. pubsub.googleapis.com to pubsub.UNIVERSE_DOMAIN
// 2. pubsub.sandbox.googleapis.com to pubsub.sandbox.UNIVERSE_DOMAIN
//
// This function is needed because the default endpoint template is currently
// not part of the service proto. In the future, we should update the
// service proto to include a new "google.api.default_endpoint_template" option.
func generateDefaultEndpointTemplate(defaultEndpoint string) string {
	return strings.Replace(defaultEndpoint, googleDefaultUniverse, universeDomainPlaceholder, 1)
}

// generateDefaultMTLSEndpoint attempts to derive the mTLS version of the
// defaultEndpoint via regex, and returns defaultEndpoint if unsuccessful.
//
// We need to applying the following 2 transformations:
// 1. pubsub.googleapis.com to pubsub.mtls.googleapis.com
// 2. pubsub.sandbox.googleapis.com to pubsub.mtls.sandbox.googleapis.com
//
// This function is needed because the default mTLS endpoint is currently
// not part of the service proto. In the future, we should update the
// service proto to include a new "google.api.default_mtls_host" option.
func generateDefaultMTLSEndpoint(defaultEndpoint string) string {
	var domains = []string{
		".sandbox.googleapis.com", // must come first because .googleapis.com is a substring
		".googleapis.com",
	}
	for _, domain := range domains {
		if strings.Contains(defaultEndpoint, domain) {
			return strings.Replace(defaultEndpoint, domain, ".mtls"+domain, -1)
		}
	}
	return defaultEndpoint
}

// generateDefaultAudience transforms a host into a an audience that can be used
// as the `aud` claim in a JWT.
func generateDefaultAudience(host string) string {
	aud := host
	// Add a scheme if not present.
	if !strings.Contains(aud, "://") {
		aud = "https://" + aud
	}
	// Remove port, and everything after, if present.
	if strings.Count(aud, ":") > 1 {
		firstIndex := strings.Index(aud, ":")
		secondIndex := strings.Index(aud[firstIndex+1:], ":") + firstIndex + 1
		aud = aud[:secondIndex]
	}
	// Add trailing slash if not present.
	if !strings.HasSuffix(aud, "/") {
		aud = aud + "/"
	}
	return aud
}
