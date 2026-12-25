package core

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/synology-community/go-synology/pkg/api/core"
)

type userModifier struct {
	core.Api
	requests []core.UserModifyRequest
}

func (m *userModifier) UserModify(
	_ context.Context, req core.UserModifyRequest,
) (*core.UserModifyResponse, error) {
	m.requests = append(m.requests, req)
	return &core.UserModifyResponse{}, nil
}

func TestUserPasswordRotation(t *testing.T) {
	ctx := t.Context()
	client := &userModifier{}
	r := &UserResource{client: client}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	model := UserResourceModel{
		Name:              types.StringValue("test"),
		Groups:            types.SetNull(types.StringType),
		PasswordWOVersion: types.Int32Value(1),
	}
	if diags := state.Set(ctx, model); diags.HasError() {
		t.Fatal(diags)
	}

	for _, tc := range []struct {
		name         string
		version      int32
		password     types.String
		wantError    bool
		wantPassword string
	}{
		{name: "same version", version: 1, password: types.StringValue("unused")},
		{name: "missing password", version: 2, wantError: true},
		{name: "new version", version: 2, password: types.StringValue("new"), wantPassword: "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client.requests = nil
			plan := tfsdk.Plan{Schema: schema.Schema}
			next := model
			next.PasswordWOVersion = types.Int32Value(tc.version)
			if diags := plan.Set(ctx, next); diags.HasError() {
				t.Fatal(diags)
			}
			config := tfsdk.State{Schema: schema.Schema}
			next.PasswordWO = tc.password
			if diags := config.Set(ctx, next); diags.HasError() {
				t.Fatal(diags)
			}
			req := resource.UpdateRequest{
				State: state, Plan: plan,
				Config: tfsdk.Config{Raw: config.Raw, Schema: schema.Schema},
			}
			resp := resource.UpdateResponse{State: state}
			r.Update(ctx, req, &resp)
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if tc.wantError {
				if len(client.requests) != 0 {
					t.Fatal("invalid rotation reached DSM")
				}
				return
			}
			if len(client.requests) != 1 || client.requests[0].Password != tc.wantPassword {
				t.Fatal("unexpected password update")
			}
			var got UserResourceModel
			if diags := resp.State.Get(ctx, &got); diags.HasError() {
				t.Fatal(diags)
			}
			if !got.PasswordWO.IsNull() || !got.PasswordWOVersion.Equal(next.PasswordWOVersion) {
				t.Fatal("state must contain only the updated version")
			}
		})
	}
}
