package dbimp

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cockroachdb/apd/v3"
)

// WriteKind is the kind of a statement that ParseWrite reads.
type WriteKind int

// The kinds of a write statement.
const (
	// WriteInsert is INSERT INTO.
	WriteInsert WriteKind = iota + 1
	// WriteUpdate is UPDATE.
	WriteUpdate
	// WriteDelete is DELETE FROM.
	WriteDelete
)

// String returns the keyword that starts a statement of the kind.
func (k WriteKind) String() string {
	switch k {
	case WriteInsert:
		return "INSERT"
	case WriteUpdate:
		return "UPDATE"
	case WriteDelete:
		return "DELETE"
	}
	return "WriteKind(" + strconv.Itoa(int(k)) + ")"
}

// Condition is one test of the WHERE of a write statement: the column equals
// the value.
type Condition struct {
	// Column is the name of the column, as the statement writes it, without
	// quotes.
	Column string
	// Value is the value that the column must have. It is a value that Write
	// describes.
	Value any
}

// Write is a statement of INSERT, UPDATE or DELETE that ParseWrite read. A
// driver for a database that takes a request on one document in place of a
// statement turns it into that request (D242).
type Write struct {
	// Kind is the kind of the statement.
	Kind WriteKind
	// Schema is the name before the dot of a qualified table, such as db in
	// db.items, and it is empty when the statement has no such name.
	Schema string
	// Table is the name of the table, which a driver reads as its container
	// or collection.
	Table string
	// Columns are the columns of an INSERT, and the columns that an UPDATE
	// sets, in the order of the statement. A DELETE has none.
	Columns []string
	// Values are the values of Columns. An INSERT has one row for each row
	// of its VALUES, and an UPDATE has exactly one row. A DELETE has none.
	Values [][]any
	// Where are the conditions of an UPDATE and of a DELETE, joined by AND,
	// in the order of the statement. An INSERT has none.
	Where []Condition
}

// A value of a Write is one of these Go types, so that a driver can write it
// as a document without a guess:
//
//   - nil for NULL.
//   - bool for TRUE and FALSE.
//   - string for a string literal.
//   - int64 for an integer literal that fits, and *apd.Decimal for one that is
//     too large.
//   - float64 for a number with a fraction or an exponent.
//   - jsontext.Value for a JSON literal, an object or an array, which keeps its
//     numbers as they are written.
//   - the value of an argument for a placeholder, as database/sql gave it to
//     the driver.

// IsWrite reports whether the first word of statement is INSERT, UPDATE or
// DELETE, after the white space and the comments. It reads no more of the
// statement, so a driver uses it to choose between ParseWrite and another
// path, and ParseWrite then reports each fault of the statement.
func IsWrite(statement string) bool {
	p := &writeParser{s: statement}
	if p.skip() != nil {
		return false
	}
	switch strings.ToUpper(p.peekWord()) {
	case "INSERT", "UPDATE", "DELETE":
		return true
	}
	return false
}

// ParseWrite reads one statement of INSERT, UPDATE or DELETE, in this
// grammar, which is all that it reads (D242):
//
//	statement = ( insert | update | delete ) [ ";" ]
//	insert    = "INSERT" "INTO" table "(" name { "," name } ")"
//	            "VALUES" row { "," row }
//	row       = "(" value { "," value } ")"
//	update    = "UPDATE" table "SET" name "=" value { "," name "=" value }
//	            "WHERE" test { "AND" test }
//	delete    = "DELETE" "FROM" table "WHERE" test { "AND" test }
//	test      = name "=" value
//	table     = name [ "." name ]
//	name      = bare | '"' text '"' | "`" text "`"
//	value     = number | string | "TRUE" | "FALSE" | "NULL" | json
//	          | "?" | "@" bare
//
// A keyword has any case. A bare name starts with a letter or an underscore
// and goes on with letters, digits and underscores. A quoted name writes its
// quote twice for one quote. A string is in single quotes, and it writes a
// quote twice for one quote. A number has an optional sign, digits, an
// optional fraction and an optional exponent. A JSON literal is an object or
// an array, and it ends where its closing bracket is. White space, a comment
// that starts with two hyphens and runs to the end of the line, and a comment
// between /* and */ can stand between two tokens.
//
// A placeholder is a value that the arguments bind, and it never becomes text
// of the statement. A ? takes the next argument that has no name, in order,
// and an @name takes the argument with that name, with or without an @ in
// its own name. Each argument must have a placeholder, and each placeholder
// an argument, or ParseWrite returns an error that wraps ErrArguments. The
// caller removes the arguments that are options first, as Resolve does.
//
// ParseWrite returns an error that wraps ErrNotSupported for a statement that
// is valid SQL and is outside the grammar, such as an OR, an operator other
// than =, RETURNING, ON CONFLICT, INSERT with no column list or an expression
// in place of a value. It returns an error that wraps ErrInvalidValue for
// text that is no such statement, and ErrUnterminated for a string, a quoted
// name, a JSON literal or a comment with no end. Each error names the offset
// of the fault. It never panics.
func ParseWrite(statement string, args []driver.NamedValue) (*Write, error) {
	if !utf8.ValidString(statement) {
		return nil, fmt.Errorf("parsing the statement: it is not valid UTF-8: %w", ErrInvalidValue)
	}
	p := &writeParser{s: statement}
	for _, a := range args {
		if a.Name == "" {
			p.positional = append(p.positional, a)
			continue
		}
		if p.named == nil {
			p.named = make(map[string]driver.NamedValue)
		}
		p.named[strings.TrimPrefix(a.Name, "@")] = a
	}
	w, err := p.statement()
	if err != nil {
		return nil, err
	}
	if p.next < len(p.positional) {
		return nil, fmt.Errorf("binding: %d arguments for %d ? placeholders: %w", len(p.positional), p.next, ErrArguments)
	}
	for _, name := range slices.Sorted(mapKeys(p.named)) {
		if !p.used[name] {
			return nil, fmt.Errorf("binding: argument %q has no placeholder: %w", name, ErrArguments)
		}
	}
	return w, nil
}

// mapKeys returns the keys of m as a sequence for slices.Sorted.
func mapKeys(m map[string]driver.NamedValue) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// unsupportedWords are the words that valid SQL puts where the grammar of
// ParseWrite expects the end of a statement, an AND or a comma.
var unsupportedWords = map[string]bool{
	"OR": true, "NOT": true, "IN": true, "LIKE": true, "IS": true, "BETWEEN": true,
	"RETURNING": true, "ON": true, "SELECT": true, "FROM": true, "WHERE": true,
	"USING": true, "LIMIT": true, "ORDER": true, "JOIN": true, "SET": true,
	"VALUES": true, "DEFAULT": true, "WITH": true, "OUTPUT": true, "OFFSET": true,
	"GROUP": true, "HAVING": true, "UNION": true, "OVERRIDING": true, "IGNORE": true,
}

// writeParser reads one statement. s is the statement, and pos is the offset
// of the next byte to read.
type writeParser struct {
	s   string
	pos int

	// err is the first error of skip, which char and keyword cannot return.
	err error

	positional []driver.NamedValue
	named      map[string]driver.NamedValue
	used       map[string]bool
	next       int
}

// statement reads the statement.
func (p *writeParser) statement() (*Write, error) {
	if err := p.skip(); err != nil {
		return nil, err
	}
	var w *Write
	var err error
	switch word := strings.ToUpper(p.peekWord()); word {
	case "INSERT":
		w, err = p.insert()
	case "UPDATE":
		w, err = p.update()
	case "DELETE":
		w, err = p.delete()
	default:
		return nil, p.fault(ErrNotSupported, "reading the statement: it starts with %s, and only INSERT, UPDATE and DELETE are read", p.found())
	}
	if err != nil {
		return nil, err
	}
	if p.char(';') {
		if err := p.skip(); err != nil {
			return nil, err
		}
	}
	if p.err != nil {
		return nil, p.err
	}
	if p.pos < len(p.s) {
		return nil, p.unexpected("the end of the statement")
	}
	return w, nil
}

// insert reads an INSERT.
func (p *writeParser) insert() (*Write, error) {
	p.skipWord()
	w := &Write{Kind: WriteInsert}
	if err := p.expectKeyword("INTO"); err != nil {
		return nil, err
	}
	if err := p.table(w); err != nil {
		return nil, err
	}
	if !p.char('(') {
		switch strings.ToUpper(p.peekWord()) {
		case "VALUES", "SELECT", "DEFAULT":
			return nil, p.fault(ErrNotSupported, "reading INSERT INTO %s: it needs a list of columns in parentheses, because a document has no fixed columns", w.Table)
		}
		return nil, p.unexpected("a ( that opens the list of columns")
	}
	for {
		name, err := p.name("a column")
		if err != nil {
			return nil, err
		}
		w.Columns = append(w.Columns, name)
		if p.char(',') {
			continue
		}
		if !p.char(')') {
			return nil, p.unexpected("a , or a )")
		}
		break
	}
	if err := checkDuplicates(w.Columns); err != nil {
		return nil, err
	}
	if err := p.expectKeyword("VALUES"); err != nil {
		return nil, err
	}
	for {
		if !p.char('(') {
			return nil, p.unexpected("a ( that opens a row")
		}
		var row []any
		for {
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			row = append(row, v)
			if p.char(',') {
				continue
			}
			if !p.char(')') {
				return nil, p.unexpected("a , or a )")
			}
			break
		}
		if len(row) != len(w.Columns) {
			return nil, fmt.Errorf("reading row %d of INSERT INTO %s: it has %d values for %d columns: %w", len(w.Values)+1, w.Table, len(row), len(w.Columns), ErrColumnCount)
		}
		w.Values = append(w.Values, row)
		if !p.char(',') {
			return w, nil
		}
	}
}

// update reads an UPDATE.
func (p *writeParser) update() (*Write, error) {
	p.skipWord()
	w := &Write{Kind: WriteUpdate}
	if err := p.table(w); err != nil {
		return nil, err
	}
	if err := p.expectKeyword("SET"); err != nil {
		return nil, err
	}
	var row []any
	for {
		name, err := p.name("a column")
		if err != nil {
			return nil, err
		}
		if !p.char('=') {
			return nil, p.unexpected("an = after the column " + name)
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		w.Columns, row = append(w.Columns, name), append(row, v)
		if !p.char(',') {
			break
		}
	}
	if err := checkDuplicates(w.Columns); err != nil {
		return nil, err
	}
	w.Values = [][]any{row}
	return w, p.where(w)
}

// delete reads a DELETE.
func (p *writeParser) delete() (*Write, error) {
	p.skipWord()
	w := &Write{Kind: WriteDelete}
	if err := p.expectKeyword("FROM"); err != nil {
		return nil, err
	}
	if err := p.table(w); err != nil {
		return nil, err
	}
	return w, p.where(w)
}

// where reads the WHERE of an UPDATE or of a DELETE.
func (p *writeParser) where(w *Write) error {
	if !p.keyword("WHERE") {
		if p.err != nil {
			return p.err
		}
		return p.fault(ErrNotSupported, "reading %s %s: it has no WHERE, and the driver writes one document, so name it", w.Kind, w.Table)
	}
	for {
		name, err := p.name("a column")
		if err != nil {
			return err
		}
		if !p.char('=') {
			return p.unexpected("an = after the column " + name + ", and the driver reads no other operator")
		}
		v, err := p.value()
		if err != nil {
			return err
		}
		w.Where = append(w.Where, Condition{Column: name, Value: v})
		if !p.keyword("AND") {
			break
		}
	}
	cols := make([]string, len(w.Where))
	for i, c := range w.Where {
		cols[i] = c.Column
	}
	return checkDuplicates(cols)
}

// checkDuplicates returns an error for a name that appears twice.
func checkDuplicates(names []string) error {
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		if seen[n] {
			return fmt.Errorf("reading the statement: the column %q appears twice: %w", n, ErrInvalidValue)
		}
		seen[n] = true
	}
	return nil
}

// table reads the name of the table, with an optional name before a dot.
func (p *writeParser) table(w *Write) error {
	name, err := p.name("a table")
	if err != nil {
		return err
	}
	if p.pos < len(p.s) && p.s[p.pos] == '.' {
		p.pos++
		w.Schema = name
		if name, err = p.name("a table"); err != nil {
			return err
		}
		if p.pos < len(p.s) && p.s[p.pos] == '.' {
			return p.fault(ErrNotSupported, "reading the table: a name has at most two parts")
		}
	}
	w.Table = name
	return p.skip()
}

// name reads a bare name or a quoted name. what says what the statement
// needs, for the error.
func (p *writeParser) name(what string) (string, error) {
	if err := p.skip(); err != nil {
		return "", err
	}
	if p.pos >= len(p.s) {
		return "", p.fault(ErrInvalidValue, "reading the statement: it ends where %s must stand", what)
	}
	switch c := p.s[p.pos]; c {
	case '"', '`':
		text, err := p.quoted(c)
		if err != nil {
			return "", err
		}
		if text == "" {
			return "", p.fault(ErrInvalidValue, "reading %s: a quoted name is empty", what)
		}
		return text, p.skip()
	case '[':
		return "", p.fault(ErrNotSupported, "reading %s: the driver reads no name in brackets, so quote it with double quotes", what)
	}
	word := p.bareWord()
	if word == "" {
		return "", p.unexpected(what)
	}
	p.pos += len(word)
	if word[0] >= '0' && word[0] <= '9' {
		return "", p.fault(ErrInvalidValue, "reading %s: the name %q starts with a digit", what, word)
	}
	return word, p.skip()
}

// bareWord returns the bare word at pos, or "" when there is none. A bare
// word is letters, digits and underscores.
func (p *writeParser) bareWord() string {
	end := p.pos
	for end < len(p.s) {
		r, n := utf8.DecodeRuneInString(p.s[end:])
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		end += n
	}
	return p.s[p.pos:end]
}

// peekWord returns the bare word at pos, without a move.
func (p *writeParser) peekWord() string {
	return p.bareWord()
}

// skipWord moves over the bare word at pos.
func (p *writeParser) skipWord() {
	p.pos += len(p.bareWord())
}

// keyword moves over the keyword kw, in any case, and the space after it, if
// it is next. It reports whether it did.
func (p *writeParser) keyword(kw string) bool {
	if !strings.EqualFold(p.bareWord(), kw) {
		return false
	}
	p.pos += len(kw)
	// The error of skip stays in p.err, where the next error of the parser
	// returns it.
	_ = p.skip()
	return true
}

// expectKeyword moves over the keyword kw, or returns an error.
func (p *writeParser) expectKeyword(kw string) error {
	if err := p.skip(); err != nil {
		return err
	}
	if !p.keyword(kw) {
		return p.unexpected("the word " + kw)
	}
	return nil
}

// char moves over the byte c and the space after it, if it is next. It
// reports whether it did.
func (p *writeParser) char(c byte) bool {
	if p.skip() != nil || p.pos >= len(p.s) || p.s[p.pos] != c {
		return false
	}
	p.pos++
	// The error of skip stays in p.err, as it does in keyword.
	_ = p.skip()
	return true
}

// skip moves over white space and comments. It keeps its error in err.
func (p *writeParser) skip() error {
	if err := p.skipSpace(); err != nil {
		p.err = err
		return err
	}
	return nil
}

// skipSpace is skip without the memory of the error.
func (p *writeParser) skipSpace() error {
	for p.pos < len(p.s) {
		switch {
		case strings.IndexByte(" \t\n\r\f\v", p.s[p.pos]) >= 0:
			p.pos++
		case strings.HasPrefix(p.s[p.pos:], "--"):
			end := strings.IndexByte(p.s[p.pos:], '\n')
			if end < 0 {
				p.pos = len(p.s)
				return nil
			}
			p.pos += end + 1
		case strings.HasPrefix(p.s[p.pos:], "/*"):
			end := strings.Index(p.s[p.pos+2:], "*/")
			if end < 0 {
				return p.fault(ErrUnterminated, "reading a comment")
			}
			p.pos += 2 + end + 2
		default:
			return nil
		}
	}
	return nil
}

// quoted reads the text between the quote q at pos and its closing quote,
// where a doubled quote stands for one.
func (p *writeParser) quoted(q byte) (string, error) {
	start := p.pos
	var b strings.Builder
	for i := p.pos + 1; i < len(p.s); i++ {
		c := p.s[i]
		switch {
		case c == q && i+1 < len(p.s) && p.s[i+1] == q:
			b.WriteByte(q)
			i++
		case c == q:
			p.pos = i + 1
			return b.String(), nil
		default:
			b.WriteByte(c)
		}
	}
	p.pos = start
	return "", p.fault(ErrUnterminated, "reading a quote")
}

// value reads a value of a statement.
func (p *writeParser) value() (any, error) {
	if err := p.skip(); err != nil {
		return nil, err
	}
	if p.pos >= len(p.s) {
		return nil, p.fault(ErrInvalidValue, "reading the statement: it ends where a value must stand")
	}
	var v any
	var err error
	switch p.s[p.pos] {
	case '\'':
		v, err = p.quoted('\'')
	case '{', '[':
		v, err = p.json()
	case '?':
		p.pos++
		v, err = p.positionalArg()
	case '@':
		v, err = p.namedArg()
	case '-', '+', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		v, err = p.number()
	case '"':
		return nil, p.fault(ErrNotSupported, "reading a value: a double quote starts a name, so write a string in single quotes")
	default:
		word := p.bareWord()
		switch strings.ToUpper(word) {
		case "NULL":
			p.pos += len(word)
		case "TRUE":
			p.pos += len(word)
			v = true
		case "FALSE":
			p.pos += len(word)
			v = false
		case "":
			return nil, p.unexpected("a value")
		default:
			return nil, p.fault(ErrNotSupported, "reading a value: %s is a name or a function, and the driver reads only a literal and a placeholder", p.found())
		}
	}
	if err != nil {
		return nil, err
	}
	return v, p.skip()
}

// positionalArg returns the value of the next argument that has no name.
func (p *writeParser) positionalArg() (any, error) {
	if p.next >= len(p.positional) {
		return nil, p.fault(ErrArguments, "binding ?: it has no argument")
	}
	a := p.positional[p.next]
	p.next++
	return a.Value, nil
}

// namedArg reads @name and returns the value of the argument of that name.
func (p *writeParser) namedArg() (any, error) {
	p.pos++
	name := p.bareWord()
	if name == "" {
		return nil, p.fault(ErrInvalidValue, "reading @: no name follows it")
	}
	p.pos += len(name)
	a, ok := p.named[name]
	if !ok {
		return nil, p.fault(ErrArguments, "binding @%s: it has no argument", name)
	}
	if p.used == nil {
		p.used = make(map[string]bool)
	}
	p.used[name] = true
	return a.Value, nil
}

// number reads a number.
func (p *writeParser) number() (any, error) {
	start := p.pos
	i := p.pos
	if p.s[i] == '-' || p.s[i] == '+' {
		i++
	}
	digits := func() int {
		n := 0
		for i < len(p.s) && p.s[i] >= '0' && p.s[i] <= '9' {
			i++
			n++
		}
		return n
	}
	if digits() == 0 {
		return nil, p.fault(ErrInvalidValue, "reading a number: it has no digit")
	}
	float := false
	if i < len(p.s) && p.s[i] == '.' {
		i++
		if digits() == 0 {
			return nil, p.fault(ErrInvalidValue, "reading a number: a . needs a digit after it")
		}
		float = true
	}
	if i < len(p.s) && (p.s[i] == 'e' || p.s[i] == 'E') {
		i++
		if i < len(p.s) && (p.s[i] == '-' || p.s[i] == '+') {
			i++
		}
		if digits() == 0 {
			return nil, p.fault(ErrInvalidValue, "reading a number: an exponent needs a digit")
		}
		float = true
	}
	if i < len(p.s) {
		if r, _ := utf8.DecodeRuneInString(p.s[i:]); r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' {
			return nil, p.fault(ErrInvalidValue, "reading a number: %s follows it", p.foundAt(i))
		}
	}
	text := strings.TrimPrefix(p.s[start:i], "+")
	p.pos = i
	if !float {
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n, nil
		}
		d, _, err := apd.NewFromString(text)
		if err != nil {
			return nil, fmt.Errorf("reading the number %s at offset %d: %w", text, start, ErrInvalidValue)
		}
		return d, nil
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, fmt.Errorf("reading the number %s at offset %d: it does not fit a float64: %w", text, start, ErrInvalidValue)
	}
	return f, nil
}

// json reads a JSON object or array, and returns it as it is written, with
// its white space removed.
func (p *writeParser) json() (any, error) {
	dec := jsontext.NewDecoder(strings.NewReader(p.s[p.pos:]))
	v, err := dec.ReadValue()
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, p.fault(ErrUnterminated, "reading a JSON literal")
		}
		return nil, p.fault(ErrInvalidValue, "reading a JSON literal: %v", err)
	}
	v = slices.Clone(v)
	if err := v.Compact(); err != nil {
		return nil, p.fault(ErrInvalidValue, "reading a JSON literal: %v", err)
	}
	p.pos += int(dec.InputOffset())
	return v, nil
}

// fault returns an error that wraps kind, with the offset of the parser. It
// writes the message with format and args, which can name a value of the
// statement but never hold one of its arguments.
func (p *writeParser) fault(kind error, format string, args ...any) error {
	return fmt.Errorf("%s at offset %d: %w", fmt.Sprintf(format, args...), p.pos, kind)
}

// found describes what stands at pos, for an error.
func (p *writeParser) found() string {
	return p.foundAt(p.pos)
}

// foundAt describes what stands at i, for an error.
func (p *writeParser) foundAt(i int) string {
	if i >= len(p.s) {
		return "the end of the statement"
	}
	if w := (&writeParser{s: p.s, pos: i}).bareWord(); w != "" {
		return strconv.Quote(w)
	}
	r, _ := utf8.DecodeRuneInString(p.s[i:])
	return strconv.QuoteRune(r)
}

// unexpected returns the error for text that is not what the grammar needs.
// It is ErrNotSupported when the text is SQL that the grammar leaves out.
func (p *writeParser) unexpected(want string) error {
	if p.err != nil {
		return p.err
	}
	kind := ErrInvalidValue
	if i := p.pos; i < len(p.s) {
		w := strings.ToUpper(p.bareWord())
		if unsupportedWords[w] || w == "" && strings.IndexByte("<>!+*/%|&(", p.s[i]) >= 0 {
			kind = ErrNotSupported
		}
	}
	return p.fault(kind, "reading the statement: found %s where %s must stand", p.found(), want)
}
