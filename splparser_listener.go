// Code generated from SPLParser.g4 by ANTLR 4.13.2. DO NOT EDIT.

package spl // SPLParser
import "github.com/antlr4-go/antlr/v4"

// SPLParserListener is a complete listener for a parse tree produced by SPLParser.
type SPLParserListener interface {
	antlr.ParseTreeListener

	// EnterRoot is called when entering the root production.
	EnterRoot(c *RootContext)

	// EnterQuery is called when entering the query production.
	EnterQuery(c *QueryContext)

	// EnterPipelineStage is called when entering the pipelineStage production.
	EnterPipelineStage(c *PipelineStageContext)

	// EnterAutoregressCommand is called when entering the autoregressCommand production.
	EnterAutoregressCommand(c *AutoregressCommandContext)

	// EnterAccumCommand is called when entering the accumCommand production.
	EnterAccumCommand(c *AccumCommandContext)

	// EnterSearchCommand is called when entering the searchCommand production.
	EnterSearchCommand(c *SearchCommandContext)

	// EnterWhereCommand is called when entering the whereCommand production.
	EnterWhereCommand(c *WhereCommandContext)

	// EnterEvalCommand is called when entering the evalCommand production.
	EnterEvalCommand(c *EvalCommandContext)

	// EnterEvalAssignment is called when entering the evalAssignment production.
	EnterEvalAssignment(c *EvalAssignmentContext)

	// EnterFieldformatCommand is called when entering the fieldformatCommand production.
	EnterFieldformatCommand(c *FieldformatCommandContext)

	// EnterStatsCommand is called when entering the statsCommand production.
	EnterStatsCommand(c *StatsCommandContext)

	// EnterStatsFunction is called when entering the statsFunction production.
	EnterStatsFunction(c *StatsFunctionContext)

	// EnterTableCommand is called when entering the tableCommand production.
	EnterTableCommand(c *TableCommandContext)

	// EnterFieldsCommand is called when entering the fieldsCommand production.
	EnterFieldsCommand(c *FieldsCommandContext)

	// EnterRenameCommand is called when entering the renameCommand production.
	EnterRenameCommand(c *RenameCommandContext)

	// EnterRenameSpec is called when entering the renameSpec production.
	EnterRenameSpec(c *RenameSpecContext)

	// EnterRenameWildcardOperand is called when entering the renameWildcardOperand production.
	EnterRenameWildcardOperand(c *RenameWildcardOperandContext)

	// EnterRexCommand is called when entering the rexCommand production.
	EnterRexCommand(c *RexCommandContext)

	// EnterRexOption is called when entering the rexOption production.
	EnterRexOption(c *RexOptionContext)

	// EnterDedupCommand is called when entering the dedupCommand production.
	EnterDedupCommand(c *DedupCommandContext)

	// EnterDedupOption is called when entering the dedupOption production.
	EnterDedupOption(c *DedupOptionContext)

	// EnterDedupSortby is called when entering the dedupSortby production.
	EnterDedupSortby(c *DedupSortbyContext)

	// EnterDedupSortField is called when entering the dedupSortField production.
	EnterDedupSortField(c *DedupSortFieldContext)

	// EnterSortCommand is called when entering the sortCommand production.
	EnterSortCommand(c *SortCommandContext)

	// EnterSortDirection is called when entering the sortDirection production.
	EnterSortDirection(c *SortDirectionContext)

	// EnterSortField is called when entering the sortField production.
	EnterSortField(c *SortFieldContext)

	// EnterSortFieldWrapper is called when entering the sortFieldWrapper production.
	EnterSortFieldWrapper(c *SortFieldWrapperContext)

	// EnterHeadCommand is called when entering the headCommand production.
	EnterHeadCommand(c *HeadCommandContext)

	// EnterHeadOption is called when entering the headOption production.
	EnterHeadOption(c *HeadOptionContext)

	// EnterTailCommand is called when entering the tailCommand production.
	EnterTailCommand(c *TailCommandContext)

	// EnterTopCommand is called when entering the topCommand production.
	EnterTopCommand(c *TopCommandContext)

	// EnterTopOption is called when entering the topOption production.
	EnterTopOption(c *TopOptionContext)

	// EnterRareCommand is called when entering the rareCommand production.
	EnterRareCommand(c *RareCommandContext)

	// EnterLookupCommand is called when entering the lookupCommand production.
	EnterLookupCommand(c *LookupCommandContext)

	// EnterLookupOutput is called when entering the lookupOutput production.
	EnterLookupOutput(c *LookupOutputContext)

	// EnterLookupField is called when entering the lookupField production.
	EnterLookupField(c *LookupFieldContext)

	// EnterLookupOption is called when entering the lookupOption production.
	EnterLookupOption(c *LookupOptionContext)

	// EnterJoinCommand is called when entering the joinCommand production.
	EnterJoinCommand(c *JoinCommandContext)

	// EnterJoinDataset is called when entering the joinDataset production.
	EnterJoinDataset(c *JoinDatasetContext)

	// EnterJoinAliasWhere is called when entering the joinAliasWhere production.
	EnterJoinAliasWhere(c *JoinAliasWhereContext)

	// EnterJoinAliasPair is called when entering the joinAliasPair production.
	EnterJoinAliasPair(c *JoinAliasPairContext)

	// EnterJoinOption is called when entering the joinOption production.
	EnterJoinOption(c *JoinOptionContext)

	// EnterAppendCommand is called when entering the appendCommand production.
	EnterAppendCommand(c *AppendCommandContext)

	// EnterAppendOption is called when entering the appendOption production.
	EnterAppendOption(c *AppendOptionContext)

	// EnterTransactionCommand is called when entering the transactionCommand production.
	EnterTransactionCommand(c *TransactionCommandContext)

	// EnterTransactionOption is called when entering the transactionOption production.
	EnterTransactionOption(c *TransactionOptionContext)

	// EnterTransactionMvlistValue is called when entering the transactionMvlistValue production.
	EnterTransactionMvlistValue(c *TransactionMvlistValueContext)

	// EnterTransactionOptionValue is called when entering the transactionOptionValue production.
	EnterTransactionOptionValue(c *TransactionOptionValueContext)

	// EnterTransactionSearchExpression is called when entering the transactionSearchExpression production.
	EnterTransactionSearchExpression(c *TransactionSearchExpressionContext)

	// EnterTransactionSearchTerm is called when entering the transactionSearchTerm production.
	EnterTransactionSearchTerm(c *TransactionSearchTermContext)

	// EnterSpathCommand is called when entering the spathCommand production.
	EnterSpathCommand(c *SpathCommandContext)

	// EnterSpathOption is called when entering the spathOption production.
	EnterSpathOption(c *SpathOptionContext)

	// EnterSpathPath is called when entering the spathPath production.
	EnterSpathPath(c *SpathPathContext)

	// EnterSpathPathSuffix is called when entering the spathPathSuffix production.
	EnterSpathPathSuffix(c *SpathPathSuffixContext)

	// EnterEventstatsCommand is called when entering the eventstatsCommand production.
	EnterEventstatsCommand(c *EventstatsCommandContext)

	// EnterStreamstatsCommand is called when entering the streamstatsCommand production.
	EnterStreamstatsCommand(c *StreamstatsCommandContext)

	// EnterStreamstatsOption is called when entering the streamstatsOption production.
	EnterStreamstatsOption(c *StreamstatsOptionContext)

	// EnterTimechartCommand is called when entering the timechartCommand production.
	EnterTimechartCommand(c *TimechartCommandContext)

	// EnterTimechartSeriesWhere is called when entering the timechartSeriesWhere production.
	EnterTimechartSeriesWhere(c *TimechartSeriesWhereContext)

	// EnterTimechartSeriesReducer is called when entering the timechartSeriesReducer production.
	EnterTimechartSeriesReducer(c *TimechartSeriesReducerContext)

	// EnterTimechartOption is called when entering the timechartOption production.
	EnterTimechartOption(c *TimechartOptionContext)

	// EnterTimechartWeekSnap is called when entering the timechartWeekSnap production.
	EnterTimechartWeekSnap(c *TimechartWeekSnapContext)

	// EnterChartCommand is called when entering the chartCommand production.
	EnterChartCommand(c *ChartCommandContext)

	// EnterChartEval is called when entering the chartEval production.
	EnterChartEval(c *ChartEvalContext)

	// EnterChartSparkline is called when entering the chartSparkline production.
	EnterChartSparkline(c *ChartSparklineContext)

	// EnterChartSparklineReducer is called when entering the chartSparklineReducer production.
	EnterChartSparklineReducer(c *ChartSparklineReducerContext)

	// EnterChartAggregator is called when entering the chartAggregator production.
	EnterChartAggregator(c *ChartAggregatorContext)

	// EnterChartOption is called when entering the chartOption production.
	EnterChartOption(c *ChartOptionContext)

	// EnterChartDedupOption is called when entering the chartDedupOption production.
	EnterChartDedupOption(c *ChartDedupOptionContext)

	// EnterChartRowSplit is called when entering the chartRowSplit production.
	EnterChartRowSplit(c *ChartRowSplitContext)

	// EnterChartColumnSplit is called when entering the chartColumnSplit production.
	EnterChartColumnSplit(c *ChartColumnSplitContext)

	// EnterChartSeriesWhere is called when entering the chartSeriesWhere production.
	EnterChartSeriesWhere(c *ChartSeriesWhereContext)

	// EnterChartSeriesReducer is called when entering the chartSeriesReducer production.
	EnterChartSeriesReducer(c *ChartSeriesReducerContext)

	// EnterChartEvaluatedField is called when entering the chartEvaluatedField production.
	EnterChartEvaluatedField(c *ChartEvaluatedFieldContext)

	// EnterChartBinOption is called when entering the chartBinOption production.
	EnterChartBinOption(c *ChartBinOptionContext)

	// EnterChartSplitOption is called when entering the chartSplitOption production.
	EnterChartSplitOption(c *ChartSplitOptionContext)

	// EnterFillnullCommand is called when entering the fillnullCommand production.
	EnterFillnullCommand(c *FillnullCommandContext)

	// EnterFillnullOption is called when entering the fillnullOption production.
	EnterFillnullOption(c *FillnullOptionContext)

	// EnterMakemvCommand is called when entering the makemvCommand production.
	EnterMakemvCommand(c *MakemvCommandContext)

	// EnterMakemvOption is called when entering the makemvOption production.
	EnterMakemvOption(c *MakemvOptionContext)

	// EnterMvexpandCommand is called when entering the mvexpandCommand production.
	EnterMvexpandCommand(c *MvexpandCommandContext)

	// EnterFormatCommand is called when entering the formatCommand production.
	EnterFormatCommand(c *FormatCommandContext)

	// EnterFormatDelimiters is called when entering the formatDelimiters production.
	EnterFormatDelimiters(c *FormatDelimitersContext)

	// EnterFormatOption is called when entering the formatOption production.
	EnterFormatOption(c *FormatOptionContext)

	// EnterConvertCommand is called when entering the convertCommand production.
	EnterConvertCommand(c *ConvertCommandContext)

	// EnterConvertOption is called when entering the convertOption production.
	EnterConvertOption(c *ConvertOptionContext)

	// EnterConvertFunction is called when entering the convertFunction production.
	EnterConvertFunction(c *ConvertFunctionContext)

	// EnterBucketCommand is called when entering the bucketCommand production.
	EnterBucketCommand(c *BucketCommandContext)

	// EnterBucketOption is called when entering the bucketOption production.
	EnterBucketOption(c *BucketOptionContext)

	// EnterBucketLogSpan is called when entering the bucketLogSpan production.
	EnterBucketLogSpan(c *BucketLogSpanContext)

	// EnterBucketAlignment is called when entering the bucketAlignment production.
	EnterBucketAlignment(c *BucketAlignmentContext)

	// EnterRestCommand is called when entering the restCommand production.
	EnterRestCommand(c *RestCommandContext)

	// EnterRestArg is called when entering the restArg production.
	EnterRestArg(c *RestArgContext)

	// EnterTstatsCommand is called when entering the tstatsCommand production.
	EnterTstatsCommand(c *TstatsCommandContext)

	// EnterTstatsPreOption is called when entering the tstatsPreOption production.
	EnterTstatsPreOption(c *TstatsPreOptionContext)

	// EnterTstatsDatamodel is called when entering the tstatsDatamodel production.
	EnterTstatsDatamodel(c *TstatsDatamodelContext)

	// EnterTstatsPostOption is called when entering the tstatsPostOption production.
	EnterTstatsPostOption(c *TstatsPostOptionContext)

	// EnterMstatsCommand is called when entering the mstatsCommand production.
	EnterMstatsCommand(c *MstatsCommandContext)

	// EnterMstatsTimeOptions is called when entering the mstatsTimeOptions production.
	EnterMstatsTimeOptions(c *MstatsTimeOptionsContext)

	// EnterMstatsSpanOption is called when entering the mstatsSpanOption production.
	EnterMstatsSpanOption(c *MstatsSpanOptionContext)

	// EnterMstatsEveryOption is called when entering the mstatsEveryOption production.
	EnterMstatsEveryOption(c *MstatsEveryOptionContext)

	// EnterInputlookupCommand is called when entering the inputlookupCommand production.
	EnterInputlookupCommand(c *InputlookupCommandContext)

	// EnterInputlookupOption is called when entering the inputlookupOption production.
	EnterInputlookupOption(c *InputlookupOptionContext)

	// EnterFromCommand is called when entering the fromCommand production.
	EnterFromCommand(c *FromCommandContext)

	// EnterFromDatasetType is called when entering the fromDatasetType production.
	EnterFromDatasetType(c *FromDatasetTypeContext)

	// EnterFromDatasetName is called when entering the fromDatasetName production.
	EnterFromDatasetName(c *FromDatasetNameContext)

	// EnterFromDatasetNamePart is called when entering the fromDatasetNamePart production.
	EnterFromDatasetNamePart(c *FromDatasetNamePartContext)

	// EnterGenericCommand is called when entering the genericCommand production.
	EnterGenericCommand(c *GenericCommandContext)

	// EnterGenericArg is called when entering the genericArg production.
	EnterGenericArg(c *GenericArgContext)

	// EnterGenericOptionName is called when entering the genericOptionName production.
	EnterGenericOptionName(c *GenericOptionNameContext)

	// EnterSubsearch is called when entering the subsearch production.
	EnterSubsearch(c *SubsearchContext)

	// EnterSearchExpression is called when entering the searchExpression production.
	EnterSearchExpression(c *SearchExpressionContext)

	// EnterSearchTerm is called when entering the searchTerm production.
	EnterSearchTerm(c *SearchTermContext)

	// EnterCondition is called when entering the condition production.
	EnterCondition(c *ConditionContext)

	// EnterComparisonOp is called when entering the comparisonOp production.
	EnterComparisonOp(c *ComparisonOpContext)

	// EnterLogicalOp is called when entering the logicalOp production.
	EnterLogicalOp(c *LogicalOpContext)

	// EnterExpression is called when entering the expression production.
	EnterExpression(c *ExpressionContext)

	// EnterOrExpression is called when entering the orExpression production.
	EnterOrExpression(c *OrExpressionContext)

	// EnterAndExpression is called when entering the andExpression production.
	EnterAndExpression(c *AndExpressionContext)

	// EnterNotExpression is called when entering the notExpression production.
	EnterNotExpression(c *NotExpressionContext)

	// EnterComparisonExpression is called when entering the comparisonExpression production.
	EnterComparisonExpression(c *ComparisonExpressionContext)

	// EnterArithmeticRhs is called when entering the arithmeticRhs production.
	EnterArithmeticRhs(c *ArithmeticRhsContext)

	// EnterEvalAdditiveExpression is called when entering the evalAdditiveExpression production.
	EnterEvalAdditiveExpression(c *EvalAdditiveExpressionContext)

	// EnterEvalMultiplicativeExpression is called when entering the evalMultiplicativeExpression production.
	EnterEvalMultiplicativeExpression(c *EvalMultiplicativeExpressionContext)

	// EnterEvalUnaryExpression is called when entering the evalUnaryExpression production.
	EnterEvalUnaryExpression(c *EvalUnaryExpressionContext)

	// EnterEvalArithmeticPrimary is called when entering the evalArithmeticPrimary production.
	EnterEvalArithmeticPrimary(c *EvalArithmeticPrimaryContext)

	// EnterAdditiveExpression is called when entering the additiveExpression production.
	EnterAdditiveExpression(c *AdditiveExpressionContext)

	// EnterMultiplicativeExpression is called when entering the multiplicativeExpression production.
	EnterMultiplicativeExpression(c *MultiplicativeExpressionContext)

	// EnterUnaryExpression is called when entering the unaryExpression production.
	EnterUnaryExpression(c *UnaryExpressionContext)

	// EnterPrimaryExpression is called when entering the primaryExpression production.
	EnterPrimaryExpression(c *PrimaryExpressionContext)

	// EnterFunctionCall is called when entering the functionCall production.
	EnterFunctionCall(c *FunctionCallContext)

	// EnterArgumentList is called when entering the argumentList production.
	EnterArgumentList(c *ArgumentListContext)

	// EnterValue is called when entering the value production.
	EnterValue(c *ValueContext)

	// EnterSearchListPattern is called when entering the searchListPattern production.
	EnterSearchListPattern(c *SearchListPatternContext)

	// EnterSearchListPatternPart is called when entering the searchListPatternPart production.
	EnterSearchListPatternPart(c *SearchListPatternPartContext)

	// EnterBareValue is called when entering the bareValue production.
	EnterBareValue(c *BareValueContext)

	// EnterBareValuePart is called when entering the bareValuePart production.
	EnterBareValuePart(c *BareValuePartContext)

	// EnterKeywordName is called when entering the keywordName production.
	EnterKeywordName(c *KeywordNameContext)

	// EnterColonValue is called when entering the colonValue production.
	EnterColonValue(c *ColonValueContext)

	// EnterExtendedIdentifier is called when entering the extendedIdentifier production.
	EnterExtendedIdentifier(c *ExtendedIdentifierContext)

	// EnterWildcardValue is called when entering the wildcardValue production.
	EnterWildcardValue(c *WildcardValueContext)

	// EnterBareWord is called when entering the bareWord production.
	EnterBareWord(c *BareWordContext)

	// EnterFieldName is called when entering the fieldName production.
	EnterFieldName(c *FieldNameContext)

	// EnterFieldNameSuffix is called when entering the fieldNameSuffix production.
	EnterFieldNameSuffix(c *FieldNameSuffixContext)

	// EnterFieldNameBase is called when entering the fieldNameBase production.
	EnterFieldNameBase(c *FieldNameBaseContext)

	// EnterFieldList is called when entering the fieldList production.
	EnterFieldList(c *FieldListContext)

	// EnterFieldOrQuoted is called when entering the fieldOrQuoted production.
	EnterFieldOrQuoted(c *FieldOrQuotedContext)

	// EnterValueList is called when entering the valueList production.
	EnterValueList(c *ValueListContext)

	// EnterArithmeticPathSuffix is called when entering the arithmeticPathSuffix production.
	EnterArithmeticPathSuffix(c *ArithmeticPathSuffixContext)

	// EnterSignedSearchValue is called when entering the signedSearchValue production.
	EnterSignedSearchValue(c *SignedSearchValueContext)

	// ExitRoot is called when exiting the root production.
	ExitRoot(c *RootContext)

	// ExitQuery is called when exiting the query production.
	ExitQuery(c *QueryContext)

	// ExitPipelineStage is called when exiting the pipelineStage production.
	ExitPipelineStage(c *PipelineStageContext)

	// ExitAutoregressCommand is called when exiting the autoregressCommand production.
	ExitAutoregressCommand(c *AutoregressCommandContext)

	// ExitAccumCommand is called when exiting the accumCommand production.
	ExitAccumCommand(c *AccumCommandContext)

	// ExitSearchCommand is called when exiting the searchCommand production.
	ExitSearchCommand(c *SearchCommandContext)

	// ExitWhereCommand is called when exiting the whereCommand production.
	ExitWhereCommand(c *WhereCommandContext)

	// ExitEvalCommand is called when exiting the evalCommand production.
	ExitEvalCommand(c *EvalCommandContext)

	// ExitEvalAssignment is called when exiting the evalAssignment production.
	ExitEvalAssignment(c *EvalAssignmentContext)

	// ExitFieldformatCommand is called when exiting the fieldformatCommand production.
	ExitFieldformatCommand(c *FieldformatCommandContext)

	// ExitStatsCommand is called when exiting the statsCommand production.
	ExitStatsCommand(c *StatsCommandContext)

	// ExitStatsFunction is called when exiting the statsFunction production.
	ExitStatsFunction(c *StatsFunctionContext)

	// ExitTableCommand is called when exiting the tableCommand production.
	ExitTableCommand(c *TableCommandContext)

	// ExitFieldsCommand is called when exiting the fieldsCommand production.
	ExitFieldsCommand(c *FieldsCommandContext)

	// ExitRenameCommand is called when exiting the renameCommand production.
	ExitRenameCommand(c *RenameCommandContext)

	// ExitRenameSpec is called when exiting the renameSpec production.
	ExitRenameSpec(c *RenameSpecContext)

	// ExitRenameWildcardOperand is called when exiting the renameWildcardOperand production.
	ExitRenameWildcardOperand(c *RenameWildcardOperandContext)

	// ExitRexCommand is called when exiting the rexCommand production.
	ExitRexCommand(c *RexCommandContext)

	// ExitRexOption is called when exiting the rexOption production.
	ExitRexOption(c *RexOptionContext)

	// ExitDedupCommand is called when exiting the dedupCommand production.
	ExitDedupCommand(c *DedupCommandContext)

	// ExitDedupOption is called when exiting the dedupOption production.
	ExitDedupOption(c *DedupOptionContext)

	// ExitDedupSortby is called when exiting the dedupSortby production.
	ExitDedupSortby(c *DedupSortbyContext)

	// ExitDedupSortField is called when exiting the dedupSortField production.
	ExitDedupSortField(c *DedupSortFieldContext)

	// ExitSortCommand is called when exiting the sortCommand production.
	ExitSortCommand(c *SortCommandContext)

	// ExitSortDirection is called when exiting the sortDirection production.
	ExitSortDirection(c *SortDirectionContext)

	// ExitSortField is called when exiting the sortField production.
	ExitSortField(c *SortFieldContext)

	// ExitSortFieldWrapper is called when exiting the sortFieldWrapper production.
	ExitSortFieldWrapper(c *SortFieldWrapperContext)

	// ExitHeadCommand is called when exiting the headCommand production.
	ExitHeadCommand(c *HeadCommandContext)

	// ExitHeadOption is called when exiting the headOption production.
	ExitHeadOption(c *HeadOptionContext)

	// ExitTailCommand is called when exiting the tailCommand production.
	ExitTailCommand(c *TailCommandContext)

	// ExitTopCommand is called when exiting the topCommand production.
	ExitTopCommand(c *TopCommandContext)

	// ExitTopOption is called when exiting the topOption production.
	ExitTopOption(c *TopOptionContext)

	// ExitRareCommand is called when exiting the rareCommand production.
	ExitRareCommand(c *RareCommandContext)

	// ExitLookupCommand is called when exiting the lookupCommand production.
	ExitLookupCommand(c *LookupCommandContext)

	// ExitLookupOutput is called when exiting the lookupOutput production.
	ExitLookupOutput(c *LookupOutputContext)

	// ExitLookupField is called when exiting the lookupField production.
	ExitLookupField(c *LookupFieldContext)

	// ExitLookupOption is called when exiting the lookupOption production.
	ExitLookupOption(c *LookupOptionContext)

	// ExitJoinCommand is called when exiting the joinCommand production.
	ExitJoinCommand(c *JoinCommandContext)

	// ExitJoinDataset is called when exiting the joinDataset production.
	ExitJoinDataset(c *JoinDatasetContext)

	// ExitJoinAliasWhere is called when exiting the joinAliasWhere production.
	ExitJoinAliasWhere(c *JoinAliasWhereContext)

	// ExitJoinAliasPair is called when exiting the joinAliasPair production.
	ExitJoinAliasPair(c *JoinAliasPairContext)

	// ExitJoinOption is called when exiting the joinOption production.
	ExitJoinOption(c *JoinOptionContext)

	// ExitAppendCommand is called when exiting the appendCommand production.
	ExitAppendCommand(c *AppendCommandContext)

	// ExitAppendOption is called when exiting the appendOption production.
	ExitAppendOption(c *AppendOptionContext)

	// ExitTransactionCommand is called when exiting the transactionCommand production.
	ExitTransactionCommand(c *TransactionCommandContext)

	// ExitTransactionOption is called when exiting the transactionOption production.
	ExitTransactionOption(c *TransactionOptionContext)

	// ExitTransactionMvlistValue is called when exiting the transactionMvlistValue production.
	ExitTransactionMvlistValue(c *TransactionMvlistValueContext)

	// ExitTransactionOptionValue is called when exiting the transactionOptionValue production.
	ExitTransactionOptionValue(c *TransactionOptionValueContext)

	// ExitTransactionSearchExpression is called when exiting the transactionSearchExpression production.
	ExitTransactionSearchExpression(c *TransactionSearchExpressionContext)

	// ExitTransactionSearchTerm is called when exiting the transactionSearchTerm production.
	ExitTransactionSearchTerm(c *TransactionSearchTermContext)

	// ExitSpathCommand is called when exiting the spathCommand production.
	ExitSpathCommand(c *SpathCommandContext)

	// ExitSpathOption is called when exiting the spathOption production.
	ExitSpathOption(c *SpathOptionContext)

	// ExitSpathPath is called when exiting the spathPath production.
	ExitSpathPath(c *SpathPathContext)

	// ExitSpathPathSuffix is called when exiting the spathPathSuffix production.
	ExitSpathPathSuffix(c *SpathPathSuffixContext)

	// ExitEventstatsCommand is called when exiting the eventstatsCommand production.
	ExitEventstatsCommand(c *EventstatsCommandContext)

	// ExitStreamstatsCommand is called when exiting the streamstatsCommand production.
	ExitStreamstatsCommand(c *StreamstatsCommandContext)

	// ExitStreamstatsOption is called when exiting the streamstatsOption production.
	ExitStreamstatsOption(c *StreamstatsOptionContext)

	// ExitTimechartCommand is called when exiting the timechartCommand production.
	ExitTimechartCommand(c *TimechartCommandContext)

	// ExitTimechartSeriesWhere is called when exiting the timechartSeriesWhere production.
	ExitTimechartSeriesWhere(c *TimechartSeriesWhereContext)

	// ExitTimechartSeriesReducer is called when exiting the timechartSeriesReducer production.
	ExitTimechartSeriesReducer(c *TimechartSeriesReducerContext)

	// ExitTimechartOption is called when exiting the timechartOption production.
	ExitTimechartOption(c *TimechartOptionContext)

	// ExitTimechartWeekSnap is called when exiting the timechartWeekSnap production.
	ExitTimechartWeekSnap(c *TimechartWeekSnapContext)

	// ExitChartCommand is called when exiting the chartCommand production.
	ExitChartCommand(c *ChartCommandContext)

	// ExitChartEval is called when exiting the chartEval production.
	ExitChartEval(c *ChartEvalContext)

	// ExitChartSparkline is called when exiting the chartSparkline production.
	ExitChartSparkline(c *ChartSparklineContext)

	// ExitChartSparklineReducer is called when exiting the chartSparklineReducer production.
	ExitChartSparklineReducer(c *ChartSparklineReducerContext)

	// ExitChartAggregator is called when exiting the chartAggregator production.
	ExitChartAggregator(c *ChartAggregatorContext)

	// ExitChartOption is called when exiting the chartOption production.
	ExitChartOption(c *ChartOptionContext)

	// ExitChartDedupOption is called when exiting the chartDedupOption production.
	ExitChartDedupOption(c *ChartDedupOptionContext)

	// ExitChartRowSplit is called when exiting the chartRowSplit production.
	ExitChartRowSplit(c *ChartRowSplitContext)

	// ExitChartColumnSplit is called when exiting the chartColumnSplit production.
	ExitChartColumnSplit(c *ChartColumnSplitContext)

	// ExitChartSeriesWhere is called when exiting the chartSeriesWhere production.
	ExitChartSeriesWhere(c *ChartSeriesWhereContext)

	// ExitChartSeriesReducer is called when exiting the chartSeriesReducer production.
	ExitChartSeriesReducer(c *ChartSeriesReducerContext)

	// ExitChartEvaluatedField is called when exiting the chartEvaluatedField production.
	ExitChartEvaluatedField(c *ChartEvaluatedFieldContext)

	// ExitChartBinOption is called when exiting the chartBinOption production.
	ExitChartBinOption(c *ChartBinOptionContext)

	// ExitChartSplitOption is called when exiting the chartSplitOption production.
	ExitChartSplitOption(c *ChartSplitOptionContext)

	// ExitFillnullCommand is called when exiting the fillnullCommand production.
	ExitFillnullCommand(c *FillnullCommandContext)

	// ExitFillnullOption is called when exiting the fillnullOption production.
	ExitFillnullOption(c *FillnullOptionContext)

	// ExitMakemvCommand is called when exiting the makemvCommand production.
	ExitMakemvCommand(c *MakemvCommandContext)

	// ExitMakemvOption is called when exiting the makemvOption production.
	ExitMakemvOption(c *MakemvOptionContext)

	// ExitMvexpandCommand is called when exiting the mvexpandCommand production.
	ExitMvexpandCommand(c *MvexpandCommandContext)

	// ExitFormatCommand is called when exiting the formatCommand production.
	ExitFormatCommand(c *FormatCommandContext)

	// ExitFormatDelimiters is called when exiting the formatDelimiters production.
	ExitFormatDelimiters(c *FormatDelimitersContext)

	// ExitFormatOption is called when exiting the formatOption production.
	ExitFormatOption(c *FormatOptionContext)

	// ExitConvertCommand is called when exiting the convertCommand production.
	ExitConvertCommand(c *ConvertCommandContext)

	// ExitConvertOption is called when exiting the convertOption production.
	ExitConvertOption(c *ConvertOptionContext)

	// ExitConvertFunction is called when exiting the convertFunction production.
	ExitConvertFunction(c *ConvertFunctionContext)

	// ExitBucketCommand is called when exiting the bucketCommand production.
	ExitBucketCommand(c *BucketCommandContext)

	// ExitBucketOption is called when exiting the bucketOption production.
	ExitBucketOption(c *BucketOptionContext)

	// ExitBucketLogSpan is called when exiting the bucketLogSpan production.
	ExitBucketLogSpan(c *BucketLogSpanContext)

	// ExitBucketAlignment is called when exiting the bucketAlignment production.
	ExitBucketAlignment(c *BucketAlignmentContext)

	// ExitRestCommand is called when exiting the restCommand production.
	ExitRestCommand(c *RestCommandContext)

	// ExitRestArg is called when exiting the restArg production.
	ExitRestArg(c *RestArgContext)

	// ExitTstatsCommand is called when exiting the tstatsCommand production.
	ExitTstatsCommand(c *TstatsCommandContext)

	// ExitTstatsPreOption is called when exiting the tstatsPreOption production.
	ExitTstatsPreOption(c *TstatsPreOptionContext)

	// ExitTstatsDatamodel is called when exiting the tstatsDatamodel production.
	ExitTstatsDatamodel(c *TstatsDatamodelContext)

	// ExitTstatsPostOption is called when exiting the tstatsPostOption production.
	ExitTstatsPostOption(c *TstatsPostOptionContext)

	// ExitMstatsCommand is called when exiting the mstatsCommand production.
	ExitMstatsCommand(c *MstatsCommandContext)

	// ExitMstatsTimeOptions is called when exiting the mstatsTimeOptions production.
	ExitMstatsTimeOptions(c *MstatsTimeOptionsContext)

	// ExitMstatsSpanOption is called when exiting the mstatsSpanOption production.
	ExitMstatsSpanOption(c *MstatsSpanOptionContext)

	// ExitMstatsEveryOption is called when exiting the mstatsEveryOption production.
	ExitMstatsEveryOption(c *MstatsEveryOptionContext)

	// ExitInputlookupCommand is called when exiting the inputlookupCommand production.
	ExitInputlookupCommand(c *InputlookupCommandContext)

	// ExitInputlookupOption is called when exiting the inputlookupOption production.
	ExitInputlookupOption(c *InputlookupOptionContext)

	// ExitFromCommand is called when exiting the fromCommand production.
	ExitFromCommand(c *FromCommandContext)

	// ExitFromDatasetType is called when exiting the fromDatasetType production.
	ExitFromDatasetType(c *FromDatasetTypeContext)

	// ExitFromDatasetName is called when exiting the fromDatasetName production.
	ExitFromDatasetName(c *FromDatasetNameContext)

	// ExitFromDatasetNamePart is called when exiting the fromDatasetNamePart production.
	ExitFromDatasetNamePart(c *FromDatasetNamePartContext)

	// ExitGenericCommand is called when exiting the genericCommand production.
	ExitGenericCommand(c *GenericCommandContext)

	// ExitGenericArg is called when exiting the genericArg production.
	ExitGenericArg(c *GenericArgContext)

	// ExitGenericOptionName is called when exiting the genericOptionName production.
	ExitGenericOptionName(c *GenericOptionNameContext)

	// ExitSubsearch is called when exiting the subsearch production.
	ExitSubsearch(c *SubsearchContext)

	// ExitSearchExpression is called when exiting the searchExpression production.
	ExitSearchExpression(c *SearchExpressionContext)

	// ExitSearchTerm is called when exiting the searchTerm production.
	ExitSearchTerm(c *SearchTermContext)

	// ExitCondition is called when exiting the condition production.
	ExitCondition(c *ConditionContext)

	// ExitComparisonOp is called when exiting the comparisonOp production.
	ExitComparisonOp(c *ComparisonOpContext)

	// ExitLogicalOp is called when exiting the logicalOp production.
	ExitLogicalOp(c *LogicalOpContext)

	// ExitExpression is called when exiting the expression production.
	ExitExpression(c *ExpressionContext)

	// ExitOrExpression is called when exiting the orExpression production.
	ExitOrExpression(c *OrExpressionContext)

	// ExitAndExpression is called when exiting the andExpression production.
	ExitAndExpression(c *AndExpressionContext)

	// ExitNotExpression is called when exiting the notExpression production.
	ExitNotExpression(c *NotExpressionContext)

	// ExitComparisonExpression is called when exiting the comparisonExpression production.
	ExitComparisonExpression(c *ComparisonExpressionContext)

	// ExitArithmeticRhs is called when exiting the arithmeticRhs production.
	ExitArithmeticRhs(c *ArithmeticRhsContext)

	// ExitEvalAdditiveExpression is called when exiting the evalAdditiveExpression production.
	ExitEvalAdditiveExpression(c *EvalAdditiveExpressionContext)

	// ExitEvalMultiplicativeExpression is called when exiting the evalMultiplicativeExpression production.
	ExitEvalMultiplicativeExpression(c *EvalMultiplicativeExpressionContext)

	// ExitEvalUnaryExpression is called when exiting the evalUnaryExpression production.
	ExitEvalUnaryExpression(c *EvalUnaryExpressionContext)

	// ExitEvalArithmeticPrimary is called when exiting the evalArithmeticPrimary production.
	ExitEvalArithmeticPrimary(c *EvalArithmeticPrimaryContext)

	// ExitAdditiveExpression is called when exiting the additiveExpression production.
	ExitAdditiveExpression(c *AdditiveExpressionContext)

	// ExitMultiplicativeExpression is called when exiting the multiplicativeExpression production.
	ExitMultiplicativeExpression(c *MultiplicativeExpressionContext)

	// ExitUnaryExpression is called when exiting the unaryExpression production.
	ExitUnaryExpression(c *UnaryExpressionContext)

	// ExitPrimaryExpression is called when exiting the primaryExpression production.
	ExitPrimaryExpression(c *PrimaryExpressionContext)

	// ExitFunctionCall is called when exiting the functionCall production.
	ExitFunctionCall(c *FunctionCallContext)

	// ExitArgumentList is called when exiting the argumentList production.
	ExitArgumentList(c *ArgumentListContext)

	// ExitValue is called when exiting the value production.
	ExitValue(c *ValueContext)

	// ExitSearchListPattern is called when exiting the searchListPattern production.
	ExitSearchListPattern(c *SearchListPatternContext)

	// ExitSearchListPatternPart is called when exiting the searchListPatternPart production.
	ExitSearchListPatternPart(c *SearchListPatternPartContext)

	// ExitBareValue is called when exiting the bareValue production.
	ExitBareValue(c *BareValueContext)

	// ExitBareValuePart is called when exiting the bareValuePart production.
	ExitBareValuePart(c *BareValuePartContext)

	// ExitKeywordName is called when exiting the keywordName production.
	ExitKeywordName(c *KeywordNameContext)

	// ExitColonValue is called when exiting the colonValue production.
	ExitColonValue(c *ColonValueContext)

	// ExitExtendedIdentifier is called when exiting the extendedIdentifier production.
	ExitExtendedIdentifier(c *ExtendedIdentifierContext)

	// ExitWildcardValue is called when exiting the wildcardValue production.
	ExitWildcardValue(c *WildcardValueContext)

	// ExitBareWord is called when exiting the bareWord production.
	ExitBareWord(c *BareWordContext)

	// ExitFieldName is called when exiting the fieldName production.
	ExitFieldName(c *FieldNameContext)

	// ExitFieldNameSuffix is called when exiting the fieldNameSuffix production.
	ExitFieldNameSuffix(c *FieldNameSuffixContext)

	// ExitFieldNameBase is called when exiting the fieldNameBase production.
	ExitFieldNameBase(c *FieldNameBaseContext)

	// ExitFieldList is called when exiting the fieldList production.
	ExitFieldList(c *FieldListContext)

	// ExitFieldOrQuoted is called when exiting the fieldOrQuoted production.
	ExitFieldOrQuoted(c *FieldOrQuotedContext)

	// ExitValueList is called when exiting the valueList production.
	ExitValueList(c *ValueListContext)

	// ExitArithmeticPathSuffix is called when exiting the arithmeticPathSuffix production.
	ExitArithmeticPathSuffix(c *ArithmeticPathSuffixContext)

	// ExitSignedSearchValue is called when exiting the signedSearchValue production.
	ExitSignedSearchValue(c *SignedSearchValueContext)
}
