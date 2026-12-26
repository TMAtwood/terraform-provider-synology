package core

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/synology-community/go-synology/pkg/api/core"
)

type shareModifyFails struct{ core.Api }

func (shareModifyFails) ShareCreate(context.Context, core.ShareInfo) error { return nil }

func (shareModifyFails) ShareModify(context.Context, core.ShareModifyRequest) error {
	return errors.New("set failed")
}

// A share that DSM created must stay tracked when a later step fails.
func TestShareCreateKeepsStateAfterPartialFailure(t *testing.T) {
	ctx := t.Context()
	r := &ShareResource{client: shareModifyFails{}}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)

	plan := tfsdk.Plan{Schema: schema.Schema}
	if diags := plan.Set(ctx, ShareResourceModel{
		Name:    types.StringValue("data"),
		VolPath: types.StringValue("/volume1"),
		UUID:    types.StringUnknown(),
	}); diags.HasError() {
		t.Fatal(diags)
	}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected the set failure to surface")
	}
	var got ShareResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("share not tracked: %v", diags)
	}
	if got.Name.ValueString() != "data" || got.UUID.IsUnknown() {
		t.Fatalf("unexpected state: %+v", got)
	}
}
