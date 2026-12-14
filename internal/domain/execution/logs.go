package execution

import "context"

type Cursor struct {
	Ref    Reference
	Line   int
	Prefix string
}
type Page struct {
	Lines []string
	Next  Cursor
	More  bool
}
type Logger interface {
	Logs(context.Context, Reference, Cursor) (Page, error)
}
