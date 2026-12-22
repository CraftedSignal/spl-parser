lexer grammar SPLLexer;

// Keywords (case-insensitive)
AND         : [Aa][Nn][Dd] ;
OR          : [Oo][Rr] ;
NOT         : [Nn][Oo][Tt] ;
XOR         : [Xx][Oo][Rr] ;
BY          : [Bb][Yy] ;
AS          : [Aa][Ss] ;
IN          : [Ii][Nn] ;
WHERE       : [Ww][Hh][Ee][Rr][Ee] ;
SEARCH      : [Ss][Ee][Aa][Rr][Cc][Hh] ;
EVAL        : [Ee][Vv][Aa][Ll] ;
STATS       : [Ss][Tt][Aa][Tt][Ss] ;
TABLE       : [Tt][Aa][Bb][Ll][Ee] ;
FIELDS      : [Ff][Ii][Ee][Ll][Dd][Ss] ;
RENAME      : [Rr][Ee][Nn][Aa][Mm][Ee] ;
REX         : [Rr][Ee][Xx] ;
DEDUP       : [Dd][Ee][Dd][Uu][Pp] ;
SORT        : [Ss][Oo][Rr][Tt] ;
HEAD        : [Hh][Ee][Aa][Dd] ;
TAIL        : [Tt][Aa][Ii][Ll] ;
TOP         : [Tt][Oo][Pp] ;
RARE        : [Rr][Aa][Rr][Ee] ;
LOOKUP      : [Ll][Oo][Oo][Kk][Uu][Pp] ;
JOIN        : [Jj][Oo][Ii][Nn] ;
APPEND      : [Aa][Pp][Pp][Ee][Nn][Dd] ;
TRANSACTION : [Tt][Rr][Aa][Nn][Ss][Aa][Cc][Tt][Ii][Oo][Nn] ;
SPATH       : [Ss][Pp][Aa][Tt][Hh] ;
EVENTSTATS  : [Ee][Vv][Ee][Nn][Tt][Ss][Tt][Aa][Tt][Ss] ;
STREAMSTATS : [Ss][Tt][Rr][Ee][Aa][Mm][Ss][Tt][Aa][Tt][Ss] ;
TIMECHART   : [Tt][Ii][Mm][Ee][Cc][Hh][Aa][Rr][Tt] ;
CHART       : [Cc][Hh][Aa][Rr][Tt] ;
FILLNULL    : [Ff][Ii][Ll][Ll][Nn][Uu][Ll][Ll] ;
MAKEMV      : [Mm][Aa][Kk][Ee][Mm][Vv] ;
MVEXPAND    : [Mm][Vv][Ee][Xx][Pp][Aa][Nn][Dd] ;
FORMAT      : [Ff][Oo][Rr][Mm][Aa][Tt] ;
CONVERT     : [Cc][Oo][Nn][Vv][Ee][Rr][Tt] ;
BUCKET      : [Bb][Uu][Cc][Kk][Ee][Tt] ;
BIN         : [Bb][Ii][Nn] ;
OVER        : [Oo][Vv][Ee][Rr] ;
REST        : [Rr][Ee][Ss][Tt] ;
TSTATS      : [Tt][Ss][Tt][Aa][Tt][Ss] ;
FROM        : [Ff][Rr][Oo][Mm] ;
GROUPBY     : [Gg][Rr][Oo][Uu][Pp][Bb][Yy] ;
MSTATS      : [Mm][Ss][Tt][Aa][Tt][Ss] ;
INPUTLOOKUP : [Ii][Nn][Pp][Uu][Tt][Ll][Oo][Oo][Kk][Uu][Pp] ;
FIELDFORMAT : [Ff][Ii][Ee][Ll][Dd][Ff][Oo][Rr][Mm][Aa][Tt] ;
ACCUM       : [Aa][Cc][Cc][Uu][Mm] ;
AUTOREGRESS : [Aa][Uu][Tt][Oo][Rr][Ee][Gg][Rr][Ee][Ss][Ss] ;

// Comparison operators
EQ          : '=' ;
NEQ         : '!=' ;
LT          : '<' ;
GT          : '>' ;
LTE         : '<=' ;
GTE         : '>=' ;
LIKE        : [Ll][Ii][Kk][Ee] ;
MATCH       : [Mm][Aa][Tt][Cc][Hh] ;
CIDRMATCH   : [Cc][Ii][Dd][Rr][Mm][Aa][Tt][Cc][Hh] ;
ISNOTNULL   : [Ii][Ss][Nn][Oo][Tt][Nn][Uu][Ll][Ll] ;
ISNULL      : [Ii][Ss][Nn][Uu][Ll][Ll] ;

// Delimiters
PIPE        : '|' ;
LPAREN      : '(' ;
RPAREN      : ')' ;
LBRACKET    : '[' ;
RBRACKET    : ']' ;
LBRACE      : '{' ;
RBRACE      : '}' ;
COMMA       : ',' ;
COLON       : ':' ;
BACKSLASH   : '\\' ;
DQUOTE      : '"' ;
PLUS        : '+' ;
MINUS       : '-' ;
SLASH       : '/' ;
PERCENT     : '%' ;

// String literals (allow embedded newlines for multiline regex in match() etc.)
QUOTED_STRING
    : '"' (~["\\] | '\\' .)* '"'
    | '\'' (~['\\] | '\\' .)* '\''
    ;

// Time span values (must be before NUMBER to match span=1h, -24h, etc.)
// Optional snap to a unit or a weekday: 1d@d, -7d@w1
TIME_SPAN
    : '-'? [0-9]+ TIME_UNIT ('@' [a-zA-Z]+ [0-7]?)?
    ;

// Time units as the Splunk time modifier reference lists them, plus M
fragment TIME_UNIT
    : 's' | 'sec' | 'secs' | 'second' | 'seconds'
    | 'm' | 'min' | 'mins' | 'minute' | 'minutes'
    | 'h' | 'hr' | 'hrs' | 'hour' | 'hours'
    | 'd' | 'day' | 'days'
    | 'w' | 'week' | 'weeks'
    | 'mon' | 'month' | 'months'
    | 'q' | 'qtr' | 'qtrs' | 'quarter' | 'quarters'
    | 'y' | 'yr' | 'yrs' | 'year' | 'years'
    | 'us' | 'ms' | 'cs' | 'ds'
    | 'M'
    ;

// Three or more dot-separated numbers: an IPv4 address with an optional CIDR
// suffix (10.0.0.1, 10.0.0.0/8) or a version (1.2.3). NUMBER would split them.
DOTTED_NUMBER
    : DIGIT+ ('.' DIGIT+) ('.' DIGIT+)+ ('/' DIGIT+)?
    ;

// Numbers (negative numbers handled in parser with MINUS token)
NUMBER
    : DIGIT+ ('.' DIGIT+)?
    | '.' DIGIT+
    ;

// Unquoted words that start with a digit: 7z.exe, 0x1F, an MD5 hash. A tie
// with TIME_SPAN, listed earlier, keeps 5m and 1d as time spans.
DIGIT_WORD
    : DIGIT+ [a-zA-Z_] [a-zA-Z0-9_]* ('.' [a-zA-Z0-9_]+)*
    ;

fragment DIGIT : [0-9] ;

// Wildcards and patterns
WILDCARD    : '*' ;

// Special pattern suffix (for Windows account patterns like *$)
DOLLAR      : '$' ;

// Template variables for foreach (e.g., <<FIELD>>, <<field>>)
TEMPLATE_VAR
    : '<<' [a-zA-Z_] [a-zA-Z0-9_]* '>>'
    ;

// Field names and identifiers (allowing dots for nested fields)
IDENTIFIER
    : [a-zA-Z_] [a-zA-Z0-9_]*
    | [a-zA-Z_] [a-zA-Z0-9_]* ('.' [a-zA-Z_] [a-zA-Z0-9_]*)+
    ;

// Dot operator (must be after NUMBER and IDENTIFIER to not interfere with decimals and nested fields)
DOT         : '.' ;

// REST API path (for rest command endpoints like /servicesNS/-/-/saved/searches)
// Must have at least two segments to avoid consuming /Operational in sourcetype values
// First segment must start with a letter to avoid consuming arithmetic like /60/60
// e.g., /services/endpoint NOT /60/60
// Later segments may hold : and URL escapes (ModularInputs:modular%20input%20commands)
REST_PATH
    : '/' [a-zA-Z] [a-zA-Z0-9_\-]* '/' [a-zA-Z0-9_\-*:%]+ ('/' [a-zA-Z0-9_\-*:%]+)*
    ;

// Backtick macros
MACRO
    : '`' (~[`])+ '`'
    ;

// Time alignment modifier (e.g., @d, @h)
TIME_MODIFIER
    : '@' [a-zA-Z]+
    ;

// Whitespace
WS          : [ \t\r\n]+ -> skip ;

// Line comments (useful for formatted queries)
LINE_COMMENT
    : '```' ~[\r\n]* -> skip
    ;
