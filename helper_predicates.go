package spl

// Helpers also accept caller-created graphs, which need not obey parser limits.
// Bound structural work and use an iterative walk to avoid recursion on them.
const maxWhereHelperWork = 65536

func classifyComplexWhere(result *ParseResult) bool {
	if result == nil {
		return false
	}
	remaining := maxWhereHelperWork
	step := func() bool { remaining--; return remaining >= 0 }
	hasWhere := false
	for _, command := range result.Commands {
		if !step() {
			return true
		}
		hasWhere = hasWhere || command == "where"
	}
	// An empty or conflicting command leaves that stage unresolved. IDs are
	// local to this ParseResult, so child query stages are never consulted.
	stages := map[string]string{}
	if result.Dataflow != nil {
		for _, stage := range result.Dataflow.Stages {
			if !step() {
				return true
			}
			hasWhere = hasWhere || stage.Command == "where"
			if stage.ID == "" {
				continue
			}
			if previous, ok := stages[stage.ID]; ok && previous != stage.Command {
				stages[stage.ID] = ""
			} else if !ok {
				stages[stage.ID] = stage.Command
			}
		}
	}
	if !hasWhere {
		return false
	}
	whereOrUnknown := func(id string) bool {
		command := stages[id]
		return command == "" || command == "where"
	}
	if result.ExpressionIncomplete || len(result.Errors) > 0 {
		return true
	}
	for _, condition := range result.Conditions {
		if !step() {
			return true
		}
		complex := condition.Operator == "matches" || condition.Operator == "like" || condition.Operator == "cidrmatch"
		// Preserve legacy flat-only fixtures without mistaking a known search
		// negation for a where predicate just because another stage uses where.
		complex = complex || condition.Negated
		if complex && whereOrUnknown(condition.StageID) {
			return true
		}
	}
	if result.Expression == nil {
		return false
	}
	type frame struct {
		node *ConditionExpression
		exit bool
	}
	stack := []frame{{node: result.Expression}}
	// Gray nodes detect cycles; black nodes allow harmless shared subtrees.
	state := map[*ConditionExpression]uint8{}
	for len(stack) > 0 {
		if !step() {
			return true
		}
		next := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := next.node
		if node == nil {
			return true
		}
		if next.exit {
			state[node] = 2
			continue
		}
		if state[node] == 1 {
			return true
		}
		if state[node] == 2 {
			continue
		}
		state[node] = 1
		switch node.Operator {
		case BooleanScalar:
			if node.Scalar == nil || len(node.Children) > 0 {
				return true
			}
			if whereOrUnknown(node.Scalar.StageID) {
				return true
			}
		case BooleanCondition:
			if node.Scalar != nil || len(node.Children) > 0 || node.ConditionIndex < 0 || node.ConditionIndex >= len(result.Conditions) {
				return true
			}
		case BooleanAnd, BooleanOr:
			if node.Scalar != nil || len(node.Children) == 0 {
				return true
			}
			stack = append(stack, frame{node: node, exit: true})
			for _, child := range node.Children {
				if !step() {
					return true
				}
				stack = append(stack, frame{node: child})
			}
			continue
		default:
			return true
		}
		state[node] = 2
	}
	return false
}
