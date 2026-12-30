package cmd

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/casbin/govaluate"
)

// normalizeExpressionReferences gives both spellings of a column the same key.
// Normalizing once also keeps numeric references distinct from language identifiers.
func normalizeExpressionReferences(source string) (string, []string) {
	fields := make([]string, 0)
	source = reFilter2.ReplaceAllStringFunc(source, func(reference string) string {
		field := reference[1:]
		if strings.HasPrefix(reference, "${") {
			field = reference[2 : len(reference)-1]
		}
		fields = append(fields, field)
		return "${" + field + "}"
	})
	return source, fields
}

// textReferencePrefix marks references to the original text of a column.
// Normalized references never start with "$$", so the keys cannot collide.
const textReferencePrefix = "$"

// Match the whitespace govaluate permits between a function and its arguments.
var reTextFunction = regexp.MustCompile(`^u?len[[:space:]\p{Z}\x{0085}]*\(`)

// expressionField holds the bindings needed for one input column.
type expressionField struct {
	index     int    // Zero-based position in the current input file.
	reference string // Reference using the usual numeric conversion, if needed.
	text      string // Reference using the original cell text, if needed.
}

// markTextReferences marks the column references in the arguments of len() and
// ulen(), which measure the original text of a field. References elsewhere in
// the expression keep their numeric values.
func markTextReferences(source string) (string, map[string]expressionField, bool) {
	var out strings.Builder
	out.Grow(len(source))
	fields := make(map[string]expressionField)
	var quote byte
	hasLengthCall := false
	depth := 0 // Parentheses opened since the start of a len() or ulen() call.
	for i := 0; i < len(source); {
		if strings.HasPrefix(source[i:], "${") {
			if end := strings.IndexByte(source[i:], '}'); end >= 0 {
				reference := source[i : i+end+1]
				field := fields[reference]
				if depth > 0 {
					field.text = textReferencePrefix + reference
					out.WriteString(field.text)
				} else {
					field.reference = reference
					out.WriteString(reference)
				}
				fields[reference] = field
				i += end + 1
				continue
			}
		}
		n := 1
		switch c := source[i]; {
		case quote != 0:
			if c == '\\' && i+1 < len(source) && !strings.HasPrefix(source[i+1:], "${") {
				n = 2
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '[': // Brackets quote variable names in govaluate.
			quote = ']'
		case depth > 0 && c == '(':
			depth++
		case depth > 0 && c == ')':
			depth--
		case depth == 0 && (c == 'l' || c == 'u'):
			previous, _ := utf8.DecodeLastRuneInString(source[:i])
			if !unicode.IsLetter(previous) && !unicode.IsDigit(previous) && previous != '_' && previous != '.' {
				if call := reTextFunction.FindString(source[i:]); call != "" {
					depth, n = 1, len(call)
					hasLengthCall = true
				}
			}
		}
		out.WriteString(source[i : i+n])
		i += n
	}
	return out.String(), fields, hasLengthCall
}

// resolveExpressionFields resolves column positions once per input file.
func resolveExpressionFields(record Record, references map[string]expressionField, showRowNumber bool) []expressionField {
	selected := record.Selected
	if showRowNumber {
		selected = selected[1:]
	}
	fields := make([]expressionField, 0, len(references))
	seen := make(map[string]bool, len(references))
	for i, index := range record.Fields {
		name := ""
		if record.SelectWithColnames {
			name = selected[i]
		} else {
			name = strconv.Itoa(index)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		reference := "${" + name + "}"
		field, ok := references[reference]
		if !ok {
			field.reference = reference
		}
		field.index = index - 1
		fields = append(fields, field)
	}
	return fields
}

// bind sets the original text and, where requested, the converted number.
func (field expressionField) bind(parameters map[string]interface{}, value string, numericAsString, emptyAsNil bool) error {
	if field.text != "" {
		parameters[field.text] = expressionText(value, emptyAsNil)
	}
	if field.reference == "" {
		return nil
	}
	v, err := expressionValue(value, numericAsString, emptyAsNil)
	if err == nil {
		parameters[field.reference] = v
	}
	return err
}

// expressionValue applies the same conversion to both expression engines.
func expressionValue(value string, numericAsString, emptyAsNil bool) (interface{}, error) {
	if !numericAsString {
		number, err := parseNumber(value)
		if err != strconv.ErrSyntax {
			return number, err
		}
	}
	return expressionText(value, emptyAsNil), nil
}

// expressionText preserves empty cells as nil when the expression uses ??.
func expressionText(value string, emptyAsNil bool) interface{} {
	if value == "" && emptyAsNil {
		return nil
	}
	return value
}

// expressionBindings gives column references stable identifiers, allowing a
// compiled expression to receive differently typed values on successive rows.
type expressionBindings struct {
	source        string                 // Expression with column references replaced by identifiers.
	aliases       map[string]string      // Original column reference to generated identifier.
	values        map[string]interface{} // Reused evaluation environment for the current row.
	template      expressionTemplate     // Original locations for the literal-substitution fallback.
	exprEngine    bool                   // Expr and govaluate use different string literal syntax.
	hasLengthCall bool                   // Keep signed operands bound in govaluate length expressions.
	fallback      bool                   // Preserve literal-dependent expressions by rendering each row.
	literalRow    bool                   // Whether the previous/current row uses literal substitution.
	recompile     bool                   // Source or input types changed since the preceding row.
	kinds         map[string]byte        // Last value type for Expr's static type checking.
	negative      map[string]bool        // References whose negative literals affect syntax or precedence.
}

// newExpressionBindings avoids identifier collisions with user expression text.
func newExpressionBindings(source string, parameters map[string]interface{}, exprEngine, hasLengthCall bool) *expressionBindings {
	prefix := "csvtkField"
	for strings.Contains(source, prefix) {
		prefix += "_"
	}
	aliases := make(map[string]string, len(parameters))
	for key := range parameters {
		aliases[key] = prefix + strconv.Itoa(len(aliases))
	}
	template := newExpressionTemplate(source, aliases)
	bindings := &expressionBindings{
		source: template.render(aliases), aliases: aliases, template: template, hasLengthCall: hasLengthCall,
		values: make(map[string]interface{}, len(parameters)+1), exprEngine: exprEngine,
		kinds:    make(map[string]byte, len(parameters)),
		negative: make(map[string]bool),
	}
	if reNullCoalescence.MatchString(source) {
		bindings.values["shenweiNULL"] = nil
	}
	// References inside quoted literals require the historical substitution
	// semantics. Dynamic govaluate regexes also retain compile-time validation.
	bindings.fallback = markQuotedExpressionReferences(template, exprEngine) ||
		(!exprEngine && (strings.Contains(source, "=~") || strings.Contains(source, "!~")))
	for i, part := range template {
		if !part.variable {
			continue
		}
		if exprEngine {
			bindings.negative[part.text] = strings.Contains(source, "^") || strings.Contains(source, "**")
		} else if !hasLengthCall && i > 0 {
			previous := template[i-1].text
			if (len(previous) > 0 && strings.ContainsRune("+-*/%><=&|^!~?:", rune(previous[len(previous)-1]))) ||
				strings.HasSuffix(strings.TrimSpace(previous), "-") {
				bindings.negative[part.text] = true
			}
		}
	}
	return bindings
}

// prepare updates values without changing the compiled source in the common path.
func (b *expressionBindings) prepare(parameters map[string]interface{}) (string, map[string]interface{}, error) {
	b.recompile = b.literalRow
	b.literalRow = b.fallback
	for key, value := range parameters {
		if b.literalRow {
			break
		}
		// A minus sign inserted next to an operator can change parsing;
		// in Expr it can also change exponentiation precedence.
		if number, ok := value.(float64); ok && math.Signbit(number) && b.negative[key] {
			b.literalRow = true
			break
		}
		if !b.exprEngine {
			// TIME tokens have special syntax restrictions in govaluate. Keep
			// its original parsing and validation for rows containing dates.
			if text, ok := value.(string); ok && !strings.HasPrefix(key, textReferencePrefix+"${") {
				isDate, err := isGovaluateDate(text)
				if err != nil {
					return "", nil, err
				}
				if isDate {
					b.literalRow = true
					break
				}
			}
		} else {
			// Expr checks each concrete type combination, as literal parsing
			// did. Recompile only when a field changes between number, text, or nil.
			kind := byte(1)
			switch value.(type) {
			case float64:
				kind = 2
			case string:
				kind = 3
			}
			if b.kinds[key] != kind {
				b.recompile = true
				b.kinds[key] = kind
			}
		}
		b.values[b.aliases[key]] = value
	}
	if b.literalRow {
		b.recompile = true
		literals := make(map[string]string, len(parameters))
		for key, value := range parameters {
			literals[key] = expressionLiteral(value, b.exprEngine)
		}
		if b.hasLengthCall {
			source, err := b.renderLengthExpression(parameters, literals)
			return source, b.values, err
		}
		return b.template.render(literals), b.values, nil
	}
	return b.source, b.values, nil
}

// renderLengthExpression keeps signed operands and date-shaped text bound
// even when another part of the expression requires literals.
func (b *expressionBindings) renderLengthExpression(parameters map[string]interface{}, literals map[string]string) (string, error) {
	var source strings.Builder
	source.Grow(len(b.source))
	for _, part := range b.template {
		if !part.variable {
			source.WriteString(part.text)
			continue
		}
		if !part.quoted {
			value := parameters[part.text]
			number, numeric := value.(float64)
			// A literal minus sign can merge with the preceding operator.
			keepBound := numeric && math.Signbit(number)
			if text, ok := value.(string); ok && strings.HasPrefix(part.text, textReferencePrefix+"${") {
				var err error
				keepBound, err = isGovaluateDate(text)
				if err != nil {
					return "", err
				}
			}
			if keepBound {
				alias := b.aliases[part.text]
				b.values[alias] = value
				source.WriteString(alias)
				continue
			}
		}
		source.WriteString(literals[part.text])
	}
	return source.String(), nil
}

// isGovaluateDate reports whether the parser treats a quoted cell as a time.
func isGovaluateDate(text string) (bool, error) {
	if !strings.ContainsAny(text, ":-") {
		return false, nil
	}
	literal, err := govaluate.NewEvaluableExpression(quoteGovaluateString(text))
	if err != nil {
		return false, err
	}
	return literal.Tokens()[0].Kind == govaluate.TIME, nil
}

// expressionLiteral preserves the old parser behavior for uncommon fallback expressions.
func expressionLiteral(value interface{}, exprEngine bool) string {
	switch value := value.(type) {
	case float64:
		return formatExpressionFloat(value)
	case string:
		if exprEngine {
			return strconv.Quote(value)
		}
		return quoteGovaluateString(value)
	default:
		return "shenweiNULL"
	}
}

// markQuotedExpressionReferences identifies substitutions whose meaning depends on quotes.
func markQuotedExpressionReferences(template expressionTemplate, exprEngine bool) bool {
	var quote byte
	var escaped bool
	hasQuotedReference := false
	for i, part := range template {
		if part.variable {
			if quote != 0 {
				template[i].quoted = true
				hasQuotedReference = true
			}
			continue
		}
		for i := 0; i < len(part.text); i++ {
			c := part.text[i]
			if escaped {
				escaped = false
			} else if quote != 0 && c == '\\' {
				escaped = true
			} else if c == quote {
				quote = 0
			} else if quote == 0 && (c == '\'' || c == '"' || c == '`') {
				quote = c
			} else if quote == 0 && c == '[' && !exprEngine {
				// Brackets quote variable names in govaluate, rather than arrays.
				quote = ']'
			}
		}
	}
	return hasQuotedReference
}
