package container_test

import (
	"crypto/rand"
	"fmt"
	"testing"

	r "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/synology-community/terraform-provider-synology/synology/acctest"
)

func TestAccContainerResource_basic(t *testing.T) {
	name := "tofuacc-ct-" + rand.Text()[:10]
	create := r.TestStep{
		Config: fmt.Sprintf(`
resource "synology_container" "test" {
  name          = %q
  image         = "busybox:1.37"
  run_instantly = false
  network       = ["bridge"]
}
`, name),
		Check: r.ComposeTestCheckFunc(
			r.TestCheckResourceAttr("synology_container.test", "name", name),
			r.TestCheckResourceAttr("synology_container.test", "image", "busybox:1.37"),
		),
	}
	// Reusing the name also catches a delete that leaves the DSM profile behind.
	r.Test(t, r.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(t),
		Steps: []r.TestStep{
			create,
			{Config: create.Config, Destroy: true},
			create,
		},
	})
}
