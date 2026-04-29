package models

import "time"

// Agent 代理商（agent_agents 表）
type Agent struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:100;not null" json:"name"`
	Domain    string    `gorm:"size:100;uniqueIndex;not null" json:"domain"`
	Status    int8      `gorm:"not null;default:1" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Agent) TableName() string { return "agent_agents" }

// AgentUser 平台用户（agent_users 表）
type AgentUser struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	AgentID       *uint     `json:"agent_id"`
	Username      string    `gorm:"size:50;uniqueIndex;not null" json:"username"`
	PasswordHash  string    `gorm:"size:255;not null" json:"-"`
	Role          string    `gorm:"size:20;not null" json:"role"`
	ChannelID     *string   `gorm:"size:50" json:"channel_id"`
	Status        int8      `gorm:"not null;default:1" json:"status"`
	MustChangePwd int8      `gorm:"not null;default:0" json:"must_change_pwd"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Agent         *Agent    `gorm:"foreignKey:AgentID" json:"agent,omitempty"`
}

func (AgentUser) TableName() string { return "agent_users" }
