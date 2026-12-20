package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

// articleQuery reads articles the way every endpoint shows them: with the
// author, the tags in name order, how many users favorited each, and whether
// the viewer did. It is one statement for the articles plus one for each
// relation, however many articles come back.
//
// The counts are computed fields filled by With, so no article is loaded
// together with the users who favorited it. A nil viewer is anonymous, and
// matches no user.
//
// The query does not track: it is for reading. A global filter hides
// soft-deleted articles from it, and from every other query on the table.
func articleQuery(db *models.DB, viewer *models.User) *ant.Query[models.Article] {
	var viewerID int64

	if viewer != nil {
		viewerID = viewer.ID
	}

	byName := func(q *ant.Query[models.Tag]) *ant.Query[models.Tag] {
		return q.OrderBy(&models.Tags.Name)
	}

	return db.Articles.
		NoTracking().
		IncludeOne(&models.Articles.Author).
		Include(&models.Articles.Tags, byName).
		With(
			&models.Articles.Favorites,
			ant.CountRelated(&models.Articles.FavoritedBy),
		).
		With(
			&models.Articles.FavoritedByViewer,
			ant.CountRelated(&models.Articles.FavoritedBy, ant.Eq(&models.Users.ID, viewerID)),
		)
}

// newestFirst is a scope: a function from query to query, to name an ordering
// and reuse it. Ties break on the ID, so a page boundary never repeats a row.
func newestFirst(q *ant.Query[models.Article]) *ant.Query[models.Article] {
	return q.OrderByDesc(&models.Articles.CreatedAt).ThenByDesc(&models.Articles.ID)
}

// articleBySlug loads the article a /articles/{slug} path names, ready to show.
func articleBySlug(r *http.Request, viewer *models.User) (*models.Article, error) {
	article, err := articleQuery(dbOf(r), viewer).
		Where(ant.Eq(&models.Articles.Slug, r.PathValue("slug"))).
		Single(r.Context())

	return article, orNotFound(err, "article")
}

// articleIDBySlug loads just enough of an article to link to it.
func articleIDBySlug(r *http.Request) (*models.Article, error) {
	article, err := dbOf(r).Articles.
		NoTracking().
		Where(ant.Eq(&models.Articles.Slug, r.PathValue("slug"))).
		Single(r.Context())

	return article, orNotFound(err, "article")
}

// respondArticle shows one article, with the author's following flag.
func respondArticle(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	article *models.Article,
	viewer *models.User,
) error {
	followed, err := following(r.Context(), dbOf(r), viewer, []int64{article.AuthorID})
	if err != nil {
		return err
	}

	// The ETag is the version that ant checks on the next update: send it back
	// as If-Match to make the update fail when someone else saved first.
	w.Header().Set("ETag", strconv.Quote(strconv.FormatInt(article.Version, 10)))

	writeJSON(w, r, status, map[string]any{"article": newArticleView(article, followed)})

	return nil
}

// summaries turns a page of articles into list views, reading which of their
// authors the viewer follows with one query.
func summaries(
	ctx context.Context,
	db *models.DB,
	viewer *models.User,
	articles []*models.Article,
) ([]articleSummary, error) {
	authors := make([]int64, 0, len(articles))
	seen := make(map[int64]bool, len(articles))

	for _, article := range articles {
		if !seen[article.AuthorID] {
			seen[article.AuthorID] = true

			authors = append(authors, article.AuthorID)
		}
	}

	followed, err := following(ctx, db, viewer, authors)
	if err != nil {
		return nil, err
	}

	views := make([]articleSummary, 0, len(articles))

	for _, article := range articles {
		views = append(views, newArticleSummary(article, followed))
	}

	return views, nil
}

// paging is the spec's limit and offset.
type paging struct {
	limit  int
	offset int
}

const (
	defaultLimit = 20
	maxLimit     = 100
)

// pagingOf reads ?limit and ?offset. The spec asks for the two, with limit 20
// by default. A limit above maxLimit is lowered to it.
//
// The contract is offset paging, so this uses Limit and Offset. ant's After
// pages by a cursor, which is cheaper on a long list, but a client that sends
// offset=40 cannot give one. ant's Page takes a page number and a size, and
// an offset need not be a multiple of the size.
func pagingOf(r *http.Request) (paging, error) {
	page := paging{limit: defaultLimit}
	problems := fieldErrors{}
	query := r.URL.Query()

	if value := query.Get("limit"); value != "" {
		limit, err := strconv.Atoi(value)

		switch {
		case err != nil || limit < 1:
			problems.add("limit", "must be a positive integer")
		default:
			page.limit = min(limit, maxLimit)
		}
	}

	if value := query.Get("offset"); value != "" {
		offset, err := strconv.Atoi(value)

		switch {
		case err != nil || offset < 0:
			problems.add("offset", "must be zero or a positive integer")
		default:
			page.offset = offset
		}
	}

	if len(problems) > 0 {
		return page, invalid(problems)
	}

	return page, nil
}
