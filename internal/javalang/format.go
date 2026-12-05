package javalang

import (
	"fmt"
	"path/filepath"

	"megafactory/internal/lsp"
)

// Format returns edits for a selection, or the whole document if it is empty.
func (s *Session) Format(path string, version uint64, start, end, tabSize int, insertSpaces bool) ([]TextEdit, error) {
	conn, text, err := s.editDocument(path, version)
	if err != nil {
		return nil, err
	}
	method := "textDocument/formatting"
	params := map[string]any{
		"textDocument": uriDocument{URI: fileURI(path)},
		"options":      map[string]any{"tabSize": tabSize, "insertSpaces": insertSpaces},
	}
	if start != end {
		method = "textDocument/rangeFormatting"
		params["range"] = textRange{Start: positionAt(text, start), End: positionAt(text, end)}
	}
	var proposed []textEdit
	if err := conn.Call(method, params, &proposed); err != nil {
		return nil, err
	}
	edits := make([]TextEdit, 0, len(proposed))
	for _, edit := range proposed {
		if edit.Range == nil {
			return nil, fmt.Errorf("javalang: formatting returned an edit without a range")
		}
		r := edit.Range
		edits = append(edits, TextEdit{
			Start:   offsetAt(text, r.Start.Line, r.Start.Character),
			End:     offsetAt(text, r.End.Line, r.End.Character),
			NewText: edit.NewText,
		})
	}
	return edits, nil
}

// OptimizeImports asks JDT LS to organize imports in the open file.
func (s *Session) OptimizeImports(path string, version uint64) ([]TextEdit, error) {
	const kind = "source.organizeImports"
	actions, err := s.codeActions(path, version, 0, 0, nil, []string{kind})
	if err != nil {
		return nil, err
	}
	if _, _, err := s.editDocument(path, version); err != nil {
		return nil, err
	}
	for _, action := range actions {
		if action.Kind != kind {
			continue
		}
		if len(action.Edits) != 1 || filepath.Clean(action.Edits[0].Path) != filepath.Clean(path) {
			return nil, fmt.Errorf("javalang: optimize imports returned edits outside the active file")
		}
		return action.Edits[0].Edits, nil
	}
	return nil, nil
}

func (s *Session) editDocument(path string, version uint64) (*lsp.Conn, Text, error) {
	s.mu.Lock()
	conn, doc := s.conn, s.docs[path]
	s.mu.Unlock()
	if conn == nil {
		return nil, nil, ErrNotStarted
	}
	if doc == nil {
		return nil, nil, fmt.Errorf("javalang: %s is not open", path)
	}
	text := doc.newest()
	if text.Version() != version {
		return nil, nil, ErrStale
	}
	return conn, text, nil
}
