package projects

import (
	"encoding/json"
	"errors"
	"litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
	"litloop/backend/internal/types"
	"math"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

func Register(server *httpapi.Server) {
	server.Route("POST", "/project", true, create)
	server.Route("GET", "/project/{id:[0-9]+}", false, get)
	server.Route("GET", "/project/{id:[0-9]+}/{username}", false, getFork)
	server.Route("PUT,PATCH,DELETE", "/project/{id:[0-9]+}", true, update)
}

func get(req *httpapi.Request) any {
	return httpapi.Get[models.Project](req.S.DB, req.ID("id"))
}

func getFork(req *httpapi.Request) any {
	var project models.Project
	httpapi.Check(req.S.DB.Where("fork_of_id = ? AND fork_slug = ?", req.ID("id"), req.Param("username")).First(&project).Error)
	return project
}

func create(req *httpapi.Request) any {
	title, data := fields(req)
	body := req.Body()
	values := body["data"].(map[string]any)
	requested := body["fork_of_id"]
	if requested == nil {
		requested = values["forkedFrom"]
	}
	if requested != nil {
		forkOfID := validForkID(requested)
		source := httpapi.Get[models.Project](req.S.DB, forkOfID)
		if source.ForkOfID != nil {
			forkOfID = *source.ForkOfID
		}
		values["forkedFrom"] = forkOfID
		values["forkUsername"] = req.User.Username
		data = validData(values)
		var existing models.Project
		err := req.S.DB.Where("fork_of_id = ? AND fork_slug = ?", forkOfID, req.User.Username).First(&existing).Error
		if err == nil {
			if existing.OwnerID != req.User.ID {
				httpapi.Fail(409, "This project copy URL is already taken")
			}
			existing.Title, existing.Data = title, data
			httpapi.Check(req.S.DB.Save(&existing).Error)
			return existing
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			httpapi.Check(err)
		}
		project := models.Project{OwnerID: req.User.ID, ForkOfID: &forkOfID, ForkSlug: req.User.Username, Title: title, Data: data}
		httpapi.Check(req.S.DB.Create(&project).Error)
		req.Status = 201
		return project
	}
	project := models.Project{OwnerID: req.User.ID, Title: title, Data: data}
	httpapi.Check(req.S.DB.Create(&project).Error)
	req.Status = 201
	return project
}

func validForkID(value any) int64 {
	var parsed int64
	var err error
	switch number := value.(type) {
	case json.Number:
		parsed, err = strconv.ParseInt(string(number), 10, 64)
	case float64:
		if !math.IsNaN(number) && math.Trunc(number) == number && number <= 9007199254740991 {
			parsed = int64(number)
		}
	default:
		err = errors.New("not a number")
	}
	if err != nil || parsed < 1 || parsed > 9007199254740991 {
		httpapi.Fail(400, "Invalid fork_of_id")
	}
	return parsed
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
		if project.ForkOfID != nil {
			values, valid := value.(map[string]any)
			if !valid {
				httpapi.Fail(400, "data must be a JSON object")
			}
			values["forkedFrom"] = *project.ForkOfID
			values["forkUsername"] = project.ForkSlug
		}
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
