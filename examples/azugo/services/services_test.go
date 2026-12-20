package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"
	"github.com/skudra-go/ant/validate"

	"github.com/skudra-go/ant-examples/playground/migrations"
	"github.com/skudra-go/ant-examples/playground/models"
	"github.com/skudra-go/ant-examples/playground/services"
)

// open returns a database built by the real migrations, in a schema of its own
// for each test on TEST_DATABASE_URL. The test skips without one, so go test
// ./... works with nothing running.
func open(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()
	schema := "test_" + strings.ToLower(t.Name())

	admin, err := ant.Open[models.DB](ctx, postgres.Dialect, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	if _, err := admin.DB().ExecContext(
		ctx,
		"DROP SCHEMA IF EXISTS "+schema+" CASCADE; CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	db, err := ant.Open[models.DB](ctx, postgres.Dialect, dsn+"&search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = db.DB().ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		db.Close()
	})

	if err := migrate.Up(ctx, db, migrate.Config{FS: migrations.Files}); err != nil {
		t.Fatal(err)
	}

	return db
}

func mustUser(t *testing.T, db *models.DB, name, email string) *models.User {
	t.Helper()

	user, err := services.NewUserService(db).CreateUser(
		t.Context(),
		services.NewUser{
			Name:  name,
			Email: email,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return user
}

func mustProject(t *testing.T, db *models.DB, owner *models.User) *models.Project {
	t.Helper()

	project, err := services.NewProjectService(db).CreateProject(
		t.Context(),
		owner.ID,
		services.NewProject{Name: "Launch"},
	)
	if err != nil {
		t.Fatal(err)
	}

	return project
}

// Base's Configure gives every model a version 7 key, on Insert and InsertMany.
func TestBaseKey(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	user := mustUser(t, db, "Ann", "ann@example.com")
	if user.ID.Version() != 7 {
		t.Fatalf("key %s is version %d, want 7", user.ID, user.ID.Version())
	}

	project := mustProject(t, db, user)
	if project.ID == uuid.Nil || project.ID == user.ID {
		t.Fatalf("project key %s", project.ID)
	}

	imported, err := services.NewUserService(db).ImportUsers(
		ctx,
		[]services.NewUser{
			{Name: "Bob", Email: "Bob@Example.com"},
			{Name: "Cy", Email: "cy@example.com"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if imported[0].ID.Version() != 7 || imported[1].ID.Version() != 7 ||
		imported[0].Email != "bob@example.com" {
		t.Fatalf("imported %+v", imported[0])
	}
}

// User's BeforeInsert lowers the email,
// which PostgreSQL's unique index would otherwise compare by case.
func TestCreateUser(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	users := services.NewUserService(db)

	ann := mustUser(t, db, "Ann", "  Ann@Example.com ")
	if ann.Email != "ann@example.com" || ann.ID.Version() != 7 {
		t.Fatalf("created %+v", ann)
	}

	_, err := users.CreateUser(
		ctx,
		services.NewUser{
			Name:  "Ann again",
			Email: "ANN@example.com",
		},
	)
	if !errors.Is(err, services.ErrConflict) {
		t.Fatalf("same email in another case: %v, want ErrConflict", err)
	}

	// Field rules run before BeforeInsert, so the hook can't trim an email in
	// time for validate.Email: CreateUser normalizes it first.
	err = db.Users.Insert(ctx, &models.User{Name: "Bob", Email: " bob@example.com"})

	fields := services.FieldErrors(err)
	if len(fields) != 1 || fields[0].Field != "email" {
		t.Fatalf("an insert of an email with a space: %v, want the Email rule", err)
	}

	got, err := users.GetUserByID(ctx, ann.ID)
	if err != nil || got.Name != "Ann" {
		t.Fatalf("GetUserByID: %+v, %v", got, err)
	}

	_, err = users.GetUserByID(ctx, uuid.New())
	if !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("missing user: %v, want ErrNotFound", err)
	}
}

// A write that fails its rules reports every field at once, joined, so a type
// assertion on *ant.ValidationError never matches, and FieldErrors walks them.
func TestValidationErrors(t *testing.T) {
	db := open(t)

	_, err := services.NewUserService(db).CreateUser(
		t.Context(),
		services.NewUser{Email: "not-an-email"},
	)

	if _, ok := err.(*ant.ValidationError); ok {
		t.Fatal("a type assertion matched the joined error")
	}

	var first *ant.ValidationError
	if !errors.As(err, &first) || first.Field != "name" {
		t.Fatalf("errors.As: %v", err)
	}

	fields := services.FieldErrors(err)
	if len(fields) != 2 || fields[0].Field != "name" || fields[1].Field != "email" {
		t.Fatalf("FieldErrors: %+v", fields)
	}

	if !errors.Is(fields[0].Err, validate.ErrRequired) {
		t.Fatalf("Name: %v, want validate.ErrRequired", fields[0].Err)
	}
}

// ImportUsers goes through InsertMany, which checks every row's rules before it
// sends anything: one bad email refuses the import, and nothing is written.
func TestImportChecksRules(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	_, err := services.NewUserService(db).ImportUsers(
		ctx,
		[]services.NewUser{
			{Name: "Ann", Email: "ann@example.com"},
			{Name: "Bob", Email: "not-an-email"},
		},
	)

	fields := services.FieldErrors(err)
	if len(fields) != 1 || fields[0].Field != "email" {
		t.Fatalf("import with a bad email: %v", err)
	}

	n, err := db.Users.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if n != 0 {
		t.Fatalf("a refused import left %d users", n)
	}
}

// Status has a database default: an insert that leaves it empty gets "open"
// and skips its rule, and an update that empties it fails the rule.
func TestDefaultField(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	project := mustProject(t, db, mustUser(t, db, "Ann", "ann@example.com"))
	tasks := services.NewTaskService(db)

	task, err := tasks.CreateTask(ctx, project.ID, services.NewTask{Title: "Write the brief"})
	if err != nil {
		t.Fatal(err)
	}

	if task.Status != models.TaskOpen {
		t.Fatalf("status %q, want the default read back", task.Status)
	}

	empty := models.TaskStatus("")

	_, err = tasks.UpdateTask(
		ctx,
		task.ID,
		services.TaskChange{
			Status:  &empty,
			Version: task.Version,
		},
	)

	fields := services.FieldErrors(err)
	if len(fields) != 1 || fields[0].Field != "status" {
		t.Fatalf("emptying Status: %v", err)
	}
}

// A task appended to a scoped relation is saved with the scope's Eq value.
func TestScopedRelation(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	project := mustProject(t, db, mustUser(t, db, "Ann", "ann@example.com"))
	projects := services.NewProjectService(db)

	task, err := projects.LogDone(ctx, project.ID, "Kickoff call")
	if err != nil {
		t.Fatal(err)
	}

	stored, err := db.Tasks.Find(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if stored.Status != models.TaskDone || stored.ProjectID != project.ID {
		t.Fatalf("logged task %+v, want done in the project", stored)
	}

	loaded, err := projects.GetProject(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(loaded.OpenTasks) != 0 {
		t.Fatalf("open tasks %+v, want none", loaded.OpenTasks)
	}
}

// The agenda pages by due date with the undated tasks last, across the NULLs.
func TestAgenda(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	project := mustProject(t, db, mustUser(t, db, "Ann", "ann@example.com"))
	tasks := services.NewTaskService(db)
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	for _, in := range []services.NewTask{
		{Title: "c", DueAt: new(day.AddDate(0, 0, 2))},
		{Title: "x"},
		{Title: "a", DueAt: new(day)},
		{Title: "y"},
		{Title: "b", DueAt: new(day.AddDate(0, 0, 1))},
	} {
		if _, err := tasks.CreateTask(ctx, project.ID, in); err != nil {
			t.Fatal(err)
		}
	}

	var titles []string

	cursor := ""

	for range 5 {
		page, err := tasks.Agenda(ctx, project.ID, cursor, 2)
		if err != nil {
			t.Fatal(err)
		}

		for _, task := range page.Items {
			titles = append(titles, task.Title)
		}

		if page.Next == "" {
			break
		}

		cursor = page.Next
	}

	// x and y have no due date, and come last in key order: x was made first.
	if want := []string{"a", "b", "c", "x", "y"}; !slices.Equal(titles, want) {
		t.Fatalf("agenda %v, want %v", titles, want)
	}

	_, err := db.Tasks.Order(ant.Col(&models.Tasks.DueAt).Asc()).After(ctx, "", 2)
	if !errors.Is(err, ant.ErrCursor) {
		t.Fatalf("a cursor over a nullable column with no NULLs order: %v, want ant.ErrCursor", err)
	}
}

// Two clients change the same version of a task: the second is a conflict,
// not a silent overwrite.
func TestStaleUpdate(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	project := mustProject(t, db, mustUser(t, db, "Ann", "ann@example.com"))
	tasks := services.NewTaskService(db)

	task, err := tasks.CreateTask(ctx, project.ID, services.NewTask{Title: "Draft"})
	if err != nil {
		t.Fatal(err)
	}

	first, second := "Draft v2", "Draft, other tab"

	if _, err := tasks.UpdateTask(
		ctx,
		task.ID,
		services.TaskChange{
			Title:   &first,
			Version: task.Version,
		},
	); err != nil {
		t.Fatal(err)
	}

	_, err = tasks.UpdateTask(
		ctx,
		task.ID,
		services.TaskChange{
			Title:   &second,
			Version: task.Version,
		},
	)
	if !errors.Is(err, services.ErrConflict) {
		t.Fatalf("stale update: %v, want ErrConflict", err)
	}

	stored, err := db.Tasks.Find(ctx, task.ID)
	if err != nil || stored.Title != first {
		t.Fatalf("stored %+v, %v; want the first change kept", stored, err)
	}
}

// InsertFrom adds every user in one statement and skips those already on the
// project. The key is mapped, and the role comes from its column default.
func TestAddEveryone(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	ann := mustUser(t, db, "Ann", "ann@example.com")
	mustUser(t, db, "Bob", "bob@example.com")
	project := mustProject(t, db, ann)
	projects := services.NewProjectService(db)

	added, err := projects.AddEveryone(ctx, project.ID)
	if err != nil || added != 2 {
		t.Fatalf("first run added %d, %v; want 2", added, err)
	}

	mustUser(t, db, "Cy", "cy@example.com")

	added, err = projects.AddEveryone(ctx, project.ID)
	if err != nil || added != 1 {
		t.Fatalf("second run added %d, %v; want only the new user", added, err)
	}

	members, err := db.Memberships.Where(ant.Eq(&models.Memberships.ProjectID, project.ID)).All(ctx)
	if err != nil || len(members) != 3 {
		t.Fatalf("members %d, %v", len(members), err)
	}

	for _, m := range members {
		if m.Role != "member" || m.ID.Version() != 4 || m.CreatedAt.IsZero() {
			t.Fatalf("member %+v, want a version 4 key and the default role", m)
		}
	}

	_, err = projects.AddEveryone(ctx, uuid.New())
	if !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("missing project: %v, want ErrNotFound", err)
	}
}

// After a bulk delete through a session, Find reads a tracked task's row again,
// so a deleted one is not found instead of coming back from memory.
func TestFindAfterBulkDelete(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	project := mustProject(t, db, mustUser(t, db, "Ann", "ann@example.com"))

	done, err := services.NewProjectService(db).LogDone(ctx, project.ID, "Old")
	if err != nil {
		t.Fatal(err)
	}

	session := ant.Session(db)

	if _, err := session.Tasks.Find(ctx, done.ID); err != nil {
		t.Fatal(err)
	}

	n, err := services.NewProjectService(session).ClearDone(ctx, project.ID)
	if err != nil || n != 1 {
		t.Fatalf("ClearDone: %d, %v", n, err)
	}

	_, err = session.Tasks.Find(ctx, done.ID)
	if !errors.Is(err, ant.ErrNotFound) {
		t.Fatalf("Find after the bulk delete: %v, want ant.ErrNotFound", err)
	}
}

// ant.Page encodes with camelCase keys, as Base does.
func TestUserPage(t *testing.T) {
	db := open(t)
	ctx := t.Context()
	mustUser(t, db, "Bob", "bob@example.com")
	mustUser(t, db, "Ann", "ann@example.com")

	page, err := services.NewUserService(db).ListUsers(ctx, 1, 1)
	if err != nil {
		t.Fatal(err)
	}

	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].Name != "Ann" || page.Pages() != 2 {
		t.Fatalf("page %+v", page)
	}

	body, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{`"items":[{"id":"`, `"createdAt":`, `"name":"Ann"`, `"total":2`, `"number":1`, `"size":1`} {
		if !strings.Contains(string(body), key) {
			t.Fatalf("%s has no %s", body, key)
		}
	}
}
