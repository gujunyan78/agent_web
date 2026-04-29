package models

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// UnixTime 自定义时间类型，用于处理数据库中的 Unix 时间戳（int64）
type UnixTime time.Time

// Scan 实现 sql.Scanner 接口，将 int64 转换为 UnixTime
func (u *UnixTime) Scan(value interface{}) error {
	if value == nil {
		*u = UnixTime(time.Time{})
		return nil
	}

	switch v := value.(type) {
	case int64:
		*u = UnixTime(time.Unix(v, 0))
	case float64:
		*u = UnixTime(time.Unix(int64(v), 0))
	case []byte:
		var timestamp int64
		fmt.Sscanf(string(v), "%d", &timestamp)
		*u = UnixTime(time.Unix(timestamp, 0))
	case string:
		var timestamp int64
		fmt.Sscanf(v, "%d", &timestamp)
		*u = UnixTime(time.Unix(timestamp, 0))
	default:
		return fmt.Errorf("unsupported Scan, storing driver.Value type %T into type *UnixTime", value)
	}
	return nil
}

// Value 实现 driver.Valuer 接口
func (u UnixTime) Value() (driver.Value, error) {
	return time.Time(u).Unix(), nil
}

// Time 返回标准 time.Time 类型
func (u *UnixTime) Time() time.Time {
	return time.Time(*u)
}

// UnixTimePtr 指针类型的 UnixTime
type UnixTimePtr struct {
	UnixTime
	Valid bool
}

// Scan 实现 sql.Scanner 接口
func (u *UnixTimePtr) Scan(value interface{}) error {
	if value == nil {
		u.UnixTime = UnixTime(time.Time{})
		u.Valid = false
		return nil
	}

	err := u.UnixTime.Scan(value)
	if err != nil {
		return err
	}
	u.Valid = true
	return nil
}

// Value 实现 driver.Valuer 接口
func (u UnixTimePtr) Value() (driver.Value, error) {
	if !u.Valid {
		return nil, nil
	}
	return u.UnixTime.Value()
}

// User 外部只读表（users 表）
// 通过 domain 关联代理商，通过 channel 关联销售
type User struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	Username    string     `json:"username"`
	DisplayName string     `json:"display_name"`
	Domain      string     `json:"domain"`
	Channel     string     `json:"channel"`
	Quota       int64      `json:"quota"`
	UsedQuota   int64      `json:"used_quota"`
	Status      int        `json:"status"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

func (User) TableName() string { return "users" }

// TopUp 外部只读表（top_ups 表）
// amount 为充值金额（直接使用，不换算）
// complete_time 为完成时间，用于时间筛选
type TopUp struct {
	ID           uint        `gorm:"primaryKey" json:"id"`
	UserID       int64       `json:"user_id"`
	Amount       float64     `json:"amount"`
	CompleteTime UnixTimePtr `json:"complete_time"`
}

func (TopUp) TableName() string { return "top_ups" }

// QuotaData 外部只读表（quota_data 表）
// quota 为消费额度，需除以 500,000 转换为真实金额
type QuotaData struct {
	ID        uint     `gorm:"primaryKey" json:"id"`
	UserID    int64    `json:"user_id"`
	Quota     int64    `json:"quota"`
	CreatedAt UnixTime `json:"created_at"`
}

func (QuotaData) TableName() string { return "quota_data" }

// Log 外部只读表（logs 表）
// 客户使用明细，quota 需除以 500,000 转换为真实金额
type Log struct {
	ID               uint     `gorm:"primaryKey" json:"id"`
	UserID           int64    `json:"user_id"`
	CreatedAt        UnixTime `json:"created_at"`
	Type             int      `json:"type"`
	Content          string   `json:"content"`
	Username         string   `json:"username"`
	TokenName        string   `json:"token_name"`
	ModelName        string   `json:"model_name"`
	Quota            int64    `json:"quota"`
	PromptTokens     int      `json:"prompt_tokens"`
	CompletionTokens int      `json:"completion_tokens"`
	UseTime          int      `json:"use_time"`
	IsStream         int8     `json:"is_stream"`
	ChannelID        int      `json:"channel_id"`
	ChannelName      string   `json:"channel_name"`
	TokenID          int      `json:"token_id"`
	Group            string   `gorm:"column:group" json:"group"`
	IP               string   `json:"ip"`
	RequestID        string   `json:"request_id"`
	Other            string   `json:"other"`
}

func (Log) TableName() string { return "logs" }
