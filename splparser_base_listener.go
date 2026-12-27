// Code generated from SPLParser.g4 by ANTLR 4.13.2. DO NOT EDIT.

package spl // SPLParser
import "github.com/antlr4-go/antlr/v4"

// BaseSPLParserListener is a complete listener for a parse tree produced by SPLParser.
type BaseSPLParserListener struct{}

var _ SPLParserListener = &BaseSPLParserListener{}

// VisitTerminal is called when a terminal node is visited.
func (s *BaseSPLParserListener) VisitTerminal(node antlr.TerminalNode) {}

// VisitErrorNode is called when an error node is visited.
func (s *BaseSPLParserListener) VisitErrorNode(node antlr.ErrorNode) {}

// EnterEveryRule is called when any rule is entered.
func (s *BaseSPLParserListener) EnterEveryRule(ctx antlr.ParserRuleContext) {}

// ExitEveryRule is called when any rule is exited.
func (s *BaseSPLParserListener) ExitEveryRule(ctx antlr.ParserRuleContext) {}

// EnterRoot is called when production root is entered.
func (s *BaseSPLParserListener) EnterRoot(ctx *RootContext) {}

// ExitRoot is called when production root is exited.
func (s *BaseSPLParserListener) ExitRoot(ctx *RootContext) {}

// EnterQuery is called when production query is entered.
func (s *BaseSPLParserListener) EnterQuery(ctx *QueryContext) {}

// ExitQuery is called when production query is exited.
func (s *BaseSPLParserListener) ExitQuery(ctx *QueryContext) {}

// EnterPipelineStage is called when production pipelineStage is entered.
func (s *BaseSPLParserListener) EnterPipelineStage(ctx *PipelineStageContext) {}

// ExitPipelineStage is called when production pipelineStage is exited.
func (s *BaseSPLParserListener) ExitPipelineStage(ctx *PipelineStageContext) {}

// EnterAutoregressCommand is called when production autoregressCommand is entered.
func (s *BaseSPLParserListener) EnterAutoregressCommand(ctx *AutoregressCommandContext) {}

// ExitAutoregressCommand is called when production autoregressCommand is exited.
func (s *BaseSPLParserListener) ExitAutoregressCommand(ctx *AutoregressCommandContext) {}

// EnterAccumCommand is called when production accumCommand is entered.
func (s *BaseSPLParserListener) EnterAccumCommand(ctx *AccumCommandContext) {}

// ExitAccumCommand is called when production accumCommand is exited.
func (s *BaseSPLParserListener) ExitAccumCommand(ctx *AccumCommandContext) {}

// EnterSearchCommand is called when production searchCommand is entered.
func (s *BaseSPLParserListener) EnterSearchCommand(ctx *SearchCommandContext) {}

// ExitSearchCommand is called when production searchCommand is exited.
func (s *BaseSPLParserListener) ExitSearchCommand(ctx *SearchCommandContext) {}

// EnterWhereCommand is called when production whereCommand is entered.
func (s *BaseSPLParserListener) EnterWhereCommand(ctx *WhereCommandContext) {}

// ExitWhereCommand is called when production whereCommand is exited.
func (s *BaseSPLParserListener) ExitWhereCommand(ctx *WhereCommandContext) {}

// EnterEvalCommand is called when production evalCommand is entered.
func (s *BaseSPLParserListener) EnterEvalCommand(ctx *EvalCommandContext) {}

// ExitEvalCommand is called when production evalCommand is exited.
func (s *BaseSPLParserListener) ExitEvalCommand(ctx *EvalCommandContext) {}

// EnterEvalAssignment is called when production evalAssignment is entered.
func (s *BaseSPLParserListener) EnterEvalAssignment(ctx *EvalAssignmentContext) {}

// ExitEvalAssignment is called when production evalAssignment is exited.
func (s *BaseSPLParserListener) ExitEvalAssignment(ctx *EvalAssignmentContext) {}

// EnterFieldformatCommand is called when production fieldformatCommand is entered.
func (s *BaseSPLParserListener) EnterFieldformatCommand(ctx *FieldformatCommandContext) {}

// ExitFieldformatCommand is called when production fieldformatCommand is exited.
func (s *BaseSPLParserListener) ExitFieldformatCommand(ctx *FieldformatCommandContext) {}

// EnterStatsCommand is called when production statsCommand is entered.
func (s *BaseSPLParserListener) EnterStatsCommand(ctx *StatsCommandContext) {}

// ExitStatsCommand is called when production statsCommand is exited.
func (s *BaseSPLParserListener) ExitStatsCommand(ctx *StatsCommandContext) {}

// EnterStatsFunction is called when production statsFunction is entered.
func (s *BaseSPLParserListener) EnterStatsFunction(ctx *StatsFunctionContext) {}

// ExitStatsFunction is called when production statsFunction is exited.
func (s *BaseSPLParserListener) ExitStatsFunction(ctx *StatsFunctionContext) {}

// EnterTableCommand is called when production tableCommand is entered.
func (s *BaseSPLParserListener) EnterTableCommand(ctx *TableCommandContext) {}

// ExitTableCommand is called when production tableCommand is exited.
func (s *BaseSPLParserListener) ExitTableCommand(ctx *TableCommandContext) {}

// EnterFieldsCommand is called when production fieldsCommand is entered.
func (s *BaseSPLParserListener) EnterFieldsCommand(ctx *FieldsCommandContext) {}

// ExitFieldsCommand is called when production fieldsCommand is exited.
func (s *BaseSPLParserListener) ExitFieldsCommand(ctx *FieldsCommandContext) {}

// EnterRenameCommand is called when production renameCommand is entered.
func (s *BaseSPLParserListener) EnterRenameCommand(ctx *RenameCommandContext) {}

// ExitRenameCommand is called when production renameCommand is exited.
func (s *BaseSPLParserListener) ExitRenameCommand(ctx *RenameCommandContext) {}

// EnterRenameSpec is called when production renameSpec is entered.
func (s *BaseSPLParserListener) EnterRenameSpec(ctx *RenameSpecContext) {}

// ExitRenameSpec is called when production renameSpec is exited.
func (s *BaseSPLParserListener) ExitRenameSpec(ctx *RenameSpecContext) {}

// EnterRenameWildcardOperand is called when production renameWildcardOperand is entered.
func (s *BaseSPLParserListener) EnterRenameWildcardOperand(ctx *RenameWildcardOperandContext) {}

// ExitRenameWildcardOperand is called when production renameWildcardOperand is exited.
func (s *BaseSPLParserListener) ExitRenameWildcardOperand(ctx *RenameWildcardOperandContext) {}

// EnterRexCommand is called when production rexCommand is entered.
func (s *BaseSPLParserListener) EnterRexCommand(ctx *RexCommandContext) {}

// ExitRexCommand is called when production rexCommand is exited.
func (s *BaseSPLParserListener) ExitRexCommand(ctx *RexCommandContext) {}

// EnterRexOption is called when production rexOption is entered.
func (s *BaseSPLParserListener) EnterRexOption(ctx *RexOptionContext) {}

// ExitRexOption is called when production rexOption is exited.
func (s *BaseSPLParserListener) ExitRexOption(ctx *RexOptionContext) {}

// EnterDedupCommand is called when production dedupCommand is entered.
func (s *BaseSPLParserListener) EnterDedupCommand(ctx *DedupCommandContext) {}

// ExitDedupCommand is called when production dedupCommand is exited.
func (s *BaseSPLParserListener) ExitDedupCommand(ctx *DedupCommandContext) {}

// EnterDedupOption is called when production dedupOption is entered.
func (s *BaseSPLParserListener) EnterDedupOption(ctx *DedupOptionContext) {}

// ExitDedupOption is called when production dedupOption is exited.
func (s *BaseSPLParserListener) ExitDedupOption(ctx *DedupOptionContext) {}

// EnterDedupSortby is called when production dedupSortby is entered.
func (s *BaseSPLParserListener) EnterDedupSortby(ctx *DedupSortbyContext) {}

// ExitDedupSortby is called when production dedupSortby is exited.
func (s *BaseSPLParserListener) ExitDedupSortby(ctx *DedupSortbyContext) {}

// EnterDedupSortField is called when production dedupSortField is entered.
func (s *BaseSPLParserListener) EnterDedupSortField(ctx *DedupSortFieldContext) {}

// ExitDedupSortField is called when production dedupSortField is exited.
func (s *BaseSPLParserListener) ExitDedupSortField(ctx *DedupSortFieldContext) {}

// EnterSortCommand is called when production sortCommand is entered.
func (s *BaseSPLParserListener) EnterSortCommand(ctx *SortCommandContext) {}

// ExitSortCommand is called when production sortCommand is exited.
func (s *BaseSPLParserListener) ExitSortCommand(ctx *SortCommandContext) {}

// EnterSortDirection is called when production sortDirection is entered.
func (s *BaseSPLParserListener) EnterSortDirection(ctx *SortDirectionContext) {}

// ExitSortDirection is called when production sortDirection is exited.
func (s *BaseSPLParserListener) ExitSortDirection(ctx *SortDirectionContext) {}

// EnterSortField is called when production sortField is entered.
func (s *BaseSPLParserListener) EnterSortField(ctx *SortFieldContext) {}

// ExitSortField is called when production sortField is exited.
func (s *BaseSPLParserListener) ExitSortField(ctx *SortFieldContext) {}

// EnterSortFieldWrapper is called when production sortFieldWrapper is entered.
func (s *BaseSPLParserListener) EnterSortFieldWrapper(ctx *SortFieldWrapperContext) {}

// ExitSortFieldWrapper is called when production sortFieldWrapper is exited.
func (s *BaseSPLParserListener) ExitSortFieldWrapper(ctx *SortFieldWrapperContext) {}

// EnterHeadCommand is called when production headCommand is entered.
func (s *BaseSPLParserListener) EnterHeadCommand(ctx *HeadCommandContext) {}

// ExitHeadCommand is called when production headCommand is exited.
func (s *BaseSPLParserListener) ExitHeadCommand(ctx *HeadCommandContext) {}

// EnterHeadOption is called when production headOption is entered.
func (s *BaseSPLParserListener) EnterHeadOption(ctx *HeadOptionContext) {}

// ExitHeadOption is called when production headOption is exited.
func (s *BaseSPLParserListener) ExitHeadOption(ctx *HeadOptionContext) {}

// EnterTailCommand is called when production tailCommand is entered.
func (s *BaseSPLParserListener) EnterTailCommand(ctx *TailCommandContext) {}

// ExitTailCommand is called when production tailCommand is exited.
func (s *BaseSPLParserListener) ExitTailCommand(ctx *TailCommandContext) {}

// EnterTopCommand is called when production topCommand is entered.
func (s *BaseSPLParserListener) EnterTopCommand(ctx *TopCommandContext) {}

// ExitTopCommand is called when production topCommand is exited.
func (s *BaseSPLParserListener) ExitTopCommand(ctx *TopCommandContext) {}

// EnterTopOption is called when production topOption is entered.
func (s *BaseSPLParserListener) EnterTopOption(ctx *TopOptionContext) {}

// ExitTopOption is called when production topOption is exited.
func (s *BaseSPLParserListener) ExitTopOption(ctx *TopOptionContext) {}

// EnterRareCommand is called when production rareCommand is entered.
func (s *BaseSPLParserListener) EnterRareCommand(ctx *RareCommandContext) {}

// ExitRareCommand is called when production rareCommand is exited.
func (s *BaseSPLParserListener) ExitRareCommand(ctx *RareCommandContext) {}

// EnterLookupCommand is called when production lookupCommand is entered.
func (s *BaseSPLParserListener) EnterLookupCommand(ctx *LookupCommandContext) {}

// ExitLookupCommand is called when production lookupCommand is exited.
func (s *BaseSPLParserListener) ExitLookupCommand(ctx *LookupCommandContext) {}

// EnterLookupOutput is called when production lookupOutput is entered.
func (s *BaseSPLParserListener) EnterLookupOutput(ctx *LookupOutputContext) {}

// ExitLookupOutput is called when production lookupOutput is exited.
func (s *BaseSPLParserListener) ExitLookupOutput(ctx *LookupOutputContext) {}

// EnterLookupField is called when production lookupField is entered.
func (s *BaseSPLParserListener) EnterLookupField(ctx *LookupFieldContext) {}

// ExitLookupField is called when production lookupField is exited.
func (s *BaseSPLParserListener) ExitLookupField(ctx *LookupFieldContext) {}

// EnterLookupOption is called when production lookupOption is entered.
func (s *BaseSPLParserListener) EnterLookupOption(ctx *LookupOptionContext) {}

// ExitLookupOption is called when production lookupOption is exited.
func (s *BaseSPLParserListener) ExitLookupOption(ctx *LookupOptionContext) {}

// EnterJoinCommand is called when production joinCommand is entered.
func (s *BaseSPLParserListener) EnterJoinCommand(ctx *JoinCommandContext) {}

// ExitJoinCommand is called when production joinCommand is exited.
func (s *BaseSPLParserListener) ExitJoinCommand(ctx *JoinCommandContext) {}

// EnterJoinDataset is called when production joinDataset is entered.
func (s *BaseSPLParserListener) EnterJoinDataset(ctx *JoinDatasetContext) {}

// ExitJoinDataset is called when production joinDataset is exited.
func (s *BaseSPLParserListener) ExitJoinDataset(ctx *JoinDatasetContext) {}

// EnterJoinAliasWhere is called when production joinAliasWhere is entered.
func (s *BaseSPLParserListener) EnterJoinAliasWhere(ctx *JoinAliasWhereContext) {}

// ExitJoinAliasWhere is called when production joinAliasWhere is exited.
func (s *BaseSPLParserListener) ExitJoinAliasWhere(ctx *JoinAliasWhereContext) {}

// EnterJoinAliasPair is called when production joinAliasPair is entered.
func (s *BaseSPLParserListener) EnterJoinAliasPair(ctx *JoinAliasPairContext) {}

// ExitJoinAliasPair is called when production joinAliasPair is exited.
func (s *BaseSPLParserListener) ExitJoinAliasPair(ctx *JoinAliasPairContext) {}

// EnterJoinOption is called when production joinOption is entered.
func (s *BaseSPLParserListener) EnterJoinOption(ctx *JoinOptionContext) {}

// ExitJoinOption is called when production joinOption is exited.
func (s *BaseSPLParserListener) ExitJoinOption(ctx *JoinOptionContext) {}

// EnterAppendCommand is called when production appendCommand is entered.
func (s *BaseSPLParserListener) EnterAppendCommand(ctx *AppendCommandContext) {}

// ExitAppendCommand is called when production appendCommand is exited.
func (s *BaseSPLParserListener) ExitAppendCommand(ctx *AppendCommandContext) {}

// EnterAppendOption is called when production appendOption is entered.
func (s *BaseSPLParserListener) EnterAppendOption(ctx *AppendOptionContext) {}

// ExitAppendOption is called when production appendOption is exited.
func (s *BaseSPLParserListener) ExitAppendOption(ctx *AppendOptionContext) {}

// EnterTransactionCommand is called when production transactionCommand is entered.
func (s *BaseSPLParserListener) EnterTransactionCommand(ctx *TransactionCommandContext) {}

// ExitTransactionCommand is called when production transactionCommand is exited.
func (s *BaseSPLParserListener) ExitTransactionCommand(ctx *TransactionCommandContext) {}

// EnterTransactionOption is called when production transactionOption is entered.
func (s *BaseSPLParserListener) EnterTransactionOption(ctx *TransactionOptionContext) {}

// ExitTransactionOption is called when production transactionOption is exited.
func (s *BaseSPLParserListener) ExitTransactionOption(ctx *TransactionOptionContext) {}

// EnterTransactionMvlistValue is called when production transactionMvlistValue is entered.
func (s *BaseSPLParserListener) EnterTransactionMvlistValue(ctx *TransactionMvlistValueContext) {}

// ExitTransactionMvlistValue is called when production transactionMvlistValue is exited.
func (s *BaseSPLParserListener) ExitTransactionMvlistValue(ctx *TransactionMvlistValueContext) {}

// EnterTransactionOptionValue is called when production transactionOptionValue is entered.
func (s *BaseSPLParserListener) EnterTransactionOptionValue(ctx *TransactionOptionValueContext) {}

// ExitTransactionOptionValue is called when production transactionOptionValue is exited.
func (s *BaseSPLParserListener) ExitTransactionOptionValue(ctx *TransactionOptionValueContext) {}

// EnterTransactionSearchExpression is called when production transactionSearchExpression is entered.
func (s *BaseSPLParserListener) EnterTransactionSearchExpression(ctx *TransactionSearchExpressionContext) {
}

// ExitTransactionSearchExpression is called when production transactionSearchExpression is exited.
func (s *BaseSPLParserListener) ExitTransactionSearchExpression(ctx *TransactionSearchExpressionContext) {
}

// EnterTransactionSearchTerm is called when production transactionSearchTerm is entered.
func (s *BaseSPLParserListener) EnterTransactionSearchTerm(ctx *TransactionSearchTermContext) {}

// ExitTransactionSearchTerm is called when production transactionSearchTerm is exited.
func (s *BaseSPLParserListener) ExitTransactionSearchTerm(ctx *TransactionSearchTermContext) {}

// EnterSpathCommand is called when production spathCommand is entered.
func (s *BaseSPLParserListener) EnterSpathCommand(ctx *SpathCommandContext) {}

// ExitSpathCommand is called when production spathCommand is exited.
func (s *BaseSPLParserListener) ExitSpathCommand(ctx *SpathCommandContext) {}

// EnterSpathOption is called when production spathOption is entered.
func (s *BaseSPLParserListener) EnterSpathOption(ctx *SpathOptionContext) {}

// ExitSpathOption is called when production spathOption is exited.
func (s *BaseSPLParserListener) ExitSpathOption(ctx *SpathOptionContext) {}

// EnterSpathPath is called when production spathPath is entered.
func (s *BaseSPLParserListener) EnterSpathPath(ctx *SpathPathContext) {}

// ExitSpathPath is called when production spathPath is exited.
func (s *BaseSPLParserListener) ExitSpathPath(ctx *SpathPathContext) {}

// EnterSpathPathSuffix is called when production spathPathSuffix is entered.
func (s *BaseSPLParserListener) EnterSpathPathSuffix(ctx *SpathPathSuffixContext) {}

// ExitSpathPathSuffix is called when production spathPathSuffix is exited.
func (s *BaseSPLParserListener) ExitSpathPathSuffix(ctx *SpathPathSuffixContext) {}

// EnterEventstatsCommand is called when production eventstatsCommand is entered.
func (s *BaseSPLParserListener) EnterEventstatsCommand(ctx *EventstatsCommandContext) {}

// ExitEventstatsCommand is called when production eventstatsCommand is exited.
func (s *BaseSPLParserListener) ExitEventstatsCommand(ctx *EventstatsCommandContext) {}

// EnterStreamstatsCommand is called when production streamstatsCommand is entered.
func (s *BaseSPLParserListener) EnterStreamstatsCommand(ctx *StreamstatsCommandContext) {}

// ExitStreamstatsCommand is called when production streamstatsCommand is exited.
func (s *BaseSPLParserListener) ExitStreamstatsCommand(ctx *StreamstatsCommandContext) {}

// EnterStreamstatsOption is called when production streamstatsOption is entered.
func (s *BaseSPLParserListener) EnterStreamstatsOption(ctx *StreamstatsOptionContext) {}

// ExitStreamstatsOption is called when production streamstatsOption is exited.
func (s *BaseSPLParserListener) ExitStreamstatsOption(ctx *StreamstatsOptionContext) {}

// EnterTimechartCommand is called when production timechartCommand is entered.
func (s *BaseSPLParserListener) EnterTimechartCommand(ctx *TimechartCommandContext) {}

// ExitTimechartCommand is called when production timechartCommand is exited.
func (s *BaseSPLParserListener) ExitTimechartCommand(ctx *TimechartCommandContext) {}

// EnterTimechartSeriesWhere is called when production timechartSeriesWhere is entered.
func (s *BaseSPLParserListener) EnterTimechartSeriesWhere(ctx *TimechartSeriesWhereContext) {}

// ExitTimechartSeriesWhere is called when production timechartSeriesWhere is exited.
func (s *BaseSPLParserListener) ExitTimechartSeriesWhere(ctx *TimechartSeriesWhereContext) {}

// EnterTimechartSeriesReducer is called when production timechartSeriesReducer is entered.
func (s *BaseSPLParserListener) EnterTimechartSeriesReducer(ctx *TimechartSeriesReducerContext) {}

// ExitTimechartSeriesReducer is called when production timechartSeriesReducer is exited.
func (s *BaseSPLParserListener) ExitTimechartSeriesReducer(ctx *TimechartSeriesReducerContext) {}

// EnterTimechartOption is called when production timechartOption is entered.
func (s *BaseSPLParserListener) EnterTimechartOption(ctx *TimechartOptionContext) {}

// ExitTimechartOption is called when production timechartOption is exited.
func (s *BaseSPLParserListener) ExitTimechartOption(ctx *TimechartOptionContext) {}

// EnterTimechartWeekSnap is called when production timechartWeekSnap is entered.
func (s *BaseSPLParserListener) EnterTimechartWeekSnap(ctx *TimechartWeekSnapContext) {}

// ExitTimechartWeekSnap is called when production timechartWeekSnap is exited.
func (s *BaseSPLParserListener) ExitTimechartWeekSnap(ctx *TimechartWeekSnapContext) {}

// EnterChartCommand is called when production chartCommand is entered.
func (s *BaseSPLParserListener) EnterChartCommand(ctx *ChartCommandContext) {}

// ExitChartCommand is called when production chartCommand is exited.
func (s *BaseSPLParserListener) ExitChartCommand(ctx *ChartCommandContext) {}

// EnterChartEval is called when production chartEval is entered.
func (s *BaseSPLParserListener) EnterChartEval(ctx *ChartEvalContext) {}

// ExitChartEval is called when production chartEval is exited.
func (s *BaseSPLParserListener) ExitChartEval(ctx *ChartEvalContext) {}

// EnterChartSparkline is called when production chartSparkline is entered.
func (s *BaseSPLParserListener) EnterChartSparkline(ctx *ChartSparklineContext) {}

// ExitChartSparkline is called when production chartSparkline is exited.
func (s *BaseSPLParserListener) ExitChartSparkline(ctx *ChartSparklineContext) {}

// EnterChartSparklineReducer is called when production chartSparklineReducer is entered.
func (s *BaseSPLParserListener) EnterChartSparklineReducer(ctx *ChartSparklineReducerContext) {}

// ExitChartSparklineReducer is called when production chartSparklineReducer is exited.
func (s *BaseSPLParserListener) ExitChartSparklineReducer(ctx *ChartSparklineReducerContext) {}

// EnterChartAggregator is called when production chartAggregator is entered.
func (s *BaseSPLParserListener) EnterChartAggregator(ctx *ChartAggregatorContext) {}

// ExitChartAggregator is called when production chartAggregator is exited.
func (s *BaseSPLParserListener) ExitChartAggregator(ctx *ChartAggregatorContext) {}

// EnterChartOption is called when production chartOption is entered.
func (s *BaseSPLParserListener) EnterChartOption(ctx *ChartOptionContext) {}

// ExitChartOption is called when production chartOption is exited.
func (s *BaseSPLParserListener) ExitChartOption(ctx *ChartOptionContext) {}

// EnterChartDedupOption is called when production chartDedupOption is entered.
func (s *BaseSPLParserListener) EnterChartDedupOption(ctx *ChartDedupOptionContext) {}

// ExitChartDedupOption is called when production chartDedupOption is exited.
func (s *BaseSPLParserListener) ExitChartDedupOption(ctx *ChartDedupOptionContext) {}

// EnterChartRowSplit is called when production chartRowSplit is entered.
func (s *BaseSPLParserListener) EnterChartRowSplit(ctx *ChartRowSplitContext) {}

// ExitChartRowSplit is called when production chartRowSplit is exited.
func (s *BaseSPLParserListener) ExitChartRowSplit(ctx *ChartRowSplitContext) {}

// EnterChartColumnSplit is called when production chartColumnSplit is entered.
func (s *BaseSPLParserListener) EnterChartColumnSplit(ctx *ChartColumnSplitContext) {}

// ExitChartColumnSplit is called when production chartColumnSplit is exited.
func (s *BaseSPLParserListener) ExitChartColumnSplit(ctx *ChartColumnSplitContext) {}

// EnterChartSeriesWhere is called when production chartSeriesWhere is entered.
func (s *BaseSPLParserListener) EnterChartSeriesWhere(ctx *ChartSeriesWhereContext) {}

// ExitChartSeriesWhere is called when production chartSeriesWhere is exited.
func (s *BaseSPLParserListener) ExitChartSeriesWhere(ctx *ChartSeriesWhereContext) {}

// EnterChartSeriesReducer is called when production chartSeriesReducer is entered.
func (s *BaseSPLParserListener) EnterChartSeriesReducer(ctx *ChartSeriesReducerContext) {}

// ExitChartSeriesReducer is called when production chartSeriesReducer is exited.
func (s *BaseSPLParserListener) ExitChartSeriesReducer(ctx *ChartSeriesReducerContext) {}

// EnterChartEvaluatedField is called when production chartEvaluatedField is entered.
func (s *BaseSPLParserListener) EnterChartEvaluatedField(ctx *ChartEvaluatedFieldContext) {}

// ExitChartEvaluatedField is called when production chartEvaluatedField is exited.
func (s *BaseSPLParserListener) ExitChartEvaluatedField(ctx *ChartEvaluatedFieldContext) {}

// EnterChartBinOption is called when production chartBinOption is entered.
func (s *BaseSPLParserListener) EnterChartBinOption(ctx *ChartBinOptionContext) {}

// ExitChartBinOption is called when production chartBinOption is exited.
func (s *BaseSPLParserListener) ExitChartBinOption(ctx *ChartBinOptionContext) {}

// EnterChartSplitOption is called when production chartSplitOption is entered.
func (s *BaseSPLParserListener) EnterChartSplitOption(ctx *ChartSplitOptionContext) {}

// ExitChartSplitOption is called when production chartSplitOption is exited.
func (s *BaseSPLParserListener) ExitChartSplitOption(ctx *ChartSplitOptionContext) {}

// EnterFillnullCommand is called when production fillnullCommand is entered.
func (s *BaseSPLParserListener) EnterFillnullCommand(ctx *FillnullCommandContext) {}

// ExitFillnullCommand is called when production fillnullCommand is exited.
func (s *BaseSPLParserListener) ExitFillnullCommand(ctx *FillnullCommandContext) {}

// EnterFillnullOption is called when production fillnullOption is entered.
func (s *BaseSPLParserListener) EnterFillnullOption(ctx *FillnullOptionContext) {}

// ExitFillnullOption is called when production fillnullOption is exited.
func (s *BaseSPLParserListener) ExitFillnullOption(ctx *FillnullOptionContext) {}

// EnterMakemvCommand is called when production makemvCommand is entered.
func (s *BaseSPLParserListener) EnterMakemvCommand(ctx *MakemvCommandContext) {}

// ExitMakemvCommand is called when production makemvCommand is exited.
func (s *BaseSPLParserListener) ExitMakemvCommand(ctx *MakemvCommandContext) {}

// EnterMakemvOption is called when production makemvOption is entered.
func (s *BaseSPLParserListener) EnterMakemvOption(ctx *MakemvOptionContext) {}

// ExitMakemvOption is called when production makemvOption is exited.
func (s *BaseSPLParserListener) ExitMakemvOption(ctx *MakemvOptionContext) {}

// EnterMvexpandCommand is called when production mvexpandCommand is entered.
func (s *BaseSPLParserListener) EnterMvexpandCommand(ctx *MvexpandCommandContext) {}

// ExitMvexpandCommand is called when production mvexpandCommand is exited.
func (s *BaseSPLParserListener) ExitMvexpandCommand(ctx *MvexpandCommandContext) {}

// EnterFormatCommand is called when production formatCommand is entered.
func (s *BaseSPLParserListener) EnterFormatCommand(ctx *FormatCommandContext) {}

// ExitFormatCommand is called when production formatCommand is exited.
func (s *BaseSPLParserListener) ExitFormatCommand(ctx *FormatCommandContext) {}

// EnterFormatDelimiters is called when production formatDelimiters is entered.
func (s *BaseSPLParserListener) EnterFormatDelimiters(ctx *FormatDelimitersContext) {}

// ExitFormatDelimiters is called when production formatDelimiters is exited.
func (s *BaseSPLParserListener) ExitFormatDelimiters(ctx *FormatDelimitersContext) {}

// EnterFormatOption is called when production formatOption is entered.
func (s *BaseSPLParserListener) EnterFormatOption(ctx *FormatOptionContext) {}

// ExitFormatOption is called when production formatOption is exited.
func (s *BaseSPLParserListener) ExitFormatOption(ctx *FormatOptionContext) {}

// EnterConvertCommand is called when production convertCommand is entered.
func (s *BaseSPLParserListener) EnterConvertCommand(ctx *ConvertCommandContext) {}

// ExitConvertCommand is called when production convertCommand is exited.
func (s *BaseSPLParserListener) ExitConvertCommand(ctx *ConvertCommandContext) {}

// EnterConvertOption is called when production convertOption is entered.
func (s *BaseSPLParserListener) EnterConvertOption(ctx *ConvertOptionContext) {}

// ExitConvertOption is called when production convertOption is exited.
func (s *BaseSPLParserListener) ExitConvertOption(ctx *ConvertOptionContext) {}

// EnterConvertFunction is called when production convertFunction is entered.
func (s *BaseSPLParserListener) EnterConvertFunction(ctx *ConvertFunctionContext) {}

// ExitConvertFunction is called when production convertFunction is exited.
func (s *BaseSPLParserListener) ExitConvertFunction(ctx *ConvertFunctionContext) {}

// EnterBucketCommand is called when production bucketCommand is entered.
func (s *BaseSPLParserListener) EnterBucketCommand(ctx *BucketCommandContext) {}

// ExitBucketCommand is called when production bucketCommand is exited.
func (s *BaseSPLParserListener) ExitBucketCommand(ctx *BucketCommandContext) {}

// EnterBucketOption is called when production bucketOption is entered.
func (s *BaseSPLParserListener) EnterBucketOption(ctx *BucketOptionContext) {}

// ExitBucketOption is called when production bucketOption is exited.
func (s *BaseSPLParserListener) ExitBucketOption(ctx *BucketOptionContext) {}

// EnterBucketLogSpan is called when production bucketLogSpan is entered.
func (s *BaseSPLParserListener) EnterBucketLogSpan(ctx *BucketLogSpanContext) {}

// ExitBucketLogSpan is called when production bucketLogSpan is exited.
func (s *BaseSPLParserListener) ExitBucketLogSpan(ctx *BucketLogSpanContext) {}

// EnterBucketAlignment is called when production bucketAlignment is entered.
func (s *BaseSPLParserListener) EnterBucketAlignment(ctx *BucketAlignmentContext) {}

// ExitBucketAlignment is called when production bucketAlignment is exited.
func (s *BaseSPLParserListener) ExitBucketAlignment(ctx *BucketAlignmentContext) {}

// EnterRestCommand is called when production restCommand is entered.
func (s *BaseSPLParserListener) EnterRestCommand(ctx *RestCommandContext) {}

// ExitRestCommand is called when production restCommand is exited.
func (s *BaseSPLParserListener) ExitRestCommand(ctx *RestCommandContext) {}

// EnterRestArg is called when production restArg is entered.
func (s *BaseSPLParserListener) EnterRestArg(ctx *RestArgContext) {}

// ExitRestArg is called when production restArg is exited.
func (s *BaseSPLParserListener) ExitRestArg(ctx *RestArgContext) {}

// EnterTstatsCommand is called when production tstatsCommand is entered.
func (s *BaseSPLParserListener) EnterTstatsCommand(ctx *TstatsCommandContext) {}

// ExitTstatsCommand is called when production tstatsCommand is exited.
func (s *BaseSPLParserListener) ExitTstatsCommand(ctx *TstatsCommandContext) {}

// EnterTstatsPreOption is called when production tstatsPreOption is entered.
func (s *BaseSPLParserListener) EnterTstatsPreOption(ctx *TstatsPreOptionContext) {}

// ExitTstatsPreOption is called when production tstatsPreOption is exited.
func (s *BaseSPLParserListener) ExitTstatsPreOption(ctx *TstatsPreOptionContext) {}

// EnterTstatsDatamodel is called when production tstatsDatamodel is entered.
func (s *BaseSPLParserListener) EnterTstatsDatamodel(ctx *TstatsDatamodelContext) {}

// ExitTstatsDatamodel is called when production tstatsDatamodel is exited.
func (s *BaseSPLParserListener) ExitTstatsDatamodel(ctx *TstatsDatamodelContext) {}

// EnterTstatsPostOption is called when production tstatsPostOption is entered.
func (s *BaseSPLParserListener) EnterTstatsPostOption(ctx *TstatsPostOptionContext) {}

// ExitTstatsPostOption is called when production tstatsPostOption is exited.
func (s *BaseSPLParserListener) ExitTstatsPostOption(ctx *TstatsPostOptionContext) {}

// EnterMstatsCommand is called when production mstatsCommand is entered.
func (s *BaseSPLParserListener) EnterMstatsCommand(ctx *MstatsCommandContext) {}

// ExitMstatsCommand is called when production mstatsCommand is exited.
func (s *BaseSPLParserListener) ExitMstatsCommand(ctx *MstatsCommandContext) {}

// EnterMstatsTimeOptions is called when production mstatsTimeOptions is entered.
func (s *BaseSPLParserListener) EnterMstatsTimeOptions(ctx *MstatsTimeOptionsContext) {}

// ExitMstatsTimeOptions is called when production mstatsTimeOptions is exited.
func (s *BaseSPLParserListener) ExitMstatsTimeOptions(ctx *MstatsTimeOptionsContext) {}

// EnterMstatsSpanOption is called when production mstatsSpanOption is entered.
func (s *BaseSPLParserListener) EnterMstatsSpanOption(ctx *MstatsSpanOptionContext) {}

// ExitMstatsSpanOption is called when production mstatsSpanOption is exited.
func (s *BaseSPLParserListener) ExitMstatsSpanOption(ctx *MstatsSpanOptionContext) {}

// EnterMstatsEveryOption is called when production mstatsEveryOption is entered.
func (s *BaseSPLParserListener) EnterMstatsEveryOption(ctx *MstatsEveryOptionContext) {}

// ExitMstatsEveryOption is called when production mstatsEveryOption is exited.
func (s *BaseSPLParserListener) ExitMstatsEveryOption(ctx *MstatsEveryOptionContext) {}

// EnterInputlookupCommand is called when production inputlookupCommand is entered.
func (s *BaseSPLParserListener) EnterInputlookupCommand(ctx *InputlookupCommandContext) {}

// ExitInputlookupCommand is called when production inputlookupCommand is exited.
func (s *BaseSPLParserListener) ExitInputlookupCommand(ctx *InputlookupCommandContext) {}

// EnterInputlookupOption is called when production inputlookupOption is entered.
func (s *BaseSPLParserListener) EnterInputlookupOption(ctx *InputlookupOptionContext) {}

// ExitInputlookupOption is called when production inputlookupOption is exited.
func (s *BaseSPLParserListener) ExitInputlookupOption(ctx *InputlookupOptionContext) {}

// EnterFromCommand is called when production fromCommand is entered.
func (s *BaseSPLParserListener) EnterFromCommand(ctx *FromCommandContext) {}

// ExitFromCommand is called when production fromCommand is exited.
func (s *BaseSPLParserListener) ExitFromCommand(ctx *FromCommandContext) {}

// EnterFromDatasetType is called when production fromDatasetType is entered.
func (s *BaseSPLParserListener) EnterFromDatasetType(ctx *FromDatasetTypeContext) {}

// ExitFromDatasetType is called when production fromDatasetType is exited.
func (s *BaseSPLParserListener) ExitFromDatasetType(ctx *FromDatasetTypeContext) {}

// EnterFromDatasetName is called when production fromDatasetName is entered.
func (s *BaseSPLParserListener) EnterFromDatasetName(ctx *FromDatasetNameContext) {}

// ExitFromDatasetName is called when production fromDatasetName is exited.
func (s *BaseSPLParserListener) ExitFromDatasetName(ctx *FromDatasetNameContext) {}

// EnterFromDatasetNamePart is called when production fromDatasetNamePart is entered.
func (s *BaseSPLParserListener) EnterFromDatasetNamePart(ctx *FromDatasetNamePartContext) {}

// ExitFromDatasetNamePart is called when production fromDatasetNamePart is exited.
func (s *BaseSPLParserListener) ExitFromDatasetNamePart(ctx *FromDatasetNamePartContext) {}

// EnterGenericCommand is called when production genericCommand is entered.
func (s *BaseSPLParserListener) EnterGenericCommand(ctx *GenericCommandContext) {}

// ExitGenericCommand is called when production genericCommand is exited.
func (s *BaseSPLParserListener) ExitGenericCommand(ctx *GenericCommandContext) {}

// EnterGenericArg is called when production genericArg is entered.
func (s *BaseSPLParserListener) EnterGenericArg(ctx *GenericArgContext) {}

// ExitGenericArg is called when production genericArg is exited.
func (s *BaseSPLParserListener) ExitGenericArg(ctx *GenericArgContext) {}

// EnterGenericOptionName is called when production genericOptionName is entered.
func (s *BaseSPLParserListener) EnterGenericOptionName(ctx *GenericOptionNameContext) {}

// ExitGenericOptionName is called when production genericOptionName is exited.
func (s *BaseSPLParserListener) ExitGenericOptionName(ctx *GenericOptionNameContext) {}

// EnterSubsearch is called when production subsearch is entered.
func (s *BaseSPLParserListener) EnterSubsearch(ctx *SubsearchContext) {}

// ExitSubsearch is called when production subsearch is exited.
func (s *BaseSPLParserListener) ExitSubsearch(ctx *SubsearchContext) {}

// EnterSearchExpression is called when production searchExpression is entered.
func (s *BaseSPLParserListener) EnterSearchExpression(ctx *SearchExpressionContext) {}

// ExitSearchExpression is called when production searchExpression is exited.
func (s *BaseSPLParserListener) ExitSearchExpression(ctx *SearchExpressionContext) {}

// EnterSearchTerm is called when production searchTerm is entered.
func (s *BaseSPLParserListener) EnterSearchTerm(ctx *SearchTermContext) {}

// ExitSearchTerm is called when production searchTerm is exited.
func (s *BaseSPLParserListener) ExitSearchTerm(ctx *SearchTermContext) {}

// EnterCondition is called when production condition is entered.
func (s *BaseSPLParserListener) EnterCondition(ctx *ConditionContext) {}

// ExitCondition is called when production condition is exited.
func (s *BaseSPLParserListener) ExitCondition(ctx *ConditionContext) {}

// EnterComparisonOp is called when production comparisonOp is entered.
func (s *BaseSPLParserListener) EnterComparisonOp(ctx *ComparisonOpContext) {}

// ExitComparisonOp is called when production comparisonOp is exited.
func (s *BaseSPLParserListener) ExitComparisonOp(ctx *ComparisonOpContext) {}

// EnterLogicalOp is called when production logicalOp is entered.
func (s *BaseSPLParserListener) EnterLogicalOp(ctx *LogicalOpContext) {}

// ExitLogicalOp is called when production logicalOp is exited.
func (s *BaseSPLParserListener) ExitLogicalOp(ctx *LogicalOpContext) {}

// EnterExpression is called when production expression is entered.
func (s *BaseSPLParserListener) EnterExpression(ctx *ExpressionContext) {}

// ExitExpression is called when production expression is exited.
func (s *BaseSPLParserListener) ExitExpression(ctx *ExpressionContext) {}

// EnterOrExpression is called when production orExpression is entered.
func (s *BaseSPLParserListener) EnterOrExpression(ctx *OrExpressionContext) {}

// ExitOrExpression is called when production orExpression is exited.
func (s *BaseSPLParserListener) ExitOrExpression(ctx *OrExpressionContext) {}

// EnterAndExpression is called when production andExpression is entered.
func (s *BaseSPLParserListener) EnterAndExpression(ctx *AndExpressionContext) {}

// ExitAndExpression is called when production andExpression is exited.
func (s *BaseSPLParserListener) ExitAndExpression(ctx *AndExpressionContext) {}

// EnterNotExpression is called when production notExpression is entered.
func (s *BaseSPLParserListener) EnterNotExpression(ctx *NotExpressionContext) {}

// ExitNotExpression is called when production notExpression is exited.
func (s *BaseSPLParserListener) ExitNotExpression(ctx *NotExpressionContext) {}

// EnterComparisonExpression is called when production comparisonExpression is entered.
func (s *BaseSPLParserListener) EnterComparisonExpression(ctx *ComparisonExpressionContext) {}

// ExitComparisonExpression is called when production comparisonExpression is exited.
func (s *BaseSPLParserListener) ExitComparisonExpression(ctx *ComparisonExpressionContext) {}

// EnterArithmeticRhs is called when production arithmeticRhs is entered.
func (s *BaseSPLParserListener) EnterArithmeticRhs(ctx *ArithmeticRhsContext) {}

// ExitArithmeticRhs is called when production arithmeticRhs is exited.
func (s *BaseSPLParserListener) ExitArithmeticRhs(ctx *ArithmeticRhsContext) {}

// EnterEvalAdditiveExpression is called when production evalAdditiveExpression is entered.
func (s *BaseSPLParserListener) EnterEvalAdditiveExpression(ctx *EvalAdditiveExpressionContext) {}

// ExitEvalAdditiveExpression is called when production evalAdditiveExpression is exited.
func (s *BaseSPLParserListener) ExitEvalAdditiveExpression(ctx *EvalAdditiveExpressionContext) {}

// EnterEvalMultiplicativeExpression is called when production evalMultiplicativeExpression is entered.
func (s *BaseSPLParserListener) EnterEvalMultiplicativeExpression(ctx *EvalMultiplicativeExpressionContext) {
}

// ExitEvalMultiplicativeExpression is called when production evalMultiplicativeExpression is exited.
func (s *BaseSPLParserListener) ExitEvalMultiplicativeExpression(ctx *EvalMultiplicativeExpressionContext) {
}

// EnterEvalUnaryExpression is called when production evalUnaryExpression is entered.
func (s *BaseSPLParserListener) EnterEvalUnaryExpression(ctx *EvalUnaryExpressionContext) {}

// ExitEvalUnaryExpression is called when production evalUnaryExpression is exited.
func (s *BaseSPLParserListener) ExitEvalUnaryExpression(ctx *EvalUnaryExpressionContext) {}

// EnterEvalArithmeticPrimary is called when production evalArithmeticPrimary is entered.
func (s *BaseSPLParserListener) EnterEvalArithmeticPrimary(ctx *EvalArithmeticPrimaryContext) {}

// ExitEvalArithmeticPrimary is called when production evalArithmeticPrimary is exited.
func (s *BaseSPLParserListener) ExitEvalArithmeticPrimary(ctx *EvalArithmeticPrimaryContext) {}

// EnterAdditiveExpression is called when production additiveExpression is entered.
func (s *BaseSPLParserListener) EnterAdditiveExpression(ctx *AdditiveExpressionContext) {}

// ExitAdditiveExpression is called when production additiveExpression is exited.
func (s *BaseSPLParserListener) ExitAdditiveExpression(ctx *AdditiveExpressionContext) {}

// EnterMultiplicativeExpression is called when production multiplicativeExpression is entered.
func (s *BaseSPLParserListener) EnterMultiplicativeExpression(ctx *MultiplicativeExpressionContext) {}

// ExitMultiplicativeExpression is called when production multiplicativeExpression is exited.
func (s *BaseSPLParserListener) ExitMultiplicativeExpression(ctx *MultiplicativeExpressionContext) {}

// EnterUnaryExpression is called when production unaryExpression is entered.
func (s *BaseSPLParserListener) EnterUnaryExpression(ctx *UnaryExpressionContext) {}

// ExitUnaryExpression is called when production unaryExpression is exited.
func (s *BaseSPLParserListener) ExitUnaryExpression(ctx *UnaryExpressionContext) {}

// EnterPrimaryExpression is called when production primaryExpression is entered.
func (s *BaseSPLParserListener) EnterPrimaryExpression(ctx *PrimaryExpressionContext) {}

// ExitPrimaryExpression is called when production primaryExpression is exited.
func (s *BaseSPLParserListener) ExitPrimaryExpression(ctx *PrimaryExpressionContext) {}

// EnterFunctionCall is called when production functionCall is entered.
func (s *BaseSPLParserListener) EnterFunctionCall(ctx *FunctionCallContext) {}

// ExitFunctionCall is called when production functionCall is exited.
func (s *BaseSPLParserListener) ExitFunctionCall(ctx *FunctionCallContext) {}

// EnterArgumentList is called when production argumentList is entered.
func (s *BaseSPLParserListener) EnterArgumentList(ctx *ArgumentListContext) {}

// ExitArgumentList is called when production argumentList is exited.
func (s *BaseSPLParserListener) ExitArgumentList(ctx *ArgumentListContext) {}

// EnterValue is called when production value is entered.
func (s *BaseSPLParserListener) EnterValue(ctx *ValueContext) {}

// ExitValue is called when production value is exited.
func (s *BaseSPLParserListener) ExitValue(ctx *ValueContext) {}

// EnterSearchListPattern is called when production searchListPattern is entered.
func (s *BaseSPLParserListener) EnterSearchListPattern(ctx *SearchListPatternContext) {}

// ExitSearchListPattern is called when production searchListPattern is exited.
func (s *BaseSPLParserListener) ExitSearchListPattern(ctx *SearchListPatternContext) {}

// EnterSearchListPatternPart is called when production searchListPatternPart is entered.
func (s *BaseSPLParserListener) EnterSearchListPatternPart(ctx *SearchListPatternPartContext) {}

// ExitSearchListPatternPart is called when production searchListPatternPart is exited.
func (s *BaseSPLParserListener) ExitSearchListPatternPart(ctx *SearchListPatternPartContext) {}

// EnterBareValue is called when production bareValue is entered.
func (s *BaseSPLParserListener) EnterBareValue(ctx *BareValueContext) {}

// ExitBareValue is called when production bareValue is exited.
func (s *BaseSPLParserListener) ExitBareValue(ctx *BareValueContext) {}

// EnterBareValuePart is called when production bareValuePart is entered.
func (s *BaseSPLParserListener) EnterBareValuePart(ctx *BareValuePartContext) {}

// ExitBareValuePart is called when production bareValuePart is exited.
func (s *BaseSPLParserListener) ExitBareValuePart(ctx *BareValuePartContext) {}

// EnterKeywordName is called when production keywordName is entered.
func (s *BaseSPLParserListener) EnterKeywordName(ctx *KeywordNameContext) {}

// ExitKeywordName is called when production keywordName is exited.
func (s *BaseSPLParserListener) ExitKeywordName(ctx *KeywordNameContext) {}

// EnterColonValue is called when production colonValue is entered.
func (s *BaseSPLParserListener) EnterColonValue(ctx *ColonValueContext) {}

// ExitColonValue is called when production colonValue is exited.
func (s *BaseSPLParserListener) ExitColonValue(ctx *ColonValueContext) {}

// EnterExtendedIdentifier is called when production extendedIdentifier is entered.
func (s *BaseSPLParserListener) EnterExtendedIdentifier(ctx *ExtendedIdentifierContext) {}

// ExitExtendedIdentifier is called when production extendedIdentifier is exited.
func (s *BaseSPLParserListener) ExitExtendedIdentifier(ctx *ExtendedIdentifierContext) {}

// EnterWildcardValue is called when production wildcardValue is entered.
func (s *BaseSPLParserListener) EnterWildcardValue(ctx *WildcardValueContext) {}

// ExitWildcardValue is called when production wildcardValue is exited.
func (s *BaseSPLParserListener) ExitWildcardValue(ctx *WildcardValueContext) {}

// EnterBareWord is called when production bareWord is entered.
func (s *BaseSPLParserListener) EnterBareWord(ctx *BareWordContext) {}

// ExitBareWord is called when production bareWord is exited.
func (s *BaseSPLParserListener) ExitBareWord(ctx *BareWordContext) {}

// EnterFieldName is called when production fieldName is entered.
func (s *BaseSPLParserListener) EnterFieldName(ctx *FieldNameContext) {}

// ExitFieldName is called when production fieldName is exited.
func (s *BaseSPLParserListener) ExitFieldName(ctx *FieldNameContext) {}

// EnterFieldNameSuffix is called when production fieldNameSuffix is entered.
func (s *BaseSPLParserListener) EnterFieldNameSuffix(ctx *FieldNameSuffixContext) {}

// ExitFieldNameSuffix is called when production fieldNameSuffix is exited.
func (s *BaseSPLParserListener) ExitFieldNameSuffix(ctx *FieldNameSuffixContext) {}

// EnterFieldNameBase is called when production fieldNameBase is entered.
func (s *BaseSPLParserListener) EnterFieldNameBase(ctx *FieldNameBaseContext) {}

// ExitFieldNameBase is called when production fieldNameBase is exited.
func (s *BaseSPLParserListener) ExitFieldNameBase(ctx *FieldNameBaseContext) {}

// EnterFieldList is called when production fieldList is entered.
func (s *BaseSPLParserListener) EnterFieldList(ctx *FieldListContext) {}

// ExitFieldList is called when production fieldList is exited.
func (s *BaseSPLParserListener) ExitFieldList(ctx *FieldListContext) {}

// EnterFieldOrQuoted is called when production fieldOrQuoted is entered.
func (s *BaseSPLParserListener) EnterFieldOrQuoted(ctx *FieldOrQuotedContext) {}

// ExitFieldOrQuoted is called when production fieldOrQuoted is exited.
func (s *BaseSPLParserListener) ExitFieldOrQuoted(ctx *FieldOrQuotedContext) {}

// EnterValueList is called when production valueList is entered.
func (s *BaseSPLParserListener) EnterValueList(ctx *ValueListContext) {}

// ExitValueList is called when production valueList is exited.
func (s *BaseSPLParserListener) ExitValueList(ctx *ValueListContext) {}

// EnterArithmeticPathSuffix is called when production arithmeticPathSuffix is entered.
func (s *BaseSPLParserListener) EnterArithmeticPathSuffix(ctx *ArithmeticPathSuffixContext) {}

// ExitArithmeticPathSuffix is called when production arithmeticPathSuffix is exited.
func (s *BaseSPLParserListener) ExitArithmeticPathSuffix(ctx *ArithmeticPathSuffixContext) {}

// EnterSignedSearchValue is called when production signedSearchValue is entered.
func (s *BaseSPLParserListener) EnterSignedSearchValue(ctx *SignedSearchValueContext) {}

// ExitSignedSearchValue is called when production signedSearchValue is exited.
func (s *BaseSPLParserListener) ExitSignedSearchValue(ctx *SignedSearchValueContext) {}
