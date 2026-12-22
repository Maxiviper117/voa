package ui

import "embed"

//go:embed icons/*.svg
var packFS embed.FS
var packPaths = map[string]string{"voa/chevron-down": "icons/voa-chevron-down.svg", "lucide/search": "icons/lucide-search.svg", "lucide/zap": "icons/lucide-zap.svg", "heroicons/check": "icons/heroicons-check.svg", "heroicons/folder": "icons/heroicons-folder.svg"}

func iconSVG(name string) string {
	if path, ok := packPaths[name]; ok {
		data, err := packFS.ReadFile(path)
		if err != nil {
			panic(err)
		}
		return string(data)
	}
	return ""
}
