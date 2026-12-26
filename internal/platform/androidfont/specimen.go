package androidfont

import "github.com/Maxiviper117/voa/internal/scene"

// Specimen builds the actual native Android scene probe. No desktop-specific
// UI, Java drawing, or fake glyphs are embedded in this tree.
func Specimen() (root, card, input *scene.Node) {
	input = scene.MakeNode("input", "A😀BC", "border rounded-lg h-10 px-3 bg-white text-slate-900")
	input.Caret = 2
	input.SelectionStart = 1
	input.SelectionEnd = 2
	input.IMEGeneration = 1
	input.IMEPreedit = &scene.IMEPreedit{Text: "é", CursorBegin: 0, CursorEnd: 2}
	card = scene.Box("bg-white rounded-xl border p-4 gap-3",
		scene.Text("Native typography", "font-bold text-xl text-slate-900"),
		scene.Text("office • café • ação", "text-lg text-slate-700"),
		scene.Text("العربية • שלום", "text-xl text-slate-900"),
		scene.Text("日本語 • देवनागरी", "text-xl text-slate-900"),
		scene.Text("A😀B • e\u0301", "text-lg text-slate-700"),
		scene.Text("0123456789: AV fi", "font-mono text-slate-900"),
		input,
		scene.Button("Save changes", "bg-indigo-600 rounded-lg h-10 px-4 text-white", nil),
	)
	root = scene.Box("bg-zinc-100 p-4 gap-3",
		scene.Text("Voa / native scene", "text-xl font-bold text-slate-900"), card)
	return root, card, input
}
