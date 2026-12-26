package easytpl_test

import (
	"bytes"
	"fmt"
	"sync"
	"testing"

	"github.com/gookit/easytpl"
	"github.com/gookit/goutil/x/assert"
)

// Each render should get its own data in the layout and in the page.
func TestRenderer_Render_layoutConcurrent(t *testing.T) {
	render := func(t *testing.T, r *easytpl.Renderer, want string) {
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func(g int) {
				defer wg.Done()
				for i := 0; i < 500; i++ {
					user := fmt.Sprintf("user%d-%d", g, i)
					page := []string{"home", "about"}[i%2]

					var buf bytes.Buffer
					err := r.Render(&buf, page, user, "layout")
					if wantStr := fmt.Sprintf(want, user, page, user); err == nil && buf.String() != wantStr {
						err = fmt.Errorf("want %q, got %q", wantStr, buf.String())
					}
					if err != nil {
						errs <- err
						return
					}
				}
			}(g)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			assert.NoErr(t, err)
		}
	}

	t.Run("layout", func(t *testing.T) {
		r := easytpl.NewInited()
		r.LoadStrings(map[string]string{
			"layout": "<p>{{ . }}</p>{{ yield }}",
			"home":   "home of {{ . }}",
			"about":  "about of {{ . }}",
		})
		render(t, r, "<p>%s</p>%s of %s")
	})

	t.Run("layout with extends", func(t *testing.T) {
		r := easytpl.NewInited(easytpl.EnableExtends)
		r.LoadStrings(map[string]string{
			"base":   "<p>{{ . }}</p>{{ block \"body\" . }}{{ end }}",
			"layout": "{{ extends \"base\" }}\n{{ define \"body\" }}{{ yield }}{{ end }}",
			"home":   "home of {{ . }}",
			"about":  "about of {{ . }}",
		})
		render(t, r, "<p>%s</p>%s of %s")
	})
}

func TestRenderer_Render_layoutAfterExecute(t *testing.T) {
	r := easytpl.NewInited()
	r.LoadString("layout", "<b>{{ yield }}</b>")
	r.LoadString("page", "a")

	buf := new(bytes.Buffer)
	assert.NoErr(t, r.Render(buf, "page", nil, "layout"))
	assert.Eq(t, "<b>a</b>", buf.String())

	// the caller executes a template itself, before the first render
	r = easytpl.NewInited()
	r.LoadString("layout", "<b>{{ yield }}</b>")
	r.LoadString("page", "a")
	buf.Reset()
	assert.NoErr(t, r.Template("page").Execute(buf, nil))
	assert.NoErr(t, r.Render(buf, "page", nil, "layout"))
	assert.Eq(t, "a<b>a</b>", buf.String())

	assert.Panics(t, func() {
		_ = r.Render(buf, "page", nil, "not-exist")
	})
}
