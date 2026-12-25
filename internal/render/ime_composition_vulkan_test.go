//go:build nativevulkan && (linux || (windows && amd64))

package render

import (
	"os"
	"testing"

	"github.com/Maxiviper117/voa/internal/platform"
)

func TestVulkanIMECompositionRenderContract(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires native Vulkan validation")
	}
	verifyIMEComposition(t, platform.OpenVulkanFixture, false)
}
