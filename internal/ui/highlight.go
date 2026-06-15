package ui

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"

	"argc.dev/chiquito/internal/syntax"
)

// defaultChromaStyle is used when the configured theme name is "default" or is
// not a known Chroma style.
const defaultChromaStyle = "monokai"

// styledSpan is a rune range [start, end) within a line and the style to render
// it with.
type styledSpan struct {
	start, end int
	style      lipgloss.Style
}

// highlighter produces per-line styled spans for a document. It uses Chroma
// (≈250 languages, themed colors) when a lexer matches the file name, and falls
// back to chiquito's builtin tokenizer otherwise.
//
// After construction a highlighter is immutable, so compute is safe to call from
// a background goroutine (the UI highlights asynchronously to keep typing
// responsive — whole-document tokenization is too slow to run on every
// keystroke on the UI thread).
type highlighter struct {
	name string

	// Chroma path.
	lexer chroma.Lexer
	style *chroma.Style

	// Builtin fallback path.
	builtin syntax.Language
	theme   theme
}

func newHighlighter(filename, themeName string, th theme) *highlighter {
	h := &highlighter{theme: th}
	if lx := lexers.Match(filepath.Base(filename)); lx != nil {
		h.lexer = chroma.Coalesce(lx)
		h.style = chromaStyle(themeName)
		h.name = strings.ToLower(h.lexer.Config().Name)
	} else {
		h.builtin = syntax.ForFilename(filename)
		h.name = h.builtin.Name()
	}
	return h
}

func chromaStyle(name string) *chroma.Style {
	if name == "" || name == "default" {
		name = defaultChromaStyle
	}
	s := styles.Get(name)
	if s == styles.Fallback { // unknown name → use our default instead of swapoff
		s = styles.Get(defaultChromaStyle)
	}
	return s
}

// compute returns per-line styled spans for the whole document. It allocates a
// fresh result and a fresh style cache, mutating no shared state, so it is safe
// to call from a goroutine.
func (h *highlighter) compute(text string) [][]styledSpan {
	if h.lexer != nil {
		return h.computeChroma(text)
	}
	return h.computeBuiltin(text)
}

func (h *highlighter) computeChroma(text string) [][]styledSpan {
	it, err := h.lexer.Tokenise(nil, text)
	if err != nil {
		return nil
	}
	cache := make(map[chroma.TokenType]lipgloss.Style)
	styleFor := func(tt chroma.TokenType) lipgloss.Style {
		if s, ok := cache[tt]; ok {
			return s
		}
		s := h.styleFromEntry(h.style.Get(tt))
		cache[tt] = s
		return s
	}

	var lines [][]styledSpan
	var cur []styledSpan
	col := 0
	for _, tok := range it.Tokens() {
		st := styleFor(tok.Type)
		val := tok.Value
		for {
			nl := strings.IndexByte(val, '\n')
			seg := val
			if nl >= 0 {
				seg = val[:nl]
			}
			if len(seg) > 0 {
				rc := utf8.RuneCountInString(seg)
				cur = append(cur, styledSpan{start: col, end: col + rc, style: st})
				col += rc
			}
			if nl < 0 {
				break
			}
			lines = append(lines, cur)
			cur = nil
			col = 0
			val = val[nl+1:]
		}
	}
	return append(lines, cur)
}

func (h *highlighter) styleFromEntry(e chroma.StyleEntry) lipgloss.Style {
	st := lipgloss.NewStyle()
	if e.Colour.IsSet() {
		st = st.Foreground(lipgloss.Color(e.Colour.String()))
	}
	if e.Bold == chroma.Yes {
		st = st.Bold(true)
	}
	if e.Italic == chroma.Yes {
		st = st.Italic(true)
	}
	if e.Underline == chroma.Yes {
		st = st.Underline(true)
	}
	return st
}

func (h *highlighter) computeBuiltin(text string) [][]styledSpan {
	var lines [][]styledSpan
	st := syntax.StateDefault
	for _, line := range strings.Split(text, "\n") {
		toks, next := h.builtin.TokenizeLine(line, st)
		st = next
		spans := make([]styledSpan, 0, len(toks))
		for _, tk := range toks {
			spans = append(spans, styledSpan{start: tk.Start, end: tk.End, style: h.theme.style(tk.Type)})
		}
		lines = append(lines, spans)
	}
	return lines
}

// chromaStyleFor is retained for tests asserting theme colors flow through.
func (h *highlighter) chromaStyleFor(tt chroma.TokenType) lipgloss.Style {
	return h.styleFromEntry(h.style.Get(tt))
}
