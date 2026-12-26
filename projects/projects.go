package projects

import (
	"encoding/json"
	"litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
	"litloop/backend/internal/types"
	"strings"
)

func Register(server *httpapi.Server) {
	server.Route("POST", "/project", true, create)
	server.Route("GET", "/project/{id:[0-9]+}", false, get)
	server.Route("PUT,PATCH,DELETE", "/project/{id:[0-9]+}", true, update)
}

func get(req *httpapi.Request) any {
	return httpapi.Get[models.Project](req.S.DB, req.ID("id"))
}

func create(req *httpapi.Request) any {
	title, data := fields(req)
	project := models.Project{OwnerID: req.User.ID, Title: title, Data: data}
	httpapi.Check(req.S.DB.Create(&project).Error)
	req.Status = 201
	return project
}

func update(req *httpapi.Request) any {
	project := httpapi.Get[models.Project](req.S.DB, req.ID("id"))
	if project.OwnerID != req.User.ID {
		httpapi.Fail(403, "Only the owner can change this project")
	}
	if req.R.Method == "DELETE" {
		httpapi.Check(req.S.DB.Delete(&project).Error)
		req.Status = 204
		return nil
	}
	body := req.Body()
	if value, ok := body["title"]; ok {
		project.Title = validTitle(value)
	}
	if value, ok := body["data"]; ok {
		project.Data = validData(value)
	}
	httpapi.Check(req.S.DB.Save(&project).Error)
	return project
}

func fields(req *httpapi.Request) (string, types.JSON) {
	body := req.Body()
	title := "Untitled project"
	if value, ok := body["title"]; ok {
		title = validTitle(value)
	}
	value, ok := body["data"]
	if !ok {
		httpapi.Fail(400, "data is required")
	}
	return title, validData(value)
}

func validTitle(value any) string {
	title, ok := value.(string)
	if !ok {
		httpapi.Fail(400, "title must be a string")
	}
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > 200 {
		httpapi.Fail(400, "title must contain 1 to 200 characters")
	}
	return title
}

func validData(value any) types.JSON {
	if _, ok := value.(map[string]any); !ok {
		httpapi.Fail(400, "data must be a JSON object")
	}
	data, err := json.Marshal(value)
	httpapi.Check(err)
	if len(data) > 4<<20 {
		httpapi.Fail(413, "project data is too large")
	}
	return types.JSON(data)
}
