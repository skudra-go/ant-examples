package httpapi_test

import (
	"net/http"
	"slices"
	"testing"
)

func TestTags(t *testing.T) {
	a := newAPI(t)
	token := a.register("tess")

	a.publish(token, "First", "zz-go", "aa-orm")
	a.publish(token, "Second", "aa-orm", "mm-sql")

	res := a.request(http.MethodGet, "/api/tags", "", nil).is(t, http.StatusOK)

	list, _ := res.at("tags").([]any)
	names := make([]string, 0, len(list))

	for _, name := range list {
		text, _ := name.(string)
		names = append(names, text)
	}

	for _, name := range []string{"aa-orm", "mm-sql", "zz-go"} {
		equal(t, "tags contain "+name, slices.Contains(names, name), true)
	}

	// Other tests may have committed tags, and collations differ on dashes, so
	// check the order of these three only.
	first := slices.Index(names, "aa-orm")
	second := slices.Index(names, "mm-sql")
	third := slices.Index(names, "zz-go")

	equal(t, "tags are in name order", first < second && second < third, true)

	// aa-orm is on two articles and is still one tag.
	equal(t, "a shared tag is listed once", countOf(names, "aa-orm"), 1)
}

func countOf(names []string, name string) int {
	n := 0

	for _, candidate := range names {
		if candidate == name {
			n++
		}
	}

	return n
}
