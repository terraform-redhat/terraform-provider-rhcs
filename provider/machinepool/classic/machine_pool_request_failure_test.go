// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package classic

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	. "github.com/onsi/ginkgo/v2/dsl/core"  // nolint
	. "github.com/onsi/ginkgo/v2/dsl/table" // nolint
	. "github.com/onsi/gomega"              // nolint
	sdk "github.com/openshift-online/ocm-sdk-go"
	sdktesting "github.com/openshift-online/ocm-sdk-go/testing"
)

// These tests cover failures where OCM never answers, so there is no HTTP status
// to inspect. They must not be mistaken for the machine pool being gone.
var _ = Describe("Classic Machine Pool requests without a response", func() {
	var (
		connection *sdk.Connection
		pool       *MachinePoolResource
		state      tfsdk.State
	)

	BeforeEach(func() {
		ctx := context.Background()
		server, ca := sdktesting.MakeTCPTLSServer()
		var err error
		connection, err = sdk.NewConnectionBuilder().
			URL(server.URL()).
			TrustedCAFile(ca).
			Tokens(sdktesting.MakeTokenString("Bearer", 10*time.Minute)).
			RetryLimit(0).
			BuildContext(ctx)
		Expect(err).NotTo(HaveOccurred())

		// Stop the server so that every request fails before a response arrives:
		server.Close()

		pool = &MachinePoolResource{
			clusterCollection: connection.ClustersMgmt().V1().Clusters(),
		}
		schemaResponse := &resource.SchemaResponse{}
		pool.Schema(ctx, resource.SchemaRequest{}, schemaResponse)
		Expect(schemaResponse.Diagnostics.HasError()).To(BeFalse())
		state = tfsdk.State{
			Schema: schemaResponse.Schema,
			Raw:    tftypes.NewValue(schemaResponse.Schema.Type().TerraformType(ctx), nil),
		}
		Expect(state.SetAttribute(ctx, path.Root("cluster"), "123").HasError()).To(BeFalse())
		Expect(state.SetAttribute(ctx, path.Root("id"), "pool1").HasError()).To(BeFalse())
	})

	AfterEach(func() {
		Expect(connection.Close()).To(Succeed())
	})

	expiredContext := func() (context.Context, context.CancelFunc) {
		return context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	}
	activeContext := func() (context.Context, context.CancelFunc) {
		return context.WithCancel(context.Background())
	}

	DescribeTable("keeps the pool in the state when the refresh fails",
		func(newContext func() (context.Context, context.CancelFunc)) {
			ctx, cancel := newContext()
			defer cancel()
			response := &resource.ReadResponse{State: state}
			pool.Read(ctx, resource.ReadRequest{State: state}, response)
			Expect(response.Diagnostics.HasError()).To(BeTrue())
			Expect(response.State.Raw.IsNull()).To(BeFalse())
		},
		Entry("because the server is unreachable", activeContext),
		Entry("because the deadline has passed", expiredContext),
	)

	DescribeTable("keeps the pool in the state when the delete fails",
		func(newContext func() (context.Context, context.CancelFunc)) {
			ctx, cancel := newContext()
			defer cancel()
			response := &resource.DeleteResponse{State: state}
			pool.Delete(ctx, resource.DeleteRequest{State: state}, response)
			Expect(response.Diagnostics.HasError()).To(BeTrue())
			Expect(response.State.Raw.IsNull()).To(BeFalse())
		},
		Entry("because the server is unreachable", activeContext),
		Entry("because the deadline has passed", expiredContext),
	)
})
