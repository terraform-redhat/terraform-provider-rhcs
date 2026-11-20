// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	route53types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/log"
)

const (
	seaplaneHypershiftDNSDomain = "hypershift.local"
	seaplaneDNSRecordTTL        = int64(300)
)

// ensureSeaplaneClusterPrivateDNS makes sure the private hosted zone attached
// to the cluster VPC contains the API and apps wildcard CNAMEs used by node
// ignition. Recreated clusters can leave a stale same-name hosted zone on an
// old VPC; Route53 then has two private zones with the same name, and the
// current VPC's zone can be empty. Nodes then boot but never register because
// ignition-server.apps.<cluster>.hypershift.local does not resolve.
func ensureSeaplaneClusterPrivateDNS(ctx context.Context, cluster *v1alpha1.Cluster) error {
	if cluster == nil {
		return fmt.Errorf("cluster is required")
	}
	clusterName := strings.TrimSpace(cluster.Name)
	if clusterName == "" {
		return fmt.Errorf("cluster name is required")
	}
	vpcID, subnetID, err := seaplaneClusterVPCAndSubnet(cluster)
	if err != nil {
		return err
	}

	awsConfig, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS config: %w", err)
	}
	if vpcID == "" {
		if subnetID == "" {
			return fmt.Errorf("seaplane cluster %q exposes neither a VPC nor a subnet", clusterName)
		}
		vpcID, err = vpcIDFromSubnet(subnetID, cluster.Spec.HostedCluster.Platform.AWS.Region)
		if err != nil {
			return err
		}
	}
	ec2Client := ec2.NewFromConfig(awsConfig)

	route53Client := route53.NewFromConfig(awsConfig)
	zoneName := seaplanePrivateHostedZoneName(clusterName)
	zones, err := seaplanePrivateHostedZones(ctx, route53Client, zoneName)
	if err != nil {
		return err
	}
	currentZone, staleZones, err := splitSeaplaneHostedZones(ctx, route53Client, zones, vpcID)
	if err != nil {
		return err
	}
	if currentZone == nil {
		return fmt.Errorf(
			"no private hosted zone %q is associated with VPC %q; re-create the cluster or associate the zone",
			zoneName,
			vpcID,
		)
	}

	required := seaplaneRequiredDNSRecords(clusterName)
	currentRecords, err := listRoute53Records(ctx, route53Client, aws.ToString(currentZone.Id))
	if err != nil {
		return fmt.Errorf("list records in private hosted zone %q: %w", zoneName, err)
	}
	missing := missingDNSRecords(currentRecords, required)
	if len(missing) == 0 {
		return nil
	}

	changes, err := seaplaneDNSRepairChanges(ctx, route53Client, ec2Client, vpcID, staleZones, missing)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return fmt.Errorf(
			"private hosted zone %q is missing %v and no source record or VPC endpoint DNS name was found",
			zoneName,
			missing,
		)
	}
	if _, err := route53Client.ChangeResourceRecordSets(ctx, &route53.ChangeResourceRecordSetsInput{
		HostedZoneId: aws.String(aws.ToString(currentZone.Id)),
		ChangeBatch:  &route53types.ChangeBatch{Changes: changes},
	}); err != nil {
		return fmt.Errorf("repair private hosted zone %q for VPC %q: %w", zoneName, vpcID, err)
	}
	log.Logger.Infof("Repaired Seaplane cluster %q private DNS in zone %q for VPC %q", clusterName, zoneName, vpcID)

	updated, err := listRoute53Records(ctx, route53Client, aws.ToString(currentZone.Id))
	if err != nil {
		return fmt.Errorf("verify records in private hosted zone %q: %w", zoneName, err)
	}
	if remaining := missingDNSRecords(updated, required); len(remaining) > 0 {
		return fmt.Errorf("private hosted zone %q still misses records %v after repair", zoneName, remaining)
	}
	return nil
}

func seaplaneClusterVPCAndSubnet(cluster *v1alpha1.Cluster) (vpcID, subnetID string, err error) {
	awsPlatform := cluster.Spec.HostedCluster.Platform.AWS
	if awsPlatform == nil {
		return "", "", fmt.Errorf("seaplane cluster %q has no AWS platform configuration", cluster.Name)
	}
	if config := awsPlatform.CloudProviderConfig; config != nil {
		vpcID = strings.TrimSpace(config.VPC)
		if config.Subnet != nil && config.Subnet.ID != nil {
			subnetID = strings.TrimSpace(*config.Subnet.ID)
		}
	}
	return vpcID, subnetID, nil
}

func seaplanePrivateHostedZoneName(clusterName string) string {
	return strings.ToLower(clusterName) + "." + seaplaneHypershiftDNSDomain + "."
}

func seaplaneRequiredDNSRecords(clusterName string) []string {
	return []string{
		normalizeRoute53RecordName("api." + clusterName + "." + seaplaneHypershiftDNSDomain + "."),
		normalizeRoute53RecordName("*.apps." + clusterName + "." + seaplaneHypershiftDNSDomain + "."),
	}
}

func seaplanePrivateHostedZones(
	ctx context.Context,
	client *route53.Client,
	zoneName string,
) ([]route53types.HostedZone, error) {
	var zones []route53types.HostedZone
	input := &route53.ListHostedZonesByNameInput{DNSName: aws.String(zoneName)}
	want := normalizeRoute53RecordName(zoneName)
	for {
		out, err := client.ListHostedZonesByName(ctx, input)
		if err != nil {
			return nil, fmt.Errorf("list hosted zones named %q: %w", zoneName, err)
		}
		for _, zone := range out.HostedZones {
			name := normalizeRoute53RecordName(aws.ToString(zone.Name))
			if name < want {
				continue
			}
			if name > want {
				return zones, nil
			}
			if zone.Config != nil && zone.Config.PrivateZone {
				zones = append(zones, zone)
			}
		}
		if !out.IsTruncated || out.NextDNSName == nil {
			return zones, nil
		}
		input.DNSName = out.NextDNSName
		input.HostedZoneId = out.NextHostedZoneId
	}
}

func splitSeaplaneHostedZones(
	ctx context.Context,
	client *route53.Client,
	zones []route53types.HostedZone,
	vpcID string,
) (*route53types.HostedZone, []route53types.HostedZone, error) {
	var current *route53types.HostedZone
	var stale []route53types.HostedZone
	for i := range zones {
		out, err := client.GetHostedZone(ctx, &route53.GetHostedZoneInput{Id: zones[i].Id})
		if err != nil {
			return nil, nil, fmt.Errorf("get hosted zone %q: %w", aws.ToString(zones[i].Name), err)
		}
		if hostedZoneUsesVPC(out.VPCs, vpcID) {
			if current == nil {
				current = &zones[i]
			}
			continue
		}
		stale = append(stale, zones[i])
	}
	return current, stale, nil
}

func hostedZoneUsesVPC(vpcs []route53types.VPC, vpcID string) bool {
	for _, vpc := range vpcs {
		if strings.EqualFold(aws.ToString(vpc.VPCId), vpcID) {
			return true
		}
	}
	return false
}

func listRoute53Records(
	ctx context.Context,
	client *route53.Client,
	zoneID string,
) ([]route53types.ResourceRecordSet, error) {
	paginator := route53.NewListResourceRecordSetsPaginator(client, &route53.ListResourceRecordSetsInput{
		HostedZoneId: aws.String(zoneID),
	})
	var records []route53types.ResourceRecordSet
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		records = append(records, page.ResourceRecordSets...)
	}
	return records, nil
}

func missingDNSRecords(records []route53types.ResourceRecordSet, required []string) []string {
	present := make(map[string]bool, len(records))
	for _, record := range records {
		present[normalizeRoute53RecordName(aws.ToString(record.Name))] = true
	}
	var missing []string
	for _, name := range required {
		if !present[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

func seaplaneDNSRepairChanges(
	ctx context.Context,
	route53Client *route53.Client,
	ec2Client *ec2.Client,
	vpcID string,
	staleZones []route53types.HostedZone,
	missing []string,
) ([]route53types.Change, error) {
	required := make(map[string]bool, len(missing))
	for _, name := range missing {
		required[name] = true
	}
	found := make(map[string]route53types.ResourceRecordSet, len(missing))
	for _, zone := range staleZones {
		records, err := listRoute53Records(ctx, route53Client, aws.ToString(zone.Id))
		if err != nil {
			return nil, fmt.Errorf("list stale hosted zone %q: %w", aws.ToString(zone.Name), err)
		}
		for _, record := range records {
			name := normalizeRoute53RecordName(aws.ToString(record.Name))
			if !required[name] {
				continue
			}
			if _, exists := found[name]; !exists {
				found[name] = record
			}
		}
	}

	var changes []route53types.Change
	var create []string
	for _, name := range missing {
		if record, ok := found[name]; ok {
			changes = append(changes, route53types.Change{
				Action:            route53types.ChangeActionUpsert,
				ResourceRecordSet: &record,
			})
			continue
		}
		create = append(create, name)
	}
	if len(create) == 0 {
		return changes, nil
	}
	target, err := seaplaneVPCEndpointDNSName(ctx, ec2Client, vpcID)
	if err != nil {
		return nil, err
	}
	for _, name := range create {
		changes = append(changes, route53types.Change{
			Action: route53types.ChangeActionUpsert,
			ResourceRecordSet: &route53types.ResourceRecordSet{
				Name: aws.String(name),
				Type: route53types.RRTypeCname,
				TTL:  aws.Int64(seaplaneDNSRecordTTL),
				ResourceRecords: []route53types.ResourceRecord{
					{Value: aws.String(target)},
				},
			},
		})
	}
	return changes, nil
}

func seaplaneVPCEndpointDNSName(ctx context.Context, client *ec2.Client, vpcID string) (string, error) {
	out, err := client.DescribeVpcEndpoints(ctx, &ec2.DescribeVpcEndpointsInput{
		Filters: []ec2types.Filter{{Name: aws.String("vpc-id"), Values: []string{vpcID}}},
	})
	if err != nil {
		return "", fmt.Errorf("describe VPC endpoints in %q: %w", vpcID, err)
	}
	for _, endpoint := range out.VpcEndpoints {
		if endpoint.State != ec2types.StateAvailable {
			continue
		}
		if !strings.Contains(aws.ToString(endpoint.ServiceName), "vpce-svc-") || len(endpoint.DnsEntries) == 0 {
			continue
		}
		return aws.ToString(endpoint.DnsEntries[0].DnsName), nil
	}
	return "", fmt.Errorf("VPC %q has no available endpoint-service DNS name", vpcID)
}

func normalizeRoute53RecordName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "\\052", "*")
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	return name
}
