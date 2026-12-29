package query

import "math"

// The bounds a paginator is normalized into. Anything outside them is clamped rather than
// rejected, so a client cannot ask for an unbounded page.
const (
	MinPage        = 1
	MaxPage        = math.MaxInt32
	MinPerPage     = 1
	DefaultPerPage = 10
	MaxPerPage     = 100
)

// Paginator selects a page by its one-based number.
type Paginator struct {
	Page    int64 `query:"page" json:"-"`
	PerPage int64 `query:"per_page" json:"-"`
}

// NewPaginator selects the first page with [DefaultPerPage] items.
func NewPaginator() *Paginator {
	return &Paginator{
		Page:    MinPage,
		PerPage: DefaultPerPage,
	}
}

// Normalize clamps Page and PerPage to their allowed ranges. A zero PerPage selects
// [DefaultPerPage]. A negative PerPage selects [MinPerPage].
func (p *Paginator) Normalize() {
	p.Page = min(max(p.Page, MinPage), MaxPage)

	if p.PerPage == 0 {
		p.PerPage = DefaultPerPage
	} else {
		p.PerPage = min(max(p.PerPage, MinPerPage), MaxPerPage)
	}
}

// Paginated is a request that carries a [Paginator]. Every request type embedding one satisfies it,
// so a caller holding only the request can normalize the page without knowing its concrete type.
type Paginated interface {
	GetPaginator() *Paginator
}

// GetPaginator returns the paginator itself, satisfying [Paginated] for every type that embeds it.
func (p *Paginator) GetPaginator() *Paginator {
	return p
}
