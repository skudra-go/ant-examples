package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

type newCommentInput struct {
	Body string `json:"body"`
}

func (in *newCommentInput) validate() fieldErrors {
	in.Body = strings.TrimSpace(in.Body)

	problems := fieldErrors{}

	problems.check("body", in.Body, ruleRequired)

	return problems
}

func (s *Server) listComments(w http.ResponseWriter, r *http.Request) error {
	ctx, db, viewer := r.Context(), dbOf(r), userOf(r)

	article, err := articleIDBySlug(r)
	if err != nil {
		return err
	}

	comments, err := db.Comments.
		NoTracking().
		Where(ant.Eq(&models.Comments.ArticleID, article.ID)).
		IncludeOne(&models.Comments.Author).
		OrderBy(&models.Comments.CreatedAt).
		ThenBy(&models.Comments.ID).
		All(ctx)
	if err != nil {
		return err
	}

	authors := make([]int64, 0, len(comments))

	for _, comment := range comments {
		authors = append(authors, comment.AuthorID)
	}

	followed, err := following(ctx, db, viewer, authors)
	if err != nil {
		return err
	}

	views := make([]commentView, 0, len(comments))

	for _, comment := range comments {
		views = append(views, newCommentView(comment, followed))
	}

	writeJSON(w, r, http.StatusOK, map[string]any{"comments": views})

	return nil
}

func (s *Server) createComment(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[newCommentInput](w, r, "comment")
	if err != nil {
		return err
	}

	problems := in.validate()
	if len(problems) > 0 {
		return invalid(problems)
	}

	article, err := articleIDBySlug(r)
	if err != nil {
		return err
	}

	ctx, db, author := r.Context(), dbOf(r), userOf(r)

	comment := &models.Comment{
		ArticleID: article.ID,
		AuthorID:  author.ID,
		Body:      in.Body,
	}

	// Add queues the insert, and SaveChanges runs it and fills in the ID and
	// the timestamps.
	err = ant.Add(ctx, db, comment)
	if err != nil {
		return err
	}

	err = db.SaveChanges(ctx)
	if err != nil {
		return err
	}

	// The view needs the author. Set it only now, so the insert did not see it.
	comment.Author = author

	writeJSON(w, r, http.StatusCreated, map[string]any{
		"comment": newCommentView(comment, nil),
	})

	return nil
}

func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return notFound("comment")
	}

	article, err := articleIDBySlug(r)
	if err != nil {
		return err
	}

	ctx, db := r.Context(), dbOf(r)

	comment, err := db.Comments.
		Where(
			ant.Eq(&models.Comments.ID, id),
			ant.Eq(&models.Comments.ArticleID, article.ID),
		).
		Single(ctx)
	if err != nil {
		return orNotFound(err, "comment")
	}

	if comment.AuthorID != userOf(r).ID {
		return forbidden("comment")
	}

	err = ant.Remove(ctx, db, comment)
	if err != nil {
		return err
	}

	err = db.SaveChanges(ctx)
	if err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}
