// File: "registry.go"

package mermaid

// diagramSpec describes one supported diagram family.
type diagramSpec struct {
	// kind is the public diagram kind name.
	kind string

	// headers are the lowercased header keywords declaring this family.
	headers []string

	// render parses and lays out one diagram; ok=false means nothing drawn.
	render func(src string) (canvas *Canvas, warnings []string, classDefs map[string]map[string]string, ok bool)
}

// diagrams lists the supported diagram families.
var diagrams = []diagramSpec{
	{kind: "flowchart", headers: []string{"graph", "flowchart"}, render: renderFlowchart},
	{kind: "state", headers: []string{"statediagram", "statediagram-v2"}, render: renderState},
	{kind: "class", headers: []string{"classdiagram", "classdiagram-v2"}, render: renderClass},
	{kind: "er", headers: []string{"erdiagram"}, render: renderEr},
	{kind: "sequence", headers: []string{"sequencediagram"}, render: renderSequence},
	{kind: "pie", headers: []string{"pie"}, render: renderPie},
	{kind: "mindmap", headers: []string{"mindmap"}, render: renderMindmap},
	{kind: "timeline", headers: []string{"timeline"}, render: renderTimeline},
	{kind: "gitgraph", headers: []string{"gitgraph", "gitgraph:"}, render: renderGitGraph},
}

// renderFlowchart renders a flowchart or graph diagram.
func renderFlowchart(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	graph := parseFlowchart(src)
	if graph == nil {
		return nil, nil, nil, false
	}
	var canvas *Canvas
	if len(graph.Groups) == 0 {
		canvas = layoutFlowchart(graph)
	} else {
		canvas = layoutGrouped(graph)
	}
	if canvas == nil {
		return nil, nil, nil, false
	}
	return canvas, graph.Warnings, graph.ClassDefs, true
}

// renderState renders a state diagram.
func renderState(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	graph := parseState(src)
	if graph == nil {
		return nil, nil, nil, false
	}
	var canvas *Canvas
	if len(graph.Groups) == 0 {
		canvas = layoutFlowchart(graph)
	} else {
		canvas = layoutGrouped(graph)
	}
	if canvas == nil {
		return nil, nil, nil, false
	}
	return canvas, graph.Warnings, graph.ClassDefs, true
}

// renderClass renders a class diagram.
func renderClass(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	graph := parseClass(src)
	if graph == nil {
		return nil, nil, nil, false
	}
	canvas := layoutClass(graph)
	if canvas == nil {
		return nil, nil, nil, false
	}
	return canvas, graph.Warnings, graph.ClassDefs, true
}

// renderEr renders an ER diagram.
func renderEr(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	graph := parseEr(src)
	if graph == nil {
		return nil, nil, nil, false
	}
	canvas := layoutClass(graph)
	if canvas == nil {
		return nil, nil, nil, false
	}
	return canvas, graph.Warnings, graph.ClassDefs, true
}

// renderSequence renders a sequence diagram.
func renderSequence(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	seq := parseSequence(src)
	if seq == nil {
		return nil, nil, nil, false
	}
	canvas := layoutSequence(seq)
	if canvas == nil {
		return nil, nil, nil, false
	}
	return canvas, seq.Warnings, map[string]map[string]string{}, true
}

// renderPie renders a pie diagram.
func renderPie(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	canvas, warnings, ok := layoutPie(src)
	if !ok {
		return nil, nil, nil, false
	}
	return canvas, warnings, map[string]map[string]string{}, true
}

// renderMindmap renders a mindmap.
func renderMindmap(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	canvas, warnings, ok := layoutMindmap(src)
	if !ok {
		return nil, nil, nil, false
	}
	return canvas, warnings, map[string]map[string]string{}, true
}

// renderTimeline renders a timeline.
func renderTimeline(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	canvas, warnings, ok := layoutTimeline(src)
	if !ok {
		return nil, nil, nil, false
	}
	return canvas, warnings, map[string]map[string]string{}, true
}

// renderGitGraph renders a gitGraph.
func renderGitGraph(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	canvas, warnings, ok := layoutGitGraph(src)
	if !ok {
		return nil, nil, nil, false
	}
	return canvas, warnings, map[string]map[string]string{}, true
}

// diagramFor returns the diagram spec declared by src's header.
func diagramFor(src string) *diagramSpec {
	header := headerKind(statementsOf(src))
	if header == "" {
		return nil
	}
	for i := range diagrams {
		for _, h := range diagrams[i].headers {
			if h == header {
				return &diagrams[i]
			}
		}
	}
	return nil
}

// DiagramKind returns the diagram kind declared by src's header.
func DiagramKind(src string) (string, bool) {
	spec := diagramFor(stripControls(src))
	if spec == nil {
		return "", false
	}
	return spec.kind, true
}

// isHorizontalDir reports whether a graph flow direction lays out left-to-right.
func isHorizontalDir(dir Dir) bool {
	return dir == DirRight || dir == DirLeft
}

// layoutGraph lays out a parsed graph, using the grouped layout when subgraphs
// are present.
func layoutGraph(graph *Graph) *Canvas {
	if len(graph.Groups) == 0 {
		return layoutFlowchart(graph)
	}
	return layoutGrouped(graph)
}

// renderVertical retries a horizontal graph-family diagram in a top-down
// layout. It returns ok=false for other families and for diagrams that are
// already vertical.
func renderVertical(src string) (*Canvas, []string, map[string]map[string]string, bool) {
	statements := statementsOf(src)
	switch headerKind(statements) {
	case "graph", "flowchart":
		graph := parseFlowchart(src)
		if graph == nil || !isHorizontalDir(graph.Dir) {
			return nil, nil, nil, false
		}
		graph.Dir = DirDown
		canvas := layoutGraph(graph)
		if canvas == nil {
			return nil, nil, nil, false
		}
		return canvas, graph.Warnings, graph.ClassDefs, true
	case "statediagram", "statediagram-v2":
		graph := parseState(src)
		if graph == nil || !isHorizontalDir(graph.Dir) {
			return nil, nil, nil, false
		}
		graph.Dir = DirDown
		canvas := layoutGraph(graph)
		if canvas == nil {
			return nil, nil, nil, false
		}
		return canvas, graph.Warnings, graph.ClassDefs, true
	case "classdiagram", "classdiagram-v2":
		graph := parseClass(src)
		if graph == nil || !isHorizontalDir(graph.Dir) {
			return nil, nil, nil, false
		}
		graph.Dir = DirDown
		canvas := layoutClass(graph)
		if canvas == nil {
			return nil, nil, nil, false
		}
		return canvas, graph.Warnings, graph.ClassDefs, true
	case "erdiagram":
		graph := parseEr(src)
		if graph == nil || !isHorizontalDir(graph.Dir) {
			return nil, nil, nil, false
		}
		graph.Dir = DirDown
		canvas := layoutClass(graph)
		if canvas == nil {
			return nil, nil, nil, false
		}
		return canvas, graph.Warnings, graph.ClassDefs, true
	default:
		return nil, nil, nil, false
	}
}

// EOF: "registry.go"
