package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/handler"

	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// graphqlHandler builds the schema and returns an HTTP handler that serves the
// GraphQL API (with the GraphiQL playground enabled).
func (ts *taskServer) graphqlHandler() (http.Handler, error) {
	schema, err := ts.graphqlSchema()
	if err != nil {
		return nil, err
	}
	return handler.New(&handler.Config{
		Schema:   &schema,
		Pretty:   true,
		GraphiQL: true,
	}), nil
}

// rfc3339Field returns a String field that renders a task timestamp as RFC3339.
func rfc3339Field(get func(taskstore.Task) time.Time) *graphql.Field {
	return &graphql.Field{
		Type: graphql.String,
		Resolve: func(p graphql.ResolveParams) (interface{}, error) {
			if t, ok := p.Source.(taskstore.Task); ok {
				return get(t).Format(time.RFC3339), nil
			}
			return nil, nil
		},
	}
}

// graphqlSchema describes the Task graph over the same Store used by the REST
// API, so REST and GraphQL share a single source of truth.
func (ts *taskServer) graphqlSchema() (graphql.Schema, error) {
	taskType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Task",
		Fields: graphql.Fields{
			"id":   &graphql.Field{Type: graphql.Int},
			"text": &graphql.Field{Type: graphql.String},
			"tags": &graphql.Field{Type: graphql.NewList(graphql.String)},
			"status": &graphql.Field{
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					if t, ok := p.Source.(taskstore.Task); ok {
						return string(t.Status), nil
					}
					return nil, nil
				},
			},
			"due":       rfc3339Field(func(t taskstore.Task) time.Time { return t.Due }),
			"createdAt": rfc3339Field(func(t taskstore.Task) time.Time { return t.CreatedAt }),
			"updatedAt": rfc3339Field(func(t taskstore.Task) time.Time { return t.UpdatedAt }),
		},
	})

	queryType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"tasks": &graphql.Field{
				Type:        graphql.NewList(taskType),
				Description: "List tasks (optionally paginated and filtered by status)",
				Args: graphql.FieldConfigArgument{
					"limit":  &graphql.ArgumentConfig{Type: graphql.Int},
					"offset": &graphql.ArgumentConfig{Type: graphql.Int},
					"status": &graphql.ArgumentConfig{Type: graphql.String},
				},
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					var lp taskstore.ListParams
					if v, ok := p.Args["limit"].(int); ok {
						lp.Limit = v
					}
					if v, ok := p.Args["offset"].(int); ok {
						lp.Offset = v
					}
					if v, ok := p.Args["status"].(string); ok && v != "" {
						s := taskstore.Status(v)
						if !s.Valid() {
							return nil, fmt.Errorf("invalid status (want todo, doing or done)")
						}
						lp.Status = &s
					}
					tasks, _, err := ts.store.ListTasks(p.Context, lp)
					return tasks, err
				},
			},
			"task": &graphql.Field{
				Type:        taskType,
				Description: "Get a task by id",
				Args: graphql.FieldConfigArgument{
					"id": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.Int)},
				},
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					t, err := ts.store.GetTask(p.Context, p.Args["id"].(int))
					if errors.Is(err, taskstore.ErrNotFound) {
						return nil, nil
					}
					return t, err
				},
			},
			"tasksByTag": &graphql.Field{
				Type:        graphql.NewList(taskType),
				Description: "List tasks carrying a tag",
				Args: graphql.FieldConfigArgument{
					"tag": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
				},
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return ts.store.GetTasksByTag(p.Context, p.Args["tag"].(string))
				},
			},
		},
	})

	mutationType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Mutation",
		Fields: graphql.Fields{
			"createTask": &graphql.Field{
				Type:        taskType,
				Description: "Create a task (due is RFC3339); starts in status todo",
				Args: graphql.FieldConfigArgument{
					"text": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"tags": &graphql.ArgumentConfig{Type: graphql.NewList(graphql.String)},
					"due":  &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
				},
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					due, err := time.Parse(time.RFC3339, p.Args["due"].(string))
					if err != nil {
						return nil, fmt.Errorf("invalid due (want RFC3339): %w", err)
					}
					tags := stringList(p.Args["tags"])
					return ts.store.CreateTask(p.Context, p.Args["text"].(string), tags, due)
				},
			},
			"updateTask": &graphql.Field{
				Type:        taskType,
				Description: "Partially update a task; only the provided fields change",
				Args: graphql.FieldConfigArgument{
					"id":     &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.Int)},
					"text":   &graphql.ArgumentConfig{Type: graphql.String},
					"tags":   &graphql.ArgumentConfig{Type: graphql.NewList(graphql.String)},
					"due":    &graphql.ArgumentConfig{Type: graphql.String},
					"status": &graphql.ArgumentConfig{Type: graphql.String},
				},
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					var upd taskstore.TaskUpdate
					if v, ok := p.Args["text"].(string); ok {
						upd.Text = &v
					}
					if _, ok := p.Args["tags"]; ok {
						tags := stringList(p.Args["tags"])
						upd.Tags = &tags
					}
					if v, ok := p.Args["due"].(string); ok {
						due, err := time.Parse(time.RFC3339, v)
						if err != nil {
							return nil, fmt.Errorf("invalid due (want RFC3339): %w", err)
						}
						upd.Due = &due
					}
					if v, ok := p.Args["status"].(string); ok {
						s := taskstore.Status(v)
						if !s.Valid() {
							return nil, fmt.Errorf("invalid status (want todo, doing or done)")
						}
						upd.Status = &s
					}
					t, err := ts.store.UpdateTask(p.Context, p.Args["id"].(int), upd)
					if errors.Is(err, taskstore.ErrNotFound) {
						return nil, nil
					}
					return t, err
				},
			},
			"deleteTask": &graphql.Field{
				Type:        graphql.Boolean,
				Description: "Delete a task by id; returns whether it existed",
				Args: graphql.FieldConfigArgument{
					"id": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.Int)},
				},
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					err := ts.store.DeleteTask(p.Context, p.Args["id"].(int))
					if errors.Is(err, taskstore.ErrNotFound) {
						return false, nil
					}
					if err != nil {
						return false, err
					}
					return true, nil
				},
			},
		},
	})

	return graphql.NewSchema(graphql.SchemaConfig{
		Query:    queryType,
		Mutation: mutationType,
	})
}

// stringList converts a GraphQL list argument to a []string.
func stringList(arg interface{}) []string {
	raw, ok := arg.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
