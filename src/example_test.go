package tuiml_test

import (
	"fmt"
	"html"
	"log"
	"strings"
	"time"

	"github.com/tom-14159/tuiml/src"
)

// A small application: a greeting form, and a clock that updates the page
// it is on.
func Example() {
	handler := func(b *tuiml.Browser, method, url string, params tuiml.Params) {
		switch url {
		case "/init.tuiml":
			b.Render(`<title>Hello</title>
<form method=post action=greet>
<p><label>Name <input name=name autofocus></label>
<p><label><input type=checkbox name=color[] value=red> Red</label>
   <label><input type=checkbox name=color[] value=blue> Blue</label>
<p><label><input type=checkbox name=agree> I agree</label>
<p><button>Greet</button>
</form>
<p><a href=clock>Clock</a>`)
		case "/greet":
			if !params.Exists("agree") {
				b.Render(`<title>Hello</title><p>Please agree first. <a href=init.tuiml>Back</a>`)
				return
			}
			colors := strings.Join(params.GetAll("color[]"), " and ")
			b.Render(fmt.Sprintf(`<title>Hello</title><p>Hello, %s! You like %s. <a href=init.tuiml>Back</a>`,
				html.EscapeString(params.Get("name")), html.EscapeString(colors)))
		case "/clock":
			b.Render(clock())
			go func() {
				for range time.Tick(time.Second) {
					b.Render(clock()) // replaces the page shown
				}
			}()
		default:
			b.Render(`<title>Not found</title><p>No page at ` + html.EscapeString(url))
		}
	}
	if err := tuiml.NewBrowser(handler).Run("init.tuiml"); err != nil {
		log.Fatal(err)
	}
}

func clock() string {
	return `<title>Clock</title><p>` + time.Now().Format(time.TimeOnly)
}
