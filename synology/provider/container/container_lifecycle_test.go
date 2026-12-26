package container

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/synology-community/go-synology/pkg/api"
	"github.com/synology-community/go-synology/pkg/api/docker"
)

func namedState(t *testing.T, r resource.Resource) tfsdk.State {
	t.Helper()
	ctx := t.Context()
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	state := tfsdk.State{
		Schema: schema.Schema,
		Raw:    tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := state.SetAttribute(ctx, path.Root("name"), "test"); diags.HasError() {
		t.Fatal(diags)
	}
	return state
}

func TestContainerDeleteRemovesProfile(t *testing.T) {
	for _, tc := range []struct {
		name      string
		response  string
		wantError bool
	}{
		{name: "success", response: `{"success":true,"data":{}}`},
		{name: "SID not found", response: `{"success":false,"error":{"code":119}}`, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := make(chan url.Values, 1)
			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if req.PostFormValue("method") == "stop" {
						_, _ = w.Write([]byte(`{"success":true,"data":{}}`))
						return
					}
					select {
					case requests <- req.PostForm:
					default:
						t.Error("unexpected additional delete request")
					}
					_, _ = w.Write([]byte(tc.response))
				}),
			)
			defer server.Close()
			client, err := api.New(api.Options{Host: server.URL, AllowHTTP: true})
			if err != nil {
				t.Fatal(err)
			}
			r := &ContainerResource{client: docker.New(client)}
			var resp resource.DeleteResponse
			r.Delete(t.Context(), resource.DeleteRequest{State: namedState(t, r)}, &resp)
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("unexpected delete diagnostics: %v", resp.Diagnostics)
			}
			var deleted url.Values
			select {
			case deleted = <-requests:
			default:
				t.Fatal("missing delete request")
			}
			for key, want := range map[string]string{
				"api":              "SYNO.Docker.Container",
				"method":           "delete",
				"name":             `"test"`,
				"force":            "true",
				"preserve_profile": "false",
			} {
				if got := deleted.Get(key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

type fakeContainerManager struct {
	docker.Api
	err error
}

func (f *fakeContainerManager) RegistryList(
	context.Context, docker.ListRegistryRequest,
) (*docker.ListRegistryResponse, error) {
	return &docker.ListRegistryResponse{}, f.err
}

func TestRegistryReadRequiresConfirmedAbsence(t *testing.T) {
	client := &fakeContainerManager{err: errors.New("session expired")}
	r := &RegistryResource{client: client}
	req := resource.ReadRequest{State: namedState(t, r)}
	resp := resource.ReadResponse{State: req.State}
	r.Read(t.Context(), req, &resp)
	if !resp.Diagnostics.HasError() || resp.State.Raw.IsNull() {
		t.Fatal("expected a diagnostic and unchanged state when listing failed")
	}

	client.err = nil
	resp = resource.ReadResponse{State: req.State}
	r.Read(t.Context(), req, &resp)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatal("expected removal after a successful empty list")
	}
}
