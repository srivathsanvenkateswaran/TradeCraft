package webclient

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// The page's custom indicators are today's routes: the list and a save over /api/custom, a file's text from
// /custom/<file>, and a save that doesn't load is an error with the server's message and its line.
func TestCustomOverHTTP(t *testing.T) {
	c, asked := askedOf(func(r Request) (int, string) {
		switch {
		case r.Method == "GET" && r.Path == "/api/custom":
			return 200, `[{"file":"b-two.js","id":"custom:b-two","mtime":2,"error":null},{"file":"a one.js","id":"custom:a one","mtime":1,"error":"bad"}]`
		case r.Method == "GET" && r.Path == "/custom/a%20one.js":
			return 200, "export default { name: 'A' }\n"
		case r.Method == "GET":
			return 404, "Not found"
		case r.Method == "POST" && strings.Contains(string(r.Body), "broken"):
			return 400, `{"error":"Expected identifier but found \",\" (line 2, column 13)","file":"x.js"}`
		case r.Method == "POST", r.Method == "DELETE":
			return 200, `{"ok":true,"file":"x.js","id":"custom:x"}`
		}
		return 404, `{"error":"Unknown endpoint"}`
	})
	cu, ctx := c.Custom(), context.Background()
	if list, err := cu.List(ctx); err != nil || !slices.Equal(list, []string{"a one.js", "b-two.js"}) {
		t.Errorf("the list is %q, %v", list, err)
	}
	if code, err := cu.Read(ctx, "a one.js"); err != nil || code != "export default { name: 'A' }\n" {
		t.Errorf("the file reads %q, %v", code, err)
	}
	if _, err := cu.Read(ctx, "gone.js"); err == nil {
		t.Error("a file that isn't there read without an error")
	}
	if err := cu.Save(ctx, "X", "export default {}"); err != nil {
		t.Errorf("the save: %v", err)
	}
	if err := cu.Save(ctx, "X", "broken"); err == nil || err.Error() != `Expected identifier but found "," (line 2, column 13)` {
		t.Errorf("a save that doesn't load has the error %v", err)
	}
	if err := cu.Delete(ctx, "a one.js"); err != nil {
		t.Errorf("the delete: %v", err)
	}
	stop := cu.Changed(func(string) {})
	stop()
	last := (*asked)[len(*asked)-1]
	if last.Method != "DELETE" || last.Path != "/api/custom/a%20one.js" {
		t.Errorf("the delete asked %s %s", last.Method, last.Path)
	}
	save := (*asked)[3]
	if save.Method != "POST" || save.Path != "/api/custom" || string(save.Body) != `{"code":"export default {}","name":"X"}` {
		t.Errorf("the save asked %s %s with %s", save.Method, save.Path, save.Body)
	}
}
