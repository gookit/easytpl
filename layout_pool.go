package easytpl

import (
	"html/template"
	"io"
	"sync"
)

// layoutTpl is a copy of a layout template, used by one render at a time.
type layoutTpl struct {
	tpl *template.Template
	// page name and data of the current render
	page string
	data any
}

// layoutPool keeps the copies of the layout templates for reuse.
type layoutPool struct {
	mu       sync.Mutex
	prepared bool
	// copies of the loaded templates that are never executed, since a template
	// can not be cloned after that.
	root        *template.Template
	withExtends map[string]*template.Template
	// unused copies by layout name. type: *layoutTpl
	free map[string]*sync.Pool
}

// prepare clones the loaded templates. It must be called before one is executed.
func (lp *layoutPool) prepare(r *Renderer) {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	lp.prepareLocked(r)
}

func (lp *layoutPool) prepareLocked(r *Renderer) {
	if lp.prepared {
		return
	}
	lp.prepared = true

	// It fails if the caller already executed a template itself, see Renderer.Template()
	root, err := r.root.Clone()
	if err != nil {
		return
	}

	withExtends := make(map[string]*template.Template, len(r.withExtends))
	for name, tpl := range r.withExtends {
		if withExtends[name], err = tpl.Clone(); err != nil {
			return
		}
	}
	lp.root, lp.withExtends = root, withExtends
}

// get an unused copy of the layout. returns nil if it can not be copied.
func (lp *layoutPool) get(r *Renderer, layout string) *layoutTpl {
	lp.mu.Lock()
	defer lp.mu.Unlock()

	if pool, ok := lp.free[layout]; ok {
		if lt, ok := pool.Get().(*layoutTpl); ok {
			return lt
		}
	}

	lp.prepareLocked(r)
	if lp.root == nil {
		return nil
	}

	src := r.lookup(lp.root, lp.withExtends, layout)
	if src == nil {
		return nil
	}
	tpl, err := src.Clone()
	if err != nil {
		return nil
	}

	lt := &layoutTpl{tpl: tpl}
	//goland:noinspection ALL
	tpl.Funcs(template.FuncMap{
		"yield": func() (template.HTML, error) {
			bs, err := r.executeByName(lt.page, lt.data)
			return template.HTML(bs), err
		},
	})
	return lt
}

func (lp *layoutPool) put(layout string, lt *layoutTpl) {
	lt.page, lt.data = "", nil

	lp.mu.Lock()
	defer lp.mu.Unlock()
	if lp.free == nil {
		lp.free = make(map[string]*sync.Pool)
	}
	if lp.free[layout] == nil {
		lp.free[layout] = &sync.Pool{}
	}
	lp.free[layout].Put(lt)
}

// reset drops all copies, after a template is loaded.
func (lp *layoutPool) reset() {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	lp.prepared, lp.root, lp.withExtends, lp.free = false, nil, nil, nil
}

// renderLayout render the page with the layout copy
func (r *Renderer) renderLayout(w io.Writer, lt *layoutTpl, page string, v any) error {
	lt.page, lt.data = page, v

	bs, err := r.executeTemplate(lt.tpl, v)
	if err == nil {
		_, err = w.Write(bs)
	}
	return err
}
