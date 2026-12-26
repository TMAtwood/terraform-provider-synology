package core

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The client marks these request fields omitempty, so DSM never sees a cleared
// value. Update must fail instead of recording a change that did not happen.
func TestUserUpdateRejectsUnsendableClears(t *testing.T) {
	ctx := t.Context()
	var schema resource.SchemaResponse
	(&UserResource{}).Schema(ctx, resource.SchemaRequest{}, &schema)

	admins := types.SetValueMust(
		types.StringType,
		[]attr.Value{types.StringValue("administrators")},
	)
	none := types.SetValueMust(types.StringType, []attr.Value{})
	model := UserResourceModel{
		Name:              types.StringValue("test"),
		Groups:            admins,
		CannotChangePass:  types.BoolValue(true),
		PasswdNeverExpire: types.BoolValue(true),
		Description:       types.StringValue("d"),
		Email:             types.StringValue("a@example.com"),
		Expire:            types.StringValue("never"),
	}

	for name, change := range map[string]func(*UserResourceModel){
		"groups removed":         func(m *UserResourceModel) { m.Groups = types.SetNull(types.StringType) },
		"groups emptied":         func(m *UserResourceModel) { m.Groups = none },
		"cannot_change_password": func(m *UserResourceModel) { m.CannotChangePass = types.BoolValue(false) },
		"password_never_expire":  func(m *UserResourceModel) { m.PasswdNeverExpire = types.BoolNull() },
		"description emptied":    func(m *UserResourceModel) { m.Description = types.StringValue("") },
		"email removed":          func(m *UserResourceModel) { m.Email = types.StringNull() },
		"expire removed":         func(m *UserResourceModel) { m.Expire = types.StringNull() },
	} {
		t.Run(name, func(t *testing.T) {
			client := &userModifier{}
			r := &UserResource{client: client}
			state := tfsdk.State{Schema: schema.Schema}
			if diags := state.Set(ctx, model); diags.HasError() {
				t.Fatal(diags)
			}
			next := model
			change(&next)
			plan := tfsdk.Plan{Schema: schema.Schema}
			if diags := plan.Set(ctx, next); diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.UpdateResponse{State: state}
			r.Update(ctx, resource.UpdateRequest{
				State:  state,
				Plan:   plan,
				Config: tfsdk.Config{Raw: plan.Raw, Schema: schema.Schema},
			}, &resp)
			if !resp.Diagnostics.HasError() || len(client.requests) != 0 {
				t.Fatalf("clear reached DSM or was accepted: %v", resp.Diagnostics)
			}
		})
	}
}
