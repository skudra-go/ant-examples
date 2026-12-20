package migrations

import (
	"context"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/migrate"

	"github.com/skudra-go/ant-examples/blog/models"
)

func init() {
	migrate.Register[models.AppDB]("0003_lowercase_tags", lowercaseTags)
}

// lowercaseTags stores every tag in lower case, as the API has written them since.
// MySQL's default collation ignores case, so the unique name already kept Go and GO
// from being two tags. It runs in sequence with the SQL files, in a transaction of
// its own. It uses raw SQL and not models, because a model describes the latest
// schema, and this must keep working as models change.
func lowercaseTags(ctx context.Context, tx *models.AppDB) error {
	_, err := ant.Raw[any](tx, "UPDATE tags SET name = LOWER(name)").Exec(ctx)

	return err
}
