package spl

import (
	"context"
	"strings"
)

// SemanticQuery is the parser-owned semantic view of an SPL query.
// It resolves ANTLR/listener output into stable condition-bearing nodes so
// callers do not need to understand parse-tree details or condition indexes.
type SemanticQuery struct {
	Dataflow                     *QueryDataflow                `json:"dataflow,omitempty"`
	Aggregations                 []Aggregation                 `json:"aggregations,omitempty"`
	ExpressionIncomplete         bool                          `json:"expression_incomplete,omitempty"`
	StatisticalOptionsRejected   bool                          `json:"statistical_options_rejected,omitempty"`
	StatisticalOptionDiagnostics []StatisticalOptionDiagnostic `json:"statistical_option_diagnostics,omitempty"`
	Conditions                   []Condition                   `json:"conditions,omitempty"`
	Expression                   *SemanticExpression           `json:"expression,omitempty"`
	GroupByFields                []string                      `json:"group_by_fields,omitempty"`
	ComputedFields               map[string]string             `json:"computed_fields,omitempty"`
	FieldAliases                 map[string]string             `json:"field_aliases,omitempty"`
	Commands                     []string                      `json:"commands,omitempty"`
	Joins                        []SemanticJoin                `json:"joins,omitempty"`
	Subsearches                  []*SemanticQuery              `json:"subsearches,omitempty"`
	Errors                       []string                      `json:"errors,omitempty"`
	Warnings                     []string                      `json:"warnings,omitempty"`
}

// SemanticExpression preserves boolean grouping while pointing directly at
// semantic conditions instead of parser-internal condition indexes.
type SemanticExpression struct {
	Operator  BooleanOperator       `json:"operator"`
	Condition *Condition            `json:"condition,omitempty"`
	Scalar    *ScalarPredicate      `json:"scalar,omitempty"`
	Children  []*SemanticExpression `json:"children,omitempty"`
}

// SemanticJoin is the parser-owned semantic view of an SPL join or append.
type SemanticJoin struct {
	Dataset       *JoinDatasetInfo  `json:"dataset,omitempty"`
	Alias         *JoinAliasInfo    `json:"alias,omitempty"`
	Type          string            `json:"type"`
	JoinFields    []string          `json:"join_fields,omitempty"`
	Options       map[string]string `json:"options,omitempty"`
	Subquery      *SemanticQuery    `json:"subquery,omitempty"`
	PipeStage     int               `json:"pipe_stage"`
	IsAppend      bool              `json:"is_append,omitempty"`
	ExposedFields []string          `json:"exposed_fields,omitempty"`
}

// AnalyzeQuery parses an SPL query and returns the parser-owned semantic model.
func AnalyzeQuery(query string) *SemanticQuery {
	return AnalyzeQueryContext(context.Background(), query)
}

// AnalyzeQueryContext shares caller cancellation and parser limits through
// extraction and semantic conversion, including recursive subqueries.
func AnalyzeQueryContext(ctx context.Context, query string) *SemanticQuery {
	return analyzeQueryContext(ctx, query, defaultParseLimits())
}

func analyzeQueryContext(ctx context.Context, query string, limits parseLimits) (result *SemanticQuery) {
	defer func() {
		if value := recover(); value != nil {
			result = &SemanticQuery{Errors: []string{parseFailure(value).Error()}}
		}
	}()
	budget, cancel := newParseBudget(ctx, limits)
	defer cancel()
	result = semanticFromExtraction(extractConditionsInternal(query, budget), budget)
	budget.check()
	return result
}

// semanticFromExtraction normalizes parser extraction output into the
// parser-owned semantic model.
func semanticFromExtraction(result *ParseResult, budget *parseBudget) *SemanticQuery {
	budget.step()
	if result == nil {
		return nil
	}

	budget.reserveOutput(1)
	semantic := &SemanticQuery{
		Dataflow:                     cloneQueryDataflow(result.Dataflow, budget),
		Aggregations:                 cloneSemanticAggregations(result.Aggregations, budget),
		ExpressionIncomplete:         result.ExpressionIncomplete,
		StatisticalOptionsRejected:   result.StatisticalOptionsRejected,
		StatisticalOptionDiagnostics: cloneStatisticalOptionDiagnostics(result.StatisticalOptionDiagnostics, budget),
		Conditions:                   cloneSemanticConditions(result.Conditions, budget),
		GroupByFields:                cloneSemanticStrings(result.GroupByFields, budget),
		ComputedFields:               cloneSemanticStringMap(result.ComputedFields, budget),
		FieldAliases:                 cloneSemanticStringMap(result.FieldAliases, budget),
		Commands:                     cloneSemanticStrings(result.Commands, budget),
		Errors:                       cloneSemanticStrings(result.Errors, budget),
		Warnings:                     cloneSemanticStrings(result.Warnings, budget),
	}
	if len(result.Errors) == 0 {
		semantic.Expression = semanticExpressionFromParseExpression(result.Expression, semantic.Conditions, budget)
		if semantic.Expression == nil && !result.ExpressionIncomplete {
			semantic.Expression = semanticExpressionFromConditions(semantic.Conditions, budget)
		}
	}
	semantic.Joins = semanticJoinsFromParseJoins(result.Joins, budget)
	semantic.Subsearches = semanticSubsearchesFromParseResults(result.Subsearches, budget)
	return semantic
}

func semanticExpressionFromParseExpression(expression *ConditionExpression, conditions []Condition, budget *parseBudget) *SemanticExpression {
	budget.step()
	if expression == nil {
		return nil
	}

	switch expression.Operator {
	case BooleanScalar:
		if expression.Scalar == nil {
			return nil
		}
		budget.reserveOutput(1)
		scalar := *expression.Scalar
		return &SemanticExpression{Operator: BooleanScalar, Scalar: &scalar}
	case BooleanCondition:
		if expression.ConditionIndex < 0 || expression.ConditionIndex >= len(conditions) {
			return nil
		}
		budget.reserveOutput(1)
		condition := cloneSemanticCondition(conditions[expression.ConditionIndex], budget)
		return &SemanticExpression{
			Operator:  BooleanCondition,
			Condition: &condition,
		}
	case BooleanAnd, BooleanOr:
		budget.reserveOutput(1 + len(expression.Children))
		converted := &SemanticExpression{Operator: expression.Operator}
		for _, child := range expression.Children {
			budget.step()
			childExpression := semanticExpressionFromParseExpression(child, conditions, budget)
			if childExpression == nil {
				return nil
			}
			converted.Children = append(converted.Children, childExpression)
		}
		if len(converted.Children) == 0 {
			return nil
		}
		return converted
	default:
		return nil
	}
}

func semanticExpressionFromConditions(conditions []Condition, budget *parseBudget) *SemanticExpression {
	budget.step()
	if len(conditions) == 0 {
		return nil
	}
	var expression *SemanticExpression
	for index := range conditions {
		budget.step()
		if strings.HasPrefix(conditions[index].Field, "_spl.") {
			continue
		}
		budget.reserveOutput(1)
		condition := cloneSemanticCondition(conditions[index], budget)
		leaf := &SemanticExpression{Operator: BooleanCondition, Condition: &condition}
		if expression == nil {
			expression = leaf
			continue
		}
		operator := BooleanAnd
		if conditions[index].LogicalOp == "OR" {
			operator = BooleanOr
		}
		expression = combineSemanticExpressions(operator, expression, leaf, budget)
	}
	return expression
}

func combineSemanticExpressions(operator BooleanOperator, left, right *SemanticExpression, budget *parseBudget) *SemanticExpression {
	budget.step()
	if left == nil {
		return right
	}
	if right == nil {
		return left
	}
	budget.reserveOutput(1)
	combined := &SemanticExpression{Operator: operator}
	if left.Operator == operator && left.Condition == nil {
		budget.reserveOutput(len(left.Children))
		combined.Children = append(combined.Children, left.Children...)
	} else {
		budget.reserveOutput(1)
		combined.Children = append(combined.Children, left)
	}
	if right.Operator == operator && right.Condition == nil {
		budget.reserveOutput(len(right.Children))
		combined.Children = append(combined.Children, right.Children...)
	} else {
		budget.reserveOutput(1)
		combined.Children = append(combined.Children, right)
	}
	return combined
}

func semanticJoinsFromParseJoins(joins []JoinInfo, budget *parseBudget) []SemanticJoin {
	budget.step()
	if len(joins) == 0 {
		return nil
	}
	budget.reserveOutput(len(joins))
	out := make([]SemanticJoin, 0, len(joins))
	for _, join := range joins {
		budget.step()
		out = append(out, SemanticJoin{
			Alias:         cloneJoinAlias(join.Alias, budget),
			Dataset:       cloneJoinDataset(join.Dataset, budget),
			Type:          join.Type,
			JoinFields:    cloneSemanticStrings(join.JoinFields, budget),
			Options:       cloneSemanticStringMap(join.Options, budget),
			Subquery:      semanticFromExtraction(join.Subsearch, budget),
			PipeStage:     join.PipeStage,
			IsAppend:      join.IsAppend,
			ExposedFields: cloneSemanticStrings(join.ExposedFields, budget),
		})
	}
	return out
}

func semanticSubsearchesFromParseResults(subsearches []*ParseResult, budget *parseBudget) []*SemanticQuery {
	budget.step()
	if len(subsearches) == 0 {
		return nil
	}
	budget.reserveOutput(len(subsearches))
	out := make([]*SemanticQuery, len(subsearches))
	for i, subsearch := range subsearches {
		budget.step()
		out[i] = semanticFromExtraction(subsearch, budget)
	}
	return out
}

func cloneSemanticConditions(conditions []Condition, budget *parseBudget) []Condition {
	budget.step()
	if len(conditions) == 0 {
		return nil
	}
	budget.reserveOutput(len(conditions))
	out := make([]Condition, len(conditions))
	for i, condition := range conditions {
		budget.step()
		out[i] = cloneSemanticCondition(condition, budget)
	}
	return out
}

func cloneSemanticCondition(condition Condition, budget *parseBudget) Condition {
	condition.Alternatives = cloneSemanticStrings(condition.Alternatives, budget)
	condition.FieldBinding = cloneFieldBindingRef(condition.FieldBinding, budget)
	condition.LHS = cloneOperand(condition.LHS, budget)
	condition.RHS = cloneOperand(condition.RHS, budget)
	return condition
}

func cloneSemanticAggregations(values []Aggregation, budget *parseBudget) []Aggregation {
	if len(values) == 0 {
		return nil
	}
	budget.reserveOutput(len(values))
	out := make([]Aggregation, len(values))
	for i, aggregation := range values {
		budget.step()
		out[i] = aggregation
		if aggregation.Argument == nil {
			continue
		}
		budget.reserveOutput(1)
		argument := *aggregation.Argument
		if argument.ReferencedFields != nil {
			if len(argument.ReferencedFields) == 0 {
				budget.step()
				argument.ReferencedFields = []string{}
			} else {
				argument.ReferencedFields = cloneSemanticStrings(argument.ReferencedFields, budget)
			}
		}
		out[i].Argument = &argument
	}
	return out
}

func cloneSemanticStrings(values []string, budget *parseBudget) []string {
	budget.step()
	if len(values) == 0 {
		return nil
	}
	budget.reserveOutput(len(values))
	return append([]string(nil), values...)
}

func cloneSemanticStringMap(values map[string]string, budget *parseBudget) map[string]string {
	budget.step()
	if len(values) == 0 {
		return nil
	}
	budget.reserveOutput(len(values))
	out := make(map[string]string, len(values))
	for key, value := range values {
		budget.step()
		out[key] = value
	}
	return out
}
