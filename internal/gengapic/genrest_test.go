// Copyright 2021 Google LLC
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
	"go/format"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	longrunning "cloud.google.com/go/longrunning/autogen/longrunningpb"
	"github.com/google/go-cmp/cmp"
	"github.com/googleapis/gapic-generator-go/internal/pbinfo"
	"github.com/googleapis/gapic-generator-go/internal/txtdiff"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/genproto/googleapis/api/httpbody"
	"google.golang.org/genproto/googleapis/api/serviceconfig"
	"google.golang.org/genproto/googleapis/cloud/extendedops"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Note: the fields parameter contains the names of _all_ the request message's fields,
// not just those that are path or query params.
func setupMethod(url, body string, fields []string) (*pluginpb.CodeGeneratorRequest, *descriptorpb.MethodDescriptorProto, error) {
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String("IdentifyRequest"),
	}
	for i, name := range fields {
		j := int32(i)
		msg.Field = append(msg.GetField(),
			&descriptorpb.FieldDescriptorProto{
				Name:   proto.String(name),
				Number: &j,
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
		)
	}
	mthd := &descriptorpb.MethodDescriptorProto{
		Name:      proto.String("Identify"),
		InputType: proto.String(".identify.IdentifyRequest"),
		Options:   &descriptorpb.MethodOptions{},
	}

	// Just use Get for everything and assume parsing general verbs is tested elsewhere.
	proto.SetExtension(mthd.GetOptions(), annotations.E_Http, &annotations.HttpRule{
		Body: body,
		Pattern: &annotations.HttpRule_Get{
			Get: url,
		},
	})

	srv := &descriptorpb.ServiceDescriptorProto{
		Name:    proto.String("IdentifyMolluscService"),
		Method:  []*descriptorpb.MethodDescriptorProto{mthd},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(srv.GetOptions(), annotations.E_DefaultHost, "linnaean.taxonomy.com")

	fds := []*descriptorpb.FileDescriptorProto{
		{
			Package:     proto.String("identify"),
			Service:     []*descriptorpb.ServiceDescriptorProto{srv},
			MessageType: []*descriptorpb.DescriptorProto{msg},
		},
	}
	req := &pluginpb.CodeGeneratorRequest{
		Parameter: proto.String("go-gapic-package=path;mypackage,transport=rest"),
		ProtoFile: fds,
	}
	return req, mthd, nil
}

func TestPathParams(t *testing.T) {
	for _, tst := range []struct {
		name     string
		body     string
		url      string
		fields   []string
		expected map[string]*descriptorpb.FieldDescriptorProto
	}{
		{
			name:     "no_params",
			url:      "/kingdom",
			fields:   []string{"name", "mass_kg"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{},
		},
		{
			name:   "params_subset_of_fields",
			url:    "/kingdom/{kingdom}/phylum/{phylum}",
			fields: []string{"name", "mass_kg", "kingdom", "phylum"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"kingdom": {
					Name:   proto.String("kingdom"),
					Number: proto.Int32(int32(2)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
				"phylum": {
					Name:   proto.String("phylum"),
					Number: proto.Int32(int32(3)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
			},
		},
		{
			name:     "disjoint_fields_and_params",
			url:      "/kingdom/{kingdom}",
			fields:   []string{"name", "mass_kg"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{},
		},
		{
			name:   "params_and_fields_intersect",
			url:    "/kingdom/{kingdom}/phylum/{phylum}",
			fields: []string{"name", "mass_kg", "kingdom"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"kingdom": {
					Name:   proto.String("kingdom"),
					Number: proto.Int32(int32(2)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
			},
		},
		{
			name:   "fields_subset_of_params",
			url:    "/kingdom/{kingdom}/phylum/{phylum}/class/{class}",
			fields: []string{"kingdom", "phylum"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"kingdom": {
					Name:   proto.String("kingdom"),
					Number: proto.Int32(int32(0)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
				"phylum": {
					Name:   proto.String("phylum"),
					Number: proto.Int32(int32(1)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
			},
		},
	} {
		req, mthd, err := setupMethod(tst.url, tst.body, tst.fields)
		if err != nil {
			t.Fatal(err)
		}
		g, err := newGenerator(req)
		if err != nil {
			t.Fatal(err)
		}
		if err != nil {
			t.Errorf("test %s setup got error: %s", tst.name, err.Error())
		}

		actual := g.pathParams(mthd)
		if diff := cmp.Diff(actual, tst.expected, cmp.Comparer(proto.Equal)); diff != "" {
			t.Errorf("test %s, got(-),want(+):\n%s", tst.name, diff)
		}
	}
}

func TestQueryParams(t *testing.T) {
	for _, tst := range []struct {
		name     string
		body     string
		url      string
		fields   []string
		expected map[string]*descriptorpb.FieldDescriptorProto
	}{
		{
			name:     "all_params_are_path",
			url:      "/kingdom/{kingdom}",
			fields:   []string{"kingdom"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{},
		},
		{
			name:     "no_fields",
			url:      "/kingdom/{kingdom}",
			fields:   []string{},
			expected: map[string]*descriptorpb.FieldDescriptorProto{},
		},
		{
			name:   "no_path_params",
			body:   "guess",
			url:    "/kingdom",
			fields: []string{"mass_kg", "guess"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"mass_kg": {
					Name:   proto.String("mass_kg"),
					Number: proto.Int32(int32(0)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
			},
		},
		{
			name:   "path_query_param_mix",
			body:   "guess",
			url:    "/kingdom/{kingdom}/phylum/{phylum}",
			fields: []string{"kingdom", "phylum", "mass_kg", "guess"},
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"mass_kg": {
					Name:   proto.String("mass_kg"),
					Number: proto.Int32(int32(2)),
					Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
				},
			},
		},
	} {
		req, mthd, err := setupMethod(tst.url, tst.body, tst.fields)
		if err != nil {
			t.Errorf("test %s setup got error: %s", tst.name, err.Error())
		}
		g, err := newGenerator(req)
		if err != nil {
			t.Fatal(err)
		}
		actual := g.queryParams(mthd)
		if diff := cmp.Diff(actual, tst.expected, cmp.Comparer(proto.Equal)); diff != "" {
			t.Errorf("test %s, got(-),want(+):\n%s", tst.name, diff)
		}
	}
}

func TestLeafFields(t *testing.T) {
	basicMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Clam"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:   proto.String("mass_kg"),
				Number: proto.Int32(int32(0)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
			{
				Name:   proto.String("saltwater_p"),
				Number: proto.Int32(int32(1)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_BOOL),
			},
		},
	}

	innermostMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Chromatophore"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:   proto.String("color_code"),
				Number: proto.Int32(int32(0)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
		},
	}
	nestedMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Mantle"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:   proto.String("mass_kg"),
				Number: proto.Int32(int32(0)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
			{
				Name:     proto.String("chromatophore"),
				Number:   proto.Int32(int32(1)),
				Type:     typep(descriptorpb.FieldDescriptorProto_TYPE_MESSAGE),
				TypeName: proto.String(".animalia.mollusca.Chromatophore"),
			},
		},
	}
	complexMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Squid"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:   proto.String("length_m"),
				Number: proto.Int32(int32(0)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
			{
				Name:     proto.String("mantle"),
				Number:   proto.Int32(int32(1)),
				Type:     typep(descriptorpb.FieldDescriptorProto_TYPE_MESSAGE),
				TypeName: proto.String(".animalia.mollusca.Mantle"),
			},
		},
	}

	recursiveMsg := &descriptorpb.DescriptorProto{
		// Usually it's turtles all the way down, but here it's whelks
		Name: proto.String("Whelk"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:   proto.String("mass_kg"),
				Number: proto.Int32(int32(0)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
			{
				Name:     proto.String("whelk"),
				Number:   proto.Int32(int32(1)),
				Type:     typep(descriptorpb.FieldDescriptorProto_TYPE_MESSAGE),
				TypeName: proto.String(".animalia.mollusca.Whelk"),
			},
		},
	}

	overarchingMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Trawl"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:     proto.String("clams"),
				Number:   proto.Int32(int32(0)),
				Label:    labelp(descriptorpb.FieldDescriptorProto_LABEL_REPEATED),
				Type:     typep(descriptorpb.FieldDescriptorProto_TYPE_MESSAGE),
				TypeName: proto.String(".animalia.mollusca"),
			},
			{
				Name:   proto.String("mass_kg"),
				Number: proto.Int32(int32(1)),
				Type:   typep(descriptorpb.FieldDescriptorProto_TYPE_INT32),
			},
		},
	}

	wellKnownMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("Update"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:     proto.String("update_mask"),
				Number:   proto.Int32(int32(0)),
				Type:     typep(descriptorpb.FieldDescriptorProto_TYPE_MESSAGE),
				TypeName: proto.String(".google.protobuf.FieldMask"),
			},
		},
	}

	file := &descriptorpb.FileDescriptorProto{
		Package: proto.String("animalia.mollusca"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("mypackage"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			basicMsg,
			innermostMsg,
			nestedMsg,
			complexMsg,
			recursiveMsg,
			overarchingMsg,
			wellKnownMsg,
		},
	}
	req := pluginpb.CodeGeneratorRequest{
		Parameter: proto.String("go-gapic-package=path;mypackage,transport=rest"),
		ProtoFile: []*descriptorpb.FileDescriptorProto{file},
	}
	g, err := newGenerator(&req)
	if err != nil {
		t.Fatal(err)
	}

	for _, tst := range []struct {
		name           string
		msg            *descriptorpb.DescriptorProto
		expected       map[string]*descriptorpb.FieldDescriptorProto
		excludedFields []*descriptorpb.FieldDescriptorProto
	}{
		{
			name: "basic_message_test",
			msg:  basicMsg,
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"mass_kg":     basicMsg.GetField()[0],
				"saltwater_p": basicMsg.GetField()[1],
			},
		},
		{
			name: "complex_message_test",
			msg:  complexMsg,
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"length_m":                        complexMsg.GetField()[0],
				"mantle.mass_kg":                  nestedMsg.GetField()[0],
				"mantle.chromatophore.color_code": innermostMsg.GetField()[0],
			},
		},
		{
			name: "excluded_message_test",
			msg:  complexMsg,
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"length_m":       complexMsg.GetField()[0],
				"mantle.mass_kg": nestedMsg.GetField()[0],
			},
			excludedFields: []*descriptorpb.FieldDescriptorProto{
				nestedMsg.GetField()[1],
			},
		},
		{
			name: "recursive_message_test",
			msg:  recursiveMsg,
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"mass_kg":       recursiveMsg.GetField()[0],
				"whelk.mass_kg": recursiveMsg.GetField()[0],
			},
		},
		{
			name: "repeated_message_test",
			msg:  overarchingMsg,
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"mass_kg": overarchingMsg.GetField()[1],
			},
		},
		{
			name: "well_known_message_test",
			msg:  wellKnownMsg,
			expected: map[string]*descriptorpb.FieldDescriptorProto{
				"update_mask": wellKnownMsg.GetField()[0],
			},
		},
	} {
		actual := g.getLeafs(tst.msg, tst.excludedFields...)
		if diff := cmp.Diff(actual, tst.expected, cmp.Comparer(proto.Equal)); diff != "" {
			t.Errorf("test %s, got(-),want(+):\n%s", tst.name, diff)
		}
	}
}

func TestGenRestMethod(t *testing.T) {
	pkg := "google.cloud.foo.v1"

	sizeOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(sizeOpts, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
	sizeField := &descriptorpb.FieldDescriptorProto{
		Name:    proto.String("size"),
		Type:    descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
		Options: sizeOpts,
	}
	resRefOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(resRefOpts, annotations.E_ResourceReference, &annotations.ResourceReference{
		Type: "foo.googleapis.com/Bar",
	})
	otherField := &descriptorpb.FieldDescriptorProto{
		Name:           proto.String("other"),
		Type:           descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		Proto3Optional: proto.Bool(true),
		Options:        resRefOpts,
	}
	infoOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(infoOpts, annotations.E_FieldInfo, &annotations.FieldInfo{Format: annotations.FieldInfo_UUID4})
	requestIDField := &descriptorpb.FieldDescriptorProto{
		Name:           proto.String("request_id"),
		Type:           descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		Proto3Optional: proto.Bool(true),
		Options:        infoOpts,
	}

	foo := &descriptorpb.DescriptorProto{
		Name:  proto.String("Foo"),
		Field: []*descriptorpb.FieldDescriptorProto{sizeField, otherField, requestIDField},
	}
	foofqn := fmt.Sprintf(".%s.Foo", pkg)

	pageSizeField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("page_size"),
		Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
	}
	pageTokenField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("page_token"),
		Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
	pagedFooReq := &descriptorpb.DescriptorProto{
		Name:  proto.String("PagedFooRequest"),
		Field: []*descriptorpb.FieldDescriptorProto{pageSizeField, pageTokenField},
	}
	pagedFooReqFQN := fmt.Sprintf(".%s.PagedFooRequest", pkg)

	foosField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("foos"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(foofqn),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
	}
	nextPageTokenField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("next_page_token"),
		Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
	pagedFooRes := &descriptorpb.DescriptorProto{
		Name:  proto.String("PagedFooResponse"),
		Field: []*descriptorpb.FieldDescriptorProto{foosField, nextPageTokenField},
	}
	pagedFooResFQN := fmt.Sprintf(".%s.PagedFooResponse", pkg)

	fooField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("foo"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(foofqn),
	}

	maskField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("update_mask"),
		JsonName: proto.String("updateMask"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".google.protobuf.FieldMask"),
	}

	repeatedPrimField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("primitives"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum().Enum(),
		TypeName: proto.String(foofqn),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
	}

	numericWrapperField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("numeric_wrapper"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		JsonName: proto.String("numericWrapper"),
		TypeName: proto.String(".google.protobuf.DoubleValue"),
	}

	updateReq := &descriptorpb.DescriptorProto{
		Name:  proto.String("UpdateRequest"),
		Field: []*descriptorpb.FieldDescriptorProto{fooField, maskField, repeatedPrimField, numericWrapperField},
	}
	updateReqFqn := fmt.Sprintf(".%s.UpdateRequest", pkg)

	stateEnum := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("State"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("STATE_UNSPECIFIED"), Number: proto.Int32(0)},
			{Name: proto.String("STATE_ACTIVE"), Number: proto.Int32(1)},
		},
	}
	stateFQN := fmt.Sprintf(".%s.State", pkg)
	stateField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("state"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
		TypeName: proto.String(stateFQN),
	}
	filterStateField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("filter_state"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
		TypeName: proto.String(stateFQN),
	}
	statesField := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("states"),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
		TypeName: proto.String(stateFQN),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
	}
	enumReq := &descriptorpb.DescriptorProto{
		Name:  proto.String("EnumRequest"),
		Field: []*descriptorpb.FieldDescriptorProto{stateField, filterStateField, statesField},
	}
	enumReqFQN := fmt.Sprintf(".%s.EnumRequest", pkg)

	nameOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(nameOpts, extendedops.E_OperationField, extendedops.OperationResponseMapping_NAME)
	nameField := &descriptorpb.FieldDescriptorProto{
		Name:    proto.String("name"),
		Type:    descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		Options: nameOpts,
	}
	op := &descriptorpb.DescriptorProto{
		Name:  proto.String("Operation"),
		Field: []*descriptorpb.FieldDescriptorProto{nameField},
	}
	opfqn := fmt.Sprintf(".%s.Operation", pkg)

	opRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(opRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{
			Post: "/v1/foo",
		},
	})
	proto.SetExtension(opRPCOpt, extendedops.E_OperationService, "FooOperationService")

	opRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("CustomOp"),
		InputType:  proto.String(foofqn),
		OutputType: proto.String(opfqn),
		Options:    opRPCOpt,
	}

	emptyRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(emptyRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Delete{
			Delete: "/v1/foo/{other=*}",
		},
	})

	emptyRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("EmptyRPC"),
		InputType:  proto.String(foofqn),
		OutputType: proto.String(emptyType),
		Options:    emptyRPCOpt,
	}

	unaryRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(unaryRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{
			Post: "/v1/foo",
		},
		Body: "*",
	})
	proto.SetExtension(unaryRPCOpt, annotations.E_Routing, &annotations.RoutingRule{
		RoutingParameters: []*annotations.RoutingParameter{
			{Field: "other"},
		},
	})

	unaryRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("UnaryRPC"),
		InputType:  proto.String(foofqn),
		OutputType: proto.String(foofqn),
		Options:    unaryRPCOpt,
	}

	pagingRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(pagingRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{
			Get: "/v1/foo",
		},
	})

	pagingRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("PagingRPC"),
		InputType:  proto.String(pagedFooReqFQN),
		OutputType: proto.String(pagedFooResFQN),
		Options:    pagingRPCOpt,
	}

	serverStreamRPC := &descriptorpb.MethodDescriptorProto{
		Name:            proto.String("ServerStreamRPC"),
		InputType:       proto.String(foofqn),
		OutputType:      proto.String(foofqn),
		ServerStreaming: proto.Bool(true),
		// Reuse the unary RPC options because it's basically the same.
		Options: unaryRPCOpt,
	}

	clientStreamRPC := &descriptorpb.MethodDescriptorProto{
		Name:            proto.String("ClientStreamRPC"),
		InputType:       proto.String(foofqn),
		OutputType:      proto.String(foofqn),
		ClientStreaming: proto.Bool(true),
		// Reuse the unary RPC options because it's basically the same.
		Options: unaryRPCOpt,
	}

	lroRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(lroRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{
			Post: "/v1/foo",
		},
		Body: "*",
	})
	proto.SetExtension(lroRPCOpt, longrunning.E_OperationInfo, &longrunning.OperationInfo{
		// Need to trim the leading "." as the annotation value shouldn't have it.
		ResponseType: foofqn[1:],
		MetadataType: foofqn[1:],
	})
	lroDesc := protodesc.ToDescriptorProto((&longrunning.Operation{}).ProtoReflect().Descriptor())
	lroRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("LongrunningRPC"),
		InputType:  proto.String(foofqn),
		OutputType: proto.String(operationType),
		Options:    lroRPCOpt,
	}

	httpBodyDesc := protodesc.ToDescriptorProto((&httpbody.HttpBody{}).ProtoReflect().Descriptor())
	httpBodyRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(httpBodyRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{
			Post: "/v1/foo",
		},
		Body: "*",
	})
	proto.SetExtension(httpBodyRPCOpt, annotations.E_Routing, &annotations.RoutingRule{
		RoutingParameters: []*annotations.RoutingParameter{
			{Field: "other"},
		},
	})
	httpBodyRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("HttpBodyRPC"),
		InputType:  proto.String(foofqn),
		OutputType: proto.String(httpBodyType),
		Options:    httpBodyRPCOpt,
	}

	updateRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(updateRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{
			Post: "/v1/foo",
		},
		Body: "foo",
	})

	updateRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("UpdateRPC"),
		InputType:  proto.String(updateReqFqn),
		OutputType: proto.String(foofqn),
		Options:    updateRPCOpt,
	}

	enumRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(enumRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{
			Get: "/v1/{state}/foo",
		},
	})

	numericEnumRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("NumericEnumRPC"),
		InputType:  proto.String(enumReqFQN),
		OutputType: proto.String(foofqn),
		Options:    enumRPCOpt,
	}
	stringEnumRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("StringEnumRPC"),
		InputType:  proto.String(enumReqFQN),
		OutputType: proto.String(foofqn),
		Options:    enumRPCOpt,
	}

	s := &descriptorpb.ServiceDescriptorProto{
		Name:    proto.String("FooService"),
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(s.Options, annotations.E_DefaultHost, "foo.googleapis.com")
	opS := &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("FooOperationService"),
	}

	f := &descriptorpb.FileDescriptorProto{
		Package: proto.String(pkg),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("google.golang.org/genproto/cloud/foo/v1;foo"),
		},
		Service: []*descriptorpb.ServiceDescriptorProto{s, opS},
	}

	g := &generator{
		aux: &auxTypes{
			customOp: &customOp{
				message: op,
			},
			iters:           map[string]*iterType{},
			methodToWrapper: map[*descriptorpb.MethodDescriptorProto]operationWrapper{},
			opWrappers:      map[string]operationWrapper{},
		},
		cfg: &generatorConfig{featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
		customOpServices: map[*descriptorpb.ServiceDescriptorProto]*descriptorpb.ServiceDescriptorProto{
			s: opS,
		},
		descInfo: pbinfo.Info{
			ParentFile: map[protoreflect.ProtoMessage]*descriptorpb.FileDescriptorProto{
				op:           f,
				opS:          f,
				opRPC:        f,
				lroRPC:       f,
				updateRPC:    f,
				foo:          f,
				s:            f,
				pagedFooReq:  f,
				pagedFooRes:  f,
				lroDesc:      protodesc.ToFileDescriptorProto(longrunning.File_google_longrunning_operations_proto),
				httpBodyDesc: protodesc.ToFileDescriptorProto(httpbody.File_google_api_httpbody_proto),
				updateReq:    f,
				stateEnum:    f,
				enumReq:      f,
			},
			ParentElement: map[pbinfo.ProtoType]pbinfo.ProtoType{
				opRPC:               s,
				emptyRPC:            s,
				unaryRPC:            s,
				pagingRPC:           s,
				serverStreamRPC:     s,
				clientStreamRPC:     s,
				lroRPC:              s,
				httpBodyRPC:         s,
				updateRPC:           s,
				nameField:           op,
				sizeField:           foo,
				otherField:          foo,
				maskField:           updateReq,
				numericWrapperField: updateReq,
				numericEnumRPC:      s,
				stringEnumRPC:       s,
			},
			Type: map[string]pbinfo.ProtoType{
				opfqn:          op,
				foofqn:         foo,
				emptyType:      protodesc.ToDescriptorProto((&emptypb.Empty{}).ProtoReflect().Descriptor()),
				pagedFooReqFQN: pagedFooReq,
				pagedFooResFQN: pagedFooRes,
				operationType:  lroDesc,
				httpBodyType:   httpBodyDesc,
				updateReqFqn:   updateReq,
				stateFQN:       stateEnum,
				enumReqFQN:     enumReq,
			},
		},
	}

	for _, tst := range []struct {
		name    string
		method  *descriptorpb.MethodDescriptorProto
		cfg     *generatorConfig
		imports map[pbinfo.ImportSpec]bool
	}{
		{
			name:   "custom_op",
			method: opRPC,
			cfg:    &generatorConfig{generateAsDIREGAPIC: true, featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Path: "fmt"}:     true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "empty_rpc",
			method: emptyRPC,
			cfg:    &generatorConfig{featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "fmt"}:                    true,
				{Path: "github.com/google/uuid"}: true,
				{Path: "net/url"}:                true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "unary_rpc",
			method: unaryRPC,
			cfg:    &generatorConfig{restNumericEnum: true, featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "bytes"}:                  true,
				{Path: "fmt"}:                    true,
				{Path: "github.com/google/uuid"}: true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Path: "regexp"}:  true,
				{Path: "strings"}: true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "paging_rpc",
			method: pagingRPC,
			cfg: &generatorConfig{featureEnablement: map[featureID]struct{}{
				OpenTelemetryAttributesFeature: {},
			}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "math"}:    true,
				{Path: "net/url"}: true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "fmt"}:                                                    true,
				{Path: "google.golang.org/api/iterator"}:                         true,
				{Path: "google.golang.org/protobuf/proto"}:                       true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "server_stream_rpc",
			method: serverStreamRPC,
			cfg:    &generatorConfig{featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "bytes"}:   true,
				{Path: "context"}: true,
				{Path: "errors"}:  true,
				{Path: "fmt"}:     true,
				{Path: "net/url"}: true,
				{Path: "regexp"}:  true,
				{Path: "strings"}: true,
				{Path: "google.golang.org/grpc/metadata"}:                        true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}:          true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "no_request_stream_rpc",
			method: clientStreamRPC,
			cfg:    &generatorConfig{featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "context"}: true,
				{Path: "errors"}:  true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
			},
		},
		{
			name:   "lro_rpc",
			method: lroRPC,
			cfg:    &generatorConfig{transports: []transport{rest}, featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "bytes"}: true,
				{Path: "cloud.google.com/go/longrunning"}: true,
				{Path: "fmt"}:                    true,
				{Path: "github.com/google/uuid"}: true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Name: "longrunningpb", Path: "cloud.google.com/go/longrunning/autogen/longrunningpb"}: true,
				{Name: "trace", Path: "go.opentelemetry.io/otel/trace"}:                                true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                                      true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:                                 true,
			},
		},
		{
			name:   "http_body_rpc",
			method: httpBodyRPC,
			cfg:    &generatorConfig{featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "bytes"}: true,
				{Path: "fmt"}:   true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Path: "regexp"}:  true,
				{Path: "strings"}: true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}:                 true,
				{Name: "httpbodypb", Path: "google.golang.org/genproto/googleapis/api/httpbody"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:                           true,
			},
		},
		{
			name:   "update_rpc",
			method: updateRPC,
			cfg:    &generatorConfig{restNumericEnum: true, featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "bytes"}: true,
				{Path: "fmt"}:   true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "numeric_enum_rpc",
			method: numericEnumRPC,
			cfg:    &generatorConfig{restNumericEnum: true, featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "fmt"}: true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
		{
			name:   "string_enum_rpc",
			method: stringEnumRPC,
			cfg:    &generatorConfig{restNumericEnum: false, featureEnablement: map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}},
			imports: map[pbinfo.ImportSpec]bool{
				{Path: "fmt"}: true,
				{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
				{Path: "net/url"}: true,
				{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
				{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
				{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
			},
		},
	} {
		t.Run(fmt.Sprintf("%s_%s", t.Name(), tst.name), func(t *testing.T) {
			s.Method = []*descriptorpb.MethodDescriptorProto{tst.method}
			g.cfg = tst.cfg
			g.imports = make(map[pbinfo.ImportSpec]bool)
			g.cfg.APIServiceConfig = &serviceconfig.Service{
				Http: &annotations.Http{
					Rules: []*annotations.HttpRule{
						{
							Selector: "google.longrunning.Operations.GetOperation",
							Pattern: &annotations.HttpRule_Get{
								Get: "/v1beta1/{name=projects/*/locations/*/operations/*}",
							},
						},
					},
				},
				Publishing: &annotations.Publishing{
					MethodSettings: []*annotations.MethodSettings{
						{
							Selector: "google.cloud.foo.v1.FooService.UnaryRPC",
							AutoPopulatedFields: []string{
								"request_id",
							},
						},
						{
							Selector: "google.cloud.foo.v1.FooService.EmptyRPC",
							AutoPopulatedFields: []string{
								"request_id",
							},
						},
						{
							Selector: "google.cloud.foo.v1.FooService.LongrunningRPC",
							AutoPopulatedFields: []string{
								"request_id",
							},
						},
					},
				},
			}

			if err := g.genRESTMethod("Foo", s, tst.method); err != nil {
				t.Fatal(err)
			}

			if err := g.genOperationBuilders(s, "Foo"); err != nil {
				t.Error(err)
			}

			if diff := cmp.Diff(g.imports, tst.imports); diff != "" {
				t.Errorf("TestGenRESTMethod(%s): imports got(-),want(+):\n%s", tst.name, diff)
			}

			txtdiff.Diff(t, g.pt.String(), filepath.Join("testdata", fmt.Sprintf("rest_%s.want", tst.method.GetName())))
			g.reset()
			g.aux.methodToWrapper = make(map[*descriptorpb.MethodDescriptorProto]operationWrapper)
			g.aux.opWrappers = make(map[string]operationWrapper)
		})
	}
}

func TestPagingRESTCall_NoOpenTelemetry(t *testing.T) {
	const pkg = "google.cloud.foo.v1"
	foo := &descriptorpb.DescriptorProto{Name: proto.String("Foo")}
	foofqn := fmt.Sprintf(".%s.Foo", pkg)
	pagedFooReq := &descriptorpb.DescriptorProto{
		Name: proto.String("PagedFooRequest"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("page_size"), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
			{Name: proto.String("page_token"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}
	pagedFooReqFQN := fmt.Sprintf(".%s.PagedFooRequest", pkg)
	pagedFooRes := &descriptorpb.DescriptorProto{
		Name: proto.String("PagedFooResponse"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:     proto.String("foos"),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
				TypeName: proto.String(foofqn),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
			},
			{Name: proto.String("next_page_token"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}
	pagedFooResFQN := fmt.Sprintf(".%s.PagedFooResponse", pkg)

	pagingRPCOpt := &descriptorpb.MethodOptions{}
	proto.SetExtension(pagingRPCOpt, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{Get: "/v1/foo"},
	})
	pagingRPC := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("PagingRPC"),
		InputType:  proto.String(pagedFooReqFQN),
		OutputType: proto.String(pagedFooResFQN),
		Options:    pagingRPCOpt,
	}

	s := &descriptorpb.ServiceDescriptorProto{
		Name:    proto.String("FooService"),
		Method:  []*descriptorpb.MethodDescriptorProto{pagingRPC},
		Options: &descriptorpb.ServiceOptions{},
	}
	proto.SetExtension(s.Options, annotations.E_DefaultHost, "foo.googleapis.com")
	f := &descriptorpb.FileDescriptorProto{
		Package: proto.String(pkg),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("google.golang.org/genproto/cloud/foo/v1;foo"),
		},
		Service: []*descriptorpb.ServiceDescriptorProto{s},
	}

	g := &generator{
		aux:     &auxTypes{iters: map[string]*iterType{}},
		cfg:     &generatorConfig{featureEnablement: map[featureID]struct{}{}},
		imports: map[pbinfo.ImportSpec]bool{},
		descInfo: pbinfo.Info{
			ParentFile: map[protoreflect.ProtoMessage]*descriptorpb.FileDescriptorProto{
				foo:         f,
				s:           f,
				pagedFooReq: f,
				pagedFooRes: f,
			},
			ParentElement: map[pbinfo.ProtoType]pbinfo.ProtoType{
				pagingRPC: s,
			},
			Type: map[string]pbinfo.ProtoType{
				foofqn:         foo,
				pagedFooReqFQN: pagedFooReq,
				pagedFooResFQN: pagedFooRes,
			},
		},
	}

	if err := g.genRESTMethod("Foo", s, pagingRPC); err != nil {
		t.Fatal(err)
	}

	wantImports := map[pbinfo.ImportSpec]bool{
		{Path: "math"}:    true,
		{Path: "net/url"}: true,
		{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
		{Path: "fmt"}:                                                    true,
		{Path: "google.golang.org/api/iterator"}:                         true,
		{Path: "google.golang.org/protobuf/proto"}:                       true,
		{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
	}
	if diff := cmp.Diff(g.imports, wantImports); diff != "" {
		t.Errorf("imports got(-),want(+):\n%s", diff)
	}

	got := g.pt.String()
	for _, forbidden := range []string{"callctx.WithTelemetryContext", "gax.IsFeatureEnabled"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("generated code unexpectedly contains %q when OpenTelemetryAttributesFeature is disabled:\n%s", forbidden, got)
		}
	}
	wantCallOpts := "opts = append((*c.CallOptions).PagingRPC[0:len((*c.CallOptions).PagingRPC):len((*c.CallOptions).PagingRPC)], opts...)"
	if !strings.Contains(got, wantCallOpts) {
		t.Errorf("generated code missing %q:\n%s", wantCallOpts, got)
	}
}

func TestPagingRESTCall_RequestHeaders(t *testing.T) {
	const pkg = "google.cloud.foo.v1"
	foo := &descriptorpb.DescriptorProto{Name: proto.String("Foo")}
	fooFQN := fmt.Sprintf(".%s.Foo", pkg)
	filterMsg := &descriptorpb.DescriptorProto{
		Name: proto.String("FooFilter"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("location"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}
	filterFQN := fmt.Sprintf(".%s.FooFilter", pkg)
	listReq := &descriptorpb.DescriptorProto{
		Name: proto.String("ListFoosRequest"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("parent"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
			{
				Name:     proto.String("filter"),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
				TypeName: proto.String(filterFQN),
			},
			{Name: proto.String("page_size"), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
			{Name: proto.String("page_token"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}
	listReqFQN := fmt.Sprintf(".%s.ListFoosRequest", pkg)
	listRes := &descriptorpb.DescriptorProto{
		Name: proto.String("ListFoosResponse"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name:     proto.String("foos"),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
				TypeName: proto.String(fooFQN),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
			},
			{Name: proto.String("next_page_token"), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}
	listResFQN := fmt.Sprintf(".%s.ListFoosResponse", pkg)

	baseImports := map[pbinfo.ImportSpec]bool{
		{Path: "math"}:    true,
		{Path: "net/url"}: true,
		{Path: "google.golang.org/protobuf/encoding/protojson"}: true,
		{Path: "fmt"}:                                                    true,
		{Path: "google.golang.org/api/iterator"}:                         true,
		{Path: "google.golang.org/protobuf/proto"}:                       true,
		{Name: "foopb", Path: "google.golang.org/genproto/cloud/foo/v1"}: true,
		{Path: "github.com/googleapis/gax-go/v2/callctx"}:                true,
		{Name: "gax", Path: "github.com/googleapis/gax-go/v2"}:           true,
	}

	for _, tc := range []struct {
		name            string
		httpRule        *annotations.HttpRule
		routingRule     *annotations.RoutingRule
		orderedRouting  bool
		extraImports    []pbinfo.ImportSpec
		wantHeaderBlock string
	}{
		{
			name: "implicit_http_path_param",
			httpRule: &annotations.HttpRule{
				Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*}/foos"},
			},
			wantHeaderBlock: strings.Join([]string{
				`		hds := []string{"x-goog-request-params", fmt.Sprintf("%s=%v", "parent", url.QueryEscape(req.GetParent()))}`,
				``,
				`		hds = append(c.xGoogHeaders, hds...)`,
				`		hds = append(hds, "Content-Type", "application/json")`,
				`		headers := gax.BuildHeaders(ctx, hds...)`,
			}, "\n"),
		},
		{
			name: "implicit_additional_bindings_dedup",
			httpRule: &annotations.HttpRule{
				Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*}/foos"},
				AdditionalBindings: []*annotations.HttpRule{
					{
						Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*/locations/*}/foos"},
					},
				},
			},
			wantHeaderBlock: strings.Join([]string{
				`		hds := []string{"x-goog-request-params", fmt.Sprintf("%s=%v", "parent", url.QueryEscape(req.GetParent()))}`,
				``,
				`		hds = append(c.xGoogHeaders, hds...)`,
				`		hds = append(hds, "Content-Type", "application/json")`,
				`		headers := gax.BuildHeaders(ctx, hds...)`,
			}, "\n"),
		},
		{
			name: "implicit_multiple_and_nested_path_params",
			httpRule: &annotations.HttpRule{
				Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*}/locations/{filter.location=*}/foos"},
			},
			wantHeaderBlock: strings.Join([]string{
				`		hds := []string{"x-goog-request-params", fmt.Sprintf("%s=%v&%s=%v", "parent", url.QueryEscape(req.GetParent()), "filter.location", url.QueryEscape(req.GetFilter().GetLocation()))}`,
				``,
				`		hds = append(c.xGoogHeaders, hds...)`,
				`		hds = append(hds, "Content-Type", "application/json")`,
				`		headers := gax.BuildHeaders(ctx, hds...)`,
			}, "\n"),
		},
		{
			name: "dynamic_routing_supersedes_implicit",
			httpRule: &annotations.HttpRule{
				Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*}/foos"},
			},
			routingRule: &annotations.RoutingRule{
				RoutingParameters: []*annotations.RoutingParameter{
					{
						Field:        "parent",
						PathTemplate: "{routing_id=projects/*}",
					},
				},
			},
			extraImports: []pbinfo.ImportSpec{
				{Path: "regexp"},
				{Path: "strings"},
			},
			wantHeaderBlock: strings.Join([]string{
				`		routingHeaders := ""`,
				`		routingHeadersMap := make(map[string]string)`,
				`		if reg := regexp.MustCompile("(?P<routing_id>projects/[^/]+)"); reg.MatchString(req.GetParent()) && len(url.QueryEscape(reg.FindStringSubmatch(req.GetParent())[1])) > 0 {`,
				`			routingHeadersMap["routing_id"] = url.QueryEscape(reg.FindStringSubmatch(req.GetParent())[1])`,
				`		}`,
				`		for headerName, headerValue := range routingHeadersMap {`,
				`			routingHeaders = fmt.Sprintf("%s%s=%s&", routingHeaders, headerName, headerValue)`,
				`		}`,
				`		routingHeaders = strings.TrimSuffix(routingHeaders, "&")`,
				`		hds := []string{"x-goog-request-params", routingHeaders}`,
				``,
				`		hds = append(c.xGoogHeaders, hds...)`,
				`		hds = append(hds, "Content-Type", "application/json")`,
				`		headers := gax.BuildHeaders(ctx, hds...)`,
			}, "\n"),
		},
		{
			name: "dynamic_routing_ordered_last_one_wins",
			httpRule: &annotations.HttpRule{
				Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*}/foos"},
			},
			routingRule: &annotations.RoutingRule{
				RoutingParameters: []*annotations.RoutingParameter{
					{
						Field:        "parent",
						PathTemplate: "{routing_id=projects/*}",
					},
					{
						Field:        "parent",
						PathTemplate: "{routing_id=projects/*/locations/*}",
					},
					{
						Field:        "filter.location",
						PathTemplate: "{location=*}",
					},
				},
			},
			orderedRouting: true,
			extraImports: []pbinfo.ImportSpec{
				{Path: "regexp"},
				{Path: "strings"},
			},
			wantHeaderBlock: strings.Join([]string{
				`		routingHeaders := ""`,
				`		routingHeadersMap := make(map[string]string)`,
				`		if reg := regexp.MustCompile("(?P<routing_id>projects/[^/]+)"); reg.MatchString(req.GetParent()) && len(url.QueryEscape(reg.FindStringSubmatch(req.GetParent())[1])) > 0 {`,
				`			routingHeadersMap["routing_id"] = url.QueryEscape(reg.FindStringSubmatch(req.GetParent())[1])`,
				`		}`,
				`		if reg := regexp.MustCompile("(?P<routing_id>projects/[^/]+/locations/[^/]+)"); reg.MatchString(req.GetParent()) && len(url.QueryEscape(reg.FindStringSubmatch(req.GetParent())[1])) > 0 {`,
				`			routingHeadersMap["routing_id"] = url.QueryEscape(reg.FindStringSubmatch(req.GetParent())[1])`,
				`		}`,
				`		if reg := regexp.MustCompile("(?P<location>.*)"); reg.MatchString(req.GetFilter().GetLocation()) && len(url.QueryEscape(reg.FindStringSubmatch(req.GetFilter().GetLocation())[1])) > 0 {`,
				`			routingHeadersMap["location"] = url.QueryEscape(reg.FindStringSubmatch(req.GetFilter().GetLocation())[1])`,
				`		}`,
				`		if headerValue, ok := routingHeadersMap["routing_id"]; ok {`,
				`			routingHeaders = fmt.Sprintf("%s%s=%s&", routingHeaders, "routing_id", headerValue)`,
				`			delete(routingHeadersMap, "routing_id")`,
				`		}`,
				`		if headerValue, ok := routingHeadersMap["routing_id"]; ok {`,
				`			routingHeaders = fmt.Sprintf("%s%s=%s&", routingHeaders, "routing_id", headerValue)`,
				`			delete(routingHeadersMap, "routing_id")`,
				`		}`,
				`		if headerValue, ok := routingHeadersMap["location"]; ok {`,
				`			routingHeaders = fmt.Sprintf("%s%s=%s&", routingHeaders, "location", headerValue)`,
				`			delete(routingHeadersMap, "location")`,
				`		}`,
				`		routingHeaders = strings.TrimSuffix(routingHeaders, "&")`,
				`		hds := []string{"x-goog-request-params", routingHeaders}`,
				``,
				`		hds = append(c.xGoogHeaders, hds...)`,
				`		hds = append(hds, "Content-Type", "application/json")`,
				`		headers := gax.BuildHeaders(ctx, hds...)`,
			}, "\n"),
		},
		{
			name: "empty_routing_rule_suppresses_implicit",
			httpRule: &annotations.HttpRule{
				Pattern: &annotations.HttpRule_Get{Get: "/v1/{parent=projects/*}/foos"},
			},
			routingRule: &annotations.RoutingRule{},
			wantHeaderBlock: strings.Join([]string{
				`		hds := append(c.xGoogHeaders, "Content-Type", "application/json")`,
				`		headers := gax.BuildHeaders(ctx, hds...)`,
			}, "\n"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			methodOpts := &descriptorpb.MethodOptions{}
			proto.SetExtension(methodOpts, annotations.E_Http, tc.httpRule)
			if tc.routingRule != nil {
				proto.SetExtension(methodOpts, annotations.E_Routing, tc.routingRule)
			}
			listRPC := &descriptorpb.MethodDescriptorProto{
				Name:       proto.String("ListFoos"),
				InputType:  proto.String(listReqFQN),
				OutputType: proto.String(listResFQN),
				Options:    methodOpts,
			}
			s := &descriptorpb.ServiceDescriptorProto{
				Name:    proto.String("FooService"),
				Method:  []*descriptorpb.MethodDescriptorProto{listRPC},
				Options: &descriptorpb.ServiceOptions{},
			}
			proto.SetExtension(s.Options, annotations.E_DefaultHost, "foo.googleapis.com")
			f := &descriptorpb.FileDescriptorProto{
				Package: proto.String(pkg),
				Options: &descriptorpb.FileOptions{
					GoPackage: proto.String("google.golang.org/genproto/cloud/foo/v1;foo"),
				},
				Service: []*descriptorpb.ServiceDescriptorProto{s},
			}

			features := map[featureID]struct{}{OpenTelemetryAttributesFeature: {}}
			if tc.orderedRouting {
				features[OrderedRoutingHeadersFeature] = struct{}{}
			}
			g := &generator{
				aux:     &auxTypes{iters: map[string]*iterType{}},
				cfg:     &generatorConfig{featureEnablement: features},
				imports: map[pbinfo.ImportSpec]bool{},
				descInfo: pbinfo.Info{
					ParentFile: map[protoreflect.ProtoMessage]*descriptorpb.FileDescriptorProto{
						foo:       f,
						filterMsg: f,
						s:         f,
						listRPC:   f,
						listReq:   f,
						listRes:   f,
					},
					ParentElement: map[pbinfo.ProtoType]pbinfo.ProtoType{
						listRPC: s,
					},
					Type: map[string]pbinfo.ProtoType{
						fooFQN:     foo,
						filterFQN:  filterMsg,
						listReqFQN: listReq,
						listResFQN: listRes,
					},
				},
			}

			httpPattern := tc.httpRule.GetGet()
			if err := g.genRESTMethod("Foo", s, listRPC); err != nil {
				t.Fatalf("genRESTMethod(%q, routing=%v, ordered=%v) returned unexpected error: %v", httpPattern, tc.routingRule != nil, tc.orderedRouting, err)
			}

			wantImports := maps.Clone(baseImports)
			for _, imp := range tc.extraImports {
				wantImports[imp] = true
			}
			if diff := cmp.Diff(wantImports, g.imports); diff != "" {
				t.Errorf("genRESTMethod(%q, routing=%v, ordered=%v) imports diff (-want +got):\n%s", httpPattern, tc.routingRule != nil, tc.orderedRouting, diff)
			}

			formattedBytes, err := format.Source([]byte("package p\n\n" + g.pt.String()))
			if err != nil {
				t.Fatalf("format.Source(genRESTMethod(%q, routing=%v, ordered=%v)) failed: %v\nsource:\n%s", httpPattern, tc.routingRule != nil, tc.orderedRouting, err, g.pt.String())
			}
			got := string(formattedBytes)

			const (
				fetchMarker  = "it.InternalFetch = func("
				headerMarker = "\t\t// Build HTTP headers from client and context metadata.\n"
				invokeMarker = "\n\t\te := gax.Invoke("
			)
			fetchIdx := strings.Index(got, fetchMarker)
			headerIdx := strings.Index(got, headerMarker)
			invokeIdx := strings.Index(got, invokeMarker)
			if fetchIdx == -1 || headerIdx == -1 || invokeIdx == -1 || !(fetchIdx < headerIdx && headerIdx < invokeIdx) {
				t.Fatalf("genRESTMethod(%q, routing=%v, ordered=%v) indices = (fetch=%d, header=%d, invoke=%d), want 0 <= fetch < header < invoke:\n%s",
					httpPattern, tc.routingRule != nil, tc.orderedRouting, fetchIdx, headerIdx, invokeIdx, got)
			}

			gotHeaderBlock := got[headerIdx+len(headerMarker) : invokeIdx]
			if diff := cmp.Diff(tc.wantHeaderBlock, gotHeaderBlock); diff != "" {
				t.Errorf("genRESTMethod(%q, routing=%v, ordered=%v) header block diff (-want +got):\n%s", httpPattern, tc.routingRule != nil, tc.orderedRouting, diff)
			}

			const assignHeader = "httpReq.Header = headers"
			assignIdx := strings.Index(got[invokeIdx:], assignHeader)
			if assignIdx == -1 {
				t.Errorf("genRESTMethod(%q, routing=%v, ordered=%v) gax.Invoke body:\n%s\nmissing %q", httpPattern, tc.routingRule != nil, tc.orderedRouting, got[invokeIdx:], assignHeader)
			}
		})
	}
}
