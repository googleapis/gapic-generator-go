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

// TODO(pongad): maybe move markdown stuff into its own package
// once we have a proper import path.

package gengapic

import (
	"testing"

	"github.com/googleapis/gapic-generator-go/internal/pbinfo"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestMDPlain(t *testing.T) {
	for _, tst := range []struct {
		in, want string
	}{
		{
			in:   "plain text",
			want: "plain text",
		},
		{
			in:   "code `and` plain text",
			want: "code and plain text",
		},
		{
			in:   "link to [a search engine](https://www.google.com)",
			want: "link to a search engine (at https://www.google.com)",
		},
		{
			in:   "paragraph\n\nanother paragraph",
			want: "paragraph\n\nanother paragraph",
		},
		{
			in:   "<b>html</b> <a href=\"/link/to/some#thing\">value</a> <br> test",
			want: "html value (at /link/to/some#thing) \n test",
		},
		{
			in:   "not <actually: html, just some> docs",
			want: "not <actually: html, just some> docs",
		},
		{
			// basic list
			in:   "List:\n- item1\n- item2",
			want: "List:\n\n  item1\n\n  item2",
		},
		{
			// list with nested list
			in:   "List:\n* item1\n  * item2",
			want: "List:\n\n  item1\n\n    item2",
		},
		{
			// list with nested list, inline code and following text
			in:   "List:\n* item1\nabc\n  * item2\n`def`, ghi\n\ndone",
			want: "List:\n\n  item1\n  abc\n\n    item2\n    def, ghi\n\ndone",
		},
		{
			// ignore headings
			in:   "## Heading",
			want: "Heading",
		},
		{
			in:   "html <a href=\"/link/to/some#thing\">\n with a softbreak</a> <br> test",
			want: "html with a softbreak (at /link/to/some#thing) \n test",
		},
		{
			in:   "html <a \n  href=\"/link/to/some#thing\">\n with a linebreak in tag</a> <br> test",
			want: "html with a linebreak in tag (at /link/to/some#thing) \n test",
		},
		{
			in:   "link to [a search engine](https://www.google.com) with request type [Search][foo.bar_baz.v1.Search], [biz][][buz][baz].",
			want: "link to a search engine (at https://www.google.com) with request type Search, bizbuz.",
		},
		{
			in:   "See https://example.com/docs for details.",
			want: "See https://example.com/docs for details.",
		},
		{
			in:   "See [ListLocationsRequest.name][google.cloud.location.ListLocationsRequest.name] and [Pages][google.cloud.dialogflow.cx.v3.Page].",
			want: "See ListLocationsRequest.name and Pages.",
		},
	} {
		got := mdPlain(tst.in)
		if got != tst.want {
			t.Errorf("MDPlain(%q)=%q, want %q", tst.in, got, tst.want)
		}
	}
}

func TestMDPlainWithRefs(t *testing.T) {
	smFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("google/cloud/secretmanager/v1/resources.proto"),
		Package: proto.String("google.cloud.secretmanager.v1"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("cloud.google.com/go/secretmanager/apiv1/secretmanagerpb;secretmanagerpb"),
		},
	}
	kmsFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("google/cloud/kms/v1/resources.proto"),
		Package: proto.String("google.cloud.kms.v1"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("cloud.google.com/go/kms/apiv1/kmspb;kmspb"),
		},
	}
	v0File := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("google/cloud/foo/v1beta0/foo.proto"),
		Package: proto.String("google.cloud.foo.v1beta0"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("cloud.google.com/go/foo/apiv1beta0/foopb;foopb"),
		},
	}

	secretMsg := &descriptorpb.DescriptorProto{Name: proto.String("Secret")}
	replMsg := &descriptorpb.DescriptorProto{Name: proto.String("Replication")}
	keyMsg := &descriptorpb.DescriptorProto{Name: proto.String("CryptoKey")}
	barMsg := &descriptorpb.DescriptorProto{Name: proto.String("Bar")}

	g := &generator{
		descInfo: pbinfo.Info{
			ParentFile: map[proto.Message]*descriptorpb.FileDescriptorProto{
				secretMsg: smFile,
				keyMsg:    kmsFile,
				barMsg:    v0File,
			},
			ParentElement: map[pbinfo.ProtoType]pbinfo.ProtoType{
				replMsg: secretMsg,
			},
			Type: map[string]pbinfo.ProtoType{
				".google.cloud.secretmanager.v1.Secret":             secretMsg,
				".google.cloud.secretmanager.v1.Secret.Replication": replMsg,
				".google.cloud.kms.v1.CryptoKey":                    keyMsg,
				".google.cloud.foo.v1beta0.Bar":                     barMsg,
			},
		},
		imports: map[pbinfo.ImportSpec]bool{
			{Path: "cloud.google.com/go/secretmanager/apiv1/secretmanagerpb", Name: "secretmanagerpb"}: true,
			{Path: "cloud.google.com/go/foo/apiv1beta0/foopb", Name: "foopb"}:                          true,
		},
	}

	for _, tst := range []struct {
		name, in, want string
	}{
		{
			name: "imported type",
			in:   "Lists [Secrets][google.cloud.secretmanager.v1.Secret].",
			want: "Lists [secretmanagerpb.Secret].",
		},
		{
			name: "imported nested type",
			in:   "See [Replication][google.cloud.secretmanager.v1.Secret.Replication].",
			want: "See [secretmanagerpb.Secret_Replication].",
		},
		{
			name: "digit zero in package",
			in:   "Uses [Bar][google.cloud.foo.v1beta0.Bar].",
			want: "Uses [foopb.Bar].",
		},
		{
			name: "unimported type falls back to text",
			in:   "Encrypted with [CryptoKey][google.cloud.kms.v1.CryptoKey].",
			want: "Encrypted with CryptoKey.",
		},
		{
			name: "unknown and shorthand refs fall back to text",
			in:   "See [Unknown][foo.bar.Unknown] and [Secret][].",
			want: "See Unknown and Secret.",
		},
		{
			name: "bullet list items stay plain text",
			in:   "Objects:\n* [Secret][google.cloud.secretmanager.v1.Secret]",
			want: "Objects:\n\n  Secret",
		},
		{
			name: "trailing letter falls back to plain text",
			in:   "Lists [Secret][google.cloud.secretmanager.v1.Secret]s.",
			want: "Lists Secrets.",
		},
		{
			name: "possessive apostrophe still links",
			in:   "Gets a [Secret][google.cloud.secretmanager.v1.Secret]'s metadata.",
			want: "Gets a [secretmanagerpb.Secret]'s metadata.",
		},
		{
			name: "map entry falls back to text",
			in:   "See [LabelsEntry][google.cloud.secretmanager.v1.Secret.LabelsEntry].",
			want: "See LabelsEntry.",
		},
	} {
		t.Run(tst.name, func(t *testing.T) {
			if got := mdPlainWithRefs(tst.in, g.resolveProtoRef); got != tst.want {
				t.Errorf("mdPlainWithRefs(%q) = %q, want %q", tst.in, got, tst.want)
			}
		})
	}
}
