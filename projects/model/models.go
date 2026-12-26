package model

import (
	"litloop/backend/internal/types"
	users "litloop/backend/users/model"
	"time"
)

type Project struct {
	ID        int64       `json:"id" gorm:"primaryKey;autoIncrement"`
	OwnerID   int64       `json:"owner_id" gorm:"not null;index"`
	Title     string      `json:"title" gorm:"size:200;not null"`
	Data      types.JSON  `json:"data" gorm:"type:json;not null"`
	CreatedAt time.Time   `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time   `json:"updated_at" gorm:"autoUpdateTime"`
	Owner     *users.User `json:"-" gorm:"foreignKey:OwnerID;references:ID;constraint:OnDelete:CASCADE"`
}

func (Project) TableName() string { return "projects_project" }
