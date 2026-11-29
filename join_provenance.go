package spl

const maxJoinHelperItems = 4096
const maxJoinHelperText = 128 << 10

// Public helpers also accept reconstructed results. Bound every collection and
// string inspected by the flat heuristic or its optional pre-join scope check.
func joinHelperWithinLimits(result *ParseResult, field string) bool {
	items, text := maxJoinHelperItems, maxJoinHelperText
	take := func(count int, values ...string) bool {
		items -= count
		if items < 0 {
			return false
		}
		for _, value := range values {
			text -= len(value)
			if text < 0 {
				return false
			}
		}
		return true
	}
	if !take(len(result.Joins)+len(result.Conditions)+len(result.ComputedFields)+len(result.Commands), field) {
		return false
	}
	for _, command := range result.Commands {
		if !take(0, command) {
			return false
		}
	}
	for _, join := range result.Joins {
		if !take(len(join.JoinFields) + len(join.ExposedFields) + len(join.Options)) {
			return false
		}
		for key, value := range join.Options {
			if !take(0, key, value) {
				return false
			}
		}
		for _, name := range join.JoinFields {
			if !take(0, name) {
				return false
			}
		}
		for _, name := range join.ExposedFields {
			if !take(0, name) {
				return false
			}
		}
	}
	for _, condition := range result.Conditions {
		if !take(0, condition.Field) {
			return false
		}
	}
	flow := result.Dataflow
	if flow == nil {
		return true
	}
	if !take(len(flow.Stages) + len(flow.Scopes) + len(flow.Bindings)) {
		return false
	}
	for _, stage := range flow.Stages {
		if !take(len(stage.Inputs)+len(stage.BindingIDs), stage.ID, stage.Command, stage.Effect, stage.OutputScopeID) {
			return false
		}
		for _, input := range stage.Inputs {
			if !take(0, input.ScopeID, input.QueryPath) {
				return false
			}
		}
		for _, id := range stage.BindingIDs {
			if !take(0, id) {
				return false
			}
		}
	}
	for _, scope := range flow.Scopes {
		if !take(len(scope.BindingIDs)+len(scope.RemovedFields), scope.ID, scope.ParentID, scope.Mode) {
			return false
		}
		for _, id := range scope.BindingIDs {
			if !take(0, id) {
				return false
			}
		}
		for _, name := range scope.RemovedFields {
			if !take(0, name) {
				return false
			}
		}
	}
	for _, binding := range flow.Bindings {
		if !take(0, binding.ID, binding.StageID, binding.Field, binding.Kind, binding.InputScopeID, binding.Expression) {
			return false
		}
	}
	return true
}

// A global computed-name inventory has no stage semantics. For graph-backed
// results, inspect the first join's actual left input instead. This remains a
// structural heuristic, not authentication of caller-authored graph contents.
type joinFieldVisibility uint8

const (
	joinFieldUnknown joinFieldVisibility = iota
	joinFieldPresent
	joinFieldAbsent
)

func computedFieldBeforeJoin(result *ParseResult, field string, firstJoinStage int) bool {
	if len(result.Errors) > 0 {
		return false
	}
	if result.Dataflow == nil {
		// JSON/legacy results have no per-field stage history. If an opaque
		// stats source precedes the join, the global computed-name inventory
		// cannot prove whether this field was defined before or after it.
		return !opaqueStatsBeforeFirstJoin(result.Commands)
	} // Preserve the legacy computed-name hint.
	return preJoinFieldVisibility(result, field, firstJoinStage) == joinFieldPresent
}

func opaqueStatsBeforeFirstJoin(commands []string) bool {
	firstJoin := len(commands)
	for i, command := range commands {
		if command == "join" || command == "append" {
			firstJoin = i
			break
		}
	}
	for _, command := range commands[:firstJoin] {
		if command == "tstats" || command == "mstats" {
			return true
		}
	}
	return false
}

func preJoinFieldVisibility(result *ParseResult, field string, firstJoinStage int) joinFieldVisibility {
	if len(result.Errors) > 0 {
		return joinFieldUnknown
	}
	flow := result.Dataflow
	if flow == nil {
		return joinFieldUnknown
	}
	stages := make(map[string]DataflowStage, len(flow.Stages))
	members := make(map[string]string, len(flow.Bindings))
	positions := make(map[string]int, len(flow.Stages))
	joinIndex := -1
	var join *DataflowStage
	for index := range flow.Stages {
		stage := flow.Stages[index]
		if stage.ID == "" {
			return joinFieldUnknown
		}
		if _, duplicate := stages[stage.ID]; duplicate {
			return joinFieldUnknown
		}
		stages[stage.ID] = stage
		positions[stage.ID] = index
		for _, bindingID := range stage.BindingIDs {
			if _, duplicate := members[bindingID]; duplicate {
				return joinFieldUnknown
			}
			members[bindingID] = stage.ID
		}
		if stage.PipeStage == firstJoinStage && (stage.Command == "join" || stage.Command == "append") {
			if join != nil {
				return joinFieldUnknown
			}
			join = &flow.Stages[index]
			joinIndex = index
		}
	}
	if join == nil || len(join.Inputs) == 0 || join.Inputs[0].QueryPath != "" || join.Inputs[0].ScopeID == "" {
		return joinFieldUnknown
	}
	scopes := make(map[string]FieldScope, len(flow.Scopes))
	for _, scope := range flow.Scopes {
		if scope.ID == "" {
			return joinFieldUnknown
		}
		if _, duplicate := scopes[scope.ID]; duplicate {
			return joinFieldUnknown
		}
		scopes[scope.ID] = scope
	}
	if !acyclicJoinScopes(scopes) {
		return joinFieldUnknown
	}
	bindings := make(map[string]FieldBinding, len(flow.Bindings))
	for _, binding := range flow.Bindings {
		if binding.ID == "" {
			return joinFieldUnknown
		}
		if _, duplicate := bindings[binding.ID]; duplicate {
			return joinFieldUnknown
		}
		bindings[binding.ID] = binding
	}
	if !consistentPreJoinChain(flow, *join, joinIndex, scopes, bindings) {
		return joinFieldUnknown
	}
	scopeID := join.Inputs[0].ScopeID
	for hops := 0; scopeID != "" && hops < len(scopes); hops++ {
		scope, ok := scopes[scopeID]
		if !ok || scope.Pipeline != join.Pipeline || (scope.Mode != "inherit" && scope.Mode != "closed") {
			return joinFieldUnknown
		}
		for index := len(scope.BindingIDs) - 1; index >= 0; index-- {
			binding, exists := bindings[scope.BindingIDs[index]]
			if !exists {
				return joinFieldUnknown
			}
			producer, exists := stages[binding.StageID]
			if !exists || producer.Pipeline != join.Pipeline || producer.PipeStage < 0 || producer.PipeStage >= firstJoinStage || positions[producer.ID] >= joinIndex || members[binding.ID] != producer.ID || !validJoinComputedBinding(producer, binding) {
				return joinFieldUnknown
			}
			if binding.Field == field {
				return joinFieldPresent
			}
		}
		if scope.Mode == "closed" {
			return joinFieldAbsent
		}
		for _, removed := range scope.RemovedFields {
			if removed == field {
				return joinFieldAbsent
			}
		}
		scopeID = scope.ParentID
	}
	return joinFieldUnknown
}

func validJoinComputedBinding(stage DataflowStage, binding FieldBinding) bool {
	switch binding.Kind {
	case "assignment":
		return stage.Command == "eval" && stage.Effect == "assign"
	case "alias":
		return stage.Command == "rename" && stage.Effect == "rename"
	case "passthrough":
		return (stage.Command == "table" || stage.Command == "fields") && stage.Effect == "project"
	case "group", "aggregate":
		return (stage.Command == "stats" || stage.Command == "eventstats" || stage.Command == "streamstats") && stage.Effect == "aggregate"
	}
	return false
}

func acyclicJoinScopes(scopes map[string]FieldScope) bool {
	colors := make(map[string]uint8, len(scopes))
	for start := range scopes {
		var path []string
		for id := start; id != "" && colors[id] != 2; {
			scope, ok := scopes[id]
			if !ok || colors[id] == 1 {
				return false
			}
			if scope.Mode != "input" && scope.Mode != "inherit" && scope.Mode != "closed" && scope.Mode != "opaque" {
				return false
			}
			colors[id] = 1
			path = append(path, id)
			id = scope.ParentID
		}
		for _, id := range path {
			colors[id] = 2
		}
	}
	return true
}

// Validate the selected pipeline in authored stage order before trusting any
// absence, removal, or binding in its pre-join scope chain.
func consistentPreJoinChain(flow *QueryDataflow, join DataflowStage, joinIndex int, scopes map[string]FieldScope, bindings map[string]FieldBinding) bool {
	owners := make(map[string]string, len(bindings))
	for _, scope := range flow.Scopes {
		for _, id := range scope.BindingIDs {
			if _, duplicate := owners[id]; duplicate {
				return false
			}
			owners[id] = scope.ID
		}
	}
	current := ""
	previous := -1
	for i := 0; i <= joinIndex; i++ {
		stage := flow.Stages[i]
		if stage.Pipeline != join.Pipeline {
			continue
		}
		if stage.PipeStage <= previous || len(stage.Inputs) == 0 || stage.Inputs[0].QueryPath != "" {
			return false
		}
		previous = stage.PipeStage
		input := stage.Inputs[0].ScopeID
		if current == "" {
			initial, ok := scopes[input]
			if !ok || initial.Mode != "input" || initial.ParentID != "" || initial.Pipeline != join.Pipeline || len(initial.BindingIDs) != 0 || len(initial.RemovedFields) != 0 {
				return false
			}
		} else if input != current {
			return false
		}
		output, ok := scopes[stage.OutputScopeID]
		if !ok || output.Pipeline != join.Pipeline {
			return false
		}
		if stage.Effect == "assign" {
			if stage.Command != "eval" || len(stage.BindingIDs) == 0 {
				return false
			}
			expected := input
			for ordinal, id := range stage.BindingIDs {
				b, exists := bindings[id]
				scope, found := scopes[owners[id]]
				if !exists || !found || b.StageID != stage.ID || b.InputScopeID != expected || b.Ordinal != ordinal || !validJoinComputedBinding(stage, b) || scope.Pipeline != join.Pipeline || scope.Mode != "inherit" || scope.ParentID != expected || len(scope.BindingIDs) != 1 || scope.BindingIDs[0] != id || len(scope.RemovedFields) != 0 {
					return false
				}
				expected = scope.ID
			}
			if expected != stage.OutputScopeID {
				return false
			}
		} else {
			if output.ParentID != input || len(output.BindingIDs) != len(stage.BindingIDs) {
				return false
			}
			for n, id := range stage.BindingIDs {
				b, exists := bindings[id]
				if output.BindingIDs[n] != id || owners[id] != output.ID || !exists || b.StageID != stage.ID || b.InputScopeID != input || !validJoinComputedBinding(stage, b) {
					return false
				}
			}
			switch stage.Effect {
			case "filter":
				if (stage.Command != "search" && stage.Command != "where") || output.Mode != "inherit" || len(stage.BindingIDs) != 0 || len(output.RemovedFields) != 0 {
					return false
				}
			case "retain":
				switch stage.Command {
				case "dedup", "sort", "head", "tail", "fieldformat":
				default:
					return false
				}
				if output.Mode != "inherit" || len(stage.BindingIDs) != 0 || len(output.RemovedFields) != 0 {
					return false
				}
			case "project":
				switch stage.Command {
				case "table":
					if output.Mode != "closed" || len(output.RemovedFields) != 0 {
						return false
					}
				case "fields":
					if output.Mode != "inherit" || len(stage.BindingIDs) != 0 || len(output.RemovedFields) == 0 {
						return false
					}
				default:
					return false
				}
			case "rename":
				if stage.Command != "rename" || output.Mode != "inherit" || len(output.RemovedFields) != len(stage.BindingIDs) {
					return false
				}
				for n, id := range stage.BindingIDs {
					if output.RemovedFields[n] != bindings[id].Expression {
						return false
					}
				}
			case "aggregate":
				if stage.Command != "stats" && stage.Command != "eventstats" && stage.Command != "streamstats" {
					return false
				}
				mode := "inherit"
				if stage.Command == "stats" {
					mode = "closed"
				}
				if output.Mode != mode || len(output.RemovedFields) != 0 {
					return false
				}
			case "opaque":
				if output.Mode != "opaque" || len(stage.BindingIDs) != 0 || len(output.RemovedFields) != 0 {
					return false
				}
			default:
				return false
			}
		}
		current = stage.OutputScopeID
	}
	return true
}
