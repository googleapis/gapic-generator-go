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
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	conf "github.com/googleapis/gapic-generator-go/internal/grpc_service_config"
	"github.com/googleapis/gapic-generator-go/internal/pbinfo"
	"github.com/googleapis/gapic-generator-go/internal/snippets"
	"github.com/googleapis/gapic-generator-go/internal/txtdiff"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/genproto/googleapis/api/serviceconfig"
	"google.golang.org/genproto/googleapis/cloud/extendedops"
	code "google.golang.org/genproto/googleapis/rpc/code"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/apipb"
	duration "google.golang.org/protobuf/types/known/durationpb"
	wrappers "google.golang.org/protobuf/types/known/wrapperspb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestClientHook(t *testing.T) {
	var g generator

	g.clientHook("Foo")
	got := g.pt.String()
	want := "var newFooClientHook clientHook\n\n"

	if diff := cmp.Diff(got, want); diff != "" {
		t.Errorf("clientHook() (-got,+want): %s", diff)
	}
}

func TestClientOpt(t *testing.T) {
	cpb := &conf.ServiceConfig{
		MethodConfig: []*conf.MethodConfig{
			{
				Name: []*conf.MethodConfig_Name{
					{
						Service: "bar.FooService",
						Method:  "Zip",
					},
				},
				Timeout:                 duration.New(10 * time.Second),
				MaxRequestMessageBytes:  &wrappers.UInt32Value{Value: 123456},
				MaxResponseMessageBytes: &wrappers.UInt32Value{Value: 123456},
				RetryOrHedgingPolicy: &conf.MethodConfig_RetryPolicy_{
					RetryPolicy: &conf.MethodConfig_RetryPolicy{
						InitialBackoff:    &duration.Duration{Nanos: 100000000},
						MaxBackoff:        &duration.Duration{Seconds: 60},
						BackoffMultiplier: 1.3,
						RetryableStatusCodes: []code.Code{
							code.Code_UNKNOWN,
							code.Code_UNAVAILABLE,
						},
					},
				},
			},
			{
				Name: []*conf.MethodConfig_Name{
					{
						Service: "bar.FooService",
					},
					{
						Service: "bar.ServHostPort",
					},
					{
						Service: "bar.ServIamOverride",
					},
				},
				Timeout:                 duration.New(5 * time.Second),
				MaxRequestMessageBytes:  &wrappers.UInt32Value{Value: 654321},
				MaxResponseMessageBytes: &wrappers.UInt32Value{Value: 654321},
				RetryOrHedgingPolicy: &conf.MethodConfig_RetryPolicy_{
					RetryPolicy: &conf.MethodConfig_RetryPolicy{
						InitialBackoff:    &duration.Duration{Nanos: 10000000},
						MaxBackoff:        &duration.Duration{Seconds: 7},
						BackoffMultiplier: 1.1,
						RetryableStatusCodes: []code.Code{
							code.Code_UNKNOWN,
						},
					},
				},
			},
		},
	}
	data, err := protojson.Marshal(cpb)
	if err != nil {
		t.Fatal(err)
	}
	in := bytes.NewReader(data)
	grpcConf, err := conf.New(in)
	if err != nil {
		t.Fatal(err)
	}

	g := generator{
		imports: map[pbinfo.ImportSpec]bool{},
		mixins: mixins{
			"google.longrunning.Operations":   operationsMethods(),
			"google.cloud.location.Locations": locationMethods(),
			"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
		},

		cfg: &generatorConfig{
			transports: []transport{grpc, rest},
			APIServiceConfig: &serviceconfig.Service{
				Name: "showcase.googleapis.com",
				Apis: []*apipb.Api{
					{Name: "foo.bar.Baz"},
					{Name: "google.iam.v1.IAMPolicy"},
					{Name: "google.cloud.location.Locations"},
					{Name: "google.longrunning.Operations"},
				},
			},
			gRPCServiceConfig: grpcConf,
			// Showcase would enable MTLS if we went through legacy enablements, so add it explicitly here.
			featureEnablement: map[featureID]struct{}{
				MTLSHardBoundTokensFeature:     {},
				OpenTelemetryAttributesFeature: {},
			},
		},
	}

	serv := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("FooService"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{Name: proto.String("Zip"), Options: &descriptorpb.MethodOptions{}},
			{Name: proto.String("Zap"), Options: &descriptorpb.MethodOptions{}},
			{Name: proto.String("Smack")},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(serv.Options, annotations.E_DefaultHost, "foo.googleapis.com")

	// Test some annotations
	proto.SetExtension(serv.Method[0].Options, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{
			Get: "/zip",
		},
	})
	proto.SetExtension(serv.Method[1].Options, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{
			Post: "/zap",
		},
	})

	servHostPort := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("ServHostPort"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{Name: proto.String("Smack")},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(servHostPort.Options, annotations.E_DefaultHost, "foo.googleapis.com:1234")

	servIAMOverride := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("ServIamOverride"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{Name: proto.String("GetIamPolicy")},
			{Name: proto.String("SetIamPolicy")},
			{Name: proto.String("TestIamPermissions")},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(servIAMOverride.Options, annotations.E_DefaultHost, "foo.googleapis.com:1234")

	f := &descriptorpb.FileDescriptorProto{
		Package: proto.String("bar"),
		Service: []*descriptorpb.ServiceDescriptorProto{serv, servHostPort, servIAMOverride},
	}
	files := append(g.getMixinFiles(), f)
	g.descInfo = pbinfo.Of(files)

	for _, tst := range []struct {
		tstName, servName string
		serv              *descriptorpb.ServiceDescriptorProto
		hasOverride       bool
		imports           map[pbinfo.ImportSpec]bool
	}{
		{
			tstName:  "foo_opt",
			servName: "Foo",
			serv:     serv,
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/api/option"}:                 true,
				{Path: "google.golang.org/api/option/internaloption"}:  true,
				{Path: "google.golang.org/grpc/codes"}:                 true,
				{Path: "math"}:                                         true,
				{Path: "time"}:                                         true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}: true,
			},
		},
		{
			tstName:  "empty_opt",
			servName: "",
			serv:     serv,
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/api/option"}:                 true,
				{Path: "google.golang.org/api/option/internaloption"}:  true,
				{Path: "google.golang.org/grpc/codes"}:                 true,
				{Path: "math"}:                                         true,
				{Path: "time"}:                                         true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}: true,
			},
		},
		{
			tstName:  "host_port_opt",
			servName: "Bar",
			serv:     servHostPort,
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/api/option"}:                 true,
				{Path: "google.golang.org/api/option/internaloption"}:  true,
				{Path: "google.golang.org/grpc/codes"}:                 true,
				{Path: "math"}:                                         true,
				{Path: "time"}:                                         true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}: true,
			},
		},
		{
			tstName:     "iam_override_opt",
			servName:    "Baz",
			serv:        servIAMOverride,
			hasOverride: true,
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/api/option"}:                 true,
				{Path: "google.golang.org/api/option/internaloption"}:  true,
				{Path: "google.golang.org/grpc/codes"}:                 true,
				{Path: "math"}:                                         true,
				{Path: "time"}:                                         true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}: true,
			},
		},
	} {
		t.Run(tst.tstName, func(t *testing.T) {
			g.reset()
			g.hasIAMPolicyOverrides = tst.hasOverride
			if err := g.clientOptions(tst.serv, tst.servName, tst.servName); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(g.imports, tst.imports); diff != "" {
				t.Errorf("TestClientOpt(%s): imports got(-),want(+):\n%s", tst.tstName, diff)
			}
			txtdiff.Diff(t, g.pt.String(), filepath.Join("testdata", tst.tstName+".want"))
		})
	}
}

func TestServiceDoc(t *testing.T) {
	sOpts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(sOpts, annotations.E_ApiVersion, "2024-09-14")

	serv := &descriptorpb.ServiceDescriptorProto{
		Name:    proto.String("MyService"),
		Options: sOpts,
	}

	var g generator
	g.comments = make(map[proto.Message]string)
	g.cfg = &generatorConfig{}

	for _, tst := range []struct {
		in, want          string
		deprecated        bool
		includeAPIVersion bool
	}{
		{
			in:   "",
			want: "",
		},
		{
			in:   "Does stuff.\n It also does other stuffs.",
			want: "//\n// Does stuff.\n// It also does other stuffs.\n",
		},
		{
			in:                "Does stuff.\n It also does other stuffs.",
			want:              "//\n// Does stuff.\n// It also does other stuffs.\n//\n// This client uses MyService version 2024-09-14.\n",
			includeAPIVersion: true,
		},
		{
			in:         "This is deprecated.\n It does not have a proper comment.",
			want:       "//\n// This is deprecated.\n// It does not have a proper comment.\n//\n// Deprecated: MyService may be removed in a future version.\n",
			deprecated: true,
		},
		{
			in:         "Deprecated: this is a proper deprecation notice.",
			want:       "//\n// MyService is deprecated.\n//\n// Deprecated: this is a proper deprecation notice.\n",
			deprecated: true,
		},
		{
			in:         "Does my thing.\nDeprecated: this is a proper deprecation notice.",
			want:       "//\n// Does my thing.\n// Deprecated: this is a proper deprecation notice.\n",
			deprecated: true,
		},
		{
			in:         "",
			want:       "//\n// MyService is deprecated.\n//\n// Deprecated: MyService may be removed in a future version.\n",
			deprecated: true,
		},
	} {
		g.comments[serv] = tst.in
		serv.Options.Deprecated = proto.Bool(tst.deprecated)

		g.pt.Reset()
		g.serviceDoc(serv, tst.includeAPIVersion)
		if diff := cmp.Diff(g.pt.String(), tst.want); diff != "" {
			t.Errorf("comment() got(-),want(+):\n%s", diff)
		}
	}
}

func TestClientInit(t *testing.T) {

	cop := &descriptorpb.DescriptorProto{
		Name: proto.String("Operation"),
	}

	servPlain := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("Foo"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name:       proto.String("Zip"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".mypackage.Foo"),
				Options:    &descriptorpb.MethodOptions{},
			},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	servPlainAPIVersion := "v1_20240425"
	proto.SetExtension(servPlain.Options, annotations.E_ApiVersion, servPlainAPIVersion)

	servLRO := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("Foo"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name:       proto.String("Zip"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".google.longrunning.Operation"),
				Options:    &descriptorpb.MethodOptions{},
			},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(servLRO.Options, annotations.E_ApiVersion, "v1_20240425")

	servDeprecated := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("Foo"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name:       proto.String("Zip"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".mypackage.Foo"),
				Options:    &descriptorpb.MethodOptions{},
			},
		},
		Options: &descriptorpb.ServiceOptions{
			Deprecated: proto.Bool(true),
		},
	}

	opS := &descriptorpb.ServiceDescriptorProto{
		Name:   proto.String("FooOperationService"),
		Method: []*descriptorpb.MethodDescriptorProto{},
	}

	customOpOpts := &descriptorpb.MethodOptions{}
	servCustomOp := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("Foo"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name:       proto.String("Zip"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".mypackage.Operation"),
				Options:    customOpOpts,
			},
		},
	}

	servSelective := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("Foo"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name:       proto.String("Zip"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".mypackage.Foo"),
				Options:    &descriptorpb.MethodOptions{},
			},
			{
				Name:       proto.String("Zap"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".mypackage.Foo"),
				Options:    &descriptorpb.MethodOptions{},
			},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	for _, s := range []*descriptorpb.ServiceDescriptorProto{servPlain, servDeprecated, servLRO, servSelective} {
		proto.SetExtension(s.Method[0].GetOptions(), annotations.E_Http, &annotations.HttpRule{
			Pattern: &annotations.HttpRule_Get{
				Get: "/zip",
			},
		})
	}

	for _, tst := range []struct {
		tstName      string
		servName     string
		optsName     string
		mixins       mixins
		serv         *descriptorpb.ServiceDescriptorProto
		customOpServ *descriptorpb.ServiceDescriptorProto
		parameter    *string
		imports      map[pbinfo.ImportSpec]bool
		wantNumSnps  int
		setExt       func() (protoreflect.ExtensionType, interface{})
		features     []featureID
		publishing   *annotations.Publishing
	}{
		{
			tstName: "foo_client_init_default",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:                 true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}: true,
			},
			wantNumSnps: 6,
		},
		{
			tstName: "foo_client_init",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:                 true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}: true,
			},
			wantNumSnps: 6,
			features:    []featureID{OpenTelemetryAttributesFeature},
		},
		{
			tstName: "foo_client_init_logging",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:                 true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}: true,
			},
			wantNumSnps: 6,
			features:    []featureID{OpenTelemetryAttributesFeature},
		},
		{
			tstName: "foo_client_init_metrics",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:                 true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}: true,
			},
			wantNumSnps: 6,
			features:    []featureID{OpenTelemetryAttributesFeature},
		},
		{
			tstName: "foo_client_init_all_telemetry",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:                 true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}: true,
			},
			wantNumSnps: 6,
			features:    []featureID{OpenTelemetryAttributesFeature},
		},
		{
			tstName: "foo_rest_client_init",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Path: "google.golang.org/api/option/internaloption"}:                              true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "net/http"}:                                                                 true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}:              true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}:                                                                 true,
			},
			wantNumSnps: 6,
		},
		{
			tstName: "foo_rest_client_init_default",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Path: "google.golang.org/api/option/internaloption"}:                              true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "net/http"}:                                                                 true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}:              true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}:                                                                 true,
			},
			wantNumSnps: 6,
			features:    []featureID{""},
		},
		{
			tstName: "foo_rest_client_init_metrics",
			mixins: mixins{
				"google.cloud.location.Locations": locationMethods(),
				"google.iam.v1.IAMPolicy":         iamPolicyMethods(),
			},
			servName:  "Foo",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                                  true,
				{Path: "google.golang.org/api/option"}:                                             true,
				{Path: "google.golang.org/api/option/internaloption"}:                              true,
				{Path: "google.golang.org/grpc"}:                                                   true,
				{Path: "net/http"}:                                                                 true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}:              true,
				{Name: "iampb", Path: "cloud.google.com/go/iam/apiv1/iampb"}:                       true,
				{Name: "locationpb", Path: "google.golang.org/genproto/googleapis/cloud/location"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                     true,
				{Path: "log/slog"}:                                                                 true,
			},
			wantNumSnps: 6,
			features:    []featureID{OpenTelemetryAttributesFeature},
		},
		{
			tstName:   "empty_client_init",
			servName:  "",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=grpc+rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/api/option"}:                true,
				{Path: "google.golang.org/api/option/internaloption"}: true,
				{Path: "net/http"}:               true,
				{Path: "context"}:                true,
				{Path: "google.golang.org/grpc"}: true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:    true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:        true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}: true,
				{Path: "log/slog"}: true,
			},
			wantNumSnps: 1,
		},
		{
			tstName:   "exported_set_google_client_info_client_init",
			servName:  "",
			serv:      servPlain,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=grpc+rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/api/option"}:                true,
				{Path: "google.golang.org/api/option/internaloption"}: true,
				{Path: "net/http"}:               true,
				{Path: "context"}:                true,
				{Path: "google.golang.org/grpc"}: true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:    true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:        true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}: true,
				{Path: "log/slog"}: true,
			},
			features:    []featureID{ExportSetGoogleClientInfoFeature},
			wantNumSnps: 1,
		},
		{
			tstName: "lro_client_init",
			mixins: mixins{
				"google.longrunning.Operations": operationsMethods(),
			},
			servName:  "Foo",
			serv:      servLRO,
			parameter: proto.String("go-gapic-package=path;mypackage"),
			imports: map[pbinfo.ImportSpec]bool{
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:                     true,
				{Name: "longrunningpb", Path: "cloud.google.com/go/longrunning/autogen/longrunningpb"}: true,
				{Name: "lroauto", Path: "cloud.google.com/go/longrunning/autogen"}:                     true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                         true,
				{Path: "context"}:                      true,
				{Path: "google.golang.org/api/option"}: true,
				{Path: "google.golang.org/grpc"}:       true,
				{Path: "log/slog"}:                     true,
			},
			wantNumSnps: 6,
		},
		{
			tstName: "lro_rest_client_init",
			mixins: mixins{
				"google.longrunning.Operations": operationsMethods(),
			},
			servName:  "Foo",
			serv:      servLRO,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}:                  true,
				{Name: "longrunningpb", Path: "cloud.google.com/go/longrunning/autogen/longrunningpb"}: true,
				{Name: "lroauto", Path: "cloud.google.com/go/longrunning/autogen"}:                     true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:                         true,
				{Path: "context"}:                                     true,
				{Path: "google.golang.org/api/option"}:                true,
				{Path: "google.golang.org/api/option/internaloption"}: true,
				{Path: "google.golang.org/grpc"}:                      true,
				{Path: "log/slog"}:                                    true,
				{Path: "net/http"}:                                    true,
			},
			wantNumSnps: 6,
		},
		{
			tstName:   "deprecated_client_init",
			servName:  "",
			serv:      servDeprecated,
			parameter: proto.String("go-gapic-package=path;mypackage,transport=grpc+rest"),
			imports: map[pbinfo.ImportSpec]bool{
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}:    true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:        true,
				{Path: "context"}:                                     true,
				{Path: "google.golang.org/api/option"}:                true,
				{Path: "google.golang.org/api/option/internaloption"}: true,
				{Path: "google.golang.org/grpc"}:                      true,
				{Path: "net/http"}:                                    true,
				{Path: "log/slog"}:                                    true,
			},
			wantNumSnps: 1,
		},
		{
			tstName:      "custom_op_init",
			servName:     "",
			serv:         servCustomOp,
			customOpServ: opS,
			parameter:    proto.String("go-gapic-package=path;mypackage,transport=rest,diregapic"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                     true,
				{Path: "google.golang.org/api/option"}:                                true,
				{Path: "google.golang.org/api/option/internaloption"}:                 true,
				{Path: "google.golang.org/grpc"}:                                      true,
				{Path: "net/http"}:                                                    true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:        true,
				{Path: "log/slog"}:                                                    true,
			},
			wantNumSnps: 1,
			setExt: func() (protoreflect.ExtensionType, interface{}) {
				return extendedops.E_OperationService, opS.GetName()
			},
		},
		{
			tstName:      "custom_op_init_metrics",
			servName:     "",
			serv:         servCustomOp,
			customOpServ: opS,
			parameter:    proto.String("go-gapic-package=path;mypackage,transport=rest,diregapic"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                     true,
				{Path: "google.golang.org/api/option"}:                                true,
				{Path: "google.golang.org/api/option/internaloption"}:                 true,
				{Path: "google.golang.org/grpc"}:                                      true,
				{Path: "net/http"}:                                                    true,
				{Name: "httptransport", Path: "google.golang.org/api/transport/http"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:        true,
				{Path: "log/slog"}:                                                    true,
			},
			wantNumSnps: 1,
			setExt: func() (protoreflect.ExtensionType, interface{}) {
				return extendedops.E_OperationService, opS.GetName()
			},
			features: []featureID{OpenTelemetryAttributesFeature},
		},
		{
			tstName:   "selective_gapic_client_init",
			servName:  "BaseFoo",
			optsName:  "Foo",
			serv:      servSelective,
			parameter: proto.String("go-gapic-package=path;mypackage,F_selective_gapic_generation"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                  true,
				{Path: "google.golang.org/api/option"}:                             true,
				{Path: "google.golang.org/grpc"}:                                   true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:     true,
				{Path: "log/slog"}:                                                 true,
			},
			wantNumSnps: 0,
			features:    []featureID{SelectiveGapicGenerationFeature},
			publishing: &annotations.Publishing{
				LibrarySettings: []*annotations.ClientLibrarySettings{
					{
						Version: "mypackage",
						GoSettings: &annotations.GoSettings{
							Common: &annotations.CommonLanguageSettings{
								SelectiveGapicGeneration: &annotations.SelectiveGapicGeneration{
									GenerateOmittedAsInternal: true,
									Methods:                   []string{"mypackage.Foo.Zip"},
								},
							},
						},
					},
				},
			},
		},
		{
			tstName:   "selective_gapic_client_init_omitted",
			servName:  "Foo",
			serv:      servSelective,
			parameter: proto.String("go-gapic-package=path;mypackage,F_selective_gapic_generation"),
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}:                                                  true,
				{Path: "google.golang.org/api/option"}:                             true,
				{Path: "google.golang.org/grpc"}:                                   true,
				{Name: "gtransport", Path: "google.golang.org/api/transport/grpc"}: true,
				{Name: "mypackagepb", Path: "github.com/googleapis/mypackage"}:     true,
				{Path: "log/slog"}:                                                 true,
			},
			wantNumSnps: 1,
			features:    []featureID{SelectiveGapicGenerationFeature},
			publishing: &annotations.Publishing{
				LibrarySettings: []*annotations.ClientLibrarySettings{
					{
						Version: "mypackage",
						GoSettings: &annotations.GoSettings{
							Common: &annotations.CommonLanguageSettings{
								SelectiveGapicGeneration: &annotations.SelectiveGapicGeneration{
									GenerateOmittedAsInternal: false,
									Methods:                   []string{"mypackage.Foo.Zip"},
								},
							},
						},
					},
				},
			},
		},
	} {
		t.Run(tst.tstName, func(t *testing.T) {
			setExt := tst.setExt
			if setExt == nil {
				setExt = func() (protoreflect.ExtensionType, interface{}) {
					return annotations.E_Http, &annotations.HttpRule{
						Pattern: &annotations.HttpRule_Get{
							Get: "/zip",
						},
					}
				}
			}
			ext, value := setExt()
			proto.SetExtension(tst.serv.Method[0].GetOptions(), ext, value)

			fds := append(mixinDescriptors(), &descriptorpb.FileDescriptorProto{
				Package: proto.String("mypackage"),
				Options: &descriptorpb.FileOptions{
					GoPackage: proto.String("github.com/googleapis/mypackage/v1"),
				},
				Service: []*descriptorpb.ServiceDescriptorProto{tst.serv, tst.customOpServ},
				MessageType: []*descriptorpb.DescriptorProto{
					{
						Name: proto.String("Bar"),
					},
					{
						Name: proto.String("Foo"),
					},
					cop,
				},
			})
			request := pluginpb.CodeGeneratorRequest{
				Parameter: tst.parameter,
				ProtoFile: fds,
			}
			g, err := newGenerator(&request)
			if err != nil {
				t.Fatal(err)
			}
			g.apiName = "Awesome Foo API"
			g.comments = map[proto.Message]string{
				tst.serv:                "Foo service does stuff.",
				tst.serv.GetMethod()[0]: "Does some stuff.",
			}
			g.mixins = tst.mixins
			g.cfg.APIServiceConfig = &serviceconfig.Service{
				Name:       "foo.googleapis.com",
				Publishing: tst.publishing,
				Apis: []*apipb.Api{
					{Name: "foo.bar.Baz"},
					{Name: "google.iam.v1.IAMPolicy"},
					{Name: "google.cloud.location.Locations"},
					{Name: "google.longrunning.Operations"},
				},
			}

			g.aux.customOp = &customOp{
				message: cop,
			}
			if tst.customOpServ != nil {
				g.customOpServices = map[*descriptorpb.ServiceDescriptorProto]*descriptorpb.ServiceDescriptorProto{
					tst.serv: tst.customOpServ,
				}
			}

			g.reset()
			g.cfg.featureEnablement = make(map[featureID]struct{})
			if len(tst.features) == 0 {
				g.cfg.featureEnablement[OpenTelemetryAttributesFeature] = struct{}{}
			}
			for _, f := range tst.features {
				if f == "" {
					g.cfg.featureEnablement = make(map[featureID]struct{})
				} else {
					g.cfg.featureEnablement[f] = struct{}{}
				}
			}
			sm := snippets.NewMetadata("mypackage", "github.com/googleapis/mypackage", "mypackagego")
			if !g.isInternalService(tst.serv) {
				sm.AddService(tst.serv.GetName(), "mypackage.googleapis.com")
				for _, m := range g.getMethods(tst.serv) {
					if g.isMethodInternal(m) {
						continue
					}
					sm.AddMethod(tst.serv.GetName(), g.methodName(m), "mypackage", tst.serv.GetName(), 50)
				}
				for _, m := range g.getMixinMethods() {
					if g.isMethodInternal(m) {
						continue
					}
					sm.AddMethod(tst.serv.GetName(), g.methodName(m), "mypackage", tst.serv.GetName(), 50)
				}
			}
			g.snippetMetadata = sm
			optsName := tst.optsName
			if optsName == "" {
				optsName = tst.servName
			}
			g.makeClients(tst.serv, tst.servName, optsName)

			if md, ok := g.metadata.GetServices()[tst.serv.GetName()]; !ok {
				t.Errorf("ClientInit(%s) gapic metadata, expected %s to be present but found %+v", tst.tstName, tst.serv.GetName(), g.metadata.GetServices())
			} else if tst.serv == servPlain && md.GetApiVersion() != servPlainAPIVersion {
				t.Errorf("ClinitInit(%s) gapic metadata service entry api version, got %q, want %q", tst.tstName, md.GetApiVersion(), servPlainAPIVersion)
			}

			if diff := cmp.Diff(g.imports, tst.imports); diff != "" {
				t.Errorf("ClientInit(%s) imports got(-),want(+):\n%s", tst.tstName, diff)
			}

			txtdiff.Diff(t, g.pt.String(), filepath.Join("testdata", tst.tstName+".want"))
			mi := g.snippetMetadata.ToMetadataIndex()
			if got := len(mi.Snippets); got != tst.wantNumSnps {
				t.Errorf("%s: got %d want len %d", t.Name(), tst.wantNumSnps, got)
			}
			for _, snp := range mi.Snippets {
				if got := snp.ClientMethod.Parameters[0].Name; got != "ctx" {
					t.Errorf("%s: got %s want ctx,", t.Name(), got)
				}
				if got := snp.ClientMethod.Parameters[1].Name; got != "req" {
					t.Errorf("%s: got %s want req,", t.Name(), got)
				}
				if got := snp.ClientMethod.Parameters[2].Name; got != "opts" {
					t.Errorf("%s: got %s want opts,", t.Name(), got)
				}
				if snp.ClientMethod.ShortName != "CancelOperation" && snp.ClientMethod.ShortName != "DeleteOperation" && snp.ClientMethod.ResultType == "" {
					t.Errorf("%s: got empty string, want ResultType for %s", t.Name(), snp.ClientMethod.ShortName)
				}
			}
		})
	}
}

func TestGenerateDefaultAudience(t *testing.T) {
	tests := []struct {
		name string
		host string
		want string
	}{
		{name: "plain host", host: "foo.googleapis.com", want: "https://foo.googleapis.com/"},
		{name: "host with port", host: "foo.googleapis.com:443", want: "https://foo.googleapis.com/"},
		{name: "host with scheme", host: "https://foo.googleapis.com", want: "https://foo.googleapis.com/"},
		{name: "host with scheme and port", host: "https://foo.googleapis.com:1234", want: "https://foo.googleapis.com/"},
		{name: "host is a proper audience", host: "https://foo.googleapis.com/", want: "https://foo.googleapis.com/"},
		{name: "host with non-http scheme", host: "ftp://foo.googleapis.com", want: "ftp://foo.googleapis.com/"},
		{name: "host with path", host: "foo.googleapis.com:443/extra/path", want: "https://foo.googleapis.com/"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := generateDefaultAudience(tc.host); got != tc.want {
				t.Errorf("generateDefaultAudience(%q) = %q, want %q", tc.host, got, tc.want)
			}
		})
	}
}

func TestRestCallOptionsStreamingTimeout(t *testing.T) {
	makeGRPCConf := func(t *testing.T, cpb *conf.ServiceConfig) conf.Config {
		t.Helper()
		data, err := protojson.Marshal(cpb)
		if err != nil {
			t.Fatal(err)
		}
		grpcConf, err := conf.New(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return grpcConf
	}

	retryPolicy := &conf.MethodConfig_RetryPolicy_{
		RetryPolicy: &conf.MethodConfig_RetryPolicy{
			InitialBackoff:    &duration.Duration{Nanos: 100000000},
			MaxBackoff:        &duration.Duration{Seconds: 60},
			BackoffMultiplier: 1.3,
			RetryableStatusCodes: []code.Code{
				code.Code_UNAVAILABLE,
			},
		},
	}

	tests := []struct {
		name        string
		methods     []*descriptorpb.MethodDescriptorProto
		serviceConf *conf.ServiceConfig
		want        string
		wantImports map[pbinfo.ImportSpec]bool
	}{
		{
			name: "unary retains timeout and streaming omits timeout while preserving retry",
			methods: []*descriptorpb.MethodDescriptorProto{
				{Name: proto.String("Unary")},
				{Name: proto.String("ServerStream"), ServerStreaming: proto.Bool(true)},
				{Name: proto.String("ClientStream"), ClientStreaming: proto.Bool(true)},
				{Name: proto.String("BidiStream"), ClientStreaming: proto.Bool(true), ServerStreaming: proto.Bool(true)},
			},
			serviceConf: &conf.ServiceConfig{
				MethodConfig: []*conf.MethodConfig{
					{
						Name: []*conf.MethodConfig_Name{
							{Service: "bar.FooService"},
						},
						Timeout:              duration.New(10 * time.Second),
						RetryOrHedgingPolicy: retryPolicy,
					},
				},
			},
			want: `func defaultFooRESTCallOptions() *FooCallOptions {
	return &FooCallOptions{
		Unary: []gax.CallOption{
			gax.WithTimeout(10000 * time.Millisecond),
			gax.WithRetry(func() gax.Retryer {
				return gax.OnHTTPCodes(gax.Backoff{
					Initial:    100 * time.Millisecond,
					Max:        60000 * time.Millisecond,
					Multiplier: 1.30,
				},
				http.StatusServiceUnavailable)
			}),
		},
		ServerStream: []gax.CallOption{
			gax.WithRetry(func() gax.Retryer {
				return gax.OnHTTPCodes(gax.Backoff{
					Initial:    100 * time.Millisecond,
					Max:        60000 * time.Millisecond,
					Multiplier: 1.30,
				},
				http.StatusServiceUnavailable)
			}),
		},
		ClientStream: []gax.CallOption{
			gax.WithRetry(func() gax.Retryer {
				return gax.OnHTTPCodes(gax.Backoff{
					Initial:    100 * time.Millisecond,
					Max:        60000 * time.Millisecond,
					Multiplier: 1.30,
				},
				http.StatusServiceUnavailable)
			}),
		},
		BidiStream: []gax.CallOption{
			gax.WithRetry(func() gax.Retryer {
				return gax.OnHTTPCodes(gax.Backoff{
					Initial:    100 * time.Millisecond,
					Max:        60000 * time.Millisecond,
					Multiplier: 1.30,
				},
				http.StatusServiceUnavailable)
			}),
		},
	}
}

`,
			wantImports: map[pbinfo.ImportSpec]bool{
				{Path: "time"}: true,
			},
		},
		{
			name: "streaming-only timeout-only service omits time import",
			methods: []*descriptorpb.MethodDescriptorProto{
				{Name: proto.String("ServerStream"), ServerStreaming: proto.Bool(true)},
				{Name: proto.String("ClientStream"), ClientStreaming: proto.Bool(true)},
				{Name: proto.String("BidiStream"), ClientStreaming: proto.Bool(true), ServerStreaming: proto.Bool(true)},
			},
			serviceConf: &conf.ServiceConfig{
				MethodConfig: []*conf.MethodConfig{
					{
						Name: []*conf.MethodConfig_Name{
							{Service: "bar.FooService"},
						},
						Timeout: duration.New(30 * time.Second),
					},
				},
			},
			want: `func defaultFooRESTCallOptions() *FooCallOptions {
	return &FooCallOptions{
		ServerStream: []gax.CallOption{
		},
		ClientStream: []gax.CallOption{
		},
		BidiStream: []gax.CallOption{
		},
	}
}

`,
			wantImports: map[pbinfo.ImportSpec]bool{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			serv := &descriptorpb.ServiceDescriptorProto{
				Name:   proto.String("FooService"),
				Method: tc.methods,
			}
			f := &descriptorpb.FileDescriptorProto{
				Package: proto.String("bar"),
				Service: []*descriptorpb.ServiceDescriptorProto{serv},
			}
			g := generator{
				imports:  map[pbinfo.ImportSpec]bool{},
				descInfo: pbinfo.Of([]*descriptorpb.FileDescriptorProto{f}),
				cfg: &generatorConfig{
					transports:        []transport{rest},
					gRPCServiceConfig: makeGRPCConf(t, tc.serviceConf),
				},
			}

			g.restCallOptions(serv, "Foo")

			if diff := cmp.Diff(g.pt.String(), tc.want); diff != "" {
				t.Errorf("restCallOptions() (-got,+want):\n%s", diff)
			}
			if diff := cmp.Diff(g.imports, tc.wantImports); diff != "" {
				t.Errorf("restCallOptions() imports (-got,+want):\n%s", diff)
			}
		})
	}
}

// mixinDescriptors is used for testing purposes only.
func mixinDescriptors() []*descriptorpb.FileDescriptorProto {
	files := []*descriptorpb.FileDescriptorProto{}
	for _, fds := range mixinFiles {
		files = append(files, fds...)
	}
	return files
}

func TestRestClientUtilities_DistinctClientAndOptsNames(t *testing.T) {
	mOpts := &descriptorpb.MethodOptions{}
	proto.SetExtension(mOpts, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{Get: "/zip"},
	})
	serv := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("Foo"),
		Method: []*descriptorpb.MethodDescriptorProto{
			{
				Name:       proto.String("Zip"),
				InputType:  proto.String(".mypackage.Bar"),
				OutputType: proto.String(".mypackage.Foo"),
				Options:    mOpts,
			},
		},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(serv.Options, annotations.E_DefaultHost, "foo.googleapis.com")

	f := &descriptorpb.FileDescriptorProto{
		Package: proto.String("mypackage"),
		Service: []*descriptorpb.ServiceDescriptorProto{serv},
	}

	g := generator{
		imports:  map[pbinfo.ImportSpec]bool{},
		comments: map[proto.Message]string{},
		descInfo: pbinfo.Of([]*descriptorpb.FileDescriptorProto{f}),
		cfg: &generatorConfig{
			pkgPath:           "github.com/googleapis/mypackage",
			transports:        []transport{rest},
			APIServiceConfig:  &serviceconfig.Service{Name: "foo.googleapis.com"},
			featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}},
		},
	}

	g.restClientUtilities(serv, "BaseFoo", "Foo", false)
	got := g.pt.String()

	for _, want := range []string{
		"func NewBaseFooRESTClient(ctx context.Context, opts ...option.ClientOption) (*BaseFooClient, error) {",
		"internaloption.EnableJwtWithScope(),",
		"client := BaseFooClient{CallOptions: defaultFooRESTCallOptions()}",
		"CallOptions: &client.CallOptions,",
		"client.CallOptions.Zip = append(client.CallOptions.Zip, gax.WithClientMetrics(metrics))",
		"client.CallOptions.Zip = append(client.CallOptions.Zip, gax.WithClientTracing(tracing))",
		"client.CallOptions.Zip = append(client.CallOptions.Zip, gax.WithClientLogging(logging))",
		"client.internalClient = c",
		"return &client, nil",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("restClientUtilities() missing %q:\n%s", want, got)
		}
	}
	for _, forbidden := range []string{
		"callOpts",
		"defaultBaseFooRESTCallOptions",
		"client := FooClient{",
	} {
		if strings.Contains(got, forbidden) {
			t.Errorf("restClientUtilities() unexpectedly contains %q:\n%s", forbidden, got)
		}
	}
}
