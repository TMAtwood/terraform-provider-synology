package container

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/synology-community/go-synology/pkg/api/docker"
)

// Read cannot rebuild a container profile, so an import would plan a
// destructive replacement. env often carries credentials.
func TestContainerImportAndSecretSafety(t *testing.T) {
	r := NewContainerResource()
	if _, ok := r.(resource.ResourceWithImportState); ok {
		t.Error("synology_container must not be importable")
	}
	var schema resource.SchemaResponse
	r.Schema(t.Context(), resource.SchemaRequest{}, &schema)
	if !schema.Schema.Attributes["env"].IsSensitive() {
		t.Error("env must be sensitive")
	}
}

type registryListFails struct{ docker.Api }

func (registryListFails) RegistryCreate(context.Context, docker.RegistryCreateRequest) error {
	return nil
}

func (registryListFails) RegistryList(
	context.Context, docker.ListRegistryRequest,
) (*docker.ListRegistryResponse, error) {
	return nil, errors.New("list failed")
}

// A registry that DSM created must stay tracked when the read back fails.
func TestRegistryCreateKeepsStateAfterPartialFailure(t *testing.T) {
	ctx := t.Context()
	r := &RegistryResource{client: registryListFails{}}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)

	plan := tfsdk.Plan{Schema: schema.Schema}
	if diags := plan.Set(ctx, RegistryResourceModel{
		Name:           types.StringValue("ghcr"),
		URL:            types.StringValue("https://ghcr.io"),
		EnableTrustSSC: types.BoolValue(false),
		Syno:           types.BoolUnknown(),
	}); diags.HasError() {
		t.Fatal(diags)
	}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected the list failure to surface")
	}
	var got RegistryResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("registry not tracked: %v", diags)
	}
	if got.Name.ValueString() != "ghcr" || got.Syno.IsUnknown() {
		t.Fatalf("unexpected state: %+v", got)
	}
}
