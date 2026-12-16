package httpapi

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

type newArticleInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Body        string   `json:"body"`
	TagList     []string `json:"tagList"`
}

func (in *newArticleInput) validate() fieldErrors {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)

	problems := fieldErrors{}

	problems.check("title", in.Title, ruleRequired)
	problems.check("description", in.Description, ruleRequired)
	problems.check("body", in.Body, ruleRequired)

	if in.Title != "" && slugify(in.Title) == "" {
		problems.add("title", "is invalid")
	}

	in.TagList = cleanTags(in.TagList, problems)

	return problems
}

// updateArticleInput has an optional field for each one a client may change.
// An absent tagList leaves the tags alone, an empty one removes them all, and
// null is an error.
type updateArticleInput struct {
	Title       optional[string]   `json:"title"`
	Description optional[string]   `json:"description"`
	Body        optional[string]   `json:"body"`
	TagList     optional[[]string] `json:"tagList"`
}

func (in *updateArticleInput) validate() fieldErrors {
	if in.Title.Set && !in.Title.Null {
		in.Title.Value = strings.TrimSpace(in.Title.Value)
	}

	if in.Description.Set && !in.Description.Null {
		in.Description.Value = strings.TrimSpace(in.Description.Value)
	}

	problems := fieldErrors{}

	problems.checkOptional("title", in.Title, ruleRequired)
	problems.checkOptional("description", in.Description, ruleRequired)
	problems.checkOptional("body", in.Body, ruleRequired)

	if in.Title.Set && !in.Title.Null && in.Title.Value != "" && slugify(in.Title.Value) == "" {
		problems.add("title", "is invalid")
	}

	switch {
	case in.TagList.Null:
		problems.add("tagList", ruleRequired.message)
	case in.TagList.Set:
		in.TagList.Value = cleanTags(in.TagList.Value, problems)
	}

	return problems
}

// cleanTags trims tag names, refuses blank ones, and drops repeats, keeping
// the order. It never returns nil, so an empty list stays an empty list.
func cleanTags(names []string, problems fieldErrors) []string {
	clean := make([]string, 0, len(names))

	for _, name := range names {
		name = strings.TrimSpace(name)

		switch {
		case name == "":
			problems.add("tagList", "can't contain a blank tag")
		case !slices.Contains(clean, name):
			clean = append(clean, name)
		}
	}

	return clean
}

// slugify makes the URL part of a title: lower-case letters and digits, with
// a single dash for each run of anything else.
func slugify(title string) string {
	var slug strings.Builder

	dash := false

	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			slug.WriteRune(r)

			dash = false

			continue
		}

		if slug.Len() > 0 && !dash {
			slug.WriteByte('-')

			dash = true
		}
	}

	return strings.TrimSuffix(slug.String(), "-")
}

// uniqueSlug returns the slug of title, or that slug with -2, -3 and so on
// when a live article other than except has it already, since two articles
// may share a title. The unique index still settles two requests that race for
// the same slug: the loser gets 409.
func uniqueSlug(ctx context.Context, db *models.DB, title string, except int64) (string, error) {
	base := slugify(title)
	slug := base

	for n := 2; ; n++ {
		taken, err := db.Articles.
			Where(
				ant.Eq(&models.Articles.Slug, slug),
				ant.Ne(&models.Articles.ID, except),
			).
			Exists(ctx)
		if err != nil || !taken {
			return slug, err
		}

		slug = base + "-" + strconv.Itoa(n)
	}
}

// findOrCreateTags returns a tag for each name, creating the ones that are
// new. FirstOrCreate is safe when two requests create the same tag at once,
// because the condition is on a unique column.
func findOrCreateTags(ctx context.Context, db *models.DB, names []string) ([]*models.Tag, error) {
	tags := make([]*models.Tag, 0, len(names))

	for _, name := range names {
		tag, _, err := db.Tags.FirstOrCreate(
			ctx,
			&models.Tag{Name: name},
			ant.Eq(&models.Tags.Name, name),
		)
		if err != nil {
			return nil, err
		}

		tags = append(tags, tag)
	}

	return tags, nil
}

// articleList answers a list endpoint: the articles that match conds, newest
// first, one page of them, and how many match in all.
func articleList(w http.ResponseWriter, r *http.Request, conds ...ant.Cond) error {
	ctx, db, viewer := r.Context(), dbOf(r), userOf(r)

	page, err := pagingOf(r)
	if err != nil {
		return err
	}

	total, err := db.Articles.Where(conds...).Count(ctx)
	if err != nil {
		return err
	}

	articles, err := articleQuery(db, viewer).
		Where(conds...).
		Scope(newestFirst).
		Limit(page.limit).
		Offset(page.offset).
		All(ctx)
	if err != nil {
		return err
	}

	views, err := summaries(ctx, db, viewer, articles)
	if err != nil {
		return err
	}

	writeJSON(w, r, http.StatusOK, map[string]any{
		"articles":      views,
		"articlesCount": total,
	})

	return nil
}

func (s *Server) listArticles(w http.ResponseWriter, r *http.Request) error {
	query := r.URL.Query()

	var conds []ant.Cond

	// Each filter is a condition on a relation, not a join: Has reads as "has a
	// tag with this name", and matches at most once per article.
	if tag := query.Get("tag"); tag != "" {
		conds = append(conds, ant.Has(&models.Articles.Tags, ant.Eq(&models.Tags.Name, tag)))
	}

	if author := query.Get("author"); author != "" {
		conds = append(
			conds,
			ant.HasOne(&models.Articles.Author, ant.Eq(&models.Users.Username, author)),
		)
	}

	if name := query.Get("favorited"); name != "" {
		conds = append(
			conds,
			ant.Has(&models.Articles.FavoritedBy, ant.Eq(&models.Users.Username, name)),
		)
	}

	return articleList(w, r, conds...)
}

// feed lists the articles of the users the caller follows. It pages by offset
// like every list, because the spec's limit and offset are the contract.
func (s *Server) feed(w http.ResponseWriter, r *http.Request) error {
	followed, err := following(r.Context(), dbOf(r), userOf(r), nil)
	if err != nil {
		return err
	}

	// With no one followed, In has no values and matches no article.
	authors := slices.Collect(maps.Keys(followed))

	return articleList(w, r, ant.In(&models.Articles.AuthorID, authors...))
}

func (s *Server) getArticle(w http.ResponseWriter, r *http.Request) error {
	viewer := userOf(r)

	article, err := articleBySlug(r, viewer)
	if err != nil {
		return err
	}

	return respondArticle(w, r, http.StatusOK, article, viewer)
}

func (s *Server) createArticle(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[newArticleInput](w, r, "article")
	if err != nil {
		return err
	}

	problems := in.validate()
	if len(problems) > 0 {
		return invalid(problems)
	}

	ctx, db, author := r.Context(), dbOf(r), userOf(r)

	slug, err := uniqueSlug(ctx, db, in.Title, 0)
	if err != nil {
		return err
	}

	article := &models.Article{
		Slug:        slug,
		AuthorID:    author.ID,
		Title:       in.Title,
		Description: in.Description,
		Body:        in.Body,
	}

	// The article and its tags must agree: an article without the tags the
	// client sent, or tags with no article, would be wrong data. One
	// transaction, so a failure anywhere undoes all of it. Inside, use tx,
	// not db.
	err = db.Tx(ctx, func(tx *models.DB) error {
		err := tx.Articles.Insert(ctx, article)
		if err != nil {
			return err
		}

		tags, err := findOrCreateTags(ctx, tx, in.TagList)
		if err != nil {
			return err
		}

		return ant.Link(ctx, tx, article, &models.Articles.Tags, tags...)
	})
	if ant.IsUniqueViolation(err) {
		return conflict(fieldErrors{"title": {"has already been taken"}})
	}

	if err != nil {
		return err
	}

	created, err := articleQuery(db, author).
		Where(ant.Eq(&models.Articles.ID, article.ID)).
		Single(ctx)
	if err != nil {
		return err
	}

	return respondArticle(w, r, http.StatusCreated, created, author)
}

// ownArticle loads, through the request's session, the article a path names,
// for a caller who must be its author. The session tracks it, so changing the
// struct and calling SaveChanges is the update.
func ownArticle(r *http.Request) (*models.Article, error) {
	article, err := dbOf(r).Articles.
		Where(ant.Eq(&models.Articles.Slug, r.PathValue("slug"))).
		Single(r.Context())
	if err != nil {
		return nil, orNotFound(err, "article")
	}

	if article.AuthorID != userOf(r).ID {
		return nil, forbidden("article")
	}

	return article, nil
}

func (s *Server) updateArticle(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[updateArticleInput](w, r, "article")
	if err != nil {
		return err
	}

	problems := in.validate()
	if len(problems) > 0 {
		return invalid(problems)
	}

	article, err := ownArticle(r)
	if err != nil {
		return err
	}

	if in.Title.Set && in.Title.Value != article.Title {
		article.Title = in.Title.Value

		article.Slug, err = uniqueSlug(r.Context(), dbOf(r), in.Title.Value, article.ID)
		if err != nil {
			return err
		}
	}

	if in.Description.Set {
		article.Description = in.Description.Value
	}

	if in.Body.Set {
		article.Body = in.Body.Value
	}

	// A client that sends the ETag it read as If-Match asks for the update to
	// fail if the article changed since. Setting Version on a loaded entity
	// makes ant check that version, not the one it just read.
	version, err := ifMatch(r)
	if err != nil {
		return err
	}

	if version != nil {
		article.Version = *version
	}

	ctx, db := r.Context(), dbOf(r)

	// The field changes and the tags are one change, so they share a
	// transaction. SaveChanges goes through the session, which joins the
	// transaction when it is given InTx's context.
	err = db.Tx(ctx, func(tx *models.DB) error {
		if in.TagList.Set {
			tags, err := findOrCreateTags(ctx, tx, in.TagList.Value)
			if err != nil {
				return err
			}

			err = ant.SyncLinks(ctx, tx, article, &models.Articles.Tags, tags...)
			if err != nil {
				return err
			}
		}

		return db.SaveChanges(ant.InTx(ctx, tx))
	})

	switch {
	case ant.IsUniqueViolation(err):
		return conflict(fieldErrors{"title": {"has already been taken"}})
	case errors.Is(err, ant.ErrConcurrency):
		return conflict(fieldErrors{"article": {"was changed by someone else"}})
	case err != nil:
		return err
	}

	viewer := userOf(r)

	saved, err := articleQuery(db, viewer).
		Where(ant.Eq(&models.Articles.ID, article.ID)).
		Single(ctx)
	if err != nil {
		return err
	}

	return respondArticle(w, r, http.StatusOK, saved, viewer)
}

// ifMatch reads an optional If-Match header holding an ETag this API sent.
func ifMatch(r *http.Request) (*int64, error) {
	header := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("If-Match")), "W/")
	if header == "" {
		return nil, nil
	}

	version, err := strconv.ParseInt(strings.Trim(header, `"`), 10, 64)
	if err != nil {
		return nil, invalid(fieldErrors{"If-Match": {"is invalid"}})
	}

	return &version, nil
}

func (s *Server) deleteArticle(w http.ResponseWriter, r *http.Request) error {
	article, err := ownArticle(r)
	if err != nil {
		return err
	}

	ctx, db := r.Context(), dbOf(r)

	// The article has a DeletedAt field, so SaveChanges marks the row as
	// deleted and does not remove it. models.RestoreArticle undoes it.
	err = ant.Remove(ctx, db, article)
	if err != nil {
		return err
	}

	err = db.SaveChanges(ctx)
	if errors.Is(err, ant.ErrConcurrency) {
		return notFound("article")
	}

	if err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

func (s *Server) favorite(w http.ResponseWriter, r *http.Request) error {
	return s.setFavorite(w, r, ant.Link)
}

func (s *Server) unfavorite(w http.ResponseWriter, r *http.Request) error {
	return s.setFavorite(w, r, ant.Unlink)
}

// setFavorite adds or removes the caller in the article's FavoritedBy. Link and
// Unlink have the same signature, and both are idempotent: favoriting twice
// is not an error, and neither is unfavoriting what was never favorited.
func (s *Server) setFavorite(
	w http.ResponseWriter,
	r *http.Request,
	change func(context.Context, ant.Handle, *models.Article, *[]models.User, ...*models.User) error,
) error {
	ctx, db, viewer := r.Context(), dbOf(r), userOf(r)

	target, err := articleIDBySlug(r)
	if err != nil {
		return err
	}

	err = change(ctx, db, target, &models.Articles.FavoritedBy, viewer)
	if err != nil {
		return err
	}

	article, err := articleBySlug(r, viewer)
	if err != nil {
		return err
	}

	return respondArticle(w, r, http.StatusOK, article, viewer)
}
