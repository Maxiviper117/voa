package ui

import "github.com/Maxiviper117/voa/internal/scene"

// KeyRef distinguishes an item from later items that reuse its ID.
type KeyRef = scene.KeyRef

// Binding associates a scene key with an action and target identity.
type Binding = scene.Binding

// SceneNode describes an exported node without live view callbacks.
type SceneNode = scene.SnapshotNode

// Scene carries one revision of a view across the application and render threads.
type Scene = scene.Scene

// SceneTree holds mounted nodes and bindings indexed by scene key.
type SceneTree = scene.Tree

// ExportTree captures a subtree and its action bindings for transport.
func ExportTree(root *Node, tags map[*Node]Binding) SceneNode { return scene.ExportTree(root, tags) }

// MountScene builds a retained view from snapshot data, reusing compatible prior nodes.
func MountScene(data SceneNode, prior *SceneTree) (*SceneTree, error) {
	return scene.MountScene(data, prior)
}
