package ui

import "github.com/Maxiviper117/voa/internal/scene"

type KeyRef = scene.KeyRef
type Binding = scene.Binding
type SceneNode = scene.SceneNode
type Scene = scene.Scene
type SceneTree = scene.SceneTree

func ExportTree(root *Node, tags map[*Node]Binding) SceneNode { return scene.ExportTree(root, tags) }
func MountScene(data SceneNode, prior *SceneTree) (*SceneTree, error) {
	return scene.MountScene(data, prior)
}
