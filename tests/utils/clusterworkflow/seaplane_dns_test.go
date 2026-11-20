// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	route53types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
	hypershiftv1beta1 "github.com/openshift/hypershift/api/hypershift/v1beta1"
)

func TestNormalizeRoute53RecordName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "wildcard escape", in: `\052.apps.sp-basic.hypershift.local.`, want: "*.apps.sp-basic.hypershift.local."},
		{name: "no trailing dot", in: "api.sp-basic.hypershift.local", want: "api.sp-basic.hypershift.local."},
		{name: "mixed case", in: "API.SP-BASIC.HYPERSHIFT.LOCAL.", want: "api.sp-basic.hypershift.local."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeRoute53RecordName(tt.in); got != tt.want {
				t.Fatalf("normalizeRoute53RecordName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSeaplaneRequiredDNSRecords(t *testing.T) {
	got := seaplaneRequiredDNSRecords("sp-basic")
	want := []string{
		"api.sp-basic.hypershift.local.",
		"*.apps.sp-basic.hypershift.local.",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if name := seaplanePrivateHostedZoneName("sp-basic"); name != "sp-basic.hypershift.local." {
		t.Fatalf("private zone name = %q", name)
	}
}

func TestMissingDNSRecords(t *testing.T) {
	records := []route53types.ResourceRecordSet{
		{Name: aws.String("api.sp-basic.hypershift.local."), Type: route53types.RRTypeCname},
		{Name: aws.String(`\052.other.sp-basic.hypershift.local.`), Type: route53types.RRTypeCname},
	}
	missing := missingDNSRecords(records, seaplaneRequiredDNSRecords("sp-basic"))
	if len(missing) != 1 || missing[0] != "*.apps.sp-basic.hypershift.local." {
		t.Fatalf("missing = %v, want only the apps wildcard", missing)
	}
}

func TestHostedZoneUsesVPC(t *testing.T) {
	vpcs := []route53types.VPC{
		{VPCId: aws.String("vpc-07ec7843934ee376b")},
	}
	if !hostedZoneUsesVPC(vpcs, "vpc-07ec7843934ee376b") {
		t.Fatal("expected the current VPC to match")
	}
	if hostedZoneUsesVPC(vpcs, "vpc-0ca5afae9343011f1") {
		t.Fatal("did not expect the stale VPC to match")
	}
}

func TestSeaplaneClusterVPCAndSubnet(t *testing.T) {
	subnetID := "subnet-012e10c20a65d30ec"
	cluster := &v1alpha1.Cluster{
		Spec: v1alpha1.ClusterSpec{
			HostedCluster: v1alpha1.HostedClusterSpecPassthrough{
				Platform: v1alpha1.PlatformSpec{
					AWS: &v1alpha1.AWSPlatformSpec{
						Region: "us-east-1",
						CloudProviderConfig: &hypershiftv1beta1.AWSCloudProviderConfig{
							VPC:    "vpc-07ec7843934ee376b",
							Subnet: &hypershiftv1beta1.AWSResourceReference{ID: &subnetID},
						},
					},
				},
			},
		},
	}
	vpcID, gotSubnetID, err := seaplaneClusterVPCAndSubnet(cluster)
	if err != nil {
		t.Fatal(err)
	}
	if vpcID != "vpc-07ec7843934ee376b" || gotSubnetID != subnetID {
		t.Fatalf("got vpc=%q subnet=%q", vpcID, gotSubnetID)
	}
}
