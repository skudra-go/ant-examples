package httpapi

import (
	"time"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

// The views are the JSON the spec defines. Models never leave the handlers:
// they carry columns the API must not show, such as the password hash.

type userView struct {
	Email    string  `json:"email"`
	Token    string  `json:"token"`
	Username string  `json:"username"`
	Bio      *string `json:"bio"`
	Image    *string `json:"image"`
}

type profileView struct {
	Username  string  `json:"username"`
	Bio       *string `json:"bio"`
	Image     *string `json:"image"`
	Following bool    `json:"following"`
}

// articleSummary is an article as a list shows it: the spec leaves the body out.
type articleSummary struct {
	Slug           string      `json:"slug"`
	Title          string      `json:"title"`
	Description    string      `json:"description"`
	TagList        []string    `json:"tagList"`
	CreatedAt      string      `json:"createdAt"`
	UpdatedAt      string      `json:"updatedAt"`
	Favorited      bool        `json:"favorited"`
	FavoritesCount int64       `json:"favoritesCount"`
	Author         profileView `json:"author"`
}

type articleView struct {
	articleSummary

	Body string `json:"body"`
}

type commentView struct {
	ID        int64       `json:"id"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
	Body      string      `json:"body"`
	Author    profileView `json:"author"`
}

func newUserView(user *models.User, token string) userView {
	return userView{
		Email:    user.Email,
		Token:    token,
		Username: user.Username,
		Bio:      user.Bio,
		Image:    user.Image,
	}
}

func newProfileView(user *models.User, following bool) profileView {
	return profileView{
		Username:  user.Username,
		Bio:       user.Bio,
		Image:     user.Image,
		Following: following,
	}
}

// newArticleSummary needs the article loaded with its author and tags, and
// with the computed counts (see articleQuery). following says which authors
// the viewer follows.
func newArticleSummary(article *models.Article, following map[int64]bool) articleSummary {
	tags := make([]string, 0, len(article.Tags))

	for _, tag := range article.Tags {
		tags = append(tags, tag.Name)
	}

	return articleSummary{
		Slug:           article.Slug,
		Title:          article.Title,
		Description:    article.Description,
		TagList:        tags,
		CreatedAt:      stamp(article.CreatedAt),
		UpdatedAt:      stamp(article.UpdatedAt),
		Favorited:      article.FavoritedByViewer > 0,
		FavoritesCount: article.Favorites,
		Author:         newProfileView(article.Author, following[article.AuthorID]),
	}
}

func newArticleView(article *models.Article, following map[int64]bool) articleView {
	return articleView{
		articleSummary: newArticleSummary(article, following),
		Body:           article.Body,
	}
}

func newCommentView(comment *models.Comment, following map[int64]bool) commentView {
	return commentView{
		ID:        comment.ID,
		CreatedAt: stamp(comment.CreatedAt),
		UpdatedAt: stamp(comment.UpdatedAt),
		Body:      comment.Body,
		Author:    newProfileView(comment.Author, following[comment.AuthorID]),
	}
}

// stamp formats a time the way the spec's date-time wants: UTC, to the
// millisecond. A fixed width also means a time read twice prints the same.
func stamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
