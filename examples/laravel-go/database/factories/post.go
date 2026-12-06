package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// Post makes a post. Give it an author with For("user", user).
var Post = factory.New(func(fake *factory.Faker) models.Post {
	return models.Post{
		Title: fake.Sentence(),
		Body:  fake.Paragraph(),
		Votes: int64(fake.Number(0, 100)),
	}
})

// Comment makes a comment. Give it a post and an author with For.
var Comment = factory.New(func(fake *factory.Faker) models.Comment {
	return models.Comment{
		Body: fake.Sentence(),
	}
})
