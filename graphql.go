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

// graphqlSchema describes the Task graph over the same Store used by the REST
// API, so REST and GraphQL share a single source of truth.
func (ts *taskServer) graphqlSchema() (graphql.Schema, error) {
	taskType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Task",
		Fields: graphql.Fields{
			"id":   &graphql.Field{Type: graphql.Int},
			"text": &graphql.Field{Type: graphql.String},
			"tags": &graphql.Field{Type: graphql.NewList(graphql.String)},
			"due": &graphql.Field{
				Type: graphql.String,
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					if t, ok := p.Source.(taskstore.Task); ok {
						return t.Due.Format(time.RFC3339), nil
					}
					return nil, nil
				},
			},
		},
	})

	queryType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"tasks": &graphql.Field{
				Type:        graphql.NewList(taskType),
				Description: "List all tasks",
				Resolve: func(p graphql.ResolveParams) (interface{}, error) {
					return ts.store.GetAllTasks(p.Context)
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
				Description: "Create a task (due is RFC3339)",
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
					var tags []string
					if raw, ok := p.Args["tags"].([]interface{}); ok {
						for _, t := range raw {
							tags = append(tags, t.(string))
						}
					}
					id, err := ts.store.CreateTask(p.Context, p.Args["text"].(string), tags, due)
					if err != nil {
						return nil, err
					}
					return ts.store.GetTask(p.Context, id)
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
