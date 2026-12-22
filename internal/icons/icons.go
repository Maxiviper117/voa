package icons

import "embed"

//go:embed assets/*.svg
var packFS embed.FS
var packPaths = map[string]string{"voa/chevron-down": "assets/voa-chevron-down.svg", "lucide/search": "assets/lucide-search.svg", "lucide/zap": "assets/lucide-zap.svg", "heroicons/check": "assets/heroicons-check.svg", "heroicons/folder": "assets/heroicons-folder.svg"}

// SVG looks up an embedded icon by name and returns its SVG source.
func SVG(name string) string {
	if path, ok := packPaths[name]; ok {
		data, err := packFS.ReadFile(path)
		if err != nil {
			panic(err)
		}
		return string(data)
	}
	return ""
}
